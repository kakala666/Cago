// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package egress_test

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/miekg/dns"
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
	"gvisor.dev/gvisor/pkg/tcpip/transport/icmp"
	"gvisor.dev/gvisor/pkg/tcpip/transport/raw"
	"gvisor.dev/gvisor/pkg/tcpip/transport/tcp"
	"gvisor.dev/gvisor/pkg/tcpip/transport/udp"

	"github.com/kakala666/cago/internal/domain"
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
		TransportProtocols: []stack.TransportProtocolFactory{tcp.NewProtocol, udp.NewProtocol, icmp.NewProtocol4},
		RawFactory:         raw.EndpointFactory{}, // to see the ICMP errors the network sends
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

// attach connects a guest to a new Direct-mode Network that dials with d.
func attach(t *testing.T, d egress.Dialer) (*egress.Network, *stack.Stack) {
	t.Helper()
	return attachMode(t, domain.EgressDirect, d)
}

func attachMode(t *testing.T, mode domain.EgressMode, d egress.Dialer) (*egress.Network, *stack.Stack) {
	t.Helper()
	return attachConfig(t, egress.Config{Mode: mode, Dialer: d})
}

func attachConfig(t *testing.T, cfg egress.Config) (*egress.Network, *stack.Stack) {
	t.Helper()
	return attachThrough(t, cfg, func(c net.Conn) net.Conn { return c })
}

// attachThrough is attachConfig with the guest's end of QEMU's connection
// passed through wrap.
func attachThrough(t *testing.T, cfg egress.Config, wrap func(net.Conn) net.Conn) (*egress.Network, *stack.Stack) {
	t.Helper()
	cfg.GuestMAC = guestMAC
	n, err := egress.New(cfg)
	assert.NilError(t, err)
	t.Cleanup(func() { n.Close() })
	host, inGuest := net.Pipe()
	go func() { _ = n.AcceptQEMU(t.Context(), host) }()
	return n, guest(t, wrap(inGuest))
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

// The ssh-agent address is served inside the network, by the handler given:
// nothing on the host listens for it, and Host Access does not apply. A
// Machine without an agent gets the connection refused.
func TestAgentAddressReachesTheAgentHandler(t *testing.T) {
	t.Parallel()
	for _, mode := range []domain.EgressMode{domain.EgressDirect, domain.EgressOffline} {
		t.Run(string(mode), func(t *testing.T) {
			t.Parallel()
			d := &dialRecorder{}
			_, g := attachConfig(t, egress.Config{Mode: mode, Dialer: d, Agent: func(c net.Conn) {
				defer c.Close()
				_, _ = io.Copy(c, c)
			}})
			c, err := dialFromGuest(t, g, egress.AgentAddr)
			assert.NilError(t, err)
			defer c.Close()
			roundTrip(t, c, "agent request")
			assert.Equal(t, len(d.seen()), 0)
		})
	}
	t.Run("no agent", func(t *testing.T) {
		t.Parallel()
		_, g := attach(t, &dialRecorder{})
		_, err := dialFromGuest(t, g, egress.AgentAddr)
		assert.Assert(t, err != nil)
	})
}

// Host Access: the gateway is the host (host.lima.internal), and the Machine
// reaches only the host ports it is given, in every Egress mode. That traffic
// never goes through the Egress Dialer, so never through a proxy.
func TestHostAccess(t *testing.T) {
	t.Parallel()
	for _, mode := range []domain.EgressMode{domain.EgressDirect, domain.EgressProxy, domain.EgressOffline} {
		t.Run(string(mode), func(t *testing.T) {
			t.Parallel()
			_, allowed, err := net.SplitHostPort(echoServer(t))
			assert.NilError(t, err)
			_, other, err := net.SplitHostPort(echoServer(t))
			assert.NilError(t, err)
			port, err := strconv.Atoi(allowed)
			assert.NilError(t, err)
			d := &dialRecorder{}
			_, g := attachConfig(t, egress.Config{Mode: mode, Dialer: d, HostPorts: []uint16{uint16(port)}})

			c, err := dialFromGuest(t, g, egress.GatewayIP+":"+allowed)
			assert.NilError(t, err)
			defer c.Close()
			roundTrip(t, c, "to the host")

			_, err = dialFromGuest(t, g, egress.GatewayIP+":"+other)
			assert.Assert(t, err != nil, "a host port not given must be refused")
			assert.Equal(t, len(d.seen()), 0)
		})
	}
}

// In the Proxy mode the Machine's DNS answers are stand-in addresses, and a
// connection to one reaches the proxy as the name: the host never resolves
// the Machine's names, and the proxy's own rules for names apply.
func TestProxyModeHandsNamesToTheProxy(t *testing.T) {
	t.Parallel()
	d := &dialRecorder{}
	_, g := attachMode(t, domain.EgressProxy, d)

	ip := lookupA(t, g, "example.test.")
	assert.Assert(t, fakeRange.Contains(ip), "%s is not a stand-in address", ip)
	assert.Assert(t, lookupA(t, g, "Example.TEST.").Equal(ip), "the same name gets the same address")
	assert.Assert(t, !lookupA(t, g, "other.test.").Equal(ip))

	c, err := dialFromGuest(t, g, net.JoinHostPort(ip.String(), "443"))
	assert.NilError(t, err)
	defer c.Close()
	roundTrip(t, c, "by name")
	assert.DeepEqual(t, d.seen(), []string{"tcp example.test:443"})
}

// Nothing but A queries is answered in the Proxy mode, and nothing at all
// offline: other queries would have to be resolved on the host.
func TestDNSOutsideDirectModeNeverAsksTheHost(t *testing.T) {
	t.Parallel()
	_, g := attachMode(t, domain.EgressProxy, &dialRecorder{})
	r := query(t, g, "example.test.", dns.TypeAAAA)
	assert.Equal(t, r.Rcode, dns.RcodeSuccess)
	assert.Equal(t, len(r.Answer), 0, "no IPv6: the stand-in addresses are IPv4")
	assert.Equal(t, query(t, g, "example.test.", dns.TypeTXT).Rcode, dns.RcodeRefused)
	assert.Equal(t, query(t, g, "15.5.168.192.in-addr.arpa.", dns.TypePTR).Rcode, dns.RcodeRefused)

	_, g = attachMode(t, domain.EgressOffline, egress.Offline)
	assert.Equal(t, query(t, g, "example.test.", dns.TypeA).Rcode, dns.RcodeRefused)
}

// UDP (and ICMP) cannot go through an HTTP or SOCKS5 CONNECT proxy, so the
// Proxy and Offline modes drop it; the Direct mode forwards it. To the host,
// UDP follows Host Access like TCP.
func TestUDPOnlyInTheDirectMode(t *testing.T) {
	t.Parallel()
	for mode, wantReply := range map[domain.EgressMode]bool{
		domain.EgressDirect: true, domain.EgressProxy: false, domain.EgressOffline: false,
	} {
		t.Run(string(mode), func(t *testing.T) {
			t.Parallel()
			port, host := udpEchoServer(t)
			n, g := attachConfig(t, egress.Config{Mode: mode, Dialer: &dialRecorder{}, HostPorts: []uint16{port}})
			echoed, how := udpEchoes(t, g, port)
			assert.Equal(t, echoed, wantReply, "%s; %s; %s", how, host(), pathStats(n, g))
		})
	}
	t.Run("a host port not given", func(t *testing.T) {
		t.Parallel()
		port, host := udpEchoServer(t)
		n, g := attachConfig(t, egress.Config{Mode: domain.EgressDirect, Dialer: &dialRecorder{}})
		echoed, how := udpEchoes(t, g, port)
		assert.Assert(t, !echoed, "%s; %s; %s", how, host(), pathStats(n, g))
	})
}

// pathStats describes where datagrams went between the network and the
// guest, so that a lost echo says where it was lost.
func pathStats(n *egress.Network, g *stack.Stack) string {
	e, m := n.StackForTest().Stats(), g.Stats()
	return fmt.Sprintf("network: udp received %d, ip sent %d send errors %d, frames sent %d, arp requests sent %d replies received %d, "+
		"unreachable neighbor lookups %d; "+
		"guest: udp received %d unknown port %d checksum errors %d buffer errors %d malformed %d, ip received %d invalid destination %d, arp replies sent %d; "+
		"forwarders: %+v",
		e.UDP.PacketsReceived.Value(), e.IP.PacketsSent.Value(), e.IP.OutgoingPacketErrors.Value(), e.NICs.Tx.Packets.Value(),
		e.ARP.OutgoingRequestsSent.Value(), e.ARP.RepliesReceived.Value(),
		e.NICs.Neighbor.UnreachableEntryLookups.Value(),
		m.UDP.PacketsReceived.Value(), m.UDP.UnknownPortErrors.Value(), m.UDP.ChecksumErrors.Value(), m.UDP.ReceiveBufferErrors.Value(),
		m.UDP.MalformedPacketsReceived.Value(), m.IP.PacketsReceived.Value(), m.IP.InvalidDestinationAddressesReceived.Value(),
		m.ARP.OutgoingRepliesSent.Value(), n.ForwarderStatsForTest())
}

// udpEchoes sends datagrams to the host's port for 2 seconds and says whether
// one came back, and how it ended. It sends more than one: UDP may drop a
// datagram, as the first one can be while a slow runner sets the forwarding
// up.
func udpEchoes(t *testing.T, g *stack.Stack, port uint16) (echoed bool, how string) {
	t.Helper()
	c, err := gonet.DialUDP(g, nil, &tcpip.FullAddress{NIC: 1, Addr: tcpip.AddrFrom4Slice(net.ParseIP(egress.GatewayIP).To4()), Port: port}, ipv4.ProtocolNumber)
	assert.NilError(t, err)
	defer c.Close()
	start := time.Now()
	sent := 0
	for end := start.Add(2 * time.Second); time.Now().Before(end); {
		if _, err = c.Write([]byte("ping")); err != nil {
			// The stack answered an earlier datagram with port unreachable.
			return false, fmt.Sprintf("refused after %d sent in %v: %v", sent, time.Since(start), err)
		}
		sent++
		assert.NilError(t, c.SetReadDeadline(time.Now().Add(250*time.Millisecond)))
		if _, err = c.Read(make([]byte, 16)); err == nil {
			return true, fmt.Sprintf("echoed after %d sent in %v", sent, time.Since(start))
		}
	}
	return false, fmt.Sprintf("no echo to %d sent in %v", sent, time.Since(start))
}

var fakeRange = func() *net.IPNet {
	_, n, _ := net.ParseCIDR("198.18.0.0/15")
	return n
}()

// udpEchoServer echoes datagrams on a host port. host describes what it saw:
// how many datagrams arrived, from how many addresses (one per forwarding
// socket the network opened), and how many echoes it sent.
func udpEchoServer(t *testing.T) (port uint16, host func() string) {
	t.Helper()
	var lc net.ListenConfig
	pc, err := lc.ListenPacket(t.Context(), "udp", "127.0.0.1:0")
	assert.NilError(t, err)
	t.Cleanup(func() { pc.Close() })
	var mu sync.Mutex
	var arrived, echoed int
	from := map[string]bool{}
	var writeErr error
	go func() {
		buf := make([]byte, 1500)
		for {
			n, addr, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			_, err = pc.WriteTo(buf[:n], addr)
			mu.Lock()
			arrived++
			from[addr.String()] = true
			if err == nil {
				echoed++
			} else {
				writeErr = err
			}
			mu.Unlock()
		}
	}()
	return uint16(pc.LocalAddr().(*net.UDPAddr).Port), func() string {
		mu.Lock()
		defer mu.Unlock()
		return fmt.Sprintf("%d reached the host from %d addresses, %d echoed (last error %v)", arrived, len(from), echoed, writeErr)
	}
}

func query(t *testing.T, g *stack.Stack, name string, qtype uint16) *dns.Msg {
	t.Helper()
	c, err := gonet.DialUDP(g, nil, &tcpip.FullAddress{NIC: 1, Addr: tcpip.AddrFrom4Slice(net.ParseIP(egress.GatewayIP).To4()), Port: 53}, ipv4.ProtocolNumber)
	assert.NilError(t, err)
	defer c.Close()
	assert.NilError(t, c.SetDeadline(time.Now().Add(5*time.Second)))
	m := new(dns.Msg)
	m.SetQuestion(name, qtype)
	conn := &dns.Conn{Conn: c}
	assert.NilError(t, conn.WriteMsg(m))
	r, err := conn.ReadMsg()
	assert.NilError(t, err)
	return r
}

func lookupA(t *testing.T, g *stack.Stack, name string) net.IP {
	t.Helper()
	r := query(t, g, name, dns.TypeA)
	assert.Equal(t, r.Rcode, dns.RcodeSuccess)
	assert.Equal(t, len(r.Answer), 1)
	a, ok := r.Answer[0].(*dns.A)
	assert.Assert(t, ok, "%v", r.Answer[0])
	return a.A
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

func TestDialGuestReachesAGuestPortWithoutAHostPort(t *testing.T) {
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

	c, err := n.DialGuest(t.Context(), 22)
	assert.NilError(t, err)
	defer c.Close()
	roundTrip(t, c, "guest agent, over ssh")
}
