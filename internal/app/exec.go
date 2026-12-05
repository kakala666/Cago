// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"

	"github.com/kakala666/cago/internal/domain"
)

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
	workdir := domain.GuestWorkdir(cwd, combined.Mounts, m.Workspace)
	return s.d.Runtime.Exec(ctx, m.Name, workdir, req.Command, req.IO)
}
