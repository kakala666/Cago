// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

//go:build windows

package ui_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/ui"
)

// On Windows ui.yaml cannot be renamed over while another program, e.g. an
// editor or the indexer, holds it open: saving waits for it to let go.
func TestUIPrefsFile_SavesWhileHeldOpen(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "ui.yaml")
	f := ui.NewUIPrefsFile(path)
	assert.NilError(t, f.SetTerminalHeight(200))

	held, err := os.Open(path)
	assert.NilError(t, err)
	released := make(chan struct{})
	go func() {
		defer close(released)
		time.Sleep(100 * time.Millisecond)
		held.Close()
	}()
	defer func() { <-released }()

	assert.NilError(t, f.SetTerminalHeight(300))
	assert.Equal(t, ui.NewUIPrefsFile(path).TerminalHeight(), 300)
}
