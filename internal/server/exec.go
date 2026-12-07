// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"errors"
	"io"
	"sync"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/app"
)

// stdinBacklog is how many stdin messages wait for a command that is not
// reading its input before the stream stops taking more. Resizes, which
// come on the same stream, are held up only past it.
const stdinBacklog = 256

// Exec bridges the bidirectional stream to app.Service.Exec: incoming stdin
// messages feed the command's standard input, resizes its terminal, its
// output is streamed back, and the exit code is the last message.
func (s *Server) Exec(stream cagov1.CagoService_ExecServer) error {
	first, err := stream.Recv()
	if err != nil {
		return err
	}
	start := first.GetStart()
	if start == nil {
		return status.Error(codes.InvalidArgument, "the first Exec message must be start")
	}

	stdinR, stdinW := io.Pipe()
	resize := make(chan app.TerminalSize, 1)
	go pumpStdin(stream, stdinW, resize)

	send := &sender{stream: stream}
	code, err := s.svc.Exec(stream.Context(), app.ExecRequest{
		Machine: start.GetMachine(),
		HostCwd: start.GetHostCwd(),
		Command: start.GetCommand(),
		IO: app.ExecIO{
			Stdin:  stdinR,
			Stdout: writerFunc(send.stdout),
			Stderr: writerFunc(send.stderr),
			TTY:    start.GetTty(),
			Term:   start.GetTerm(),
			Size:   app.TerminalSize{Columns: start.GetSize().GetColumns(), Rows: start.GetSize().GetRows()},
			Resize: resize,
		},
	})
	stdinR.Close()
	if err != nil {
		return toStatus(err)
	}
	return send.send(&cagov1.ExecResponse{Msg: &cagov1.ExecResponse_ExitCode{ExitCode: int32(code)}}) //nolint:gosec // exit codes fit
}

// pumpStdin takes the client's messages until it closes its side of the
// stream. Input goes to w in order, through a backlog of its own, so that
// a command not reading its input does not hold up the resizes; those go
// to resize, only the latest kept.
func pumpStdin(stream cagov1.CagoService_ExecServer, w *io.PipeWriter, resize chan app.TerminalSize) {
	input := make(chan []byte, stdinBacklog)
	var inputErr error // set before input is closed
	go func() {
		for chunk := range input {
			if _, err := w.Write(chunk); err != nil {
				for range input { //nolint:revive // the command stopped reading: drop the rest
				}
				return
			}
		}
		w.CloseWithError(inputErr)
	}()
	inputClosed := false
	closeInput := func(err error) {
		if !inputClosed {
			inputClosed, inputErr = true, err
			close(input)
		}
	}
	for {
		req, err := stream.Recv()
		if err != nil {
			if errors.Is(err, io.EOF) {
				err = nil
			}
			closeInput(err)
			return
		}
		switch msg := req.GetMsg().(type) {
		case *cagov1.ExecRequest_Stdin:
			if !inputClosed {
				input <- msg.Stdin
			}
		case *cagov1.ExecRequest_CloseStdin:
			closeInput(nil)
		case *cagov1.ExecRequest_Resize:
			latest(resize, app.TerminalSize{Columns: msg.Resize.GetColumns(), Rows: msg.Resize.GetRows()})
		}
	}
}

// latest puts size on ch in place of the one waiting there, if any. ch has
// room for one and this is its only sender, so it never blocks.
func latest(ch chan app.TerminalSize, size app.TerminalSize) {
	select {
	case <-ch:
	default:
	}
	select {
	case ch <- size:
	default:
	}
}

// sender serializes Send calls, which gRPC does not allow concurrently.
type sender struct {
	mu     sync.Mutex
	stream cagov1.CagoService_ExecServer
}

func (s *sender) send(resp *cagov1.ExecResponse) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stream.Send(resp)
}

func (s *sender) stdout(p []byte) (int, error) {
	return len(p), s.send(&cagov1.ExecResponse{Msg: &cagov1.ExecResponse_Stdout{Stdout: append([]byte(nil), p...)}})
}

func (s *sender) stderr(p []byte) (int, error) {
	return len(p), s.send(&cagov1.ExecResponse{Msg: &cagov1.ExecResponse_Stderr{Stderr: append([]byte(nil), p...)}})
}

type writerFunc func(p []byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }
