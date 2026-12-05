// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package qemu

// probeWHPXNested: WHPX exists only on Windows.
func probeWHPXNested() whpxNested {
	return whpxNested{PropertyKnown: true}
}
