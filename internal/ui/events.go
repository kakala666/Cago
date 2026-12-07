// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"context"
	"slices"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/i18n/reason"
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
	EventPortChanged     = "machine:port"
	EventMountSync       = "machine:mount-sync"
	EventMachineConfig   = "machine:config"
	EventSnapshot        = "machine:snapshot"
	EventIdentity        = "identity:changed"
	EventCagodConnection = "cagod:connection"
	EventReload          = "ui:reload"
)

// Change is what happened to a configuration or a Snapshot.
type Change string

// The changes.
const (
	ChangeCreated  Change = "created"
	ChangeModified Change = "modified"
	ChangeDeleted  Change = "deleted"
	ChangeRestored Change = "restored" // a Snapshot the Machine was rolled back to
)

// MachineConfigEvent says a Machine's configuration was saved, from the UI
// or the CLI, and is now at Version. A form that saved it itself got that
// version from the save, and so tells its own save from another's.
type MachineConfigEvent struct {
	Machine string `json:"machine"`
	Version string `json:"version"`
}

// SnapshotEvent says a Snapshot of a Machine was created, restored or
// deleted.
type SnapshotEvent struct {
	Machine  string `json:"machine"`
	Snapshot string `json:"snapshot"`
	Change   Change `json:"change"`
}

// IdentityEvent says an Identity was created, modified or deleted; Version
// is the one it is at now, "" once deleted. The Machines bound to it show
// it, so their details change too.
type IdentityEvent struct {
	Identity string `json:"identity"`
	Change   Change `json:"change"`
	Version  string `json:"version"`
}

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

// PortChangedEvent says one of a running Machine's Port Forwards changed:
// it listens on the host, or failed to, or it was removed. A rule of the
// configuration is never removed: it shows as not listening instead.
type PortChangedEvent struct {
	Machine string      `json:"machine"`
	Port    PortForward `json:"port"`
	// Removed is set when the Port Forward is gone; Port then names it by
	// its protocol and port in the Machine.
	Removed bool `json:"removed"`
}

// MountSyncEvent says the sync of one of a running Machine's synced Mounts
// changed. While only its progress does, it comes at most once a second.
type MountSyncEvent struct {
	Machine string    `json:"machine"`
	Sync    MountSync `json:"sync"`
}

// CagodConnectionEvent says the connection to cagod broke, and the UI keeps
// trying to reconnect, or it is back.
type CagodConnectionEvent struct {
	Connected bool `json:"connected"`
}

// ReloadEvent says what the frontend has read of cagod may be out of date:
// events were lost, or may have been while there was no subscription, or
// the language switched, which the messages it got were translated into.
// It reads everything again.
type ReloadEvent struct{}

func (MachineStateEvent) EventName() string    { return EventMachineState }
func (StartProgressEvent) EventName() string   { return EventStartProgress }
func (PortChangedEvent) EventName() string     { return EventPortChanged }
func (MountSyncEvent) EventName() string       { return EventMountSync }
func (MachineConfigEvent) EventName() string   { return EventMachineConfig }
func (SnapshotEvent) EventName() string        { return EventSnapshot }
func (IdentityEvent) EventName() string        { return EventIdentity }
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
	// Code is the failure's reason code, as a ServiceError's; empty from
	// a cagod that does not send it.
	Code string `json:"code,omitempty"`
	// Field is the path of the configuration field it is about, if any.
	Field string `json:"field,omitempty"`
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
			b.relay(ctx, c, stream, e)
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
func (b *Backend) relay(ctx context.Context, c cagov1.CagoServiceClient, stream interface {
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
		if pc := ev.GetPortChanged(); pc != nil {
			e.Emit(b.portChanged(ctx, c, machine, pc))
			continue
		}
		if ms := ev.GetMountSync(); ms != nil {
			e.Emit(MountSyncEvent{Machine: machine, Sync: mountSync(ms)})
			continue
		}
		if cc := ev.GetConfigChanged(); cc != nil {
			e.Emit(MachineConfigEvent{Machine: machine, Version: cc.GetVersion()})
			continue
		}
		if sc := ev.GetSnapshotChanged(); sc != nil {
			if change := toChange(sc.GetChange()); change != "" {
				e.Emit(SnapshotEvent{Machine: machine, Snapshot: sc.GetSnapshot(), Change: change})
			}
			continue
		}
		if ic := ev.GetIdentityChanged(); ic != nil {
			if change := toChange(ic.GetChange()); change != "" {
				e.Emit(IdentityEvent{Identity: ic.GetIdentity(), Change: change, Version: ic.GetVersion()})
			}
			continue
		}
		st := ev.GetMachineState()
		if st == nil {
			continue
		}
		out := MachineStateEvent{Machine: machine, State: eventState(st.GetState())}
		if msg := st.GetError(); msg != "" {
			out.Failure = b.failure(st, machine)
			out.Failure.Operation, out.Failure.Stage = ops[machine], stages[machine]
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

// failure describes the failure st reports of machine's operation: by its
// reason code, as the error of the operation itself would be, or, from a
// cagod that does not send one, by its own text.
func (b *Backend) failure(st *cagov1.MachineStateChanged, machine string) *Failure {
	p := b.printer()
	f := &Failure{Code: st.GetReason(), Field: st.GetMetadata()["field"]}
	f.Message = reason.Text(p, f.Code, st.GetMetadata(), st.GetError(), machine)
	if f.Message == "" {
		f.Message = p.T("error.generic", st.GetError())
	}
	return f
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

// toChange is c as the UI names it, "" for one not known here.
func toChange(c cagov1.Change) Change {
	switch c {
	case cagov1.Change_CHANGE_CREATED:
		return ChangeCreated
	case cagov1.Change_CHANGE_MODIFIED:
		return ChangeModified
	case cagov1.Change_CHANGE_DELETED:
		return ChangeDeleted
	case cagov1.Change_CHANGE_RESTORED:
		return ChangeRestored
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

// portChanged translates a change of the Machine's Port Forward, which it
// tells from a rule by the Machine's configuration. A Port Forward changes
// seldom: reading the configuration each time keeps no state here.
func (b *Backend) portChanged(ctx context.Context, c cagov1.CagoServiceClient, machine string, pc *cagov1.PortChanged) PortChangedEvent {
	var rules []domain.PortForward
	if m, err := machineConfig(ctx, c, machine); err == nil {
		rules = m.PortForwards
	}
	pf := b.portForward(rules, pc.GetPort())
	if !pc.GetRemoved() {
		return PortChangedEvent{Machine: machine, Port: pf}
	}
	if pf.Rule {
		return PortChangedEvent{Machine: machine, Port: PortForward{Protocol: pf.Protocol, GuestPort: pf.GuestPort, Rule: true, LAN: ruleLAN(rules, pf.GuestPort)}}
	}
	return PortChangedEvent{Machine: machine, Port: PortForward{Protocol: pf.Protocol, GuestPort: pf.GuestPort}, Removed: true}
}

// ruleLAN reports whether the rule for guest port opens it to the local network.
func ruleLAN(rules []domain.PortForward, guest int) bool {
	i := slices.IndexFunc(rules, func(r domain.PortForward) bool { return int(r.Guest.Number()) == guest })
	return i >= 0 && rules[i].LAN
}
