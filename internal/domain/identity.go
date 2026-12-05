// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain

import (
	"fmt"
	"strings"
)

// IdentityName identifies an Identity. It follows the Machine name syntax and
// is normalized to lowercase, but has no reserved words.
type IdentityName struct {
	value string
}

// IdentityNameError reports an invalid Identity name.
type IdentityNameError struct {
	Input  string
	Reason MachineNameReason
}

func (e *IdentityNameError) Error() string {
	return fmt.Sprintf("invalid identity name %q: %s", e.Input, e.Reason)
}

// ParseIdentityName validates and normalizes an Identity name.
func ParseIdentityName(s string) (IdentityName, error) {
	if reason := nameSyntaxProblem(s); reason != "" {
		return IdentityName{}, &IdentityNameError{Input: s, Reason: reason}
	}
	return IdentityName{value: strings.ToLower(s)}, nil
}

// String returns the normalized name.
func (n IdentityName) String() string { return n.value }

// Identity is a named set of configuration and credentials brought into the
// Machines bound to it (see GLOSSARY.md).
type Identity struct {
	Name  IdentityName
	Layer Layer
	Git   GitConfig
	SSH   SSHConfig
}

// GitConfig is the git user configured inside the Machine.
type GitConfig struct {
	UserName string
	Email    string
}

// SSHConfig says which SSH keys the Machine may use through ssh-agent
// forwarding. Private keys never enter the Machine as files (ADR-0007).
type SSHConfig struct {
	Keys      []HostPath // private keys loaded into a Cago-run agent for this Identity
	HostAgent bool       // forward the host's own ssh-agent instead
}

// Validate checks the Identity's own layer for conflicts.
func (i Identity) Validate() error {
	_, err := Combine(nil, i.Layer)
	return err
}
