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

	"github.com/kakala666/cago/internal/mountsync"
	limaruntime "github.com/kakala666/cago/internal/runtime/lima"
)

// syncStopTimeout bounds how long a stopping Machine waits for its sync to
// save its state.
const syncStopTimeout = 15 * time.Second

// startSync starts the sync of the synced Mounts cagod listed (ADR-0013). The
// returned function stops it and waits for it to save its state.
func startSync(ctx context.Context, inst *limatype.Instance, sshPort int) (stop func(), err error) {
	dir := mountsync.StateDir(inst.Dir)
	settings, err := mountsync.ReadSettings(dir)
	if err != nil || len(settings) == 0 {
		return func() {}, err
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	sshInst := *inst
	sshInst.SSHLocalPort = sshPort
	machine := &mountsync.SSHMachine{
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
		err := mountsync.Run(syncCtx, mountsync.Options{
			Mounts: settings, StateDir: dir, Machine: machine, Log: log,
		})
		if err != nil {
			logrus.WithError(err).Error("Mount sync stopped")
		}
	}()
	return func() {
		cancel()
		select {
		case <-done:
		case <-time.After(syncStopTimeout):
			logrus.Warn("Mount sync did not stop in time")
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
