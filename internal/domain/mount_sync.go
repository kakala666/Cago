// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain

import "fmt"

// SyncMountError reports a synced Mount that would cover the home directory:
// starting a sync empties the Machine's copy (ADR-0013).
type SyncMountError struct {
	Target GuestPath
	// At is where the Mount is in its layer's Mounts.
	At Entry
	// Identity names the Identity, when the Mount is its.
	Identity string
}

func (e *SyncMountError) Error() string {
	return fmt.Sprintf("mount %s cannot sync: it covers the home directory, which starting a sync would empty", e.Target)
}

// checkSyncedMounts refuses a synced Mount at or above the home directory.
// Nesting needs no check here: collapseNested refuses Mounts nested in one
// that syncs differently.
func checkSyncedMounts(mounts []placedMount) error {
	home := GuestPath{value: GuestHome}
	for _, m := range mounts {
		if !m.Sync {
			continue
		}
		if _, holdsHome := home.relativeTo(m.Target); holdsHome || m.Target == home {
			return &SyncMountError{Target: m.Target, At: m.at}
		}
	}
	return nil
}
