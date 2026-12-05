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

// Exec bridges the bidirectional stream to app.Service.Exec: incoming stdin
// messages feed the command's standard input, its output is streamed back,
// and the exit code is the last message.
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
	go pumpStdin(stream, stdinW)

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
		},
	})
	stdinR.Close()
	if err != nil {
		return toStatus(err)
	}
	return send.send(&cagov1.ExecResponse{Msg: &cagov1.ExecResponse_ExitCode{ExitCode: int32(code)}}) //nolint:gosec // exit codes fit
}

// pumpStdin copies stdin messages into w until the client closes its input
// or its side of the stream.
func pumpStdin(stream cagov1.CagoService_ExecServer, w *io.PipeWriter) {
	for {
		req, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			w.Close()
			return
		}
		if err != nil {
			w.CloseWithError(err)
			return
		}
		switch msg := req.GetMsg().(type) {
		case *cagov1.ExecRequest_Stdin:
			if _, err := w.Write(msg.Stdin); err != nil {
				return // the command stopped reading
			}
		case *cagov1.ExecRequest_CloseStdin:
			w.Close()
		case *cagov1.ExecRequest_Resize:
			// Terminal resizing is applied once a real runtime supports it.
		}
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
