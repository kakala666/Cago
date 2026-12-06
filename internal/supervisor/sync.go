// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package supervisor

import (
	"bufio"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"github.com/lima-vm/lima/v2/pkg/limatype"
	"github.com/sirupsen/logrus"

	limaruntime "github.com/kakala666/cago/internal/runtime/lima"
	"github.com/kakala666/cago/internal/workspacesync"
)

// syncStopTimeout bounds how long a stopping Machine waits for its sync to
// save its state.
const syncStopTimeout = 15 * time.Second

// startSync starts the Workspace sync if cagod asked for one (ADR-0013). The
// returned function stops it and waits for it to save its state.
func startSync(ctx context.Context, inst *limatype.Instance, sshPort int) (stop func(), err error) {
	dir := workspacesync.StateDir(inst.Dir)
	settings, err := workspacesync.ReadSettings(dir)
	if err != nil || settings == nil {
		return func() {}, err
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	sshInst := *inst
	sshInst.SSHLocalPort = sshPort
	machine := &workspacesync.SSHMachine{
		Agent: filepath.Join(filepath.Dir(exe), "mutagen-agent.Linux-"+inst.Arch+".gz"),
		Command: func(remote string) (*exec.Cmd, error) {
			cmd, err := limaruntime.SSHCommand(ctx, &sshInst, remote)
			if err == nil {
				detach(cmd)
			}
			return cmd, err
		},
	}
	log := logWriter()
	syncCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer log.Close()
		err := workspacesync.Run(syncCtx, workspacesync.Options{
			Settings: *settings, StateDir: dir, Machine: machine, Log: log,
		})
		if err != nil {
			logrus.WithError(err).Error("Workspace sync stopped")
		}
	}()
	return func() {
		cancel()
		select {
		case <-done:
		case <-time.After(syncStopTimeout):
			logrus.Warn("Workspace sync did not stop in time")
		}
	}, nil
}

// stopper runs a stop function once, whether it is set before or after a
// stop is asked for.
type stopper struct {
	mu      sync.Mutex
	f       func()
	stopped bool
}

func (s *stopper) set(f func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopped {
		f()
		return
	}
	s.f = f
}

func (s *stopper) stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopped {
		return
	}
	s.stopped = true
	if s.f != nil {
		s.f()
	}
}

// logWriter passes Mutagen's log lines to the supervisor's log.
func logWriter() io.WriteCloser {
	r, w := io.Pipe()
	go func() {
		scanner := bufio.NewScanner(r)
		for scanner.Scan() {
			logrus.WithField("component", "sync").Info(scanner.Text())
		}
	}()
	return w
}
