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
