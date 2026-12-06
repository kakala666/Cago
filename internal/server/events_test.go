// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package server_test

import (
	"context"
	"fmt"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gotest.tools/v3/assert"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/app"
)

// watch subscribes to the events of machine (every Machine if empty) and
// waits until the subscription is in place.
func watch(t *testing.T, e env, machine string) cagov1.CagoService_WatchEventsClient {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	stream, err := e.client.WatchEvents(ctx, &cagov1.WatchEventsRequest{Machine: machine})
	assert.NilError(t, err)
	_, err = stream.Header()
	assert.NilError(t, err)
	return stream
}

// states receives n events and renders each as "machine state".
func states(t *testing.T, stream cagov1.CagoService_WatchEventsClient, n int) []string {
	t.Helper()
	var out []string
	for range n {
		ev, err := stream.Recv()
		assert.NilError(t, err)
		out = append(out, fmt.Sprintf("%s %s", ev.GetMachine(), ev.GetMachineState().GetState()))
	}
	return out
}

func TestWatchEvents_StreamsMachineStates(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()
	all := watch(t, e, "")
	work := watch(t, e, "Work")

	_, err := e.client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "other"})
	assert.NilError(t, err)
	_, err = e.client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "work"})
	assert.NilError(t, err)
	_, err = e.client.StartMachine(ctx, &cagov1.StartMachineRequest{Name: "work"})
	assert.NilError(t, err)

	assert.DeepEqual(t, states(t, all, 4), []string{
		"other MACHINE_STATE_CREATED",
		"work MACHINE_STATE_CREATED",
		"work MACHINE_STATE_STARTING",
		"work MACHINE_STATE_RUNNING",
	})
	assert.DeepEqual(t, states(t, work, 3), []string{
		"work MACHINE_STATE_CREATED",
		"work MACHINE_STATE_STARTING",
		"work MACHINE_STATE_RUNNING",
	})
}

func TestWatchEvents_StreamsStartProgress(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()
	_, err := e.client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "work"})
	assert.NilError(t, err)
	stream := watch(t, e, "work")
	e.runtime.ReportOnStart(
		app.StartProgress{Stage: app.StageDownloadingImage, Done: 100, Total: 300},
		app.StartProgress{Stage: app.StageBooting},
		app.StartProgress{Stage: app.StageProvisioning},
		app.StartProgress{Stage: app.StageSyncing, Done: 2, Total: 5},
	)

	_, err = e.client.StartMachine(ctx, &cagov1.StartMachineRequest{Name: "work"})
	assert.NilError(t, err)

	var got []string
	for range 6 {
		ev, err := stream.Recv()
		assert.NilError(t, err)
		if p := ev.GetStartProgress(); p != nil {
			got = append(got, fmt.Sprintf("%s %d/%d", p.GetStage(), p.GetDone(), p.GetTotal()))
		} else {
			got = append(got, ev.GetMachineState().GetState().String())
		}
	}
	assert.DeepEqual(t, got, []string{
		"MACHINE_STATE_STARTING",
		"START_STAGE_DOWNLOADING_IMAGE 100/300",
		"START_STAGE_BOOTING 0/0",
		"START_STAGE_PROVISIONING 0/0",
		"START_STAGE_SYNCING 2/5",
		"MACHINE_STATE_RUNNING",
	})
}

func TestWatchEvents_RejectsAnInvalidMachineName(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	stream, err := e.client.WatchEvents(t.Context(), &cagov1.WatchEventsRequest{Machine: "ls"})
	assert.NilError(t, err)
	_, err = stream.Recv()
	assert.Equal(t, status.Code(err), codes.InvalidArgument, "%v", err)
}
