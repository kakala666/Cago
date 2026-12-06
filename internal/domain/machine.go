// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain

import (
	"fmt"
	"time"
)

// Never disables idle auto-stop.
const Never time.Duration = 0

// Machine is the configuration of a Machine (see GLOSSARY.md).
type Machine struct {
	Name         MachineName
	DisplayName  string // free-form name shown in the UI
	Identity     *IdentityName
	Resources    Resources
	Egress       Egress
	HostAccess   HostAccess
	PortForwards []PortForward
	Locale       Locale
	Agents       []AgentSelection
	// Image is the Image the Machine is created from; the Golden Image by
	// default.
	Image ImageKind
	// Tools add to the default Tools, or change their versions (ADR-0014).
	Tools []ToolSelection
	// DefaultTools installs the default Tools; on by default.
	DefaultTools bool
	Layer        Layer
	Workspace    GuestPath // zero value: none
	// WorkspaceSync keeps the Workspace's Mount as a synchronized copy where
	// the host cannot share it fast (Windows, ADR-0013). On by default.
	WorkspaceSync bool
	AutoStart     bool          // start together with cagod
	IdleStop      time.Duration // stop after being idle this long; Never by default
}

// NewMachine returns a Machine with default settings: default resources,
// Direct Egress, the host's language and time zone, and no Identity.
func NewMachine(name MachineName) Machine {
	return Machine{
		Name: name, Resources: DefaultResources(), Egress: DirectEgress(),
		Image: GoldenImage, DefaultTools: true, WorkspaceSync: true,
	}
}

// MachineError reports an invalid Machine configuration not covered by a more
// specific error type.
type MachineError struct {
	Problem string
}

func (e *MachineError) Error() string { return "invalid machine: " + e.Problem }

// Validate checks the Machine on its own. Rules that depend on the bound
// Identity (e.g. a Workspace inside an Identity Mount) are checked again when
// the two are combined.
func (m Machine) Validate() error {
	if err := m.Resources.Validate(); err != nil {
		return err
	}
	if err := ValidatePortForwards(m.PortForwards); err != nil {
		return err
	}
	combined, err := Combine(nil, m.Layer)
	if err != nil {
		return err
	}
	if err := ValidateWorkspace(m.Workspace, combined.Mounts); err != nil {
		return err
	}
	seen := map[AgentName]bool{}
	for _, a := range m.Agents {
		if seen[a.Name] {
			return &MachineError{Problem: fmt.Sprintf("agent %s is selected twice", a.Name)}
		}
		seen[a.Name] = true
	}
	if m.IdleStop < 0 {
		return &MachineError{Problem: "idle stop must not be negative"}
	}
	return nil
}
