// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Package guestagent reaches Lima's guest agent in a Machine: over SSH to its
// Unix socket, through Cago's own network stack. Not over virtio-serial,
// which is not reliable (lima-vm/lima#2064), and with no port on the host or
// in the Machine.
package guestagent

import (
	"context"
	"fmt"
	"net"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

// Socket is where the guest agent listens in the Machine.
const Socket = "/run/lima-guestagent.sock"

// Dialer opens connections to the guest agent, sharing one SSH connection.
type Dialer struct {
	dial   func(context.Context) (net.Conn, error)
	config *ssh.ClientConfig

	mu     sync.Mutex
	client *ssh.Client
}

// NewDialer returns a Dialer that reaches the Machine's sshd with dial and
// logs in as user with key.
func NewDialer(dial func(context.Context) (net.Conn, error), user string, key ssh.Signer) *Dialer {
	return &Dialer{
		dial: dial,
		config: &ssh.ClientConfig{
			User: user,
			Auth: []ssh.AuthMethod{ssh.PublicKeys(key)},
			// dial reaches the Machine's sshd inside this process's own
			// network stack: nothing stands between to impersonate it.
			HostKeyCallback: ssh.InsecureIgnoreHostKey(), //nolint:gosec // see above
		},
	}
}

// DialContext opens a connection to the guest agent. A lost SSH connection
// (the Machine rebooted, sshd restarted) is replaced once.
func (d *Dialer) DialContext(ctx context.Context) (net.Conn, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for attempt := 0; ; attempt++ {
		if d.client == nil {
			client, err := d.connect(ctx)
			if err != nil {
				return nil, err
			}
			d.client = client
		}
		conn, err := d.client.Dial("unix", Socket)
		if err == nil {
			return conn, nil
		}
		d.client.Close()
		d.client = nil
		if attempt > 0 {
			return nil, fmt.Errorf("guest agent socket: %w", err)
		}
	}
}

func (d *Dialer) connect(ctx context.Context) (*ssh.Client, error) {
	conn, err := d.dial(ctx)
	if err != nil {
		return nil, fmt.Errorf("reaching the machine's sshd: %w", err)
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	c, chans, reqs, err := ssh.NewClientConn(conn, "machine", d.config)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("ssh to the machine: %w", err)
	}
	_ = conn.SetDeadline(time.Time{})
	return ssh.NewClient(c, chans, reqs), nil
}

// Close closes the SSH connection.
func (d *Dialer) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.client == nil {
		return nil
	}
	err := d.client.Close()
	d.client = nil
	return err
}
