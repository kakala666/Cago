// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
)

// Layer is the part of a Machine's or an Identity's configuration that is
// combined when the Machine runs: environment variables, Mounts and scripts.
type Layer struct {
	Env              map[string]string
	Secrets          []string // names of environment variables kept in the host credential store
	Mounts           []Mount
	ProvisionScripts []Script // run once, after the Machine is created
	StartupScripts   []Script // run every time the Machine starts
}

// Combined is the result of combining an Identity with a Machine.
type Combined struct {
	Env              map[string]string
	Secrets          map[string]SecretOrigin // Secret name → whose credential store entry holds the value
	Mounts           []Mount
	ProvisionScripts []Script
	StartupScripts   []Script
}

// SecretOrigin tells whether a Secret's value belongs to the Identity or the Machine.
type SecretOrigin string

// Secret origins.
const (
	FromIdentity SecretOrigin = "identity"
	FromMachine  SecretOrigin = "machine"
	// FromProxy is the password of a Machine's proxy (owner: the Machine,
	// name: ProxyPasswordName). Unlike the others it is never given to the
	// Machine: only the host side uses it to reach the proxy.
	FromProxy SecretOrigin = "proxy"
)

// ProxyPasswordName is the name of the proxy password Secret.
const ProxyPasswordName = "password"

// EnvConflictError reports a name that is both a plain variable and a Secret in one layer.
type EnvConflictError struct {
	Name string
}

func (e *EnvConflictError) Error() string {
	return fmt.Sprintf("%s is both an environment variable and a secret", e.Name)
}

// Mount makes a host directory available inside a Machine.
type Mount struct {
	Host     HostPath
	Target   GuestPath
	Writable bool
	// Sync keeps a copy inside the Machine, synchronized both ways with the
	// host directory, instead of sharing the directory (ADR-0013).
	Sync bool
}

// MountConflictReason is a stable code explaining why Mounts cannot be combined.
type MountConflictReason string

// Reasons Mounts cannot be combined.
const (
	MountDuplicate   MountConflictReason = "duplicate"   // two Mounts in one layer share a target
	MountOverlapping MountConflictReason = "overlapping" // one Mount is nested inside another and they disagree
)

// MountConflictError reports Mounts that cannot be combined.
type MountConflictError struct {
	Reason MountConflictReason
	Target GuestPath
	Other  GuestPath // for MountOverlapping: the target of the enclosing Mount
}

func (e *MountConflictError) Error() string {
	if e.Reason == MountOverlapping {
		return fmt.Sprintf("mount at %s overlaps mount at %s with a different host directory or access", e.Target, e.Other)
	}
	return fmt.Sprintf("mount conflict at %s: %s", e.Target, e.Reason)
}

// Script is a user-written Provision Script or Startup Script.
type Script struct {
	Content string
	AsRoot  bool // run as root instead of the default user
}

// Combine merges the Identity bound to a Machine (nil if none) with the
// Machine's own configuration. The Machine takes precedence.
func Combine(identity *Layer, machine Layer) (Combined, error) {
	env, secrets, err := combineEnv(identity, machine)
	if err != nil {
		return Combined{}, err
	}
	mounts, err := combineMounts(identity, machine)
	if err != nil {
		return Combined{}, err
	}
	combined := Combined{Env: env, Secrets: secrets, Mounts: mounts}
	if identity != nil {
		combined.ProvisionScripts = append(combined.ProvisionScripts, identity.ProvisionScripts...)
		combined.StartupScripts = append(combined.StartupScripts, identity.StartupScripts...)
	}
	combined.ProvisionScripts = append(combined.ProvisionScripts, machine.ProvisionScripts...)
	combined.StartupScripts = append(combined.StartupScripts, machine.StartupScripts...)
	return combined, nil
}

// combineEnv merges plain variables and Secrets; on the same name, the
// Machine's entry (plain or Secret) replaces the Identity's.
func combineEnv(identity *Layer, machine Layer) (env map[string]string, secrets map[string]SecretOrigin, err error) {
	env = map[string]string{}
	secrets = map[string]SecretOrigin{}
	apply := func(l Layer, origin SecretOrigin) error {
		for _, name := range l.Secrets {
			if _, ok := l.Env[name]; ok {
				return &EnvConflictError{Name: name}
			}
		}
		for name, value := range l.Env {
			env[name] = value
			delete(secrets, name)
		}
		for _, name := range l.Secrets {
			secrets[name] = origin
			delete(env, name)
		}
		return nil
	}
	if identity != nil {
		if err := apply(*identity, FromIdentity); err != nil {
			return nil, nil, err
		}
	}
	if err := apply(machine, FromMachine); err != nil {
		return nil, nil, err
	}
	return env, secrets, nil
}

// combineMounts returns the Machine's Mounts plus the Identity's Mounts whose
// target the Machine does not override, sorted by target.
func combineMounts(identity *Layer, machine Layer) ([]Mount, error) {
	byTarget := map[string]Mount{}
	if identity != nil {
		if err := addMounts(byTarget, identity.Mounts); err != nil {
			return nil, err
		}
	}
	if err := addMounts(byTarget, machine.Mounts); err != nil {
		return nil, err
	}
	mounts := slices.Collect(maps.Values(byTarget))
	slices.SortFunc(mounts, func(a, b Mount) int { return cmp.Compare(a.Target.String(), b.Target.String()) })
	kept, err := collapseNested(mounts)
	if err != nil {
		return nil, err
	}
	return kept, checkSyncedMounts(kept)
}

// collapseNested drops a Mount nested inside another when it is redundant:
// its host path is the matching subdirectory of the outer Mount's host path
// and both have the same access. Any other nesting is an error, because the
// runtime does not support overlapping Mounts. mounts must be sorted by target.
func collapseNested(mounts []Mount) ([]Mount, error) {
	var kept []Mount
	for _, m := range mounts {
		outer, rel, nested := enclosing(kept, m)
		if !nested {
			kept = append(kept, m)
			continue
		}
		if !m.Host.Equal(outer.Host.Join(rel)) || m.Writable != outer.Writable || m.Sync != outer.Sync {
			return nil, &MountConflictError{Reason: MountOverlapping, Target: m.Target, Other: outer.Target}
		}
	}
	return kept, nil
}

// enclosing finds the Mount in mounts whose target strictly contains m's target.
func enclosing(mounts []Mount, m Mount) (Mount, string, bool) {
	for _, outer := range mounts {
		if rel, ok := m.Target.relativeTo(outer.Target); ok {
			return outer, rel, true
		}
	}
	return Mount{}, "", false
}

// addMounts adds one layer's Mounts to byTarget, replacing Mounts from earlier
// layers with the same target. Two Mounts within the layer may not share a target.
func addMounts(byTarget map[string]Mount, layer []Mount) error {
	seen := map[string]bool{}
	for _, m := range layer {
		key := m.Target.String()
		if seen[key] {
			return &MountConflictError{Reason: MountDuplicate, Target: m.Target}
		}
		seen[key] = true
		byTarget[key] = m
	}
	return nil
}
