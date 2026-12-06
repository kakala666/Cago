// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package lima

import (
	"errors"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/mountsync"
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
	app1 := domain.Mount{
		Host:     mustV(domain.ParseHostPath(`D:\code\app`)),
		Target:   mustV(domain.ParseGuestPath("/work/app")),
		Writable: true, Sync: true,
	}
	shared := domain.Mount{
		Host:   mustV(domain.ParseHostPath(`D:\data`)),
		Target: mustV(domain.ParseGuestPath("/data")),
	}
	docs := domain.Mount{
		Host:   mustV(domain.ParseHostPath(`D:\docs`)),
		Target: mustV(domain.ParseGuestPath("/work/docs")),
		Sync:   true,
	}
	return app.MachineSpec{Machine: m, Combined: domain.Combined{Mounts: []domain.Mount{shared, app1, docs}}}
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
	err := checkMounts("work", "qemu", "virtiofs", mounts)
	roErr, ok := errors.AsType[*app.ReadOnlyMountError](err)
	assert.Assert(t, ok, "got %v", err)
	assert.DeepEqual(t, *roErr, app.ReadOnlyMountError{Machine: "work", Target: "/work/docs"})

	assert.NilError(t, checkMounts("work", "qemu", "virtiofs", []domain.Mount{writable}))
	readOnly.Sync = true
	assert.NilError(t, checkMounts("work", "qemu", "virtiofs", []domain.Mount{readOnly}), "a synced copy is mirrored, not shared")
	assert.NilError(t, checkMounts("work", "vz", "virtiofs", mounts), "Apple's virtiofs shares read-only")
	assert.NilError(t, checkMounts("work", "qemu", "reverse-sshfs", mounts))
}

func TestSyncSettingsListTheSyncedMounts(t *testing.T) {
	t.Parallel()
	assert.DeepEqual(t, syncSettings(syncSpec(t).Combined.Mounts), []mountsync.Settings{
		{Host: `D:\code\app`, Guest: "/work/app", Writable: true, Ignores: mountsync.DefaultIgnores},
		{Host: `D:\docs`, Guest: "/work/docs", Ignores: mountsync.DefaultIgnores},
	})
	assert.Equal(t, len(syncSettings(nil)), 0)
}
