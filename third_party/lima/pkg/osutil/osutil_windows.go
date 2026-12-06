// SPDX-FileCopyrightText: Copyright The Lima Authors
// SPDX-License-Identifier: Apache-2.0

package osutil

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"syscall"

	"golang.org/x/sys/windows"
)

// UnixPathMax is the value of UNIX_PATH_MAX.
const UnixPathMax = 108

// Stat is a selection of syscall.Stat_t.
type Stat struct {
	Uid uint32
	Gid uint32
}

func SysStat(_ fs.FileInfo) (Stat, bool) {
	return Stat{Uid: 0, Gid: 0}, false
}

// SigInt is the value of SIGINT.
const SigInt = Signal(2)

// SigTerm is the value of SIGTERM.
const SigTerm = Signal(15)

// SigKill is the value of SIGKILL.
const SigKill = Signal(9)

type Signal int

// SysKill sends Ctrl+Break to the process group pid leads, which reaches it
// only if it shares the caller's console. (Cago) SigKill instead terminates
// the process, so a forced stop ends it even when Ctrl+Break cannot reach it
// (for example when the caller has no console).
func SysKill(pid int, sig Signal) error {
	if sig == SigKill {
		h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, uint32(pid))
		if err != nil {
			return fmt.Errorf("process %d: %w", pid, err)
		}
		defer func() { _ = windows.CloseHandle(h) }()
		return windows.TerminateProcess(h, 1)
	}
	return windows.GenerateConsoleCtrlEvent(syscall.CTRL_BREAK_EVENT, uint32(pid))
}

// ProcessAlive reports whether the process with the given PID is still running.
func ProcessAlive(pid int) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	var exitCode uint32
	err = windows.GetExitCodeProcess(h, &exitCode)
	_ = windows.CloseHandle(h)
	if err != nil {
		return false
	}
	return exitCode == 259 // STILL_ACTIVE
}

func Dup2(_ int, _ syscall.Handle) error {
	return errors.New("unimplemented")
}

func SignalName(sig os.Signal) string {
	switch sig {
	case syscall.SIGINT:
		return "SIGINT"
	case syscall.SIGTERM:
		return "SIGTERM"
	default:
		return fmt.Sprintf("Signal(%d)", sig)
	}
}

func Sysctl(_ context.Context, _ string) (string, error) {
	return "", errors.New("sysctl: unimplemented on Windows")
}

func IsEACCES(err error) bool {
	return errors.Is(err, syscall.ERROR_ACCESS_DENIED) || errors.Is(err, syscall.WSAEACCES)
}

// IsAddrInUse reports whether err means the address cannot be had because
// something else holds it. (Cago) Windows reports a port held exclusively by
// another socket, or reserved for Hyper-V (netsh int ipv4 show
// excludedportrange), as WSAEACCES rather than WSAEADDRINUSE. Windows has no
// privileged ports, so WSAEACCES has no other meaning here.
func IsAddrInUse(err error) bool {
	return errors.Is(err, windows.WSAEADDRINUSE) || errors.Is(err, windows.WSAEACCES)
}
