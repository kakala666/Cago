// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain_test

import (
	"errors"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/domain"
)

func TestValidateWorkspace(t *testing.T) {
	t.Parallel()
	mounts := []domain.Mount{
		mount(t, `D:\code\app`, "/work/app", true),
		mount(t, `C:\Users\me\.claude`, "~/.claude", true),
	}
	guest := func(s string) domain.GuestPath {
		p, err := domain.ParseGuestPath(s)
		assert.NilError(t, err)
		return p
	}
	assert.NilError(t, domain.ValidateWorkspace(guest("/work/app"), mounts), "the mount target itself")
	assert.NilError(t, domain.ValidateWorkspace(guest("/work/app/src"), mounts), "inside a mount (e.g. collapsed)")
	assert.NilError(t, domain.ValidateWorkspace(domain.GuestPath{}, mounts), "no workspace configured")

	for _, ws := range []string{"/work", "/work/app-old", "/srv/app"} {
		var wsErr *domain.WorkspaceError
		assert.Assert(t, errors.As(domain.ValidateWorkspace(guest(ws), mounts), &wsErr), ws)
	}
}

func TestWorkspaceMount(t *testing.T) {
	t.Parallel()
	guest := func(s string) domain.GuestPath {
		p, err := domain.ParseGuestPath(s)
		assert.NilError(t, err)
		return p
	}
	app := mount(t, `D:\code\app`, "/work/app", true)
	claude := mount(t, `C:\Users\me\.claude`, "~/.claude", true)
	mounts := []domain.Mount{claude, app}

	got, ok := domain.WorkspaceMount(guest("/work/app/src"), mounts)
	assert.Assert(t, ok)
	assert.Assert(t, got == app)

	got, ok = domain.WorkspaceMount(guest("/work/app"), mounts)
	assert.Assert(t, ok)
	assert.Assert(t, got == app)

	_, ok = domain.WorkspaceMount(domain.GuestPath{}, mounts)
	assert.Assert(t, !ok, "no workspace configured")

	// A Mount nested in it, or around it, would put one inside the other's
	// copy; such a Workspace stays a plain Mount.
	nested := []domain.Mount{claude, app, mount(t, `E:\data`, "/work/app/data", false)}
	_, ok = domain.WorkspaceMount(guest("/work/app"), nested)
	assert.Assert(t, !ok, "a mount nested inside")
	around := []domain.Mount{claude, app, mount(t, `D:\code`, "/work", true)}
	_, ok = domain.WorkspaceMount(guest("/work/app"), around)
	assert.Assert(t, !ok, "a mount around it")

	// The Machine's copy is emptied when a sync starts: never the home
	// directory.
	home := []domain.Mount{mount(t, `D:\me`, "~", true)}
	_, ok = domain.WorkspaceMount(guest("~/app"), home)
	assert.Assert(t, !ok, "a mount over the home directory")
	above := []domain.Mount{mount(t, `D:\all`, "/home", true)}
	_, ok = domain.WorkspaceMount(guest("/home"), above)
	assert.Assert(t, !ok, "a mount over the home directory's parent")
}
