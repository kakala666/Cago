// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package lima

import (
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/workspacesync"
)

// mustV unwraps a (value, error) pair from test fixtures, which never fail.
func mustV[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func syncSpec(t *testing.T) app.MachineSpec {
	t.Helper()
	m := domain.NewMachine(mustV(domain.ParseMachineName("work")))
	m.Workspace = mustV(domain.ParseGuestPath("/work/app/src"))
	mt := domain.Mount{
		Host:     mustV(domain.ParseHostPath(`D:\code\app`)),
		Target:   mustV(domain.ParseGuestPath("/work/app")),
		Writable: true,
	}
	return app.MachineSpec{Machine: m, Combined: domain.Combined{Mounts: []domain.Mount{mt}}}
}

func TestWorkspaceSyncSettings(t *testing.T) {
	t.Parallel()
	spec := syncSpec(t)

	mount, settings := workspaceSync(spec, true)
	assert.Assert(t, mount != nil)
	assert.Equal(t, mount.Target.String(), "/work/app")
	assert.DeepEqual(t, settings, &workspacesync.Settings{
		Host: `D:\code\app`, Guest: "/work/app", Writable: true, Ignores: workspacesync.DefaultIgnores,
	})

	mount, settings = workspaceSync(spec, false)
	assert.Assert(t, mount == nil && settings == nil, "a host that shares directories fast")

	spec.Machine.WorkspaceSync = false
	mount, settings = workspaceSync(spec, true)
	assert.Assert(t, mount == nil && settings == nil, "turned off for the Machine")

	spec = syncSpec(t)
	spec.Machine.Workspace = domain.GuestPath{}
	mount, settings = workspaceSync(spec, true)
	assert.Assert(t, mount == nil && settings == nil, "no Workspace")
}
