// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"gotest.tools/v3/assert"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/cagodtest"
	"github.com/kakala666/cago/internal/i18n"
	"github.com/kakala666/cago/internal/ui"
)

// teamTemplate is a user's Template that sets some of a Machine's
// configuration and suggests the Identity team; %q is a Mount's host
// directory.
const teamTemplate = `apiVersion: cago/v1
kind: Template
name: team-dev
description: Team development
# Small, and offline.
resources:
  cpus: 2
egress:
  mode: offline
identity: team
tools:
  - node: 22
mounts:
  - host: %q
    target: /home/cago/code
    writable: true
`

// writeTemplate writes a user Template's file as given.
func writeTemplate(t *testing.T, d *cagodtest.Cagod, name, text string) {
	t.Helper()
	dir := filepath.Join(d.Store.ConfigDir().String(), "templates")
	assert.NilError(t, os.MkdirAll(dir, 0o755))
	assert.NilError(t, os.WriteFile(filepath.Join(dir, name+".yaml"), []byte(text), 0o600))
}

func TestTemplateList(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	s := ui.NewTemplateService(connect(t, d, i18n.English))
	writeTemplate(t, d, "team-dev", fmt.Sprintf(teamTemplate, filepath.ToSlash(t.TempDir())))
	writeTemplate(t, d, "broken", "apiVersion: cago/v1\nkind: Template\nname: broken\nnope: 1\n")

	got, err := s.List(t.Context())

	assert.NilError(t, err)
	assert.DeepEqual(t, got.Templates, []ui.TemplateRow{
		{
			Name: "claude-code-dev", BuiltIn: true, Tools: []string{"claude-code"},
			Description: "Claude Code development", DescriptionZh: "Claude Code 开发环境",
		},
		{Name: "team-dev", Description: "Team development", Tools: []string{"node"}},
	})
	// A file that cannot be read is not a Template, and said so.
	assert.Equal(t, len(got.Problems), 1)
	assert.Equal(t, got.Problems[0].Name, "broken")
	assert.Assert(t, got.Problems[0].Message != "")
}

func TestTemplateConfig(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	s := ui.NewTemplateService(connect(t, d, i18n.English))
	code := filepath.ToSlash(t.TempDir())
	text := fmt.Sprintf(teamTemplate, code)
	writeTemplate(t, d, "team-dev", text)

	got, err := s.Config(t.Context(), "team-dev")

	assert.NilError(t, err)
	assert.DeepEqual(t, got, ui.TemplateConfig{
		Name:        "team-dev",
		Description: "Team development",
		YAML:        text,
		// What the Template sets; the rest of Machine is the defaults.
		SetFields: []string{"egress.mode", "identity", "mounts", "resources.cpus", "tools"},
		Machine: ui.TemplateMachine{
			Identity:     "team",
			Resources:    ui.Resources{CPUs: 2, Memory: "4GiB", Disk: "100GiB"},
			Image:        ui.ImageGolden,
			Egress:       ui.Egress{Mode: ui.EgressOffline},
			HostAccess:   []int{},
			DefaultTools: true,
			Tools:        []ui.ToolChoice{{Name: "node", Version: "22"}},
			Ports:        []ui.PortForward{},
			Mounts:       []ui.Mount{{Host: filepath.FromSlash(code), Target: "/home/cago/code", Writable: true}},
		},
	})
}

func TestTemplateConfig_BuiltIn(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	s := ui.NewTemplateService(connect(t, d, i18n.Chinese))

	got, err := s.Config(t.Context(), "claude-code-dev")

	assert.NilError(t, err)
	assert.Assert(t, got.BuiltIn)
	assert.Equal(t, got.Description, "Claude Code development")
	assert.Equal(t, got.DescriptionZh, "Claude Code 开发环境")
	assert.DeepEqual(t, got.SetFields, []string{"tools"})
	assert.DeepEqual(t, got.Machine.Tools, []ui.ToolChoice{{Name: "claude-code"}})
}

func TestTemplateConfig_NotFound(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	s := ui.NewTemplateService(connect(t, d, i18n.English))

	_, err := s.Config(t.Context(), "ghost")

	uiErr, ok := errors.AsType[*ui.ServiceError](err)
	assert.Assert(t, ok, "got %v", err)
	assert.DeepEqual(t, *uiErr, ui.ServiceError{Code: "not-found", Message: "Template ghost does not exist."})
}

func TestNewMachineFromTemplate(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	s := ui.NewTemplateService(connect(t, d, i18n.English))
	code := filepath.ToSlash(t.TempDir())
	writeTemplate(t, d, "team-dev", fmt.Sprintf(teamTemplate, code))
	_, err := d.Client.CreateIdentity(t.Context(), &cagov1.CreateIdentityRequest{
		Yaml: "apiVersion: cago/v1\nkind: Identity\nname: team\n",
	})
	assert.NilError(t, err)

	got, err := s.NewMachine(t.Context(), "team-dev", "work")

	assert.NilError(t, err)
	assert.Equal(t, got.DroppedIdentity, "")
	assert.DeepEqual(t, got.Settings, ui.MachineSettings{
		Identity:     "team",
		Resources:    ui.ResourceSettings{CPUs: 2, Memory: "4GiB", Disk: "100GiB"},
		Mounts:       []ui.MountSettings{{Host: code, Target: "/home/cago/code", Writable: true}},
		PortForwards: []ui.PortForwardSettings{},
		Egress:       ui.EgressSettings{Mode: ui.EgressOffline},
		DefaultTools: true,
		Tools:        []ui.ToolSettings{{Name: "node", Version: "22"}},
	})
	// The whole configuration, ready to create from as it is.
	created, err := ui.NewMachineService(connect(t, d, i18n.English), &picker{}).Create(t.Context(), got.YAML)
	assert.NilError(t, err)
	assert.Equal(t, created.Name, "work")
	detail, err := ui.NewMachineService(connect(t, d, i18n.English), &picker{}).Detail(t.Context(), "work")
	assert.NilError(t, err)
	assert.Equal(t, detail.Egress.Mode, ui.EgressOffline)
	assert.DeepEqual(t, detail.Tools, []ui.ToolChoice{{Name: "node", Version: "22"}})
}

// A suggested Identity this host does not have is left out, and said so.
func TestNewMachineFromTemplate_WithoutTheIdentity(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	s := ui.NewTemplateService(connect(t, d, i18n.English))
	writeTemplate(t, d, "team-dev", fmt.Sprintf(teamTemplate, filepath.ToSlash(t.TempDir())))

	got, err := s.NewMachine(t.Context(), "team-dev", "work")

	assert.NilError(t, err)
	assert.Equal(t, got.DroppedIdentity, "team")
	assert.Equal(t, got.Settings.Identity, "")
	_, err = ui.NewMachineService(connect(t, d, i18n.English), &picker{}).Create(t.Context(), got.YAML)
	assert.NilError(t, err)
}

// No Template is a blank Machine: the defaults, as cago create without one.
func TestNewMachineBlank(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	s := ui.NewTemplateService(connect(t, d, i18n.English))

	got, err := s.NewMachine(t.Context(), "", "Work")

	assert.NilError(t, err)
	assert.DeepEqual(t, got.Settings, ui.MachineSettings{
		Resources:    ui.ResourceSettings{CPUs: 4, Memory: "4GiB", Disk: "100GiB"},
		Mounts:       []ui.MountSettings{},
		PortForwards: []ui.PortForwardSettings{},
		Egress:       ui.EgressSettings{Mode: ui.EgressDirect},
		DefaultTools: true,
		Tools:        []ui.ToolSettings{},
	})
	machines := ui.NewMachineService(connect(t, d, i18n.English), &picker{})
	created, err := machines.Create(t.Context(), got.YAML)
	assert.NilError(t, err)
	assert.Equal(t, created.Name, "work", "the name made lowercase")
	_, err = machines.Detail(t.Context(), "work")
	assert.NilError(t, err)
	assert.Equal(t, got.YAML, "apiVersion: cago/v1\nkind: Machine\nname: work\n", "the defaults are not written")
}

// The new Machine's file is the Template's, as it writes it.
func TestNewMachineFromTemplate_KeepsTheTemplateText(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	s := ui.NewTemplateService(connect(t, d, i18n.English))
	writeTemplate(t, d, "small", "apiVersion: cago/v1\nkind: Template\nname: small\ndescription: Small\n# enough for scripts\nresources:\n  cpus: 4 # the default, but said\n")

	got, err := s.NewMachine(t.Context(), "small", "work")

	assert.NilError(t, err)
	assert.Equal(t, got.YAML, "apiVersion: cago/v1\nkind: Machine\nname: work\n# enough for scripts\nresources:\n  cpus: 4 # the default, but said\n")
}

func TestNewMachineFromTemplate_Errors(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	s := ui.NewTemplateService(connect(t, d, i18n.English))

	_, err := s.NewMachine(t.Context(), "claude-code-dev", "-work")
	uiErr, ok := errors.AsType[*ui.ServiceError](err)
	assert.Assert(t, ok, "got %v", err)
	assert.Equal(t, uiErr.Code, "machine-name/must-start-with-letter")
	assert.Equal(t, uiErr.Field, "name")

	_, err = s.NewMachine(t.Context(), "ghost", "work")
	uiErr, ok = errors.AsType[*ui.ServiceError](err)
	assert.Assert(t, ok, "got %v", err)
	assert.Equal(t, uiErr.Code, "not-found")
}
