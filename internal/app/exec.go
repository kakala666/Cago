// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"fmt"

	"github.com/kakala666/cago/internal/domain"
)

// MachineUnreachableError reports a running Machine whose sshd a command
// could not reach or log in to.
type MachineUnreachableError struct {
	Machine string
	Err     error
}

func (e *MachineUnreachableError) Error() string {
	return fmt.Sprintf("cannot connect to machine %s: %v", e.Machine, e.Err)
}

func (e *MachineUnreachableError) Unwrap() error { return e.Err }

// HostKeyMismatchError reports an SSH server, where a Machine's should be,
// that does not present the host key pinned when the Machine first booted:
// another process may have taken the Machine's port. Nothing is sent to it.
type HostKeyMismatchError struct {
	Machine string
	Got     string // the presented key's fingerprint
	Pinned  string // the pinned key's fingerprint
}

func (e *HostKeyMismatchError) Error() string {
	return fmt.Sprintf("the SSH server of machine %s presented host key %s, not the pinned %s: refusing to connect",
		e.Machine, e.Got, e.Pinned)
}

// SessionLostError reports a command whose session ended without an exit
// code, e.g. because its Machine stopped.
type SessionLostError struct {
	Machine string
}

func (e *SessionLostError) Error() string {
	return fmt.Sprintf("the session in machine %s ended without an exit code", e.Machine)
}

// ExecRequest runs a command in a Machine, as in `cago work claude`.
type ExecRequest struct {
	Machine string
	HostCwd string   // the caller's current directory on the host
	Command []string // empty: an interactive login shell
	IO      ExecIO
}

// Exec runs a command in a Machine, starting it first if needed. The command
// runs in the Machine path matching HostCwd when that lies inside a Mount,
// otherwise in the Workspace, otherwise in the home directory. It returns the
// command's exit code.
func (s *Service) Exec(ctx context.Context, req ExecRequest) (int, error) {
	m, err := s.load(req.Machine)
	if err != nil {
		return 0, err
	}
	status, err := s.d.Runtime.Status(ctx, m.Name)
	if err != nil {
		return 0, err
	}
	if status != StatusRunning {
		if err := s.StartMachine(ctx, req.Machine); err != nil {
			return 0, err
		}
	}
	combined, _, err := s.resolve(m)
	if err != nil {
		return 0, err
	}
	cwd, _ := domain.ParseHostPath(req.HostCwd) // an unusable cwd matches no Mount
	workdir := domain.GuestWorkdir(cwd, combined.Mounts, m.Workdir)
	return s.d.Runtime.Exec(ctx, m.Name, workdir, req.Command, req.IO)
}
