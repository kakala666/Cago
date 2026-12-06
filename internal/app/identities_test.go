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
