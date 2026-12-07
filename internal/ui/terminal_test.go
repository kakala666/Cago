// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"gotest.tools/v3/assert"
	is "gotest.tools/v3/assert/cmp"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/cagodtest"
	"github.com/kakala666/cago/internal/client"
	"github.com/kakala666/cago/internal/i18n"
	"github.com/kakala666/cago/internal/ui"
)

var errPeerGone = errors.New("connection closed")

// memConn is the frontend's end and the Go end of one stream, in memory, as
// a Wails Stream connection is between the page and cago-ui.
type memConn struct {
	ctx    context.Context
	cancel context.CancelFunc
	toGo   chan []byte
	toPage chan []byte
	closed chan struct{}
	once   sync.Once
}

func newMemConn(t *testing.T) *memConn {
	ctx, cancel := context.WithCancel(t.Context())
	return &memConn{ctx: ctx, cancel: cancel, toGo: make(chan []byte, 16), toPage: make(chan []byte), closed: make(chan struct{})}
}

// The Go end, ui.Conn.

func (c *memConn) Context() context.Context { return c.ctx }

func (c *memConn) Send(data []byte) error {
	select {
	case c.toPage <- data:
		return nil
	case <-c.closed:
		return errPeerGone
	}
}

func (c *memConn) Receive() ([]byte, error) {
	select {
	case data := <-c.toGo:
		return data, nil
	case <-c.closed:
		return nil, errPeerGone
	}
}

func (c *memConn) Close() error {
	c.once.Do(func() {
		close(c.closed)
		c.cancel()
	})
	return nil
}

// The page's end.

func (c *memConn) pageSend(t *testing.T, data []byte) {
	t.Helper()
	select {
	case c.toGo <- data:
	case <-c.closed:
		assert.Assert(t, false, "the session ended")
	}
}

func (c *memConn) pageSendJSON(t *testing.T, kind byte, v any) {
	t.Helper()
	data, err := json.Marshal(v)
	assert.NilError(t, err)
	c.pageSend(t, append([]byte{kind}, data...))
}

// next returns the next frame to the page, or nil once the session has
// closed the connection.
func (c *memConn) next(t *testing.T) []byte {
	t.Helper()
	select {
	case data := <-c.toPage:
		return data
	case <-c.closed:
		return nil
	case <-time.After(10 * time.Second):
		assert.Assert(t, false, "no frame from the session")
		return nil
	}
}

// outputUntil reads output frames until what they carry ends with want.
func (c *memConn) outputUntil(t *testing.T, want string) string {
	t.Helper()
	var got strings.Builder
	for !strings.HasSuffix(got.String(), want) {
		frame := c.next(t)
		assert.Assert(t, len(frame) > 0, "the session ended before %q; output so far: %q", want, got.String())
		assert.Equal(t, frame[0], ui.TerminalOutput, "an output frame, while waiting for %q; got %q", want, frame)
		got.Write(frame[1:])
	}
	return got.String()
}

// end reads the session's last frame, then checks that the connection closes.
func (c *memConn) end(t *testing.T) ui.TerminalEnd {
	t.Helper()
	frame := c.next(t)
	assert.Assert(t, len(frame) > 0, "an end frame before the connection closes")
	assert.Equal(t, frame[0], ui.TerminalEnded, "got %q", frame)
	var end ui.TerminalEnd
	assert.NilError(t, json.Unmarshal(frame[1:], &end))
	assert.Assert(t, is.Nil(c.next(t)), "nothing after the end frame")
	return end
}

// execRecorder is cagod's client, recording what the sessions send to Exec.
type execRecorder struct {
	cagov1.CagoServiceClient
	mu   sync.Mutex
	sent []*cagov1.ExecRequest
}

func (r *execRecorder) Exec(ctx context.Context, opts ...grpc.CallOption) (grpc.BidiStreamingClient[cagov1.ExecRequest, cagov1.ExecResponse], error) {
	s, err := r.CagoServiceClient.Exec(ctx, opts...)
	return recordedExec{s, r}, err
}

func (r *execRecorder) requests() []*cagov1.ExecRequest {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]*cagov1.ExecRequest(nil), r.sent...)
}

type recordedExec struct {
	grpc.BidiStreamingClient[cagov1.ExecRequest, cagov1.ExecResponse]
	r *execRecorder
}

func (s recordedExec) Send(req *cagov1.ExecRequest) error {
	s.r.mu.Lock()
	s.r.sent = append(s.r.sent, req)
	s.r.mu.Unlock()
	return s.BidiStreamingClient.Send(req)
}

// terminals returns the terminal sessions' server on d, in English, and what
// it sends to Exec.
func terminals(t *testing.T, d *cagodtest.Cagod) (*ui.Terminals, *execRecorder) {
	t.Helper()
	rec := &execRecorder{CagoServiceClient: d.Client}
	b := ui.Connect(t.Context(), i18n.New(i18n.English), client.EnsureOptions{
		Connect: func(context.Context) (cagov1.CagoServiceClient, func(), error) { return rec, func() {}, nil },
	})
	t.Cleanup(b.Close)
	return ui.NewTerminals(b), rec
}

// serve opens a session on conn, as the page does, and returns what tells
// when the session has ended.
func serve(t *testing.T, terms *ui.Terminals, conn *memConn, open ui.TerminalOpen) <-chan struct{} {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		terms.Serve(conn)
	}()
	data, err := json.Marshal(open)
	assert.NilError(t, err)
	conn.pageSend(t, data)
	t.Cleanup(func() {
		conn.Close()
		<-done
	})
	return done
}

func runningMachine(t *testing.T, d *cagodtest.Cagod, name string) {
	t.Helper()
	_, err := d.Client.CreateMachine(t.Context(), &cagov1.CreateMachineRequest{Name: name})
	assert.NilError(t, err)
	_, err = d.Client.StartMachine(t.Context(), &cagov1.StartMachineRequest{Name: name})
	assert.NilError(t, err)
}

// echoShell is a login shell in the fake runtime: it greets, echoes each
// line back in upper case, and exits with status 3 on "exit".
func echoShell(command []string, stdio app.ExecIO) int {
	if len(command) != 0 || !stdio.TTY {
		_, _ = io.WriteString(stdio.Stderr, "not an interactive login shell\n")
		return 127
	}
	_, _ = io.WriteString(stdio.Stdout, "welcome\r\n$ ")
	lines := bufio.NewScanner(stdio.Stdin)
	for lines.Scan() {
		if lines.Text() == "exit" {
			return 3
		}
		_, _ = io.WriteString(stdio.Stdout, strings.ToUpper(lines.Text())+"\r\n$ ")
	}
	return 0
}

func TestTerminal_InputAndOutput(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	runningMachine(t, d, "work")
	d.Runtime.SetExecHandler(echoShell)
	terms, _ := terminals(t, d)

	conn := newMemConn(t)
	done := serve(t, terms, conn, ui.TerminalOpen{Machine: "work", Columns: 120, Rows: 40})
	conn.outputUntil(t, "welcome\r\n$ ")

	conn.pageSend(t, append([]byte{ui.TerminalInput}, "ls -la\n"...))
	conn.outputUntil(t, "LS -LA\r\n$ ")
	// Input may come a key at a time.
	for _, key := range "pwd\n" {
		conn.pageSend(t, []byte{ui.TerminalInput, byte(key)})
	}
	conn.outputUntil(t, "PWD\r\n$ ")

	conn.pageSend(t, append([]byte{ui.TerminalInput}, "exit\n"...))
	assert.DeepEqual(t, conn.end(t), ui.TerminalEnd{ExitCode: new(3)})
	<-done
}

func TestTerminal_StartsAnInteractiveShellOfTheTerminalsSize(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	runningMachine(t, d, "work")
	d.Runtime.SetExecHandler(echoShell)
	terms, rec := terminals(t, d)

	conn := newMemConn(t)
	serve(t, terms, conn, ui.TerminalOpen{Machine: "work", Columns: 120, Rows: 40})
	conn.outputUntil(t, "welcome\r\n$ ")

	start := rec.requests()[0].GetStart()
	assert.Equal(t, start.GetMachine(), "work")
	assert.Assert(t, start.GetTty())
	assert.Assert(t, is.Len(start.GetCommand(), 0), "a login shell")
	assert.Equal(t, start.GetSize().GetColumns(), uint32(120))
	assert.Equal(t, start.GetSize().GetRows(), uint32(40))
	assert.Equal(t, start.GetTerm(), "xterm-256color", "what xterm.js is")
}

func TestTerminal_ResizesReachTheShell(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	runningMachine(t, d, "work")
	d.Runtime.SetExecHandler(func(_ []string, stdio app.ExecIO) int {
		_, _ = stdio.Stdout.Write([]byte("$ "))
		size := <-stdio.Resize
		_, _ = fmt.Fprintf(stdio.Stdout, "%dx%d", size.Columns, size.Rows)
		return 0
	})
	terms, _ := terminals(t, d)

	conn := newMemConn(t)
	serve(t, terms, conn, ui.TerminalOpen{Machine: "work", Columns: 80, Rows: 24})
	conn.outputUntil(t, "$ ")
	conn.pageSendJSON(t, ui.TerminalResize, ui.TerminalSize{Columns: 132, Rows: 50})

	conn.outputUntil(t, "132x50")
}

func TestTerminal_Resize(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	runningMachine(t, d, "work")
	d.Runtime.SetExecHandler(echoShell)
	terms, rec := terminals(t, d)

	conn := newMemConn(t)
	serve(t, terms, conn, ui.TerminalOpen{Machine: "work", Columns: 80, Rows: 24})
	conn.outputUntil(t, "welcome\r\n$ ")

	conn.pageSendJSON(t, ui.TerminalResize, ui.TerminalSize{Columns: 132, Rows: 50})
	// Input after the resize: once its echo is back, the resize has been sent.
	conn.pageSend(t, append([]byte{ui.TerminalInput}, "x\n"...))
	conn.outputUntil(t, "X\r\n$ ")

	var sizes []*cagov1.TerminalSize
	for _, req := range rec.requests() {
		if r := req.GetResize(); r != nil {
			sizes = append(sizes, r)
		}
	}
	assert.Equal(t, len(sizes), 1)
	assert.Equal(t, sizes[0].GetColumns(), uint32(132))
	assert.Equal(t, sizes[0].GetRows(), uint32(50))
}

func TestTerminal_EndsWhenTheMachineStops(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	runningMachine(t, d, "work")
	stopped := make(chan struct{})
	d.Runtime.SetExecHandler(func(_ []string, stdio app.ExecIO) int {
		_, _ = io.WriteString(stdio.Stdout, "$ ")
		<-stopped
		// As ssh reports a connection the VM dropped.
		return 255
	})
	terms, _ := terminals(t, d)

	conn := newMemConn(t)
	done := serve(t, terms, conn, ui.TerminalOpen{Machine: "work", Columns: 80, Rows: 24})
	conn.outputUntil(t, "$ ")
	close(stopped)
	assert.DeepEqual(t, conn.end(t), ui.TerminalEnd{ExitCode: new(255)})
	<-done
}

func TestTerminal_FailsToStart(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	terms, _ := terminals(t, d)

	conn := newMemConn(t)
	done := serve(t, terms, conn, ui.TerminalOpen{Machine: "nowhere", Columns: 80, Rows: 24})
	end := conn.end(t)
	assert.Assert(t, end.ExitCode == nil)
	assert.Assert(t, is.Contains(end.Error, "nowhere"), "the message names the Machine: %q", end.Error)
	<-done
}

func TestTerminal_ClosingTheTabStopsTheCommand(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	runningMachine(t, d, "work")
	stopped := make(chan struct{})
	d.Runtime.SetExecHandler(func(_ []string, stdio app.ExecIO) int {
		defer close(stopped)
		_, _ = io.WriteString(stdio.Stdout, "$ ")
		// The command reads until its input ends, as when the session goes.
		_, _ = io.Copy(io.Discard, stdio.Stdin)
		return 0
	})
	terms, _ := terminals(t, d)

	conn := newMemConn(t)
	done := serve(t, terms, conn, ui.TerminalOpen{Machine: "work", Columns: 80, Rows: 24})
	conn.outputUntil(t, "$ ")
	conn.Close() // the page closes the stream
	<-done
	select {
	case <-stopped:
	case <-time.After(10 * time.Second):
		assert.Assert(t, false, "the command still runs after its terminal was closed")
	}
}

func TestTerminal_MalformedOpen(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	terms, _ := terminals(t, d)

	conn := newMemConn(t)
	done := make(chan struct{})
	go func() {
		defer close(done)
		terms.Serve(conn)
	}()
	conn.pageSend(t, []byte("not json"))
	end := conn.end(t)
	assert.Assert(t, end.Error != "")
	<-done
}

// Several sessions at once, on different Machines, do not mix their output.
func TestTerminal_SessionsAtOnce(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	runningMachine(t, d, "work")
	runningMachine(t, d, "play")
	d.Runtime.SetExecHandler(echoShell)
	terms, _ := terminals(t, d)

	work, play := newMemConn(t), newMemConn(t)
	serve(t, terms, work, ui.TerminalOpen{Machine: "work", Columns: 80, Rows: 24})
	serve(t, terms, play, ui.TerminalOpen{Machine: "play", Columns: 80, Rows: 24})
	work.outputUntil(t, "welcome\r\n$ ")
	play.outputUntil(t, "welcome\r\n$ ")

	work.pageSend(t, append([]byte{ui.TerminalInput}, "one\n"...))
	play.pageSend(t, append([]byte{ui.TerminalInput}, "two\n"...))
	assert.Equal(t, play.outputUntil(t, "$ "), "TWO\r\n$ ")
	assert.Equal(t, work.outputUntil(t, "$ "), "ONE\r\n$ ")
}
