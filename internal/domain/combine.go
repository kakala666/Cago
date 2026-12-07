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

// Owner is whose configuration a layer is: a Machine's or an Identity's.
type Owner string

// The owners of a layer.
const (
	OwnedByMachine  Owner = "machine"
	OwnedByIdentity Owner = "identity"
)

// Entry locates a value in the configuration: the Index-th entry, from 0,
// of a list in Owner's layer. The zero value, with no Owner, locates nothing.
type Entry struct {
	Owner Owner
	Index int
}

// Known reports whether the Entry locates a value.
func (e Entry) Known() bool { return e.Owner != "" }

// EnvConflictError reports a name that is both a plain variable and a Secret in one layer.
type EnvConflictError struct {
	Name string
	// At is the Secret's entry in its layer's Secrets, if known.
	At Entry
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

// MountConflictError reports Mounts that cannot be combined: the one at
// Target, and the other one at Other (the same target, for MountDuplicate).
// When only one of them is the Machine's, it is the one at Target.
type MountConflictError struct {
	Reason MountConflictReason
	Target GuestPath
	Other  GuestPath
	// At and OtherAt are where the two are in their layers' Mounts.
	At, OtherAt Entry
	// Identity names the Identity, when one of the two is its Mount.
	Identity string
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
	return combine(identity, machine, OwnedByMachine)
}

// combine is Combine, with machine the layer of owner: the Machine's, or
// the Identity's when it is checked on its own.
func combine(identity *Layer, machine Layer, owner Owner) (Combined, error) {
	env, secrets, err := combineEnv(identity, machine, owner)
	if err != nil {
		return Combined{}, err
	}
	mounts, err := combineMounts(identity, machine, owner)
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
func combineEnv(identity *Layer, machine Layer, owner Owner) (env map[string]string, secrets map[string]SecretOrigin, err error) {
	env = map[string]string{}
	secrets = map[string]SecretOrigin{}
	apply := func(l Layer, origin SecretOrigin) error {
		for i, name := range l.Secrets {
			if _, ok := l.Env[name]; ok {
				at := Entry{Owner: owner, Index: i}
				if origin == FromIdentity {
					at.Owner = OwnedByIdentity
				}
				return &EnvConflictError{Name: name, At: at}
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
func combineMounts(identity *Layer, machine Layer, owner Owner) ([]Mount, error) {
	byTarget := map[string]placedMount{}
	if identity != nil {
		if err := addMounts(byTarget, identity.Mounts, OwnedByIdentity); err != nil {
			return nil, err
		}
	}
	if err := addMounts(byTarget, machine.Mounts, owner); err != nil {
		return nil, err
	}
	mounts := slices.Collect(maps.Values(byTarget))
	slices.SortFunc(mounts, func(a, b placedMount) int { return cmp.Compare(a.Target.String(), b.Target.String()) })
	kept, err := collapseNested(mounts)
	if err != nil {
		return nil, err
	}
	if err := checkSyncedMounts(kept); err != nil {
		return nil, err
	}
	out := make([]Mount, len(kept))
	for i, m := range kept {
		out[i] = m.Mount
	}
	return out, nil
}

// placedMount is a Mount and where it is written.
type placedMount struct {
	Mount
	at Entry
}

// collapseNested drops a Mount nested inside another when it is redundant:
// its host path is the matching subdirectory of the outer Mount's host path
// and both have the same access. Any other nesting is an error, because the
// runtime does not support overlapping Mounts. mounts must be sorted by target.
func collapseNested(mounts []placedMount) ([]placedMount, error) {
	var kept []placedMount
	for _, m := range mounts {
		outer, rel, nested := enclosing(kept, m)
		if !nested {
			kept = append(kept, m)
			continue
		}
		if !m.Host.Equal(outer.Host.Join(rel)) || m.Writable != outer.Writable || m.Sync != outer.Sync {
			if m.at.Owner == OwnedByIdentity && outer.at.Owner != OwnedByIdentity {
				m, outer = outer, m // the Machine's first
			}
			return nil, &MountConflictError{
				Reason: MountOverlapping, Target: m.Target, Other: outer.Target, At: m.at, OtherAt: outer.at,
			}
		}
	}
	return kept, nil
}

// enclosing finds the Mount in mounts whose target strictly contains m's target.
func enclosing(mounts []placedMount, m placedMount) (placedMount, string, bool) {
	for _, outer := range mounts {
		if rel, ok := m.Target.relativeTo(outer.Target); ok {
			return outer, rel, true
		}
	}
	return placedMount{}, "", false
}

// addMounts adds owner's Mounts to byTarget, replacing Mounts from earlier
// layers with the same target. Two Mounts within the layer may not share a target.
func addMounts(byTarget map[string]placedMount, layer []Mount, owner Owner) error {
	seen := map[string]int{}
	for i, m := range layer {
		key := m.Target.String()
		if first, ok := seen[key]; ok {
			return &MountConflictError{
				Reason: MountDuplicate, Target: m.Target, Other: m.Target,
				At: Entry{Owner: owner, Index: i}, OtherAt: Entry{Owner: owner, Index: first},
			}
		}
		seen[key] = i
		byTarget[key] = placedMount{Mount: m, at: Entry{Owner: owner, Index: i}}
	}
	return nil
}
