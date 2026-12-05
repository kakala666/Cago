// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package app_test

import (
	"errors"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/domain"
)

func TestSetSecret_DeclaresAndStoresIt(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	m := must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"}))
	must(h.svc.CreateIdentity(t.Context(), "team"))

	assert.NilError(t, h.svc.SetSecret(t.Context(), app.MachineScope("work"), "GH_TOKEN", "v1"))
	assert.NilError(t, h.svc.SetSecret(t.Context(), app.MachineScope("work"), "GH_TOKEN", "v2"))
	assert.NilError(t, h.svc.SetSecret(t.Context(), app.IdentityScope("team"), "ANTHROPIC_API_KEY", "sk"))

	assert.DeepEqual(t, must(h.store.LoadMachine(m.Name)).Layer.Secrets, []string{"GH_TOKEN"})
	team := must(h.store.LoadIdentity(must(domain.ParseIdentityName("team"))))
	assert.DeepEqual(t, team.Layer.Secrets, []string{"ANTHROPIC_API_KEY"})
	assert.Equal(t, h.secrets.All()["machine/work/GH_TOKEN"], "v2")
	assert.Equal(t, h.secrets.All()["identity/team/ANTHROPIC_API_KEY"], "sk")
}

func TestSetSecret_Errors(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"}))
	assert.NilError(t, h.svc.UpdateMachine(t.Context(), "work", func(m *domain.Machine) error {
		m.Layer.Env = map[string]string{"PLAIN": "x"}
		return nil
	}))

	var nameErr *domain.EnvNameError
	assert.Assert(t, errors.As(h.svc.SetSecret(t.Context(), app.MachineScope("work"), "BAD-NAME", "x"), &nameErr))
	var conflict *domain.EnvConflictError
	assert.Assert(t, errors.As(h.svc.SetSecret(t.Context(), app.MachineScope("work"), "PLAIN", "x"), &conflict))
	assert.Assert(t, errors.Is(h.svc.SetSecret(t.Context(), app.MachineScope("ghost"), "TOKEN", "x"), domain.ErrNotFound))
	assert.Equal(t, len(h.secrets.All()), 0, "nothing was stored")
}

func TestDeleteSecret(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	m := must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"}))
	assert.NilError(t, h.svc.SetSecret(t.Context(), app.MachineScope("work"), "GH_TOKEN", "v"))

	assert.NilError(t, h.svc.DeleteSecret(t.Context(), app.MachineScope("work"), "GH_TOKEN"))

	assert.Equal(t, len(must(h.store.LoadMachine(m.Name)).Layer.Secrets), 0)
	assert.Equal(t, len(h.secrets.All()), 0)
	assert.Assert(t, errors.Is(h.svc.DeleteSecret(t.Context(), app.MachineScope("work"), "GH_TOKEN"), domain.ErrNotFound))
}

func TestDeletingAMachineOrIdentityRemovesItsSecrets(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"}))
	must(h.svc.CreateIdentity(t.Context(), "team"))
	assert.NilError(t, h.svc.SetSecret(t.Context(), app.MachineScope("work"), "GH_TOKEN", "v"))
	assert.NilError(t, h.svc.SetSecret(t.Context(), app.IdentityScope("team"), "API_KEY", "v"))

	assert.NilError(t, h.svc.DeleteMachine(t.Context(), "work"))
	assert.NilError(t, h.svc.DeleteIdentity(t.Context(), "team"))

	assert.Equal(t, len(h.secrets.All()), 0, "no orphaned credentials are left behind")
}
