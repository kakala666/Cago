// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"fmt"

	"github.com/kakala666/cago/internal/domain"
)

// MachineStateError reports an operation the Machine's current status does not allow.
type MachineStateError struct {
	Machine string
	Status  Status
	Need    string
}

func (e *MachineStateError) Error() string {
	return fmt.Sprintf("machine %s is %s; %s", e.Machine, e.Status, e.Need)
}

// CreateSnapshot saves the disk of a stopped Machine.
func (s *Service) CreateSnapshot(ctx context.Context, machine, snapshot string) error {
	return s.withStoppedSnapshot(ctx, machine, snapshot, ChangeCreated, s.d.Runtime.CreateSnapshot)
}

// RestoreSnapshot rolls a stopped Machine's disk back to a Snapshot. Mounted
// host directories are not affected.
func (s *Service) RestoreSnapshot(ctx context.Context, machine, snapshot string) error {
	return s.withStoppedSnapshot(ctx, machine, snapshot, ChangeRestored, s.d.Runtime.ApplySnapshot)
}

// DeleteSnapshot removes a Snapshot of a stopped Machine.
func (s *Service) DeleteSnapshot(ctx context.Context, machine, snapshot string) error {
	return s.withStoppedSnapshot(ctx, machine, snapshot, ChangeDeleted, s.d.Runtime.DeleteSnapshot)
}

// ListSnapshots lists a Machine's Snapshots.
func (s *Service) ListSnapshots(ctx context.Context, machine string) ([]domain.Snapshot, error) {
	m, err := s.load(machine)
	if err != nil {
		return nil, err
	}
	return s.d.Runtime.ListSnapshots(ctx, m.Name)
}

// withStoppedSnapshot runs a snapshot operation after checking the names and
// that the Machine exists and is stopped: with Mounts, the runtime only
// snapshots stopped VMs, and a never-started Machine has no disk yet. Once
// op succeeds, it publishes the change.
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
	status, err := s.d.Runtime.Status(ctx, m.Name)
	if err != nil {
		return err
	}
	switch status {
	case StatusStopped:
		if err := op(ctx, m.Name, snap); err != nil {
			return err
		}
		s.events.publish(Event{Machine: m.Name.String(), Snapshot: &SnapshotChange{Name: snap.String(), Change: change}})
		return nil
	case StatusNotCreated:
		return &MachineStateError{Machine: m.Name.String(), Status: status, Need: "start it once before taking snapshots"}
	default:
		return &MachineStateError{Machine: m.Name.String(), Status: status, Need: "stop it first"}
	}
}
