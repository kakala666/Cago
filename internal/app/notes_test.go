// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package app_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/config"
	"github.com/kakala666/cago/internal/domain"
)

// notes are the named Machine's Snapshots and their notes, as listed.
func notes(t *testing.T, h harness, machine string) map[string]string {
	t.Helper()
	snaps, err := h.svc.ListSnapshots(t.Context(), machine)
	assert.NilError(t, err)
	out := map[string]string{}
	for _, s := range snaps {
		out[s.Name.String()] = s.Note
	}
	return out
}

func TestSnapshotNotes_AreTakenListedAndDeletedWithTheSnapshot(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	stoppedMachine(t, h)
	ctx := t.Context()

	taken, err := h.svc.CreateSnapshot(ctx, "work", "Clean", "  fresh install, 刚装好  ")
	assert.NilError(t, err)
	assert.Equal(t, taken.Name.String(), "clean")
	assert.Equal(t, taken.Note, "fresh install, 刚装好", "spaces around it are not the note")
	must(h.svc.CreateSnapshot(ctx, "work", "bare", "   "))
	assert.DeepEqual(t, notes(t, h, "work"), map[string]string{"clean": "fresh install, 刚装好", "bare": ""})

	assert.NilError(t, h.svc.DeleteSnapshot(ctx, "work", "clean"))
	assert.DeepEqual(t, notes(t, h, "work"), map[string]string{"bare": ""})
	again, err := h.svc.CreateSnapshot(ctx, "work", "clean", "")
	assert.NilError(t, err)
	assert.Equal(t, again.Note, "", "a Snapshot taken again under the name does not get the old one's note")
	assert.DeepEqual(t, notes(t, h, "work"), map[string]string{"clean": "", "bare": ""})
}

func TestSnapshotNotes_OfSnapshotsGoneAreNotListed(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	stoppedMachine(t, h)
	name := must(domain.ParseMachineName("work"))
	// A note left behind, e.g. by a Snapshot deleted with Lima's own tools.
	assert.NilError(t, h.store.SetSnapshotNote(name, must(domain.ParseSnapshotName("gone")), "old"))

	assert.DeepEqual(t, notes(t, h, "work"), map[string]string{})
}

func TestSnapshotNotes_AreOneLine(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	stoppedMachine(t, h)

	_, err := h.svc.CreateSnapshot(t.Context(), "work", "clean", "two\nlines")

	var cc *domain.ControlCharError
	assert.Assert(t, errors.As(err, &cc), "got %v", err)
	assert.Equal(t, config.FieldOf(err), "note")
	assert.DeepEqual(t, notes(t, h, "work"), map[string]string{}) // no Snapshot is taken
}

func TestSnapshotNotes_ANoteNotSavedIsReportedWithTheSnapshotTaken(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	stoppedMachine(t, h)
	// The notes cannot be read, so none can be written.
	assert.NilError(t, os.Mkdir(filepath.Join(h.dataDir, "machines", "work", "snapshot-notes.json"), 0o700))

	_, err := h.svc.CreateSnapshot(t.Context(), "work", "clean", "fresh")

	var noteErr *app.SnapshotNoteError
	assert.Assert(t, errors.As(err, &noteErr), "got %v", err)
	assert.Equal(t, noteErr.Machine, "work")
	assert.Equal(t, noteErr.Snapshot, "clean")
	snaps, err := h.runtime.ListSnapshots(t.Context(), must(domain.ParseMachineName("work")))
	assert.NilError(t, err)
	assert.Equal(t, len(snaps), 1, "the Snapshot is taken all the same")
}

func TestListSnapshots_OfAMachineNeverStartedIsEmpty(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"}))

	snaps, err := h.svc.ListSnapshots(t.Context(), "work")

	assert.NilError(t, err)
	assert.Equal(t, len(snaps), 0)
}

// usageOf is the named Machine's usage as ListMachines lists it.
func usageOf(t *testing.T, svc *app.Service, name string) *app.MachineUsage {
	t.Helper()
	list, _, err := svc.ListMachines(t.Context())
	assert.NilError(t, err)
	for _, s := range list {
		if s.Machine.Name.String() == name {
			return s.Usage
		}
	}
	assert.Assert(t, false, "%s is not listed", name)
	return nil
}

func TestListMachines_IncludesTheUsage(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	ctx := t.Context()
	must(h.svc.CreateMachine(ctx, app.CreateMachineRequest{Name: "work"}))
	name := must(domain.ParseMachineName("work"))
	started := time.Date(2026, 12, 7, 9, 30, 0, 0, time.UTC)
	h.runtime.SetUsage(name, app.MachineUsage{Started: started, Disk: 5 << 30})

	assert.NilError(t, h.svc.StartMachine(ctx, "work"))
	assert.DeepEqual(t, usageOf(t, h.svc, "work"), &app.MachineUsage{Started: started, Disk: 5 << 30})

	assert.NilError(t, h.svc.StopMachine(ctx, "work"))
	// The disk is used while the Machine is stopped, but it has not started.
	assert.DeepEqual(t, usageOf(t, h.svc, "work"), &app.MachineUsage{Disk: 5 << 30})
}

func TestListMachines_AUsageThatCannotBeReadIsUnknown(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"}))
	h.runtime.FailUsage(errors.New("permission denied"))

	list, _, err := h.svc.ListMachines(t.Context())

	assert.NilError(t, err, "the list stands")
	assert.Equal(t, len(list), 1)
	assert.Assert(t, list[0].Usage == nil)
}
