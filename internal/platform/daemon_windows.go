// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"errors"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// startDetached starts the command on a console of its own that has no
// window, and in a process group of its own, so closing the caller's console
// or pressing Ctrl+C there does not stop it. It also leaves the caller's job
// object where the job allows, as some terminals kill their job's processes
// when they close.
//
// It needs a console, not none (DETACHED_PROCESS): cagod stops a Machine
// gracefully by sending Ctrl+Break to the supervisor's process group, which
// reaches only processes on the sender's console.
func startDetached(newCmd func() *exec.Cmd) (*exec.Cmd, error) {
	const flags = windows.CREATE_NO_WINDOW | windows.CREATE_NEW_PROCESS_GROUP
	cmd := newCmd()
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: flags | windows.CREATE_BREAKAWAY_FROM_JOB, HideWindow: true}
	err := cmd.Start()
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) { // the job does not allow breaking away
		cmd = newCmd()
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: flags, HideWindow: true}
		err = cmd.Start()
	}
	return cmd, err
}
