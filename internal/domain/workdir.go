// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain

import "path"

// GuestWorkdir picks the directory a command runs in inside the Machine: the
// path matching the host's current directory if it lies in a Mount, otherwise
// the Machine's workdir, otherwise the home directory. mounts are the combined
// Mounts.
func GuestWorkdir(hostCwd HostPath, mounts []Mount, workdir GuestPath) GuestPath {
	for _, m := range mounts {
		if rel, ok := hostCwd.RelativeTo(m.Host); ok {
			return GuestPath{value: path.Join(m.Target.value, rel)}
		}
	}
	if workdir != (GuestPath{}) {
		return workdir
	}
	return GuestPath{value: GuestHome}
}
