// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package lima_test

import (
	"encoding/base64"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/lima-vm/lima/v2/pkg/limatype"
	"github.com/lima-vm/lima/v2/pkg/limayaml"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/golden"

	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/egress"
	limaruntime "github.com/kakala666/cago/internal/runtime/lima"
)

// limaUnmarshalMu serializes limayaml.Unmarshal: it is not safe for concurrent
// use (yqutil.ValidateContent replaces a global logging backend on each call).
var limaUnmarshalMu sync.Mutex

func limaUnmarshal(t *testing.T, data []byte) limatype.LimaYAML {
	t.Helper()
	limaUnmarshalMu.Lock()
	defer limaUnmarshalMu.Unlock()
	var y limatype.LimaYAML
	assert.NilError(t, limayaml.Unmarshal(data, &y, "translated"))
	return y
}

// must unwraps a (value, error) pair from test fixtures, which never fail.
func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// spec builds a representative Spec whose mounts live under hostRoot.
func spec(t *testing.T, hostRoot string) limaruntime.Spec {
	t.Helper()
	m := domain.NewMachine(must(domain.ParseMachineName("work")))
	m.Resources = domain.Resources{CPUs: 6, Memory: must(domain.ParseSize("8GiB")), Disk: must(domain.ParseSize("120GiB"))}
	m.PortForwards = []domain.PortForward{
		must(domain.NewPortForward(5432, 15432, true)),
		must(domain.NewPortForward(3000, 0, false)),
	}
	m.Locale = domain.Locale{
		Language: must(domain.ParseLanguage("zh_CN")),
		Timezone: must(domain.ParseTimezone("Asia/Shanghai")),
	}
	combined := domain.Combined{
		Env:     map[string]string{"GIT_EDITOR": "nano"},
		Secrets: map[string]domain.SecretOrigin{"ANTHROPIC_API_KEY": domain.FromIdentity},
		Mounts: []domain.Mount{{
			Host:     must(domain.ParseHostPath(filepath.Join(hostRoot, "app"))),
			Target:   must(domain.ParseGuestPath("/work/app")),
			Writable: true,
		}},
		ProvisionScripts: []domain.Script{{Content: "apt-get install -y ripgrep {{not a template}}\n", AsRoot: true}},
		StartupScripts:   []domain.Script{{Content: "#!/usr/bin/env python3\nprint('hi')\n"}},
	}
	claude := domain.ToolDefinition{
		Name:   must(domain.ParseToolName("claude-code")),
		Script: "npm install -g @anthropic-ai/claude-code",
		Update: "npm install -g @anthropic-ai/claude-code@latest",
	}
	return limaruntime.Spec{
		Machine:  m,
		Combined: combined,
		Tools:    []domain.ResolvedTool{{Definition: claude, Update: true}},
		Image: limaruntime.Image{
			Location: "https://images.example.invalid/cago-debian13-amd64.qcow2",
			Arch:     "x86_64",
			Digest:   "sha256:0000000000000000000000000000000000000000000000000000000000000000",
		},
		VMType:    "qemu",
		MountType: "reverse-sshfs",
	}
}

func TestTranslate_Golden(t *testing.T) {
	t.Parallel()
	out, err := limaruntime.Translate(spec(t, `D:\code`))
	assert.NilError(t, err)
	golden.Assert(t, string(out), "lima-work.golden.yaml") // refresh with -update; review the diff
}

func TestTranslate_IsAcceptedByLima(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	out, err := limaruntime.Translate(spec(t, dir))
	assert.NilError(t, err)

	y := limaUnmarshal(t, out)
	var none limatype.LimaYAML
	limayaml.FillDefault(t.Context(), &y, &none, &none, filepath.Join(dir, "lima.yaml"), false)
	assert.NilError(t, limayaml.Validate(&y, false))
}

// Automatic forwarding leaves out privileged ports and system services the
// guest listens on (mDNS, LLMNR): they are never the user's, and only collide
// with the host's own. Explicit Port Forwards come first, so they still win.
func TestTranslate_AutomaticForwardingSkipsSystemPorts(t *testing.T) {
	t.Parallel()
	out, err := limaruntime.Translate(spec(t, `D:\code`))
	assert.NilError(t, err)
	rules := limaUnmarshal(t, out).PortForwards

	assert.Equal(t, rules[0].GuestPort, 5432, "the Machine's own Port Forwards first")
	assert.Equal(t, rules[1].GuestPort, 3000)
	type ignored struct {
		From, To int
		Proto    limatype.Proto
	}
	var got []ignored
	for _, r := range rules[2:] {
		assert.Assert(t, r.Ignore, "%+v", r)
		assert.Assert(t, r.GuestIP.IsUnspecified() && r.GuestIPMustBeZero != nil && !*r.GuestIPMustBeZero,
			"matches the port on every guest address: %+v", r)
		got = append(got, ignored{r.GuestPortRange[0], r.GuestPortRange[1], r.Proto})
	}
	assert.DeepEqual(t, got, []ignored{
		{1, 1023, limatype.ProtoAny},
		{5353, 5353, limatype.ProtoAny}, // mDNS
		{5355, 5355, limatype.ProtoAny}, // LLMNR
	})
}

func TestTranslate_NeverWritesSecretsOrProxyEnv(t *testing.T) {
	t.Parallel()
	out, err := limaruntime.Translate(spec(t, `D:\code`))
	assert.NilError(t, err)
	assert.Assert(t, !strings.Contains(string(out), "ANTHROPIC_API_KEY"), "secrets are injected at run time, never into lima.yaml")
	assert.Assert(t, strings.Contains(string(out), "propagateProxyEnv: false"))
}

var embedded = regexp.MustCompile(`echo '([A-Za-z0-9+/=]+)' \| base64 -d`)

// scriptsIn decodes the user scripts embedded in the generated provision entries.
func scriptsIn(t *testing.T, out []byte) []string {
	t.Helper()
	var found []string
	for _, m := range embedded.FindAllStringSubmatch(string(out), -1) {
		decoded, err := base64.StdEncoding.DecodeString(m[1])
		assert.NilError(t, err)
		found = append(found, string(decoded))
	}
	return found
}

func TestTranslate_EmbedsUserScriptsVerbatim(t *testing.T) {
	t.Parallel()
	out, err := limaruntime.Translate(spec(t, `D:\code`))
	assert.NilError(t, err)

	scripts := scriptsIn(t, out)

	assert.Assert(t, slices.Contains(scripts, "apt-get install -y ripgrep {{not a template}}\n"),
		"Lima templating must not touch user scripts: %q", scripts)
	assert.Assert(t, slices.Contains(scripts, "#!/usr/bin/env python3\nprint('hi')\n"))
	assert.Assert(t, slices.Contains(scripts, "export VERSION=''\nnpm install -g @anthropic-ai/claude-code"))
	assert.Assert(t, slices.Contains(scripts, "export VERSION=''\nnpm install -g @anthropic-ai/claude-code@latest"))
}

// With an ssh-agent, the Machine reaches it at a socket only the cago user
// can use, which systemd relays to the agent address of the network; every
// login gets SSH_AUTH_SOCK. Without one, neither exists.
func TestTranslate_SSHAgent(t *testing.T) {
	t.Parallel()
	s := spec(t, `D:\code`)
	s.SSHAgent = true
	out, err := limaruntime.Translate(s)
	assert.NilError(t, err)
	y := limaUnmarshal(t, out)
	assert.Equal(t, y.Env["SSH_AUTH_SOCK"], "/run/cago/ssh-agent.sock")
	var unit string
	for _, sc := range scriptsIn(t, out) {
		if strings.Contains(sc, "systemd-socket-proxyd") {
			unit = sc
		}
	}
	for _, want := range []string{"ListenStream=/run/cago/ssh-agent.sock", "SocketUser=cago", "SocketMode=0600", egress.AgentAddr} {
		assert.Assert(t, strings.Contains(unit, want), "%q missing from:\n%s", want, unit)
	}

	out, err = limaruntime.Translate(spec(t, `D:\code`))
	assert.NilError(t, err)
	_, set := limaUnmarshal(t, out).Env["SSH_AUTH_SOCK"]
	assert.Assert(t, !set)
	for _, sc := range scriptsIn(t, out) {
		assert.Assert(t, !strings.Contains(sc, "systemd-socket-proxyd"))
	}
}

func TestTranslate_ASynchronizedMountIsNotMounted(t *testing.T) {
	t.Parallel()
	s := spec(t, `D:\code`)
	claude := domain.Mount{
		Host:   must(domain.ParseHostPath(`D:\code\.claude`)),
		Target: must(domain.ParseGuestPath("~/.claude")),
	}
	s.Combined.Mounts = append(s.Combined.Mounts, claude)
	s.Combined.Mounts[0].Sync = true
	out, err := limaruntime.Translate(s)
	assert.NilError(t, err)
	var targets []string
	for _, m := range limaUnmarshal(t, out).Mounts {
		targets = append(targets, *m.MountPoint)
	}
	assert.DeepEqual(t, targets, []string{"/home/cago/.claude"})
}

func TestTranslate_ToolsRunBeforeTheUsersProvisionScripts(t *testing.T) {
	t.Parallel()
	s := spec(t, `D:\code`)
	s.Tools = []domain.ResolvedTool{
		{Definition: domain.ToolDefinition{
			Name: must(domain.ParseToolName("node")), Versions: []string{"24", "22"}, AsRoot: true, Script: "install node \"$VERSION\"\n",
		}, Version: "22"},
		{Definition: domain.ToolDefinition{Name: must(domain.ParseToolName("bun")), Script: "install bun\n"}},
	}
	out, err := limaruntime.Translate(s)
	assert.NilError(t, err)
	scripts := scriptsIn(t, out)

	node := slices.Index(scripts, "export VERSION='22'\ninstall node \"$VERSION\"\n")
	bun := slices.Index(scripts, "export VERSION=''\ninstall bun\n")
	user := slices.Index(scripts, "apt-get install -y ripgrep {{not a template}}\n")
	assert.Assert(t, node >= 0 && bun >= 0, "tool scripts with their version: %q", scripts)
	assert.Assert(t, node < bun && bun < user, "in order, before the user's Provision Scripts: %q", scripts)

	y := limaUnmarshal(t, out)
	var modes []limatype.ProvisionMode
	for _, p := range y.Provision {
		if strings.Contains(*p.Script, "cago-provisioned") {
			modes = append(modes, p.Mode)
		}
	}
	// locale (root), node (root), bun (user), the user's script (root)
	assert.DeepEqual(t, modes, []limatype.ProvisionMode{
		limatype.ProvisionModeSystem, limatype.ProvisionModeSystem, limatype.ProvisionModeUser,
		limatype.ProvisionModeSystem,
	})
}

// Lima tries the images in order; each must match the digest.
func TestTranslate_TriesTheMirrorsFirst(t *testing.T) {
	t.Parallel()
	s := spec(t, `D:\code`)
	s.Image.Mirrors = []string{"https://mirror.example/a.qcow2", "https://other.example/a.qcow2"}
	out, err := limaruntime.Translate(s)
	assert.NilError(t, err)
	var locations []string
	for _, img := range limaUnmarshal(t, out).Images {
		locations = append(locations, img.Location)
		assert.Equal(t, string(img.Digest), s.Image.Digest)
		assert.Equal(t, img.Arch, s.Image.Arch)
	}
	assert.DeepEqual(t, locations, []string{
		"https://mirror.example/a.qcow2", "https://other.example/a.qcow2", s.Image.Location,
	})
}

// The locale script only sets the language: fonts come from the cjk-fonts
// Tool, which a CJK language selects (ADR-0015).
func TestTranslate_TheLocaleScriptInstallsNothing(t *testing.T) {
	t.Parallel()
	out, err := limaruntime.Translate(spec(t, `D:\code`))
	assert.NilError(t, err)
	scripts := scriptsIn(t, out)
	i := slices.IndexFunc(scripts, func(s string) bool { return strings.Contains(s, "update-locale LANG=zh_CN.UTF-8") })
	assert.Assert(t, i >= 0, "%q", scripts)
	assert.Assert(t, !strings.Contains(scripts[i], "apt-get"), scripts[i])
}

func TestTranslate_ToolUpdatesRunAtEveryBootBeforeTheUsersStartupScripts(t *testing.T) {
	t.Parallel()
	out, err := limaruntime.Translate(spec(t, `D:\code`))
	assert.NilError(t, err)
	y := limaUnmarshal(t, out)

	var everyBoot []string
	for i, p := range y.Provision {
		if !strings.Contains(*p.Script, "cago-provisioned") {
			everyBoot = append(everyBoot, scriptsIn(t, out)[i])
		}
	}
	assert.DeepEqual(t, everyBoot, []string{
		"export VERSION=''\nnpm install -g @anthropic-ai/claude-code@latest",
		"#!/usr/bin/env python3\nprint('hi')\n",
	})
}

func TestTranslate_ProvisionScriptsRunOnceStartupScriptsEveryBoot(t *testing.T) {
	t.Parallel()
	out, err := limaruntime.Translate(spec(t, `D:\code`))
	assert.NilError(t, err)
	y := limaUnmarshal(t, out)

	var once, everyBoot int
	for _, p := range y.Provision {
		if strings.Contains(*p.Script, "cago-provisioned") {
			once++
		} else {
			everyBoot++
		}
	}
	// once: locale, the Tool's install, the user provision script; every boot: the Tool's update, startup script.
	assert.Equal(t, once, 3)
	assert.Equal(t, everyBoot, 2)
}
