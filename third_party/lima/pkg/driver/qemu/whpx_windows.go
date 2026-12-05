// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package qemu

import (
	"sync"
	"unsafe"

	"github.com/sirupsen/logrus"
	"golang.org/x/sys/windows"
)

var (
	winHvPlatform           = windows.NewLazySystemDLL("WinHvPlatform.dll")
	whvGetCapability        = winHvPlatform.NewProc("WHvGetCapability")
	whvCreatePartition      = winHvPlatform.NewProc("WHvCreatePartition")
	whvDeletePartition      = winHvPlatform.NewProc("WHvDeletePartition")
	whvGetPartitionProperty = winHvPlatform.NewProc("WHvGetPartitionProperty")
)

const (
	whvCapabilityCodeProcessorFeaturesBanks      = 0x1006
	whvPartitionPropertyCodeNestedVirtualization = 0x0004
	whvEUnknownProperty                          = 0x80370302
	// whvProcessorFeatures1NestedVirtSupport is the NestedVirtSupport bit of
	// WHV_PROCESSOR_FEATURES1 (Bank1).
	whvProcessorFeatures1NestedVirtSupport = 1 << 6
)

// probeWHPXNested asks the Windows Hypervisor Platform about nested
// virtualization, once. It creates an empty partition (no memory, no
// processors) to read the property, and deletes it. Anything that fails is
// reported as unaffected, so QEMU runs as it would without the probe.
var probeWHPXNested = sync.OnceValue(func() whpxNested {
	if err := winHvPlatform.Load(); err != nil {
		return whpxNested{PropertyKnown: true}
	}
	// WHV_PROCESSOR_FEATURES_BANKS: BanksCount, Reserved0 (UINT32 each), then Bank0, Bank1.
	var banks [4]uint64
	var written uint32
	if r, _, _ := whvGetCapability.Call(whvCapabilityCodeProcessorFeaturesBanks,
		uintptr(unsafe.Pointer(&banks[0])), unsafe.Sizeof(banks), uintptr(unsafe.Pointer(&written))); r != 0 {
		return whpxNested{PropertyKnown: true}
	}
	host := whpxNested{Supported: banks[2]&whvProcessorFeatures1NestedVirtSupport != 0, PropertyKnown: true}
	if !host.Supported {
		return host
	}

	var partition uintptr
	if r, _, _ := whvCreatePartition.Call(uintptr(unsafe.Pointer(&partition))); r != 0 {
		return host
	}
	defer whvDeletePartition.Call(partition) //nolint:errcheck // nothing to do if it fails
	var prop [256]byte                       // >= sizeof(WHV_PARTITION_PROPERTY)
	r, _, _ := whvGetPartitionProperty.Call(partition, whvPartitionPropertyCodeNestedVirtualization,
		uintptr(unsafe.Pointer(&prop[0])), unsafe.Sizeof(prop), uintptr(unsafe.Pointer(&written)))
	host.PropertyKnown = uint32(r) != whvEUnknownProperty
	logrus.Debugf("WHPX nested virtualization: supported=%v, partition property known=%v", host.Supported, host.PropertyKnown)
	return host
})
