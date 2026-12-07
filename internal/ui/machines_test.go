// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui_test

import (
	"testing"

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

	rows, err := ui.NewMachineService(connect(t, d, i18n.English), &picker{}).List(ctx)
	assert.NilError(t, err)
	assert.DeepEqual(t, rows, []ui.MachineRow{
		{Name: "play", State: ui.MachineNotCreated},
		{Name: "work", Display: "Work", State: ui.MachineRunning, Identity: "personal", Ports: 2},
	})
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
