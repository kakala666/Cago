// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/kakala666/cago/internal/atomicfile"
	"github.com/kakala666/cago/internal/domain"
)

// notesFile holds the notes of a Machine's Snapshots, by Snapshot name, in
// the Machine's directory beside machine.yaml: a note is not configuration,
// so writing one does not change the Machine's version. It goes with the
// Machine's directory when the Machine is deleted.
const notesFile = "snapshot-notes.json"

// SnapshotNotes reads the notes of the named Machine's Snapshots, by
// Snapshot name; none if it has none, or no directory. It may hold notes of
// Snapshots that no longer exist.
func (s *Store) SnapshotNotes(name domain.MachineName) (map[domain.SnapshotName]string, error) {
	raw, err := s.readNotes(name)
	if err != nil {
		return nil, err
	}
	notes := make(map[domain.SnapshotName]string, len(raw))
	for k, v := range raw {
		n, err := domain.ParseSnapshotName(k)
		if err != nil || v == "" {
			continue // edited by hand
		}
		notes[n] = v
	}
	return notes, nil
}

// SetSnapshotNote sets the note of a Snapshot of the named Machine; an
// empty note removes it, and the file once it holds none. It fails with
// ErrNotFound if the Machine has no directory: a note never brings back a
// deleted Machine. The caller serializes the changes of one Machine's notes.
func (s *Store) SetSnapshotNote(name domain.MachineName, snap domain.SnapshotName, note string) error {
	dir := s.path("machines", name.String())
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		return domain.NotFound(domain.MachineEntry, name.String())
	}
	raw, err := s.readNotes(name)
	if err != nil {
		return err
	}
	if note == "" {
		if _, ok := raw[snap.String()]; !ok {
			return nil
		}
		delete(raw, snap.String())
	} else {
		raw[snap.String()] = note
	}
	path := s.path("machines", name.String(), notesFile)
	if len(raw) == 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	data, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(path, append(data, '\n'))
}

func (s *Store) readNotes(name domain.MachineName) (map[string]string, error) {
	data, err := atomicfile.ReadFile(s.path("machines", name.String(), notesFile))
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	raw := map[string]string{}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("%s of %s: %w", notesFile, name, err)
	}
	return raw, nil
}
