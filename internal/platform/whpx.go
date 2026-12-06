// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"context"

	"github.com/kakala666/cago/internal/domain"
)

// WHPXState is how far Windows Hypervisor Platform (WHPX), which QEMU runs
// Machines with on Windows, is from usable.
type WHPXState int

// WHPX states, as probed through its API (WinHvPlatform.dll).
const (
	// WHPXNotEnabled: the Windows feature is off, so its API is not there.
	WHPXNotEnabled WHPXState = iota
	// WHPXNoHypervisor: the API is there, but the hypervisor is not running:
	// Windows was not restarted since enabling it, the hypervisor is turned
	// off at boot, or virtualization is off in the firmware.
	WHPXNoHypervisor
	// WHPXReady: QEMU can use it.
	WHPXReady
)

// CheckWHPX checks that Windows Hypervisor Platform is enabled and running.
// probe reports its state, or an error if it could not be told.
func CheckWHPX(ctx context.Context, probe func(context.Context) (WHPXState, error)) domain.HostCheck {
	state, err := probe(ctx)
	if err != nil {
		return domain.HostCheck{
			Name: "whpx", Status: domain.HostCheckWarning, Reason: domain.WHPXUnknown,
			Details: map[string]string{"error": err.Error()},
		}
	}
	const admin = "PowerShell (Administrator)"
	switch state {
	case WHPXNotEnabled:
		return domain.HostCheck{
			Name: "whpx", Status: domain.HostCheckFailed, Reason: domain.WHPXNotEnabled,
			Fix: []domain.HostFix{{Label: admin, Command: "Enable-WindowsOptionalFeature -Online -FeatureName HypervisorPlatform -All"}},
		}
	case WHPXNoHypervisor:
		return domain.HostCheck{
			Name: "whpx", Status: domain.HostCheckFailed, Reason: domain.WHPXNoHypervisor,
			Fix: []domain.HostFix{{Label: admin, Command: "bcdedit /set hypervisorlaunchtype auto"}},
		}
	default:
		return domain.HostCheck{Name: "whpx", Status: domain.HostCheckPassed, Reason: domain.WHPXOK}
	}
}
