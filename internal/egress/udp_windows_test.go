// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package egress

import (
	"fmt"
	"net"
	"testing"

	"golang.org/x/sys/windows"
)

// The errors with which Windows reports the ICMP errors to a UDP socket.
func TestHostICMPErrorOnWindows(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want *ICMPError
	}{
		{&net.OpError{Op: "read", Err: windows.WSAECONNRESET}, &ICMPError{Type: 3, Code: 3}},
		{&net.OpError{Op: "write", Err: windows.WSAENETUNREACH}, &ICMPError{Type: 3, Code: 0}},
		{&net.OpError{Op: "read", Err: windows.WSAEHOSTUNREACH}, &ICMPError{Type: 3, Code: 1}},
		{fmt.Errorf("wrapped: %w", &ICMPError{Type: 11, Code: 0}), &ICMPError{Type: 11, Code: 0}},
		{&net.OpError{Op: "read", Err: windows.WSAENOBUFS}, nil},
		{net.ErrClosed, nil},
	} {
		t.Run(tc.err.Error(), func(t *testing.T) {
			sameICMPError(t, hostICMPError(nil, tc.err), tc.want)
		})
	}
}
