// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package workspacesync_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/workspacesync"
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

func (f fixture) settings() workspacesync.Settings {
	return workspacesync.Settings{Host: f.host, Guest: f.guest, Writable: true, Ignores: workspacesync.DefaultIgnores}
}

// run syncs until the returned function is called, after the first full cycle.
func (f fixture) run(t *testing.T, s workspacesync.Settings) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	since := time.Now()
	done := make(chan error, 1)
	go func() {
		done <- workspacesync.Run(ctx, workspacesync.Options{
			Settings: s,
			StateDir: f.state,
			Machine:  workspacesync.LocalMachine{},
		})
	}()
	status, err := workspacesync.WaitReady(ctx, f.state, since, time.Minute)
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

func TestWaitingGivesUpOnAStuckSync(t *testing.T) {
	dir := t.TempDir()
	since := time.Now()
	stuck := workspacesync.Status{Started: since, State: "connecting", Error: "connection refused", Updated: since}
	assert.NilError(t, workspacesync.WriteStatus(dir, stuck))

	_, err := workspacesync.WaitReady(t.Context(), dir, since, 300*time.Millisecond)
	var stalled *workspacesync.StalledError
	assert.Assert(t, errors.As(err, &stalled), "got %v", err)
	assert.ErrorContains(t, err, "connection refused")
}

func TestWaitingIgnoresAnEarlierRun(t *testing.T) {
	dir := t.TempDir()
	earlier := time.Now().Add(-time.Hour)
	assert.NilError(t, workspacesync.WriteStatus(dir, workspacesync.Status{Started: earlier, Ready: true, Updated: earlier}))

	_, err := workspacesync.WaitReady(t.Context(), dir, time.Now(), 300*time.Millisecond)
	assert.ErrorContains(t, err, "did not start")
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
	assert.NilError(t, workspacesync.Forget(f.state))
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

	status, err := workspacesync.ReadStatus(f.state)
	assert.NilError(t, err)
	assert.DeepEqual(t, status.Conflicts, []string{"notes.txt"})
	eventually(t, filepath.Join(f.host, "notes.txt"), "host edit")
	eventually(t, filepath.Join(f.guest, "notes.txt"), "machine edit")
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
