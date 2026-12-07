// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package realpath_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/realpath"
)

// linkDir makes link lead to the folder target: a junction on Windows (as
// mklink /J makes, which needs no privilege), a symbolic link elsewhere.
func linkDir(t *testing.T, target, link string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput()
		assert.NilError(t, err, "mklink: %s", out)
		// Removes the junction, not what it leads to.
		t.Cleanup(func() { assert.NilError(t, os.Remove(link)) })
		return
	}
	assert.NilError(t, os.Symlink(target, link))
}

func TestResolve_FollowsLinksOnTheWay(t *testing.T) {
	t.Parallel()
	target := filepath.Join(t.TempDir(), "target")
	assert.NilError(t, os.MkdirAll(filepath.Join(target, "sub"), 0o700))
	link := filepath.Join(t.TempDir(), "link")
	linkDir(t, target, link)
	want, err := realpath.Resolve(target)
	assert.NilError(t, err)

	got, err := realpath.Resolve(link)
	assert.NilError(t, err)
	assert.Equal(t, got, want)

	got, err = realpath.Resolve(filepath.Join(link, "sub"))
	assert.NilError(t, err)
	assert.Equal(t, got, filepath.Join(want, "sub"))
}

func TestResolve_PlainFolder(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	want, err := filepath.EvalSymlinks(dir)
	assert.NilError(t, err)

	got, err := realpath.Resolve(dir)

	assert.NilError(t, err)
	assert.Assert(t, filepath.IsAbs(got), got)
	if runtime.GOOS == "windows" {
		// The drive letter as written, or the folders' case on the disk.
		assert.Assert(t, strings.EqualFold(got, want), "%s, want %s", got, want)
	} else {
		assert.Equal(t, got, want)
	}
}

func TestResolve_File(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "file")
	assert.NilError(t, os.WriteFile(file, nil, 0o600))
	dir, err := realpath.Resolve(filepath.Dir(file))
	assert.NilError(t, err)

	got, err := realpath.Resolve(file)

	assert.NilError(t, err)
	assert.Equal(t, got, filepath.Join(dir, "file"))
}

func TestResolve_Missing(t *testing.T) {
	t.Parallel()
	_, err := realpath.Resolve(filepath.Join(t.TempDir(), "missing"))
	assert.Assert(t, os.IsNotExist(err), "got %v", err)
}
