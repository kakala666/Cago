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
