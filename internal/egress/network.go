// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Package egress is a Machine's network (ADR-0003): a user-space network
// stack on the host that QEMU's network card connects to, so the Machine has
// no other way out. Every connection the Machine opens is made by a Dialer,
// which is where Egress is enforced.
package egress

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/containers/gvisor-tap-vsock/pkg/services/dhcp"
	"github.com/containers/gvisor-tap-vsock/pkg/services/dns"
	"github.com/containers/gvisor-tap-vsock/pkg/tap"
	"github.com/containers/gvisor-tap-vsock/pkg/types"
	miekgdns "github.com/miekg/dns"
	"github.com/sirupsen/logrus"
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/adapters/gonet"
	"gvisor.dev/gvisor/pkg/tcpip/network/arp"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv4"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
	"gvisor.dev/gvisor/pkg/tcpip/transport/icmp"
	"gvisor.dev/gvisor/pkg/tcpip/transport/tcp"
	"gvisor.dev/gvisor/pkg/tcpip/transport/udp"
	"gvisor.dev/gvisor/pkg/waiter"

	"github.com/kakala666/cago/internal/domain"
)

// The Machine's network, the same as QEMU's slirp gave it, so nothing in
// the guest (Lima's boot scripts, host.lima.internal) has to change.
const (
	Subnet    = "192.168.5.0/24"
	GatewayIP = "192.168.5.2" // the host
	DNSIP     = "192.168.5.3"
	GuestIP   = "192.168.5.15"
	// AgentIP:AgentPort is the ssh-agent, served inside the network itself
	// (Config.Agent): nothing on the host listens for it.
	AgentIP   = "192.168.5.4"
	AgentPort = 6010
	AgentAddr = "192.168.5.4:6010"

	mtu         = 1500
	gatewayMAC  = "5a:94:ef:e4:0c:dd"
	nic         = 1
	dialTimeout = 30 * time.Second
)

// Dialer opens the Machine's outbound connections.
type Dialer interface {
	DialContext(ctx context.Context, network, address string) (net.Conn, error)
}

// Config configures a Network.
type Config struct {
	// Mode is the Machine's Egress mode; empty is Direct.
	Mode domain.EgressMode
	// Dialer makes the Machine's connections beyond the host: a net.Dialer
	// (Direct), ProxyDialer (Proxy) or Offline.
	Dialer Dialer
	// HostPorts are the host's ports the Machine may reach at the gateway
	// (Host Access); every other one is refused.
	HostPorts []uint16
	// Agent serves the Machine's connections to AgentAddr (an ssh-agent);
	// nil refuses them.
	Agent    func(net.Conn)
	GuestMAC string // the MAC address of the Machine's network card

	opts options // tests' clock, limits and Pinger (export_test.go)
}

// Network is one Machine's network.
type Network struct {
	stack  *stack.Stack
	sw     *tap.Switch
	dialer Dialer
	fake   *fakeIPs // Proxy mode: stand-in addresses for names
	host   map[uint16]bool
	agent  func(net.Conn)
	ctx    context.Context
	cancel context.CancelFunc

	// The Direct mode's forwarders; nil in the others.
	udp   *udpForwarder
	ping  *pingForwarder
	stats forwarderStats
	// wg counts the forwarders' goroutines, which Close waits for.
	wg sync.WaitGroup

	mu        sync.Mutex
	listeners []net.Listener
	qemu      map[net.Conn]bool // QEMU's connections, closed with the network
}

// New builds a Machine's network. It serves DHCP (the Machine always gets
// GuestIP) and DNS on the gateway, and forwards the Machine's connections
// through cfg.Dialer.
func New(cfg Config) (*Network, error) {
	if cfg.Dialer == nil {
		return nil, errors.New("egress: no Dialer")
	}
	pool, err := tap.NewIPPool(Subnet)
	if err != nil {
		return nil, err
	}
	if err := pool.Reserve(GatewayIP, gatewayMAC); err != nil {
		return nil, err
	}
	if err := pool.Reserve(GuestIP, cfg.GuestMAC); err != nil {
		return nil, err
	}
	ep, err := tap.NewLinkEndpoint(false, mtu, gatewayMAC, GatewayIP, []string{GatewayIP, DNSIP, AgentIP})
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	o := cfg.opts.withDefaults()
	n := &Network{
		sw: tap.NewSwitch(false), dialer: cfg.Dialer, host: map[uint16]bool{}, agent: cfg.Agent, ctx: ctx, cancel: cancel,
		qemu: map[net.Conn]bool{},
	}
	ep.Connect(n.sw)
	n.sw.Connect(ep)

	s, err := newStack(ep)
	if err != nil {
		cancel()
		return nil, err
	}
	n.stack = s
	for _, p := range cfg.HostPorts {
		n.host[p] = true
	}
	mode := cfg.Mode
	if mode == "" {
		mode = domain.EgressDirect
	}
	if mode == domain.EgressProxy {
		n.fake = newFakeIPs()
	}

	s.SetTransportProtocolHandler(tcp.ProtocolNumber, n.tcpForwarder().HandlePacket)
	if mode == domain.EgressDirect {
		// UDP and ICMP cannot go through a proxy, so only the Direct mode
		// forwards them; otherwise the stack drops them.
		log := newRateLog(o.log, o.now, 10*time.Second)
		n.udp = newUDPForwarder(&n.wg, s, n.host, o, &n.stats, log, newGuestQueue(ctx, &n.wg))
		s.SetTransportProtocolHandler(udp.ProtocolNumber, n.udp.handlePacket(udp.NewForwarder(s, n.udp.handle)))
		n.wg.Go(func() { n.udp.reapEvery(ctx, o.udpIdle/4) })
		n.ping = newPingForwarder(ctx, &n.wg, s, o, &n.stats, log, newGuestQueue(ctx, &n.wg))
		s.SetTransportProtocolHandler(icmp.ProtocolNumber4, n.ping.handle)
	}

	server, err := dhcp.New(&types.Configuration{Subnet: Subnet, GatewayIP: GatewayIP, MTU: mtu}, s, pool)
	if err != nil {
		n.Close()
		return nil, err
	}
	go func() {
		if err := server.Serve(); err != nil && ctx.Err() == nil {
			logrus.WithError(err).Error("egress: DHCP server stopped")
		}
	}()
	for _, ip := range []string{GatewayIP, DNSIP} {
		if err := n.serveDNS(ip, mode); err != nil {
			n.Close()
			return nil, err
		}
	}
	return n, nil
}

func newStack(ep stack.LinkEndpoint) (*stack.Stack, error) {
	s := stack.New(stack.Options{
		NetworkProtocols:   []stack.NetworkProtocolFactory{ipv4.NewProtocol, arp.NewProtocol},
		TransportProtocols: []stack.TransportProtocolFactory{tcp.NewProtocol, udp.NewProtocol, icmp.NewProtocol4},
	})
	if err := s.CreateNIC(nic, ep); err != nil {
		return nil, errors.New(err.String())
	}
	for _, ip := range []string{GatewayIP, DNSIP} {
		if err := s.AddProtocolAddress(nic, tcpip.ProtocolAddress{
			Protocol: ipv4.ProtocolNumber, AddressWithPrefix: ipv4Addr(ip).WithPrefix(),
		}, stack.AddressProperties{}); err != nil {
			return nil, errors.New(err.String())
		}
	}
	// Accept packets for any destination: the stack stands in for the
	// whole outside world.
	s.SetSpoofing(nic, true)
	s.SetPromiscuousMode(nic, true)
	_, subnet, err := net.ParseCIDR(Subnet)
	if err != nil {
		return nil, err
	}
	sn, err := tcpip.NewSubnet(tcpip.AddrFromSlice(subnet.IP.To4()), tcpip.MaskFromBytes(subnet.Mask))
	if err != nil {
		return nil, err
	}
	s.SetRouteTable([]tcpip.Route{{Destination: sn, NIC: nic}})
	return s, nil
}

// serveDNS answers DNS on ip. In the Direct mode the host resolves the
// names; otherwise the host is never asked (see dnsHandler).
func (n *Network) serveDNS(ip string, mode domain.EgressMode) error {
	addr := tcpip.FullAddress{NIC: nic, Addr: ipv4Addr(ip), Port: 53}
	udpConn, err := gonet.DialUDP(n.stack, &addr, nil, ipv4.ProtocolNumber)
	if err != nil {
		return err
	}
	tcpLn, err := gonet.ListenTCP(n.stack, addr, ipv4.ProtocolNumber)
	if err != nil {
		return err
	}
	if mode != domain.EgressDirect {
		h := dnsHandler{fake: n.fake}
		go func() { _ = (&miekgdns.Server{PacketConn: udpConn, Handler: h}).ActivateAndServe() }()
		go func() { _ = (&miekgdns.Server{Listener: tcpLn, Handler: h}).ActivateAndServe() }()
		return nil
	}
	server, err := dns.New(udpConn, tcpLn, nil)
	if err != nil {
		return err
	}
	go func() { _ = server.Serve() }()
	go func() { _ = server.ServeTCP() }()
	return nil
}

// tcpForwarder completes a Machine's TCP connection only once the Dialer has
// connected to its destination; if it cannot, the Machine sees the
// connection refused at once.
func (n *Network) tcpForwarder() *tcp.Forwarder {
	return tcp.NewForwarder(n.stack, 0, 128, func(r *tcp.ForwarderRequest) {
		id := r.ID()
		if id.LocalAddress == ipv4Addr(AgentIP) {
			n.serveAgent(r)
			return
		}
		port := strconv.Itoa(int(id.LocalPort))
		dialer := n.dialer
		address := net.JoinHostPort(id.LocalAddress.String(), port)
		if id.LocalAddress == ipv4Addr(GatewayIP) {
			// The gateway is the host; reaching it is Host Access, not Egress.
			if !n.host[id.LocalPort] {
				r.Complete(true)
				return
			}
			dialer = &net.Dialer{}
			address = net.JoinHostPort("127.0.0.1", port)
		} else if name, fake, known := n.fake.nameFor(id.LocalAddress); fake {
			if !known {
				r.Complete(true) // a stand-in address no name was given
				return
			}
			address = net.JoinHostPort(name, port)
		}
		ctx, cancel := context.WithTimeout(n.ctx, dialTimeout)
		out, err := dialer.DialContext(ctx, "tcp", address)
		cancel()
		if err != nil {
			logrus.WithError(err).Debugf("egress: refusing the Machine's connection to %s", address)
			r.Complete(true) // RST
			return
		}
		var wq waiter.Queue
		ep, tcpErr := r.CreateEndpoint(&wq)
		r.Complete(false)
		if tcpErr != nil {
			out.Close()
			return
		}
		splice(gonet.NewTCPConn(&wq, ep), out)
	})
}

// serveAgent hands a connection to AgentAddr to the agent, if there is one.
func (n *Network) serveAgent(r *tcp.ForwarderRequest) {
	if n.agent == nil || r.ID().LocalPort != AgentPort {
		r.Complete(true)
		return
	}
	var wq waiter.Queue
	ep, tcpErr := r.CreateEndpoint(&wq)
	r.Complete(false)
	if tcpErr != nil {
		return
	}
	n.agent(gonet.NewTCPConn(&wq, ep))
}

// splice copies both ways until both directions end. When one direction
// ends, the other side's writing half is closed (or the whole connection,
// when it cannot be half-closed).
func splice(a, b net.Conn) {
	var wg sync.WaitGroup
	copyHalf := func(dst, src net.Conn) {
		defer wg.Done()
		_, _ = io.Copy(dst, src)
		if cw, ok := dst.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
		} else {
			dst.Close()
		}
	}
	wg.Add(2)
	go copyHalf(a, b)
	go copyHalf(b, a)
	wg.Wait()
	a.Close()
	b.Close()
}

// AcceptQEMU serves a QEMU network card connected with
// -netdev stream (or socket), until conn closes.
func (n *Network) AcceptQEMU(ctx context.Context, conn net.Conn) error {
	n.mu.Lock()
	n.qemu[conn] = true
	n.mu.Unlock()
	defer func() {
		n.mu.Lock()
		delete(n.qemu, conn)
		n.mu.Unlock()
	}()
	return n.sw.Accept(ctx, conn, types.QemuProtocol)
}

// Expose listens on hostAddr (e.g. "127.0.0.1:0") and forwards each
// connection to guestPort on the Machine. It returns the address listened on.
func (n *Network) Expose(hostAddr string, guestPort uint16) (string, error) {
	var lc net.ListenConfig
	ln, err := lc.Listen(n.ctx, "tcp", hostAddr)
	if err != nil {
		return "", err
	}
	n.mu.Lock()
	n.listeners = append(n.listeners, ln)
	n.mu.Unlock()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				in, err := n.DialGuest(n.ctx, guestPort)
				if err != nil {
					c.Close()
					return
				}
				splice(c, in)
			}()
		}
	}()
	return ln.Addr().String(), nil
}

// DialGuest connects to guestPort on the Machine from inside this process:
// no port on the host.
func (n *Network) DialGuest(ctx context.Context, guestPort uint16) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()
	target := tcpip.FullAddress{NIC: nic, Addr: ipv4Addr(GuestIP), Port: guestPort}
	return gonet.DialContextTCP(ctx, n.stack, target, ipv4.ProtocolNumber)
}

// Close stops the network.
func (n *Network) Close() error {
	// In order: no new forwarder goroutine starts, the running ones are told
	// to stop, QEMU's connections close (which ends a forwarder's write to
	// the Machine waiting on a QEMU that stopped reading), the goroutines
	// end, and only then the stack, which they write to, closes.
	if n.udp != nil {
		n.udp.close()
		n.ping.close()
	}
	n.cancel()
	n.mu.Lock()
	for _, ln := range n.listeners {
		ln.Close()
	}
	for c := range n.qemu {
		c.Close()
	}
	n.mu.Unlock()
	n.wg.Wait()
	n.stack.Close()
	return nil
}

func ipv4Addr(s string) tcpip.Address {
	return tcpip.AddrFrom4Slice(net.ParseIP(s).To4())
}

// String describes the network, for logs.
func (n *Network) String() string {
	return fmt.Sprintf("egress network %s (guest %s)", Subnet, GuestIP)
}
