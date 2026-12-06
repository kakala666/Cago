// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// (Cago) Tests for connecting the network card to Cago's network stack.

package qemu

import (
	"strings"
	"testing"

	"gotest.tools/v3/assert"
)

func TestTheNetworkCardHasNoWayOutButCagosNetworkStack(t *testing.T) {
	netdev := defaultNetdev("127.0.0.1", 60022, "/run/cago/net.sock")
	assert.Equal(t, netdev, "stream,id=net0,server=off,addr.type=unix,addr.path=/run/cago/net.sock")
	// slirp ("user") would be a second, unfiltered way out (ADR-0003).
	assert.Assert(t, !strings.Contains(netdev, "user"), netdev)
	assert.Assert(t, !strings.Contains(netdev, "hostfwd"), netdev)
}

func TestWithoutCagosNetworkStackTheCardUsesSlirp(t *testing.T) {
	netdev := defaultNetdev("127.0.0.1", 60022, "")
	assert.Assert(t, strings.HasPrefix(netdev, "user,id=net0,"), netdev)
	assert.Assert(t, strings.Contains(netdev, "hostfwd=tcp:127.0.0.1:60022-:22"), netdev)
}
