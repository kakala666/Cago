// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package store_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/store"
)

func snapshotName(t *testing.T, name string) domain.SnapshotName {
	t.Helper()
	n, err := domain.ParseSnapshotName(name)
	assert.NilError(t, err)
	return n
}

func byName(notes map[domain.SnapshotName]string) map[string]string {
	out := map[string]string{}
	for k, v := range notes {
		out[k.String()] = v
	}
	return out
}

func TestSnapshotNotes_SetReadRemove(t *testing.T) {
	t.Parallel()
	s, root := newStore(t)
	m := machine(t, "work")
	version, err := s.CreateMachine(m, nil)
	assert.NilError(t, err)

	notes, err := s.SnapshotNotes(m.Name)
	assert.NilError(t, err)
	assert.Equal(t, len(notes), 0, "none yet")

	clean, upgrade := snapshotName(t, "clean"), snapshotName(t, "upgrade")
	assert.NilError(t, s.SetSnapshotNote(m.Name, clean, "fresh install"))
	assert.NilError(t, s.SetSnapshotNote(m.Name, upgrade, "before the upgrade, 升级前"))
	notes, err = s.SnapshotNotes(m.Name)
	assert.NilError(t, err)
	assert.DeepEqual(t, byName(notes), map[string]string{"clean": "fresh install", "upgrade": "before the upgrade, 升级前"})

	_, after, err := s.LoadMachineVersion(m.Name)
	assert.NilError(t, err)
	assert.Equal(t, after, version, "notes are not the Machine's configuration")

	assert.NilError(t, s.SetSnapshotNote(m.Name, clean, ""), "an empty note removes it")
	notes, err = s.SnapshotNotes(m.Name)
	assert.NilError(t, err)
	assert.DeepEqual(t, byName(notes), map[string]string{"upgrade": "before the upgrade, 升级前"})

	assert.NilError(t, s.SetSnapshotNote(m.Name, upgrade, ""))
	_, err = os.Stat(filepath.Join(root, "machines", "work", "snapshot-notes.json"))
	assert.Assert(t, errors.Is(err, os.ErrNotExist), "no notes, no file")
	assert.NilError(t, s.SetSnapshotNote(m.Name, upgrade, ""), "removing a note there is not is no error")
}

func TestSnapshotNotes_GoWithTheMachine(t *testing.T) {
	t.Parallel()
	s, root := newStore(t)
	m := machine(t, "work")
	assert.NilError(t, created(s.CreateMachine(m, nil)))
	assert.NilError(t, s.SetSnapshotNote(m.Name, snapshotName(t, "clean"), "fresh"))

	assert.NilError(t, s.DeleteMachine(m.Name))
	_, err := os.Stat(filepath.Join(root, "machines", "work"))
	assert.Assert(t, errors.Is(err, os.ErrNotExist))

	err = s.SetSnapshotNote(m.Name, snapshotName(t, "clean"), "again")
	assert.Assert(t, errors.Is(err, store.ErrNotFound), "no note recreates a deleted Machine's directory: %v", err)
	_, err = os.Stat(filepath.Join(root, "machines", "work"))
	assert.Assert(t, errors.Is(err, os.ErrNotExist))
	notes, err := s.SnapshotNotes(m.Name)
	assert.NilError(t, err)
	assert.Equal(t, len(notes), 0)
}
