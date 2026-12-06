// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package lima

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/lima-vm/lima/v2/pkg/hostagent/events"
	"github.com/lima-vm/lima/v2/pkg/limatype/dirnames"
	"github.com/lima-vm/lima/v2/pkg/limatype/filenames"

	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/mountsync"
)

// watchInterval is how often Watch looks at what the running Machines'
// supervisors wrote.
const watchInterval = 500 * time.Millisecond

// Watch reports the changes of the running Machines' Port Forwards and
// synced Mounts until ctx is done. A Machine's current ones are reported
// when Watch first sees it run, e.g. after cagod restarts.
func (r *Runtime) Watch(ctx context.Context, changed func(domain.MachineName, app.MachineChange)) error {
	w := newWatcher()
	ticker := time.NewTicker(watchInterval)
	defer ticker.Stop()
	for {
		// The storage does not move under a poll (MoveStorage).
		r.storage.RLock()
		home, err := dirnames.LimaDir()
		if err == nil {
			w.poll(home, changed)
		}
		r.storage.RUnlock()
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

// watcher follows the running Machines in a LIMA_HOME: the port-forward
// events their host agents log, and the sync status their supervisors write
// (ADR-0013).
type watcher struct {
	machines map[domain.MachineName]*machineWatch
}

func newWatcher() *watcher {
	return &watcher{machines: map[domain.MachineName]*machineWatch{}}
}

// machineWatch is what one boot of a Machine reported so far.
type machineWatch struct {
	pid    string // the host agent's, which tells boots apart
	offset int64  // how far its event log was read
	ports  map[portKey]app.PortStatus
	syncs  map[string]app.MountSyncStatus // by target
}

type portKey struct{ protocol, guest string }

// poll reports what changed since the last poll in the Machines of home
// whose host agent runs.
func (w *watcher) poll(home string, changed func(domain.MachineName, app.MachineChange)) {
	entries, err := os.ReadDir(home)
	if err != nil {
		return
	}
	running := map[domain.MachineName]bool{}
	for _, e := range entries {
		name, err := domain.ParseMachineName(e.Name())
		if err != nil || !e.IsDir() || name.String() != e.Name() {
			continue // not a Machine, e.g. Lima's _config
		}
		dir := filepath.Join(home, e.Name())
		pid, err := os.ReadFile(filepath.Join(dir, filenames.HostAgentPID))
		if err != nil {
			continue // not running
		}
		running[name] = true
		m := w.machines[name]
		if m == nil || m.pid != string(pid) {
			m = &machineWatch{pid: string(pid), ports: map[portKey]app.PortStatus{}, syncs: map[string]app.MountSyncStatus{}}
			w.machines[name] = m
		}
		report := func(c app.MachineChange) { changed(name, c) }
		m.pollPorts(dir, report)
		m.pollSync(dir, report)
	}
	for name := range w.machines {
		if !running[name] {
			delete(w.machines, name)
		}
	}
}

// pollPorts reports the port-forward events the host agent logged since the
// last poll, as `cago ports` replays them: a port listens from "forwarding"
// (or "failed") until "stopping". A line still being written waits.
func (m *machineWatch) pollPorts(dir string, report func(app.MachineChange)) {
	f, err := os.Open(filepath.Join(dir, filenames.HostAgentStdoutLog))
	if err != nil {
		return
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || info.Size() < m.offset {
		return
	}
	if _, err := f.Seek(m.offset, io.SeekStart); err != nil {
		return
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return
	}
	end := bytes.LastIndexByte(data, '\n')
	if end < 0 {
		return
	}
	m.offset += int64(end + 1)
	for line := range bytes.Lines(data[:end+1]) {
		var ev events.Event
		if json.Unmarshal(line, &ev) != nil || ev.Status.PortForward == nil {
			continue
		}
		pf := ev.Status.PortForward
		k := portKey{pf.Protocol, pf.GuestAddr}
		switch pf.Type {
		case events.PortForwardEventForwarding, events.PortForwardEventFailed:
			p := app.PortStatus{Protocol: pf.Protocol, Guest: pf.GuestAddr, Host: pf.HostAddr}
			if pf.Type == events.PortForwardEventFailed {
				p.Error = pf.Error
			}
			if cur, ok := m.ports[k]; ok && cur == p {
				continue
			}
			m.ports[k] = p
			report(app.MachineChange{Port: &app.PortChange{Port: p}})
		case events.PortForwardEventStopping:
			if cur, ok := m.ports[k]; ok {
				delete(m.ports, k)
				report(app.MachineChange{Port: &app.PortChange{Port: cur, Removed: true}})
			}
		}
	}
}

// pollSync reports each synced Mount whose sync changed since the last poll.
func (m *machineWatch) pollSync(dir string, report func(app.MachineChange)) {
	syncDir := mountsync.StateDir(dir)
	if settings, err := mountsync.ReadSettings(syncDir); err != nil || len(settings) == 0 {
		return
	}
	status, err := mountsync.ReadStatus(syncDir)
	if err != nil {
		return
	}
	for _, mount := range status.Mounts {
		s := syncStatus(mount)
		if last, ok := m.syncs[s.Target]; ok && sameSync(last, s) {
			continue
		}
		m.syncs[s.Target] = s
		report(app.MachineChange{Sync: &s})
	}
}

func sameSync(a, b app.MountSyncStatus) bool {
	return a.Target == b.Target && a.State == b.State && a.Progress == b.Progress && a.Error == b.Error &&
		slices.Equal(a.Conflicts, b.Conflicts) && slices.Equal(a.Problems, b.Problems)
}
