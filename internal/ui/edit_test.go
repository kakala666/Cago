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
	r := editRig{d: d, s: ui.NewMachineService(connect(t, d, lang)), code: filepath.Join(t.TempDir(), "code")}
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

var workSettings = ui.MachineSettings{
	DisplayName: "Client project",
	Identity:    "personal",
	Resources:   ui.ResourceSettings{CPUs: 4, Memory: "8GiB", Disk: "100GiB"},
	AutoStart:   true,
	IdleStop:    "30m",
}

func TestMachineConfig_ReadsTheYAMLAndTheForm(t *testing.T) {
	t.Parallel()
	r := newEditRig(t, i18n.English)

	got, err := r.s.Config(t.Context(), "work")

	assert.NilError(t, err)
	assert.Equal(t, got.YAML, r.yamlOf(t, "work"), "the whole text, as cagod gives it")
	assert.DeepEqual(t, got.Settings, workSettings)
}

func TestMachineConfig_FormDefaults(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	_, err := d.Client.CreateMachine(t.Context(), &cagov1.CreateMachineRequest{Name: "plain"})
	assert.NilError(t, err)
	s := ui.NewMachineService(connect(t, d, i18n.English))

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
	changed := ui.MachineSettings{
		DisplayName: "Renamed",
		Identity:    "client",
		Resources:   ui.ResourceSettings{CPUs: 6, Memory: "12GiB", Disk: "200GiB"},
		AutoStart:   false,
		IdleStop:    "2h",
	}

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

func TestMachineConfig_FormClearsOptionalFields(t *testing.T) {
	t.Parallel()
	r := newEditRig(t, i18n.English)
	cleared := workSettings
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
	bad := workSettings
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
	text, err := r.s.SettingsToYAML(r.yamlOf(t, "work"), ui.MachineSettings{
		Resources: ui.ResourceSettings{CPUs: 2, Memory: "4GiB", Disk: "150GiB"},
	})
	assert.NilError(t, err)

	_, err = r.s.SaveConfig(t.Context(), "work", text, "")
	assert.NilError(t, err)

	got, err := r.s.Config(t.Context(), "work")
	assert.NilError(t, err)
	assert.DeepEqual(t, got.Settings, ui.MachineSettings{
		Resources: ui.ResourceSettings{CPUs: 2, Memory: "4GiB", Disk: "150GiB"},
	})
}

func TestMachineConfig_SaveErrorNamesFieldAndLine(t *testing.T) {
	t.Parallel()
	r := newEditRig(t, i18n.Chinese)
	// The disk can only grow: cagod refuses, saying which field.
	text := strings.Replace(r.yamlOf(t, "work"), "disk: 100GiB", "disk: 50GiB", 1)

	_, err := r.s.SaveConfig(t.Context(), "work", text, "")

	uiErr, ok := errors.AsType[*ui.ServiceError](err)
	assert.Assert(t, ok, "got %v", err)
	assert.Equal(t, uiErr.Code, "resources")
	assert.Equal(t, uiErr.Field, "resources.disk")
	assert.Equal(t, uiErr.Line, lineOf(t, text, "disk: 50GiB"))
	assert.Assert(t, strings.HasPrefix(uiErr.Message, "配置无效"), uiErr.Message)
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
