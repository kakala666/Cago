// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package lima

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/app"
)

func TestSession_ATerminalOfTheGivenTypeAndSize(t *testing.T) {
	t.Parallel()
	s := newTestSSHD(t, func(sess *testSession) {
		_, _ = sess.ch.Write([]byte("hi"))
		sess.exit(3)
	})
	var out bytes.Buffer

	code, err := runSession(t.Context(), s.target(), "exec bash -l", app.ExecIO{
		Stdout: &out, TTY: true, Term: "screen-256color", Size: app.TerminalSize{Columns: 132, Rows: 43},
	})

	assert.NilError(t, err)
	assert.Equal(t, code, 3, "the command's exit code")
	assert.Equal(t, out.String(), "hi")
	sess := s.started()[0]
	assert.Equal(t, sess.Command, "exec bash -l")
	assert.Assert(t, sess.PTY != nil, "a terminal")
	assert.Equal(t, sess.PTY.Term, "screen-256color")
	assert.Equal(t, [2]uint32{sess.PTY.Columns, sess.PTY.Rows}, [2]uint32{132, 43})
}

func TestSession_TerminalDefaults(t *testing.T) {
	t.Parallel()
	s := newTestSSHD(t, func(sess *testSession) { sess.exit(0) })

	_, err := runSession(t.Context(), s.target(), "true", app.ExecIO{TTY: true})

	assert.NilError(t, err)
	pty := s.started()[0].PTY
	assert.Equal(t, pty.Term, "xterm-256color")
	assert.Equal(t, [2]uint32{pty.Columns, pty.Rows}, [2]uint32{80, 24}, "no size: 80×24")
}

func TestSession_ResizesReachTheTerminal(t *testing.T) {
	t.Parallel()
	resize := make(chan app.TerminalSize, 1)
	s := newTestSSHD(t, func(sess *testSession) {
		// Sizes that make no sense are skipped; huge ones capped.
		resize <- app.TerminalSize{}
		resize <- app.TerminalSize{Columns: 1 << 20, Rows: 50}
		size := <-sess.Resizes
		_, _ = fmt.Fprintf(sess.ch, "%dx%d", size.Columns, size.Rows)
		sess.exit(0)
	})
	var out bytes.Buffer

	_, err := runSession(t.Context(), s.target(), "vim", app.ExecIO{
		Stdout: &out, TTY: true, Size: app.TerminalSize{Columns: 100, Rows: 30}, Resize: resize,
	})

	assert.NilError(t, err)
	assert.Equal(t, out.String(), "4096x50")
}

func TestSession_StartsWithTheLatestSize(t *testing.T) {
	t.Parallel()
	s := newTestSSHD(t, func(sess *testSession) { sess.exit(0) })
	resize := make(chan app.TerminalSize, 1)
	resize <- app.TerminalSize{Columns: 120, Rows: 40} // while the Machine was starting

	_, err := runSession(t.Context(), s.target(), "true", app.ExecIO{
		TTY: true, Size: app.TerminalSize{Columns: 100, Rows: 30}, Resize: resize,
	})

	assert.NilError(t, err)
	pty := s.started()[0].PTY
	assert.Equal(t, [2]uint32{pty.Columns, pty.Rows}, [2]uint32{120, 40})
}

func TestSession_WithoutATerminal(t *testing.T) {
	t.Parallel()
	s := newTestSSHD(t, func(sess *testSession) {
		in, _ := io.ReadAll(sess.ch)
		_, _ = sess.ch.Write(bytes.ToUpper(in))
		_, _ = sess.ch.Stderr().Write([]byte("done"))
		sess.exit(0)
	})
	var out, errOut bytes.Buffer

	code, err := runSession(t.Context(), s.target(), "tr a-z A-Z", app.ExecIO{
		Stdin: strings.NewReader("hello"), Stdout: &out, Stderr: &errOut,
	})

	assert.NilError(t, err)
	assert.Equal(t, code, 0)
	assert.Equal(t, out.String(), "HELLO", "the input, to its end")
	assert.Equal(t, errOut.String(), "done", "errors apart")
	assert.Assert(t, s.started()[0].PTY == nil, "no terminal")
}

func TestSession_ASignalIs128PlusItsNumber(t *testing.T) {
	t.Parallel()
	for signal, want := range map[string]int{"KILL": 137, "INT": 130, "TERM": 143, "USR1": 138, "WINCH": 156} {
		s := newTestSSHD(t, func(sess *testSession) { sess.killed(signal) })
		code, err := runSession(t.Context(), s.target(), "sleep 100", app.ExecIO{})
		assert.NilError(t, err, signal)
		assert.Equal(t, code, want, signal)
	}
}

func TestSession_EndingWithoutAnExitCodeIsAnError(t *testing.T) {
	t.Parallel()
	s := newTestSSHD(t, func(sess *testSession) { _ = sess.ch.Close() }) // the Machine stopped

	_, err := runSession(t.Context(), s.target(), "sleep 100", app.ExecIO{})

	lost, ok := errors.AsType[*app.SessionLostError](err)
	assert.Assert(t, ok, "got %v", err)
	assert.Equal(t, lost.Machine, "work")
}

func TestSession_EndsWhenTheCallerGoes(t *testing.T) {
	t.Parallel()
	running := make(chan *testSession, 1)
	s := newTestSSHD(t, func(sess *testSession) { running <- sess })
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		_, err := runSession(ctx, s.target(), "sleep 100", app.ExecIO{})
		done <- err
	}()
	sess := <-running

	cancel()

	assert.ErrorIs(t, <-done, context.Canceled)
	select {
	case <-sess.Closed:
	case <-time.After(10 * time.Second):
		assert.Assert(t, false, "the session is still open in the Machine")
	}
}

func TestSession_RefusesAnotherHostKey(t *testing.T) {
	t.Parallel()
	s := newTestSSHD(t, func(sess *testSession) { sess.exit(0) })
	target := s.target()
	target.HostKey = newSigner(t).PublicKey() // what the Machine pinned
	var in bytes.Buffer
	in.WriteString("TOKEN=secret\n")

	_, err := runSession(t.Context(), target, "cat > /run/cago/secrets.env", app.ExecIO{Stdin: &in})

	mismatch, ok := errors.AsType[*app.HostKeyMismatchError](err)
	assert.Assert(t, ok, "got %v", err)
	assert.Equal(t, mismatch.Machine, "work")
	assert.Assert(t, strings.HasPrefix(mismatch.Got, "SHA256:"), mismatch.Got)
	assert.Equal(t, len(s.started()), 0, "nothing ran")
}

func TestSession_RefusesWithoutAPinnedHostKey(t *testing.T) {
	t.Parallel()
	s := newTestSSHD(t, func(sess *testSession) { sess.exit(0) })
	target := s.target()
	target.HostKey = nil

	_, err := runSession(t.Context(), target, "true", app.ExecIO{})

	_, ok := errors.AsType[*app.MachineUnreachableError](err)
	assert.Assert(t, ok, "got %v", err)
	assert.Equal(t, len(s.started()), 0, "nothing ran")
}

func TestSession_AMachineThatCannotBeReached(t *testing.T) {
	t.Parallel()
	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	assert.NilError(t, err)
	target := newTestSSHD(t, nil).target()
	target.Addr = ln.Addr().String()
	ln.Close() // nothing listens there any more

	_, err = runSession(t.Context(), target, "true", app.ExecIO{})

	unreachable, ok := errors.AsType[*app.MachineUnreachableError](err)
	assert.Assert(t, ok, "got %v", err)
	assert.Equal(t, unreachable.Machine, "work")
}

func TestInjectSecrets_SendsTheValuesOnStdin(t *testing.T) {
	t.Parallel()
	got := make(chan string, 1)
	s := newTestSSHD(t, func(sess *testSession) {
		in, _ := io.ReadAll(sess.ch)
		got <- sess.Command + "\n" + string(in)
		sess.exit(0)
	})

	assert.NilError(t, injectSecrets(t.Context(), s.target(), map[string]string{"TOKEN": "s3cret"}))

	sent := <-got
	command, input, _ := strings.Cut(sent, "\n")
	assert.Assert(t, strings.Contains(command, "cat > "+secretsFile), command)
	assert.Assert(t, !strings.Contains(command, "s3cret"), "values never in the command line")
	assert.Equal(t, input, "TOKEN=s3cret\n")
}

func TestInjectSecrets_Fails(t *testing.T) {
	t.Parallel()
	s := newTestSSHD(t, func(sess *testSession) {
		_, _ = sess.ch.Stderr().Write([]byte("no space left on device"))
		sess.exit(1)
	})

	err := injectSecrets(t.Context(), s.target(), nil)

	assert.ErrorContains(t, err, "no space left on device")
}
