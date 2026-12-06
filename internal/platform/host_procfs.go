// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

//go:build !windows && !darwin

package platform

import "os"

// availableMemory reads /proc/meminfo.
func availableMemory() (uint64, bool) {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0, false
	}
	free, ok := MemAvailableFromMeminfo(string(data))
	return free.Bytes(), ok
}
