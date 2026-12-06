// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package mountsync_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/mountsync"
)

// These tests run Mutagen's real engine against a "Machine" that is another
// directory on this host. They share Mutagen's process-wide state, so they do
// not run in parallel.

type fixture struct {
	host, guest, state string
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	dir := t.TempDir()
	f := fixture{
		host:  filepath.Join(dir, "host"),
		guest: filepath.Join(dir, "machine", "work", "app"),
		state: filepath.Join(dir, "state"),
	}
	assert.NilError(t, os.MkdirAll(f.host, 0o755))
	return f
}

func (f fixture) settings() mountsync.Settings {
	return mountsync.Settings{Host: f.host, Guest: f.guest, Writable: true, Ignores: mountsync.DefaultIgnores}
}

// run syncs until the returned function is called, after the first full cycle.
func (f fixture) run(t *testing.T, mounts ...mountsync.Settings) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	since := time.Now()
	done := make(chan error, 1)
	go func() {
		done <- mountsync.Run(ctx, mountsync.Options{
			Mounts:   mounts,
			StateDir: f.state,
			Machine:  mountsync.LocalMachine{},
		})
	}()
	status, err := mountsync.WaitReady(ctx, f.state, since, time.Minute, nil)
	assert.NilError(t, err, "status: %+v", status)
	stopped := false
	stop = func() {
		if stopped {
			return
		}
		stopped = true
		cancel()
		select {
		case err := <-done:
			assert.NilError(t, err)
		case <-time.After(30 * time.Second):
			assert.Assert(t, false, "sync did not stop")
		}
	}
	t.Cleanup(stop)
	return stop
}

func write(t *testing.T, path, content string) {
	t.Helper()
	assert.NilError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	assert.NilError(t, os.WriteFile(path, []byte(content), 0o644))
}

// eventually waits for path to hold content ("" meaning absent).
func eventually(t *testing.T, path, content string) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		data, err := os.ReadFile(path)
		if content == "" && os.IsNotExist(err) || err == nil && string(data) == content {
			return
		}
		assert.Assert(t, time.Now().Before(deadline), "%s: want %q, have %q (%v)", path, content, data, err)
		time.Sleep(50 * time.Millisecond)
	}
}

// The waiting tests read status files only, not Mutagen's engine, so they
// run in parallel, on synctest's clock.

func TestWaitingGivesUpOnAStuckSync(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		dir := t.TempDir()
		since := time.Now()
		stuck := mountsync.Status{
			Started: since, Updated: since,
			Mounts: []mountsync.MountStatus{{Guest: "/work/app", State: "connecting", Error: "connection refused"}},
		}
		assert.NilError(t, mountsync.WriteStatus(dir, stuck))

		_, err := mountsync.WaitReady(t.Context(), dir, since, time.Minute, nil)
		var stalled *mountsync.StalledError
		assert.Assert(t, errors.As(err, &stalled), "got %v", err)
		assert.ErrorContains(t, err, "connection refused")
		assert.Assert(t, time.Since(since) > time.Minute, "gave up after %v", time.Since(since))
	})
}

func TestWaitingReportsEachChange(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		dir := t.TempDir()
		since := time.Now()
		copying := []mountsync.MountStatus{{Guest: "/work/app", State: "staging", Progress: "2/5 files", ReceivedFiles: 2, ExpectedFiles: 5}}
		assert.NilError(t, mountsync.WriteStatus(dir, mountsync.Status{Started: since, Updated: since, Mounts: copying}))
		var seen [][]mountsync.MountStatus

		_, err := mountsync.WaitReady(t.Context(), dir, since, time.Minute, func(s mountsync.Status) {
			seen = append(seen, s.Mounts)
		})

		assert.Assert(t, errors.As(err, new(*mountsync.StalledError)), "got %v", err)
		assert.DeepEqual(t, seen, [][]mountsync.MountStatus{copying})
	})
}

func TestWaitingIgnoresAnEarlierRun(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		dir := t.TempDir()
		earlier := time.Now().Add(-time.Hour)
		assert.NilError(t, mountsync.WriteStatus(dir, mountsync.Status{Started: earlier, Ready: true, Updated: earlier}))

		_, err := mountsync.WaitReady(t.Context(), dir, time.Now(), time.Minute, nil)
		assert.ErrorContains(t, err, "did not start")
	})
}

func TestChangesTravelBothWays(t *testing.T) {
	f := newFixture(t)
	write(t, filepath.Join(f.host, "src", "main.go"), "package main")
	f.run(t, f.settings())

	// The first cycle is done before Run reports ready.
	data, err := os.ReadFile(filepath.Join(f.guest, "src", "main.go"))
	assert.NilError(t, err)
	assert.Equal(t, string(data), "package main")

	write(t, filepath.Join(f.host, "a.txt"), "from the host")
	eventually(t, filepath.Join(f.guest, "a.txt"), "from the host")
	write(t, filepath.Join(f.guest, "b.txt"), "from the machine")
	eventually(t, filepath.Join(f.host, "b.txt"), "from the machine")
}

func TestDependenciesStayOnTheirOwnSide(t *testing.T) {
	f := newFixture(t)
	write(t, filepath.Join(f.host, "node_modules", "left-pad", "index.js"), "windows build")
	f.run(t, f.settings())

	write(t, filepath.Join(f.guest, "node_modules", "esbuild", "bin"), "linux build")
	write(t, filepath.Join(f.guest, "package-lock.json"), "{}")
	eventually(t, filepath.Join(f.host, "package-lock.json"), "{}")
	_, err := os.Stat(filepath.Join(f.guest, "node_modules", "left-pad"))
	assert.Assert(t, os.IsNotExist(err), "the host's node_modules reached the machine")
	_, err = os.Stat(filepath.Join(f.host, "node_modules", "esbuild"))
	assert.Assert(t, os.IsNotExist(err), "the machine's node_modules reached the host")
}

func TestANewSyncStartsFromTheHostsCopy(t *testing.T) {
	f := newFixture(t)
	// Left over in the Machine, e.g. from a snapshot restored since: it must
	// not come back to the host.
	write(t, filepath.Join(f.guest, "stale.txt"), "old")
	write(t, filepath.Join(f.host, "kept.txt"), "current")
	f.run(t, f.settings())

	_, err := os.Stat(filepath.Join(f.guest, "stale.txt"))
	assert.Assert(t, os.IsNotExist(err), "stale machine content survived")
	_, err = os.Stat(filepath.Join(f.host, "stale.txt"))
	assert.Assert(t, os.IsNotExist(err), "stale machine content reached the host")
	eventually(t, filepath.Join(f.guest, "kept.txt"), "current")
}

func TestStoppingSyncsTheLastChanges(t *testing.T) {
	f := newFixture(t)
	stop := f.run(t, f.settings())
	for i := range 20 {
		write(t, filepath.Join(f.guest, "last", strconv.Itoa(i)+".txt"), "just written")
	}
	stop()
	for i := range 20 {
		data, err := os.ReadFile(filepath.Join(f.host, "last", strconv.Itoa(i)+".txt"))
		assert.NilError(t, err, "a change made just before the stop was not synced")
		assert.Equal(t, string(data), "just written")
	}
}

func TestARestartedSyncKeepsWhatChangedMeanwhile(t *testing.T) {
	f := newFixture(t)
	stop := f.run(t, f.settings())
	stop()

	// Work done in the Machine while the sync was down is not lost.
	write(t, filepath.Join(f.guest, "offline.txt"), "made in the machine")
	f.run(t, f.settings())
	eventually(t, filepath.Join(f.host, "offline.txt"), "made in the machine")
}

func TestChangedSettingsStartANewSync(t *testing.T) {
	f := newFixture(t)
	stop := f.run(t, f.settings())
	stop()

	write(t, filepath.Join(f.guest, "dist", "out.js"), "built")
	s := f.settings()
	s.Ignores = append(s.Ignores, "dist")
	f.run(t, s)
	_, err := os.Stat(filepath.Join(f.guest, "dist"))
	assert.Assert(t, os.IsNotExist(err), "a new sync starts from the host's copy")
}

func TestAForgottenSyncStartsAgainFromTheHostsCopy(t *testing.T) {
	f := newFixture(t)
	write(t, filepath.Join(f.host, "a.txt"), "current")
	stop := f.run(t, f.settings())
	stop()

	// A snapshot restored: the Machine's copy goes back in time.
	write(t, filepath.Join(f.guest, "a.txt"), "from the snapshot")
	assert.NilError(t, mountsync.Forget(f.state))
	f.run(t, f.settings())
	eventually(t, filepath.Join(f.host, "a.txt"), "current")
	eventually(t, filepath.Join(f.guest, "a.txt"), "current")
}

func TestConflictsAreReportedAndNothingIsOverwritten(t *testing.T) {
	f := newFixture(t)
	write(t, filepath.Join(f.host, "notes.txt"), "base")
	stop := f.run(t, f.settings())
	stop()

	write(t, filepath.Join(f.host, "notes.txt"), "host edit")
	write(t, filepath.Join(f.guest, "notes.txt"), "machine edit")
	f.run(t, f.settings())

	status, err := mountsync.ReadStatus(f.state)
	assert.NilError(t, err)
	assert.Equal(t, len(status.Mounts), 1)
	assert.Equal(t, status.Mounts[0].Guest, f.guest)
	assert.DeepEqual(t, status.Mounts[0].Conflicts, []string{"notes.txt"})
	eventually(t, filepath.Join(f.host, "notes.txt"), "host edit")
	eventually(t, filepath.Join(f.guest, "notes.txt"), "machine edit")
}

// second is another synced Mount beside the fixture's.
func (f fixture) second(t *testing.T) mountsync.Settings {
	t.Helper()
	s := mountsync.Settings{
		Host: filepath.Join(filepath.Dir(f.host), "docs"), Guest: filepath.Join(filepath.Dir(f.guest), "docs"),
		Writable: true, Ignores: mountsync.DefaultIgnores,
	}
	assert.NilError(t, os.MkdirAll(s.Host, 0o755))
	return s
}

func TestSeveralMountsSyncTogether(t *testing.T) {
	f := newFixture(t)
	docs := f.second(t)
	write(t, filepath.Join(f.host, "main.go"), "package main")
	write(t, filepath.Join(docs.Host, "README.md"), "# docs")
	f.run(t, f.settings(), docs)

	eventually(t, filepath.Join(f.guest, "main.go"), "package main")
	eventually(t, filepath.Join(docs.Guest, "README.md"), "# docs")
	write(t, filepath.Join(docs.Guest, "new.md"), "from the machine")
	eventually(t, filepath.Join(docs.Host, "new.md"), "from the machine")

	status, err := mountsync.ReadStatus(f.state)
	assert.NilError(t, err)
	assert.Assert(t, status.Ready)
	var guests []string
	for _, m := range status.Mounts {
		guests = append(guests, m.Guest)
	}
	assert.DeepEqual(t, guests, []string{f.guest, docs.Guest})
}

func TestChangingOneMountLeavesTheOthersSync(t *testing.T) {
	f := newFixture(t)
	docs := f.second(t)
	stop := f.run(t, f.settings(), docs)
	stop()

	// Made while the sync was down: a new sync of docs would wipe it.
	write(t, filepath.Join(docs.Guest, "draft.md"), "made in the machine")
	app := f.settings()
	app.Ignores = append(app.Ignores, "dist")
	stop = f.run(t, app, docs)
	eventually(t, filepath.Join(docs.Host, "draft.md"), "made in the machine")
	stop()

	// A Mount no longer synced ends its sync.
	stop = f.run(t, app)
	write(t, filepath.Join(docs.Guest, "late.md"), "not synced any more")
	write(t, filepath.Join(f.guest, "still.txt"), "synced")
	eventually(t, filepath.Join(f.host, "still.txt"), "synced")
	stop()
	_, err := os.Stat(filepath.Join(docs.Host, "late.md"))
	assert.Assert(t, os.IsNotExist(err), "docs is still synced")
}

func TestAReadOnlyMountIsMirrored(t *testing.T) {
	f := newFixture(t)
	write(t, filepath.Join(f.host, "config.toml"), "original")
	s := f.settings()
	s.Writable = false
	f.run(t, s)

	write(t, filepath.Join(f.guest, "config.toml"), "changed in the machine")
	eventually(t, filepath.Join(f.guest, "config.toml"), "original")
	eventually(t, filepath.Join(f.host, "config.toml"), "original")
}
