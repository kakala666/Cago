// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package egress

import (
	"syscall"

	"golang.org/x/sys/unix"
)

// keepICMPErrors sets IP_RECVERR on c: the ICMP errors its destinations
// answer with go to its error queue, with who reported them, and its reads
// fail on all of them (without it, Linux drops network and host
// unreachable, and a ping socket all of them).
func keepICMPErrors(c syscall.Conn) error {
	raw, err := c.SyscallConn()
	if err != nil {
		return err
	}
	var sockErr error
	if err := raw.Control(func(fd uintptr) {
		sockErr = unix.SetsockoptInt(int(fd), unix.SOL_IP, unix.IP_RECVERR, 1)
	}); err != nil {
		return err
	}
	return sockErr
}

// readICMPError takes the oldest ICMP error from c's error queue; nil when
// there is none.
func readICMPError(c syscall.Conn) *ICMPError {
	raw, err := c.SyscallConn()
	if err != nil {
		return nil
	}
	var icmpErr *ICMPError
	_ = raw.Control(func(fd uintptr) {
		data := make([]byte, 576)
		oob := make([]byte, 512)
		_, oobn, _, _, err := unix.Recvmsg(int(fd), data, oob, unix.MSG_ERRQUEUE|unix.MSG_DONTWAIT)
		if err != nil {
			return
		}
		msgs, err := unix.ParseSocketControlMessage(oob[:oobn])
		if err != nil {
			return
		}
		for _, m := range msgs {
			if m.Header.Level == unix.SOL_IP && m.Header.Type == unix.IP_RECVERR {
				if e := parseExtendedErr(m.Data); e != nil {
					icmpErr = e
					return
				}
			}
		}
	})
	return icmpErr
}
