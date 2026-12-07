// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

//go:build integration

package egress_test

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/egress"
)

// mayPing reports whether the kernel lets this user open an ICMP datagram
// socket, which net.ipv4.ping_group_range decides.
func mayPing() bool {
	fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_DGRAM, syscall.IPPROTO_ICMP)
	if err != nil {
		return false
	}
	syscall.Close(fd)
	return true
}

// skipUnlessPingNotPermitted skips a test that needs a host where this user
// may not ping. CI's Linux job closes net.ipv4.ping_group_range for these
// tests and sets CAGO_TEST_PING_NOT_PERMITTED, under which they must run.
func skipUnlessPingNotPermitted(t *testing.T) {
	t.Helper()
	if !mayPing() {
		return
	}
	assert.Assert(t, os.Getenv("CAGO_TEST_PING_NOT_PERMITTED") == "",
		"CAGO_TEST_PING_NOT_PERMITTED is set, but this user may ping: net.ipv4.ping_group_range takes in one of its groups")
	t.Skip("this user may ping; run with net.ipv4.ping_group_range = 1 0 (as CI does) to test the other case")
}

// When net.ipv4.ping_group_range leaves out all the user's groups, the
// Pinger says so, and where to look.
func TestHostPingerNotPermitted(t *testing.T) {
	skipUnlessPingNotPermitted(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	_, err := egress.HostPinger().Echo(ctx, netip.MustParseAddr("127.0.0.1"), []byte("cago ping"))
	assert.Assert(t, errors.Is(err, egress.ErrPingNotPermitted), "%v", err)
	assert.Assert(t, errors.Is(err, syscall.EACCES) || errors.Is(err, syscall.EPERM), "keeps the kernel's error: %v", err)
	assert.Assert(t, strings.HasPrefix(err.Error(),
		"this user may not send echo requests (on Linux, see net.ipv4.ping_group_range): "), err.Error())
}
