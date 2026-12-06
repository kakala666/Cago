// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

//go:build integration

package platform_test

import (
	"runtime"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/platform"
)

// TestDetectHost reads the real host settings; it only checks they are usable.
func TestDetectHost(t *testing.T) {
	h, err := platform.DetectHost()
	assert.NilError(t, err)
	assert.Assert(t, h.HomeDir().String() != "")
	free, known := h.AvailableMemory()
	if runtime.GOOS != "darwin" {
		assert.Assert(t, known && free.Bytes() > 0, "available memory is read on Windows and Linux")
	}
	t.Logf("language=%q timezone=%q home=%q free=%s", h.Language(), h.Timezone(), h.HomeDir(), free)
}

// TestHostChecks runs the real Host Checks: the hosts integration tests run
// on can run Machines, so none fails.
func TestHostChecks(t *testing.T) {
	h, err := platform.DetectHost()
	assert.NilError(t, err)
	checks := h.Check(t.Context())
	for _, c := range checks {
		t.Logf("%s: %s %s %v", c.Name, c.Status, c.Reason, c.Details)
		assert.Assert(t, c.Status != domain.HostCheckFailed, "%s: %s %v", c.Name, c.Reason, c.Details)
	}
	if runtime.GOOS == "linux" {
		// The CI host has QEMU, KVM the user can open (as QEMU does), and
		// gnome-keyring's Secret Service on the session bus.
		assert.Equal(t, statusOf(checks, "qemu"), domain.HostCheckPassed)
		assert.Equal(t, statusOf(checks, "kvm"), domain.HostCheckPassed)
		assert.Equal(t, statusOf(checks, "secret-service"), domain.HostCheckPassed)
	}
}

// statusOf is how the named check came out; empty if it did not run.
func statusOf(checks []domain.HostCheck, name string) domain.HostCheckStatus {
	for _, c := range checks {
		if c.Name == name {
			return c.Status
		}
	}
	return ""
}
