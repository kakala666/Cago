// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package lima

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"net"
	"sync"
	"testing"

	"golang.org/x/crypto/ssh"
	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/app"
)

// testSSHD is an in-process SSH server standing in for a Machine's sshd.
// Each session's command (exec, or "" for shell) runs handle, which answers
// on the channel and ends the session as it likes.
type testSSHD struct {
	hostKey   ssh.Signer
	clientKey ssh.Signer
	addr      string
	handle    func(*testSession)

	mu       sync.Mutex
	sessions []*testSession
}

// testSession is one session as the server saw it.
type testSession struct {
	ch      ssh.Channel
	Command string // "" for a shell
	Shell   bool
	PTY     *ptyRequest
	// Resizes receives each window-change, in order.
	Resizes chan app.TerminalSize
	// Closed is closed once the client has closed the channel or connection.
	Closed chan struct{}
}

type ptyRequest struct {
	Term          string
	Columns, Rows uint32
	Width, Height uint32
	Modes         string
}

func newTestSSHD(t *testing.T, handle func(*testSession)) *testSSHD {
	t.Helper()
	s := &testSSHD{hostKey: newSigner(t), clientKey: newSigner(t), handle: handle}
	config := &ssh.ServerConfig{
		PublicKeyCallback: func(meta ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if meta.User() == GuestUser && bytes.Equal(key.Marshal(), s.clientKey.PublicKey().Marshal()) {
				return nil, nil
			}
			return nil, errors.New("unknown key")
		},
	}
	config.AddHostKey(s.hostKey)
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
			go s.serve(c, config)
		}
	}()
	return s
}

func newSigner(t *testing.T) ssh.Signer {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	assert.NilError(t, err)
	signer, err := ssh.NewSignerFromKey(priv)
	assert.NilError(t, err)
	return signer
}

// target is how the runtime reaches this server, its host key pinned.
func (s *testSSHD) target() sshTarget {
	return sshTarget{Machine: "work", Addr: s.addr, User: GuestUser, Key: s.clientKey, HostKey: s.hostKey.PublicKey()}
}

// started returns the sessions that ran a command or shell so far.
func (s *testSSHD) started() []*testSession {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]*testSession(nil), s.sessions...)
}

func (s *testSSHD) serve(c net.Conn, config *ssh.ServerConfig) {
	conn, chans, reqs, err := ssh.NewServerConn(c, config)
	if err != nil {
		return
	}
	defer conn.Close()
	go ssh.DiscardRequests(reqs)
	for nc := range chans {
		if nc.ChannelType() != "session" {
			_ = nc.Reject(ssh.UnknownChannelType, "sessions only")
			continue
		}
		ch, chReqs, err := nc.Accept()
		if err != nil {
			continue
		}
		go s.session(ch, chReqs)
	}
}

func (s *testSSHD) session(ch ssh.Channel, reqs <-chan *ssh.Request) {
	sess := &testSession{ch: ch, Resizes: make(chan app.TerminalSize, 16), Closed: make(chan struct{})}
	started := false
	for req := range reqs {
		switch req.Type {
		case "pty-req":
			var pty ptyRequest
			if ssh.Unmarshal(req.Payload, &pty) != nil || started {
				_ = req.Reply(false, nil)
				continue
			}
			sess.PTY = &pty
			_ = req.Reply(true, nil)
		case "window-change":
			var size struct{ Columns, Rows, Width, Height uint32 }
			if ssh.Unmarshal(req.Payload, &size) == nil {
				sess.Resizes <- app.TerminalSize{Columns: size.Columns, Rows: size.Rows}
			}
		case "exec", "shell":
			if req.Type == "exec" {
				var cmd struct{ Command string }
				if ssh.Unmarshal(req.Payload, &cmd) != nil || started {
					_ = req.Reply(false, nil)
					continue
				}
				sess.Command = cmd.Command
			}
			sess.Shell = req.Type == "shell"
			started = true
			_ = req.Reply(true, nil)
			s.mu.Lock()
			s.sessions = append(s.sessions, sess)
			s.mu.Unlock()
			go s.handle(sess)
		default:
			if req.WantReply {
				_ = req.Reply(false, nil)
			}
		}
	}
	close(sess.Closed)
}

// exit ends the session with the command's exit status.
func (s *testSession) exit(code uint32) {
	_, _ = s.ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{code}))
	_ = s.ch.Close()
}

// killed ends the session as a command killed by signal (e.g. "KILL").
func (s *testSession) killed(signal string) {
	_, _ = s.ch.SendRequest("exit-signal", false, ssh.Marshal(struct {
		Signal     string
		CoreDumped bool
		Error      string
		Lang       string
	}{Signal: signal}))
	_ = s.ch.Close()
}
