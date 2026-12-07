// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain

import (
	"fmt"
	"strings"
	"time"
)

// SnapshotName identifies a Snapshot of a Machine. It follows the Machine name
// syntax and is normalized to lowercase.
type SnapshotName struct {
	value string
}

// SnapshotNameError reports an invalid Snapshot name.
type SnapshotNameError struct {
	Input  string
	Reason MachineNameReason
}

func (e *SnapshotNameError) Error() string {
	return fmt.Sprintf("invalid snapshot name %q: %s", e.Input, e.Reason)
}

// ParseSnapshotName validates and normalizes a Snapshot name.
func ParseSnapshotName(s string) (SnapshotName, error) {
	if reason := nameSyntaxProblem(s); reason != "" {
		return SnapshotName{}, &SnapshotNameError{Input: s, Reason: reason}
	}
	return SnapshotName{value: strings.ToLower(s)}, nil
}

// String returns the normalized name.
func (n SnapshotName) String() string { return n.value }

// SnapshotNameSharedError reports a Snapshot name that several snapshots of
// a Machine share: QEMU allows it, Cago never takes one so, and which one
// is meant is not guessed.
type SnapshotNameSharedError struct {
	Machine  MachineName
	Snapshot SnapshotName
	// IDs are the QEMU IDs of the snapshots with the name.
	IDs []string
}

func (e *SnapshotNameSharedError) Error() string {
	return fmt.Sprintf("machine %s has %d snapshots named %s (QEMU IDs %s); remove all but one with qemu-img snapshot -d",
		e.Machine, len(e.IDs), e.Snapshot, strings.Join(e.IDs, ", "))
}

// Snapshot is a saved disk state of a Machine (see GLOSSARY.md).
type Snapshot struct {
	Name    SnapshotName
	Created time.Time
	// Note is what the user wrote about it when taking it, one line; empty
	// if nothing. Cago keeps it, not the runtime.
	Note string
}
