// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

//go:build windows

package lima

import (
	"errors"
	"path/filepath"
	"sync"
	"testing"
)

// Lima's store.Inspect opens lima.yaml without retrying, and on Windows
// opening a file fails while it is renamed over: Status and the like must
// not run into a Start rewriting a stopped Machine's lima.yaml, nor see it
// as unknown.
func TestWriteConfig_whileInspected(t *testing.T) {
	home := t.TempDir()
	t.Setenv("LIMA_HOME", home)
	doc := goldenLimaYAML(t)
	name := stoppedMachine(t, home, "work", doc)
	dir := filepath.Join(home, "work")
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
				inst, err := rt.inspect(t.Context(), name)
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
	if writeErr != nil {
		t.Error(writeErr)
	}
	for err := range readErrs {
		t.Error(err)
	}
}
