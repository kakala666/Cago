// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"context"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
)

// Event is a UI event: what the frontend learns without asking. Each kind is
// a type here with its name; cmd/cago-ui registers each with Wails, which
// gives the frontend its TypeScript type, and the frontend handles each in
// ui/src/lib/events.ts. A new kind of event takes those three steps.
type Event interface {
	// EventName is the event's name, one of the Event* constants.
	EventName() string
}

// Emitter sends events to the frontend. cmd/cago-ui implements it with
// Wails; it must not block.
type Emitter interface {
	Emit(Event)
}

// The events' names.
const (
	EventMachineState    = "machine:state"
	EventStartProgress   = "machine:start-progress"
	EventCagodConnection = "cagod:connection"
	EventReload          = "ui:reload"
)

// MachineStateEvent says a Machine reached a state, from the UI, the CLI or
// cagod itself.
type MachineStateEvent struct {
	Machine string       `json:"machine"`
	State   MachineState `json:"state"`
	// Failure is set when the operation that led there failed.
	Failure *Failure `json:"failure,omitempty"`
}

// StartProgressEvent says a Machine's start got further.
type StartProgressEvent struct {
	Machine  string        `json:"machine"`
	Progress StartProgress `json:"progress"`
}

// CagodConnectionEvent says the connection to cagod broke, and the UI keeps
// trying to reconnect, or it is back.
type CagodConnectionEvent struct {
	Connected bool `json:"connected"`
}

// ReloadEvent says what the frontend has read of cagod may be out of date:
// events were lost, or may have been while there was no subscription. It
// reads everything again.
type ReloadEvent struct{}

func (MachineStateEvent) EventName() string    { return EventMachineState }
func (StartProgressEvent) EventName() string   { return EventStartProgress }
func (CagodConnectionEvent) EventName() string { return EventCagodConnection }
func (ReloadEvent) EventName() string          { return EventReload }

// StartStage is a step in starting a Machine, in the order a start goes
// through them; a start skips the steps it does not need.
type StartStage string

// The steps of a start.
const (
	StageDownloadingImage StartStage = "downloading-image"
	StageBooting          StartStage = "booting"
	StageProvisioning     StartStage = "provisioning" // running the Provision Scripts
	StageSyncing          StartStage = "syncing"      // the first sync of the synced Mounts
)

// StartProgress is how far a start has got. Done and Total count bytes while
// downloading the image and files while syncing; Total is 0 when unknown,
// and both are 0 in the other steps.
type StartProgress struct {
	Stage StartStage `json:"stage"`
	Done  int64      `json:"done"`
	Total int64      `json:"total"`
}

// Operation is what is done to a Machine that can fail on its way.
type Operation string

// The operations.
const (
	OperationStart Operation = "start"
	OperationStop  Operation = "stop"
)

// Failure is why an operation on a Machine failed, and in which step of a
// start, if it failed in one.
type Failure struct {
	// Operation is the one that failed; empty if not known, as when its
	// beginning was not seen.
	Operation Operation  `json:"operation,omitempty"`
	Stage     StartStage `json:"stage,omitempty"`
	// Message is localized, ready to show.
	Message string `json:"message"`
}

// How long Watch waits before subscribing again, at first and at most.
const (
	retryFirst = 250 * time.Millisecond
	retryMax   = 5 * time.Second
)

// Watch subscribes once to cagod's events and emits them, as UI events, to
// e until ctx is done. When the subscription breaks, it says so and keeps
// subscribing again; cagod's connection reconnects on its own. After every
// subscription, the first included, and whenever cagod dropped events, it
// emits a ReloadEvent: the frontend may have missed something, as it may
// have read before the subscription was in place. Watch returns at once if
// connecting to cagod failed, and when cagod has no events to watch (an
// older cagod).
func (b *Backend) Watch(ctx context.Context, e Emitter) {
	c, err := b.client(ctx)
	if err != nil {
		return
	}
	retry := retryFirst
	for {
		stream, err := c.WatchEvents(ctx, &cagov1.WatchEventsRequest{})
		if err == nil {
			// Once the headers arrive, the subscription is in place.
			_, err = stream.Header()
		}
		if status.Code(err) == codes.Unimplemented {
			return
		}
		if err == nil {
			if b.reconnecting.Swap(false) {
				e.Emit(CagodConnectionEvent{Connected: true})
			}
			e.Emit(ReloadEvent{})
			retry = retryFirst
			b.relay(stream, e)
		}
		if ctx.Err() != nil {
			return
		}
		if !b.reconnecting.Swap(true) {
			e.Emit(CagodConnectionEvent{Connected: false})
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(retry):
		}
		retry = min(2*retry, retryMax)
	}
}

// relay emits the stream's events until it breaks.
func (b *Backend) relay(stream interface {
	Recv() (*cagov1.WatchEventsResponse, error)
}, e Emitter,
) {
	// The step each Machine's start is in, to name the one a start failed in.
	stages := map[string]StartStage{}
	// The operation each Machine is going through, to name the one that failed.
	ops := map[string]Operation{}
	for {
		ev, err := stream.Recv()
		if err != nil {
			return
		}
		if ev.GetDropped() > 0 {
			clear(stages)
			clear(ops)
			e.Emit(ReloadEvent{})
		}
		machine := ev.GetMachine()
		if p := ev.GetStartProgress(); p != nil {
			stage := startStage(p.GetStage())
			if stage == "" {
				continue
			}
			stages[machine] = stage
			e.Emit(StartProgressEvent{Machine: machine, Progress: StartProgress{
				Stage: stage, Done: p.GetDone(), Total: p.GetTotal(),
			}})
			continue
		}
		st := ev.GetMachineState()
		if st == nil {
			continue // ports and sync: not shown yet
		}
		out := MachineStateEvent{Machine: machine, State: eventState(st.GetState())}
		if msg := st.GetError(); msg != "" {
			out.Failure = &Failure{Operation: ops[machine], Stage: stages[machine], Message: b.p.T("error.generic", msg)}
		}
		delete(stages, machine)
		switch out.State {
		case MachineStarting:
			ops[machine] = OperationStart
		case MachineStopping:
			ops[machine] = OperationStop
		default:
			delete(ops, machine)
		}
		e.Emit(out)
	}
}

func startStage(s cagov1.StartStage) StartStage {
	switch s {
	case cagov1.StartStage_START_STAGE_DOWNLOADING_IMAGE:
		return StageDownloadingImage
	case cagov1.StartStage_START_STAGE_BOOTING:
		return StageBooting
	case cagov1.StartStage_START_STAGE_PROVISIONING:
		return StageProvisioning
	case cagov1.StartStage_START_STAGE_SYNCING:
		return StageSyncing
	default:
		return ""
	}
}

func eventState(s cagov1.MachineState) MachineState {
	switch s {
	case cagov1.MachineState_MACHINE_STATE_CREATED:
		return MachineNotCreated
	case cagov1.MachineState_MACHINE_STATE_STARTING:
		return MachineStarting
	case cagov1.MachineState_MACHINE_STATE_RUNNING:
		return MachineRunning
	case cagov1.MachineState_MACHINE_STATE_STOPPING:
		return MachineStopping
	case cagov1.MachineState_MACHINE_STATE_STOPPED:
		return MachineStopped
	case cagov1.MachineState_MACHINE_STATE_DELETED:
		return MachineDeleted
	case cagov1.MachineState_MACHINE_STATE_BROKEN:
		return MachineBroken
	default:
		return MachineUnknown
	}
}
