// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package app_test

import (
	"context"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/app"
)

// next returns the next event, failing the test if none is waiting.
func next(t *testing.T, sub *app.Subscription) app.Event {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	cancel() // only what is already queued
	ev, err := sub.Next(ctx)
	assert.NilError(t, err, "no event waiting")
	return ev
}

func TestEvents_AMachinesLifeIsPublished(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	sub := must(h.svc.Subscribe(""))
	defer sub.Close()
	ctx := t.Context()

	must(h.svc.CreateMachine(ctx, app.CreateMachineRequest{Name: "work"}))
	assert.NilError(t, h.svc.StartMachine(ctx, "work"))
	assert.NilError(t, h.svc.StopMachine(ctx, "work"))
	assert.NilError(t, h.svc.DeleteMachine(ctx, "work"))

	var got []app.Event
	for range 6 {
		got = append(got, next(t, sub))
	}
	assert.DeepEqual(t, got, []app.Event{
		{Machine: "work", State: app.MachineCreated},
		{Machine: "work", State: app.MachineStarting},
		{Machine: "work", State: app.MachineRunning},
		{Machine: "work", State: app.MachineStopping},
		{Machine: "work", State: app.MachineStopped},
		{Machine: "work", State: app.MachineDeleted},
	})
}
