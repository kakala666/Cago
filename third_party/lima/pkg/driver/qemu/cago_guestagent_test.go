// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// (Cago) Tests for reaching the guest agent the way Cago provides.

package qemu

import (
	"context"
	"net"
	"testing"

	"gotest.tools/v3/assert"
)

func TestCagoReachesTheGuestAgentItsOwnWay(t *testing.T) {
	// Not in parallel: the dialer is process-wide, as in cago-supervisor.
	server, client := net.Pipe()
	defer server.Close()
	SetCagoGuestAgentDialer(func(context.Context) (net.Conn, error) { return client, nil })
	defer SetCagoGuestAgentDialer(nil)

	// On Windows the driver would otherwise use virtio-serial.
	l := &LimaQemuDriver{virtioPort: "io.lima-vm.guest_agent.0"}
	assert.Equal(t, l.guestAgentPort(), "", "the guest agent must listen on its socket, not a serial port")
	assert.Assert(t, !l.ForwardGuestAgent(t.Context()), "no ssh command forwards its socket")

	conn, kind, err := l.GuestAgentConn(t.Context())
	assert.NilError(t, err)
	assert.Equal(t, conn, client)
	assert.Equal(t, kind, "cago")
}

func TestWithoutCagoTheDriverIsUnchanged(t *testing.T) {
	l := &LimaQemuDriver{virtioPort: "io.lima-vm.guest_agent.0"}
	assert.Equal(t, l.guestAgentPort(), "io.lima-vm.guest_agent.0")
	assert.Assert(t, !l.ForwardGuestAgent(t.Context()))

	l = &LimaQemuDriver{}
	assert.Assert(t, l.ForwardGuestAgent(t.Context()), "Linux hosts forward its socket over SSH")
}
