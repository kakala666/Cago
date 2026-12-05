// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package egress_test

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"gotest.tools/v3/assert"
	"gvisor.dev/gvisor/pkg/buffer"
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/adapters/gonet"
	"gvisor.dev/gvisor/pkg/tcpip/header"
	"gvisor.dev/gvisor/pkg/tcpip/link/channel"
	"gvisor.dev/gvisor/pkg/tcpip/link/ethernet"
	"gvisor.dev/gvisor/pkg/tcpip/network/arp"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv4"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
	"gvisor.dev/gvisor/pkg/tcpip/transport/tcp"

	"github.com/kakala666/cago/internal/egress"
)

const guestMAC = "52:55:55:12:34:56"

// dialRecorder is a fake Dialer: it records each dial and answers with an
// echo server, or fails when err is set.
type dialRecorder struct {
	mu    sync.Mutex
	dials []string
	err   error
}

func (d *dialRecorder) DialContext(_ context.Context, network, address string) (net.Conn, error) {
	d.mu.Lock()
	d.dials = append(d.dials, network+" "+address)
	err := d.err
	d.mu.Unlock()
	if err != nil {
		return nil, err
	}
	inside, outside := net.Pipe()
	go func() {
		_, _ = io.Copy(outside, outside) // echo
		outside.Close()
	}()
	return inside, nil
}

func (d *dialRecorder) seen() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string(nil), d.dials...)
}

// guest is a second network stack standing in for the Machine: it speaks
// QEMU's stream protocol (a 4-byte big-endian length before each Ethernet
// frame) over conn, with the address DHCP would give it.
func guest(t *testing.T, conn net.Conn) *stack.Stack {
	t.Helper()
	mac, err := net.ParseMAC(guestMAC)
	assert.NilError(t, err)
	ch := channel.New(256, 1500, tcpip.LinkAddress(mac))
	s := stack.New(stack.Options{
		NetworkProtocols:   []stack.NetworkProtocolFactory{ipv4.NewProtocol, arp.NewProtocol},
		TransportProtocols: []stack.TransportProtocolFactory{tcp.NewProtocol},
	})
	t.Cleanup(func() { s.Close(); conn.Close() })
	nicErr := s.CreateNIC(1, ethernet.New(ch))
	assert.Assert(t, nicErr == nil, "%v", nicErr)
	addr := tcpip.AddrFrom4Slice(net.ParseIP(egress.GuestIP).To4())
	addrErr := s.AddProtocolAddress(1, tcpip.ProtocolAddress{Protocol: ipv4.ProtocolNumber, AddressWithPrefix: addr.WithPrefix()}, stack.AddressProperties{})
	assert.Assert(t, addrErr == nil, "%v", addrErr)
	s.SetRouteTable([]tcpip.Route{{Destination: header.IPv4EmptySubnet, Gateway: tcpip.AddrFrom4Slice(net.ParseIP(egress.GatewayIP).To4()), NIC: 1}})

	go func() { // guest -> network
		for {
			pkt := ch.ReadContext(t.Context())
			if pkt == nil {
				return
			}
			frame := pkt.ToView().AsSlice()
			pkt.DecRef()
			var size [4]byte
			binary.BigEndian.PutUint32(size[:], uint32(len(frame)))
			if _, err := conn.Write(append(size[:], frame...)); err != nil {
				return
			}
		}
	}()
	go func() { // network -> guest
		for {
			var size [4]byte
			if _, err := io.ReadFull(conn, size[:]); err != nil {
				return
			}
			frame := make([]byte, binary.BigEndian.Uint32(size[:]))
			if _, err := io.ReadFull(conn, frame); err != nil {
				return
			}
			pkt := stack.NewPacketBuffer(stack.PacketBufferOptions{Payload: buffer.MakeWithData(frame)})
			ch.InjectInbound(0, pkt)
			pkt.DecRef()
		}
	}()
	return s
}

// attach connects a guest to a new Network that dials with d.
func attach(t *testing.T, d egress.Dialer) (*egress.Network, *stack.Stack) {
	t.Helper()
	n, err := egress.New(egress.Config{Dialer: d, GuestMAC: guestMAC})
	assert.NilError(t, err)
	t.Cleanup(func() { n.Close() })
	host, inGuest := net.Pipe()
	go func() { _ = n.AcceptQEMU(t.Context(), host) }()
	return n, guest(t, inGuest)
}

func dialFromGuest(t *testing.T, s *stack.Stack, addr string) (net.Conn, error) {
	t.Helper()
	ap, err := net.ResolveTCPAddr("tcp", addr)
	assert.NilError(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	return gonet.DialContextTCP(ctx, s, tcpip.FullAddress{NIC: 1, Addr: tcpip.AddrFrom4Slice(ap.IP.To4()), Port: uint16(ap.Port)}, ipv4.ProtocolNumber)
}

func roundTrip(t *testing.T, c net.Conn, msg string) {
	t.Helper()
	assert.NilError(t, c.SetDeadline(time.Now().Add(10*time.Second)))
	_, err := c.Write([]byte(msg))
	assert.NilError(t, err)
	got := make([]byte, len(msg))
	_, err = io.ReadFull(c, got)
	assert.NilError(t, err)
	assert.Equal(t, string(got), msg)
}

func TestGuestConnectionsGoThroughTheDialer(t *testing.T) {
	t.Parallel()
	d := &dialRecorder{}
	_, g := attach(t, d)

	c, err := dialFromGuest(t, g, "203.0.113.10:443")
	assert.NilError(t, err)
	defer c.Close()
	roundTrip(t, c, "hello through the dialer")
	assert.DeepEqual(t, d.seen(), []string{"tcp 203.0.113.10:443"})
}

// The gateway is the host, as with QEMU's slirp: host.lima.internal.
func TestGatewayReachesTheHostLoopback(t *testing.T) {
	t.Parallel()
	d := &dialRecorder{}
	_, g := attach(t, d)

	c, err := dialFromGuest(t, g, egress.GatewayIP+":8080")
	assert.NilError(t, err)
	defer c.Close()
	roundTrip(t, c, "x")
	assert.DeepEqual(t, d.seen(), []string{"tcp 127.0.0.1:8080"})
}

func TestAFailedDialRefusesTheGuestConnection(t *testing.T) {
	t.Parallel()
	d := &dialRecorder{err: errors.New("no route")}
	_, g := attach(t, d)

	start := time.Now()
	_, err := dialFromGuest(t, g, "203.0.113.10:443")
	assert.Assert(t, err != nil, "the guest connection must fail")
	assert.Assert(t, time.Since(start) < 5*time.Second, "refused at once, not timed out: %v", err)
}

func TestExposeForwardsAHostPortIntoTheGuest(t *testing.T) {
	t.Parallel()
	n, g := attach(t, &dialRecorder{})
	ln, err := gonet.ListenTCP(g, tcpip.FullAddress{NIC: 1, Port: 22}, ipv4.ProtocolNumber)
	assert.NilError(t, err)
	defer ln.Close()
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		_, _ = io.Copy(c, c)
		c.Close()
	}()

	hostAddr, err := n.Expose("127.0.0.1:0", 22)
	assert.NilError(t, err)
	var dl net.Dialer
	c, err := dl.DialContext(t.Context(), "tcp", hostAddr)
	assert.NilError(t, err)
	defer c.Close()
	roundTrip(t, c, "ssh-ish")
}
