// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package egress

import (
	"errors"
	"net"
	"syscall"
)

// reportPortUnreachable does nothing: on Linux and macOS a connected UDP
// socket's reads already fail when the destination answers port
// unreachable.
func reportPortUnreachable(*net.UDPConn) error { return nil }

// isPortUnreachable reports that err is the destination answering port
// unreachable.
func isPortUnreachable(err error) bool {
	return errors.Is(err, syscall.ECONNREFUSED)
}
