// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

//go:build integration

package platform_test

import (
	"path/filepath"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/platform"
)

// TestHostChecks_NoSessionBus: on a host without a D-Bus session bus (a
// server logged in over SSH), the real Secret Service check fails and says
// why, rather than letting Secrets fall back to plain files.
func TestHostChecks_NoSessionBus(t *testing.T) {
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path="+filepath.Join(t.TempDir(), "no-bus"))
	h, err := platform.DetectHost()
	assert.NilError(t, err)

	var got domain.HostCheck
	for _, c := range h.Check(t.Context()) {
		if c.Name == "secret-service" {
			got = c
		}
	}
	assert.Equal(t, got.Status, domain.HostCheckFailed)
	assert.Equal(t, got.Reason, domain.SecretServiceNoSessionBus)
	assert.Assert(t, got.Details["error"] != "", "names the cause")
}
