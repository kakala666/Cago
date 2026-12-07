// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
)

// exec runs command (a login shell if empty) in machine over the Exec stream
// and returns the command's exit code. When both stdin and stdout are a
// terminal, the command gets a terminal of its own: the caller's is switched
// to raw mode so keys such as Ctrl+C reach the command in the machine, and
// its size follows the caller's. Otherwise the streams stay plain, so that
// a pipe gets no carriage returns or colors.
func (c *cmdCtx) exec(machine string, command []string) int {
	client, closeConn, err := c.connect()
	if err != nil {
		c.fail(err, machine)
		return exitError
	}
	defer closeConn()
	if err := c.autoStart(client, machine); err != nil {
		c.fail(err, machine)
		return exitError
	}

	ctx, cancel := context.WithCancel(c.ctx)
	defer cancel()
	stream, err := client.Exec(ctx)
	if err != nil {
		c.fail(err, machine)
		return exitError
	}
	send := &execSender{stream: stream}
	var t Terminal
	if c.env.Terminal != nil && c.env.StdoutTerminal {
		t = c.env.Terminal
	}
	start := &cagov1.ExecStart{Machine: machine, HostCwd: c.env.Cwd, Command: command, Tty: t != nil}
	if t != nil {
		start.Term = c.env.Term
		if cols, rows, err := t.Size(); err == nil {
			start.Size = &cagov1.TerminalSize{Columns: cols, Rows: rows}
		}
		if restore, err := t.MakeRaw(); err == nil {
			defer restore()
		}
	}
	if err := send.send(&cagov1.ExecRequest{Msg: &cagov1.ExecRequest_Start{Start: start}}); err != nil {
		c.fail(err, machine)
		return exitError
	}
	go c.pumpStdin(send)
	if t != nil {
		go forwardResizes(ctx, t, send)
	}

	for {
		resp, err := stream.Recv()
		if err != nil {
			if !errors.Is(err, io.EOF) {
				c.fail(err, machine)
			}
			return exitError
		}
		switch msg := resp.GetMsg().(type) {
		case *cagov1.ExecResponse_Stdout:
			_, _ = c.env.Stdout.Write(msg.Stdout)
		case *cagov1.ExecResponse_Stderr:
			_, _ = c.env.Stderr.Write(msg.Stderr)
		case *cagov1.ExecResponse_ExitCode:
			return int(msg.ExitCode)
		}
	}
}

// execSender serializes Send calls, which gRPC does not allow concurrently:
// input and resizes go on the same stream.
type execSender struct {
	mu     sync.Mutex
	stream cagov1.CagoService_ExecClient
}

func (s *execSender) send(req *cagov1.ExecRequest) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stream.Send(req)
}

// forwardResizes sends the terminal's size each time it changes, until ctx
// is done.
func forwardResizes(ctx context.Context, t Terminal, send *execSender) {
	var last *cagov1.TerminalSize
	if cols, rows, err := t.Size(); err == nil {
		last = &cagov1.TerminalSize{Columns: cols, Rows: rows}
	}
	resized := t.Resized(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-resized:
		}
		cols, rows, err := t.Size()
		if err != nil || last != nil && last.GetColumns() == cols && last.GetRows() == rows {
			continue
		}
		last = &cagov1.TerminalSize{Columns: cols, Rows: rows}
		if send.send(&cagov1.ExecRequest{Msg: &cagov1.ExecRequest_Resize{Resize: last}}) != nil {
			return
		}
	}
}

// autoStart starts machine if it is not running, showing the start's
// progress as `cago start` does, but on stderr: stdout is the command's
// alone. A running Machine shows nothing. One that cagod does not list, or a
// cagod that cannot list, is left to Exec, which starts the Machine itself
// or says what is wrong.
func (c *cmdCtx) autoStart(client cagov1.CagoServiceClient, machine string) error {
	resp, err := client.ListMachines(c.ctx, &cagov1.ListMachinesRequest{})
	if err != nil {
		return nil //nolint:nilerr // Exec reports it
	}
	for _, m := range resp.GetMachines() {
		if !strings.EqualFold(m.GetName(), machine) || m.GetStatus() == cagov1.MachineStatus_MACHINE_STATUS_RUNNING {
			continue
		}
		return c.watchingOn(c.env.Stderr, c.env.StderrTerminal, client, machine, cagov1.MachineState_MACHINE_STATE_RUNNING, func() error {
			_, err := client.StartMachine(c.ctx, &cagov1.StartMachineRequest{Name: machine})
			return err
		})
	}
	return nil
}

// pumpStdin forwards the caller's input until it ends.
func (c *cmdCtx) pumpStdin(send *execSender) {
	buf := make([]byte, 32*1024)
	for {
		n, err := c.env.Stdin.Read(buf)
		if n > 0 {
			if serr := send.send(&cagov1.ExecRequest{Msg: &cagov1.ExecRequest_Stdin{Stdin: append([]byte(nil), buf[:n]...)}}); serr != nil {
				return
			}
		}
		if err != nil {
			_ = send.send(&cagov1.ExecRequest{Msg: &cagov1.ExecRequest_CloseStdin{CloseStdin: true}})
			return
		}
	}
}
