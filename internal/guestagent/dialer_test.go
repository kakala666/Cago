// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package guestagent_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"testing"

	"golang.org/x/crypto/ssh"
	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/guestagent"
)

// sshd is an in-process SSH server that echoes on any Unix socket a client
// opens, recording the paths.
type sshd struct {
	config      *ssh.ServerConfig
	clientKey   ssh.Signer
	handshakes  atomic.Int32
	mu          sync.Mutex
	paths       []string
	connections []net.Conn
	addr        string
}

func newSSHD(t *testing.T) *sshd {
	t.Helper()
	_, hostPriv, err := ed25519.GenerateKey(rand.Reader)
	assert.NilError(t, err)
	hostKey, err := ssh.NewSignerFromKey(hostPriv)
	assert.NilError(t, err)
	_, clientPriv, err := ed25519.GenerateKey(rand.Reader)
	assert.NilError(t, err)
	clientKey, err := ssh.NewSignerFromKey(clientPriv)
	assert.NilError(t, err)
	s := &sshd{clientKey: clientKey}
	s.config = &ssh.ServerConfig{
		PublicKeyCallback: func(meta ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if meta.User() == "cago" && bytes.Equal(key.Marshal(), clientKey.PublicKey().Marshal()) {
				return nil, nil
			}
			return nil, io.EOF
		},
	}
	s.config.AddHostKey(hostKey)
	s.listen(t)
	return s
}

// listen serves on a loopback port. (net.Pipe would deadlock: both sides of
// an SSH handshake write first.)
func (s *sshd) listen(t *testing.T) {
	t.Helper()
	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	assert.NilError(t, err)
	t.Cleanup(func() { ln.Close() })
	s.addr = ln.Addr().String()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			s.mu.Lock()
			s.connections = append(s.connections, c)
			s.mu.Unlock()
			go s.serve(c)
		}
	}()
}

// dial returns a connection to this server, as the network stack would to
// the Machine's sshd.
func (s *sshd) dial(ctx context.Context) (net.Conn, error) {
	var d net.Dialer
	return d.DialContext(ctx, "tcp", s.addr)
}

func (s *sshd) serve(c net.Conn) {
	_, chans, reqs, err := ssh.NewServerConn(c, s.config)
	if err != nil {
		return
	}
	s.handshakes.Add(1)
	go ssh.DiscardRequests(reqs)
	for nc := range chans {
		if nc.ChannelType() != "direct-streamlocal@openssh.com" {
			_ = nc.Reject(ssh.UnknownChannelType, "no")
			continue
		}
		var req struct {
			SocketPath string
			Reserved0  string
			Reserved1  uint32
		}
		if err := ssh.Unmarshal(nc.ExtraData(), &req); err != nil {
			_ = nc.Reject(ssh.ConnectionFailed, err.Error())
			continue
		}
		s.mu.Lock()
		s.paths = append(s.paths, req.SocketPath)
		s.mu.Unlock()
		ch, chReqs, err := nc.Accept()
		if err != nil {
			continue
		}
		go ssh.DiscardRequests(chReqs)
		go func() { _, _ = io.Copy(ch, ch); ch.Close() }()
	}
}

// dropAll cuts every SSH connection, as a Machine restart would.
func (s *sshd) dropAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.connections {
		c.Close()
	}
}

func (s *sshd) dialer() *guestagent.Dialer {
	return guestagent.NewDialer(s.dial, "cago", s.clientKey)
}

func roundTrip(t *testing.T, c net.Conn, msg string) {
	t.Helper()
	_, err := c.Write([]byte(msg))
	assert.NilError(t, err)
	buf := make([]byte, len(msg))
	_, err = io.ReadFull(c, buf)
	assert.NilError(t, err)
	assert.Equal(t, string(buf), msg)
}

func TestTheGuestAgentIsReachedThroughItsSocket(t *testing.T) {
	t.Parallel()
	s := newSSHD(t)
	d := s.dialer()
	defer d.Close()

	c, err := d.DialContext(t.Context())
	assert.NilError(t, err)
	defer c.Close()
	roundTrip(t, c, "guest agent request")
	s.mu.Lock()
	defer s.mu.Unlock()
	assert.DeepEqual(t, s.paths, []string{"/run/lima-guestagent.sock"})
}

func TestConnectionsShareOneSSHConnection(t *testing.T) {
	t.Parallel()
	s := newSSHD(t)
	d := s.dialer()
	defer d.Close()

	for range 3 {
		c, err := d.DialContext(t.Context())
		assert.NilError(t, err)
		roundTrip(t, c, "ping")
		c.Close()
	}
	assert.Equal(t, s.handshakes.Load(), int32(1))
}

func TestALostSSHConnectionIsReplaced(t *testing.T) {
	t.Parallel()
	s := newSSHD(t)
	d := s.dialer()
	defer d.Close()

	c, err := d.DialContext(t.Context())
	assert.NilError(t, err)
	roundTrip(t, c, "before")
	c.Close()

	s.dropAll()
	c, err = d.DialContext(t.Context())
	assert.NilError(t, err, "the dialer must reconnect")
	defer c.Close()
	roundTrip(t, c, "after")
	assert.Equal(t, s.handshakes.Load(), int32(2))
}
