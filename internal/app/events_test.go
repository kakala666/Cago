// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package app_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/go-cmp/cmp/cmpopts"
	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/domain"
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

func TestEvents_AFailedStartReportsWhereTheMachineIsLeft(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	ctx := t.Context()
	must(h.svc.CreateMachine(ctx, app.CreateMachineRequest{Name: "work"}))
	sub := must(h.svc.Subscribe("work"))
	defer sub.Close()
	failure := errors.New("qemu exited")
	h.runtime.FailStart(failure)

	assert.ErrorContains(t, h.svc.StartMachine(ctx, "work"), "qemu exited")

	assert.DeepEqual(t, next(t, sub), app.Event{Machine: "work", State: app.MachineStarting})
	assert.DeepEqual(t, next(t, sub), app.Event{Machine: "work", State: app.MachineCreated, Error: "qemu exited", Cause: failure}, cmpopts.EquateErrors())
}

func TestEvents_AStartReportsItsProgressInOrder(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	ctx := t.Context()
	must(h.svc.CreateMachine(ctx, app.CreateMachineRequest{Name: "work"}))
	sub := must(h.svc.Subscribe("work"))
	defer sub.Close()
	h.runtime.ReportOnStart(
		app.StartProgress{Stage: app.StageDownloadingImage, Done: 0, Total: 300},
		app.StartProgress{Stage: app.StageDownloadingImage, Done: 300, Total: 300},
		app.StartProgress{Stage: app.StageBooting},
		app.StartProgress{Stage: app.StageProvisioning},
		app.StartProgress{Stage: app.StageSyncing, Done: 2, Total: 5},
	)

	assert.NilError(t, h.svc.StartMachine(ctx, "work"))

	var got []app.Event
	for range 7 {
		got = append(got, next(t, sub))
	}
	assert.DeepEqual(t, got, []app.Event{
		{Machine: "work", State: app.MachineStarting},
		{Machine: "work", Progress: &app.StartProgress{Stage: app.StageDownloadingImage, Done: 0, Total: 300}},
		{Machine: "work", Progress: &app.StartProgress{Stage: app.StageDownloadingImage, Done: 300, Total: 300}},
		{Machine: "work", Progress: &app.StartProgress{Stage: app.StageBooting}},
		{Machine: "work", Progress: &app.StartProgress{Stage: app.StageProvisioning}},
		{Machine: "work", Progress: &app.StartProgress{Stage: app.StageSyncing, Done: 2, Total: 5}},
		{Machine: "work", State: app.MachineRunning},
	})
}

func TestEvents_AFailedStartStopsAtTheFailedStage(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	ctx := t.Context()
	must(h.svc.CreateMachine(ctx, app.CreateMachineRequest{Name: "work"}))
	sub := must(h.svc.Subscribe("work"))
	defer sub.Close()
	h.runtime.ReportOnStart(app.StartProgress{Stage: app.StageBooting})
	failure := errors.New("qemu exited")
	h.runtime.FailStart(failure)

	assert.ErrorContains(t, h.svc.StartMachine(ctx, "work"), "qemu exited")

	assert.DeepEqual(t, next(t, sub), app.Event{Machine: "work", State: app.MachineStarting})
	assert.DeepEqual(t, next(t, sub), app.Event{Machine: "work", Progress: &app.StartProgress{Stage: app.StageBooting}})
	assert.DeepEqual(t, next(t, sub), app.Event{Machine: "work", State: app.MachineCreated, Error: "qemu exited", Cause: failure}, cmpopts.EquateErrors())
}

func TestEvents_FilteredByMachine(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	sub := must(h.svc.Subscribe("Work"))
	defer sub.Close()
	ctx := t.Context()

	must(h.svc.CreateMachine(ctx, app.CreateMachineRequest{Name: "other"}))
	must(h.svc.CreateMachine(ctx, app.CreateMachineRequest{Name: "work"}))

	assert.DeepEqual(t, next(t, sub), app.Event{Machine: "work", State: app.MachineCreated})
	_, err := h.svc.Subscribe("ls")
	assert.Assert(t, errors.As(err, new(*domain.MachineNameError)), "got %v", err)
}

// watching runs the Service's watch of the running Machines for the rest of
// the test.
func watching(t *testing.T, h harness) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		assert.Check(t, h.svc.WatchMachines(ctx))
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
}

// wait returns the next event, waiting for it a while.
func wait(t *testing.T, sub *app.Subscription) app.Event {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	ev, err := sub.Next(ctx)
	assert.NilError(t, err)
	return ev
}

func TestEvents_PortAndSyncChangesArePublishedInOrder(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	sub := must(h.svc.Subscribe("work"))
	defer sub.Close()
	watching(t, h)
	work, other := must(domain.ParseMachineName("work")), must(domain.ParseMachineName("other"))

	p3000 := app.PortStatus{Protocol: "tcp", Guest: "0.0.0.0:3000", Host: "127.0.0.1:52011"}
	p5432 := app.PortStatus{Protocol: "tcp", Guest: "0.0.0.0:5432", Host: "127.0.0.1:5432", Error: "address already in use"}
	synced := app.MountSyncStatus{Target: "/work/app", State: "Watching for changes", Conflicts: []string{"a.txt"}}
	h.runtime.Change(work, app.MachineChange{Port: &app.PortChange{Port: p3000}})
	h.runtime.Change(other, app.MachineChange{Port: &app.PortChange{Port: p3000}})
	h.runtime.Change(work, app.MachineChange{Port: &app.PortChange{Port: p5432}})
	h.runtime.Change(work, app.MachineChange{Port: &app.PortChange{Port: p3000, Removed: true}})
	h.runtime.Change(work, app.MachineChange{Sync: &synced})

	var got []app.Event
	for range 4 {
		got = append(got, wait(t, sub))
	}
	assert.DeepEqual(t, got, []app.Event{
		{Machine: "work", Port: &app.PortChange{Port: p3000}},
		{Machine: "work", Port: &app.PortChange{Port: p5432}},
		{Machine: "work", Port: &app.PortChange{Port: p3000, Removed: true}},
		{Machine: "work", Sync: &synced},
	})
}

// none checks that no event is waiting.
func none(t *testing.T, sub *app.Subscription) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	ev, err := sub.Next(ctx)
	assert.ErrorIs(t, err, context.Canceled, "unexpected %+v", ev)
}

// While only a Mount's progress changes, its sync is published once a
// second, with the latest progress; any other change is published at once.
func TestEvents_SyncProgressIsPaced(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		sub := must(h.svc.Subscribe(""))
		defer sub.Close()
		watching(t, h)
		work := must(domain.ParseMachineName("work"))
		copying := func(target string, n int) *app.MountSyncStatus {
			return &app.MountSyncStatus{Target: target, State: "Staging files on beta", Progress: fmt.Sprintf("%d/100 files", n)}
		}
		change := func(s *app.MountSyncStatus) {
			h.runtime.Change(work, app.MachineChange{Sync: s})
		}

		for n := 1; n <= 50; n++ {
			change(copying("/work/app", n))
		}
		change(copying("/work/docs", 7)) // another Mount has its own pace
		synctest.Wait()
		assert.DeepEqual(t, next(t, sub), app.Event{Machine: "work", Sync: copying("/work/app", 1)})
		assert.DeepEqual(t, next(t, sub), app.Event{Machine: "work", Sync: copying("/work/docs", 7)})
		none(t, sub)

		<-time.After(time.Second)
		synctest.Wait()
		assert.DeepEqual(t, next(t, sub), app.Event{Machine: "work", Sync: copying("/work/app", 50)})
		none(t, sub)

		change(copying("/work/app", 51))
		done := &app.MountSyncStatus{Target: "/work/app", State: "Watching for changes"}
		change(done)
		synctest.Wait()
		assert.DeepEqual(t, next(t, sub), app.Event{Machine: "work", Sync: done})
		<-time.After(5 * time.Second)
		synctest.Wait()
		none(t, sub) // 51 is out of date
	})
}

// A subscriber that does not read never holds up a start; it is told how many
// events it missed.
func TestEvents_ASlowSubscriberLosesTheOldestEvents(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		sub := must(h.svc.Subscribe(""))
		defer sub.Close()
		ctx := t.Context()
		must(h.svc.CreateMachine(ctx, app.CreateMachineRequest{Name: "work"}))

		for range 50 { // 100 events after the first
			assert.NilError(t, h.svc.StartMachine(ctx, "work"))
		}

		first := next(t, sub)
		assert.Equal(t, first.Dropped, 37, "101 events, 64 kept")
		assert.Equal(t, first.State, app.MachineStarting)
		for range 63 {
			assert.Equal(t, next(t, sub).Dropped, 0)
		}
		ctx, cancel := context.WithCancel(ctx)
		cancel()
		_, err := sub.Next(ctx)
		assert.ErrorIs(t, err, context.Canceled, "all read")
	})
}

// A subscriber waiting for events stops waiting when it goes away, and once
// closed, no longer receives anything.
func TestEvents_ASubscriberThatGoesAwayIsReleased(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		sub := must(h.svc.Subscribe(""))
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error)
		go func() {
			_, err := sub.Next(ctx)
			done <- err
		}()
		synctest.Wait()
		cancel()
		assert.ErrorIs(t, <-done, context.Canceled)
		sub.Close()

		must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"}))
		ctx, cancel = context.WithCancel(t.Context())
		cancel()
		_, err := sub.Next(ctx)
		assert.ErrorIs(t, err, context.Canceled, "nothing delivered after Close")
	})
}

func TestEvents_ConfigurationChangesArePublished(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	ctx := t.Context()
	must(h.svc.CreateMachine(ctx, app.CreateMachineRequest{Name: "work"}))
	must(h.svc.CreateIdentity(ctx, "team"))
	sub := must(h.svc.Subscribe(""))
	defer sub.Close()

	m, v, _ := h.svc.GetMachine(ctx, "work")
	m.DisplayName = "edited"
	replaced := must(h.svc.ReplaceMachine(ctx, m, nil, v))
	assert.DeepEqual(t, next(t, sub), app.Event{Machine: "work", Config: &app.ConfigChange{Version: replaced}})

	set := must(h.svc.SetSecret(ctx, app.MachineScope("work"), "TOKEN", "v"))
	assert.DeepEqual(t, next(t, sub), app.Event{Machine: "work", Config: &app.ConfigChange{Version: set.Version}})

	id, iv, _ := h.svc.GetIdentity(ctx, "team")
	id.Git.UserName = "me"
	idReplaced := must(h.svc.ReplaceIdentity(ctx, id, nil, iv))
	assert.DeepEqual(t, next(t, sub), app.Event{Identity: &app.IdentityChange{
		Name: "team", Change: app.ChangeModified, Version: idReplaced,
	}})
	idSet := must(h.svc.SetSecret(ctx, app.IdentityScope("team"), "KEY", "v"))
	assert.DeepEqual(t, next(t, sub), app.Event{Identity: &app.IdentityChange{
		Name: "team", Change: app.ChangeModified, Version: idSet.Version,
	}})

	must(h.svc.CreateIdentity(ctx, "home"))
	created := next(t, sub)
	assert.Equal(t, created.Identity.Change, app.ChangeCreated)
	assert.Equal(t, created.Identity.Name, "home")
	assert.Assert(t, created.Identity.Version != "")
	assert.NilError(t, h.svc.DeleteIdentity(ctx, "home"))
	assert.DeepEqual(t, next(t, sub), app.Event{Identity: &app.IdentityChange{Name: "home", Change: app.ChangeDeleted}})
}

func TestEvents_IdentityChangesAreNotAMachines(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	ctx := t.Context()
	must(h.svc.CreateMachine(ctx, app.CreateMachineRequest{Name: "work"}))
	sub := must(h.svc.Subscribe("work"))
	defer sub.Close()

	must(h.svc.CreateIdentity(ctx, "team"))
	must(h.svc.SetSecret(ctx, app.MachineScope("work"), "TOKEN", "v"))

	assert.Assert(t, next(t, sub).Config != nil, "the Machine's own change only")
	_, err := sub.Next(canceled(t))
	assert.Assert(t, err != nil, "nothing else")
}

func TestEvents_SnapshotChangesArePublished(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	ctx := t.Context()
	must(h.svc.CreateMachine(ctx, app.CreateMachineRequest{Name: "work"}))
	assert.NilError(t, h.svc.StartMachine(ctx, "work"))
	assert.NilError(t, h.svc.StopMachine(ctx, "work"))
	sub := must(h.svc.Subscribe("work"))
	defer sub.Close()

	assert.NilError(t, h.svc.CreateSnapshot(ctx, "work", "clean"))
	assert.NilError(t, h.svc.RestoreSnapshot(ctx, "work", "clean"))
	assert.NilError(t, h.svc.DeleteSnapshot(ctx, "work", "clean"))
	assert.Assert(t, h.svc.DeleteSnapshot(ctx, "work", "clean") != nil)

	for _, change := range []app.Change{app.ChangeCreated, app.ChangeRestored, app.ChangeDeleted} {
		assert.DeepEqual(t, next(t, sub), app.Event{Machine: "work", Snapshot: &app.SnapshotChange{Name: "clean", Change: change}})
	}
	_, err := sub.Next(canceled(t))
	assert.Assert(t, err != nil, "a failed operation publishes nothing")
}

// canceled is a context that is already done.
func canceled(t *testing.T) context.Context {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	return ctx
}
