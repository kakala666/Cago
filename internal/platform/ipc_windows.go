// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"context"
	"fmt"
	"net"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

// Listen listens on a named pipe only the current user can open; go-winio
// also sets PIPE_REJECT_REMOTE_CLIENTS. A pipe that already exists (another
// cagod) cannot be taken over.
func Listen(ep Endpoint) (net.Listener, error) {
	if ep.Network != "pipe" {
		return nil, fmt.Errorf("unsupported endpoint network %q on Windows", ep.Network)
	}
	sid, err := currentUserSID()
	if err != nil {
		return nil, err
	}
	return winio.ListenPipe(ep.Address, &winio.PipeConfig{SecurityDescriptor: PipeSecurityDescriptor(sid)})
}

// Dial connects to cagod's named pipe.
func Dial(ctx context.Context, ep Endpoint) (net.Conn, error) {
	return winio.DialPipeContext(ctx, ep.Address)
}

func currentUserSID() (string, error) {
	token := windows.GetCurrentProcessToken()
	user, err := token.GetTokenUser()
	if err != nil {
		return "", fmt.Errorf("reading the current user: %w", err)
	}
	return user.User.Sid.String(), nil
}
