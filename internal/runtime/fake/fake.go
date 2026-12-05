// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Package fake is an in-memory app.Runtime for tests: starting a Machine only
// records its spec and marks it running.
package fake

import (
	"context"
	"sync"

	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/domain"
)

// Runtime is an in-memory app.Runtime. It is safe for concurrent use.
type Runtime struct {
	mu       sync.Mutex
	machines map[domain.MachineName]*instance
}

type instance struct {
	status app.Status
	last   app.MachineSpec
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
	r.machines[spec.Machine.Name] = &instance{status: app.StatusRunning, last: spec}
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
