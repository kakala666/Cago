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
	Mounts           []Mount
	ProvisionScripts []Script // run once, after the Machine is created
	StartupScripts   []Script // run every time the Machine starts
}

// Mount makes a host directory available inside a Machine.
type Mount struct {
	Host     HostPath
	Target   GuestPath
	Writable bool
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
func Combine(identity *Layer, machine Layer) (Layer, error) {
	env := map[string]string{}
	if identity != nil {
		maps.Copy(env, identity.Env)
	}
	maps.Copy(env, machine.Env)
	mounts, err := combineMounts(identity, machine)
	if err != nil {
		return Layer{}, err
	}
	combined := Layer{Env: env, Mounts: mounts}
	if identity != nil {
		combined.ProvisionScripts = append(combined.ProvisionScripts, identity.ProvisionScripts...)
		combined.StartupScripts = append(combined.StartupScripts, identity.StartupScripts...)
	}
	combined.ProvisionScripts = append(combined.ProvisionScripts, machine.ProvisionScripts...)
	combined.StartupScripts = append(combined.StartupScripts, machine.StartupScripts...)
	return combined, nil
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
	return collapseNested(mounts)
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
		if !m.Host.Equal(outer.Host.join(rel)) || m.Writable != outer.Writable {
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
