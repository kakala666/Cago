// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

//go:build windows

package atomicfile_test

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"golang.org/x/sys/windows"
	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/atomicfile"
)

// On Windows, Go opens files without FILE_SHARE_DELETE, so renaming over a
// file another process holds open fails with ERROR_ACCESS_DENIED, and
// opening a file while it is renamed over can fail too.

// version is the content of the i-th write: big enough that a reader would
// catch a partial write, and each one different.
func version(i int) []byte {
	return bytes.Repeat(fmt.Appendf(nil, "version %06d\n", i), 512)
}

// errnoOf is err with its Windows error code, if it has one.
func errnoOf(err error) string {
	if err == nil {
		return ""
	}
	if e, ok := errors.AsType[windows.Errno](err); ok {
		return fmt.Sprintf("%v (errno %d)", err, uintptr(e))
	}
	return err.Error()
}

// The tests run in a synctest bubble: the pauses below, and the waits of
// Write and ReadFile between tries, take no real time. The clock moves on
// only when every goroutine waits, so goroutines woken at the same moment
// still meet on the real file system.

// TestWrite_whileHeldOpen replaces a file that another reader keeps opening
// with os.Open and holding for a moment, as an editor, a virus scanner or
// the indexer would.
func TestWrite_whileHeldOpen(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "machine.yaml")
	synctest.Test(t, func(t *testing.T) {
		assert.NilError(t, atomicfile.Write(path, version(0), 0o600))

		for i := 1; i <= 50; i++ {
			// Each write starts while the reader holds the file.
			f, err := os.Open(path)
			assert.NilError(t, err)
			var wg sync.WaitGroup
			wg.Go(func() {
				time.Sleep(time.Duration(1+i%5) * time.Millisecond)
				f.Close()
			})
			start := time.Now()
			err = atomicfile.Write(path, version(i), 0o600)
			wg.Wait()
			assert.Check(t, err == nil, "write %d: %s", i, errnoOf(err))
			if err != nil {
				return
			}
			assert.Check(t, time.Since(start) > 0, "write %d did not wait for the reader", i)
		}
		data, err := os.ReadFile(path)
		assert.NilError(t, err)
		assert.Check(t, bytes.Equal(data, version(50)))
	})
}

// TestWrite_heldOpenTooLong gives up on a file a reader does not let go of,
// leaving it as it was.
func TestWrite_heldOpenTooLong(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "machine.yaml")
	synctest.Test(t, func(t *testing.T) {
		assert.NilError(t, atomicfile.Write(path, version(0), 0o600))
		f, err := os.Open(path)
		assert.NilError(t, err)
		defer f.Close()

		start := time.Now()
		err = atomicfile.Write(path, version(1), 0o600)
		assert.ErrorIs(t, err, windows.ERROR_ACCESS_DENIED)
		assert.Check(t, time.Since(start) <= time.Second, "gave up after %v", time.Since(start))

		data, err := os.ReadFile(path)
		assert.NilError(t, err)
		assert.Check(t, bytes.Equal(data, version(0)))
		entries, err := os.ReadDir(filepath.Dir(path))
		assert.NilError(t, err)
		assert.Equal(t, len(entries), 1, "the temporary file is removed")
	})
}

// TestReadFile_missingWhileRenamedOver: renaming over a file is not atomic
// on Windows. For a moment only the temporary file is there (seen under
// load), so a reader must not take that moment for a missing file.
func TestReadFile_missingWhileRenamedOver(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "machine.yaml")
	tmp := filepath.Join(dir, ".machine.yaml.tmp-123")
	assert.NilError(t, os.WriteFile(tmp, version(1), 0o600))
	synctest.Test(t, func(t *testing.T) {
		renamed := make(chan error, 1)
		go func() {
			// The reader has found the file missing and is waiting to
			// try again.
			time.Sleep(100 * time.Millisecond)
			renamed <- os.Rename(tmp, path)
		}()

		data, err := atomicfile.ReadFile(path)
		assert.NilError(t, <-renamed)
		assert.NilError(t, err)
		assert.Check(t, bytes.Equal(data, version(1)))
	})
}

// TestReadFile_whileReplaced reads a file from several readers while it is
// replaced over and over, as the UI reloads a configuration on each change:
// every read and write succeeds, and every read sees one whole version.
func TestReadFile_whileReplaced(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "machine.yaml")
	synctest.Test(t, func(t *testing.T) {
		const writes = 300
		assert.NilError(t, atomicfile.Write(path, version(0), 0o600))

		done := make(chan struct{})
		var wg sync.WaitGroup
		readErrs := make(chan error, 4)
		for range 4 {
			wg.Go(func() {
				for {
					select {
					case <-done:
						return
					default:
					}
					data, err := atomicfile.ReadFile(path)
					if err != nil {
						readErrs <- fmt.Errorf("read: %s", errnoOf(err))
						return
					}
					var n int
					if _, err := fmt.Sscanf(string(data), "version %d\n", &n); err != nil || !bytes.Equal(data, version(n)) {
						readErrs <- fmt.Errorf("read a partial file of %d bytes", len(data))
						return
					}
					// Readers and the writer wake at the same moments, so
					// they meet on the file; between moments none holds
					// it, so a write is not starved.
					time.Sleep(time.Millisecond)
				}
			})
		}

		var writeErr error
		for i := 1; i <= writes && writeErr == nil; i++ {
			if err := atomicfile.Write(path, version(i), 0o600); err != nil {
				writeErr = fmt.Errorf("write %d: %s", i, errnoOf(err))
			}
			if len(readErrs) > 0 {
				break
			}
			time.Sleep(time.Millisecond)
		}
		close(done)
		wg.Wait()
		close(readErrs)
		assert.NilError(t, writeErr)
		for err := range readErrs {
			t.Error(err)
		}
	})
}
