// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

//go:build integration

package platform_test

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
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

// TestHostChecks_PingNotPermitted: where net.ipv4.ping_group_range leaves
// out all the user's groups (the kernel's default; CI sets it for this
// test), the check warns, names the range, and says how to allow every group.
func TestHostChecks_PingNotPermitted(t *testing.T) {
	if fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_DGRAM, syscall.IPPROTO_ICMP); err == nil {
		syscall.Close(fd)
		assert.Assert(t, os.Getenv("CAGO_TEST_PING_NOT_PERMITTED") == "",
			"CAGO_TEST_PING_NOT_PERMITTED is set, but this user may ping: net.ipv4.ping_group_range takes in one of its groups")
		t.Skip("this user may ping; run with net.ipv4.ping_group_range = 1 0 (as CI does) to test the other case")
	}
	b, err := os.ReadFile("/proc/sys/net/ipv4/ping_group_range")
	assert.NilError(t, err)
	h, err := platform.DetectHost()
	assert.NilError(t, err)
	var got domain.HostCheck
	for _, c := range h.Check(t.Context()) {
		if c.Name == "ping" {
			got = c
		}
	}
	assert.DeepEqual(t, got, domain.HostCheck{
		Name: "ping", Status: domain.HostCheckWarning, Reason: domain.PingNotPermitted,
		Details: map[string]string{"range": strings.Join(strings.Fields(string(b)), " ")},
		Fix: []domain.HostFix{{
			Label:   "Linux",
			Command: "echo 'net.ipv4.ping_group_range = 0 2147483647' | sudo tee /etc/sysctl.d/90-cago-ping.conf && sudo sysctl --system",
		}},
	})
}
