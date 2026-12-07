// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package egress

import (
	"encoding/binary"
	"net/netip"
	"testing"

	"gotest.tools/v3/assert"
)

func sameICMPError(t *testing.T, got, want *ICMPError) {
	t.Helper()
	if want == nil || got == nil {
		assert.Assert(t, got == want, "got %v, want %v", got, want)
		return
	}
	assert.Equal(t, *got, *want)
}

// Windows' IcmpSendEcho2 reports the network's ICMP errors as IP_STATUS
// codes (ipexport.h), and who reported them in the reply's Address.
func TestICMPErrorForWindowsStatus(t *testing.T) {
	router := [4]byte{192, 168, 8, 1}
	for _, tc := range []struct {
		name   string
		status uint32
		want   *ICMPError // nil: not the network's answer, a local failure
	}{
		{"IP_DEST_NET_UNREACHABLE", 11002, &ICMPError{Type: 3, Code: 0}},
		{"IP_DEST_HOST_UNREACHABLE", 11003, &ICMPError{Type: 3, Code: 1}},
		{"IP_DEST_PROT_UNREACHABLE", 11004, &ICMPError{Type: 3, Code: 2}},
		{"IP_DEST_PORT_UNREACHABLE", 11005, &ICMPError{Type: 3, Code: 3}},
		{"IP_TTL_EXPIRED_TRANSIT", 11013, &ICMPError{Type: 11, Code: 0}},
		{"IP_TTL_EXPIRED_REASSEM", 11014, &ICMPError{Type: 11, Code: 1}},
		{"IP_PARAM_PROBLEM", 11015, &ICMPError{Type: 12, Code: 0}},
		{"IP_DEST_UNREACHABLE", 11040, &ICMPError{Type: 3, Code: 1}},
		{"IP_TIME_EXCEEDED", 11041, &ICMPError{Type: 11, Code: 0}},
		{"IP_SUCCESS", 0, nil},
		{"IP_NO_RESOURCES", 11006, nil},
		{"IP_BAD_OPTION", 11007, nil},
		{"IP_HW_ERROR", 11008, nil},
		{"IP_PACKET_TOO_BIG", 11009, nil},
		{"IP_REQ_TIMED_OUT", 11010, nil},
		{"IP_BAD_REQ", 11011, nil},
		{"IP_BAD_ROUTE", 11012, nil},
		{"IP_SOURCE_QUENCH", 11016, nil},
		{"IP_BAD_DESTINATION", 11018, nil},
		{"IP_GENERAL_FAILURE", 11050, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := tc.want
			if want != nil {
				w := *want
				w.From = netip.MustParseAddr("192.168.8.1")
				want = &w
			}
			sameICMPError(t, icmpErrorForStatus(tc.status, router), want)
		})
	}
	t.Run("no reporter", func(t *testing.T) {
		got := icmpErrorForStatus(11005, [4]byte{})
		assert.Assert(t, got != nil)
		assert.Assert(t, !got.From.IsValid(), "%v", got.From)
	})
}

// extendedErr is a struct sock_extended_err (linux/errqueue.h) with the
// offender's sockaddr_in after it.
func extendedErr(origin, typ, code uint8, info uint32, offender [4]byte) []byte {
	b := make([]byte, 32)
	binary.NativeEndian.PutUint32(b[0:], 113) // ee_errno: EHOSTUNREACH
	b[4], b[5], b[6] = origin, typ, code
	binary.NativeEndian.PutUint32(b[8:], info)
	binary.NativeEndian.PutUint16(b[16:], 2) // AF_INET
	copy(b[20:], offender[:])
	return b
}

// Linux's error queue (IP_RECVERR) tells the ICMP error and who reported it.
func TestParseExtendedErr(t *testing.T) {
	router := [4]byte{10, 0, 0, 1}
	for _, tc := range []struct {
		name string
		b    []byte
		want *ICMPError
	}{
		{"host unreachable", extendedErr(2, 3, 1, 0, router), &ICMPError{Type: 3, Code: 1, From: netip.MustParseAddr("10.0.0.1")}},
		{"TTL exceeded", extendedErr(2, 11, 0, 0, router), &ICMPError{Type: 11, Code: 0, From: netip.MustParseAddr("10.0.0.1")}},
		{"fragmentation needed", extendedErr(2, 3, 4, 1400, router), &ICMPError{Type: 3, Code: 4, MTU: 1400, From: netip.MustParseAddr("10.0.0.1")}},
		{"no offender", extendedErr(2, 3, 3, 0, router)[:16], &ICMPError{Type: 3, Code: 3}},
		{"a local error, not ICMP", extendedErr(1, 0, 0, 1500, router), nil},    // SO_EE_ORIGIN_LOCAL
		{"an ICMP type that is no error", extendedErr(2, 5, 0, 0, router), nil}, // redirect
		{"too short", []byte{1, 2, 3}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sameICMPError(t, parseExtendedErr(tc.b), tc.want)
		})
	}
}

// icmpMsg is an ICMP error of typ and code quoting an echo request with
// ident and seq to dst.
func icmpMsg(typ, code uint8, dst [4]byte, ident, seq uint16) []byte {
	m := make([]byte, 8+20+8)
	m[0], m[1] = typ, code
	q := m[8:]
	q[0] = 0x45
	q[9] = 1 // ICMP
	copy(q[12:], []byte{10, 0, 0, 2})
	copy(q[16:], dst[:])
	q[20] = 8 // echo request
	binary.BigEndian.PutUint16(q[24:], ident)
	binary.BigEndian.PutUint16(q[26:], seq)
	return m
}

// An ICMP datagram socket on macOS reads the ICMP errors about any echo
// request; the one about this request quotes its destination, identifier
// and sequence number.
func TestEchoErrorFrom(t *testing.T) {
	dst := netip.MustParseAddr("203.0.113.7")
	router := netip.MustParseAddr("192.168.8.1")
	for _, tc := range []struct {
		name string
		msg  []byte
		want *ICMPError
	}{
		{"port unreachable", icmpMsg(3, 3, dst.As4(), 1, 2), &ICMPError{Type: 3, Code: 3, From: router}},
		{"TTL exceeded", icmpMsg(11, 0, dst.As4(), 1, 2), &ICMPError{Type: 11, Code: 0, From: router}},
		{"another destination", icmpMsg(3, 3, [4]byte{203, 0, 113, 8}, 1, 2), nil},
		{"another identifier", icmpMsg(3, 3, dst.As4(), 9, 2), nil},
		{"another sequence number", icmpMsg(3, 3, dst.As4(), 1, 9), nil},
		{"an echo reply", icmpMsg(0, 0, dst.As4(), 1, 2), nil},
		{"cut short", icmpMsg(3, 3, dst.As4(), 1, 2)[:30], nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sameICMPError(t, echoErrorFrom(tc.msg, router, dst, 1, 2), tc.want)
		})
	}
}
