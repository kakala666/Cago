// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package egress

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"net"
	"net/netip"
	"os"
	"runtime"
	"syscall"
	"time"

	"golang.org/x/net/icmp"
	xipv4 "golang.org/x/net/ipv4"
)

// hostPinger sends echo requests over an ICMP datagram socket, which needs
// no privileges: on macOS always, on Linux when net.ipv4.ping_group_range
// takes in one of the user's groups. Each request gets its own socket.
type hostPinger struct{}

func (hostPinger) Echo(ctx context.Context, dst netip.Addr, data []byte) ([]byte, error) {
	c, err := icmp.ListenPacket("udp4", "0.0.0.0")
	if err != nil {
		if errors.Is(err, syscall.EACCES) || errors.Is(err, syscall.EPERM) {
			return nil, fmt.Errorf("%w: %w", ErrPingNotPermitted, err)
		}
		return nil, err
	}
	defer c.Close()
	// The socket itself, for Linux's error queue, where the ICMP errors
	// about its requests go.
	sock, _ := c.IPv4PacketConn().PacketConn.(syscall.Conn)
	if sock != nil {
		if err := keepICMPErrors(sock); err != nil {
			return nil, err
		}
	}
	if deadline, ok := ctx.Deadline(); ok {
		if err := c.SetDeadline(deadline); err != nil {
			return nil, err
		}
	}
	stop := context.AfterFunc(ctx, func() { _ = c.SetDeadline(time.Unix(1, 0)) })
	defer stop()

	ident, seq := rand.N(1<<16), rand.N(1<<16)
	msg, err := (&icmp.Message{Type: xipv4.ICMPTypeEcho, Body: &icmp.Echo{ID: ident, Seq: seq, Data: data}}).Marshal(nil)
	if err != nil {
		return nil, err
	}
	if _, err := c.WriteTo(msg, &net.UDPAddr{IP: dst.AsSlice()}); err != nil {
		return nil, err
	}
	if runtime.GOOS == "linux" {
		// Linux sets the identifier to the socket's port, and gives the
		// socket only the replies that carry it.
		if a, ok := c.LocalAddr().(*net.UDPAddr); ok {
			ident = a.Port
		}
	}
	buf := make([]byte, maxDatagram)
	for {
		n, peer, err := c.ReadFrom(buf)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if errors.Is(err, os.ErrDeadlineExceeded) {
				return nil, context.DeadlineExceeded
			}
			// On Linux, the read fails when the network answered with an
			// ICMP error, which waits in the error queue.
			if sock != nil {
				if icmpErr := readICMPError(sock); icmpErr != nil {
					return nil, icmpErr
				}
			}
			return nil, err
		}
		from, _ := peer.(*net.UDPAddr)
		if from == nil {
			continue
		}
		fromAddr, _ := netip.AddrFromSlice(from.IP)
		// macOS gives the socket the ICMP errors, as it does the replies,
		// about every request: the one about this request quotes it.
		if icmpErr := echoErrorFrom(buf[:n], fromAddr, dst, ident, seq); icmpErr != nil {
			return nil, icmpErr
		}
		m, err := icmp.ParseMessage(1, buf[:n]) // 1: ICMP for IPv4
		if err != nil || m.Type != xipv4.ICMPTypeEchoReply {
			continue
		}
		echo, ok := m.Body.(*icmp.Echo)
		if !ok || echo.ID != ident || echo.Seq != seq || !from.IP.Equal(dst.AsSlice()) {
			continue // a reply to another request (macOS gives every socket all of them)
		}
		return echo.Data, nil
	}
}
