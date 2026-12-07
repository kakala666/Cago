// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package egress

import (
	"errors"
	"net"
	"unsafe"

	"golang.org/x/sys/windows"
)

// reportPortUnreachable has c's reads fail when the destination answers
// port unreachable, as they do on Linux and macOS: Go turns that off on
// Windows (go.dev/issue/5834), where the read then fails with WSAECONNRESET.
func reportPortUnreachable(c *net.UDPConn) error {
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

// isPortUnreachable reports that err is the destination answering port
// unreachable.
func isPortUnreachable(err error) bool {
	return errors.Is(err, windows.WSAECONNRESET)
}
