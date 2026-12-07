// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package atomicfile_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/atomicfile"
)

func TestWrite_replacesTheFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "lima.yaml")

	assert.NilError(t, atomicfile.Write(path, []byte("first"), 0o644))
	assert.NilError(t, atomicfile.Write(path, []byte("second"), 0o644))

	data, err := atomicfile.ReadFile(path)
	assert.NilError(t, err)
	assert.Equal(t, string(data), "second")
	entries, err := os.ReadDir(dir)
	assert.NilError(t, err)
	assert.Equal(t, len(entries), 1, "no temporary file is left behind")
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		assert.NilError(t, err)
		assert.Equal(t, info.Mode().Perm(), os.FileMode(0o644))
	}
}

func TestReadFile_missingFailsAtOnce(t *testing.T) {
	t.Parallel()
	start := time.Now()
	_, err := atomicfile.ReadFile(filepath.Join(t.TempDir(), "settings.yaml"))
	assert.ErrorIs(t, err, fs.ErrNotExist)
	assert.Check(t, time.Since(start) < 500*time.Millisecond, "took %v", time.Since(start))
}

func TestWrite_missingDirectoryFailsAtOnce(t *testing.T) {
	t.Parallel()
	err := atomicfile.Write(filepath.Join(t.TempDir(), "gone", "egress.json"), []byte("{}"), 0o600)
	assert.ErrorIs(t, err, fs.ErrNotExist)
}
