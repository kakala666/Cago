// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"context"
	"strings"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/i18n/reason"
)

// Snapshot is one Snapshot of a Machine.
type Snapshot struct {
	Name string `json:"name"`
	// Created is when it was taken, in milliseconds since the epoch; 0 when
	// the runtime does not say.
	Created int64 `json:"created"`
}

// SnapshotService serves the Snapshots of Machines. cagod takes, restores
// and deletes them only while the Machine is stopped, and only once it has
// started once: the errors say so (code machine-state).
type SnapshotService struct {
	b *Backend
}

// NewSnapshotService returns the snapshot service on b.
func NewSnapshotService(b *Backend) *SnapshotService { return &SnapshotService{b: b} }

// List lists the named Machine's Snapshots, in cagod's order.
func (s *SnapshotService) List(ctx context.Context, machine string) ([]Snapshot, error) {
	c, err := s.b.client(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := c.ListSnapshots(ctx, &cagov1.ListSnapshotsRequest{Machine: machine})
	if err != nil {
		return nil, s.b.uiErrorAbout(err, machine)
	}
	out := make([]Snapshot, 0, len(resp.GetSnapshots()))
	for _, sn := range resp.GetSnapshots() {
		out = append(out, Snapshot{Name: sn.GetName(), Created: sn.GetCreatedUnix() * 1000})
	}
	return out, nil
}

// Create takes a Snapshot of the named Machine's disk. An invalid or taken
// name fails with field "name".
func (s *SnapshotService) Create(ctx context.Context, machine, name string) error {
	c, err := s.b.client(ctx)
	if err != nil {
		return err
	}
	_, err = c.CreateSnapshot(context.WithoutCancel(ctx), &cagov1.CreateSnapshotRequest{Machine: machine, Snapshot: name})
	if err == nil {
		return nil
	}
	code, _ := reason.Code(err)
	if code == "already-exists" || strings.HasPrefix(code, "snapshot-name/") {
		e := s.b.uiErrorAbout(err, name)
		e.Field = "name"
		return e
	}
	return s.b.uiErrorAbout(err, machine)
}

// Restore rolls the named Machine's disk back to a Snapshot. The host
// directories it mounts are not affected; its synced Mounts start again from
// the host's copy at its next start.
func (s *SnapshotService) Restore(ctx context.Context, machine, name string) error {
	c, err := s.b.client(ctx)
	if err != nil {
		return err
	}
	_, err = c.RestoreSnapshot(context.WithoutCancel(ctx), &cagov1.RestoreSnapshotRequest{Machine: machine, Snapshot: name})
	return s.snapshotError(err, name)
}

// Delete removes a Snapshot of the named Machine.
func (s *SnapshotService) Delete(ctx context.Context, machine, name string) error {
	c, err := s.b.client(ctx)
	if err != nil {
		return err
	}
	_, err = c.DeleteSnapshot(context.WithoutCancel(ctx), &cagov1.DeleteSnapshotRequest{Machine: machine, Snapshot: name})
	return s.snapshotError(err, name)
}

// snapshotError is err about the named Snapshot, nil if there is none: the
// UI names only Snapshots of a Machine it shows, so one missing is the
// Snapshot.
func (s *SnapshotService) snapshotError(err error, name string) error {
	if err == nil {
		return nil
	}
	return s.b.uiErrorAbout(err, name)
}
