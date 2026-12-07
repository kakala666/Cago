// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/kakala666/cago/internal/domain"
)

// MachineStateError reports an operation the Machine's current status does not allow.
type MachineStateError struct {
	Machine string
	Status  Status
	Need    string
}

func (e *MachineStateError) Error() string {
	if e.Status == StatusNotCreated {
		return fmt.Sprintf("machine %s has never been started; %s", e.Machine, e.Need)
	}
	return fmt.Sprintf("machine %s is %s; %s", e.Machine, e.Status, e.Need)
}

// SnapshotNoteError reports a Snapshot taken whose note could not be saved.
type SnapshotNoteError struct {
	Machine, Snapshot string
	Err               error
}

func (e *SnapshotNoteError) Error() string {
	return fmt.Sprintf("snapshot %s of machine %s was taken, but its note could not be saved: %v", e.Snapshot, e.Machine, e.Err)
}

func (e *SnapshotNoteError) Unwrap() error { return e.Err }

// CreateSnapshot saves the disk of a stopped Machine, with a note about it:
// one line (field "note"), the spaces around it dropped; empty for none. It
// returns the Snapshot as taken. When the Snapshot is taken but its note
// cannot be saved, it fails with SnapshotNoteError.
func (s *Service) CreateSnapshot(ctx context.Context, machine, snapshot, note string) (domain.Snapshot, error) {
	note = strings.TrimSpace(note)
	if err := domain.CheckText("note", note); err != nil {
		return domain.Snapshot{}, err
	}
	var taken domain.Snapshot
	err := s.withStoppedSnapshot(ctx, machine, snapshot, ChangeCreated,
		func(ctx context.Context, name domain.MachineName, snap domain.SnapshotName) error {
			if err := s.d.Runtime.CreateSnapshot(ctx, name, snap); err != nil {
				return err
			}
			taken = domain.Snapshot{Name: snap, Note: note}
			// Set even when empty: a note left from an earlier Snapshot of
			// that name is not this one's.
			if err := s.d.Store.SetSnapshotNote(name, snap, note); err != nil && note != "" {
				return &SnapshotNoteError{Machine: name.String(), Snapshot: snap.String(), Err: err}
			}
			return nil
		})
	return taken, err
}

// RestoreSnapshot rolls a stopped Machine's disk back to a Snapshot. Mounted
// host directories are not affected.
func (s *Service) RestoreSnapshot(ctx context.Context, machine, snapshot string) error {
	return s.withStoppedSnapshot(ctx, machine, snapshot, ChangeRestored, s.d.Runtime.ApplySnapshot)
}

// DeleteSnapshot removes a Snapshot of a stopped Machine, and its note.
func (s *Service) DeleteSnapshot(ctx context.Context, machine, snapshot string) error {
	return s.withStoppedSnapshot(ctx, machine, snapshot, ChangeDeleted,
		func(ctx context.Context, name domain.MachineName, snap domain.SnapshotName) error {
			if err := s.d.Runtime.DeleteSnapshot(ctx, name, snap); err != nil {
				return err
			}
			// A note left behind does no harm: it is not listed, and a
			// Snapshot taken again under the name replaces it.
			_ = s.d.Store.SetSnapshotNote(name, snap, "")
			return nil
		})
}

// ListSnapshots lists a Machine's Snapshots with their notes; none for a
// Machine never started, which has no disk yet. Notes that cannot be read
// leave the Snapshots listed without them.
func (s *Service) ListSnapshots(ctx context.Context, machine string) ([]domain.Snapshot, error) {
	m, err := s.load(machine)
	if err != nil {
		return nil, err
	}
	snaps, err := s.d.Runtime.ListSnapshots(ctx, m.Name)
	if err != nil || len(snaps) == 0 {
		return snaps, err
	}
	notes, err := s.d.Store.SnapshotNotes(m.Name)
	if err != nil {
		return snaps, nil //nolint:nilerr // the Snapshots stand without their notes
	}
	for i := range snaps {
		snaps[i].Note = notes[snaps[i].Name]
	}
	return snaps, nil
}

// withStoppedSnapshot runs a snapshot operation after checking the names and
// that the Machine exists and is stopped: with Mounts, the runtime only
// snapshots stopped VMs, and a never-started Machine has no disk yet. The
// operations on one Machine's Snapshots run one at a time, so that its
// notes follow them. Once op succeeds, it publishes the change.
func (s *Service) withStoppedSnapshot(ctx context.Context, machine, snapshot string, change Change,
	op func(context.Context, domain.MachineName, domain.SnapshotName) error,
) error {
	m, err := s.load(machine)
	if err != nil {
		return err
	}
	snap, err := domain.ParseSnapshotName(snapshot)
	if err != nil {
		return err
	}
	defer s.configs.lock("snapshots/" + m.Name.String())()
	status, err := s.d.Runtime.Status(ctx, m.Name)
	if err != nil {
		return err
	}
	switch status {
	case StatusStopped:
		err := op(ctx, m.Name, snap)
		if _, noteLost := errors.AsType[*SnapshotNoteError](err); err == nil || noteLost {
			s.events.publish(Event{Machine: m.Name.String(), Snapshot: &SnapshotChange{Name: snap.String(), Change: change}})
		}
		return err
	case StatusNotCreated:
		if change != ChangeCreated {
			// It has no disk yet, so no Snapshot to restore or delete.
			return domain.NotFound(domain.SnapshotEntry, snap.String())
		}
		return &MachineStateError{Machine: m.Name.String(), Status: status, Need: "start it once before taking snapshots"}
	default:
		return &MachineStateError{Machine: m.Name.String(), Status: status, Need: "stop it first"}
	}
}
