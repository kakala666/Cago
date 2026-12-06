// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain

// HostCheckStatus is how one Host Check came out.
type HostCheckStatus string

// Host Check outcomes: a failure keeps Machines from running; a warning does
// not, but something may not work as well as it could.
const (
	HostCheckPassed  HostCheckStatus = "pass"
	HostCheckWarning HostCheckStatus = "warn"
	HostCheckFailed  HostCheckStatus = "fail"
)

// HostCheck is the result of checking one thing the host needs to run
// Machines (`cago doctor`). Clients build localized text from Reason and
// Details, as they do for API errors.
type HostCheck struct {
	Name   string // what was checked, e.g. "qemu"
	Status HostCheckStatus
	// Reason is a stable code for the outcome, e.g. "qemu/too-old".
	Reason string
	// Details are the values the message needs, e.g. "version": "6.2.0".
	Details map[string]string
	// Fix lists commands that fix a warning or failure, for the user to
	// pick the one that matches their system.
	Fix []HostFix
}

// HostFix is a command that fixes a Host Check, and where it applies
// (e.g. "Debian, Ubuntu"). Neither is translated.
type HostFix struct {
	Label   string
	Command string
}
