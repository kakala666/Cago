// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package server_test

import (
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"gotest.tools/v3/assert"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
)

// newMachineYAML is a whole machine.yaml, as the new-machine wizard sends it.
const newMachineYAML = `apiVersion: cago/v1
kind: Machine
name: work
displayName: Work
resources:
  cpus: 2
  memory: 4GiB
  disk: 20GiB
tools:
  - bun
env:
  EDITOR: vim
`

func TestCreateMachine_FromAWholeConfiguration(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()

	created, err := e.client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Yaml: newMachineYAML})

	assert.NilError(t, err)
	assert.Equal(t, created.GetMachine().GetName(), "work")
	assert.Equal(t, created.GetMachine().GetDisplayName(), "Work")
	assert.Equal(t, created.GetMachine().GetCpus(), int32(2))
	got, err := e.client.GetMachineConfig(ctx, &cagov1.GetMachineConfigRequest{Name: "work"})
	assert.NilError(t, err)
	assert.Equal(t, created.GetVersion(), got.GetVersion(), "the version of the new configuration")
	assert.Assert(t, strings.Contains(got.GetYaml(), "disk: 20GiB"), "below the default disk: no comparison with an earlier one\n%s", got.GetYaml())
	assert.Assert(t, strings.Contains(got.GetYaml(), "- bun"), got.GetYaml())
	assert.Assert(t, strings.Contains(got.GetYaml(), "EDITOR: vim"), got.GetYaml())
}

func TestCreateMachine_AnInvalidConfigurationCreatesNothing(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		yaml   string
		code   codes.Code
		reason string
		field  string
	}{
		{
			"invalid value", strings.Replace(newMachineYAML, "disk: 20GiB", "disk: 1GiB", 1),
			codes.InvalidArgument, "resources/disk", "resources.disk",
		},
		{
			"unknown identity", newMachineYAML + "identity: ghost\n",
			codes.NotFound, "not-found", "identity",
		},
		{
			"unknown tool", strings.Replace(newMachineYAML, "- bun", "- nope", 1),
			codes.InvalidArgument, "unknown-tool", "tools[0]",
		},
		{
			"syntax", newMachineYAML + "cpu: 4\n",
			codes.InvalidArgument, "config-syntax", "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)

			_, err := e.client.CreateMachine(t.Context(), &cagov1.CreateMachineRequest{Yaml: tt.yaml})

			code, info := errorInfo(t, err)
			assert.Equal(t, code, tt.code)
			assert.Equal(t, info.GetReason(), tt.reason)
			assert.Equal(t, info.GetMetadata()["field"], tt.field)
			list, err := e.client.ListMachines(t.Context(), &cagov1.ListMachinesRequest{})
			assert.NilError(t, err)
			assert.Equal(t, len(list.GetMachines()), 0, "no Machine left behind")
		})
	}
}

func TestCreateMachine_WithYAMLTheOtherFieldsMustBeEmpty(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tests := []struct {
		req   *cagov1.CreateMachineRequest
		field string
	}{
		{&cagov1.CreateMachineRequest{Yaml: newMachineYAML, Name: "work"}, "name"},
		{&cagov1.CreateMachineRequest{Yaml: newMachineYAML, DisplayName: "Work"}, "displayName"},
		{&cagov1.CreateMachineRequest{Yaml: newMachineYAML, Template: "claude-code-dev"}, "template"},
		{&cagov1.CreateMachineRequest{Yaml: newMachineYAML, Identity: "team"}, "identity"},
	}
	for _, tt := range tests {
		_, err := e.client.CreateMachine(t.Context(), tt.req)

		code, info := errorInfo(t, err)
		assert.Equal(t, code, codes.InvalidArgument, tt.field)
		assert.Equal(t, info.GetReason(), "yaml-exclusive", tt.field)
		assert.Equal(t, info.GetMetadata()["field"], tt.field)
	}
	list, err := e.client.ListMachines(t.Context(), &cagov1.ListMachinesRequest{})
	assert.NilError(t, err)
	assert.Equal(t, len(list.GetMachines()), 0)
}

func TestCreateMachine_TheOldWayReturnsTheVersionToo(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()

	created, err := e.client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "Work", DisplayName: "W", Template: "claude-code-dev"})

	assert.NilError(t, err)
	got, err := e.client.GetMachineConfig(ctx, &cagov1.GetMachineConfigRequest{Name: "work"})
	assert.NilError(t, err)
	assert.Equal(t, created.GetVersion(), got.GetVersion())
	assert.Assert(t, strings.Contains(got.GetYaml(), "claude-code"), "from the Template")

	_, err = e.client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "other", Identity: "ghost"})
	code, info := errorInfo(t, err)
	assert.Equal(t, code, codes.NotFound)
	assert.Equal(t, info.GetMetadata()["field"], "identity")
}

const newIdentityYAML = `apiVersion: cago/v1
kind: Identity
name: team
description: 公司账号
git:
  userName: me
`

func TestCreateIdentity_FromAWholeConfiguration(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()

	created, err := e.client.CreateIdentity(ctx, &cagov1.CreateIdentityRequest{Yaml: newIdentityYAML})

	assert.NilError(t, err)
	got, err := e.client.GetIdentityConfig(ctx, &cagov1.GetIdentityConfigRequest{Name: "team"})
	assert.NilError(t, err)
	assert.Equal(t, created.GetVersion(), got.GetVersion())
	assert.Assert(t, strings.Contains(got.GetYaml(), "userName: me"), got.GetYaml())

	_, err = e.client.CreateIdentity(ctx, &cagov1.CreateIdentityRequest{Yaml: newIdentityYAML})
	code, _ := errorInfo(t, err)
	assert.Equal(t, code, codes.AlreadyExists)

	plain, err := e.client.CreateIdentity(ctx, &cagov1.CreateIdentityRequest{Name: "home"})
	assert.NilError(t, err, "the old way")
	assert.Assert(t, plain.GetVersion() != "")
}

func TestCreateIdentity_AnInvalidConfigurationCreatesNothing(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()

	_, err := e.client.CreateIdentity(ctx, &cagov1.CreateIdentityRequest{Yaml: newIdentityYAML + "env:\n  TOKEN: x\nsecrets: [TOKEN]\n"})
	code, _ := errorInfo(t, err)
	assert.Equal(t, code, codes.InvalidArgument)

	_, err = e.client.CreateIdentity(ctx, &cagov1.CreateIdentityRequest{Yaml: newIdentityYAML, Name: "team"})
	code, info := errorInfo(t, err)
	assert.Equal(t, code, codes.InvalidArgument)
	assert.Equal(t, info.GetReason(), "yaml-exclusive")
	assert.Equal(t, info.GetMetadata()["field"], "name")

	list, err := e.client.ListIdentities(ctx, &cagov1.ListIdentitiesRequest{})
	assert.NilError(t, err)
	assert.Equal(t, len(list.GetIdentities()), 0)
}
