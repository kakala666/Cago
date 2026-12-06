// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

//go:build integration

package platform_test

import (
	"os"
	"path/filepath"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/platform"
)

// TestHostChecks_WHPX probes Windows Hypervisor Platform for real: the
// Windows runners run Machines with it, so it is ready.
func TestHostChecks_WHPX(t *testing.T) {
	h, err := platform.DetectHost()
	assert.NilError(t, err)
	checks := h.Check(t.Context())
	assert.Assert(t, len(checks) > 0)
	assert.Equal(t, checks[0].Name, "whpx")
	assert.Equal(t, checks[0].Status, domain.HostCheckPassed, "%s %v", checks[0].Reason, checks[0].Details)
}

// TestCheckCagosQEMU_RealFiles checks a QEMU directory on disk, as cagod does.
func TestCheckCagosQEMU_RealFiles(t *testing.T) {
	h, err := platform.DetectHost()
	assert.NilError(t, err)
	dir := filepath.Join(t.TempDir(), "qemu")
	h = h.WithCagosQEMU(dir)

	assert.Equal(t, h.CheckCagosQEMU().Reason, domain.CagosQEMUMissing, "no directory")

	assert.NilError(t, os.MkdirAll(filepath.Join(dir, "share", "edk2-x86_64-code.fd"), 0o700))
	for _, f := range []string{"qemu-system-x86_64.exe", "qemu-img.exe"} {
		assert.NilError(t, os.WriteFile(filepath.Join(dir, f), nil, 0o600))
	}
	c := h.CheckCagosQEMU()
	assert.Equal(t, c.Reason, domain.CagosQEMUIncomplete, "a directory is not the firmware")
	assert.Equal(t, c.Details["missing"], "share/edk2-x86_64-code.fd")

	assert.NilError(t, os.Remove(filepath.Join(dir, "share", "edk2-x86_64-code.fd")))
	assert.NilError(t, os.WriteFile(filepath.Join(dir, "share", "edk2-x86_64-code.fd"), nil, 0o600))
	assert.Equal(t, h.CheckCagosQEMU().Status, domain.HostCheckPassed)

	checks := h.Check(t.Context())
	assert.Equal(t, checks[len(checks)-1].Name, "cagos-qemu", "Check includes it once it is known")
}
