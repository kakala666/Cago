// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

//go:build integration

package platform_test

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/poll"

	"github.com/kakala666/cago/internal/platform"
)

// The test binary also plays the processes TestStartDetached_CtrlBreakReachesChildGroup
// starts: a background cagod and the supervisor it starts.
const (
	roleEnv = "CAGO_PLATFORM_TEST_ROLE"
	dirEnv  = "CAGO_PLATFORM_TEST_DIR"
)

func TestMain(m *testing.M) {
	switch os.Getenv(roleEnv) {
	case "daemon":
		os.Exit(playDaemon(os.Getenv(dirEnv)))
	case "supervisor":
		os.Exit(playSupervisor(os.Getenv(dirEnv)))
	}
	os.Exit(m.Run())
}

// A cagod started in the background stops a running Machine gracefully by
// sending Ctrl+Break to the supervisor, which Lima starts in a process group
// of its own. Ctrl+Break reaches only processes on the sender's console, so
// the background cagod needs one, and it must not show a window.
func TestStartDetached_CtrlBreakReachesChildGroup(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(roleEnv, "daemon")
	t.Setenv(dirEnv, dir)
	t.Cleanup(func() {
		for _, f := range []string{"daemon.pid", "supervisor.pid"} {
			killRecorded(filepath.Join(dir, f))
		}
	})

	exe, err := os.Executable()
	assert.NilError(t, err)
	_, err = platform.StartDetached(exe, dir, filepath.Join(dir, "daemon.log"))
	assert.NilError(t, err)

	result := filepath.Join(dir, "result")
	poll.WaitOn(t, func(poll.LogT) poll.Result {
		if _, err := os.Stat(result); err != nil {
			return poll.Continue("no result yet")
		}
		return poll.Success()
	}, poll.WithTimeout(60*time.Second), poll.WithDelay(100*time.Millisecond))
	got, err := os.ReadFile(result)
	assert.NilError(t, err)
	assert.Equal(t, string(got), "ok")
}

func killRecorded(pidFile string) {
	b, err := os.ReadFile(pidFile)
	if err != nil {
		return
	}
	pid, err := strconv.Atoi(string(b))
	if err != nil {
		return
	}
	if p, err := os.FindProcess(pid); err == nil {
		_ = p.Kill()
	}
}

// playDaemon starts a supervisor the way Lima starts its host agent, stops
// it with Ctrl+Break the way Lima stops it gracefully, and records the
// outcome in dir/result.
func playDaemon(dir string) int {
	err := daemon(dir)
	res := "ok"
	if err != nil {
		res = err.Error()
	}
	// The test polls for the result: it must appear whole, not created empty
	// and written after.
	tmp := filepath.Join(dir, "result.tmp")
	if os.WriteFile(tmp, []byte(res), 0o600) != nil || os.Rename(tmp, filepath.Join(dir, "result")) != nil || err != nil {
		return 1
	}
	return 0
}

func daemon(dir string) error {
	if err := os.WriteFile(filepath.Join(dir, "daemon.pid"), []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
		return err
	}
	getConsoleWindow := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetConsoleWindow")
	if hwnd, _, _ := getConsoleWindow.Call(); hwnd != 0 && windows.IsWindowVisible(windows.HWND(hwnd)) {
		return errors.New("the background process shows a console window")
	}

	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), roleEnv+"=supervisor")
	// As Lima's executil.BackgroundSysProcAttr.
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
	if err := cmd.Start(); err != nil {
		return err
	}
	pid := cmd.Process.Pid
	if err := os.WriteFile(filepath.Join(dir, "supervisor.pid"), []byte(strconv.Itoa(pid)), 0o600); err != nil {
		return err
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	defer func() { _ = cmd.Process.Kill() }()

	ready := filepath.Join(dir, "supervisor.ready")
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		if _, err := os.Stat(ready); err == nil {
			break
		}
		if time.Now().After(deadline) {
			return errors.New("the supervisor did not get ready")
		}
	}

	if err := windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, uint32(pid)); err != nil {
		return fmt.Errorf("Ctrl+Break to the supervisor: %w", err)
	}
	select {
	case err := <-exited:
		if err != nil {
			return fmt.Errorf("the supervisor did not stop gracefully: %w", err)
		}
		return nil
	case <-time.After(20 * time.Second):
		return errors.New("the supervisor did not stop on Ctrl+Break")
	}
}

// playSupervisor waits for Ctrl+Break (os.Interrupt in Go) and exits cleanly.
func playSupervisor(dir string) int {
	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt)
	if os.WriteFile(filepath.Join(dir, "supervisor.ready"), nil, 0o600) != nil {
		return 2
	}
	select {
	case <-interrupt:
		return 0
	case <-time.After(time.Minute):
		return 3
	}
}
