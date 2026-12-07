// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package lima

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/lima-vm/lima/v2/pkg/driver"
	"github.com/lima-vm/lima/v2/pkg/limatype"
	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/domain"
)

// fakeSnapshots stands in for Lima's snapshot package: it lists the given
// snapshots and records the IDs it is asked to load or delete.
type fakeSnapshots struct {
	list    []driver.Snapshot
	loaded  []string
	deleted []string
}

func (f *fakeSnapshots) List(context.Context, *limatype.Instance) ([]driver.Snapshot, error) {
	return f.list, nil
}

func (f *fakeSnapshots) Save(context.Context, *limatype.Instance, string) error { return nil }

func (f *fakeSnapshots) Load(_ context.Context, _ *limatype.Instance, id string) error {
	f.loaded = append(f.loaded, id)
	return nil
}

func (f *fakeSnapshots) Del(_ context.Context, _ *limatype.Instance, id string) error {
	f.deleted = append(f.deleted, id)
	return nil
}

// Lima loads and deletes a snapshot by its QEMU ID, not by its name (the
// qcow2 tag): restoring or deleting a Snapshot passes on the ID of the one
// with that name.
func TestRestoreAndDeleteSnapshot_byTheIDOfTheName(t *testing.T) {
	home := t.TempDir()
	t.Setenv("LIMA_HOME", home)
	work := stoppedMachine(t, home, "work", goldenLimaYAML(t))
	lima := &fakeSnapshots{list: []driver.Snapshot{
		{ID: "1", Tag: "base"},
		{ID: "2", Tag: "clean"},
		{ID: "3", Tag: "not a cago name"},
	}}
	rt := &Runtime{VMType: "qemu", MountType: "reverse-sshfs", snapshotter: lima}
	clean, err := domain.ParseSnapshotName("clean")
	assert.NilError(t, err)

	assert.NilError(t, rt.ApplySnapshot(t.Context(), work, clean))
	assert.NilError(t, rt.DeleteSnapshot(t.Context(), work, clean))
	assert.DeepEqual(t, lima.loaded, []string{"2"})
	assert.DeepEqual(t, lima.deleted, []string{"2"})
}

// A name no snapshot has is not found; one that several have (Lima allows
// it, Cago never takes one) is refused rather than guessed at.
func TestRestoreAndDeleteSnapshot_missingOrRepeatedName(t *testing.T) {
	home := t.TempDir()
	t.Setenv("LIMA_HOME", home)
	work := stoppedMachine(t, home, "work", goldenLimaYAML(t))
	lima := &fakeSnapshots{list: []driver.Snapshot{
		{ID: "1", Tag: "twice"},
		{ID: "2", Tag: "base"},
		{ID: "3", Tag: "twice"},
	}}
	rt := &Runtime{VMType: "qemu", MountType: "reverse-sshfs", snapshotter: lima}
	missing, err := domain.ParseSnapshotName("missing")
	assert.NilError(t, err)
	twice, err := domain.ParseSnapshotName("twice")
	assert.NilError(t, err)

	ops := map[string]func(context.Context, domain.MachineName, domain.SnapshotName) error{
		"restore": rt.ApplySnapshot,
		"delete":  rt.DeleteSnapshot,
	}
	for op, run := range ops {
		err := run(t.Context(), work, missing)
		assert.Assert(t, errors.Is(err, domain.ErrNotFound), "%s: got %v", op, err)

		err = run(t.Context(), work, twice)
		assert.Assert(t, err != nil, op)
		assert.Assert(t, !errors.Is(err, domain.ErrNotFound), "%s: got %v", op, err)
		assert.Assert(t, strings.Contains(err.Error(), "twice") && strings.Contains(err.Error(), "1, 3"), "%s: got %v", op, err)
		shared, ok := errors.AsType[*domain.SnapshotNameSharedError](err)
		assert.Assert(t, ok, "%s: got %v", op, err)
		assert.Equal(t, shared.Machine, work)
		assert.Equal(t, shared.Snapshot, twice)
		assert.DeepEqual(t, shared.IDs, []string{"1", "3"})
	}
	assert.Equal(t, len(lima.loaded)+len(lima.deleted), 0, "nothing is restored or deleted")
}
