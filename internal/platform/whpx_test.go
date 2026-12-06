// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package platform_test

import (
	"context"
	"errors"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/platform"
)

func TestCheckWHPX(t *testing.T) {
	t.Parallel()
	enable := []domain.HostFix{{
		Label:   "PowerShell (Administrator)",
		Command: "Enable-WindowsOptionalFeature -Online -FeatureName HypervisorPlatform -All",
	}}
	launch := []domain.HostFix{{
		Label:   "PowerShell (Administrator)",
		Command: "bcdedit /set hypervisorlaunchtype auto",
	}}
	tests := []struct {
		name        string
		state       platform.WHPXState
		err         error
		wantStatus  domain.HostCheckStatus
		wantReason  domain.HostCheckReason
		wantDetails map[string]string
		wantFix     []domain.HostFix
	}{
		{name: "ready", state: platform.WHPXReady, wantStatus: domain.HostCheckPassed, wantReason: "whpx/ok"},
		{
			// The feature installs WinHvPlatform.dll; without it QEMU has no WHPX.
			name: "not enabled", state: platform.WHPXNotEnabled,
			wantStatus: domain.HostCheckFailed, wantReason: "whpx/not-enabled", wantFix: enable,
		},
		{
			// Enabled but not restarted yet, the hypervisor turned off at boot,
			// or virtualization off in the firmware.
			name: "no hypervisor", state: platform.WHPXNoHypervisor,
			wantStatus: domain.HostCheckFailed, wantReason: "whpx/no-hypervisor", wantFix: launch,
		},
		{
			name: "probe failed", err: errors.New("WHvGetCapability: 0x80004005"),
			wantStatus: domain.HostCheckWarning, wantReason: "whpx/unknown",
			wantDetails: map[string]string{"error": "WHvGetCapability: 0x80004005"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			c := platform.CheckWHPX(t.Context(), func(context.Context) (platform.WHPXState, error) { return tt.state, tt.err })
			assert.Equal(t, c.Name, "whpx")
			assert.Equal(t, c.Status, tt.wantStatus)
			assert.Equal(t, c.Reason, tt.wantReason)
			assert.DeepEqual(t, c.Details, tt.wantDetails)
			assert.DeepEqual(t, c.Fix, tt.wantFix)
		})
	}
}
