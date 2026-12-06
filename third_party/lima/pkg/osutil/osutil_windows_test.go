// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package osutil

import (
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"
	"gotest.tools/v3/assert"
)

// TestHelperSleep is not a test: it is the child process the tests below
// start from the test binary.
func TestHelperSleep(t *testing.T) {
	if os.Getenv("OSUTIL_TEST_HELPER") != "sleep" {
		t.Skip("helper process")
	}
	time.Sleep(time.Minute)
	os.Exit(0)
}

// (Cago) A process without a console shared with the caller cannot get a
// Ctrl+Break, yet SigKill must still end it.
func TestSysKillSigKillEndsProcessWithoutSharedConsole(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperSleep$")
	cmd.Env = append(os.Environ(), "OSUTIL_TEST_HELPER=sleep")
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP}
	assert.NilError(t, cmd.Start())
	done := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(done)
	}()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		<-done
	})

	_ = SysKill(cmd.Process.Pid, SigKill)

	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the process is still running after SysKill(SigKill)")
	}
	assert.Assert(t, !ProcessAlive(cmd.Process.Pid))
}
