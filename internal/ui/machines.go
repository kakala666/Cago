// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/domain"
)

// MachineState is a Machine's status as the UI shows it.
type MachineState string

// The states of a Machine.
const (
	// MachineNotCreated: configured; its VM is created on the first start.
	MachineNotCreated MachineState = "not-created"
	MachineStopped    MachineState = "stopped"
	MachineRunning    MachineState = "running"
	// MachineBroken: the runtime reports a VM it cannot run as is.
	MachineBroken  MachineState = "broken"
	MachineUnknown MachineState = "unknown"

	// A Machine on its way, in the list and in events.
	MachineStarting MachineState = "starting"
	MachineStopping MachineState = "stopping"
	// Only events report this: a Machine gone.
	MachineDeleted MachineState = "deleted"
)

// MachineRow is one Machine in the machine list.
type MachineRow struct {
	Name     string       `json:"name"`
	Display  string       `json:"display,omitempty"`
	State    MachineState `json:"state"`
	Identity string       `json:"identity,omitempty"`
	// Ports is how many Port Forwards a running Machine has; 0 when it is
	// not running.
	Ports int `json:"ports"`
	// Started is when the running Machine started, in milliseconds since
	// the epoch; unset when it does not run, or cagod does not say.
	Started *int64 `json:"started,omitempty"`
	// DiskUsed is the space, in bytes, the Machine takes on the host's
	// disk, its Snapshots included; it may exceed DiskSize. Unset when
	// cagod cannot tell: unknown, not 0.
	DiskUsed *int64 `json:"diskUsed,omitempty"`
	// DiskSize is the size of its disk, in bytes, as configured.
	DiskSize int64 `json:"diskSize,omitempty"`
	// Tools are the names of the Tools it gets at start, for finding it by
	// one; none from a cagod older than this.
	Tools []string `json:"tools,omitempty"`
	// Progress is how far a start has got, while starting.
	Progress *StartProgress `json:"progress,omitempty"`
	// Failure is why the last start or stop failed.
	Failure *Failure `json:"failure,omitempty"`
	// List leaves Progress and Failure unset: cagod does not keep them. The
	// frontend fills them in from events, keeping the row in one piece.
}

// MachineService serves the Machines.
type MachineService struct {
	b      *Backend
	folder FolderPicker
}

// NewMachineService returns the machine service on b, choosing folders to
// mount with folder.
func NewMachineService(b *Backend, folder FolderPicker) *MachineService {
	return &MachineService{b: b, folder: folder}
}

// List lists the Machines, in cagod's order.
func (s *MachineService) List(ctx context.Context) ([]MachineRow, error) {
	c, err := s.b.client(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := c.ListMachines(ctx, &cagov1.ListMachinesRequest{})
	if err != nil {
		return nil, s.b.uiError(err)
	}
	rows := make([]MachineRow, 0, len(resp.GetMachines()))
	for _, m := range resp.GetMachines() {
		row := MachineRow{
			Name:     m.GetName(),
			Display:  m.GetDisplayName(),
			State:    stateOf(m.GetStatus()),
			Identity: m.GetIdentity(),
			DiskUsed: m.DiskUsed,
			Tools:    m.GetTools(),
		}
		if m.StartedUnix != nil {
			started := m.GetStartedUnix() * 1000
			row.Started = &started
		}
		if size, err := domain.ParseSize(m.GetDisk()); err == nil {
			row.DiskSize = int64(size.Bytes()) //nolint:gosec // a disk's size fits
		}
		if row.State == MachineRunning {
			// A Machine that stopped meanwhile has none: not worth failing
			// the list for.
			if ports, err := c.ListPorts(ctx, &cagov1.ListPortsRequest{Machine: row.Name}); err == nil {
				row.Ports = len(ports.GetPorts())
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// Start starts the named Machine and returns once it runs; MachineStateEvent
// and StartProgressEvent tell how it goes. Leaving the call, as a reloaded
// page does, does not stop the start: closing the UI does.
func (s *MachineService) Start(ctx context.Context, name string) error {
	c, err := s.b.client(ctx)
	if err != nil {
		return err
	}
	_, err = c.StartMachine(context.WithoutCancel(ctx), &cagov1.StartMachineRequest{Name: name})
	if err != nil {
		return s.b.uiErrorAbout(err, name)
	}
	return nil
}

// Stop stops the named Machine and returns once it has stopped, as Start.
func (s *MachineService) Stop(ctx context.Context, name string) error {
	c, err := s.b.client(ctx)
	if err != nil {
		return err
	}
	_, err = c.StopMachine(context.WithoutCancel(ctx), &cagov1.StopMachineRequest{Name: name})
	if err != nil {
		return s.b.uiErrorAbout(err, name)
	}
	return nil
}

// Delete deletes the named Machine: it stops it if it runs, and deletes its
// disk, its Snapshots, its configuration, and its Secrets and proxy
// password; the host directories it mounts stay. When the Machine is gone
// but its Secrets could not be removed, it fails with code secrets-left,
// saying how to remove them by hand.
func (s *MachineService) Delete(ctx context.Context, name string) error {
	c, err := s.b.client(ctx)
	if err != nil {
		return err
	}
	_, err = c.DeleteMachine(context.WithoutCancel(ctx), &cagov1.DeleteMachineRequest{Name: name})
	if err == nil {
		return nil
	}
	uiErr := s.b.uiErrorAbout(err, name)
	switch uiErr.Code {
	case CodeCagodUnavailable, CodeCanceled, "not-found":
		return uiErr
	}
	// cagod deletes the Secrets last: a Machine already gone failed there.
	if _, getErr := c.GetMachineConfig(ctx, &cagov1.GetMachineConfigRequest{Name: name}); status.Code(getErr) == codes.NotFound {
		return &ServiceError{
			Code:    CodeSecretsLeft,
			Message: s.b.printer().T("error.secrets-left", name, uiErr.Message),
		}
	}
	return uiErr
}

// noStatus stands for a state the list never has.
const noStatus cagov1.MachineStatus = -1

// machineStates is each state the UI shows, with how the list
// (MachineStatus) and the events (MachineState) of cagod tell it.
var machineStates = []struct {
	status cagov1.MachineStatus
	event  cagov1.MachineState
	state  MachineState
}{
	{cagov1.MachineStatus_MACHINE_STATUS_NOT_CREATED, cagov1.MachineState_MACHINE_STATE_CREATED, MachineNotCreated},
	{cagov1.MachineStatus_MACHINE_STATUS_STOPPED, cagov1.MachineState_MACHINE_STATE_STOPPED, MachineStopped},
	{cagov1.MachineStatus_MACHINE_STATUS_RUNNING, cagov1.MachineState_MACHINE_STATE_RUNNING, MachineRunning},
	{cagov1.MachineStatus_MACHINE_STATUS_BROKEN, cagov1.MachineState_MACHINE_STATE_BROKEN, MachineBroken},
	{cagov1.MachineStatus_MACHINE_STATUS_STARTING, cagov1.MachineState_MACHINE_STATE_STARTING, MachineStarting},
	{cagov1.MachineStatus_MACHINE_STATUS_STOPPING, cagov1.MachineState_MACHINE_STATE_STOPPING, MachineStopping},
	{noStatus, cagov1.MachineState_MACHINE_STATE_DELETED, MachineDeleted},
}

// stateOf is the state the UI shows for a Machine's state as the list or
// an event tells it; one cagod sends but this UI does not know is unknown.
func stateOf[S cagov1.MachineStatus | cagov1.MachineState](s S) MachineState {
	for _, r := range machineStates {
		if any(r.status) == any(s) || any(r.event) == any(s) {
			return r.state
		}
	}
	return MachineUnknown
}
