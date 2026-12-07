// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

//go:build windows

package lima

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/lima-vm/lima/v2/pkg/limatype/filenames"
	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/domain"
)

// Lima's store.Inspect opens lima.yaml without retrying, and on Windows
// opening a file fails while it is renamed over: Status and the like must
// not run into a Start rewriting a stopped Machine's lima.yaml, nor see it
// as unknown.
func TestWriteConfig_whileInspected(t *testing.T) {
	home := t.TempDir()
	t.Setenv("LIMA_HOME", home)
	doc, err := os.ReadFile(filepath.Join("testdata", "lima-work.golden.yaml"))
	assert.NilError(t, err)
	dir := filepath.Join(home, "work")
	assert.NilError(t, os.Mkdir(dir, 0o700))
	assert.NilError(t, os.WriteFile(filepath.Join(dir, filenames.LimaYAML), doc, 0o644))
	name, err := domain.ParseMachineName("work")
	assert.NilError(t, err)
	rt := &Runtime{}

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
				// Inspect reports a lima.yaml it cannot read in Errors.
				// unmarshalMu keeps the readers' limayaml.Load from racing
				// each other and writeConfig's (Lima's own data race, not
				// this test's); the file is still read during the rename.
				unmarshalMu.Lock()
				inst, err := rt.inspect(t.Context(), name)
				unmarshalMu.Unlock()
				if err == nil && len(inst.Errors) > 0 {
					err = errors.Join(inst.Errors...)
				}
				if err != nil {
					readErrs <- err
					return
				}
			}
		})
	}
	var writeErr error
	for range 50 {
		if writeErr = rt.writeConfig(t.Context(), dir, doc); writeErr != nil || len(readErrs) > 0 {
			break
		}
	}
	close(done)
	wg.Wait()
	close(readErrs)
	assert.NilError(t, writeErr)
	for err := range readErrs {
		t.Error(err)
	}
}
