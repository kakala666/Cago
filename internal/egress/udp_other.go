// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package egress

import (
	"errors"
	"net"
	"syscall"
)

// reportICMPErrors has c keep the ICMP errors its destination answers with,
// where the host can (Linux's error queue, see errqueue_linux.go). A
// connected UDP socket's reads already fail on port unreachable, and on
// macOS on network and host unreachable too.
func reportICMPErrors(c *net.UDPConn) error { return keepICMPErrors(c) }

// hostICMPError is the ICMP error that err, from c, stands for; nil when it
// stands for none. Linux's error queue tells the error exactly, and who
// reported it; otherwise the error number tells only what kind it is (macOS
// reports network unreachable as host unreachable).
func hostICMPError(c *net.UDPConn, err error) *ICMPError {
	if icmpErr, ok := errors.AsType[*ICMPError](err); ok {
		return icmpErr
	}
	errno, ok := errors.AsType[syscall.Errno](err)
	if !ok {
		return nil
	}
	if c != nil {
		if icmpErr := readICMPError(c); icmpErr != nil {
			return icmpErr
		}
	}
	return icmpErrorOfErrno(errno)
}

// icmpErrorOfErrno is the ICMP error a socket's error number stands for.
func icmpErrorOfErrno(errno syscall.Errno) *ICMPError {
	switch errno {
	case syscall.ECONNREFUSED:
		return &ICMPError{Type: icmpDstUnreachable, Code: codePortUnreachable}
	case syscall.ENETUNREACH:
		return &ICMPError{Type: icmpDstUnreachable, Code: codeNetUnreachable}
	case syscall.EHOSTUNREACH:
		return &ICMPError{Type: icmpDstUnreachable, Code: codeHostUnreachable}
	}
	return nil
}
