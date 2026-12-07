// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package egress

import (
	"bytes"
	"context"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/header"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
	"gvisor.dev/gvisor/pkg/tcpip/transport/udp"
	"gvisor.dev/gvisor/pkg/waiter"
)

const (
	// udpIdleTimeout is how long a UDP session lives with no datagram either
	// way.
	udpIdleTimeout = 60 * time.Second
	// udpMaxSessions bounds the host sockets one Machine holds; past it, the
	// session idle the longest is closed for the new one.
	udpMaxSessions = 1024
	// maxDatagram is the largest UDP payload over IPv4.
	maxDatagram = 65535
)

// udpForwarder forwards the Machine's UDP (Direct mode only): each session,
// the Machine's address and port to a destination address and port, gets a
// socket on the host. Datagrams to the Machine go through the forwarder's
// queue, so a session never waits on the Machine: one that does not fit, or
// that the stack cannot take, is dropped and counted.
type udpForwarder struct {
	stack *stack.Stack
	host  map[uint16]bool // Host Access ports
	now   func() time.Time
	idle  time.Duration
	max   int
	stats *forwarderStats
	log   *rateLog
	queue *guestQueue     // datagrams to the Machine
	wg    *sync.WaitGroup // the sessions' loops

	mu       sync.Mutex
	closed   bool
	sessions map[stack.TransportEndpointID]*udpSession
	// refused holds the sessions whose destination answered with an ICMP
	// error: the Machine's next datagram in each is answered the same way.
	refused map[stack.TransportEndpointID]refusal
}

// refusal is an ICMP error a destination answered with, and when.
type refusal struct {
	err *ICMPError
	at  time.Time
}

type udpSession struct {
	id   stack.TransportEndpointID
	ep   tcpip.Endpoint
	wq   *waiter.Queue
	host *net.UDPConn
	last atomic.Int64 // when a datagram last went either way, in Unix nanoseconds
	done chan struct{}
	once sync.Once
}

func newUDPForwarder(wg *sync.WaitGroup, s *stack.Stack, host map[uint16]bool, o options, stats *forwarderStats, log *rateLog, queue *guestQueue) *udpForwarder {
	return &udpForwarder{
		stack: s, host: host, now: o.now, idle: o.udpIdle, max: o.udpMaxSessions, stats: stats, log: log, queue: queue, wg: wg,
		sessions: map[stack.TransportEndpointID]*udpSession{},
		refused:  map[stack.TransportEndpointID]refusal{},
	}
}

var linkLocal = func() tcpip.Subnet {
	s, err := tcpip.NewSubnet(ipv4Addr("169.254.0.0"), tcpip.MaskFromBytes(net.CIDRMask(16, 32)))
	if err != nil {
		panic(err)
	}
	return s
}()

// handlePacket is the stack's UDP handler: fwd's, but for the datagrams in
// a session whose destination answered with an ICMP error.
func (f *udpForwarder) handlePacket(fwd *udp.Forwarder) func(stack.TransportEndpointID, *stack.PacketBuffer) bool {
	return func(id stack.TransportEndpointID, pkt *stack.PacketBuffer) bool {
		f.mu.Lock()
		refused, ok := f.refused[id]
		if ok {
			delete(f.refused, id)
		}
		f.mu.Unlock()
		if !ok {
			return fwd.HandlePacket(id, pkt)
		}
		f.stats.udpRefused.Add(1)
		nicID, src, msg := pkt.NICID, refused.err.source(id.LocalAddress), refused.err.message(quote(pkt))
		if !f.queue.push(func() {
			if err := writeICMP(f.stack, nicID, src, id.RemoteAddress, msg); err != nil {
				f.stats.udpErrors.Add(1)
				f.log.warn("udp-to-guest", err, "cannot give the Machine the ICMP error for its UDP to %s:%d", id.LocalAddress, id.LocalPort)
			}
		}) {
			f.stats.udpDropped.Add(1)
			f.log.warn("udp-to-guest", nil, "dropped the ICMP error for the Machine's UDP to %s:%d: the queue to the Machine is full",
				id.LocalAddress, id.LocalPort)
		}
		return true
	}
}

// handle is the udp.Forwarder's handler: it is called for a datagram no
// session has yet.
func (f *udpForwarder) handle(r *udp.ForwarderRequest) bool {
	id := r.ID()
	if linkLocal.Contains(id.LocalAddress) || id.LocalAddress == header.IPv4Broadcast {
		f.stats.udpHostDropped.Add(1)
		return true
	}
	target := net.IP(id.LocalAddress.AsSlice())
	if id.LocalAddress == ipv4Addr(GatewayIP) {
		// The gateway is the host; reaching it is Host Access, not Egress.
		if !f.host[id.LocalPort] {
			f.stats.udpHostDropped.Add(1)
			return true
		}
		target = net.IPv4(127, 0, 0, 1)
	}

	f.mu.Lock()
	if f.closed {
		f.mu.Unlock()
		return true
	}
	var evict *udpSession
	if len(f.sessions) >= f.max {
		for _, s := range f.sessions {
			if evict == nil || s.last.Load() < evict.last.Load() {
				evict = s
			}
		}
		delete(f.sessions, evict.id)
	}
	f.mu.Unlock()
	if evict != nil {
		f.stats.udpEvicted.Add(1)
		f.log.warn("udp-evicted", nil, "more than %d UDP sessions: closed the one idle the longest, to %s:%d",
			f.max, evict.id.LocalAddress, evict.id.LocalPort)
		evict.close()
	}

	host, err := net.DialUDP("udp4", nil, &net.UDPAddr{IP: target, Port: int(id.LocalPort)})
	if err != nil {
		f.stats.udpErrors.Add(1)
		f.log.warn("udp-dial", err, "cannot forward the Machine's UDP to %s:%d", target, id.LocalPort)
		return true
	}
	if err := reportICMPErrors(host); err != nil {
		host.Close()
		f.stats.udpErrors.Add(1)
		f.log.warn("udp-dial", err, "cannot forward the Machine's UDP to %s:%d", target, id.LocalPort)
		return true
	}
	var wq waiter.Queue
	ep, tcpErr := r.CreateEndpoint(&wq)
	if tcpErr != nil {
		host.Close()
		f.stats.udpErrors.Add(1)
		f.log.warn("udp-endpoint", errors.New(tcpErr.String()), "cannot open a UDP session to %s:%d", target, id.LocalPort)
		return true
	}
	s := &udpSession{id: id, ep: ep, wq: &wq, host: host, done: make(chan struct{})}
	s.last.Store(f.now().UnixNano())
	f.mu.Lock()
	if f.closed {
		f.mu.Unlock()
		s.close()
		return true
	}
	f.sessions[id] = s
	f.wg.Go(func() { f.toHost(s) })
	f.wg.Go(func() { f.toGuest(s) })
	f.mu.Unlock()
	f.stats.udpOpened.Add(1)
	return true
}

// toHost forwards the Machine's datagrams in s to the host socket.
func (f *udpForwarder) toHost(s *udpSession) {
	entry, ready := waiter.NewChannelEntry(waiter.EventIn)
	s.wq.EventRegister(&entry)
	defer s.wq.EventUnregister(&entry)
	var buf bytes.Buffer
	for {
		buf.Reset()
		_, err := s.ep.Read(&buf, tcpip.ReadOptions{})
		if _, ok := err.(*tcpip.ErrWouldBlock); ok {
			select {
			case <-ready:
				continue
			case <-s.done:
				return
			}
		}
		if err != nil {
			f.end(s, errors.New(err.String()))
			return
		}
		s.last.Store(f.now().UnixNano())
		if _, err := s.host.Write(buf.Bytes()); err != nil {
			f.end(s, err)
			return
		}
	}
}

// toGuest forwards the host socket's datagrams in s to the Machine through
// the forwarder's queue, so it never waits on the Machine.
func (f *udpForwarder) toGuest(s *udpSession) {
	buf := make([]byte, maxDatagram)
	for {
		n, err := s.host.Read(buf)
		if err != nil {
			f.end(s, err)
			return
		}
		s.last.Store(f.now().UnixNano())
		datagram := bytes.Clone(buf[:n])
		if !f.queue.push(func() { f.write(s, datagram) }) {
			f.dropped(s, errors.New("the queue to the Machine is full"))
		}
	}
}

// write writes datagram to the Machine, in the forwarder's queue.
func (f *udpForwarder) write(s *udpSession, datagram []byte) {
	if _, err := s.ep.Write(bytes.NewReader(datagram), tcpip.WriteOptions{}); err != nil {
		select {
		case <-s.done: // the session closed in the meantime
		default:
			f.dropped(s, errors.New(err.String()))
		}
	}
}

func (f *udpForwarder) dropped(s *udpSession, err error) {
	f.stats.udpDropped.Add(1)
	f.log.warn("udp-to-guest", err, "dropped a datagram to the Machine from %s:%d (%d so far)",
		s.id.LocalAddress, s.id.LocalPort, f.stats.udpDropped.Load())
}

// end closes s after err in one of its directions. A destination that
// answered with an ICMP error is remembered, so that the Machine's next
// datagram to it is answered the same way: that is the network's answer,
// not a failure, so it is not warned.
func (f *udpForwarder) end(s *udpSession, err error) {
	select {
	case <-s.done:
		return // closed already: idle, evicted, or the network closed
	default:
	}
	icmpErr := hostICMPError(s.host, err)
	f.mu.Lock()
	if f.sessions[s.id] == s {
		delete(f.sessions, s.id)
	}
	if icmpErr != nil && !f.closed {
		f.refused[s.id] = refusal{err: icmpErr, at: f.now()}
	}
	f.mu.Unlock()
	if icmpErr != nil {
		f.log.debug("the Machine's UDP to %s:%d was answered with %v", s.id.LocalAddress, s.id.LocalPort, icmpErr)
	} else {
		f.stats.udpErrors.Add(1)
		f.log.warn("udp-session", err, "UDP session to %s:%d ended", s.id.LocalAddress, s.id.LocalPort)
	}
	s.close()
}

// reap closes the sessions idle for the idle timeout, and forgets refusals
// as old.
func (f *udpForwarder) reap() {
	now := f.now()
	var idle []*udpSession
	f.mu.Lock()
	for id, s := range f.sessions {
		if now.Sub(time.Unix(0, s.last.Load())) >= f.idle {
			idle = append(idle, s)
			delete(f.sessions, id)
		}
	}
	for id, r := range f.refused {
		if now.Sub(r.at) >= f.idle {
			delete(f.refused, id)
		}
	}
	f.mu.Unlock()
	for _, s := range idle {
		f.stats.udpIdle.Add(1)
		s.close()
	}
}

// reapEvery reaps until ctx ends.
func (f *udpForwarder) reapEvery(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-t.C:
			f.reap()
		case <-ctx.Done():
			return
		}
	}
}

// open is how many sessions are open.
func (f *udpForwarder) open() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.sessions)
}

// close closes every session; no new one opens.
func (f *udpForwarder) close() {
	f.mu.Lock()
	f.closed = true
	sessions := f.sessions
	f.sessions = map[stack.TransportEndpointID]*udpSession{}
	f.mu.Unlock()
	for _, s := range sessions {
		s.close()
	}
}

func (s *udpSession) close() {
	s.once.Do(func() {
		close(s.done)
		s.host.Close()
		s.ep.Close()
	})
}
