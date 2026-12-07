// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package egress

import (
	"fmt"
	"net"
	"syscall"
	"testing"
)

// The errors with which Linux (without its error queue) and macOS report
// the ICMP errors to a connected UDP socket.
func TestHostICMPErrorOnUnix(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want *ICMPError
	}{
		{&net.OpError{Op: "read", Err: syscall.ECONNREFUSED}, &ICMPError{Type: 3, Code: 3}},
		{&net.OpError{Op: "read", Err: syscall.ENETUNREACH}, &ICMPError{Type: 3, Code: 0}},
		{&net.OpError{Op: "read", Err: syscall.EHOSTUNREACH}, &ICMPError{Type: 3, Code: 1}},
		{fmt.Errorf("wrapped: %w", &ICMPError{Type: 11, Code: 0}), &ICMPError{Type: 11, Code: 0}},
		{&net.OpError{Op: "read", Err: syscall.ENOBUFS}, nil},
		{net.ErrClosed, nil},
	} {
		t.Run(tc.err.Error(), func(t *testing.T) {
			sameICMPError(t, hostICMPError(nil, tc.err), tc.want)
		})
	}
}
