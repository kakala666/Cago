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
	mu       sync.Mutex
	machines map[domain.MachineName]*instance
	exitCode int
}

type instance struct {
	status   app.Status
	last     app.MachineSpec
	lastExec ExecCall
}

// ExecCall records a command run through Exec.
type ExecCall struct {
	Workdir domain.GuestPath
	Command []string
}

var _ app.Runtime = (*Runtime)(nil)

// New returns an empty Runtime.
func New() *Runtime {
	return &Runtime{machines: map[domain.MachineName]*instance{}}
}

// Start records spec and marks the Machine running.
func (r *Runtime) Start(_ context.Context, spec app.MachineSpec) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	inst, ok := r.machines[spec.Machine.Name]
	if !ok {
		inst = &instance{}
		r.machines[spec.Machine.Name] = inst
	}
	inst.status, inst.last = app.StatusRunning, spec
	return nil
}

// Stop marks a created Machine stopped.
func (r *Runtime) Stop(_ context.Context, name domain.MachineName) error {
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

// Exec records the call and returns the exit code set with SetExitCode.
func (r *Runtime) Exec(_ context.Context, name domain.MachineName, workdir domain.GuestPath, command []string, _ app.ExecIO) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	inst, ok := r.machines[name]
	if !ok || inst.status != app.StatusRunning {
		return 0, fmt.Errorf("machine %s is not running", name)
	}
	inst.lastExec = ExecCall{Workdir: workdir, Command: slices.Clone(command)}
	return r.exitCode, nil
}

// SetExitCode sets the exit code Exec returns.
func (r *Runtime) SetExitCode(code int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.exitCode = code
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
