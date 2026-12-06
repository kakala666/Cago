// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package app_test

import (
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/app/apptest"
	"github.com/kakala666/cago/internal/domain"
)

func TestCheckHost_ReportsEveryCheck(t *testing.T) {
	t.Parallel()
	checks := []domain.HostCheck{
		{
			Name: "qemu", Status: domain.HostCheckFailed, Reason: "qemu/too-old",
			Details: map[string]string{"binary": "qemu-system-x86_64", "version": "6.2.0", "minimum": "7.2.0"},
			Fix:     []domain.HostFix{{Label: "Fedora", Command: "sudo dnf install qemu-kvm"}},
		},
		{Name: "kvm", Status: domain.HostCheckPassed, Reason: "kvm/ok"},
	}
	h := newHarnessOn(t, apptest.Host{Checks: checks})

	assert.DeepEqual(t, h.svc.CheckHost(t.Context()), checks)
}

func TestCheckHost_NothingToCheck(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	assert.Equal(t, len(h.svc.CheckHost(t.Context())), 0)
}
