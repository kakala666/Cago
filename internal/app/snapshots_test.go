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

func stoppedMachine(t *testing.T, h harness) {
	t.Helper()
	must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"}))
	assert.NilError(t, h.svc.StartMachine(t.Context(), "work"))
	assert.NilError(t, h.svc.StopMachine(t.Context(), "work"))
}

func TestSnapshots_CreateListRestoreDelete(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	stoppedMachine(t, h)

	assert.NilError(t, takeSnapshot(t, h, "work", "Before-Upgrade"))
	assert.NilError(t, takeSnapshot(t, h, "work", "clean"))
	assert.Assert(t, errors.Is(takeSnapshot(t, h, "work", "clean"), domain.ErrExists))

	snaps, err := h.svc.ListSnapshots(t.Context(), "work")
	assert.NilError(t, err)
	var names []string
	for _, s := range snaps {
		names = append(names, s.Name.String())
	}
	assert.DeepEqual(t, names, []string{"before-upgrade", "clean"})

	assert.NilError(t, h.svc.RestoreSnapshot(t.Context(), "work", "before-upgrade"))
	assert.NilError(t, h.svc.DeleteSnapshot(t.Context(), "work", "clean"))
	assert.Assert(t, errors.Is(h.svc.DeleteSnapshot(t.Context(), "work", "clean"), domain.ErrNotFound))
	assert.Assert(t, errors.Is(h.svc.RestoreSnapshot(t.Context(), "work", "clean"), domain.ErrNotFound))
}

func TestSnapshots_RequireAStoppedMachine(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"}))

	var state *app.MachineStateError
	assert.Assert(t, errors.As(takeSnapshot(t, h, "work", "s1"), &state), "never started: no disk yet")
	assert.Equal(t, state.Status, app.StatusNotCreated)
	// A Machine never started has no snapshots to restore or delete.
	for name, op := range map[string]func() error{
		"restore": func() error { return h.svc.RestoreSnapshot(t.Context(), "work", "base") },
		"delete":  func() error { return h.svc.DeleteSnapshot(t.Context(), "work", "base") },
	} {
		notFound, ok := errors.AsType[*domain.NotFoundError](op())
		assert.Assert(t, ok, "%s of a machine never started", name)
		assert.Equal(t, notFound.Kind, domain.SnapshotEntry, name)
		assert.Equal(t, notFound.Name, "base", name)
	}

	assert.NilError(t, h.svc.StartMachine(t.Context(), "work"))
	for name, op := range map[string]func() error{
		"create":  func() error { return takeSnapshot(t, h, "work", "s1") },
		"restore": func() error { return h.svc.RestoreSnapshot(t.Context(), "work", "s1") },
		"delete":  func() error { return h.svc.DeleteSnapshot(t.Context(), "work", "s1") },
	} {
		assert.Assert(t, errors.As(op(), &state), "%s while running", name)
		assert.Equal(t, state.Status, app.StatusRunning)
	}
}

// While a Machine starts or stops, its Snapshots cannot change, whatever
// the Runtime makes of the VM half up or half down.
func TestSnapshots_RefusedWhileStartingOrStopping(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	stoppedMachine(t, h)
	assert.NilError(t, takeSnapshot(t, h, "work", "s1"))
	var got []error
	h.runtime.Meanwhile(func() {
		got = append(got,
			takeSnapshot(t, h, "work", "s2"),
			h.svc.RestoreSnapshot(t.Context(), "work", "s1"),
			h.svc.DeleteSnapshot(t.Context(), "work", "s1"))
	})

	assert.NilError(t, h.svc.StartMachine(t.Context(), "work"))
	assert.NilError(t, h.svc.StopMachine(t.Context(), "work"))

	assert.Equal(t, len(got), 6)
	for i, err := range got {
		want := app.StatusStarting
		if i >= 3 {
			want = app.StatusStopping
		}
		state, ok := errors.AsType[*app.MachineStateError](err)
		assert.Assert(t, ok, "%d: got %v", i, err)
		assert.Equal(t, state.Status, want, "%d", i)
	}
	snaps, err := h.svc.ListSnapshots(t.Context(), "work")
	assert.NilError(t, err)
	assert.Equal(t, len(snaps), 1)
}

func TestSnapshots_ValidateNames(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	stoppedMachine(t, h)
	var nameErr *domain.SnapshotNameError
	assert.Assert(t, errors.As(takeSnapshot(t, h, "work", "not ok"), &nameErr))
	assert.Assert(t, errors.Is(takeSnapshot(t, h, "ghost", "s1"), domain.ErrNotFound))
}

// takeSnapshot takes a Snapshot without a note.
func takeSnapshot(t *testing.T, h harness, machine, snapshot string) error {
	t.Helper()
	_, err := h.svc.CreateSnapshot(t.Context(), machine, snapshot, "")
	return err
}
