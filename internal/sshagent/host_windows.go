// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package sshagent

import (
	"context"
	"net"
	"time"

	"github.com/Microsoft/go-winio"
)

// hostAgentPipe is the agent of Windows' own OpenSSH (the "ssh-agent" service).
const hostAgentPipe = `\\.\pipe\openssh-ssh-agent`

func dialHostAgent() (net.Conn, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return winio.DialPipeContext(ctx, hostAgentPipe)
}
