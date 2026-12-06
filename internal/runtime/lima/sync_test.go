// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package lima

import (
	"errors"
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

func TestReadOnlyMountsAreRefusedWhereTheyCannotBeEnforced(t *testing.T) {
	t.Parallel()
	readOnly := domain.Mount{
		Host:   mustV(domain.ParseHostPath("/home/me/docs")),
		Target: mustV(domain.ParseGuestPath("/work/docs")),
	}
	writable := domain.Mount{
		Host:     mustV(domain.ParseHostPath("/home/me/app")),
		Target:   mustV(domain.ParseGuestPath("/work/app")),
		Writable: true,
	}
	mounts := []domain.Mount{writable, readOnly}

	// virtiofsd cannot share a directory read-only, so QEMU's virtiofs
	// would leave it writable.
	err := checkMounts("qemu", "virtiofs", mounts)
	var roErr *ReadOnlyMountError
	assert.Assert(t, errors.As(err, &roErr), "got %v", err)
	assert.Equal(t, roErr.Target, "/work/docs")

	assert.NilError(t, checkMounts("qemu", "virtiofs", []domain.Mount{writable}))
	assert.NilError(t, checkMounts("vz", "virtiofs", mounts), "Apple's virtiofs shares read-only")
	assert.NilError(t, checkMounts("qemu", "reverse-sshfs", mounts))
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
