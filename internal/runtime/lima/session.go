// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package lima

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/lima-vm/lima/v2/pkg/limatype"
	"github.com/lima-vm/lima/v2/pkg/limatype/dirnames"
	"github.com/lima-vm/lima/v2/pkg/limatype/filenames"
	"github.com/lima-vm/lima/v2/pkg/sshutil"
	"golang.org/x/crypto/ssh"

	"github.com/kakala666/cago/internal/app"
)

// Commands run in a Machine over SSH with Go's SSH client, not the ssh
// program: cagod has no terminal of its own to give ssh, and the client
// requests the caller's terminal (pty-req) and passes its resizes on
// (window-change) itself.

// sshTarget is how to reach and log in to a Machine's sshd. Tests point it
// at an in-process server.
type sshTarget struct {
	Machine string
	Addr    string // host:port
	User    string
	Key     ssh.Signer
	// HostKey is the host key Lima pinned when the Machine first booted.
	// The server must present it: after the Machine stops another process
	// may listen on its port, and Secrets are sent on this connection.
	HostKey ssh.PublicKey
}

// handshakeTimeout bounds reaching and logging in to the Machine's sshd.
const handshakeTimeout = 30 * time.Second

// targetOf is how to reach the instance's sshd: on its local port, as the
// Machine's user, with Lima's own key, its host key the pinned one.
func targetOf(inst *limatype.Instance) (sshTarget, error) {
	t := sshTarget{
		Machine: inst.Name,
		Addr:    net.JoinHostPort(inst.SSHAddress, strconv.Itoa(inst.SSHLocalPort)),
		User:    *inst.Config.User.Name,
	}
	configDir, err := dirnames.LimaConfigDir()
	if err != nil {
		return t, err
	}
	pem, err := os.ReadFile(filepath.Join(configDir, filenames.UserPrivateKey))
	if err != nil {
		return t, fmt.Errorf("the machines' ssh key: %w", err)
	}
	if t.Key, err = ssh.ParsePrivateKey(pem); err != nil {
		return t, fmt.Errorf("the machines' ssh key: %w", err)
	}
	if t.HostKey, err = sshutil.ReadPinnedHostKey(inst.Dir); err != nil {
		return t, err
	}
	return t, nil
}

// dial connects and logs in to t's sshd.
func (t sshTarget) dial(ctx context.Context) (*ssh.Client, error) {
	unreachable := func(err error) error { return &app.MachineUnreachableError{Machine: t.Machine, Err: err} }
	if t.HostKey == nil {
		// Lima pins it before the Machine counts as booted.
		return nil, unreachable(errors.New("no SSH host key is pinned for it yet"))
	}
	ctx, cancel := context.WithTimeout(ctx, handshakeTimeout)
	defer cancel()
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", t.Addr)
	if err != nil {
		return nil, unreachable(err)
	}
	deadline, _ := ctx.Deadline()
	_ = conn.SetDeadline(deadline)
	var mismatch *app.HostKeyMismatchError
	config := &ssh.ClientConfig{
		User: t.User,
		Auth: []ssh.AuthMethod{ssh.PublicKeys(t.Key)},
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			if bytes.Equal(key.Marshal(), t.HostKey.Marshal()) {
				return nil
			}
			mismatch = &app.HostKeyMismatchError{
				Machine: t.Machine, Got: ssh.FingerprintSHA256(key), Pinned: ssh.FingerprintSHA256(t.HostKey),
			}
			return mismatch
		},
		// The pinned key's type first, so that the server presents it.
		HostKeyAlgorithms: hostKeyAlgorithms(t.HostKey),
	}
	c, chans, reqs, err := ssh.NewClientConn(conn, t.Addr, config)
	if err != nil {
		conn.Close()
		if mismatch != nil {
			return nil, mismatch
		}
		return nil, unreachable(err)
	}
	_ = conn.SetDeadline(time.Time{})
	return ssh.NewClient(c, chans, reqs), nil
}

// hostKeyAlgorithms are the algorithms that verify key: an RSA key is
// signed with SHA-2, not the deprecated SHA-1.
func hostKeyAlgorithms(key ssh.PublicKey) []string {
	if key.Type() == ssh.KeyAlgoRSA {
		return []string{ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256}
	}
	return []string{key.Type()}
}

// runSession runs script, a shell command line, in t's Machine with stdio,
// on a terminal if stdio.TTY, and returns its exit code: a command killed by
// a signal exits with 128 + the signal's number, as in a shell. A session
// that ends without one is a SessionLostError. The session is closed when
// ctx is done.
func runSession(ctx context.Context, t sshTarget, script string, stdio app.ExecIO) (int, error) {
	client, err := t.dial(ctx)
	if err != nil {
		return 0, err
	}
	defer client.Close()
	sess, err := client.NewSession()
	if err != nil {
		return 0, &app.MachineUnreachableError{Machine: t.Machine, Err: err}
	}
	defer sess.Close()
	if stdio.TTY {
		size := latestSize(stdio.Size, stdio.Resize).Normalized()
		term := stdio.Term
		if term == "" {
			term = app.DefaultTerm
		}
		if err := sess.RequestPty(term, int(size.Rows), int(size.Columns), ssh.TerminalModes{}); err != nil {
			return 0, &app.MachineUnreachableError{Machine: t.Machine, Err: err}
		}
	}
	sess.Stdin, sess.Stdout, sess.Stderr = stdio.Stdin, stdio.Stdout, stdio.Stderr
	if err := sess.Start(script); err != nil {
		return 0, &app.MachineUnreachableError{Machine: t.Machine, Err: err}
	}

	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			client.Close() // ends the session in the Machine, and Wait
		case <-done:
		}
	}()
	if stdio.TTY && stdio.Resize != nil {
		go forwardResizes(sess, stdio.Resize, done)
	}
	err = sess.Wait()
	close(done)

	if err == nil {
		return 0, nil
	}
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	if exit, ok := errors.AsType[*ssh.ExitError](err); ok {
		if signal := exit.Signal(); signal != "" {
			return 128 + signalNumber(signal), nil
		}
		return exit.ExitStatus(), nil
	}
	return 0, &app.SessionLostError{Machine: t.Machine}
}

// latestSize is the newest usable size waiting on resize, else size.
func latestSize(size app.TerminalSize, resize <-chan app.TerminalSize) app.TerminalSize {
	for {
		select {
		case s := <-resize:
			if usable(s) {
				size = s
			}
		default:
			return size
		}
	}
}

// usable reports whether a terminal has a size at all: a hidden one
// reports 0, which is no size to give a command.
func usable(s app.TerminalSize) bool { return s.Columns > 0 && s.Rows > 0 }

// forwardResizes passes each usable size on to the session's terminal until
// done.
func forwardResizes(sess *ssh.Session, resize <-chan app.TerminalSize, done <-chan struct{}) {
	for {
		select {
		case s := <-resize:
			if !usable(s) {
				continue
			}
			s = s.Normalized()
			if sess.WindowChange(int(s.Rows), int(s.Columns)) != nil {
				return
			}
		case <-done:
			return
		}
	}
}

// signalNumber is the number of the Linux signal named name, as sshd names
// it (without SIG); 0 if unknown.
func signalNumber(name string) int {
	return map[string]int{
		"HUP": 1, "INT": 2, "QUIT": 3, "ILL": 4, "TRAP": 5, "ABRT": 6, "BUS": 7, "FPE": 8,
		"KILL": 9, "USR1": 10, "SEGV": 11, "USR2": 12, "PIPE": 13, "ALRM": 14, "TERM": 15,
		"STKFLT": 16, "CHLD": 17, "CONT": 18, "STOP": 19, "TSTP": 20, "TTIN": 21, "TTOU": 22,
		"URG": 23, "XCPU": 24, "XFSZ": 25, "VTALRM": 26, "PROF": 27, "WINCH": 28, "IO": 29,
		"PWR": 30, "SYS": 31,
	}[name]
}
