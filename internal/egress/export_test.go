// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package egress

import (
	"time"

	"gvisor.dev/gvisor/pkg/tcpip/stack"
)

// StackForTest is the network's stack, for tests that report its counters.
func (n *Network) StackForTest() *stack.Stack { return n.stack }

// ForwarderOptions are the UDP and ping forwarders' clock, limits and
// Pinger; zero values keep the defaults.
type ForwarderOptions struct {
	Now            func() time.Time
	Pinger         Pinger
	UDPIdle        time.Duration
	UDPMaxSessions int
	PingTimeout    time.Duration
}

// WithForwarderOptions returns cfg with o.
func WithForwarderOptions(cfg Config, o ForwarderOptions) Config {
	cfg.opts = options{now: o.Now, pinger: o.Pinger, udpIdle: o.UDPIdle, udpMaxSessions: o.UDPMaxSessions, pingTimeout: o.PingTimeout}
	return cfg
}

// HostPinger is the host's own Pinger.
func HostPinger() Pinger { return hostPinger{} }

// ForwarderStats is what the forwarders counted.
type ForwarderStats struct {
	FramesDropped                                                                              int64
	UDPOpen, UDPOpened, UDPIdle, UDPEvicted, UDPRefused, UDPDropped, UDPHostDropped, UDPErrors int64
	PingsSent, PingsAnswered, PingsUnanswered, PingsDropped, PingErrors                        int64
}

// ForwarderStatsForTest reads the forwarders' counters.
func (n *Network) ForwarderStatsForTest() ForwarderStats {
	s := &n.stats
	st := ForwarderStats{
		FramesDropped: s.framesDropped.Load(),
		UDPOpened:     s.udpOpened.Load(), UDPIdle: s.udpIdle.Load(), UDPEvicted: s.udpEvicted.Load(),
		UDPRefused: s.udpRefused.Load(), UDPDropped: s.udpDropped.Load(), UDPHostDropped: s.udpHostDropped.Load(),
		UDPErrors: s.udpErrors.Load(),
		PingsSent: s.pingsSent.Load(), PingsAnswered: s.pingsAnswered.Load(), PingsUnanswered: s.pingsUnanswered.Load(),
		PingsDropped: s.pingsDropped.Load(), PingErrors: s.pingErrors.Load(),
	}
	if n.udp != nil {
		st.UDPOpen = int64(n.udp.open())
	}
	return st
}

// ReapForTest closes the UDP sessions idle for the idle timeout, by the
// forwarders' clock, as the network does every quarter of it.
func (n *Network) ReapForTest() { n.udp.reap() }
