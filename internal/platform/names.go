// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package platform

import "runtime"

// ExeName is the file name of the executable called name on this host:
// name.exe on Windows, name elsewhere.
func ExeName(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

// ArchName is QEMU's and Lima's name for a Go architecture: aarch64 for
// arm64, x86_64 for amd64.
func ArchName(goarch string) string {
	if goarch == "arm64" {
		return "aarch64"
	}
	return "x86_64"
}
