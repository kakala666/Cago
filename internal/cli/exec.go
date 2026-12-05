// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"errors"
	"io"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
)

// exec runs command (a login shell if empty) in machine over the Exec stream
// and returns the command's exit code. With a terminal, it switches to raw
// mode so keys such as Ctrl+C reach the command in the machine.
func (c *cmdCtx) exec(machine string, command []string) int {
	client, closeConn, err := c.env.Connect(c.ctx)
	if err != nil {
		c.fail(err, machine)
		return exitError
	}
	defer closeConn()

	stream, err := client.Exec(c.ctx)
	if err != nil {
		c.fail(err, machine)
		return exitError
	}
	start := &cagov1.ExecStart{Machine: machine, HostCwd: c.env.Cwd, Command: command, Tty: c.env.Terminal != nil}
	if t := c.env.Terminal; t != nil {
		if cols, rows, err := t.Size(); err == nil {
			start.Size = &cagov1.TerminalSize{Columns: cols, Rows: rows}
		}
		if restore, err := t.MakeRaw(); err == nil {
			defer restore()
		}
	}
	if err := stream.Send(&cagov1.ExecRequest{Msg: &cagov1.ExecRequest_Start{Start: start}}); err != nil {
		c.fail(err, machine)
		return exitError
	}
	go c.pumpStdin(stream)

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

// pumpStdin forwards the caller's input until it ends.
func (c *cmdCtx) pumpStdin(stream cagov1.CagoService_ExecClient) {
	buf := make([]byte, 32*1024)
	for {
		n, err := c.env.Stdin.Read(buf)
		if n > 0 {
			if serr := stream.Send(&cagov1.ExecRequest{Msg: &cagov1.ExecRequest_Stdin{Stdin: append([]byte(nil), buf[:n]...)}}); serr != nil {
				return
			}
		}
		if err != nil {
			_ = stream.Send(&cagov1.ExecRequest{Msg: &cagov1.ExecRequest_CloseStdin{CloseStdin: true}})
			return
		}
	}
}
