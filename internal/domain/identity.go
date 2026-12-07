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

// UnknownIdentityError reports a Machine bound to an Identity that does not
// exist. It is ErrNotFound, about the Machine's identity field.
type UnknownIdentityError struct {
	Identity IdentityName
}

func (e *UnknownIdentityError) Error() string {
	return fmt.Sprintf("identity %s does not exist", e.Identity)
}

func (e *UnknownIdentityError) Unwrap() error { return ErrNotFound }

// Identity is a named set of configuration and credentials brought into the
// Machines bound to it (see GLOSSARY.md).
type Identity struct {
	Name        IdentityName
	Description string // free text for people, such as "公司账号"; optional
	Layer       Layer
	Git         GitConfig
	SSH         SSHConfig
}

// GitConfig is the git user configured inside the Machine. It is a shortcut
// (ADR-0015): EffectiveLayer turns it into a Provision Script.
type GitConfig struct {
	UserName string
	Email    string
}

// EffectiveLayer is the Identity's layer with its shortcuts turned into
// scripts: the git user, if set, becomes the first Provision Script.
func (i Identity) EffectiveLayer() Layer {
	layer := i.Layer
	if i.Git == (GitConfig{}) {
		return layer
	}
	var b strings.Builder
	b.WriteString("if ! command -v git >/dev/null; then\n" +
		"  echo 'cago: git is not installed; skipping its user name and email' >&2\n  exit 0\nfi\n")
	if i.Git.UserName != "" {
		b.WriteString("git config --global user.name " + shellQuote(i.Git.UserName) + "\n")
	}
	if i.Git.Email != "" {
		b.WriteString("git config --global user.email " + shellQuote(i.Git.Email) + "\n")
	}
	layer.ProvisionScripts = append([]Script{{Content: b.String()}}, i.Layer.ProvisionScripts...)
	return layer
}

// shellQuote quotes s as one word for a POSIX shell.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// SSHConfig says which SSH keys the Machine may use through ssh-agent
// forwarding. Private keys never enter the Machine as files (ADR-0007).
type SSHConfig struct {
	Keys      []HostPath // private keys loaded into a Cago-run agent for this Identity
	HostAgent bool       // forward the host's own ssh-agent instead
}

// Validate checks the Identity's own layer for conflicts.
func (i Identity) Validate() error {
	_, err := combine(nil, i.Layer, OwnedByIdentity)
	return err
}
