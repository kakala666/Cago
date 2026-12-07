// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package app_test

import (
	"errors"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/domain"
)

func TestExec_AutoStartsAndMapsTheWorkingDirectory(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	m := must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"}))
	assert.NilError(t, h.svc.UpdateMachine(t.Context(), "work", func(m *domain.Machine) error {
		m.Layer.Mounts = []domain.Mount{{
			Host:     must(domain.ParseHostPath("D:/code/app")),
			Target:   must(domain.ParseGuestPath("/work/app")),
			Writable: true,
		}}
		return nil
	}))
	h.runtime.SetExitCode(3)

	code, err := h.svc.Exec(t.Context(), app.ExecRequest{
		Machine: "work", HostCwd: `D:\code\app\src`, Command: []string{"claude", "--help"},
	})

	assert.NilError(t, err)
	assert.Equal(t, code, 3, "the command's exit code is passed through")
	assert.Equal(t, must(h.runtime.Status(t.Context(), m.Name)), app.StatusRunning, "auto-started")
	call := h.runtime.LastExec(m.Name)
	assert.Equal(t, call.Workdir.String(), "/work/app/src")
	assert.DeepEqual(t, call.Command, []string{"claude", "--help"})
}

func TestExec_WithoutCommandOpensAShellInTheHome(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	m := must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"}))

	_, err := h.svc.Exec(t.Context(), app.ExecRequest{Machine: "work", HostCwd: `C:\Users\me`})

	assert.NilError(t, err)
	call := h.runtime.LastExec(m.Name)
	assert.Equal(t, call.Workdir.String(), "/home/cago")
	assert.Equal(t, len(call.Command), 0, "an empty command means an interactive shell")
}

func TestExec_PassesTheTerminalToTheRuntime(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	_ = must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"}))
	var got app.ExecIO
	var resized app.TerminalSize
	h.runtime.SetExecHandler(func(_ []string, stdio app.ExecIO) int {
		got = stdio
		resized = <-stdio.Resize
		return 0
	})
	resize := make(chan app.TerminalSize, 1)
	resize <- app.TerminalSize{Columns: 120, Rows: 40}

	_, err := h.svc.Exec(t.Context(), app.ExecRequest{Machine: "work", IO: app.ExecIO{
		TTY: true, Term: "screen-256color", Size: app.TerminalSize{Columns: 100, Rows: 30}, Resize: resize,
	}})

	assert.NilError(t, err)
	assert.Assert(t, got.TTY)
	assert.Equal(t, got.Term, "screen-256color")
	assert.Equal(t, got.Size, app.TerminalSize{Columns: 100, Rows: 30})
	assert.Equal(t, resized, app.TerminalSize{Columns: 120, Rows: 40})
}

func TestTerminalSize_Normalized(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ in, want app.TerminalSize }{
		{app.TerminalSize{}, app.TerminalSize{Columns: 80, Rows: 24}},
		{app.TerminalSize{Columns: 132}, app.TerminalSize{Columns: 132, Rows: 24}},
		{app.TerminalSize{Rows: 50}, app.TerminalSize{Columns: 80, Rows: 50}},
		{app.TerminalSize{Columns: 100, Rows: 30}, app.TerminalSize{Columns: 100, Rows: 30}},
		{app.TerminalSize{Columns: 1 << 30, Rows: 1 << 20}, app.TerminalSize{Columns: 4096, Rows: 4096}},
	} {
		assert.Equal(t, tc.in.Normalized(), tc.want, "%+v", tc.in)
	}
}

func TestExec_Errors(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	_, err := h.svc.Exec(t.Context(), app.ExecRequest{Machine: "ghost"})
	assert.Assert(t, errors.Is(err, domain.ErrNotFound))

	createIdentity(t, h) // has a Secret with no value
	m := must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work", Identity: "work"}))
	_, err = h.svc.Exec(t.Context(), app.ExecRequest{Machine: "work", Command: []string{"true"}})
	var missing *app.MissingSecretError
	assert.Assert(t, errors.As(err, &missing), "got %v", err)
	assert.Equal(t, len(h.runtime.LastExec(m.Name).Command), 0, "nothing ran")
}
