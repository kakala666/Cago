// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package lima

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/mountsync"
)

// syncStall is how long a Machine's start waits for its first sync to make
// any progress: scanning a large Mount reports none for a while.
const syncStall = 5 * time.Minute

// ReadOnlyMountError reports a read-only Mount the host cannot share
// read-only: QEMU's virtiofs on Linux, whose virtiofsd shares directories
// writable only.
type ReadOnlyMountError struct {
	Target string
}

func (e *ReadOnlyMountError) Error() string {
	return fmt.Sprintf("mount %s is read-only, which this host cannot share yet; make it writable or synced", e.Target)
}

// checkMounts refuses the Mounts the VM cannot share as configured. Synced
// Mounts are not shared: their copy is mirrored, read-only or not.
func checkMounts(vmType, mountType string, mounts []domain.Mount) error {
	if vmType != "qemu" || mountType != "virtiofs" {
		return nil
	}
	for _, m := range mounts {
		if !m.Writable && !m.Sync {
			return &ReadOnlyMountError{Target: m.Target.String()}
		}
	}
	return nil
}

// MountSync reports the sync of the Machine's synced Mounts, none if it has
// none.
func (r *Runtime) MountSync(ctx context.Context, name domain.MachineName) ([]app.MountSyncStatus, error) {
	inst, err := inspect(ctx, name)
	if err != nil || inst == nil {
		return nil, err
	}
	dir := mountsync.StateDir(inst.Dir)
	mounts, err := mountsync.ReadSettings(dir)
	if err != nil || len(mounts) == 0 {
		return nil, err
	}
	s, err := mountsync.ReadStatus(dir)
	if errors.Is(err, fs.ErrNotExist) {
		var starting []app.MountSyncStatus
		for _, m := range mounts {
			starting = append(starting, app.MountSyncStatus{Target: m.Guest, State: "starting"})
		}
		return starting, nil
	}
	if err != nil {
		return nil, err
	}
	out := make([]app.MountSyncStatus, 0, len(s.Mounts))
	for _, m := range s.Mounts {
		out = append(out, app.MountSyncStatus{
			Target: m.Guest, State: m.State, Progress: m.Progress, Conflicts: m.Conflicts, Problems: m.Problems, Error: m.Error,
		})
	}
	return out, nil
}

// syncSettings returns how to sync the Mounts that keep a synchronized copy
// in the Machine (ADR-0013).
func syncSettings(mounts []domain.Mount) []mountsync.Settings {
	var out []mountsync.Settings
	for _, m := range mounts {
		if !m.Sync {
			continue
		}
		out = append(out, mountsync.Settings{
			Host:     m.Host.String(),
			Guest:    m.Target.String(),
			Writable: m.Writable,
			Ignores:  mountsync.DefaultIgnores,
		})
	}
	return out
}
