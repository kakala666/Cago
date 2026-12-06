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
	"github.com/kakala666/cago/internal/workspacesync"
)

// syncStall is how long a Machine's start waits for its first sync to make
// any progress: scanning a large Workspace reports none for a while.
const syncStall = 5 * time.Minute

// ReadOnlyMountError reports a read-only Mount the host cannot share
// read-only: QEMU's virtiofs on Linux, whose virtiofsd shares directories
// writable only.
type ReadOnlyMountError struct {
	Target string
}

func (e *ReadOnlyMountError) Error() string {
	return fmt.Sprintf("mount %s is read-only, which this host does not support yet; make it writable", e.Target)
}

// checkMounts refuses the Mounts the VM cannot share as configured.
func checkMounts(vmType, mountType string, mounts []domain.Mount) error {
	if vmType != "qemu" || mountType != "virtiofs" {
		return nil
	}
	for _, m := range mounts {
		if !m.Writable {
			return &ReadOnlyMountError{Target: m.Target.String()}
		}
	}
	return nil
}

// WorkspaceSync reports the Machine's Workspace sync, nil if it has none.
func (r *Runtime) WorkspaceSync(ctx context.Context, name domain.MachineName) (*app.SyncStatus, error) {
	inst, err := inspect(ctx, name)
	if err != nil || inst == nil {
		return nil, err
	}
	dir := workspacesync.StateDir(inst.Dir)
	settings, err := workspacesync.ReadSettings(dir)
	if err != nil || settings == nil {
		return nil, err
	}
	s, err := workspacesync.ReadStatus(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return &app.SyncStatus{State: "starting"}, nil
	}
	if err != nil {
		return nil, err
	}
	return &app.SyncStatus{
		State: s.State, Progress: s.Progress, Conflicts: s.Conflicts, Problems: s.Problems, Error: s.Error,
	}, nil
}

// workspaceSync returns the Mount to keep as a synchronized copy and how,
// when the host cannot share it fast (enabled) and the Machine allows it.
func workspaceSync(spec app.MachineSpec, enabled bool) (*domain.Mount, *workspacesync.Settings) {
	if !enabled || !spec.Machine.WorkspaceSync {
		return nil, nil
	}
	mount, ok := domain.WorkspaceMount(spec.Machine.Workspace, spec.Combined.Mounts)
	if !ok {
		return nil, nil
	}
	return &mount, &workspacesync.Settings{
		Host:     mount.Host.String(),
		Guest:    mount.Target.String(),
		Writable: mount.Writable,
		Ignores:  workspacesync.DefaultIgnores,
	}
}
