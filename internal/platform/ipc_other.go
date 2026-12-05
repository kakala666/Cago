// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package platform

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
)

// Listen listens on a Unix socket in a directory only the current user can
// enter. A stale socket file is replaced; a live one (another cagod) is not.
func Listen(ep Endpoint) (net.Listener, error) {
	if ep.Network != "unix" {
		return nil, fmt.Errorf("unsupported endpoint network %q", ep.Network)
	}
	if err := os.MkdirAll(filepath.Dir(ep.Address), 0o700); err != nil {
		return nil, err
	}
	if c, err := net.Dial("unix", ep.Address); err == nil {
		c.Close()
		return nil, fmt.Errorf("%s: another cagod is already listening", ep.Address)
	}
	if err := os.Remove(ep.Address); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	l, err := net.Listen("unix", ep.Address)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(ep.Address, 0o600); err != nil {
		l.Close()
		return nil, err
	}
	return l, nil
}

// Dial connects to cagod's Unix socket.
func Dial(ctx context.Context, ep Endpoint) (net.Conn, error) {
	var d net.Dialer
	return d.DialContext(ctx, "unix", ep.Address)
}
