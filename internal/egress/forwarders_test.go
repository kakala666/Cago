// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package egress_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"gotest.tools/v3/assert"
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/adapters/gonet"
	"gvisor.dev/gvisor/pkg/tcpip/header"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv4"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
	"gvisor.dev/gvisor/pkg/tcpip/transport/icmp"
	"gvisor.dev/gvisor/pkg/waiter"

	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/egress"
)

// The forwarders' tests wait on the network with deadlines, never on the
// forwarders' clock: that one is fake, and moves only when a test moves it.

const waitLimit = 10 * time.Second

// bulkLimit bounds a transfer of megabytes through both stacks. With the
// race detector on a loaded runner (macOS has three cores, shared with the
// other packages' tests) that takes several times longer than on a desktop,
// and TCP's retransmission timer, which backs off, can stretch it further.
const bulkLimit = time.Minute

// eventually waits for cond, failing the test with what after waitLimit.
func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	limit := time.After(waitLimit)
	for !cond() {
		select {
		case <-tick.C:
		case <-limit:
			assert.Assert(t, false, "still waiting: %s", what)
		}
	}
}

// fakeClock is the forwarders' clock.
type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func newFakeClock() *fakeClock { return &fakeClock{now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)} }

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

func gatewayAddr(port uint16) *tcpip.FullAddress {
	return &tcpip.FullAddress{NIC: 1, Addr: tcpip.AddrFrom4Slice(net.ParseIP(egress.GatewayIP).To4()), Port: port}
}

// udpPeer is a UDP server on the host: it echoes each datagram, and can send
// to the address the last one came from (the forwarder's socket).
type udpPeer struct {
	pc   net.PacketConn
	mu   sync.Mutex
	last net.Addr
	from map[string]bool
}

func newUDPPeer(t *testing.T) *udpPeer {
	t.Helper()
	var lc net.ListenConfig
	pc, err := lc.ListenPacket(t.Context(), "udp", "127.0.0.1:0")
	assert.NilError(t, err)
	t.Cleanup(func() { pc.Close() })
	p := &udpPeer{pc: pc, from: map[string]bool{}}
	go func() {
		buf := make([]byte, 65535)
		for {
			n, addr, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			p.mu.Lock()
			p.last = addr
			p.from[addr.String()] = true
			p.mu.Unlock()
			_, _ = pc.WriteTo(buf[:n], addr)
		}
	}()
	return p
}

func (p *udpPeer) port() uint16 { return uint16(p.pc.LocalAddr().(*net.UDPAddr).Port) }

func (p *udpPeer) addresses() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.from)
}

// send sends msg to the forwarder's socket that last sent to p.
func (p *udpPeer) send(t *testing.T, msg []byte) {
	t.Helper()
	p.mu.Lock()
	to := p.last
	p.mu.Unlock()
	assert.Assert(t, to != nil, "nothing has reached the peer yet")
	_, err := p.pc.WriteTo(msg, to)
	assert.NilError(t, err)
}

// dialUDP opens a UDP socket in the guest to the gateway's port.
func dialUDP(t *testing.T, g *stack.Stack, port uint16) *gonet.UDPConn {
	t.Helper()
	c, err := gonet.DialUDP(g, nil, gatewayAddr(port), ipv4.ProtocolNumber)
	assert.NilError(t, err)
	t.Cleanup(func() { c.Close() })
	return c
}

// expect reads from c until a datagram holding want arrives.
func expect(t *testing.T, c net.Conn, want string) {
	t.Helper()
	assert.NilError(t, c.SetReadDeadline(time.Now().Add(waitLimit)))
	buf := make([]byte, 65535)
	for {
		n, err := c.Read(buf)
		assert.NilError(t, err, "waiting for %q", want)
		if string(buf[:n]) == want {
			return
		}
	}
}

// echo sends msg on c until it comes back: UDP may drop a datagram, as the
// first one can be while a slow runner sets the forwarding up.
func echo(t *testing.T, c net.Conn, msg string) {
	t.Helper()
	buf := make([]byte, 65535)
	for end := time.Now().Add(waitLimit); time.Now().Before(end); {
		_, err := c.Write([]byte(msg))
		assert.NilError(t, err)
		assert.NilError(t, c.SetReadDeadline(time.Now().Add(250*time.Millisecond)))
		for {
			n, err := c.Read(buf)
			if err != nil {
				break
			}
			if string(buf[:n]) == msg {
				return
			}
		}
	}
	assert.Assert(t, false, "%q did not come back", msg)
}

func TestUDPManySessionsAtOnce(t *testing.T) {
	t.Parallel()
	peer := newUDPPeer(t)
	n, g := attachConfig(t, egress.Config{Mode: domain.EgressDirect, Dialer: &dialRecorder{}, HostPorts: []uint16{peer.port()}})
	const sessions = 64
	var wg sync.WaitGroup
	for i := range sessions {
		c := dialUDP(t, g, peer.port())
		wg.Go(func() { echo(t, c, fmt.Sprintf("session %d", i)) })
	}
	wg.Wait()
	assert.Equal(t, peer.addresses(), sessions, "one host socket each")
	assert.Equal(t, n.ForwarderStatsForTest().UDPOpen, int64(sessions))
}

// A session lives while datagrams go either way; idle for the idle timeout,
// it is closed, and the Machine's next datagram opens a new one.
func TestUDPIdleSessionsAreClosed(t *testing.T) {
	t.Parallel()
	clock := newFakeClock()
	peer := newUDPPeer(t)
	n, g := attachConfig(t, egress.WithForwarderOptions(
		egress.Config{Mode: domain.EgressDirect, Dialer: &dialRecorder{}, HostPorts: []uint16{peer.port()}},
		egress.ForwarderOptions{Now: clock.Now, UDPIdle: time.Minute}))
	c := dialUDP(t, g, peer.port())
	echo(t, c, "from the guest")

	clock.advance(59 * time.Second)
	peer.send(t, []byte("from the host"))
	expect(t, c, "from the host")
	clock.advance(2 * time.Second) // a minute since the guest's datagram
	n.ReapForTest()
	st := n.ForwarderStatsForTest()
	assert.Equal(t, st.UDPOpen, int64(1), "the host's datagram keeps it: %+v", st)

	clock.advance(time.Minute)
	n.ReapForTest()
	st = n.ForwarderStatsForTest()
	assert.Equal(t, st.UDPOpen, int64(0), "%+v", st)
	assert.Equal(t, st.UDPIdle, int64(1), "%+v", st)

	echo(t, c, "again")
	assert.Equal(t, n.ForwarderStatsForTest().UDPOpened, int64(2))
}

// Past the limit, the session idle the longest is closed for the new one.
func TestUDPSessionLimit(t *testing.T) {
	t.Parallel()
	clock := newFakeClock()
	peer := newUDPPeer(t)
	n, g := attachConfig(t, egress.WithForwarderOptions(
		egress.Config{Mode: domain.EgressDirect, Dialer: &dialRecorder{}, HostPorts: []uint16{peer.port()}},
		egress.ForwarderOptions{Now: clock.Now, UDPMaxSessions: 2}))
	var conns []*gonet.UDPConn
	for i := range 3 {
		c := dialUDP(t, g, peer.port())
		echo(t, c, fmt.Sprintf("session %d", i))
		conns = append(conns, c)
		clock.advance(time.Second)
	}
	st := n.ForwarderStatsForTest()
	assert.Equal(t, st.UDPOpen, int64(2), "%+v", st)
	assert.Equal(t, st.UDPEvicted, int64(1), "%+v", st)

	echo(t, conns[0], "the oldest, back")
	st = n.ForwarderStatsForTest()
	assert.Equal(t, st.UDPOpened, int64(4), "%+v", st)
	assert.Equal(t, st.UDPOpen, int64(2), "%+v", st)
}

// gate stands in for a QEMU that stops reading: while it is closed, frames
// to the guest wait.
type gate struct {
	net.Conn
	mu   sync.Mutex
	open chan struct{} // nil while frames pass
}

func (g *gate) Read(b []byte) (int, error) {
	g.mu.Lock()
	wait := g.open
	g.mu.Unlock()
	if wait != nil {
		<-wait
	}
	return g.Conn.Read(b)
}

func (g *gate) hold() {
	g.mu.Lock()
	g.open = make(chan struct{})
	g.mu.Unlock()
}

// release lets frames pass again; it does nothing while they do, so a
// cleanup can call it after the test has.
func (g *gate) release() {
	g.mu.Lock()
	if g.open != nil {
		close(g.open)
		g.open = nil
	}
	g.mu.Unlock()
}

// While QEMU does not read, the session keeps reading the host's datagrams:
// the ones for the Machine that do not fit its queue are dropped and
// counted. The session keeps forwarding once QEMU reads again.
func TestUDPToAStalledMachineDropsInsteadOfBlocking(t *testing.T) {
	t.Parallel()
	peer := newUDPPeer(t)
	var qemu *gate
	n, g := attachThrough(t,
		egress.Config{Mode: domain.EgressDirect, Dialer: &dialRecorder{}, HostPorts: []uint16{peer.port()}},
		func(c net.Conn) net.Conn { qemu = &gate{Conn: c}; return qemu })
	c := dialUDP(t, g, peer.port())
	echo(t, c, "before")

	qemu.hold()
	t.Cleanup(qemu.release) // a failed check must not leave the guest's reader waiting
	payload := bytes.Repeat([]byte("x"), 1000)
	blast := func() {
		for range 50 {
			peer.send(t, payload)
		}
	}
	eventually(t, "datagrams to the stalled guest are dropped", func() bool {
		blast()
		return n.ForwarderStatsForTest().UDPDropped > 0
	})
	dropped := n.ForwarderStatsForTest().UDPDropped
	eventually(t, "the session still reads the host's datagrams", func() bool {
		blast()
		return n.ForwarderStatsForTest().UDPDropped > dropped
	})
	qemu.release()
	echo(t, c, "after")
}

// pipeDialer connects the guest's TCP connection to a pipe whose other end
// the test holds.
type pipeDialer struct{ far chan net.Conn }

func (d *pipeDialer) DialContext(context.Context, string, string) (net.Conn, error) {
	near, far := net.Pipe()
	d.far <- far
	return near, nil
}

// TCP to a Machine whose QEMU does not read waits instead: no frame is
// dropped, and every byte arrives once QEMU reads again.
func TestTCPToAStalledMachineWaits(t *testing.T) {
	t.Parallel()
	// Several connections: together they have more frames in flight than
	// a queue in front of QEMU could hold.
	const conns = 4
	d := &pipeDialer{far: make(chan net.Conn, conns)}
	var qemu *gate
	n, g := attachThrough(t, egress.Config{Mode: domain.EgressDirect, Dialer: d},
		func(c net.Conn) net.Conn { qemu = &gate{Conn: c}; return qemu })
	var guestEnds, hostEnds []net.Conn
	for range conns {
		c, err := dialFromGuest(t, g, "203.0.113.10:443")
		assert.NilError(t, err)
		host := <-d.far
		t.Cleanup(func() { c.Close(); host.Close() })
		guestEnds, hostEnds = append(guestEnds, c), append(hostEnds, host)
	}

	qemu.hold()
	t.Cleanup(qemu.release) // a failed check must not leave the guest's reader waiting
	const size, chunk = 2 << 20, 4 << 10
	data := bytes.Repeat([]byte("0123456789abcdef"), size/16)
	var mu sync.Mutex
	sent := make([]int, conns)
	var writers sync.WaitGroup
	for i, host := range hostEnds {
		writers.Go(func() {
			for off := 0; off < size; off += chunk {
				if _, err := host.Write(data[off : off+chunk]); err != nil {
					return
				}
				mu.Lock()
				sent[i] = off + chunk
				mu.Unlock()
			}
		})
	}
	eventually(t, "the host has written on each", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return !slices.Contains(sent, 0)
	})
	mu.Lock()
	assert.Assert(t, !slices.Contains(sent, size), "all of it was taken while QEMU did not read: %v", sent)
	mu.Unlock()
	qemu.release()

	var readers sync.WaitGroup
	for i, c := range guestEnds {
		readers.Go(func() {
			got := make([]byte, size)
			assert.Check(t, c.SetReadDeadline(time.Now().Add(bulkLimit)))
			read, err := io.ReadFull(c, got)
			if assert.Check(t, err, "connection %d: %d of %d bytes arrived", i, read, size) {
				assert.Check(t, bytes.Equal(got, data), "connection %d: the bytes arrived changed", i)
			}
		})
	}
	readers.Wait()
	// A writer whose bytes the guest did not take all waits for the guest
	// to read on; it has stopped, so end the writing before waiting for it.
	for _, host := range hostEnds {
		host.Close()
	}
	writers.Wait()
	e, m := n.StackForTest().Stats(), g.Stats()
	assert.Equal(t, e.NICs.TxPacketsDroppedNoBufferSpace.Value(), uint64(0))
	eventually(t, "every frame the network sent reached the guest", func() bool {
		return e.NICs.Tx.Packets.Value() == m.NICs.Rx.Packets.Value()
	})
}

// A host port nobody listens on answers port unreachable, and so does the
// network to the Machine: its socket sees the connection refused.
func TestUDPToAPortNobodyListensOnIsRefused(t *testing.T) {
	t.Parallel()
	var lc net.ListenConfig
	pc, err := lc.ListenPacket(t.Context(), "udp", "127.0.0.1:0")
	assert.NilError(t, err)
	port := uint16(pc.LocalAddr().(*net.UDPAddr).Port)
	pc.Close()
	n, g := attachConfig(t, egress.Config{Mode: domain.EgressDirect, Dialer: &dialRecorder{}, HostPorts: []uint16{port}})
	c := dialUDP(t, g, port)

	var refused error
	for end := time.Now().Add(waitLimit); refused == nil && time.Now().Before(end); {
		if _, err := c.Write([]byte("anyone?")); err != nil {
			refused = err
			break
		}
		assert.NilError(t, c.SetReadDeadline(time.Now().Add(100*time.Millisecond)))
		var ne net.Error
		if _, err := c.Read(make([]byte, 16)); err != nil && (!errors.As(err, &ne) || !ne.Timeout()) {
			refused = err
		}
	}
	assert.Assert(t, refused != nil && strings.Contains(refused.Error(), "refused"), "%v; %+v", refused, n.ForwarderStatsForTest())
	assert.Assert(t, n.ForwarderStatsForTest().UDPRefused > 0)
}

// pingSocket is a ping socket in the guest.
type pingSocket struct {
	ep    tcpip.Endpoint
	ready chan struct{}
}

func openPing(t *testing.T, g *stack.Stack, to string) *pingSocket {
	t.Helper()
	var wq waiter.Queue
	ep, tcpErr := g.NewEndpoint(icmp.ProtocolNumber4, ipv4.ProtocolNumber, &wq)
	assert.Assert(t, tcpErr == nil, "%v", tcpErr)
	t.Cleanup(ep.Close)
	entry, ready := waiter.NewChannelEntry(waiter.EventIn)
	wq.EventRegister(&entry)
	t.Cleanup(func() { wq.EventUnregister(&entry) })
	tcpErr = ep.Connect(tcpip.FullAddress{NIC: 1, Addr: tcpip.AddrFrom4Slice(net.ParseIP(to).To4())})
	assert.Assert(t, tcpErr == nil, "%v", tcpErr)
	return &pingSocket{ep: ep, ready: ready}
}

func (p *pingSocket) send(t *testing.T, seq uint16, data string) {
	t.Helper()
	msg := make([]byte, header.ICMPv4MinimumSize+len(data))
	h := header.ICMPv4(msg)
	h.SetType(header.ICMPv4Echo)
	h.SetSequence(seq)
	copy(h.Payload(), data)
	_, tcpErr := p.ep.Write(bytes.NewReader(msg), tcpip.WriteOptions{})
	assert.Assert(t, tcpErr == nil, "%v", tcpErr)
}

// recv waits up to wait for an echo reply.
func (p *pingSocket) recv(t *testing.T, wait time.Duration) (seq uint16, data string, ok bool) {
	t.Helper()
	limit := time.After(wait)
	for {
		var buf bytes.Buffer
		_, tcpErr := p.ep.Read(&buf, tcpip.ReadOptions{})
		if _, blocked := tcpErr.(*tcpip.ErrWouldBlock); blocked {
			select {
			case <-p.ready:
				continue
			case <-limit:
				return 0, "", false
			}
		}
		assert.Assert(t, tcpErr == nil, "%v", tcpErr)
		h := header.ICMPv4(buf.Bytes())
		assert.Equal(t, h.Type(), header.ICMPv4EchoReply)
		return h.Sequence(), string(h.Payload()), true
	}
}

// fakePinger answers echo requests with answer.
type fakePinger struct {
	answer func(ctx context.Context, data string) (string, error)
	mu     sync.Mutex
	asked  []netip.Addr
}

func (p *fakePinger) Echo(ctx context.Context, dst netip.Addr, data []byte) ([]byte, error) {
	p.mu.Lock()
	p.asked = append(p.asked, dst)
	p.mu.Unlock()
	reply, err := p.answer(ctx, string(data))
	return []byte(reply), err
}

// pinged lists the addresses the host pinged.
func (p *fakePinger) pinged() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	var s []string
	for _, a := range p.asked {
		s = append(s, a.String())
	}
	return s
}

func attachPinger(t *testing.T, mode domain.EgressMode, p *fakePinger, timeout time.Duration) (*egress.Network, *stack.Stack) {
	t.Helper()
	return attachConfig(t, egress.WithForwarderOptions(egress.Config{Mode: mode, Dialer: &dialRecorder{}},
		egress.ForwarderOptions{Pinger: p, PingTimeout: timeout}))
}

// Each reply carries its request's sequence number, however the host's
// replies come in.
func TestPingRepliesMatchTheirRequests(t *testing.T) {
	t.Parallel()
	second := make(chan struct{})
	p := &fakePinger{answer: func(ctx context.Context, data string) (string, error) {
		if data == "first" {
			select {
			case <-second: // the host answers the second one first
			case <-ctx.Done(): // the second never came: the network's Close must not wait on this
				return "", ctx.Err()
			}
		} else {
			defer close(second)
		}
		return "re: " + data, nil
	}}
	_, g := attachPinger(t, domain.EgressDirect, p, 0)
	s := openPing(t, g, "203.0.113.7")
	s.send(t, 1, "first")
	s.send(t, 2, "second")

	got := map[uint16]string{}
	for range 2 {
		seq, data, ok := s.recv(t, waitLimit)
		assert.Assert(t, ok, "replies so far: %v", got)
		got[seq] = data
	}
	assert.DeepEqual(t, got, map[uint16]string{1: "re: first", 2: "re: second"})
	assert.DeepEqual(t, p.pinged(), []string{"203.0.113.7", "203.0.113.7"})
}

// The host waits for a reply for the ping timeout; with none, the Machine
// gets none.
func TestPingWithoutAReplyInTimeIsNotAnswered(t *testing.T) {
	t.Parallel()
	p := &fakePinger{answer: func(ctx context.Context, data string) (string, error) {
		if data == "lost" {
			<-ctx.Done()
			return "", ctx.Err()
		}
		return data, nil
	}}
	n, g := attachPinger(t, domain.EgressDirect, p, 10*time.Millisecond)
	s := openPing(t, g, "203.0.113.7")
	s.send(t, 1, "lost")
	eventually(t, "the ping times out", func() bool { return n.ForwarderStatsForTest().PingsUnanswered == 1 })
	s.send(t, 2, "kept")
	seq, data, ok := s.recv(t, waitLimit)
	assert.Assert(t, ok)
	assert.Equal(t, seq, uint16(2), "the lost ping got a reply")
	assert.Equal(t, data, "kept")
}

// The gateway is the host, and the DNS address the network itself: the stack
// answers them, once, without the host pinging anything.
func TestPingTheNetworksOwnAddresses(t *testing.T) {
	t.Parallel()
	for _, addr := range []string{egress.GatewayIP, egress.DNSIP} {
		t.Run(addr, func(t *testing.T) {
			t.Parallel()
			p := &fakePinger{answer: func(_ context.Context, data string) (string, error) { return data, nil }}
			_, g := attachPinger(t, domain.EgressDirect, p, 0)
			s := openPing(t, g, addr)
			s.send(t, 1, "there?")
			seq, data, ok := s.recv(t, waitLimit)
			assert.Assert(t, ok)
			assert.Equal(t, seq, uint16(1))
			assert.Equal(t, data, "there?")
			_, _, again := s.recv(t, 500*time.Millisecond)
			assert.Assert(t, !again, "one reply only")
			assert.Equal(t, len(p.pinged()), 0)
		})
	}
}

// Pings cannot go through a proxy, so only the Direct mode forwards them.
func TestPingOnlyInTheDirectMode(t *testing.T) {
	t.Parallel()
	for _, mode := range []domain.EgressMode{domain.EgressProxy, domain.EgressOffline} {
		t.Run(string(mode), func(t *testing.T) {
			t.Parallel()
			p := &fakePinger{answer: func(_ context.Context, data string) (string, error) { return data, nil }}
			_, g := attachPinger(t, mode, p, 0)
			s := openPing(t, g, "203.0.113.7")
			s.send(t, 1, "out?")
			_, _, ok := s.recv(t, 500*time.Millisecond)
			assert.Assert(t, !ok)
			assert.Equal(t, len(p.pinged()), 0)
		})
	}
}
