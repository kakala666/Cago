// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package egress

import (
	"context"
	"errors"
	"net/netip"
	"sync"
	"time"

	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/checksum"
	"gvisor.dev/gvisor/pkg/tcpip/header"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
)

const (
	// pingTimeout is how long the host waits for an echo reply.
	pingTimeout = 5 * time.Second
	// maxPingsInFlight bounds the echo requests waiting for a reply; past
	// it, the Machine's echo requests are dropped.
	maxPingsInFlight = 64
)

// Pinger sends echo requests from the host, without privileges: Windows'
// IcmpSendEcho2, ICMP datagram sockets on Linux and macOS.
type Pinger interface {
	// Echo sends an echo request with data to dst and returns the data of
	// its reply, or an *ICMPError when the network answered with one. It
	// gives up when ctx ends.
	Echo(ctx context.Context, dst netip.Addr, data []byte) ([]byte, error)
}

// ErrPingNotPermitted is the host not letting this user send echo requests:
// on Linux, net.ipv4.ping_group_range leaves out all the user's groups.
var ErrPingNotPermitted = errors.New("this user may not send echo requests (on Linux, see net.ipv4.ping_group_range)")

// pingForwarder forwards the Machine's echo requests (Direct mode only):
// the host sends each with its Pinger, and the reply goes back to the
// Machine with the request's identifier and sequence number. No reply in
// time, no reply to the Machine. Replies go through the forwarder's queue,
// so waiting for the Machine to take one holds up no other.
type pingForwarder struct {
	ctx      context.Context
	wg       *sync.WaitGroup // the requests waiting for a reply
	stack    *stack.Stack
	pinger   Pinger
	timeout  time.Duration
	inFlight chan struct{}
	stats    *forwarderStats
	log      *rateLog
	queue    *guestQueue // replies to the Machine

	mu     sync.Mutex
	closed bool
}

func newPingForwarder(ctx context.Context, wg *sync.WaitGroup, s *stack.Stack, o options, stats *forwarderStats, log *rateLog, queue *guestQueue) *pingForwarder {
	return &pingForwarder{
		ctx: ctx, wg: wg, stack: s, pinger: o.pinger, timeout: o.pingTimeout,
		inFlight: make(chan struct{}, maxPingsInFlight), stats: stats, log: log, queue: queue,
	}
}

// echoRequest is what a reply to one of the Machine's echo requests needs.
type echoRequest struct {
	nic      tcpip.NICID
	from, to tcpip.Address // the Machine, and the address it pinged
	ident    uint16
	seq      uint16
	data     []byte
	quoted   []byte // what an ICMP error about the request quotes
}

// handle is the stack's ICMP handler; the stack hands it every echo
// request. The stack answers the ones to its own addresses itself (the
// gateway, which is the host, and the DNS address), so those are not
// forwarded.
func (f *pingForwarder) handle(id stack.TransportEndpointID, pkt *stack.PacketBuffer) bool {
	h := header.ICMPv4(pkt.TransportHeader().Slice())
	if len(h) < header.ICMPv4MinimumSize || h.Type() != header.ICMPv4Echo || h.Code() != 0 {
		return true
	}
	to := id.LocalAddress
	// An address the stack has (not one it takes on for the whole outside
	// world) it answers itself, after this handler: forwarding the ping too
	// would give the Machine two replies.
	if !pkt.NetworkPacketInfo.LocalAddressTemporary ||
		to == header.IPv4Broadcast || header.IsV4MulticastAddress(to) || header.IsV4LoopbackAddress(to) || linkLocal.Contains(to) {
		return true
	}
	req := echoRequest{
		nic: pkt.NICID, from: id.RemoteAddress, to: to, ident: h.Ident(), seq: h.Sequence(),
		data: pkt.Data().AsRange().ToSlice(), quoted: quote(pkt),
	}
	select {
	case f.inFlight <- struct{}{}:
	default:
		f.stats.pingsDropped.Add(1)
		f.log.warn("ping-dropped", nil, "dropped an echo request to %s: %d are waiting for a reply", to, maxPingsInFlight)
		return true
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		<-f.inFlight
		return true
	}
	f.wg.Go(func() {
		defer func() { <-f.inFlight }()
		f.forward(req)
	})
	return true
}

// close stops new requests; the network then waits for the ones in flight
// (wg), which end with its context.
func (f *pingForwarder) close() {
	f.mu.Lock()
	f.closed = true
	f.mu.Unlock()
}

func (f *pingForwarder) forward(req echoRequest) {
	ctx, cancel := context.WithTimeout(f.ctx, f.timeout)
	defer cancel()
	dst := netip.AddrFrom4(req.to.As4())
	f.stats.pingsSent.Add(1)
	data, err := f.pinger.Echo(ctx, dst, req.data)
	var icmpErr *ICMPError
	switch {
	case err == nil:
	case errors.As(err, &icmpErr):
		// The network's answer, as the host's own ping would show it.
		f.log.debug("the Machine's ping to %s was answered with %v", dst, icmpErr)
		f.giveError(req, icmpErr)
		return
	case errors.Is(err, context.DeadlineExceeded):
		f.stats.pingsUnanswered.Add(1)
		return
	case f.ctx.Err() != nil:
		return // the network closed
	case errors.Is(err, ErrPingNotPermitted):
		f.stats.pingErrors.Add(1)
		f.log.warn("ping-not-permitted", err, "cannot forward the Machine's ping to %s; cago doctor tells how to allow it", dst)
		return
	default:
		f.stats.pingErrors.Add(1)
		f.log.warn("ping", err, "cannot forward the Machine's ping to %s", dst)
		return
	}
	write := func() {
		if err := f.reply(req, data); err != nil {
			f.stats.pingErrors.Add(1)
			f.log.warn("ping-reply", err, "cannot give the Machine the echo reply from %s", req.to)
			return
		}
		f.stats.pingsAnswered.Add(1)
	}
	if !f.queue.push(write) {
		f.stats.pingErrors.Add(1)
		f.log.warn("ping-reply", nil, "dropped the echo reply from %s: the queue to the Machine is full", req.to)
	}
}

// giveError gives the Machine icmpErr, the network's answer to req.
func (f *pingForwarder) giveError(req echoRequest, icmpErr *ICMPError) {
	write := func() {
		if err := writeICMP(f.stack, req.nic, icmpErr.source(req.to), req.from, icmpErr.message(req.quoted)); err != nil {
			f.stats.pingErrors.Add(1)
			f.log.warn("ping-reply", err, "cannot give the Machine the ICMP error for its ping to %s", req.to)
			return
		}
		f.stats.pingICMPErrors.Add(1)
	}
	if !f.queue.push(write) {
		f.stats.pingErrors.Add(1)
		f.log.warn("ping-reply", nil, "dropped the ICMP error for the Machine's ping to %s: the queue to the Machine is full", req.to)
	}
}

// reply sends the Machine an echo reply to req, from the address it pinged.
func (f *pingForwarder) reply(req echoRequest, data []byte) error {
	msg := make([]byte, header.ICMPv4MinimumSize+len(data))
	h := header.ICMPv4(msg)
	h.SetType(header.ICMPv4EchoReply)
	h.SetCode(0)
	h.SetIdent(req.ident)
	h.SetSequence(req.seq)
	copy(h.Payload(), data)
	h.SetChecksum(^checksum.Checksum(msg, 0))
	return writeICMP(f.stack, req.nic, req.to, req.from, msg)
}
