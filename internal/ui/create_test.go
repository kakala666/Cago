// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui_test

import (
	"errors"
	"strings"
	"testing"

	"gotest.tools/v3/assert"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/cagodtest"
	"github.com/kakala666/cago/internal/i18n"
	"github.com/kakala666/cago/internal/ui"
)

// wizardMachine is a whole machine.yaml, as the new-machine wizard fills it
// in from a Template.
const wizardMachine = `apiVersion: cago/v1
kind: Machine
name: work
displayName: Work
resources:
  cpus: 2
  memory: 4GiB
  disk: 20GiB
env:
  EDITOR: vim
`

func TestCreateMachine(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	s := ui.NewMachineService(connect(t, d, i18n.English), &picker{})

	got, err := s.Create(t.Context(), wizardMachine)

	assert.NilError(t, err)
	assert.Equal(t, got.Name, "work")
	cfg, err := s.Config(t.Context(), "work")
	assert.NilError(t, err)
	assert.Equal(t, got.Version, cfg.Version, "the version to edit it from")
	assert.DeepEqual(t, cfg.Settings, ui.MachineSettings{
		DisplayName:  "Work",
		Resources:    ui.ResourceSettings{CPUs: 2, Memory: "4GiB", Disk: "20GiB"},
		Mounts:       []ui.MountSettings{},
		PortForwards: []ui.PortForwardSettings{},
		Egress:       ui.EgressSettings{Mode: ui.EgressDirect},
		DefaultTools: true,
		Tools:        []ui.ToolSettings{},
	})
	assert.Assert(t, strings.Contains(cfg.YAML, "EDITOR: vim"), cfg.YAML)
}

func TestCreateMachine_ErrorsNameFieldAndLine(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	s := ui.NewMachineService(connect(t, d, i18n.English), &picker{})
	tests := []struct {
		name    string
		text    string
		code    string
		field   string
		line    string // the text of the line the error is about
		message string
	}{
		{
			name: "invalid value", text: strings.Replace(wizardMachine, "disk: 20GiB", "disk: 1GiB", 1),
			code: "resources/disk", field: "resources.disk", line: "disk: 1GiB", message: "At least 10GiB of disk is needed.",
		},
		{
			name: "unknown identity", text: wizardMachine + "identity: ghost\n",
			code: "not-found", field: "identity", line: "identity: ghost", message: "Identity ghost does not exist.",
		},
		{
			name: "syntax", text: wizardMachine + "env: [\n",
			code: ui.CodeConfigSyntax, line: "env: [",
		},
	}
	for _, tt := range tests {
		_, err := s.Create(t.Context(), tt.text)

		uiErr, ok := errors.AsType[*ui.ServiceError](err)
		assert.Assert(t, ok, "%s: got %v", tt.name, err)
		assert.Equal(t, uiErr.Code, tt.code, tt.name)
		assert.Equal(t, uiErr.Field, tt.field, tt.name)
		if tt.field != "" {
			assert.Equal(t, uiErr.Line, lineOf(t, tt.text, tt.line), tt.name)
		} else {
			assert.Assert(t, uiErr.Line > 0, "%s: line %d", tt.name, uiErr.Line)
		}
		if tt.message != "" {
			assert.Equal(t, uiErr.Message, tt.message, tt.name)
		}
	}
	list, err := d.Client.ListMachines(t.Context(), &cagov1.ListMachinesRequest{})
	assert.NilError(t, err)
	assert.Equal(t, len(list.GetMachines()), 0, "nothing created")
}

func TestCreateMachine_ATakenName(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	s := ui.NewMachineService(connect(t, d, i18n.Chinese), &picker{})
	_, err := d.Client.CreateMachine(t.Context(), &cagov1.CreateMachineRequest{Name: "work"})
	assert.NilError(t, err)

	_, err = s.Create(t.Context(), wizardMachine)

	uiErr, ok := errors.AsType[*ui.ServiceError](err)
	assert.Assert(t, ok, "got %v", err)
	assert.Equal(t, uiErr.Code, "already-exists")
	assert.Equal(t, uiErr.Message, "work 已存在。")
}

const wizardIdentity = `apiVersion: cago/v1
kind: Identity
name: team
description: 公司账号
git:
  userName: me
`

func TestCreateIdentity(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	s := ui.NewIdentityService(connect(t, d, i18n.English), &picker{})

	got, err := s.Create(t.Context(), wizardIdentity)

	assert.NilError(t, err)
	assert.Equal(t, got.Name, "team")
	cfg, err := d.Client.GetIdentityConfig(t.Context(), &cagov1.GetIdentityConfigRequest{Name: "team"})
	assert.NilError(t, err)
	assert.Equal(t, got.Version, cfg.GetVersion())
	rows, err := s.List(t.Context())
	assert.NilError(t, err)
	assert.DeepEqual(t, rows, []ui.IdentityRow{{Name: "team", Description: "公司账号"}})
}

func TestCreateIdentity_Errors(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	s := ui.NewIdentityService(connect(t, d, i18n.English), &picker{})

	text := wizardIdentity + "env:\n  TOKEN: x\nsecrets: [TOKEN]\n"
	_, err := s.Create(t.Context(), text)
	uiErr, ok := errors.AsType[*ui.ServiceError](err)
	assert.Assert(t, ok, "got %v", err)
	assert.Equal(t, uiErr.Code, "env-conflict")

	_, err = s.Create(t.Context(), "apiVersion: cago/v1\nkind: Identity\nname: team\nssh: [\n")
	uiErr, ok = errors.AsType[*ui.ServiceError](err)
	assert.Assert(t, ok, "got %v", err)
	assert.Equal(t, uiErr.Code, ui.CodeConfigSyntax)
	assert.Assert(t, uiErr.Line >= 4, "line %d", uiErr.Line)

	_, err = s.Create(t.Context(), wizardIdentity)
	assert.NilError(t, err)
	_, err = s.Create(t.Context(), wizardIdentity)
	uiErr, ok = errors.AsType[*ui.ServiceError](err)
	assert.Assert(t, ok, "got %v", err)
	assert.Equal(t, uiErr.Code, "already-exists")
	assert.Equal(t, uiErr.Message, "team already exists.")
}
