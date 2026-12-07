// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

//go:build !linux && !windows

package egress

import "syscall"

// keepICMPErrors does nothing: only Linux has an error queue.
func keepICMPErrors(syscall.Conn) error { return nil }

// readICMPError finds nothing: only Linux has an error queue.
func readICMPError(syscall.Conn) *ICMPError { return nil }
