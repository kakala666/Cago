// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// (Cago) cago-supervisor reaches the guest agent's socket itself, over its own
// network stack and SSH connection: not over virtio-serial, which is not
// reliable (lima-vm/lima#2064), nor over a socket forwarded by the ssh
// command, which Windows' ssh cannot do.

package qemu

import (
	"context"
	"net"
	"sync"
)

var (
	cagoMu   sync.Mutex
	cagoDial func(context.Context) (net.Conn, error)
)

// SetCagoGuestAgentDialer makes the driver reach the guest agent with dial;
// nil restores Lima's own ways. Set it before the host agent is created.
func SetCagoGuestAgentDialer(dial func(context.Context) (net.Conn, error)) {
	cagoMu.Lock()
	defer cagoMu.Unlock()
	cagoDial = dial
}

func cagoGuestAgentDialer() func(context.Context) (net.Conn, error) {
	cagoMu.Lock()
	defer cagoMu.Unlock()
	return cagoDial
}

// guestAgentPort is the serial port the guest agent listens on, "" for its
// socket.
func (l *LimaQemuDriver) guestAgentPort() string {
	if cagoGuestAgentDialer() != nil {
		return ""
	}
	return l.virtioPort
}
