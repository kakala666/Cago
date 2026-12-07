// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Package fake is an in-memory app.Runtime for tests: starting a Machine only
// records its spec and marks it running.
package fake

import (
	"context"
	"fmt"
	"slices"
	"sync"

	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/domain"
)

// Runtime is an in-memory app.Runtime. It is safe for concurrent use.
type Runtime struct {
	mu        sync.Mutex
	machines  map[domain.MachineName]*instance
	exitCode  int
	handler   ExecHandler
	execErr   error
	ports     map[domain.MachineName][]app.PortStatus
	syncs     map[domain.MachineName][]app.MountSyncStatus
	kept      []string
	moves     [][2]string
	moveErr   error
	plan      app.StorageMovePlan
	planErr   error
	startErr  error
	progress  []app.StartProgress
	meanwhile func()
	changes   []machineChange
	changed   chan struct{} // wakes Watch
	usage     map[domain.MachineName]app.MachineUsage
	usageErr  error
	// snapshotErr fails restores and deletes of Snapshots.
	snapshotErr error
}

type machineChange struct {
	name   domain.MachineName
	change app.MachineChange
}

// Change makes Watch report c for the named Machine, after the changes
// before it. A Change made before Watch runs waits for it.
func (r *Runtime) Change(name domain.MachineName, c app.MachineChange) {
	r.mu.Lock()
	r.changes = append(r.changes, machineChange{name, c})
	r.mu.Unlock()
	select {
	case r.changed <- struct{}{}:
	default:
	}
}

// Watch reports the changes made with Change, in order, until ctx is done.
func (r *Runtime) Watch(ctx context.Context, changed func(domain.MachineName, app.MachineChange)) error {
	for {
		r.mu.Lock()
		pending := r.changes
		r.changes = nil
		r.mu.Unlock()
		for _, c := range pending {
			changed(c.name, c.change)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-r.changed:
		}
	}
}

// PruneImages records which images to keep.
func (r *Runtime) PruneImages(_ context.Context, keep []string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.kept = keep
	return nil
}

// MoveStorage records the move, or fails as FailMoveStorage says.
func (r *Runtime) MoveStorage(_ context.Context, from, to string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.moveErr != nil {
		return r.moveErr
	}
	r.moves = append(r.moves, [2]string{from, to})
	return nil
}

// SetStoragePlan makes PlanStorageMove return plan, or fail with err if
// it is not nil.
func (r *Runtime) SetStoragePlan(plan app.StorageMovePlan, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.plan, r.planErr = plan, err
}

// PlanStorageMove returns what SetStoragePlan set: a rename on the same
// disk, unless set otherwise.
func (r *Runtime) PlanStorageMove(context.Context, string, string) (app.StorageMovePlan, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.planErr != nil {
		return app.StorageMovePlan{}, r.planErr
	}
	if r.plan == (app.StorageMovePlan{}) {
		return app.StorageMovePlan{SameDisk: true}, nil
	}
	return r.plan, nil
}

// FailMoveStorage makes MoveStorage fail with err; nil undoes it.
func (r *Runtime) FailMoveStorage(err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.moveErr = err
}

// SetUsage makes Usage report u for the named Machine, as it is: Started
// included whatever the Machine's status.
func (r *Runtime) SetUsage(name domain.MachineName, u app.MachineUsage) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.usage == nil {
		r.usage = map[domain.MachineName]app.MachineUsage{}
	}
	r.usage[name] = u
}

// FailUsage makes Usage fail with err; nil undoes it.
func (r *Runtime) FailUsage(err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.usageErr = err
}

// Usage returns what SetUsage set, nothing if it was not.
func (r *Runtime) Usage(_ context.Context, name domain.MachineName) (app.MachineUsage, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.usageErr != nil {
		return app.MachineUsage{}, r.usageErr
	}
	return r.usage[name], nil
}

// Moves returns the storage moves so far, each from and to.
func (r *Runtime) Moves() [][2]string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.moves
}

// KeptImages returns what the last PruneImages kept.
func (r *Runtime) KeptImages() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.kept
}

// ExecHandler simulates a command run through Exec and returns its exit code.
type ExecHandler func(command []string, stdio app.ExecIO) int

type instance struct {
	status    app.Status
	last      app.MachineSpec
	lastExec  ExecCall
	snapshots []domain.Snapshot
}

// ExecCall records a command run through Exec.
type ExecCall struct {
	Workdir domain.GuestPath
	Command []string
}

var _ app.Runtime = (*Runtime)(nil)

// New returns an empty Runtime.
func New() *Runtime {
	return &Runtime{machines: map[domain.MachineName]*instance{}, changed: make(chan struct{}, 1)}
}

// FailStart makes every later Start fail with err, leaving the Machine as it was.
func (r *Runtime) FailStart(err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.startErr = err
}

// ReportOnStart makes every later Start report steps as its progress, before
// it succeeds or fails.
func (r *Runtime) ReportOnStart(steps ...app.StartProgress) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.progress = steps
}

// Meanwhile makes every later Start and Stop call f before they do anything
// else, with the Machine reported broken while f runs: as Lima reports one
// whose host agent is coming up or going away.
func (r *Runtime) Meanwhile(f func()) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.meanwhile = f
}

// during runs the function set with Meanwhile, if any.
func (r *Runtime) during(name domain.MachineName) {
	r.mu.Lock()
	f := r.meanwhile
	if f == nil {
		r.mu.Unlock()
		return
	}
	inst, ok := r.machines[name]
	if !ok {
		inst = &instance{status: app.StatusNotCreated}
		r.machines[name] = inst
	}
	before := inst.status
	inst.status = app.StatusBroken
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		inst.status = before
		if !ok {
			delete(r.machines, name)
		}
		r.mu.Unlock()
	}()
	f()
}

// Start runs the function set with Meanwhile and reports the progress set
// with ReportOnStart, then records spec and marks the Machine running,
// unless FailStart was set.
func (r *Runtime) Start(_ context.Context, spec app.MachineSpec, progress func(app.StartProgress)) error {
	r.during(spec.Machine.Name)
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, p := range r.progress {
		progress(p)
	}
	if r.startErr != nil {
		return r.startErr
	}
	inst, ok := r.machines[spec.Machine.Name]
	if !ok {
		inst = &instance{}
		r.machines[spec.Machine.Name] = inst
	}
	inst.status, inst.last = app.StatusRunning, spec
	return nil
}

// Stop runs the function set with Meanwhile, then marks a created Machine
// stopped.
func (r *Runtime) Stop(_ context.Context, name domain.MachineName) error {
	r.during(name)
	r.mu.Lock()
	defer r.mu.Unlock()
	if inst, ok := r.machines[name]; ok {
		inst.status = app.StatusStopped
	}
	return nil
}

// Delete forgets the Machine.
func (r *Runtime) Delete(_ context.Context, name domain.MachineName) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.machines, name)
	return nil
}

// Status reports the Machine's status.
func (r *Runtime) Status(_ context.Context, name domain.MachineName) (app.Status, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if inst, ok := r.machines[name]; ok {
		return inst.status, nil
	}
	return app.StatusNotCreated, nil
}

// LastSpec returns the spec of the Machine's most recent start.
func (r *Runtime) LastSpec(name domain.MachineName) app.MachineSpec {
	r.mu.Lock()
	defer r.mu.Unlock()
	if inst, ok := r.machines[name]; ok {
		return inst.last
	}
	return app.MachineSpec{}
}

// Exec records the call, then fails as FailExec set, or runs the handler
// set with SetExecHandler, or returns the exit code set with SetExitCode.
func (r *Runtime) Exec(_ context.Context, name domain.MachineName, workdir domain.GuestPath, command []string, stdio app.ExecIO) (int, error) {
	r.mu.Lock()
	inst, ok := r.machines[name]
	if !ok || inst.status != app.StatusRunning {
		r.mu.Unlock()
		return 0, fmt.Errorf("machine %s is not running", name)
	}
	inst.lastExec = ExecCall{Workdir: workdir, Command: slices.Clone(command)}
	handler, code, execErr := r.handler, r.exitCode, r.execErr
	r.mu.Unlock()
	if execErr != nil {
		return 0, execErr
	}
	if handler != nil {
		return handler(command, stdio), nil
	}
	return code, nil
}

// SetExecHandler makes Exec run h.
func (r *Runtime) SetExecHandler(h ExecHandler) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.handler = h
}

// FailExec makes Exec fail with err, as a command that could not run or
// whose session broke.
func (r *Runtime) FailExec(err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.execErr = err
}

// SetExitCode sets the exit code Exec returns.
func (r *Runtime) SetExitCode(code int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.exitCode = code
}

// SetPorts sets the Port Forwards a running Machine reports.
func (r *Runtime) SetPorts(name domain.MachineName, ports []app.PortStatus) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ports = map[domain.MachineName][]app.PortStatus{name: ports}
}

// Ports returns what SetPorts set, while the Machine runs.
func (r *Runtime) Ports(_ context.Context, name domain.MachineName) ([]app.PortStatus, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if inst, ok := r.machines[name]; !ok || inst.status != app.StatusRunning {
		return nil, nil
	}
	return r.ports[name], nil
}

// SetSync sets the sync of the synced Mounts a running Machine reports.
func (r *Runtime) SetSync(name domain.MachineName, status []app.MountSyncStatus) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.syncs = map[domain.MachineName][]app.MountSyncStatus{name: status}
}

// MountSync returns what SetSync set, while the Machine runs.
func (r *Runtime) MountSync(_ context.Context, name domain.MachineName) ([]app.MountSyncStatus, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if inst, ok := r.machines[name]; !ok || inst.status != app.StatusRunning {
		return nil, nil
	}
	return r.syncs[name], nil
}

// LastExec returns the Machine's most recent Exec call.
func (r *Runtime) LastExec(name domain.MachineName) ExecCall {
	r.mu.Lock()
	defer r.mu.Unlock()
	if inst, ok := r.machines[name]; ok {
		return inst.lastExec
	}
	return ExecCall{}
}

// CreateSnapshot records a Snapshot.
func (r *Runtime) CreateSnapshot(_ context.Context, name domain.MachineName, snap domain.SnapshotName) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	inst, ok := r.machines[name]
	if !ok {
		return domain.NotFound(domain.MachineEntry, name.String())
	}
	if slices.ContainsFunc(inst.snapshots, func(s domain.Snapshot) bool { return s.Name == snap }) {
		return fmt.Errorf("snapshot %s: %w", snap, domain.ErrExists)
	}
	inst.snapshots = append(inst.snapshots, domain.Snapshot{Name: snap})
	return nil
}

// FailSnapshots makes every later restore and delete of a Snapshot fail
// with err; nil undoes it.
func (r *Runtime) FailSnapshots(err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.snapshotErr = err
}

// ApplySnapshot checks that the Snapshot exists.
func (r *Runtime) ApplySnapshot(_ context.Context, name domain.MachineName, snap domain.SnapshotName) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.snapshotErr != nil {
		return r.snapshotErr
	}
	if _, err := r.snapshotIndex(name, snap); err != nil {
		return err
	}
	return nil
}

// DeleteSnapshot forgets a Snapshot.
func (r *Runtime) DeleteSnapshot(_ context.Context, name domain.MachineName, snap domain.SnapshotName) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.snapshotErr != nil {
		return r.snapshotErr
	}
	i, err := r.snapshotIndex(name, snap)
	if err != nil {
		return err
	}
	inst := r.machines[name]
	inst.snapshots = slices.Delete(inst.snapshots, i, i+1)
	return nil
}

// ListSnapshots returns the Snapshots in creation order.
func (r *Runtime) ListSnapshots(_ context.Context, name domain.MachineName) ([]domain.Snapshot, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if inst, ok := r.machines[name]; ok {
		return slices.Clone(inst.snapshots), nil
	}
	return nil, nil
}

func (r *Runtime) snapshotIndex(name domain.MachineName, snap domain.SnapshotName) (int, error) {
	inst, ok := r.machines[name]
	if !ok {
		return 0, domain.NotFound(domain.MachineEntry, name.String())
	}
	i := slices.IndexFunc(inst.snapshots, func(s domain.Snapshot) bool { return s.Name == snap })
	if i < 0 {
		return 0, domain.NotFound(domain.SnapshotEntry, snap.String())
	}
	return i, nil
}
