// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package platform

import (
	"os/exec"
	"syscall"
)

// startDetached starts the command in a session of its own, so the
// terminal's hangup and Ctrl+C do not reach it.
func startDetached(newCmd func() *exec.Cmd) (*exec.Cmd, error) {
	cmd := newCmd()
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	err := cmd.Start()
	return cmd, err
}
