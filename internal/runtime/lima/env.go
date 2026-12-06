// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package lima

import "path/filepath"

// Env is the environment Lima must see, set before any Lima code runs: its
// instances (LIMA_HOME, the Machines' disks) and its download cache
// (LIMA_CACHE_HOME, the images) both live in Cago's storage directory, apart
// from any Lima the user installed.
func Env(storageDir string) map[string]string {
	return map[string]string{
		"LIMA_HOME":       filepath.Join(storageDir, "lima"),
		"LIMA_CACHE_HOME": filepath.Join(storageDir, "images"),
	}
}

// QEMUDir is where the QEMU that comes with Cago lies, next to cagod: on
// Windows, a build with fixes Cago needs (docs/ARCHITECTURE.md §4).
func QEMUDir(binDir string) string {
	return filepath.Join(binDir, "qemu")
}

// PathWithQEMU puts Cago's QEMU first on path. Lima runs qemu-system-* and
// qemu-img found on PATH, and QEMU loads its DLLs and firmware from beside
// itself, so no other QEMU on the host is used.
func PathWithQEMU(binDir, path string) string {
	if path == "" {
		return QEMUDir(binDir)
	}
	return QEMUDir(binDir) + string(filepath.ListSeparator) + path
}
