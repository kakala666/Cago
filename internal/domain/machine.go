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
	// Image is the Image the Machine is created from; the Golden Image by
	// default.
	Image ImageKind
	// Tools add to the default Tools, or change their versions (ADR-0014).
	Tools []ToolSelection
	// DefaultTools installs the default Tools; on by default.
	DefaultTools bool
	Layer        Layer
	// Workdir is where commands run when the host's current directory lies
	// in no Mount; the zero value means the home directory.
	Workdir   GuestPath
	AutoStart bool          // start together with cagod
	IdleStop  time.Duration // stop after being idle this long; Never by default
}

// NewMachine returns a Machine with default settings: default resources,
// Direct Egress, the host's language and time zone, and no Identity.
func NewMachine(name MachineName) Machine {
	return Machine{
		Name: name, Resources: DefaultResources(), Egress: DirectEgress(),
		Image: GoldenImage, DefaultTools: true,
	}
}

// ToolDuplicateError reports a Tool selected twice: Index, from 0, is the
// second selection.
type ToolDuplicateError struct {
	Tool  string
	Index int
}

func (e *ToolDuplicateError) Error() string {
	return fmt.Sprintf("tool %s is selected twice", e.Tool)
}

// IdleStopError reports an idle stop that is not a duration of zero or more,
// as written (e.g. "30m").
type IdleStopError struct {
	Input string
}

func (e *IdleStopError) Error() string {
	return fmt.Sprintf("invalid idle stop %q: use a duration such as 30m or 2h", e.Input)
}

// Validate checks the Machine on its own. Rules that depend on the bound
// Identity (e.g. Mounts overlapping the Identity's) are checked again when the
// two are combined.
func (m Machine) Validate() error {
	if err := m.Resources.Validate(); err != nil {
		return err
	}
	if err := ValidatePortForwards(m.PortForwards); err != nil {
		return err
	}
	if _, err := Combine(nil, m.Layer); err != nil {
		return err
	}
	seen := map[ToolName]bool{}
	for i, tool := range m.Tools {
		if seen[tool.Name] {
			return &ToolDuplicateError{Tool: tool.Name.value, Index: i}
		}
		seen[tool.Name] = true
	}
	if m.IdleStop < 0 {
		return &IdleStopError{Input: m.IdleStop.String()}
	}
	return nil
}
