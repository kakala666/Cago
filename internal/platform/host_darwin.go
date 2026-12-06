// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package platform

import "os/exec"

// availableMemory runs vm_stat; macOS has no /proc/meminfo.
func availableMemory() (uint64, bool) {
	out, err := exec.Command("/usr/bin/vm_stat").Output()
	if err != nil {
		return 0, false
	}
	free, ok := MemAvailableFromVMStat(string(out))
	return free.Bytes(), ok
}
