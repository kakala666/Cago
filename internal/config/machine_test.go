// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package config_test

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/config"
	"github.com/kakala666/cago/internal/domain"
)

func TestParseMachine_MinimalFileGetsDefaults(t *testing.T) {
	t.Parallel()
	m, err := config.ParseMachine([]byte("apiVersion: cago/v1\nkind: Machine\nname: work\n"))
	assert.NilError(t, err)
	assert.Equal(t, m.Name.String(), "work")
	assert.Equal(t, m.Resources, domain.DefaultResources())
	assert.Equal(t, m.Egress.Mode(), domain.EgressDirect)
	assert.Assert(t, m.Identity == nil)
	assert.Assert(t, m.Locale.Language.FollowsHost())
}

func TestParseMachineWithDefaults_FillsInWhatTheFileLeavesOut(t *testing.T) {
	t.Parallel()
	name, err := domain.ParseMachineName("work")
	assert.NilError(t, err)
	m := domain.NewMachine(name)
	m.Resources.CPUs = 2
	text, err := config.EditMachine(nil, m)
	assert.NilError(t, err)
	more, err := domain.ParseSize("16GiB")
	assert.NilError(t, err)
	defaults := func(n domain.MachineName) domain.Machine {
		d := domain.NewMachine(n)
		d.Resources.Memory = more
		return d
	}

	read, err := config.ParseMachineWithDefaults(text, defaults)

	assert.NilError(t, err)
	assert.Equal(t, read.Resources.Memory, more, "a default left out of the file follows the defaults")
	assert.Equal(t, read.Resources.CPUs, 2)
}

func TestParseMachine_FullFile(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("testdata/machine-full.yaml")
	assert.NilError(t, err)

	m, err := config.ParseMachine(data)

	assert.NilError(t, err)
	assert.Equal(t, m.Name.String(), "work")
	assert.Equal(t, m.DisplayName, "工作环境")
	assert.Equal(t, m.Identity.String(), "work")
	assert.Equal(t, m.Resources.CPUs, 8)
	assert.Equal(t, m.Resources.Memory.String(), "16GiB")
	assert.Equal(t, m.Resources.Disk.String(), "200GiB")
	assert.Equal(t, m.Egress.Mode(), domain.EgressProxy)
	proxy, _ := m.Egress.Proxy()
	assert.Equal(t, proxy.String(), "socks5://alice@127.0.0.1:7890")
	assert.Equal(t, len(m.HostAccess.Ports()), 2)
	assert.Equal(t, len(m.PortForwards), 2)
	assert.Equal(t, m.PortForwards[0].Host.Number(), uint16(3000))
	assert.Equal(t, m.PortForwards[1].Host.Number(), uint16(15432))
	assert.Assert(t, m.PortForwards[1].LAN)
	assert.Equal(t, m.Locale.Language.String(), "zh_CN.UTF-8")
	assert.Equal(t, m.Locale.Timezone.String(), "Asia/Shanghai")
	assert.Equal(t, len(m.Tools), 2)
	assert.Assert(t, !m.Tools[0].Update)
	assert.Assert(t, m.Tools[1].Update)
	assert.DeepEqual(t, m.Layer.Env, map[string]string{"GIT_EDITOR": "nano"})
	assert.DeepEqual(t, m.Layer.Secrets, []string{"GH_TOKEN"})
	assert.Equal(t, len(m.Layer.Mounts), 2)
	assert.Equal(t, m.Layer.Mounts[0].Host.String(), `D:\code\app`)
	assert.Assert(t, m.Layer.Mounts[0].Writable)
	assert.Assert(t, !m.Layer.Mounts[1].Writable, "mounts are read-only unless writable")
	assert.Assert(t, m.Layer.Mounts[0].Sync)
	assert.Equal(t, m.Workdir.String(), "/work/app")
	assert.DeepEqual(t, m.Layer.ProvisionScripts, []domain.Script{{Content: "apt-get install -y ripgrep\n", AsRoot: true}})
	assert.DeepEqual(t, m.Layer.StartupScripts, []domain.Script{{Content: "echo started"}})
	assert.Assert(t, m.AutoStart)
	assert.Equal(t, m.IdleStop, 30*time.Minute)
}

func TestParseMachine_RejectsWrongHeader(t *testing.T) {
	t.Parallel()
	for name, doc := range map[string]string{
		"missing apiVersion": "kind: Machine\nname: work\n",
		"future apiVersion":  "apiVersion: cago/v2\nkind: Machine\nname: work\n",
		"wrong kind":         "apiVersion: cago/v1\nkind: Identity\nname: work\n",
	} {
		_, err := config.ParseMachine([]byte(doc))
		var headerErr *config.HeaderError
		assert.Assert(t, errors.As(err, &headerErr), "%s: got %v", name, err)
	}
}

func TestParseMachine_RejectsUnknownFieldsWithTheirLine(t *testing.T) {
	t.Parallel()
	_, err := config.ParseMachine([]byte("apiVersion: cago/v1\nkind: Machine\nname: work\ncpu: 4\n"))
	assert.ErrorContains(t, err, "cpu")
	assert.ErrorContains(t, err, "4:")
}

func TestParseMachine_ReportsTheFieldOfAnInvalidValue(t *testing.T) {
	t.Parallel()
	tests := []struct {
		field string
		doc   string
	}{
		{"name", "name: ls\n"},
		{"resources.memory", "name: w\nresources: {memory: 4GB}\n"},
		{"egress.mode", "name: w\negress: {mode: vpn}\n"},
		{"egress.proxy", "name: w\negress: {mode: proxy, proxy: 'socks5://127.0.0.1'}\n"},
		{"egress.proxy", "name: w\negress: {mode: proxy}\n"},
		{"egress.proxy", "name: w\negress: {mode: direct, proxy: 'socks5://127.0.0.1:1080'}\n"},
		{"portForwards[1].guest", "name: w\nportForwards: [{guest: 3000}, {guest: 0}]\n"},
		{"mounts[0].host", "name: w\nmounts: [{host: 'relative', target: /x}]\n"},
		{"mounts[0].target", "name: w\nmounts: [{host: 'D:/x', target: relative}]\n"},
		{"env.MY-VAR", "name: w\nenv: {MY-VAR: x}\n"},
		{"locale.timezone", "name: w\nlocale: {timezone: 'Asia/Shang hai'}\n"},
		{"idleStop", "name: w\nidleStop: soon\n"},
	}
	for _, tt := range tests {
		t.Run(tt.field+" "+tt.doc, func(t *testing.T) {
			t.Parallel()
			_, err := config.ParseMachine([]byte("apiVersion: cago/v1\nkind: Machine\n" + tt.doc))
			var fieldErr *config.FieldError
			assert.Assert(t, errors.As(err, &fieldErr), "got %v", err)
			assert.Equal(t, fieldErr.Field, tt.field)
		})
	}
}

func TestParseMachine_RejectsAProxyPasswordInTheFile(t *testing.T) {
	t.Parallel()
	const password = "s3cret-Pa55"
	_, err := config.ParseMachine([]byte("apiVersion: cago/v1\nkind: Machine\nname: w\n" +
		"egress: {mode: proxy, proxy: 'socks5://alice:" + password + "@127.0.0.1:1080'}\n"))
	var fieldErr *config.FieldError
	assert.Assert(t, errors.As(err, &fieldErr))
	assert.Equal(t, fieldErr.Field, "egress.proxy")
	assert.Assert(t, !strings.Contains(err.Error(), password), "error leaked the password: %v", err)
}

func TestParseMachine_MountsShareUnlessSynced(t *testing.T) {
	t.Parallel()
	m, err := config.ParseMachine([]byte("apiVersion: cago/v1\nkind: Machine\nname: w\nmounts:\n" +
		"  - {host: 'D:/code/app', target: /work/app, writable: true, sync: true}\n" +
		"  - {host: 'D:/data', target: /data}\n"))
	assert.NilError(t, err)
	assert.Assert(t, m.Layer.Mounts[0].Sync)
	assert.Assert(t, !m.Layer.Mounts[1].Sync)

	out, err := config.FormatMachine(m)
	assert.NilError(t, err)
	again, err := config.ParseMachine(out)
	assert.NilError(t, err, "%s", out)
	assert.Assert(t, again.Layer.Mounts[0].Sync && !again.Layer.Mounts[1].Sync, "%s", out)
}

func TestParseMachine_ImageAndTools(t *testing.T) {
	t.Parallel()
	m, err := config.ParseMachine([]byte("apiVersion: cago/v1\nkind: Machine\nname: w\n"))
	assert.NilError(t, err)
	assert.Equal(t, m.Image, domain.GoldenImage, "the Golden Image by default")
	assert.Assert(t, m.DefaultTools, "with the default Tools by default")
	assert.Equal(t, len(m.Tools), 0)

	doc := "apiVersion: cago/v1\nkind: Machine\nname: w\nimage: minimal\ndefaultTools: false\n" +
		"tools:\n- bun\n- node: 22\n- python: \"3.13\"\n- claude-code: {update: true}\n- uv: {version: \"0.9\", update: true}\n"
	m, err = config.ParseMachine([]byte(doc))
	assert.NilError(t, err)
	assert.Equal(t, m.Image, domain.MinimalImage)
	assert.Assert(t, !m.DefaultTools)
	tools := func(m domain.Machine) []string {
		var out []string
		for _, s := range m.Tools {
			out = append(out, fmt.Sprintf("%s@%s/%t", s.Name, s.Version, s.Update))
		}
		return out
	}
	assert.DeepEqual(t, tools(m), []string{"bun@/false", "node@22/false", "python@3.13/false", "claude-code@/true", "uv@0.9/true"})

	out, err := config.FormatMachine(m)
	assert.NilError(t, err)
	again, err := config.ParseMachine(out)
	assert.NilError(t, err, "%s", out)
	assert.DeepEqual(t, tools(again), tools(m))
	assert.Equal(t, again.Image, domain.MinimalImage)
	assert.Assert(t, !again.DefaultTools)

	for field, doc := range map[string]string{
		"image":    "name: w\nimage: ubuntu\n",
		"tools[0]": "name: w\ntools:\n- {node: 22, bun: 1}\n",
		"tools[1]": "name: w\ntools:\n- bun\n- Bad Name\n",
		"tools[2]": "name: w\ntools:\n- bun\n- git\n- node: {latest: true}\n",
	} {
		_, err := config.ParseMachine([]byte("apiVersion: cago/v1\nkind: Machine\n" + doc))
		var fieldErr *config.FieldError
		assert.Assert(t, errors.As(err, &fieldErr), "%s: got %v", field, err)
		assert.Equal(t, fieldErr.Field, field)
	}
}

func TestParseTool(t *testing.T) {
	t.Parallel()
	d, err := config.ParseTool([]byte(`apiVersion: cago/v1
kind: Tool
name: node
description: Node.js
versions: ["24", "22"]
default: true
asRoot: true
needsNetwork: true
requires: [curl]
script: |
  install node $VERSION
update: update node
`))
	assert.NilError(t, err)
	assert.Equal(t, d.Name.String(), "node")
	assert.DeepEqual(t, d.Versions, []string{"24", "22"})
	assert.Assert(t, d.Default && d.AsRoot && d.NeedsNetwork)
	assert.Equal(t, d.Script, "install node $VERSION\n")
	assert.Equal(t, d.Update, "update node")
	assert.Equal(t, len(d.Requires), 1)
	assert.Equal(t, d.Requires[0].String(), "curl")
	assert.Equal(t, d.Description, domain.Description{English: "Node.js"})

	d, err = config.ParseTool([]byte("apiVersion: cago/v1\nkind: Tool\nname: x\nscript: x\ndescription: {en: Fonts, zh: 字体}\n"))
	assert.NilError(t, err)
	assert.Equal(t, d.Description, domain.Description{English: "Fonts", Chinese: "字体"})

	_, err = config.ParseTool([]byte("apiVersion: cago/v1\nkind: Tool\nname: x\nscript: x\nrequires: [Bad]\n"))
	var fieldErr *config.FieldError
	assert.Assert(t, errors.As(err, &fieldErr), "got %v", err)
	assert.Equal(t, fieldErr.Field, "requires[0]")

	_, err = config.ParseTool([]byte("apiVersion: cago/v1\nkind: Tool\nname: x\n"))
	var defErr *domain.ToolDefinitionError
	assert.Assert(t, errors.As(err, &defErr), "got %v", err)
}

func TestParseMachine_ValidatesTheWholeMachine(t *testing.T) {
	t.Parallel()
	_, err := config.ParseMachine([]byte("apiVersion: cago/v1\nkind: Machine\nname: w\n" +
		"mounts: [{host: 'D:/me', target: '~', sync: true}]\n"))
	var syncErr *domain.SyncMountError
	assert.Assert(t, errors.As(err, &syncErr), "got %v", err)
}

func TestParseMachine_SyntaxErrorHasItsLine(t *testing.T) {
	t.Parallel()
	_, err := config.ParseMachine([]byte("apiVersion: cago/v1\nkind: Machine\nname: w\nenv: [\n"))
	syntaxErr, ok := errors.AsType[*config.SyntaxError](err)
	assert.Assert(t, ok, "got %v", err)
	assert.Assert(t, errors.Is(err, config.ErrSyntax))
	assert.Assert(t, syntaxErr.Line >= 4, "line %d", syntaxErr.Line)

	_, err = config.ParseMachine([]byte("apiVersion: cago/v1\nkind: Machine\nname: work\ncpu: 4\n"))
	syntaxErr, ok = errors.AsType[*config.SyntaxError](err)
	assert.Assert(t, ok, "got %v", err)
	assert.Equal(t, syntaxErr.Line, 4, "an unknown field")
}

func TestFieldOf(t *testing.T) {
	t.Parallel()
	_, err := config.ParseMachine([]byte("apiVersion: cago/v1\nkind: Machine\nname: w\nresources: {memory: 4GB}\n"))
	assert.Equal(t, config.FieldOf(err), "resources.memory")
	_, err = config.ParseMachine([]byte("apiVersion: cago/v1\nkind: Machine\nname: w\nresources: {disk: 1GiB}\n"))
	assert.Equal(t, config.FieldOf(err), "resources.disk", "below the minimum")
	assert.Equal(t, config.FieldOf(errors.New("other")), "")
	ghost, _ := domain.ParseIdentityName("ghost")
	assert.Equal(t, config.FieldOf(fmt.Errorf("checking: %w", &domain.UnknownIdentityError{Identity: ghost})), "identity",
		"the Identity a Machine is bound to")
}

// A resource written as 0 is below its minimum, not left out: it is not
// read as the default.
func TestParseMachine_ZeroResourcesAreRefused(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ yaml, reason, field string }{
		{"cpus: 0", "resources/cpus", "resources.cpus"},
		{"memory: 0", "resources/memory", "resources.memory"},
		{"memory: 0GiB", "resources/memory", "resources.memory"},
		{"disk: 0", "resources/disk", "resources.disk"},
		{"disk: 0MiB", "resources/disk", "resources.disk"},
	} {
		_, err := config.ParseMachine([]byte("apiVersion: cago/v1\nkind: Machine\nname: w\nresources: {" + tc.yaml + "}\n"))
		reason, _ := config.Reason(err)
		assert.Equal(t, reason, tc.reason, "%s: %v", tc.yaml, err)
		assert.Equal(t, config.FieldOf(err), tc.field, tc.yaml)
	}
	m, err := config.ParseMachine([]byte("apiVersion: cago/v1\nkind: Machine\nname: w\nresources: {}\n"))
	assert.NilError(t, err, "left out, they are the defaults")
	assert.Equal(t, m.Resources, domain.DefaultResources())
}

func TestFieldLine(t *testing.T) {
	t.Parallel()
	doc := []byte(`apiVersion: cago/v1
kind: Machine
name: w
resources:
  cpus: 2
mounts:
  - host: D:/a
    target: /a
  - host: D:/b
    target: /b
`)
	tests := []struct {
		path string
		line int
	}{
		{"name", 3},
		{"resources.cpus", 5},
		{"resources.memory", 4}, // not written: its parent
		{"mounts[1].target", 10},
		{"mounts[1]", 9},
		{"idleStop", 0},
	}
	for _, tt := range tests {
		assert.Equal(t, config.FieldLine(doc, tt.path), tt.line, tt.path)
	}
	assert.Equal(t, config.FieldLine([]byte("a: [\n"), "a"), 0, "not YAML")
}
