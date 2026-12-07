// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"gotest.tools/v3/assert"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/cagodtest"
	"github.com/kakala666/cago/internal/client"
	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/i18n"
	"github.com/kakala666/cago/internal/ui"
)

// recorder records the events emitted to the frontend.
type recorder struct{ events chan ui.Event }

func newRecorder() *recorder { return &recorder{events: make(chan ui.Event, 256)} }

func (r *recorder) Emit(e ui.Event) { r.events <- e }

// next returns the next event, failing the test if none comes in time.
func (r *recorder) next(t *testing.T) ui.Event {
	t.Helper()
	select {
	case e := <-r.events:
		return e
	case <-time.After(10 * time.Second):
		assert.Assert(t, false, "no event")
		return nil
	}
}

// until returns the events up to and including the first for which last holds.
func (r *recorder) until(t *testing.T, last func(ui.Event) bool) []ui.Event {
	t.Helper()
	var got []ui.Event
	for {
		e := r.next(t)
		got = append(got, e)
		if last(e) {
			return got
		}
	}
}

// drained returns the events recorded so far, in a synctest bubble once
// every goroutine is blocked.
func (r *recorder) drained() []ui.Event {
	synctest.Wait()
	var got []ui.Event
	for {
		select {
		case e := <-r.events:
			got = append(got, e)
		default:
			return got
		}
	}
}

// watch runs b.Watch until the test ends, and waits until it has subscribed.
func watch(t *testing.T, b *ui.Backend) *recorder {
	t.Helper()
	rec := newRecorder()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		b.Watch(ctx, rec)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	assert.DeepEqual(t, rec.next(t), ui.Event(ui.ReloadEvent{}))
	return rec
}

func stateIs(name string, s ui.MachineState) func(ui.Event) bool {
	return func(e ui.Event) bool {
		m, ok := e.(ui.MachineStateEvent)
		return ok && m.Machine == name && m.State == s
	}
}

func TestWatch_Start(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	ctx := t.Context()
	_, err := d.Client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "work"})
	assert.NilError(t, err)
	d.Runtime.ReportOnStart(
		app.StartProgress{Stage: app.StageDownloadingImage, Done: 512, Total: 1024},
		app.StartProgress{Stage: app.StageDownloadingImage, Done: 1024, Total: 1024},
		app.StartProgress{Stage: app.StageBooting},
		app.StartProgress{Stage: app.StageProvisioning},
		app.StartProgress{Stage: app.StageSyncing, Done: 3, Total: 10},
	)
	b := connect(t, d, i18n.English)
	rec := watch(t, b)

	machines := ui.NewMachineService(b, &picker{})
	assert.NilError(t, machines.Start(ctx, "work"))
	assert.DeepEqual(t, rec.until(t, stateIs("work", ui.MachineRunning)), []ui.Event{
		ui.MachineStateEvent{Machine: "work", State: ui.MachineStarting},
		ui.StartProgressEvent{Machine: "work", Progress: ui.StartProgress{Stage: ui.StageDownloadingImage, Done: 512, Total: 1024}},
		ui.StartProgressEvent{Machine: "work", Progress: ui.StartProgress{Stage: ui.StageDownloadingImage, Done: 1024, Total: 1024}},
		ui.StartProgressEvent{Machine: "work", Progress: ui.StartProgress{Stage: ui.StageBooting}},
		ui.StartProgressEvent{Machine: "work", Progress: ui.StartProgress{Stage: ui.StageProvisioning}},
		ui.StartProgressEvent{Machine: "work", Progress: ui.StartProgress{Stage: ui.StageSyncing, Done: 3, Total: 10}},
		ui.MachineStateEvent{Machine: "work", State: ui.MachineRunning},
	})

	// A Machine started or stopped elsewhere, as from the CLI, shows too.
	_, err = d.Client.StopMachine(ctx, &cagov1.StopMachineRequest{Name: "work"})
	assert.NilError(t, err)
	assert.DeepEqual(t, rec.until(t, stateIs("work", ui.MachineStopped)), []ui.Event{
		ui.MachineStateEvent{Machine: "work", State: ui.MachineStopping},
		ui.MachineStateEvent{Machine: "work", State: ui.MachineStopped},
	})

	assert.NilError(t, machines.Start(ctx, "work"))
	rec.until(t, stateIs("work", ui.MachineRunning))
	assert.NilError(t, machines.Stop(ctx, "work"))
	assert.DeepEqual(t, rec.until(t, stateIs("work", ui.MachineStopped)), []ui.Event{
		ui.MachineStateEvent{Machine: "work", State: ui.MachineStopping},
		ui.MachineStateEvent{Machine: "work", State: ui.MachineStopped},
	})
}

// A start that fails for a reason with a code of its own, started
// elsewhere (as from the CLI), is described in the UI's language.
func TestWatch_AFailedStartFromElsewhereIsDescribedInTheUIsLanguage(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	ctx := t.Context()
	_, err := d.Client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "work"})
	assert.NilError(t, err)
	d.Runtime.FailStart(&app.NotRunningError{Machine: "work"})
	rec := watch(t, connect(t, d, i18n.Chinese))

	_, err = d.Client.StartMachine(ctx, &cagov1.StartMachineRequest{Name: "work"})
	assert.Assert(t, err != nil)

	events := rec.until(t, func(e ui.Event) bool {
		m, ok := e.(ui.MachineStateEvent)
		return ok && m.Failure != nil
	})
	failed := events[len(events)-1].(ui.MachineStateEvent)
	assert.DeepEqual(t, *failed.Failure, ui.Failure{
		Operation: ui.OperationStart, Code: "not-running",
		Message: "机器 work 没有在运行。请用 cago start work 启动。",
	})
}

func TestWatch_StartFails(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	ctx := t.Context()
	_, err := d.Client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "work"})
	assert.NilError(t, err)
	d.Runtime.ReportOnStart(app.StartProgress{Stage: app.StageBooting}, app.StartProgress{Stage: app.StageProvisioning})
	d.Runtime.FailStart(errors.New("init script exited with 1"))
	b := connect(t, d, i18n.Chinese)
	rec := watch(t, b)

	err = ui.NewMachineService(b, &picker{}).Start(ctx, "work")
	uiErr, ok := errors.AsType[*ui.ServiceError](err)
	assert.Assert(t, ok, "%v", err)
	assert.Equal(t, uiErr.Message, "错误：init script exited with 1")

	// The failure names the step it happened in.
	assert.DeepEqual(t, rec.until(t, func(e ui.Event) bool {
		m, ok := e.(ui.MachineStateEvent)
		return ok && m.Failure != nil
	}), []ui.Event{
		ui.MachineStateEvent{Machine: "work", State: ui.MachineStarting},
		ui.StartProgressEvent{Machine: "work", Progress: ui.StartProgress{Stage: ui.StageBooting}},
		ui.StartProgressEvent{Machine: "work", Progress: ui.StartProgress{Stage: ui.StageProvisioning}},
		ui.MachineStateEvent{Machine: "work", State: ui.MachineNotCreated, Failure: &ui.Failure{
			Operation: ui.OperationStart, Stage: ui.StageProvisioning, Message: "错误：init script exited with 1", Code: "internal",
		}},
	})

	// Starting again clears nothing on the Go side: a new start begins.
	d.Runtime.FailStart(nil)
	assert.NilError(t, ui.NewMachineService(b, &picker{}).Start(ctx, "work"))
	assert.DeepEqual(t, rec.until(t, stateIs("work", ui.MachineRunning)), []ui.Event{
		ui.MachineStateEvent{Machine: "work", State: ui.MachineStarting},
		ui.StartProgressEvent{Machine: "work", Progress: ui.StartProgress{Stage: ui.StageBooting}},
		ui.StartProgressEvent{Machine: "work", Progress: ui.StartProgress{Stage: ui.StageProvisioning}},
		ui.MachineStateEvent{Machine: "work", State: ui.MachineRunning},
	})
}

func TestStartStop_Errors(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	ctx := t.Context()
	for _, tc := range []struct {
		lang i18n.Lang
		op   func(*ui.MachineService) error
		want ui.ServiceError
	}{
		{
			i18n.English, func(s *ui.MachineService) error { return s.Start(ctx, "nope") },
			ui.ServiceError{Code: "not-found", Message: "Machine nope does not exist."},
		},
		{
			i18n.Chinese, func(s *ui.MachineService) error { return s.Stop(ctx, "nope") },
			ui.ServiceError{Code: "not-found", Message: "机器 nope 不存在。"},
		},
	} {
		err := tc.op(ui.NewMachineService(connect(t, d, tc.lang), &picker{}))
		uiErr, ok := errors.AsType[*ui.ServiceError](err)
		assert.Assert(t, ok, "%v", err)
		assert.DeepEqual(t, *uiErr, tc.want)
	}
}

// eventsClient serves WatchEvents from streams the test drives.
type eventsClient struct {
	cagov1.CagoServiceClient
	streams chan *eventStream

	mu   sync.Mutex
	fail error // WatchEvents fails with it while set
}

func newEventsClient() *eventsClient {
	return &eventsClient{streams: make(chan *eventStream, 16)}
}

func (c *eventsClient) setFail(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.fail = err
}

func (c *eventsClient) WatchEvents(ctx context.Context, _ *cagov1.WatchEventsRequest, _ ...grpc.CallOption) (grpc.ServerStreamingClient[cagov1.WatchEventsResponse], error) {
	c.mu.Lock()
	err := c.fail
	c.mu.Unlock()
	if err != nil {
		return nil, err
	}
	s := &eventStream{ctx: ctx, events: make(chan *cagov1.WatchEventsResponse), broken: make(chan error, 1)}
	c.streams <- s
	return s, nil
}

type eventStream struct {
	grpc.ClientStream
	ctx    context.Context
	events chan *cagov1.WatchEventsResponse
	broken chan error
}

func (s *eventStream) Header() (metadata.MD, error) { return metadata.MD{}, nil }

func (s *eventStream) Recv() (*cagov1.WatchEventsResponse, error) {
	select {
	case ev := <-s.events:
		return ev, nil
	case err := <-s.broken:
		return nil, err
	case <-s.ctx.Done():
		return nil, s.ctx.Err()
	}
}

func connectTo(t *testing.T, c cagov1.CagoServiceClient) *ui.Backend {
	t.Helper()
	b := ui.Connect(t.Context(), i18n.New(i18n.English), client.EnsureOptions{
		Connect: func(context.Context) (cagov1.CagoServiceClient, func(), error) { return c, func() {}, nil },
	})
	t.Cleanup(b.Close)
	return b
}

func running(machine string, dropped uint32) *cagov1.WatchEventsResponse {
	return &cagov1.WatchEventsResponse{Machine: machine, Dropped: dropped, Event: &cagov1.WatchEventsResponse_MachineState{
		MachineState: &cagov1.MachineStateChanged{State: cagov1.MachineState_MACHINE_STATE_RUNNING},
	}}
}

func TestWatch_Dropped(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		c := newEventsClient()
		rec := watch(t, connectTo(t, c))
		s := <-c.streams

		s.events <- running("work", 0)
		assert.DeepEqual(t, rec.drained(), []ui.Event{
			ui.MachineStateEvent{Machine: "work", State: ui.MachineRunning},
		})

		// Events were lost: the frontend reads everything again.
		s.events <- running("play", 3)
		assert.DeepEqual(t, rec.drained(), []ui.Event{
			ui.ReloadEvent{},
			ui.MachineStateEvent{Machine: "play", State: ui.MachineRunning},
		})
	})
}

func TestWatch_StopFails(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		c := newEventsClient()
		rec := watch(t, connectTo(t, c))
		s := <-c.streams
		state := func(st cagov1.MachineState, err string) *cagov1.WatchEventsResponse {
			return &cagov1.WatchEventsResponse{Machine: "work", Event: &cagov1.WatchEventsResponse_MachineState{
				MachineState: &cagov1.MachineStateChanged{State: st, Error: err},
			}}
		}
		s.events <- state(cagov1.MachineState_MACHINE_STATE_STOPPING, "")
		s.events <- state(cagov1.MachineState_MACHINE_STATE_RUNNING, "qemu did not exit")
		// Without the transition seen, which operation failed is not known.
		s.events <- state(cagov1.MachineState_MACHINE_STATE_BROKEN, "lost")
		assert.DeepEqual(t, rec.drained(), []ui.Event{
			ui.MachineStateEvent{Machine: "work", State: ui.MachineStopping},
			ui.MachineStateEvent{Machine: "work", State: ui.MachineRunning, Failure: &ui.Failure{
				Operation: ui.OperationStop, Message: "Error: qemu did not exit",
			}},
			ui.MachineStateEvent{Machine: "work", State: ui.MachineBroken, Failure: &ui.Failure{
				Message: "Error: lost",
			}},
		})
	})
}

func TestWatch_Reconnects(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		c := newEventsClient()
		b := connectTo(t, c)
		appSvc := ui.NewAppService(b, "1.2.3")
		rec := watch(t, b)
		s := <-c.streams

		// cagod goes away.
		unavailable := status.Error(codes.Unavailable, "connection refused")
		c.setFail(unavailable)
		s.broken <- unavailable
		assert.DeepEqual(t, rec.drained(), []ui.Event{ui.CagodConnectionEvent{Connected: false}})
		st, err := appSvc.Cagod(t.Context())
		assert.NilError(t, err)
		assert.DeepEqual(t, st, ui.CagodStatus{Ready: true, Reconnecting: true})

		// Retrying in vain says nothing more.
		time.Sleep(time.Minute)
		assert.DeepEqual(t, rec.drained(), []ui.Event(nil))

		// cagod is back: the frontend reads everything again.
		c.setFail(nil)
		time.Sleep(time.Minute)
		<-c.streams
		assert.DeepEqual(t, rec.drained(), []ui.Event{ui.CagodConnectionEvent{Connected: true}, ui.ReloadEvent{}})
		st, err = appSvc.Cagod(t.Context())
		assert.NilError(t, err)
		assert.DeepEqual(t, st, ui.CagodStatus{Ready: true})
	})
}

func TestWatch_OldCagod(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		c := newEventsClient()
		c.setFail(status.Error(codes.Unimplemented, "unknown method WatchEvents"))
		b := connectTo(t, c)
		rec := newRecorder()
		// Without events to watch, Watch returns and cagod stays connected.
		b.Watch(t.Context(), rec)
		assert.DeepEqual(t, rec.drained(), []ui.Event(nil))
		st, err := ui.NewAppService(b, "1.2.3").Cagod(t.Context())
		assert.NilError(t, err)
		assert.DeepEqual(t, st, ui.CagodStatus{Ready: true})
	})
}

func TestWatch_Ports(t *testing.T) {
	t.Parallel()
	r := newDetailRig(t)
	b := connect(t, r.d, i18n.English)
	rec := watch(t, b)
	work, err := domain.ParseMachineName("work")
	assert.NilError(t, err)
	for _, c := range []app.PortChange{
		// The Machine listens on a port: forwarded on its own.
		{Port: app.PortStatus{Protocol: "tcp", Guest: "0.0.0.0:8080", Host: "127.0.0.1:8080"}},
		// A rule's port was taken on the host.
		{Port: app.PortStatus{Protocol: "tcp", Guest: "0.0.0.0:3000", Host: "127.0.0.1:3001"}},
		{Port: app.PortStatus{Protocol: "udp", Guest: "0.0.0.0:9000", Error: "bind: permission denied"}},
		// It stops listening.
		{Port: app.PortStatus{Protocol: "tcp", Guest: "0.0.0.0:8080", Host: "127.0.0.1:8080"}, Removed: true},
		// A rule stays, not listening.
		{Port: app.PortStatus{Protocol: "tcp", Guest: "0.0.0.0:3000", Host: "127.0.0.1:3001"}, Removed: true},
	} {
		r.d.Runtime.Change(work, app.MachineChange{Port: &c})
	}
	var got []ui.Event
	for range 5 {
		got = append(got, rec.next(t))
	}
	assert.DeepEqual(t, got, []ui.Event{
		ui.PortChangedEvent{Machine: "work", Port: ui.PortForward{Protocol: "tcp", GuestPort: 8080, Host: "127.0.0.1:8080"}},
		ui.PortChangedEvent{Machine: "work", Port: ui.PortForward{Protocol: "tcp", GuestPort: 3000, Host: "127.0.0.1:3001", Rule: true, MovedFrom: 3000}},
		ui.PortChangedEvent{Machine: "work", Port: ui.PortForward{Protocol: "udp", GuestPort: 9000, Failure: "Error: bind: permission denied"}},
		ui.PortChangedEvent{Machine: "work", Port: ui.PortForward{Protocol: "tcp", GuestPort: 8080}, Removed: true},
		ui.PortChangedEvent{Machine: "work", Port: ui.PortForward{Protocol: "tcp", GuestPort: 3000, Rule: true}},
	})
}

func TestWatch_MountSync(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	b := connect(t, d, i18n.English)
	rec := watch(t, b)
	work, err := domain.ParseMachineName("work")
	assert.NilError(t, err)
	cases := []struct {
		in   app.MountSyncStatus
		want ui.MountSync
	}{
		{app.MountSyncStatus{State: "starting"}, ui.MountSync{Phase: ui.SyncConnecting}},
		{app.MountSyncStatus{State: "Connecting to beta"}, ui.MountSync{Phase: ui.SyncConnecting}},
		{app.MountSyncStatus{State: "Scanning files"}, ui.MountSync{Phase: ui.SyncSyncing}},
		{app.MountSyncStatus{State: "Staging files on beta", Progress: "3/10 files"}, ui.MountSync{Phase: ui.SyncSyncing, Done: 3, Total: 10}},
		{app.MountSyncStatus{State: "Watching for changes"}, ui.MountSync{Phase: ui.SyncSynced}},
		{
			app.MountSyncStatus{State: "Watching for changes", Conflicts: []string{"x"}, Problems: []string{"y: denied"}},
			ui.MountSync{Phase: ui.SyncSynced, Conflicts: []string{"x"}, Problems: []string{"y: denied"}},
		},
		{app.MountSyncStatus{State: "Halted due to root deletion"}, ui.MountSync{Phase: ui.SyncFailed, Message: "Halted due to root deletion"}},
		{app.MountSyncStatus{State: "Connecting to beta", Error: "unable to connect"}, ui.MountSync{Phase: ui.SyncFailed, Message: "unable to connect"}},
	}
	for i, tc := range cases {
		// One Mount each: cagod paces a Mount's changes of progress.
		tc.in.Target = fmt.Sprintf("/m%d", i)
		r := tc.in
		d.Runtime.Change(work, app.MachineChange{Sync: &r})
	}
	for i, tc := range cases {
		tc.want.Target = fmt.Sprintf("/m%d", i)
		assert.DeepEqual(t, rec.next(t), ui.Event(ui.MountSyncEvent{Machine: "work", Sync: tc.want}))
	}
}
