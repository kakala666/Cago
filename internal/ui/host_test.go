// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui_test

import (
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/app/apptest"
	"github.com/kakala666/cago/internal/cagodtest"
	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/i18n"
	"github.com/kakala666/cago/internal/ui"
)

var hostChecks = []domain.HostCheck{
	{
		Name: "qemu", Status: domain.HostCheckFailed, Reason: domain.QEMUTooOld,
		Details: map[string]string{"binary": "qemu-system-x86_64", "version": "6.2.0", "minimum": "8.2.0"},
		Fix: []domain.HostFix{
			{Label: "Debian, Ubuntu", Command: "sudo apt install qemu-system-x86"},
			{Label: "Fedora", Command: "sudo dnf install qemu-kvm"},
		},
	},
	{Name: "kvm", Status: domain.HostCheckPassed, Reason: domain.KVMOK},
	// From a newer cagod: shown as is.
	{Name: "gpu", Status: domain.HostCheckWarning, Reason: "gpu/slow", Details: map[string]string{"model": "x"}},
}

func TestHostChecks(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{Host: apptest.Host{Checks: hostChecks}})

	checks, err := ui.NewHostCheckService(connect(t, d, i18n.Chinese)).Check(t.Context())
	assert.NilError(t, err)
	assert.DeepEqual(t, checks, []ui.HostCheck{
		{
			Name: "qemu", Title: "QEMU", Status: ui.HostCheckFailed,
			Message: "qemu-system-x86_64 的版本 6.2.0 太旧，Cago 需要 8.2.0 或更新的版本。",
			Fixes: []ui.HostFix{
				{Label: "Debian, Ubuntu", Command: "sudo apt install qemu-system-x86"},
				{Label: "Fedora", Command: "sudo dnf install qemu-kvm"},
			},
		},
		{Name: "kvm", Title: "KVM", Status: ui.HostCheckPassed, Message: "/dev/kvm 可以使用", Fixes: []ui.HostFix{}},
		{Name: "gpu", Title: "gpu", Status: ui.HostCheckWarning, Message: "gpu/slow (model=x)", Fixes: []ui.HostFix{}},
	})
}

func TestHostChecks_English(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{Host: apptest.Host{Checks: hostChecks[:1]}})

	checks, err := ui.NewHostCheckService(connect(t, d, i18n.English)).Check(t.Context())
	assert.NilError(t, err)
	assert.Equal(t, len(checks), 1)
	assert.Equal(t, checks[0].Message, "qemu-system-x86_64 6.2.0 is too old; Cago needs 8.2.0 or later.")
}

func TestHostChecks_None(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	checks, err := ui.NewHostCheckService(connect(t, d, i18n.English)).Check(t.Context())
	assert.NilError(t, err)
	assert.Assert(t, checks != nil, "an empty list, not null, for the frontend")
	assert.Equal(t, len(checks), 0)
}
