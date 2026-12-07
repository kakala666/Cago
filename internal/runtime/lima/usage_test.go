// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package lima

import (
	"crypto/rand"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/domain"
)

// writeData writes size bytes that no file system compresses.
func writeData(t *testing.T, path string, size int) {
	t.Helper()
	data := make([]byte, size)
	_, _ = rand.Read(data)
	assert.NilError(t, os.WriteFile(path, data, 0o600))
}

// about checks that got is size, give or take the file system's clusters.
func about(t *testing.T, got, size int64) {
	t.Helper()
	assert.Assert(t, got >= size && got <= size+256<<10, "got %d, want about %d", got, size)
}

func TestUsage(t *testing.T) {
	home := t.TempDir()
	t.Setenv("LIMA_HOME", home)
	rt := &Runtime{}
	name, err := domain.ParseMachineName("work")
	assert.NilError(t, err)

	u, err := rt.Usage(t.Context(), name)
	assert.NilError(t, err, "a Machine without a VM uses nothing")
	assert.Equal(t, u.Disk, int64(0))
	assert.Assert(t, u.Started.IsZero())

	dir := filepath.Join(home, "work")
	assert.NilError(t, os.MkdirAll(filepath.Join(dir, "sock"), 0o700))
	writeData(t, filepath.Join(dir, "disk"), 2*mib)
	writeData(t, filepath.Join(dir, "sock", "ha.stderr.log"), mib)
	u, err = rt.Usage(t.Context(), name)
	assert.NilError(t, err)
	about(t, u.Disk, 3*mib)
	assert.Assert(t, u.Started.IsZero(), "no host agent: not started")

	pid := filepath.Join(dir, "ha.pid")
	assert.NilError(t, os.WriteFile(pid, []byte("4242\n"), 0o600))
	started := time.Date(2026, 12, 7, 9, 30, 0, 0, time.UTC)
	assert.NilError(t, os.Chtimes(pid, started, started))
	u, err = rt.Usage(t.Context(), name)
	assert.NilError(t, err)
	assert.Assert(t, u.Started.Equal(started), "got %v", u.Started)
}

// A migrated instance's disk is a link to diffdisk, whose backing file may
// be elsewhere: each counts once.
func TestDirUsage_followsLinksOnce(t *testing.T) {
	t.Parallel()
	dir, elsewhere := t.TempDir(), t.TempDir()
	writeData(t, filepath.Join(dir, "diffdisk"), 2*mib)
	base := filepath.Join(elsewhere, "basedisk")
	writeData(t, base, mib)
	if err := os.Symlink("diffdisk", filepath.Join(dir, "disk")); err != nil {
		t.Skipf("cannot make links here: %v", err)
	}
	assert.NilError(t, os.Symlink(base, filepath.Join(dir, "basedisk")))
	assert.NilError(t, os.Symlink(filepath.Join(dir, "nothing"), filepath.Join(dir, "dangling")))

	got, err := dirUsage(dir)

	assert.NilError(t, err)
	about(t, got, 3*mib)
}
