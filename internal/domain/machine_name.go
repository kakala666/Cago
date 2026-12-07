// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Package domain holds Cago's domain model: pure types, validation and
// defaults, with no I/O. See GLOSSARY.md for the vocabulary.
package domain

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// MachineName is the validated, normalized name of a Machine.
type MachineName struct {
	value string
}

// MachineNameReason is a stable code explaining why a Machine name was rejected.
// User-facing messages are produced from it by the presentation layer.
type MachineNameReason string

// Reasons a Machine name can be rejected.
const (
	MachineNameEmpty               MachineNameReason = "empty"
	MachineNameInvalidChar         MachineNameReason = "invalid-char"
	MachineNameMustStartWithLetter MachineNameReason = "must-start-with-letter"
	MachineNameEndsWithHyphen      MachineNameReason = "ends-with-hyphen"
	MachineNameTooLong             MachineNameReason = "too-long"
	MachineNameReserved            MachineNameReason = "reserved"
)

// MaxMachineNameLength is the maximum length of a Machine name. Names appear in
// file paths, host names and command lines, so they are kept short.
const MaxMachineNameLength = 32

// reservedMachineNames are words a Machine cannot be named, because the CLI
// uses (or may later use) them as subcommands of `cago` (ADR-0011).
var reservedMachineNames = map[string]bool{
	"cp": true, "completion": true, "config": true,
	"create": true, "daemon": true, "delete": true, "doctor": true,
	"edit": true, "egress": true, "exec": true, "help": true,
	"identity": true, "image": true, "info": true, "init": true,
	"list": true, "login": true, "logs": true, "ls": true,
	"mount": true, "port": true, "ports": true, "restart": true, "rm": true,
	"run": true, "secret": true, "settings": true, "setup": true, "shell": true, "snapshot": true, "ssh": true,
	"start": true, "status": true, "stop": true, "storage": true, "sync": true, "template": true, "tool": true,
	"update": true, "version": true,
}

// MachineNameError reports an invalid Machine name.
type MachineNameError struct {
	Input  string
	Reason MachineNameReason
}

func (e *MachineNameError) Error() string {
	return fmt.Sprintf("invalid machine name %q: %s", e.Input, e.Reason)
}

// ParseMachineName validates s as a Machine name and returns its normalized form.
func ParseMachineName(s string) (MachineName, error) {
	if reason := nameSyntaxProblem(s); reason != "" {
		return MachineName{}, &MachineNameError{Input: s, Reason: reason}
	}
	name := strings.ToLower(s)
	if reservedMachineNames[name] {
		return MachineName{}, &MachineNameError{Input: s, Reason: MachineNameReserved}
	}
	return MachineName{value: name}, nil
}

// nameSyntaxProblem checks the syntax shared by Machine and Tool names:
// 1-32 ASCII letters, digits or '-', starting with a letter and not ending
// with '-'. Letters of either case are accepted here. It returns "" if valid.
func nameSyntaxProblem(s string) MachineNameReason {
	switch {
	case s == "":
		return MachineNameEmpty
	case len(s) > MaxMachineNameLength:
		return MachineNameTooLong
	}
	for i := range len(s) {
		if !isNameChar(s[i]) {
			return MachineNameInvalidChar
		}
	}
	switch {
	case !isLetter(s[0]):
		return MachineNameMustStartWithLetter
	case s[len(s)-1] == '-':
		return MachineNameEndsWithHyphen
	}
	return ""
}

func isLetter(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}

// isNameChar reports whether c is an ASCII letter, digit or hyphen.
func isNameChar(c byte) bool {
	return isLetter(c) || '0' <= c && c <= '9' || c == '-'
}

// String returns the normalized name.
func (n MachineName) String() string {
	return n.value
}

// ReservedMachineNames returns the words a Machine cannot be named, sorted.
// Every `cago` subcommand must be in this list (ADR-0011).
func ReservedMachineNames() []string {
	return slices.Sorted(maps.Keys(reservedMachineNames))
}
