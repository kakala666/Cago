// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package lima

import (
	"os"
	"path/filepath"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/mountsync"
)

// change is a MachineChange as reported for a Machine.
type change struct {
	Machine string
	app.MachineChange
}

// pollOnce runs one poll of w over home and returns what it reported.
func pollOnce(w *watcher, home string) []change {
	var got []change
	w.poll(home, func(name domain.MachineName, c app.MachineChange) {
		got = append(got, change{name.String(), c})
	})
	return got
}

// runningInstance makes an instance directory in home whose host agent runs
// with pid and has written log so far.
func runningInstance(t *testing.T, home, name, pid, log string) string {
	t.Helper()
	dir := filepath.Join(home, name)
	assert.NilError(t, os.MkdirAll(dir, 0o700))
	assert.NilError(t, os.WriteFile(filepath.Join(dir, "ha.pid"), []byte(pid+"\n"), 0o600))
	assert.NilError(t, os.WriteFile(filepath.Join(dir, "ha.stdout.log"), []byte(log), 0o600))
	return dir
}

func appendLog(t *testing.T, dir, text string) {
	t.Helper()
	f, err := os.OpenFile(filepath.Join(dir, "ha.stdout.log"), os.O_APPEND|os.O_WRONLY, 0)
	assert.NilError(t, err)
	_, err = f.WriteString(text)
	assert.NilError(t, err)
	assert.NilError(t, f.Close())
}

func portAdded(machine string, p app.PortStatus) change {
	return change{machine, app.MachineChange{Port: &app.PortChange{Port: p}}}
}

func portRemoved(machine string, p app.PortStatus) change {
	return change{machine, app.MachineChange{Port: &app.PortChange{Port: p, Removed: true}}}
}

func TestWatch_ReportsTheHostAgentsPortForwardEvents(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	dir := runningInstance(t, home, "work", "4242", eventLog)
	w := newWatcher()

	p3000 := app.PortStatus{Protocol: "tcp", Guest: "0.0.0.0:3000", Host: "127.0.0.1:52011"}
	p8080 := app.PortStatus{Protocol: "tcp", Guest: "0.0.0.0:8080", Host: "127.0.0.1:8080"}
	p5432 := app.PortStatus{Protocol: "tcp", Guest: "0.0.0.0:5432", Host: "127.0.0.1:15432", Error: "listen tcp 127.0.0.1:15432: bind: address already in use"}
	assert.DeepEqual(t, pollOnce(w, home), []change{
		portAdded("work", p3000),
		portAdded("work", p8080),
		portAdded("work", p5432),
		portRemoved("work", p8080),
	})
	assert.Equal(t, len(pollOnce(w, home)), 0, "nothing new")

	// A line still being written waits until it is complete.
	appendLog(t, dir, `{"status":{"portForward":{"type":"forwarding","protocol":"udp","guestAddr":"0.0.0.0:53","hostAddr":"127.0.0.1:53"}}}
{"status":{"portForward":{"type":"stopping","protocol":"tcp",`)
	p53 := app.PortStatus{Protocol: "udp", Guest: "0.0.0.0:53", Host: "127.0.0.1:53"}
	assert.DeepEqual(t, pollOnce(w, home), []change{portAdded("work", p53)})
	appendLog(t, dir, `"guestAddr":"0.0.0.0:3000","hostAddr":"127.0.0.1:52011"}}}
`)
	assert.DeepEqual(t, pollOnce(w, home), []change{portRemoved("work", p3000)})
}

// A new boot writes its event log anew: its Port Forwards are reported
// again, even where the old one had the same.
func TestWatch_FollowsANewBoot(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	forward := `{"status":{"portForward":{"type":"forwarding","protocol":"tcp","guestAddr":"0.0.0.0:3000","hostAddr":"127.0.0.1:3000"}}}
`
	runningInstance(t, home, "work", "4242", forward+forward)
	w := newWatcher()
	p3000 := app.PortStatus{Protocol: "tcp", Guest: "0.0.0.0:3000", Host: "127.0.0.1:3000"}
	// A repeated event is no change.
	assert.DeepEqual(t, pollOnce(w, home), []change{portAdded("work", p3000)})

	runningInstance(t, home, "work", "5151", forward)
	assert.DeepEqual(t, pollOnce(w, home), []change{portAdded("work", p3000)})
}

// Only Machines whose host agent runs are watched; other directories in
// LIMA_HOME are not Machines.
func TestWatch_OnlyRunningMachines(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	forward := `{"status":{"portForward":{"type":"forwarding","protocol":"tcp","guestAddr":"0.0.0.0:3000","hostAddr":"127.0.0.1:3000"}}}
`
	stopped := runningInstance(t, home, "stopped", "1", forward)
	assert.NilError(t, os.Remove(filepath.Join(stopped, "ha.pid")))
	runningInstance(t, home, "_config", "1", forward)
	runningInstance(t, home, "work", "1", forward)

	assert.DeepEqual(t, pollOnce(newWatcher(), home), []change{
		portAdded("work", app.PortStatus{Protocol: "tcp", Guest: "0.0.0.0:3000", Host: "127.0.0.1:3000"}),
	})
}

func TestWatch_ReportsEachSyncedMountsChanges(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	syncDir := mountsync.StateDir(runningInstance(t, home, "work", "1", ""))
	assert.NilError(t, mountsync.WriteSettings(syncDir, []mountsync.Settings{
		{Host: `D:\app`, Guest: "/work/app", Writable: true},
		{Host: `D:\docs`, Guest: "/work/docs"},
	}))
	w := newWatcher()
	assert.Equal(t, len(pollOnce(w, home)), 0, "no status yet")

	status := mountsync.Status{Mounts: []mountsync.MountStatus{
		{Guest: "/work/app", State: "Staging files on beta", Progress: "2/5 files", ReceivedFiles: 2, ExpectedFiles: 5},
		{Guest: "/work/docs", State: "Watching for changes", Conflicts: []string{"a.txt"}},
	}}
	assert.NilError(t, mountsync.WriteStatus(syncDir, status))
	assert.DeepEqual(t, pollOnce(w, home), []change{
		{"work", app.MachineChange{Sync: &app.MountSyncStatus{Target: "/work/app", State: "Staging files on beta", Progress: "2/5 files"}}},
		{"work", app.MachineChange{Sync: &app.MountSyncStatus{Target: "/work/docs", State: "Watching for changes", Conflicts: []string{"a.txt"}}}},
	})

	status.Mounts[0].Progress, status.Mounts[0].ReceivedFiles = "4/5 files", 4
	assert.NilError(t, mountsync.WriteStatus(syncDir, status))
	assert.DeepEqual(t, pollOnce(w, home), []change{
		{"work", app.MachineChange{Sync: &app.MountSyncStatus{Target: "/work/app", State: "Staging files on beta", Progress: "4/5 files"}}},
	})
	assert.Equal(t, len(pollOnce(w, home)), 0, "unchanged")
}
