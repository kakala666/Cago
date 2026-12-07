// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package egress

import (
	"errors"
	"net"
	"unsafe"

	"golang.org/x/sys/windows"
)

// reportICMPErrors has c's reads fail when the destination answers port
// unreachable, as they do on Linux and macOS: Go turns that off on Windows
// (go.dev/issue/5834), where the read then fails with WSAECONNRESET.
func reportICMPErrors(c *net.UDPConn) error {
	raw, err := c.SyscallConn()
	if err != nil {
		return err
	}
	var ioctlErr error
	err = raw.Control(func(fd uintptr) {
		flag := uint32(1)
		var ret uint32
		ioctlErr = windows.WSAIoctl(windows.Handle(fd), windows.SIO_UDP_CONNRESET,
			(*byte)(unsafe.Pointer(&flag)), uint32(unsafe.Sizeof(flag)), nil, 0, &ret, nil, 0)
	})
	if err != nil {
		return err
	}
	return ioctlErr
}

// hostICMPError is the ICMP error that err, from c, stands for; nil when it
// stands for none. Windows tells a UDP socket only that the destination
// answered port unreachable, and not who reported it; network and host
// unreachable are mapped too, should a read or write report them.
func hostICMPError(_ *net.UDPConn, err error) *ICMPError {
	if icmpErr, ok := errors.AsType[*ICMPError](err); ok {
		return icmpErr
	}
	switch {
	case errors.Is(err, windows.WSAECONNRESET):
		return &ICMPError{Type: icmpDstUnreachable, Code: codePortUnreachable}
	case errors.Is(err, windows.WSAENETUNREACH):
		return &ICMPError{Type: icmpDstUnreachable, Code: codeNetUnreachable}
	case errors.Is(err, windows.WSAEHOSTUNREACH):
		return &ICMPError{Type: icmpDstUnreachable, Code: codeHostUnreachable}
	}
	return nil
}
