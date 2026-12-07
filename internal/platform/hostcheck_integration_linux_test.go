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

// TestHostChecks_Ping: the ping check reads the host's real
// net.ipv4.ping_group_range and tells either way.
func TestHostChecks_Ping(t *testing.T) {
	t.Parallel()
	h, err := platform.DetectHost()
	assert.NilError(t, err)
	var got domain.HostCheck
	for _, c := range h.Check(t.Context()) {
		if c.Name == "ping" {
			got = c
		}
	}
	assert.Assert(t, got.Reason == domain.PingOK || got.Reason == domain.PingNotPermitted, "%+v", got)
}
