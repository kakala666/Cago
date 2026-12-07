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
	"github.com/kakala666/cago/internal/domain"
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

func TestWatchEvents_StreamsPortAndSyncChanges(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	all := watch(t, e, "")
	work := watch(t, e, "work")
	other, err := domain.ParseMachineName("other")
	assert.NilError(t, err)
	workName, err := domain.ParseMachineName("work")
	assert.NilError(t, err)

	e.runtime.Change(other, app.MachineChange{Port: &app.PortChange{Port: app.PortStatus{Protocol: "tcp", Guest: "0.0.0.0:22", Host: "127.0.0.1:2222"}}})
	e.runtime.Change(workName, app.MachineChange{Port: &app.PortChange{Port: app.PortStatus{
		Protocol: "tcp", Guest: "0.0.0.0:3000", Host: "127.0.0.1:52011",
	}}})
	e.runtime.Change(workName, app.MachineChange{Port: &app.PortChange{Port: app.PortStatus{
		Protocol: "udp", Guest: "0.0.0.0:53", Host: "127.0.0.1:53", Error: "address already in use",
	}}})
	e.runtime.Change(workName, app.MachineChange{Port: &app.PortChange{Removed: true, Port: app.PortStatus{
		Protocol: "tcp", Guest: "0.0.0.0:3000", Host: "127.0.0.1:52011",
	}}})
	e.runtime.Change(workName, app.MachineChange{Sync: &app.MountSyncStatus{
		Target: "/work/app", State: "Watching for changes", Progress: "", Conflicts: []string{"a.txt"}, Problems: []string{"b: denied"}, Error: "lost",
	}})

	render := func(ev *cagov1.WatchEventsResponse) string {
		if p := ev.GetPortChanged(); p != nil {
			port := p.GetPort()
			return fmt.Sprintf("%s port %s %s -> %s removed=%v error=%q", ev.GetMachine(),
				port.GetProtocol(), port.GetGuestAddress(), port.GetHostAddress(), p.GetRemoved(), port.GetError())
		}
		s := ev.GetMountSync()
		return fmt.Sprintf("%s sync %s %q %v %v %q", ev.GetMachine(), s.GetTarget(), s.GetState(), s.GetConflicts(), s.GetProblems(), s.GetError())
	}
	receive := func(stream cagov1.CagoService_WatchEventsClient, n int) []string {
		var out []string
		for range n {
			ev, err := stream.Recv()
			assert.NilError(t, err)
			out = append(out, render(ev))
		}
		return out
	}
	want := []string{
		`work port tcp 0.0.0.0:3000 -> 127.0.0.1:52011 removed=false error=""`,
		`work port udp 0.0.0.0:53 -> 127.0.0.1:53 removed=false error="address already in use"`,
		`work port tcp 0.0.0.0:3000 -> 127.0.0.1:52011 removed=true error=""`,
		`work sync /work/app "Watching for changes" [a.txt] [b: denied] "lost"`,
	}
	assert.DeepEqual(t, receive(work, 4), want)
	assert.DeepEqual(t, receive(all, 5), append([]string{`other port tcp 0.0.0.0:22 -> 127.0.0.1:2222 removed=false error=""`}, want...))
}

func TestWatchEvents_RejectsAnInvalidMachineName(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	stream, err := e.client.WatchEvents(t.Context(), &cagov1.WatchEventsRequest{Machine: "ls"})
	assert.NilError(t, err)
	_, err = stream.Recv()
	assert.Equal(t, status.Code(err), codes.InvalidArgument, "%v", err)
}

func TestWatchEvents_StreamsConfigurationAndSnapshotChanges(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()
	_, err := e.client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "work"})
	assert.NilError(t, err)
	_, err = e.client.StartMachine(ctx, &cagov1.StartMachineRequest{Name: "work"})
	assert.NilError(t, err)
	_, err = e.client.StopMachine(ctx, &cagov1.StopMachineRequest{Name: "work"})
	assert.NilError(t, err)
	all := watch(t, e, "")
	work := watch(t, e, "work")

	got, err := e.client.GetMachineConfig(ctx, &cagov1.GetMachineConfigRequest{Name: "work"})
	assert.NilError(t, err)
	applied, err := e.client.ApplyMachineConfig(ctx, &cagov1.ApplyMachineConfigRequest{Yaml: got.GetYaml()})
	assert.NilError(t, err)
	_, err = e.client.CreateSnapshot(ctx, &cagov1.CreateSnapshotRequest{Machine: "work", Snapshot: "clean"})
	assert.NilError(t, err)
	_, err = e.client.CreateIdentity(ctx, &cagov1.CreateIdentityRequest{Name: "team"})
	assert.NilError(t, err)
	_, err = e.client.DeleteIdentity(ctx, &cagov1.DeleteIdentityRequest{Name: "team"})
	assert.NilError(t, err)

	render := func(ev *cagov1.WatchEventsResponse) string {
		switch {
		case ev.GetConfigChanged() != nil:
			return fmt.Sprintf("%s config version=%v", ev.GetMachine(), ev.GetConfigChanged().GetVersion() == applied.GetVersion())
		case ev.GetSnapshotChanged() != nil:
			s := ev.GetSnapshotChanged()
			return fmt.Sprintf("%s snapshot %s %s", ev.GetMachine(), s.GetSnapshot(), s.GetChange())
		case ev.GetIdentityChanged() != nil:
			id := ev.GetIdentityChanged()
			return fmt.Sprintf("%q identity %s %s version=%v", ev.GetMachine(), id.GetIdentity(), id.GetChange(), id.GetVersion() != "")
		default:
			return fmt.Sprintf("unexpected %v", ev)
		}
	}
	receive := func(stream cagov1.CagoService_WatchEventsClient, n int) []string {
		var out []string
		for range n {
			ev, err := stream.Recv()
			assert.NilError(t, err)
			out = append(out, render(ev))
		}
		return out
	}
	assert.DeepEqual(t, receive(all, 4), []string{
		"work config version=true",
		"work snapshot clean CHANGE_CREATED",
		`"" identity team CHANGE_CREATED version=true`,
		`"" identity team CHANGE_DELETED version=false`,
	})
	// A subscription to one Machine has no Identity events.
	assert.DeepEqual(t, receive(work, 2), []string{
		"work config version=true",
		"work snapshot clean CHANGE_CREATED",
	})
}
