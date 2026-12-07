// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package cli_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/i18n"
)

// fakeTerminal is the caller's terminal: a size that Resize changes.
type fakeTerminal struct {
	mu            sync.Mutex
	columns, rows uint32
	raw, restored bool
	resized       chan struct{}
}

func newFakeTerminal(columns, rows uint32) *fakeTerminal {
	return &fakeTerminal{columns: columns, rows: rows, resized: make(chan struct{}, 1)}
}

func (f *fakeTerminal) MakeRaw() (func(), error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.raw = true
	return func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.restored = true
	}, nil
}

func (f *fakeTerminal) Size() (columns, rows uint32, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.columns, f.rows, nil
}

func (f *fakeTerminal) Resized(context.Context) <-chan struct{} { return f.resized }

// Resize changes the terminal's size, as the user dragging its window.
func (f *fakeTerminal) Resize(columns, rows uint32) {
	f.mu.Lock()
	f.columns, f.rows = columns, rows
	f.mu.Unlock()
	f.resized <- struct{}{}
}

func TestExec_OnATerminal(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	assert.Equal(t, r.run(t, "", i18n.English, "create", "work").code, 0)
	terminal := newFakeTerminal(100, 30)
	r.terminal, r.tty, r.term = terminal, true, "screen-256color"
	ran := make(chan app.ExecIO, 1)
	r.runtime.SetExecHandler(func(_ []string, stdio app.ExecIO) int {
		ran <- stdio
		terminal.Resize(120, 40)
		size := <-stdio.Resize
		_, _ = fmt.Fprintf(stdio.Stdout, "%dx%d", size.Columns, size.Rows)
		return 0
	})

	res := r.run(t, "", i18n.English, "work", "vim")

	assert.Equal(t, res.code, 0, res.stderr)
	got := <-ran
	assert.Assert(t, got.TTY)
	assert.Equal(t, got.Term, "screen-256color", "the caller's TERM")
	assert.Equal(t, got.Size, app.TerminalSize{Columns: 100, Rows: 30})
	assert.Equal(t, res.stdout, "120x40", "the new size reached the command")
	assert.Assert(t, terminal.raw && terminal.restored)
}

func TestExec_NoTerminalWhenTheOutputIsNotOne(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	assert.Equal(t, r.run(t, "", i18n.English, "create", "work").code, 0)
	terminal := newFakeTerminal(100, 30)
	r.terminal = terminal // stdin is a terminal, stdout a pipe: `cago work ls | grep x`
	tty := make(chan bool, 1)
	r.runtime.SetExecHandler(func(_ []string, stdio app.ExecIO) int {
		tty <- stdio.TTY
		return 0
	})

	res := r.run(t, "", i18n.English, "work", "ls")

	assert.Equal(t, res.code, 0, res.stderr)
	assert.Assert(t, !<-tty, "no terminal: its \\r and colors would go into the pipe")
	assert.Assert(t, !terminal.raw)
}

func TestExec_ASessionLostIsAnError(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	assert.Equal(t, r.run(t, "", i18n.English, "create", "work").code, 0)
	r.runtime.FailExec(&app.SessionLostError{Machine: "work"})

	res := r.run(t, "", i18n.English, "work", "sleep", "100")
	assert.Equal(t, res.code, 1)
	assert.Assert(t, strings.Contains(res.stderr, "ended without an exit code"), res.stderr)

	res = r.run(t, "", i18n.Chinese, "work", "sleep", "100")
	assert.Assert(t, strings.Contains(res.stderr, "没有返回退出码"), res.stderr)
}
