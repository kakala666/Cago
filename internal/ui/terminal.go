// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"sync"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
)

// TerminalStream is the name of the stream each terminal session is a
// connection to: cmd/cago-ui serves it with Terminals.Serve (Wails'
// app.HandleStream), and the frontend opens it with Stream(TerminalStream).
// Terminal data never goes through events (docs/ARCHITECTURE.md §10).
const TerminalStream = "terminal"

// Conn is one connection between the frontend and the Go side carrying
// frames of bytes both ways, in order: a Wails Stream connection
// (*application.StreamConn). Send blocks while the frontend is behind;
// Receive blocks for the next frame; both fail once the connection is
// closed, by either end. Context is canceled then.
type Conn interface {
	Context() context.Context
	Send(frame []byte) error
	Receive() ([]byte, error)
	Close() error
}

// A terminal session's frames. The frontend's first frame is a TerminalOpen
// in JSON; every other frame starts with a byte saying what it is:
//
//	frontend → Go:  TerminalInput + keys | TerminalResize + TerminalSize in JSON
//	Go → frontend:  TerminalOutput + bytes | TerminalEnded + TerminalEnd in JSON
//
// TerminalEnded is the last frame; the Go side then closes the connection.
// A connection that closes without it lost its session (a reload, the UI
// closing).
const (
	TerminalInput  byte = 'i'
	TerminalResize byte = 'r'
	TerminalOutput byte = 'o'
	TerminalEnded  byte = 'e'
)

// xtermTerm is the terminal type of the frontend's terminal, xterm.js.
const xtermTerm = "xterm-256color"

// TerminalSize is a terminal's size in characters.
type TerminalSize struct {
	Columns uint32 `json:"columns"`
	Rows    uint32 `json:"rows"`
}

// TerminalOpen opens a session: an interactive login shell in Machine, on a
// terminal of the given size.
type TerminalOpen struct {
	Machine string `json:"machine"`
	Columns uint32 `json:"columns"`
	Rows    uint32 `json:"rows"`
}

// TerminalEnd is how a session ended: the shell exited with ExitCode, or it
// could not run, or broke, for the localized Error.
type TerminalEnd struct {
	ExitCode *int   `json:"exitCode,omitempty"`
	Error    string `json:"error,omitempty"`
}

// Terminals serves terminal sessions, each over its own Conn and its own
// interactive Exec in cagod; any number may run at once. A Machine that is
// not running is started by Exec, without progress: the frontend starts it
// first, to show how the start goes.
type Terminals struct {
	b *Backend
}

// NewTerminals returns the terminal sessions' server on b.
func NewTerminals(b *Backend) *Terminals { return &Terminals{b: b} }

// Serve runs the session the frontend opens on c until it ends: the shell
// exits, the Machine stops, or the frontend closes c, which ends the shell.
// It closes c.
func (t *Terminals) Serve(c Conn) {
	defer c.Close()
	ctx, cancel := context.WithCancel(c.Context())
	defer cancel()

	first, err := c.Receive()
	if err != nil {
		return
	}
	var open TerminalOpen
	if err := json.Unmarshal(first, &open); err != nil || open.Machine == "" {
		t.end(c, TerminalEnd{Error: t.b.printer().T("error.generic", "malformed terminal session")})
		return
	}
	cl, err := t.b.client(ctx)
	if err != nil {
		t.end(c, TerminalEnd{Error: t.b.uiErrorAbout(err, open.Machine).Message})
		return
	}
	exec, err := cl.Exec(ctx)
	if err == nil {
		err = exec.Send(&cagov1.ExecRequest{Msg: &cagov1.ExecRequest_Start{Start: &cagov1.ExecStart{
			Machine: open.Machine,
			Tty:     true,
			Term:    xtermTerm,
			Size:    &cagov1.TerminalSize{Columns: open.Columns, Rows: open.Rows},
		}}})
	}
	if err != nil {
		t.end(c, TerminalEnd{Error: t.b.uiErrorAbout(err, open.Machine).Message})
		return
	}

	// The frontend's frames go to Exec until either end goes. Only the
	// frontend going cancels Exec: once the shell has exited, its exit code
	// may still be on its way.
	var input sync.WaitGroup
	input.Go(func() {
		if forwardInput(c, exec) {
			cancel()
		}
	})
	defer input.Wait()
	defer c.Close() // ends forwardInput's Receive, before Wait

	for {
		resp, err := exec.Recv()
		if err != nil {
			if ctx.Err() != nil {
				return // the frontend went: no one to tell
			}
			if errors.Is(err, io.EOF) || status.Code(err) == codes.Canceled {
				err = errors.New("the session ended without an exit code")
			}
			t.end(c, TerminalEnd{Error: t.b.uiErrorAbout(err, open.Machine).Message})
			return
		}
		switch msg := resp.GetMsg().(type) {
		case *cagov1.ExecResponse_Stdout:
			if c.Send(frame(TerminalOutput, msg.Stdout)) != nil {
				return
			}
		case *cagov1.ExecResponse_Stderr:
			if c.Send(frame(TerminalOutput, msg.Stderr)) != nil {
				return
			}
		case *cagov1.ExecResponse_ExitCode:
			t.end(c, TerminalEnd{ExitCode: new(int(msg.ExitCode))})
			return
		}
	}
}

// forwardInput sends the frontend's keys and sizes to exec until c or exec
// fails, and says whether c did. Frames it does not know are skipped.
func forwardInput(c Conn, exec cagov1.CagoService_ExecClient) (closed bool) {
	for {
		f, err := c.Receive()
		if err != nil {
			return true
		}
		if len(f) == 0 {
			continue
		}
		var req *cagov1.ExecRequest
		switch f[0] {
		case TerminalInput:
			req = &cagov1.ExecRequest{Msg: &cagov1.ExecRequest_Stdin{Stdin: f[1:]}}
		case TerminalResize:
			var size TerminalSize
			if json.Unmarshal(f[1:], &size) != nil {
				continue
			}
			req = &cagov1.ExecRequest{Msg: &cagov1.ExecRequest_Resize{Resize: &cagov1.TerminalSize{
				Columns: size.Columns, Rows: size.Rows,
			}}}
		default:
			continue
		}
		if exec.Send(req) != nil {
			return false
		}
	}
}

// end sends the session's last frame.
func (t *Terminals) end(c Conn, end TerminalEnd) {
	data, err := json.Marshal(end)
	if err != nil {
		return
	}
	_ = c.Send(frame(TerminalEnded, data))
}

// frame is data behind kind, in a slice of its own: Send keeps it until it
// is delivered.
func frame(kind byte, data []byte) []byte {
	f := make([]byte, 0, 1+len(data))
	return append(append(f, kind), data...)
}
