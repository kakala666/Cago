// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package egress_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	logtest "github.com/sirupsen/logrus/hooks/test"
	"gotest.tools/v3/assert"
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/checksum"
	"gvisor.dev/gvisor/pkg/tcpip/header"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv4"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
	"gvisor.dev/gvisor/pkg/tcpip/transport/icmp"
	"gvisor.dev/gvisor/pkg/waiter"

	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/egress"
)

// icmpSniffer sees the ICMP packets that reach the guest, IP header and all.
type icmpSniffer struct {
	ep    tcpip.Endpoint
	ready chan struct{}
}

func sniffICMP(t *testing.T, g *stack.Stack) *icmpSniffer {
	t.Helper()
	var wq waiter.Queue
	ep, tcpErr := g.NewRawEndpoint(icmp.ProtocolNumber4, ipv4.ProtocolNumber, &wq, true)
	assert.Assert(t, tcpErr == nil, "%v", tcpErr)
	t.Cleanup(ep.Close)
	entry, ready := waiter.NewChannelEntry(waiter.EventIn)
	wq.EventRegister(&entry)
	t.Cleanup(func() { wq.EventUnregister(&entry) })
	return &icmpSniffer{ep: ep, ready: ready}
}

// nextError waits for an ICMP packet that is not an echo reply.
func (s *icmpSniffer) nextError(t *testing.T) header.IPv4 {
	t.Helper()
	limit := time.After(waitLimit)
	for {
		var buf bytes.Buffer
		_, tcpErr := s.ep.Read(&buf, tcpip.ReadOptions{})
		if _, blocked := tcpErr.(*tcpip.ErrWouldBlock); blocked {
			select {
			case <-s.ready:
				continue
			case <-limit:
				assert.Assert(t, false, "no ICMP error reached the guest")
			}
		}
		assert.Assert(t, tcpErr == nil, "%v", tcpErr)
		ip := header.IPv4(buf.Bytes())
		if header.ICMPv4(ip.Payload()).Type() != header.ICMPv4EchoReply {
			return ip
		}
	}
}

// checkICMPError checks that ip is an ICMP error of typ and code from from to
// the guest, quoting (RFC 792) the IP header and first 8 bytes of a packet
// the guest sent to quotedTo with protocol proto. It returns those 8 bytes.
func checkICMPError(t *testing.T, ip header.IPv4, typ header.ICMPv4Type, code header.ICMPv4Code, from, quotedTo string, proto tcpip.TransportProtocolNumber) []byte {
	t.Helper()
	assert.Equal(t, ip.SourceAddress().String(), from)
	assert.Equal(t, ip.DestinationAddress().String(), egress.GuestIP)
	assert.Equal(t, ip.TransportProtocol(), header.ICMPv4ProtocolNumber)
	msg := header.ICMPv4(ip.Payload())
	assert.Equal(t, msg.Type(), typ)
	assert.Equal(t, msg.Code(), code)
	assert.Equal(t, checksum.Checksum(msg, 0), uint16(0xffff), "the ICMP checksum")
	quoted := header.IPv4(msg[header.ICMPv4MinimumSize:])
	assert.Assert(t, len(quoted) >= header.IPv4MinimumSize)
	assert.Equal(t, len(quoted), int(quoted.HeaderLength())+8, "the IP header and 8 bytes")
	assert.Equal(t, quoted.SourceAddress().String(), egress.GuestIP)
	assert.Equal(t, quoted.DestinationAddress().String(), quotedTo)
	assert.Equal(t, quoted.TransportProtocol(), proto)
	return quoted[quoted.HeaderLength():]
}

// warnings lists the warnings logged.
func warnings(hook *logtest.Hook) []string {
	var w []string
	for _, e := range hook.AllEntries() {
		if e.Level <= logrus.WarnLevel {
			w = append(w, e.Message)
		}
	}
	return w
}

func debugLogger() (*logrus.Logger, *logtest.Hook) {
	l, hook := logtest.NewNullLogger()
	l.SetLevel(logrus.DebugLevel)
	return l, hook
}

// A ping the network answers with an ICMP error gets the Machine the same
// error, from the router that reported it, as the host's own ping would
// show; it is an answer, not a failure, so nothing is warned.
func TestPingAnsweredWithAnICMPError(t *testing.T) {
	t.Parallel()
	const pinged = "203.0.113.7"
	for _, tc := range []struct {
		name string
		err  egress.ICMPError
		from string
	}{
		{"port unreachable", egress.ICMPError{Type: 3, Code: 3, From: netip.MustParseAddr("192.168.8.1")}, "192.168.8.1"},
		{"network unreachable", egress.ICMPError{Type: 3, Code: 0, From: netip.MustParseAddr("10.0.0.1")}, "10.0.0.1"},
		{"host unreachable", egress.ICMPError{Type: 3, Code: 1, From: netip.MustParseAddr("10.0.0.1")}, "10.0.0.1"},
		{"protocol unreachable", egress.ICMPError{Type: 3, Code: 2, From: netip.MustParseAddr(pinged)}, pinged},
		{"TTL exceeded", egress.ICMPError{Type: 11, Code: 0, From: netip.MustParseAddr("10.0.0.254")}, "10.0.0.254"},
		{"no reporter known: from the address pinged", egress.ICMPError{Type: 3, Code: 1}, pinged},
		{"a reporter in the Machine's subnet: from the address pinged", egress.ICMPError{Type: 3, Code: 1, From: netip.MustParseAddr("192.168.5.9")}, pinged},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			log, hook := debugLogger()
			p := &fakePinger{answer: func(context.Context, string) (string, error) {
				e := tc.err
				return "", &e
			}}
			n, g := attachConfig(t, egress.WithForwarderOptions(egress.Config{Mode: domain.EgressDirect, Dialer: &dialRecorder{}},
				egress.ForwarderOptions{Pinger: p, Log: log}))
			sniff := sniffICMP(t, g)
			s := openPing(t, g, pinged)
			s.send(t, 7, "probe")

			ip := sniff.nextError(t)
			echo := header.ICMPv4(checkICMPError(t, ip, header.ICMPv4Type(tc.err.Type), header.ICMPv4Code(tc.err.Code),
				tc.from, pinged, header.ICMPv4ProtocolNumber))
			assert.Equal(t, echo.Type(), header.ICMPv4Echo)
			assert.Equal(t, echo.Sequence(), uint16(7))
			_, _, replied := s.recv(t, 100*time.Millisecond)
			assert.Assert(t, !replied, "an echo reply too")

			st := n.ForwarderStatsForTest()
			assert.Equal(t, st.PingICMPErrors, int64(1), "%+v", st)
			assert.Equal(t, st.PingErrors, int64(0), "%+v", st)
			assert.DeepEqual(t, warnings(hook), []string(nil))
		})
	}
}

// A ping the host cannot send at all is a local failure: it is warned, and
// the Machine gets nothing.
func TestPingTheHostCannotSendIsWarned(t *testing.T) {
	t.Parallel()
	log, hook := debugLogger()
	p := &fakePinger{answer: func(context.Context, string) (string, error) {
		return "", errors.New("IcmpSendEcho2: status 11006") // IP_NO_RESOURCES
	}}
	n, g := attachConfig(t, egress.WithForwarderOptions(egress.Config{Mode: domain.EgressDirect, Dialer: &dialRecorder{}},
		egress.ForwarderOptions{Pinger: p, Log: log}))
	s := openPing(t, g, "203.0.113.7")
	s.send(t, 1, "probe")
	eventually(t, "the error is counted", func() bool { return n.ForwarderStatsForTest().PingErrors == 1 })
	assert.Equal(t, len(warnings(hook)), 1)
	assert.Equal(t, n.ForwarderStatsForTest().PingICMPErrors, int64(0))
}

// A ping the host does not let this user send (Linux's
// net.ipv4.ping_group_range) is warned with where to look, and points to
// cago doctor, which tells how to allow it; the Machine gets nothing.
func TestPingNotPermittedIsWarnedWithDoctor(t *testing.T) {
	t.Parallel()
	log, hook := debugLogger()
	p := &fakePinger{answer: func(context.Context, string) (string, error) {
		return "", fmt.Errorf("%w: %w", egress.ErrPingNotPermitted, errors.New("socket: permission denied"))
	}}
	n, g := attachConfig(t, egress.WithForwarderOptions(egress.Config{Mode: domain.EgressDirect, Dialer: &dialRecorder{}},
		egress.ForwarderOptions{Pinger: p, Log: log}))
	s := openPing(t, g, "203.0.113.7")
	s.send(t, 1, "probe")
	eventually(t, "the error is counted", func() bool { return n.ForwarderStatsForTest().PingErrors == 1 })
	assert.DeepEqual(t, warnings(hook), []string{
		"egress: cannot forward the Machine's ping to 203.0.113.7; cago doctor tells how to allow it",
	})
	assert.Equal(t, hook.LastEntry().Data[logrus.ErrorKey].(error).Error(),
		"this user may not send echo requests (on Linux, see net.ipv4.ping_group_range): socket: permission denied")
	_, _, replied := s.recv(t, 100*time.Millisecond)
	assert.Assert(t, !replied)
}

// A UDP session whose destination answered with an ICMP error ends, and the
// Machine's next datagram in it is answered with the same error, from the
// router that reported it; nothing is warned.
func TestUDPAnsweredWithAnICMPError(t *testing.T) {
	t.Parallel()
	log, hook := debugLogger()
	peer := newUDPPeer(t)
	n, g := attachConfig(t, egress.WithForwarderOptions(
		egress.Config{Mode: domain.EgressDirect, Dialer: &dialRecorder{}, HostPorts: []uint16{peer.port()}},
		egress.ForwarderOptions{Log: log}))
	sniff := sniffICMP(t, g)
	c := dialUDP(t, g, peer.port())
	echo(t, c, "before")

	n.FailUDPSessionsForTest(&egress.ICMPError{Type: 3, Code: 1, From: netip.MustParseAddr("198.51.100.1")})
	eventually(t, "the session ends", func() bool { return n.ForwarderStatsForTest().UDPOpen == 0 })
	_, err := c.Write([]byte("after"))
	assert.NilError(t, err)

	udp := header.UDP(checkICMPError(t, sniff.nextError(t), header.ICMPv4DstUnreachable, header.ICMPv4HostUnreachable,
		"198.51.100.1", egress.GatewayIP, header.UDPProtocolNumber))
	assert.Equal(t, udp.DestinationPort(), peer.port())
	assert.Equal(t, udp.SourcePort(), uint16(c.LocalAddr().(*net.UDPAddr).Port))
	// What the guest's socket makes of it is the guest's business: Linux,
	// as gVisor here, passes host unreachable on only with IP_RECVERR;
	// port unreachable it always does (TestUDPToAPortNobodyListensOnIsRefused).

	st := n.ForwarderStatsForTest()
	assert.Equal(t, st.UDPRefused, int64(1), "%+v", st)
	assert.Equal(t, st.UDPErrors, int64(0), "%+v", st)
	assert.DeepEqual(t, warnings(hook), []string(nil))
}
