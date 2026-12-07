// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package lima

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lima-vm/lima/v2/pkg/limatype"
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

// A Machine never started has no disk, so no Snapshots: it lists none, even
// without Cago's QEMU to list them with. One that has a VM needs it.
func TestListSnapshots_ofAMachineNeverStartedIsEmpty(t *testing.T) {
	home := t.TempDir()
	t.Setenv("LIMA_HOME", home)
	missing := domain.HostCheck{Name: "cagos-qemu", Status: domain.HostCheckFailed, Reason: "cagos-qemu/missing"}
	rt := &Runtime{VMType: "qemu", MountType: "reverse-sshfs", CagosQEMU: func() domain.HostCheck { return missing }}
	fresh, err := domain.ParseMachineName("fresh")
	assert.NilError(t, err)

	snaps, err := rt.ListSnapshots(t.Context(), fresh)
	assert.NilError(t, err)
	assert.Equal(t, len(snaps), 0)

	work := stoppedMachine(t, home, "work", goldenLimaYAML(t))
	_, err = rt.ListSnapshots(t.Context(), work)
	hostCheck, ok := errors.AsType[*app.HostCheckError](err)
	assert.Assert(t, ok, "got %v", err)
	assert.DeepEqual(t, hostCheck.Check, missing)
}

// A forced stop that leaves the host agent or the driver running must not
// be reported as a stop: the caller learns which processes are left.
func TestConfirmStopped(t *testing.T) {
	t.Parallel()
	inst := &limatype.Instance{HostAgentPID: 101, DriverPID: 202}

	assert.NilError(t, confirmStopped(t.Context(), inst, 10*time.Millisecond, func(int) bool { return false }))

	var mu sync.Mutex
	checks := 0
	exitsSoon := func(int) bool { // still there for the first checks
		mu.Lock()
		defer mu.Unlock()
		checks++
		return checks <= 3
	}
	assert.NilError(t, confirmStopped(t.Context(), inst, 5*time.Second, exitsSoon))

	driverLeft := func(pid int) bool { return pid == 202 }
	err := confirmStopped(t.Context(), inst, 50*time.Millisecond, driverLeft)
	assert.ErrorContains(t, err, "202")
	assert.Assert(t, !strings.Contains(err.Error(), "101"), "%v", err)

	none := &limatype.Instance{}
	assert.NilError(t, confirmStopped(t.Context(), none, 10*time.Millisecond, func(int) bool { return true }))
}
