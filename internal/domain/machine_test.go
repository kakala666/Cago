// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain_test

import (
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/domain"
)

func newMachine(t *testing.T) domain.Machine {
	t.Helper()
	name, err := domain.ParseMachineName("work")
	assert.NilError(t, err)
	return domain.NewMachine(name)
}

func TestNewMachine_HasDefaults(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	assert.Equal(t, m.Name.String(), "work")
	assert.Equal(t, m.Resources, domain.DefaultResources())
	assert.Equal(t, m.Egress.Mode(), domain.EgressDirect)
	assert.Assert(t, m.Locale.Language.FollowsHost())
	assert.Assert(t, m.Locale.Timezone.FollowsHost())
	assert.Assert(t, m.Identity == nil, "no Identity is bound by default (ADR-0007)")
	assert.Assert(t, !m.AutoStart)
	assert.Equal(t, m.IdleStop, domain.Never)
	assert.NilError(t, m.Validate())
}

func TestMachine_ValidateChecksItsParts(t *testing.T) {
	t.Parallel()
	forward := func(guest, host int) domain.PortForward {
		pf, err := domain.NewPortForward(guest, host, false)
		assert.NilError(t, err)
		return pf
	}
	for name, mutate := range map[string]func(*domain.Machine){
		"resources": func(m *domain.Machine) { m.Resources.CPUs = 0 },
		"port forwards": func(m *domain.Machine) {
			m.PortForwards = []domain.PortForward{forward(3000, 8080), forward(4000, 8080)}
		},
		"mounts": func(m *domain.Machine) {
			m.Layer.Mounts = []domain.Mount{
				mount(t, `D:\a`, "/work", true),
				mount(t, `D:\b`, "/work/app", true),
			}
		},
		"env vs secret": func(m *domain.Machine) {
			m.Layer.Env = map[string]string{"TOKEN": "x"}
			m.Layer.Secrets = []string{"TOKEN"}
		},
		"synced home": func(m *domain.Machine) {
			m.Layer.Mounts = []domain.Mount{synced(mount(t, `D:\me`, "~", true))}
		},
		"tools": func(m *domain.Machine) {
			a := domain.ToolSelection{Name: toolName(t, "codex")}
			m.Tools = []domain.ToolSelection{a, a}
		},
	} {
		m := newMachine(t)
		mutate(&m)
		assert.Assert(t, m.Validate() != nil, "expected %s to be validated", name)
	}
	// The working directory need not lie in a Mount.
	m := newMachine(t)
	m.Workdir = guestPath(t, "/srv/app")
	assert.NilError(t, m.Validate())
}
