// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Package atomicfile replaces files so that readers never see one partially
// written, and reads files that may be replaced meanwhile.
//
// On Windows a file another reader holds open cannot be renamed over (Go and
// most programs open files without FILE_SHARE_DELETE), and a file being
// renamed over cannot be opened for that moment. Both sides retry briefly
// rather than fail; a lock would not do, since editors, virus scanners and
// the indexer read the files too.
package atomicfile

import (
	"os"
	"path/filepath"
	"time"
)

// retryFor bounds how long Write and ReadFile wait for a file to be free.
const retryFor = time.Second

// Write writes data to a temporary file next to path and renames it over
// path, waiting briefly while another reader holds path open.
func Write(path string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op after a successful rename
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return retry(func() error { return os.Rename(tmp.Name(), path) })
}

// ReadFile reads the file at path, waiting briefly while Write replaces it.
func ReadFile(path string) ([]byte, error) {
	var data []byte
	err := retry(func() (err error) {
		data, err = os.ReadFile(path)
		return err
	})
	return data, err
}

// retry calls f until it succeeds, fails with an error other than the file
// being in use, or retryFor passes.
func retry(f func() error) error {
	deadline := time.Now().Add(retryFor)
	wait := time.Millisecond
	for {
		err := f()
		if err == nil || !inUse(err) || time.Now().Add(wait).After(deadline) {
			return err
		}
		time.Sleep(wait)
		wait = min(2*wait, 50*time.Millisecond)
	}
}
