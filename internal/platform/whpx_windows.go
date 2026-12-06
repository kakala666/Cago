// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"context"
	"encoding/binary"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	winHvPlatform        = windows.NewLazySystemDLL("WinHvPlatform.dll")
	procWHvGetCapability = winHvPlatform.NewProc("WHvGetCapability")
)

// whvCapabilityCodeHypervisorPresent is WHvCapabilityCodeHypervisorPresent.
const whvCapabilityCodeHypervisorPresent = 0

// probeWHPX probes Windows Hypervisor Platform as QEMU does: its API comes
// with the Windows feature, and asks the hypervisor whether it is running.
// It needs no administrator rights, unlike querying the feature itself.
func probeWHPX(context.Context) (WHPXState, error) {
	if err := winHvPlatform.Load(); err != nil {
		return WHPXNotEnabled, nil //nolint:nilerr // no API: the feature is off
	}
	if err := procWHvGetCapability.Find(); err != nil {
		return 0, err
	}
	// WHV_CAPABILITY is a union; HypervisorPresent (a BOOL) is its first
	// member. The buffer is larger than any member.
	var capability [64]byte
	var written uint32
	hr, _, _ := procWHvGetCapability.Call(whvCapabilityCodeHypervisorPresent,
		uintptr(unsafe.Pointer(&capability[0])), uintptr(len(capability)), uintptr(unsafe.Pointer(&written)))
	if int32(hr) < 0 { //nolint:gosec // an HRESULT: negative means failure
		return 0, fmt.Errorf("WHvGetCapability: HRESULT %#08x", uint32(hr)) //nolint:gosec // an HRESULT
	}
	if binary.LittleEndian.Uint32(capability[:4]) == 0 {
		return WHPXNoHypervisor, nil
	}
	return WHPXReady, nil
}
