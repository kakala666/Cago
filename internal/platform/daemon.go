// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// CagodLog is the file a cagod started in the background logs to.
func CagodLog(configDir string) string { return filepath.Join(configDir, "cagod.log") }

// CagodPIDFile is where a listening cagod records its process ID.
func CagodPIDFile(configDir string) string { return filepath.Join(configDir, "cagod.pid") }

// StartDetached starts exe in dir in the background, detached from the
// caller's console or session, so it outlives the caller and its Ctrl+C. Its
// output is appended to logPath. The returned channel receives why it
// exited, if it does while the caller is still running.
func StartDetached(exe, dir, logPath string) (<-chan error, error) {
	if err := os.MkdirAll(filepath.Dir(logPath), 0o700); err != nil {
		return nil, err
	}
	log, err := os.OpenFile(logPath, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}
	defer log.Close() // the child has its own handle
	cmd, err := startDetached(func() *exec.Cmd {
		cmd := exec.Command(exe)
		cmd.Dir = dir
		cmd.Stdout, cmd.Stderr = log, log
		return cmd
	})
	if err != nil {
		return nil, err
	}
	exited := make(chan error, 1)
	go func() {
		err := cmd.Wait()
		if err == nil {
			err = fmt.Errorf("%s exited", filepath.Base(exe))
		}
		exited <- err
	}()
	return exited, nil
}
