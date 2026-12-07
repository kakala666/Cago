// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui_test

import (
	"errors"
	"testing"
	"time"

	"gotest.tools/v3/assert"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/cagodtest"
	"github.com/kakala666/cago/internal/client"
	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/i18n"
	"github.com/kakala666/cago/internal/ui"
)

// connect returns a Backend connected to d, in lang.
func connect(t *testing.T, d *cagodtest.Cagod, lang i18n.Lang) *ui.Backend {
	t.Helper()
	b := ui.Connect(t.Context(), i18n.New(lang), client.EnsureOptions{Connect: d.Connect})
	t.Cleanup(b.Close)
	return b
}

// The list and the events tell every state cagod has the same way.
func TestMachineStates_ListAndEventsAgree(t *testing.T) {
	t.Parallel()
	pairs := []struct {
		status cagov1.MachineStatus
		event  cagov1.MachineState
		want   ui.MachineState
	}{
		{cagov1.MachineStatus_MACHINE_STATUS_NOT_CREATED, cagov1.MachineState_MACHINE_STATE_CREATED, ui.MachineNotCreated},
		{cagov1.MachineStatus_MACHINE_STATUS_STOPPED, cagov1.MachineState_MACHINE_STATE_STOPPED, ui.MachineStopped},
		{cagov1.MachineStatus_MACHINE_STATUS_RUNNING, cagov1.MachineState_MACHINE_STATE_RUNNING, ui.MachineRunning},
		{cagov1.MachineStatus_MACHINE_STATUS_BROKEN, cagov1.MachineState_MACHINE_STATE_BROKEN, ui.MachineBroken},
		{cagov1.MachineStatus_MACHINE_STATUS_STARTING, cagov1.MachineState_MACHINE_STATE_STARTING, ui.MachineStarting},
		{cagov1.MachineStatus_MACHINE_STATUS_STOPPING, cagov1.MachineState_MACHINE_STATE_STOPPING, ui.MachineStopping},
		{cagov1.MachineStatus_MACHINE_STATUS_UNSPECIFIED, cagov1.MachineState_MACHINE_STATE_UNSPECIFIED, ui.MachineUnknown},
	}
	for _, p := range pairs {
		assert.Equal(t, ui.StateOfStatus(p.status), p.want, "%v", p.status)
		assert.Equal(t, ui.StateOfEvent(p.event), p.want, "%v", p.event)
	}
	assert.Equal(t, ui.StateOfEvent(cagov1.MachineState_MACHINE_STATE_DELETED), ui.MachineDeleted)
	// Every value cagod may send has a state.
	assert.Equal(t, len(cagov1.MachineStatus_name), len(pairs))
	assert.Equal(t, len(cagov1.MachineState_name), len(pairs)+1)
}

func TestMachineList(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	ctx := t.Context()
	_, err := d.Client.CreateIdentity(ctx, &cagov1.CreateIdentityRequest{Name: "personal"})
	assert.NilError(t, err)
	_, err = d.Client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "work", DisplayName: "Work", Identity: "personal"})
	assert.NilError(t, err)
	_, err = d.Client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "play"})
	assert.NilError(t, err)
	_, err = d.Client.StartMachine(ctx, &cagov1.StartMachineRequest{Name: "work"})
	assert.NilError(t, err)
	work, err := domain.ParseMachineName("work")
	assert.NilError(t, err)
	d.Runtime.SetPorts(work, []app.PortStatus{
		{Protocol: "tcp", Guest: "0.0.0.0:3000", Host: "127.0.0.1:3000"},
		{Protocol: "tcp", Guest: "0.0.0.0:5432", Host: "127.0.0.1:15432"},
	})

	started := time.Date(2026, 12, 7, 9, 30, 0, 0, time.UTC)
	d.Runtime.SetUsage(work, app.MachineUsage{Started: started, Disk: 12 << 30})

	rows, err := ui.NewMachineService(connect(t, d, i18n.English), &picker{}).List(ctx)
	assert.NilError(t, err)
	disk := int64(100 << 30) // the default disk's size
	// The default Tools, the fonts for the host's language (Chinese) among them.
	defaults := []string{"cjk-fonts", "git", "node"}
	assert.DeepEqual(t, rows, []ui.MachineRow{
		{Name: "play", State: ui.MachineNotCreated, DiskUsed: new(int64(0)), DiskSize: disk, Tools: defaults},
		{
			Name: "work", Display: "Work", State: ui.MachineRunning, Identity: "personal", Ports: 2,
			Started: new(started.UnixMilli()), DiskUsed: new(int64(12 << 30)), DiskSize: disk, Tools: defaults,
		},
	})
}

// What cagod cannot tell, or does not know of, is unknown: not 0.
func TestMachineList_UsageUnknown(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	ctx := t.Context()
	_, err := d.Client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "work"})
	assert.NilError(t, err)
	_, err = d.Client.StartMachine(ctx, &cagov1.StartMachineRequest{Name: "work"})
	assert.NilError(t, err)
	d.Runtime.FailUsage(errors.New("permission denied"))

	rows, err := ui.NewMachineService(connect(t, d, i18n.English), &picker{}).List(ctx)

	assert.NilError(t, err)
	assert.Assert(t, rows[0].Started == nil && rows[0].DiskUsed == nil, "%+v", rows[0])
}

func TestMachineList_StartingAndStopping(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	ctx := t.Context()
	_, err := d.Client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "work"})
	assert.NilError(t, err)
	svc := ui.NewMachineService(connect(t, d, i18n.English), &picker{})
	var during ui.MachineState
	d.Runtime.Meanwhile(func() {
		rows, err := svc.List(ctx)
		assert.NilError(t, err)
		during = rows[0].State
	})

	assert.NilError(t, svc.Start(ctx, "work"))
	assert.Equal(t, during, ui.MachineStarting)
	assert.NilError(t, svc.Stop(ctx, "work"))
	assert.Equal(t, during, ui.MachineStopping)
}

func TestMachineList_None(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	rows, err := ui.NewMachineService(connect(t, d, i18n.English), &picker{}).List(t.Context())
	assert.NilError(t, err)
	assert.Assert(t, rows != nil, "an empty list, not null, for the frontend")
	assert.Equal(t, len(rows), 0)
}
