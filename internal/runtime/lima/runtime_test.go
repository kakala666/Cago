// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package lima

import (
	"context"
	"errors"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/domain"
)

// Without Cago's QEMU, nothing that runs QEMU or qemu-img happens at all,
// rather than with whatever QEMU the host has on PATH.
func TestWithoutCagosQEMU_NothingRunsQEMU(t *testing.T) {
	t.Parallel()
	missing := domain.HostCheck{
		Name: "cagos-qemu", Status: domain.HostCheckFailed, Reason: "cagos-qemu/missing",
		Details: map[string]string{"dir": `C:\Cago\qemu`},
	}
	rt := &Runtime{VMType: "qemu", MountType: "reverse-sshfs", CagosQEMU: func() domain.HostCheck { return missing }}
	name, err := domain.ParseMachineName("work")
	assert.NilError(t, err)
	snap, err := domain.ParseSnapshotName("before")
	assert.NilError(t, err)
	ops := map[string]func(ctx context.Context) error{
		"start": func(ctx context.Context) error {
			return rt.Start(ctx, app.MachineSpec{Machine: domain.Machine{Name: name}}, func(app.StartProgress) {})
		},
		"create snapshot": func(ctx context.Context) error { return rt.CreateSnapshot(ctx, name, snap) },
		"apply snapshot":  func(ctx context.Context) error { return rt.ApplySnapshot(ctx, name, snap) },
		"delete snapshot": func(ctx context.Context) error { return rt.DeleteSnapshot(ctx, name, snap) },
		"list snapshots": func(ctx context.Context) error {
			_, err := rt.ListSnapshots(ctx, name)
			return err
		},
	}
	for op, run := range ops {
		t.Run(op, func(t *testing.T) {
			t.Parallel()
			hostCheck, ok := errors.AsType[*app.HostCheckError](run(t.Context()))
			assert.Assert(t, ok)
			assert.DeepEqual(t, hostCheck.Check, missing)
		})
	}
}
