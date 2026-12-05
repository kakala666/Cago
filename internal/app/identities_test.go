// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package app_test

import (
	"errors"
	"os"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/domain"
)

func TestCreateAndDeleteIdentity(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	id, err := h.svc.CreateIdentity(t.Context(), "Work")
	assert.NilError(t, err)
	assert.Equal(t, id.Name.String(), "work")
	_, err = h.svc.CreateIdentity(t.Context(), "work")
	assert.Assert(t, errors.Is(err, domain.ErrExists))

	assert.NilError(t, h.svc.DeleteIdentity(t.Context(), "work"))
	assert.Assert(t, errors.Is(h.svc.DeleteIdentity(t.Context(), "work"), domain.ErrNotFound))
}

func TestDeleteIdentity_RefusesWhileMachinesUseIt(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	must(h.svc.CreateIdentity(t.Context(), "work"))
	must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "b-box", Identity: "work"}))
	must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "a-box", Identity: "work"}))
	must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "other"}))

	err := h.svc.DeleteIdentity(t.Context(), "work")

	var inUse *app.IdentityInUseError
	assert.Assert(t, errors.As(err, &inUse), "got %v", err)
	assert.DeepEqual(t, inUse.Machines, []string{"a-box", "b-box"})
}

func TestAddAgentConfig_MountsTheAgentsConfigDirectories(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	must(h.svc.CreateIdentity(t.Context(), "work"))
	must(h.svc.CreateIdentity(t.Context(), "mine"))

	assert.NilError(t, h.svc.AddAgentConfig(t.Context(), "work", "claude-code", app.ConfigInIdentity))
	assert.NilError(t, h.svc.AddAgentConfig(t.Context(), "mine", "claude-code", app.ConfigFromHostHome))

	work := must(h.store.LoadIdentity(must(domain.ParseIdentityName("work"))))
	assert.Equal(t, len(work.Layer.Mounts), 1)
	m := work.Layer.Mounts[0]
	assert.Equal(t, m.Target.String(), "/home/cago/.claude")
	assert.Assert(t, m.Writable, "agents write back logins and refreshed tokens")
	want := h.store.IdentityDir(work.Name).Slash() + "/claude-code/.claude"
	assert.Equal(t, m.Host.Slash(), want, "a Cago-managed directory per Agent")
	info, err := os.Stat(m.Host.String())
	assert.NilError(t, err, "the managed directory is created so it can be mounted")
	assert.Assert(t, info.IsDir())

	mine := must(h.store.LoadIdentity(must(domain.ParseIdentityName("mine"))))
	assert.Equal(t, mine.Layer.Mounts[0].Host.Slash(), "C:/Users/me/.claude", "the host user's own config")
}

func TestAddAgentConfig_Errors(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	must(h.svc.CreateIdentity(t.Context(), "work"))

	var unknown *domain.UnknownAgentError
	assert.Assert(t, errors.As(h.svc.AddAgentConfig(t.Context(), "work", "gemini-cli", app.ConfigInIdentity), &unknown))
	assert.Assert(t, errors.Is(h.svc.AddAgentConfig(t.Context(), "ghost", "claude-code", app.ConfigInIdentity), domain.ErrNotFound))

	assert.NilError(t, h.svc.AddAgentConfig(t.Context(), "work", "claude-code", app.ConfigInIdentity))
	var conflict *domain.MountConflictError
	err := h.svc.AddAgentConfig(t.Context(), "work", "claude-code", app.ConfigFromHostHome)
	assert.Assert(t, errors.As(err, &conflict), "the same target from another source conflicts, got %v", err)

	assert.Assert(t, h.svc.AddAgentConfig(t.Context(), "work", "codex", app.ConfigInIdentity) != nil,
		"codex declares no config directories")
}
