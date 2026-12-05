// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain

import "path"

// GuestWorkdir picks the directory a command runs in inside the Machine: the
// path matching the host's current directory if it lies in a Mount, otherwise
// the Workspace, otherwise the home directory. mounts are the combined Mounts.
func GuestWorkdir(hostCwd HostPath, mounts []Mount, workspace GuestPath) GuestPath {
	for _, m := range mounts {
		if rel, ok := hostCwd.RelativeTo(m.Host); ok {
			return GuestPath{value: path.Join(m.Target.value, rel)}
		}
	}
	if workspace != (GuestPath{}) {
		return workspace
	}
	return GuestPath{value: GuestHome}
}
