// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain_test

import (
	"errors"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/domain"
)

func synced(m domain.Mount) domain.Mount {
	m.Sync = true
	return m
}

func TestCombine_AcceptsSyncedMounts(t *testing.T) {
	t.Parallel()
	app := synced(mount(t, `D:\code\app`, "/work/app", true))
	docs := synced(mount(t, `D:\docs`, "~/docs", false))
	claude := mount(t, `C:\Users\me\.claude`, "~/.claude", true)

	combined, err := domain.Combine(&domain.Layer{Mounts: []domain.Mount{claude}}, domain.Layer{Mounts: []domain.Mount{app, docs}})
	assert.NilError(t, err)
	assert.Equal(t, len(combined.Mounts), 3)

	// A redundant nested Mount still collapses into the one around it.
	combined, err = domain.Combine(nil, domain.Layer{Mounts: []domain.Mount{
		synced(mount(t, `D:\code`, "/work", true)), synced(mount(t, `D:\code\data`, "/work/data", true)),
	}})
	assert.NilError(t, err)
	assert.Equal(t, len(combined.Mounts), 1)
}

// One Mount's copy cannot hold another Mount, so a Mount nested in another
// one that syncs differently is refused.
func TestCombine_RefusesNestingThatSyncsDifferently(t *testing.T) {
	t.Parallel()
	_, err := domain.Combine(nil, domain.Layer{Mounts: []domain.Mount{
		synced(mount(t, `D:\code`, "/work", true)), mount(t, `D:\code\data`, "/work/data", true),
	}})
	var conflict *domain.MountConflictError
	assert.Assert(t, errors.As(err, &conflict), "got %v", err)
	assert.Equal(t, conflict.Reason, domain.MountOverlapping)
}

// Starting a sync empties the Machine's copy: a synced Mount is never the
// home directory or above it, whichever layer it comes from.
func TestCombine_RefusesSyncingTheHomeDirectory(t *testing.T) {
	t.Parallel()
	for name, m := range map[string]domain.Mount{
		"the home directory":       synced(mount(t, `D:\me`, "~", true)),
		"above the home directory": synced(mount(t, `D:\all`, "/home", true)),
	} {
		_, err := domain.Combine(&domain.Layer{Mounts: []domain.Mount{m}}, domain.Layer{})
		var syncErr *domain.SyncMountError
		assert.Assert(t, errors.As(err, &syncErr), "%s: got %v", name, err)
		assert.Equal(t, syncErr.Target, m.Target)
	}
}
