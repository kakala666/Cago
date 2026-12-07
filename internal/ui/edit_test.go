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

// editRig is a cagod with identity personal and Machine work, whose
// configuration has fields the form does not cover.
type editRig struct {
	d    *cagodtest.Cagod
	s    *ui.MachineService
	code string // the Mount's host directory
}

func newEditRig(t *testing.T, lang i18n.Lang) editRig {
	t.Helper()
	d := cagodtest.New(t, cagodtest.Options{})
	ctx := t.Context()
	r := editRig{d: d, s: ui.NewMachineService(connect(t, d, lang), &picker{}), code: filepath.Join(t.TempDir(), "code")}
	for _, id := range []string{"personal", "client"} {
		_, err := d.Client.CreateIdentity(ctx, &cagov1.CreateIdentityRequest{Name: id})
		assert.NilError(t, err)
	}
	_, err := d.Client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "work"})
	assert.NilError(t, err)
	_, err = d.Client.ApplyMachineConfig(ctx, &cagov1.ApplyMachineConfigRequest{Yaml: fmt.Sprintf(`apiVersion: cago/v1
kind: Machine
name: work
displayName: Client project
identity: personal
resources:
  cpus: 4
  memory: 8GiB
  disk: 100GiB
env:
  EDITOR: vim
mounts:
  - host: %q
    target: /work/app
provisionScripts:
  - content: apt-get install -y jq
    asRoot: true
autoStart: true
idleStop: 30m
`, r.code)})
	assert.NilError(t, err)
	return r
}

// yamlOf is the Machine's configuration as cagod has it.
func (r editRig) yamlOf(t *testing.T, name string) string {
	t.Helper()
	resp, err := r.d.Client.GetMachineConfig(t.Context(), &cagov1.GetMachineConfigRequest{Name: name})
	assert.NilError(t, err)
	return resp.GetYaml()
}

// settings are work's settings as the form shows them.
func (r editRig) settings() ui.MachineSettings {
	return ui.MachineSettings{
		DisplayName:  "Client project",
		Identity:     "personal",
		Resources:    ui.ResourceSettings{CPUs: 4, Memory: "8GiB", Disk: "100GiB"},
		Mounts:       []ui.MountSettings{{Host: filepath.ToSlash(r.code), Target: "/work/app"}},
		PortForwards: []ui.PortForwardSettings{},
		Egress:       ui.EgressSettings{Mode: ui.EgressDirect},
		DefaultTools: true,
		Tools:        []ui.ToolSettings{},
		AutoStart:    true,
		IdleStop:     "30m",
	}
}

func TestMachineConfig_ReadsTheYAMLAndTheForm(t *testing.T) {
	t.Parallel()
	r := newEditRig(t, i18n.English)

	got, err := r.s.Config(t.Context(), "work")

	assert.NilError(t, err)
	assert.Equal(t, got.YAML, r.yamlOf(t, "work"), "the whole text, as cagod gives it")
	assert.DeepEqual(t, got.Settings, r.settings())
}

func TestMachineConfig_FormEditsMountsPortsEgressToolsAndLocale(t *testing.T) {
	t.Parallel()
	r := newEditRig(t, i18n.English)
	changed := r.settings()
	changed.Mounts = append(changed.Mounts, ui.MountSettings{Host: filepath.ToSlash(filepath.Join(t.TempDir(), "notes")), Target: "/work/notes", Writable: true, Sync: true})
	changed.PortForwards = []ui.PortForwardSettings{{Guest: 3000}, {Guest: 8080, Host: 18080, LAN: true}}
	changed.Egress = ui.EgressSettings{Mode: ui.EgressProxy, Proxy: "http://alice@proxy.example:3128"}
	changed.DefaultTools = false
	changed.Tools = []ui.ToolSettings{{Name: "node", Version: "22"}, {Name: "claude-code", Update: true}, {Name: "bun"}}
	changed.Locale = ui.LocaleSettings{Language: "zh_CN.UTF-8", Timezone: "Asia/Shanghai"}

	after, err := r.s.SettingsToYAML(r.yamlOf(t, "work"), changed)

	assert.NilError(t, err)
	m, err := config.ParseMachine([]byte(after))
	assert.NilError(t, err)
	assert.Equal(t, len(m.Layer.Mounts), 2)
	assert.Equal(t, m.Layer.Mounts[1].Target.String(), "/work/notes")
	assert.Assert(t, m.Layer.Mounts[1].Writable && m.Layer.Mounts[1].Sync)
	assert.Equal(t, len(m.PortForwards), 2)
	assert.Equal(t, m.PortForwards[0].Host.Number(), uint16(3000), "the same port on the host when none is given")
	assert.Equal(t, m.PortForwards[1].Host.Number(), uint16(18080))
	assert.Assert(t, m.PortForwards[1].LAN)
	p, ok := m.Egress.Proxy()
	assert.Assert(t, ok)
	assert.Equal(t, p.String(), "http://alice@proxy.example:3128")
	assert.Assert(t, !m.DefaultTools)
	assert.Equal(t, len(m.Tools), 3)
	assert.Equal(t, m.Tools[0].Version, "22")
	assert.Assert(t, m.Tools[1].Update)
	assert.Equal(t, m.Locale.Language.String(), "zh_CN.UTF-8")
	assert.Equal(t, m.Locale.Timezone.String(), "Asia/Shanghai")
	assert.DeepEqual(t, m.Layer.Env, map[string]string{"EDITOR": "vim"})

	back, err := r.s.YAMLToSettings(after)
	assert.NilError(t, err)
	assert.DeepEqual(t, back, changed)
}

func TestMachineConfig_FormRemovesListsAndGoesBackToDefaults(t *testing.T) {
	t.Parallel()
	r := newEditRig(t, i18n.English)
	busy := r.settings()
	busy.PortForwards = []ui.PortForwardSettings{{Guest: 3000}}
	busy.Egress = ui.EgressSettings{Mode: ui.EgressProxy, Proxy: "http://proxy.example:3128"}
	busy.DefaultTools = false
	busy.Tools = []ui.ToolSettings{{Name: "bun"}}
	busy.Locale = ui.LocaleSettings{Language: "ja_JP.UTF-8"}
	text, err := r.s.SettingsToYAML(r.yamlOf(t, "work"), busy)
	assert.NilError(t, err)
	plain := r.settings()
	plain.Mounts = []ui.MountSettings{}

	after, err := r.s.SettingsToYAML(text, plain)

	assert.NilError(t, err)
	for _, field := range []string{"mounts", "portForwards", "proxy", "defaultTools", "tools", "locale"} {
		assert.Assert(t, !strings.Contains(after, field+":"), "%s left in\n%s", field, after)
	}
	back, err := r.s.YAMLToSettings(after)
	assert.NilError(t, err)
	assert.DeepEqual(t, back, plain)
}

func TestMachineConfig_FormEgressAndLocaleErrorsNameTheirField(t *testing.T) {
	t.Parallel()
	r := newEditRig(t, i18n.English)
	for _, tc := range []struct {
		change func(*ui.MachineSettings)
		field  string
	}{
		{func(s *ui.MachineSettings) { s.Egress = ui.EgressSettings{Mode: ui.EgressProxy} }, "egress.proxy"},
		{func(s *ui.MachineSettings) {
			s.Egress = ui.EgressSettings{Mode: ui.EgressProxy, Proxy: "http://alice:pw@proxy.example:3128"}
		}, "egress.proxy"},
		{func(s *ui.MachineSettings) { s.Locale.Language = "Chinese" }, "locale.language"},
		{func(s *ui.MachineSettings) { s.Mounts[0].Target = "work" }, "mounts[0].target"},
		{func(s *ui.MachineSettings) {
			s.PortForwards = []ui.PortForwardSettings{{Guest: 3000}, {Guest: 70000}}
		}, "portForwards[1].guest"},
	} {
		bad := r.settings()
		tc.change(&bad)

		_, err := r.s.SettingsToYAML(r.yamlOf(t, "work"), bad)

		uiErr, ok := errors.AsType[*ui.ServiceError](err)
		assert.Assert(t, ok, "%s: got %v", tc.field, err)
		assert.Equal(t, uiErr.Field, tc.field)
	}
}

func TestMachineConfig_FormDefaults(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	_, err := d.Client.CreateMachine(t.Context(), &cagov1.CreateMachineRequest{Name: "plain"})
	assert.NilError(t, err)
	s := ui.NewMachineService(connect(t, d, i18n.English), &picker{})

	got, err := s.Config(t.Context(), "plain")

	assert.NilError(t, err)
	assert.Equal(t, got.Settings.DisplayName, "")
	assert.Equal(t, got.Settings.Identity, "")
	assert.Equal(t, got.Settings.AutoStart, false)
	assert.Equal(t, got.Settings.IdleStop, "", "never")
	assert.Assert(t, got.Settings.Resources.CPUs > 0, "the effective resources: %+v", got.Settings.Resources)
	assert.Assert(t, got.Settings.Resources.Memory != "" && got.Settings.Resources.Disk != "")
}

func TestMachineConfig_FormToYAMLKeepsWhatTheFormDoesNotCover(t *testing.T) {
	t.Parallel()
	r := newEditRig(t, i18n.English)
	before := r.yamlOf(t, "work")
	changed := r.settings()
	changed.DisplayName, changed.Identity = "Renamed", "client"
	changed.Resources = ui.ResourceSettings{CPUs: 6, Memory: "12GiB", Disk: "200GiB"}
	changed.AutoStart, changed.IdleStop = false, "2h"

	after, err := r.s.SettingsToYAML(before, changed)

	assert.NilError(t, err)
	m, err := config.ParseMachine([]byte(after))
	assert.NilError(t, err)
	assert.Equal(t, m.DisplayName, "Renamed")
	assert.Equal(t, m.Identity.String(), "client")
	assert.Equal(t, m.Resources.CPUs, 6)
	assert.Equal(t, m.Resources.Memory.String(), "12GiB")
	assert.Equal(t, m.Resources.Disk.String(), "200GiB")
	assert.Equal(t, m.AutoStart, false)
	assert.Equal(t, m.IdleStop.String(), "2h0m0s")
	// The rest is as it was.
	assert.DeepEqual(t, m.Layer.Env, map[string]string{"EDITOR": "vim"})
	assert.Equal(t, len(m.Layer.Mounts), 1)
	assert.Equal(t, m.Layer.Mounts[0].Target.String(), "/work/app")
	assert.Equal(t, len(m.Layer.ProvisionScripts), 1)
	assert.Equal(t, m.Layer.ProvisionScripts[0].Content, "apt-get install -y jq")

	// And back: the form reads what it wrote.
	back, err := r.s.YAMLToSettings(after)
	assert.NilError(t, err)
	assert.DeepEqual(t, back, changed)
}

func TestMachineConfig_FormSaveKeepsTheTextAsWritten(t *testing.T) {
	t.Parallel()
	r := newEditRig(t, i18n.English)
	text := "# for the client\napiVersion: cago/v1\nkind: Machine\nname: work\nresources:\n  cpus: 2 # enough\nworkdir: '/src'\n"
	read, err := r.s.YAMLToSettings(text)
	assert.NilError(t, err)
	changed := read
	changed.AutoStart = true

	unchanged, err := r.s.SettingsToYAML(text, read)
	assert.NilError(t, err)
	assert.Equal(t, unchanged, text, "the form as read changes nothing, byte for byte")

	after, err := r.s.SettingsToYAML(text, changed)
	assert.NilError(t, err)
	assert.Equal(t, after, text+"autoStart: true\n", "only the change, no defaults")

	cfg, err := r.s.Config(t.Context(), "work")
	assert.NilError(t, err)
	_, err = r.s.SaveConfig(t.Context(), "work", after, cfg.Version)
	assert.NilError(t, err)
	assert.Equal(t, r.yamlOf(t, "work"), after, "saved as the form wrote it")
}

func TestMachineConfig_FormClearsOptionalFields(t *testing.T) {
	t.Parallel()
	r := newEditRig(t, i18n.English)
	cleared := r.settings()
	cleared.DisplayName, cleared.Identity, cleared.IdleStop = "", "", ""

	after, err := r.s.SettingsToYAML(r.yamlOf(t, "work"), cleared)

	assert.NilError(t, err)
	assert.Assert(t, !strings.Contains(after, "displayName"), after)
	assert.Assert(t, !strings.Contains(after, "identity:"), after)
	assert.Assert(t, !strings.Contains(after, "idleStop"), after)
	back, err := r.s.YAMLToSettings(after)
	assert.NilError(t, err)
	assert.DeepEqual(t, back, cleared)
}

func TestMachineConfig_InvalidFormValueNamesItsField(t *testing.T) {
	t.Parallel()
	r := newEditRig(t, i18n.English)
	bad := r.settings()
	bad.Resources.Memory = "lots"

	_, err := r.s.SettingsToYAML(r.yamlOf(t, "work"), bad)

	uiErr, ok := errors.AsType[*ui.ServiceError](err)
	assert.Assert(t, ok, "got %v", err)
	assert.Equal(t, uiErr.Field, "resources.memory")
	assert.Assert(t, is.Contains(uiErr.Message, "lots"))
}

func TestMachineConfig_YAMLSyntaxErrorNamesItsLine(t *testing.T) {
	t.Parallel()
	r := newEditRig(t, i18n.English)
	broken := "apiVersion: cago/v1\nkind: Machine\nname: work\nresources:\n  cpus: [4\n"

	_, err := r.s.YAMLToSettings(broken)

	uiErr, ok := errors.AsType[*ui.ServiceError](err)
	assert.Assert(t, ok, "got %v", err)
	assert.Equal(t, uiErr.Code, "config-syntax")
	assert.Assert(t, uiErr.Line >= 5, "line %d", uiErr.Line)
}

func TestMachineConfig_YAMLFieldErrorNamesFieldAndLine(t *testing.T) {
	t.Parallel()
	r := newEditRig(t, i18n.English)
	text := strings.Replace(r.yamlOf(t, "work"), "memory: 8GiB", "memory: lots", 1)

	_, err := r.s.YAMLToSettings(text)

	uiErr, ok := errors.AsType[*ui.ServiceError](err)
	assert.Assert(t, ok, "got %v", err)
	assert.Equal(t, uiErr.Field, "resources.memory")
	assert.Equal(t, uiErr.Line, lineOf(t, text, "memory: lots"))
}

func TestMachineConfig_Save(t *testing.T) {
	t.Parallel()
	r := newEditRig(t, i18n.English)
	want := r.settings()
	want.Resources = ui.ResourceSettings{CPUs: 2, Memory: "4GiB", Disk: "150GiB"}
	text, err := r.s.SettingsToYAML(r.yamlOf(t, "work"), want)
	assert.NilError(t, err)

	_, err = r.s.SaveConfig(t.Context(), "work", text, "")
	assert.NilError(t, err)

	got, err := r.s.Config(t.Context(), "work")
	assert.NilError(t, err)
	assert.DeepEqual(t, got.Settings, want)
}

func TestMachineConfig_SaveErrorNamesFieldAndLine(t *testing.T) {
	t.Parallel()
	r := newEditRig(t, i18n.Chinese)
	// The disk can only grow: cagod refuses, saying which field.
	text := strings.Replace(r.yamlOf(t, "work"), "disk: 100GiB", "disk: 50GiB", 1)

	_, err := r.s.SaveConfig(t.Context(), "work", text, "")

	uiErr, ok := errors.AsType[*ui.ServiceError](err)
	assert.Assert(t, ok, "got %v", err)
	assert.Equal(t, uiErr.Code, "resources/disk-shrink")
	assert.Equal(t, uiErr.Field, "resources.disk")
	assert.Equal(t, uiErr.Line, lineOf(t, text, "disk: 50GiB"))
	assert.Equal(t, uiErr.Message, "磁盘只能扩大：当前是 100GiB，不能改为 50GiB。")
}

func TestMachineConfig_SaveSyntaxErrorNamesItsLine(t *testing.T) {
	t.Parallel()
	r := newEditRig(t, i18n.English)

	_, err := r.s.SaveConfig(t.Context(), "work", "apiVersion: cago/v1\nkind: Machine\nname: work\nenv: [\n", "")

	uiErr, ok := errors.AsType[*ui.ServiceError](err)
	assert.Assert(t, ok, "got %v", err)
	assert.Equal(t, uiErr.Code, "config-syntax")
	assert.Assert(t, uiErr.Line >= 4, "line %d", uiErr.Line)
}

func TestMachineConfig_SaveRefusesAnotherName(t *testing.T) {
	t.Parallel()
	r := newEditRig(t, i18n.English)
	_, err := r.d.Client.CreateMachine(t.Context(), &cagov1.CreateMachineRequest{Name: "play"})
	assert.NilError(t, err)
	before := r.yamlOf(t, "play")
	text := strings.Replace(r.yamlOf(t, "work"), "name: work", "name: play", 1)

	_, err = r.s.SaveConfig(t.Context(), "work", text, "")

	uiErr, ok := errors.AsType[*ui.ServiceError](err)
	assert.Assert(t, ok, "got %v", err)
	assert.Equal(t, uiErr.Code, ui.CodeRenamed)
	assert.Equal(t, uiErr.Field, "name")
	assert.Equal(t, uiErr.Line, lineOf(t, text, "name: play"))
	assert.Equal(t, uiErr.Message, "This is the configuration of work: its name cannot change here")
	assert.Equal(t, r.yamlOf(t, "play"), before, "the other Machine is untouched")
}

func TestIdentities_List(t *testing.T) {
	t.Parallel()
	r := newEditRig(t, i18n.English)
	s := ui.NewIdentityService(connect(t, r.d, i18n.English), &picker{})
	_, err := r.d.Client.ApplyIdentityConfig(t.Context(), &cagov1.ApplyIdentityConfigRequest{
		Yaml: "apiVersion: cago/v1\nkind: Identity\nname: client\ndescription: 公司账号\n",
	})
	assert.NilError(t, err)

	got, err := s.List(t.Context())

	assert.NilError(t, err)
	assert.DeepEqual(t, got, []ui.IdentityRow{{Name: "client", Description: "公司账号"}, {Name: "personal"}})
}

// lineOf is the 1-based line of text that contains part.
func lineOf(t *testing.T, text, part string) int {
	t.Helper()
	for i, l := range strings.Split(text, "\n") {
		if strings.Contains(l, part) {
			return i + 1
		}
	}
	assert.Assert(t, false, "no line with %q in\n%s", part, text)
	return 0
}

func TestMachineConfig_ProxyPasswordIsASecret(t *testing.T) {
	t.Parallel()
	r := newEditRig(t, i18n.English)
	settings := r.settings()
	settings.Egress = ui.EgressSettings{Mode: ui.EgressProxy, Proxy: "http://alice@proxy.example:3128"}
	text, err := r.s.SettingsToYAML(r.yamlOf(t, "work"), settings)
	assert.NilError(t, err)
	_, err = r.s.SaveConfig(t.Context(), "work", text, "")
	assert.NilError(t, err)

	err = r.s.SetProxyPassword(t.Context(), "work", "hunter2")

	assert.NilError(t, err)
	assert.DeepEqual(t, r.d.Secrets.All(), map[string]string{"proxy/work/password": "hunter2"})
	assert.Assert(t, !strings.Contains(r.yamlOf(t, "work"), "hunter2"), "not in the configuration")
}

func TestMachineConfig_ProxyPasswordNeedsAProxyUser(t *testing.T) {
	t.Parallel()
	r := newEditRig(t, i18n.English)

	err := r.s.SetProxyPassword(t.Context(), "work", "hunter2")

	uiErr, ok := errors.AsType[*ui.ServiceError](err)
	assert.Assert(t, ok, "got %v", err)
	assert.Equal(t, uiErr.Code, "no-proxy-user")
	assert.Equal(t, len(r.d.Secrets.All()), 0)
}
