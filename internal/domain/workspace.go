// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain

import "fmt"

// WorkspaceError reports a Workspace that is not inside any Mount.
type WorkspaceError struct {
	Workspace GuestPath
}

func (e *WorkspaceError) Error() string {
	return fmt.Sprintf("workspace %s is not inside any mount", e.Workspace)
}

// ValidateWorkspace checks that the Workspace (if any; the zero GuestPath means
// none) is a Mount target or lies inside one. mounts are the combined Mounts.
func ValidateWorkspace(workspace GuestPath, mounts []Mount) error {
	if workspace == (GuestPath{}) {
		return nil
	}
	for _, m := range mounts {
		if _, inside := workspace.relativeTo(m.Target); inside || workspace == m.Target {
			return nil
		}
	}
	return &WorkspaceError{Workspace: workspace}
}

// WorkspaceMount returns the Mount holding the Workspace, for keeping as a
// synchronized copy: not if there is no Workspace, if another Mount lies
// inside or around that Mount, or if it covers the home directory (starting
// a sync empties the Machine's copy).
func WorkspaceMount(workspace GuestPath, mounts []Mount) (Mount, bool) {
	if workspace == (GuestPath{}) {
		return Mount{}, false
	}
	holder := -1
	for i, m := range mounts {
		if _, inside := workspace.relativeTo(m.Target); inside || workspace == m.Target {
			holder = i
			break
		}
	}
	if holder < 0 {
		return Mount{}, false
	}
	target := mounts[holder].Target
	home := GuestPath{value: GuestHome}
	if _, holdsHome := home.relativeTo(target); holdsHome || target == home {
		return Mount{}, false
	}
	for i, m := range mounts {
		if i == holder {
			continue
		}
		_, inside := m.Target.relativeTo(target)
		_, around := target.relativeTo(m.Target)
		if inside || around || m.Target == target {
			return Mount{}, false
		}
	}
	return mounts[holder], true
}
