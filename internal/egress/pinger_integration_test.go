// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

//go:build integration

package egress_test

import (
	"context"
	"net/netip"
	"testing"
	"time"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/egress"
)

// The host's Pinger needs no privileges: run this as an ordinary user (on
// Windows, not as an administrator; on Linux, net.ipv4.ping_group_range must
// take in one of the user's groups, as systemd's default does).
func TestHostPingerPingsLocalhost(t *testing.T) {
	t.Parallel()
	p := egress.HostPinger()
	for _, data := range []string{"cago ping", ""} {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		reply, err := p.Echo(ctx, netip.MustParseAddr("127.0.0.1"), []byte(data))
		cancel()
		assert.NilError(t, err)
		assert.Equal(t, string(reply), data)
	}
}

// Nothing answers in TEST-NET-1 (RFC 5737): the Pinger gives up when its
// context does, with no reply.
func TestHostPingerGivesUpWithoutAReply(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := egress.HostPinger().Echo(ctx, netip.MustParseAddr("192.0.2.1"), []byte("anyone?"))
	assert.Assert(t, err != nil)
	assert.Assert(t, time.Since(start) < 5*time.Second, "gave up after %v", time.Since(start))
}
