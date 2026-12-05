// SPDX-FileCopyrightText: Copyright The Lima Authors
// SPDX-License-Identifier: Apache-2.0

package portfwd

import (
	"syscall"

	"golang.org/x/sys/windows"
)

// soExclusiveAddrUse is SO_EXCLUSIVEADDRUSE, defined in winsock2.h as
// ((int)(~SO_REUSEADDR)); x/sys/windows does not define it.
const soExclusiveAddrUse = ^windows.SO_REUSEADDR

// Control (Cago) claims the port exclusively. On Windows SO_REUSEADDR does
// not mean what it does on Unix: it lets a socket bind a port another socket
// is listening on, so two VMs forwarding the same port would both "succeed"
// and split the connections between them. SO_EXCLUSIVEADDRUSE makes the
// second bind fail, so the conflict is seen and another port can be chosen.
func Control(_, _ string, c syscall.RawConn) (err error) {
	controlErr := c.Control(func(fd uintptr) {
		err = windows.SetsockoptInt(windows.Handle(int(fd)), windows.SOL_SOCKET, soExclusiveAddrUse, 1)
		if err != nil {
			return
		}
	})
	if controlErr != nil {
		err = controlErr
	}
	return err
}
