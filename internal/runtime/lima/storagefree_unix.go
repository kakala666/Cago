// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package lima

import "golang.org/x/sys/unix"

// freeSpace is the space the user can still write on dir's file system.
func freeSpace(dir string) (uint64, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(dir, &st); err != nil {
		return 0, err
	}
	// Bsize is an int64 on Linux, a uint32 on macOS.
	return st.Bavail * uint64(st.Bsize), nil
}
