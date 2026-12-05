// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package qemu

import "github.com/coreos/go-semver/semver"

// whpxNested (Cago) is what the host's Windows Hypervisor Platform says about
// nested virtualization.
type whpxNested struct {
	// Supported is the NestedVirtSupport bit of the processor features,
	// which QEMU checks before enabling nested virtualization.
	Supported bool
	// PropertyKnown is whether the partition property that enables it
	// exists; Windows 11 22H2 (build 22621) reports Supported but answers
	// WHV_E_UNKNOWN_PROPERTY even to reading it.
	PropertyKnown bool
}

// whpxNestedFirstQEMU is the first QEMU version that enables WHPX nested
// virtualization, and fails to start when that fails
// (https://gitlab.com/qemu-project/qemu/-/work_items/4383).
var whpxNestedFirstQEMU = semver.New("11.0.50")

// whpxUserspaceIRQChip (Cago) reports whether QEMU must run with
// kernel-irqchip=off on this host. QEMU only enables nested virtualization
// with the in-kernel interrupt controller, so leaving that to QEMU avoids the
// failure, at some cost in interrupt-heavy I/O. An unknown version is assumed
// to try: starting slower beats not starting.
func whpxUserspaceIRQChip(host whpxNested, version *semver.Version) bool {
	if !host.Supported || host.PropertyKnown {
		return false
	}
	return version == nil || !version.LessThan(*whpxNestedFirstQEMU)
}
