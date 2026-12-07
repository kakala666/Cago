// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"context"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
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
}

// MachineService serves the Machines.
type MachineService struct {
	b *Backend
}

// NewMachineService returns the machine service on b.
func NewMachineService(b *Backend) *MachineService { return &MachineService{b: b} }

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
			State:    machineState(m.GetStatus()),
			Identity: m.GetIdentity(),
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

func machineState(s cagov1.MachineStatus) MachineState {
	switch s {
	case cagov1.MachineStatus_MACHINE_STATUS_NOT_CREATED:
		return MachineNotCreated
	case cagov1.MachineStatus_MACHINE_STATUS_STOPPED:
		return MachineStopped
	case cagov1.MachineStatus_MACHINE_STATUS_RUNNING:
		return MachineRunning
	case cagov1.MachineStatus_MACHINE_STATUS_BROKEN:
		return MachineBroken
	default:
		return MachineUnknown
	}
}
