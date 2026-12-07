// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package egress

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net/netip"

	"gvisor.dev/gvisor/pkg/buffer"
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/checksum"
	"gvisor.dev/gvisor/pkg/tcpip/header"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv4"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
)

// ICMPError is the network answering a packet the host sent with an ICMP
// error (RFC 792): destination unreachable, time exceeded or parameter
// problem. It is an answer, as an echo reply is, not a failure: the
// forwarders give the Machine the same error.
type ICMPError struct {
	Type, Code uint8
	// From is the router that reported it; the zero Addr when the host
	// cannot tell.
	From netip.Addr
	// MTU is the next hop's MTU for fragmentation needed (type 3 code 4),
	// when the host knows it.
	MTU uint16
}

func (e *ICMPError) Error() string {
	from := "an unknown router"
	if e.From.IsValid() {
		from = e.From.String()
	}
	return fmt.Sprintf("ICMP error type %d code %d from %s", e.Type, e.Code, from)
}

// The ICMP error types the forwarders pass on (RFC 792).
const (
	icmpDstUnreachable = uint8(header.ICMPv4DstUnreachable)
	icmpTimeExceeded   = uint8(header.ICMPv4TimeExceeded)
	icmpParamProblem   = uint8(header.ICMPv4ParamProblem)

	codeNetUnreachable   = uint8(header.ICMPv4NetUnreachable)
	codeHostUnreachable  = uint8(header.ICMPv4HostUnreachable)
	codeProtoUnreachable = uint8(header.ICMPv4ProtoUnreachable)
	codePortUnreachable  = uint8(header.ICMPv4PortUnreachable)
	codeTTLExceeded      = uint8(header.ICMPv4TTLExceeded)
	codeReassembly       = uint8(header.ICMPv4ReassemblyTimeout)
)

// isICMPErrorType reports that typ is an ICMP error the forwarders pass on.
func isICMPErrorType(typ uint8) bool {
	return typ == icmpDstUnreachable || typ == icmpTimeExceeded || typ == icmpParamProblem
}

// source is the address the Machine gets e from: the router that reported
// it, or, when the host cannot tell or the address would mean something
// else to the Machine (its own network, a loopback address), dst, the
// address the Machine sent to.
func (e *ICMPError) source(dst tcpip.Address) tcpip.Address {
	from := e.From.Unmap()
	if !from.Is4() || from.IsUnspecified() || from.IsLoopback() || from.IsMulticast() || from.IsLinkLocalUnicast() ||
		netip.MustParsePrefix(Subnet).Contains(from) {
		return dst
	}
	return tcpip.AddrFrom4(from.As4())
}

// message is the ICMP message for e about the packet quoted: its IP header
// and the first 8 bytes beyond it (RFC 792).
func (e *ICMPError) message(quoted []byte) []byte {
	msg := make([]byte, header.ICMPv4MinimumSize+len(quoted))
	h := header.ICMPv4(msg)
	h.SetType(header.ICMPv4Type(e.Type))
	h.SetCode(header.ICMPv4Code(e.Code))
	if e.Type == icmpDstUnreachable && e.Code == uint8(header.ICMPv4FragmentationNeeded) {
		h.SetMTU(e.MTU)
	}
	copy(h.Payload(), quoted)
	h.SetChecksum(^checksum.Checksum(msg, 0))
	return msg
}

// quote is what an ICMP error about pkt, one of the Machine's packets,
// quotes: its IP header and the first 8 bytes beyond it.
func quote(pkt *stack.PacketBuffer) []byte {
	q := append([]byte(nil), pkt.NetworkHeader().Slice()...)
	rest := append(append([]byte(nil), pkt.TransportHeader().Slice()...), pkt.Data().AsRange().ToSlice()...)
	return append(q, rest[:min(len(rest), 8)]...)
}

// windowsICMPStatus maps the IP_STATUS codes (ipexport.h) with which
// Windows' IcmpSendEcho2 reports the network's ICMP errors to them. The
// codes not here are the host's own failures (IP_NO_RESOURCES,
// IP_GENERAL_FAILURE...), or not what an echo request without options can
// meet (IP_PACKET_TOO_BIG: it does not set Don't Fragment), or obsolete
// (IP_SOURCE_QUENCH, RFC 6633).
var windowsICMPStatus = map[uint32]ICMPError{
	11002: {Type: icmpDstUnreachable, Code: codeNetUnreachable},   // IP_DEST_NET_UNREACHABLE
	11003: {Type: icmpDstUnreachable, Code: codeHostUnreachable},  // IP_DEST_HOST_UNREACHABLE
	11004: {Type: icmpDstUnreachable, Code: codeProtoUnreachable}, // IP_DEST_PROT_UNREACHABLE
	11005: {Type: icmpDstUnreachable, Code: codePortUnreachable},  // IP_DEST_PORT_UNREACHABLE
	11013: {Type: icmpTimeExceeded, Code: codeTTLExceeded},        // IP_TTL_EXPIRED_TRANSIT
	11014: {Type: icmpTimeExceeded, Code: codeReassembly},         // IP_TTL_EXPIRED_REASSEM
	11015: {Type: icmpParamProblem},                               // IP_PARAM_PROBLEM
	// The generic codes, which say no more: given the most general ICMP
	// error of their kind.
	11040: {Type: icmpDstUnreachable, Code: codeHostUnreachable}, // IP_DEST_UNREACHABLE
	11041: {Type: icmpTimeExceeded, Code: codeTTLExceeded},       // IP_TIME_EXCEEDED
}

// icmpErrorForStatus is the ICMP error status, an IP_STATUS code, stands
// for, reported by address (an ICMP_ECHO_REPLY's Address; zero when
// unknown); nil when it is not the network's answer.
func icmpErrorForStatus(status uint32, address [4]byte) *ICMPError {
	e, ok := windowsICMPStatus[status]
	if !ok {
		return nil
	}
	if address != [4]byte{} {
		e.From = netip.AddrFrom4(address)
	}
	return &e
}

// parseExtendedErr reads the ICMP error in b, a struct sock_extended_err
// (linux/errqueue.h) and the sockaddr_in of who reported it (the offender)
// after it; nil when b holds no ICMP error the forwarders pass on.
func parseExtendedErr(b []byte) *ICMPError {
	const (
		size         = 16 // sizeof(struct sock_extended_err)
		originICMP   = 2  // SO_EE_ORIGIN_ICMP
		afInet       = 2  // AF_INET
		sockaddrSize = 16 // sizeof(struct sockaddr_in)
	)
	if len(b) < size || b[4] != originICMP || !isICMPErrorType(b[5]) {
		return nil
	}
	e := &ICMPError{Type: b[5], Code: b[6]}
	if e.Type == icmpDstUnreachable && e.Code == uint8(header.ICMPv4FragmentationNeeded) {
		e.MTU = uint16(min(binary.NativeEndian.Uint32(b[8:12]), 0xffff))
	}
	if off := b[size:]; len(off) >= sockaddrSize && binary.NativeEndian.Uint16(off) == afInet {
		e.From = netip.AddrFrom4([4]byte(off[4:8]))
	}
	return e
}

// echoErrorFrom is the ICMP error in msg, an ICMP message from, if it is
// one about the echo request with ident and seq to dst; nil otherwise.
func echoErrorFrom(msg []byte, from, dst netip.Addr, ident, seq int) *ICMPError {
	if len(msg) < header.ICMPv4MinimumSize || !isICMPErrorType(msg[0]) {
		return nil
	}
	quoted := msg[header.ICMPv4MinimumSize:]
	if len(quoted) < header.IPv4MinimumSize || quoted[0]>>4 != 4 {
		return nil
	}
	ihl := int(quoted[0]&0x0f) * 4
	if ihl < header.IPv4MinimumSize || len(quoted) < ihl+8 || tcpip.TransportProtocolNumber(quoted[9]) != header.ICMPv4ProtocolNumber ||
		netip.AddrFrom4([4]byte(quoted[16:20])) != dst.Unmap() {
		return nil
	}
	echo := quoted[ihl:]
	if echo[0] != uint8(header.ICMPv4Echo) ||
		int(binary.BigEndian.Uint16(echo[4:6])) != ident || int(binary.BigEndian.Uint16(echo[6:8])) != seq {
		return nil
	}
	e := &ICMPError{Type: msg[0], Code: msg[1], From: from.Unmap()}
	if e.Type == icmpDstUnreachable && e.Code == uint8(header.ICMPv4FragmentationNeeded) {
		e.MTU = binary.BigEndian.Uint16(msg[6:8])
	}
	return e
}

// writeICMP sends the Machine msg, an ICMP message, from src (any address:
// the stack stands in for the whole outside world) to dst.
func writeICMP(s *stack.Stack, nic tcpip.NICID, src, dst tcpip.Address, msg []byte) error {
	r, tcpErr := s.FindRoute(nic, src, dst, ipv4.ProtocolNumber, false)
	if tcpErr != nil {
		return errors.New(tcpErr.String())
	}
	defer r.Release()
	pkt := stack.NewPacketBuffer(stack.PacketBufferOptions{
		ReserveHeaderBytes: int(r.MaxHeaderLength()),
		Payload:            buffer.MakeWithData(msg),
	})
	defer pkt.DecRef()
	pkt.TransportProtocolNumber = header.ICMPv4ProtocolNumber
	if tcpErr := r.WritePacket(stack.NetworkHeaderParams{Protocol: header.ICMPv4ProtocolNumber, TTL: 64}, pkt); tcpErr != nil {
		return errors.New(tcpErr.String())
	}
	return nil
}
