// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui_test

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"gotest.tools/v3/assert"
	is "gotest.tools/v3/assert/cmp"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/cagodtest"
	"github.com/kakala666/cago/internal/config"
	"github.com/kakala666/cago/internal/i18n"
	"github.com/kakala666/cago/internal/ui"
)

// identityRig is a cagod with Identity work, bound to Machines app and api,
// and Identity spare, bound to none.
type identityRig struct {
	d      *cagodtest.Cagod
	s      *ui.IdentityService
	picker *picker
	key    string // the SSH key's path
	claude string // the Mount's host directory
}

func newIdentityRig(t *testing.T, lang i18n.Lang) identityRig {
	t.Helper()
	d := cagodtest.New(t, cagodtest.Options{})
	ctx := t.Context()
	dir := t.TempDir()
	p := &picker{}
	r := identityRig{
		d: d, s: ui.NewIdentityService(connect(t, d, lang), p), picker: p,
		key: filepath.Join(dir, "id_ed25519"), claude: filepath.Join(dir, "claude"),
	}
	_, err := d.Client.CreateIdentity(ctx, &cagov1.CreateIdentityRequest{Yaml: fmt.Sprintf(`apiVersion: cago/v1
kind: Identity
name: work
description: 公司账号
git:
  userName: kakala666
  email: someone@example.com
ssh:
  keys: [%q]
env:
  EDITOR: vim
  CLAUDE_CODE_USE_BEDROCK: "0"
mounts:
  - host: %q
    target: ~/.claude
    writable: true
provisionScripts:
  - content: apt-get install -y jq
    asRoot: true
startupScripts:
  - content: echo hello
`, filepath.ToSlash(r.key), filepath.ToSlash(r.claude))})
	assert.NilError(t, err)
	_, err = d.Client.CreateIdentity(ctx, &cagov1.CreateIdentityRequest{Name: "spare"})
	assert.NilError(t, err)
	for _, m := range []string{"api", "app"} {
		_, err = d.Client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: m, Identity: "work"})
		assert.NilError(t, err)
	}
	_, err = d.Client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "solo"})
	assert.NilError(t, err)
	return r
}

// yamlOf is the Identity's configuration as cagod has it.
func (r identityRig) yamlOf(t *testing.T, name string) string {
	t.Helper()
	resp, err := r.d.Client.GetIdentityConfig(t.Context(), &cagov1.GetIdentityConfigRequest{Name: name})
	assert.NilError(t, err)
	return resp.GetYaml()
}

func TestIdentityDetail(t *testing.T) {
	t.Parallel()
	r := newIdentityRig(t, i18n.English)

	got, err := r.s.Detail(t.Context(), "work")

	assert.NilError(t, err)
	assert.DeepEqual(t, got, ui.IdentityDetail{
		Name:        "work",
		Description: "公司账号",
		Git:         ui.GitSettings{UserName: "kakala666", Email: "someone@example.com"},
		SSH:         ui.SSHSettings{Keys: []string{r.key}},
		Env: []ui.EnvVar{
			{Name: "CLAUDE_CODE_USE_BEDROCK", Value: "0"},
			{Name: "EDITOR", Value: "vim"},
		},
		Secrets:          []string{},
		Mounts:           []ui.IdentityMount{{Host: r.claude, Target: "/home/cago/.claude", Writable: true}},
		ProvisionScripts: []ui.Script{{Content: "apt-get install -y jq", AsRoot: true}},
		StartupScripts:   []ui.Script{{Content: "echo hello"}},
		Machines:         []string{"api", "app"},
	})
}

func TestIdentityDetail_Empty(t *testing.T) {
	t.Parallel()
	r := newIdentityRig(t, i18n.English)

	got, err := r.s.Detail(t.Context(), "spare")

	assert.NilError(t, err)
	assert.DeepEqual(t, got, ui.IdentityDetail{
		Name: "spare", SSH: ui.SSHSettings{Keys: []string{}},
		Env: []ui.EnvVar{}, Secrets: []string{}, Mounts: []ui.IdentityMount{},
		ProvisionScripts: []ui.Script{}, StartupScripts: []ui.Script{}, Machines: []string{},
	}) // empty lists, not null, for the frontend
}

func TestIdentityDetail_NotFound(t *testing.T) {
	t.Parallel()
	r := newIdentityRig(t, i18n.Chinese)

	_, err := r.s.Detail(t.Context(), "ghost")

	uiErr, ok := errors.AsType[*ui.ServiceError](err)
	assert.Assert(t, ok, "got %v", err)
	assert.Equal(t, uiErr.Code, "not-found")
	assert.Assert(t, strings.Contains(uiErr.Message, "ghost"), uiErr.Message)
}

var workIdentitySettings = ui.IdentitySettings{
	Description: "公司账号",
	Git:         ui.GitSettings{UserName: "kakala666", Email: "someone@example.com"},
	SSH:         ui.SSHSettings{},
	Secrets:     []string{},
}

func TestIdentityConfig(t *testing.T) {
	t.Parallel()
	r := newIdentityRig(t, i18n.English)

	got, err := r.s.Config(t.Context(), "work")

	assert.NilError(t, err)
	assert.Equal(t, got.YAML, r.yamlOf(t, "work"))
	want := workIdentitySettings
	want.SSH.Keys = []string{filepath.ToSlash(r.key)}
	assert.DeepEqual(t, got.Settings, want)
	assert.Assert(t, got.Version != "")
}

func TestIdentitySettingsToYAML_KeepsTheRest(t *testing.T) {
	t.Parallel()
	r := newIdentityRig(t, i18n.English)
	cfg, err := r.s.Config(t.Context(), "work")
	assert.NilError(t, err)

	edited := cfg.Settings
	edited.Description = ""
	edited.Git.Email = "me@example.com"
	edited.SSH = ui.SSHSettings{HostAgent: true}
	text, err := r.s.SettingsToYAML(cfg.YAML, edited)

	assert.NilError(t, err)
	id, err := config.ParseIdentity([]byte(text))
	assert.NilError(t, err)
	assert.Equal(t, id.Description, "", "an emptied field is removed")
	assert.Equal(t, id.Git.Email, "me@example.com")
	assert.Equal(t, id.Git.UserName, "kakala666")
	assert.Assert(t, id.SSH.HostAgent)
	assert.Equal(t, len(id.SSH.Keys), 0, "the list is replaced")
	assert.DeepEqual(t, id.Layer.Env, map[string]string{"EDITOR": "vim", "CLAUDE_CODE_USE_BEDROCK": "0"})
	assert.Equal(t, len(id.Layer.Mounts), 1)
	assert.Equal(t, len(id.Layer.StartupScripts), 1)

	back, err := r.s.YAMLToSettings(text)
	assert.NilError(t, err)
	assert.DeepEqual(t, back, edited)
}

func TestIdentitySettingsToYAML_KeepsTheTextAsWritten(t *testing.T) {
	t.Parallel()
	r := newIdentityRig(t, i18n.English)
	text := "apiVersion: cago/v1\nkind: Identity\nname: work\n# who commits\ngit:\n  userName: 'Me' # my name\n"
	read, err := r.s.YAMLToSettings(text)
	assert.NilError(t, err)
	edited := read
	edited.Git.Email = "me@example.com"

	out, err := r.s.SettingsToYAML(text, edited)

	assert.NilError(t, err)
	assert.Equal(t, out, text+"  email: me@example.com\n")
}

func TestIdentityYAMLToSettings_Errors(t *testing.T) {
	t.Parallel()
	r := newIdentityRig(t, i18n.English)
	text := r.yamlOf(t, "work")

	_, err := r.s.YAMLToSettings(strings.Replace(text, "ssh:", "ssh:\n  hostAgent: true", 1))
	uiErr, ok := errors.AsType[*ui.ServiceError](err)
	assert.Assert(t, ok, "got %v", err)
	assert.Equal(t, uiErr.Code, "ssh-exclusive")
	assert.Equal(t, uiErr.Field, "ssh")
	assert.Equal(t, uiErr.Line, lineOf(t, text, "ssh:"))

	_, err = r.s.YAMLToSettings(text + "env: [\n")
	uiErr, ok = errors.AsType[*ui.ServiceError](err)
	assert.Assert(t, ok, "got %v", err)
	assert.Equal(t, uiErr.Code, ui.CodeConfigSyntax)
	assert.Assert(t, uiErr.Line > 0)

	_, err = r.s.SettingsToYAML(text, ui.IdentitySettings{
		SSH: ui.SSHSettings{Keys: []string{"relative/key"}, HostAgent: false},
	})
	uiErr, ok = errors.AsType[*ui.ServiceError](err)
	assert.Assert(t, ok, "got %v", err)
	assert.Equal(t, uiErr.Field, "ssh.keys[0]")
}

func TestIdentitySave(t *testing.T) {
	t.Parallel()
	r := newIdentityRig(t, i18n.English)
	ctx := t.Context()
	cfg, err := r.s.Config(ctx, "work")
	assert.NilError(t, err)
	edited := cfg.Settings
	edited.Git.UserName = "someone"
	text, err := r.s.SettingsToYAML(cfg.YAML, edited)
	assert.NilError(t, err)

	version, err := r.s.Save(ctx, "work", text, cfg.Version)

	assert.NilError(t, err)
	assert.Assert(t, version != cfg.Version)
	assert.Equal(t, r.yamlOf(t, "work"), text)

	// Saving again at the version read first: changed since.
	_, err = r.s.Save(ctx, "work", text, cfg.Version)
	uiErr, ok := errors.AsType[*ui.ServiceError](err)
	assert.Assert(t, ok, "got %v", err)
	assert.Equal(t, uiErr.Code, ui.CodeConfigChanged)
}

func TestIdentitySave_Errors(t *testing.T) {
	t.Parallel()
	r := newIdentityRig(t, i18n.English)
	ctx := t.Context()
	text := r.yamlOf(t, "work")

	_, err := r.s.Save(ctx, "work", strings.Replace(text, "name: work", "name: spare", 1), "")
	uiErr, ok := errors.AsType[*ui.ServiceError](err)
	assert.Assert(t, ok, "got %v", err)
	assert.Equal(t, uiErr.Code, ui.CodeIdentityRenamed)
	assert.Equal(t, uiErr.Field, "name")
	assert.Equal(t, uiErr.Line, lineOf(t, text, "name: work"))
	assert.Assert(t, is.Contains(r.yamlOf(t, "spare"), "name: spare"))
	assert.Assert(t, !strings.Contains(r.yamlOf(t, "spare"), "git:"), "spare untouched")

	bad := text + "secrets: [EDITOR]\n"
	_, err = r.s.Save(ctx, "work", bad, "")
	uiErr, ok = errors.AsType[*ui.ServiceError](err)
	assert.Assert(t, ok, "got %v", err)
	assert.Equal(t, uiErr.Code, "env-conflict")
}

func TestIdentityDelete(t *testing.T) {
	t.Parallel()
	r := newIdentityRig(t, i18n.English)
	ctx := t.Context()

	assert.NilError(t, r.s.Delete(ctx, "spare"))

	rows, err := r.s.List(ctx)
	assert.NilError(t, err)
	assert.DeepEqual(t, rows, []ui.IdentityRow{{Name: "work", Description: "公司账号"}})
}

func TestIdentityDelete_InUse(t *testing.T) {
	t.Parallel()
	r := newIdentityRig(t, i18n.Chinese)

	err := r.s.Delete(t.Context(), "work")

	uiErr, ok := errors.AsType[*ui.ServiceError](err)
	assert.Assert(t, ok, "got %v", err)
	assert.Equal(t, uiErr.Code, "identity-in-use")
	assert.Equal(t, uiErr.Message, "身份 work 仍被这些机器使用：api,app")
}

func TestIdentitySecrets(t *testing.T) {
	t.Parallel()
	r := newIdentityRig(t, i18n.English)
	ctx := t.Context()
	cfg, err := r.s.Config(ctx, "work")
	assert.NilError(t, err)

	got, err := r.s.SetSecret(ctx, "work", "API_KEY", "s3cret")

	assert.NilError(t, err)
	assert.DeepEqual(t, got.Secrets, []string{"API_KEY"})
	assert.Assert(t, got.Version != cfg.Version, "the declaration changes the configuration")
	now, err := r.s.Config(ctx, "work")
	assert.NilError(t, err)
	assert.Equal(t, now.Version, got.Version, "the version to keep editing at")
	assert.DeepEqual(t, now.Settings.Secrets, []string{"API_KEY"})
	assert.Assert(t, !strings.Contains(now.YAML, "s3cret"), "the value is not in the file")
	assert.Assert(t, r.d.Secrets.All()["identity/work/API_KEY"] == "s3cret")

	// Replacing keeps the declaration.
	got, err = r.s.SetSecret(ctx, "work", "API_KEY", "other")
	assert.NilError(t, err)
	assert.DeepEqual(t, got.Secrets, []string{"API_KEY"})

	got, err = r.s.DeleteSecret(ctx, "work", "API_KEY")

	assert.NilError(t, err)
	assert.DeepEqual(t, got.Secrets, []string{}) // not null
	assert.Assert(t, !hasKey(r.d.Secrets.All(), "identity/work/API_KEY"))
	detail, err := r.s.Detail(ctx, "work")
	assert.NilError(t, err)
	assert.DeepEqual(t, detail.Secrets, []string{})
}

func TestIdentitySecrets_Errors(t *testing.T) {
	t.Parallel()
	r := newIdentityRig(t, i18n.English)
	ctx := t.Context()

	_, err := r.s.SetSecret(ctx, "work", "EDITOR", "x")
	uiErr, ok := errors.AsType[*ui.ServiceError](err)
	assert.Assert(t, ok, "got %v", err)
	assert.Equal(t, uiErr.Code, "env-conflict")

	_, err = r.s.SetSecret(ctx, "work", "bad name", "x")
	uiErr, ok = errors.AsType[*ui.ServiceError](err)
	assert.Assert(t, ok, "got %v", err)
	assert.Equal(t, uiErr.Code, "env-name")
}

func TestChooseSSHKey(t *testing.T) {
	t.Parallel()
	r := newIdentityRig(t, i18n.Chinese)
	r.picker.file = `C:\Users\me\.ssh\id_ed25519`

	got, err := r.s.ChooseSSHKey(t.Context(), r.key)

	assert.NilError(t, err)
	assert.Equal(t, got, `C:\Users\me\.ssh\id_ed25519`)
	assert.Equal(t, r.picker.title, "选择 SSH 私钥")
	assert.Equal(t, r.picker.start, filepath.Dir(r.key), "opened where the current key is")

	_, err = r.s.ChooseSSHKey(t.Context(), "")
	assert.NilError(t, err)
	assert.Assert(t, r.picker.start != "", "opened somewhere, the user's .ssh or home")
}

func hasKey(m map[string]string, k string) bool {
	_, ok := m[k]
	return ok
}
