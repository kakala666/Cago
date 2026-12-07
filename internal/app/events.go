// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/kakala666/cago/internal/domain"
)

// MachineState is a step in a Machine's life, as published in Events.
type MachineState string

// Machine states.
const (
	MachineCreated  MachineState = "created"
	MachineStarting MachineState = "starting"
	MachineRunning  MachineState = "running"
	MachineStopping MachineState = "stopping"
	MachineStopped  MachineState = "stopped"
	MachineDeleted  MachineState = "deleted"
	MachineBroken   MachineState = "broken"
)

// Event is something that happened to a Machine: it reached State, or, when
// one of Progress, Port, Sync, Config or Snapshot is set, its start got that
// far, one of its Port Forwards changed, the sync of one of its synced Mounts
// did, its configuration did, or one of its Snapshots did. An event with
// Identity set is about that Identity, and Machine is empty: it does not
// reach the subscribers to one Machine.
type Event struct {
	Machine string
	// Dropped counts the events dropped just before this one because the
	// subscriber read too slowly.
	Dropped int
	State   MachineState
	// Error is why the operation that led to State failed, if it did, and
	// Cause the error itself, which the API describes with a reason code.
	Error    string
	Cause    error
	Progress *StartProgress
	Port     *PortChange
	Sync     *MountSyncStatus
	Config   *ConfigChange
	Snapshot *SnapshotChange
	Identity *IdentityChange
}

// Change is what happened to a configuration or a Snapshot.
type Change string

// The changes.
const (
	ChangeCreated  Change = "created"
	ChangeModified Change = "modified"
	ChangeDeleted  Change = "deleted"
	ChangeRestored Change = "restored" // a Snapshot the Machine was rolled back to
)

// ConfigChange says a Machine's configuration was saved, now at Version.
// Its creation and deletion are State events.
type ConfigChange struct {
	Version string
}

// SnapshotChange says a Snapshot of the Machine was created, restored or
// deleted.
type SnapshotChange struct {
	Name   string
	Change Change
}

// IdentityChange says an Identity was created, modified or deleted. Version
// is the version it is at now, "" once deleted.
type IdentityChange struct {
	Name    string
	Change  Change
	Version string
}

// WatchMachines publishes the changes of the running Machines' Port Forwards
// and synced Mounts until ctx is done. While only a Mount's progress changes
// (a sync copying many files), its sync is published once per syncPace.
func (s *Service) WatchMachines(ctx context.Context) error {
	pacer := &syncPacer{publish: s.events.publish, mounts: map[mountKey]*pacedMount{}}
	defer pacer.stop()
	return s.d.Runtime.Watch(ctx, func(name domain.MachineName, c MachineChange) {
		ev := Event{Machine: name.String(), Port: c.Port, Sync: c.Sync}
		if c.Sync != nil {
			pacer.change(ev)
			return
		}
		s.events.publish(ev)
	})
}

// syncPace is how often the sync of one Mount is published while only its
// progress changes.
const syncPace = time.Second

// syncPacer publishes the sync events of each Mount at once, except those
// that only move its progress on: of these, only the latest is published,
// syncPace after the one before.
type syncPacer struct {
	publish func(Event)

	mu      sync.Mutex
	mounts  map[mountKey]*pacedMount
	stopped bool
}

type mountKey struct{ machine, target string }

type pacedMount struct {
	last    MountSyncStatus // as last published
	at      time.Time       // when
	pending *Event          // progress waiting for its turn
	timer   *time.Timer     // publishes pending
}

func (p *syncPacer) change(ev Event) {
	p.mu.Lock()
	defer p.mu.Unlock()
	k := mountKey{ev.Machine, ev.Sync.Target}
	m := p.mounts[k]
	if m == nil {
		m = &pacedMount{}
		p.mounts[k] = m
	} else if wait := syncPace - time.Since(m.at); wait > 0 && progressOnly(m.last, *ev.Sync) {
		m.pending = &ev
		if m.timer == nil {
			m.timer = time.AfterFunc(wait, func() { p.flush(k) })
		}
		return
	}
	if m.timer != nil {
		m.timer.Stop()
		m.timer = nil
	}
	m.pending = nil
	p.send(m, ev)
}

// flush publishes the Mount's pending progress.
func (p *syncPacer) flush(k mountKey) {
	p.mu.Lock()
	defer p.mu.Unlock()
	m := p.mounts[k]
	m.timer = nil
	if p.stopped || m.pending == nil {
		return
	}
	ev := *m.pending
	m.pending = nil
	p.send(m, ev)
}

func (p *syncPacer) send(m *pacedMount, ev Event) {
	m.last, m.at = *ev.Sync, time.Now()
	p.publish(ev)
}

// stop drops the pending progress.
func (p *syncPacer) stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stopped = true
	for _, m := range p.mounts {
		if m.timer != nil {
			m.timer.Stop()
		}
	}
}

// progressOnly reports whether b differs from a in its progress alone.
func progressOnly(a, b MountSyncStatus) bool {
	a.Progress = b.Progress
	return a.Target == b.Target && a.State == b.State && a.Error == b.Error &&
		slices.Equal(a.Conflicts, b.Conflicts) && slices.Equal(a.Problems, b.Problems)
}

// subscriptionBuffer is how many events a subscriber may fall behind before
// the oldest are dropped.
const subscriptionBuffer = 64

// Subscription receives Events until it is closed. Publishing never waits for
// a subscriber: one that falls too far behind loses the oldest events, and
// the next it reads says how many.
type Subscription struct {
	events  *events
	machine string // empty: every Machine
	wake    chan struct{}

	mu    sync.Mutex
	queue []Event
}

// Next returns the next Event, waiting for one until ctx is done. Events
// already waiting are returned even then.
func (s *Subscription) Next(ctx context.Context) (Event, error) {
	for {
		s.mu.Lock()
		if len(s.queue) > 0 {
			ev := s.queue[0]
			s.queue = s.queue[1:]
			s.mu.Unlock()
			return ev, nil
		}
		s.mu.Unlock()
		select {
		case <-s.wake:
		case <-ctx.Done():
			return Event{}, ctx.Err()
		}
	}
}

// Close ends the Subscription; it receives no further Events.
func (s *Subscription) Close() {
	s.events.mu.Lock()
	defer s.events.mu.Unlock()
	delete(s.events.subs, s)
}

func (s *Subscription) deliver(ev Event) {
	if s.machine != "" && s.machine != ev.Machine {
		return
	}
	s.mu.Lock()
	s.queue = append(s.queue, ev)
	if len(s.queue) > subscriptionBuffer {
		// Drop the oldest; the next one carries the count, since the
		// dropped events came right before it.
		s.queue[1].Dropped += 1 + s.queue[0].Dropped
		s.queue = s.queue[1:]
	}
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// events fans Events out to the Subscriptions.
type events struct {
	mu   sync.Mutex
	subs map[*Subscription]struct{}
}

func (e *events) publish(ev Event) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for s := range e.subs {
		s.deliver(ev)
	}
}

// Subscribe returns a Subscription to the Events of the named Machine, or of
// every Machine if name is empty. Close it when done.
func (s *Service) Subscribe(name string) (*Subscription, error) {
	var machine string
	if name != "" {
		n, err := domain.ParseMachineName(name)
		if err != nil {
			return nil, err
		}
		machine = n.String()
	}
	sub := &Subscription{events: &s.events, machine: machine, wake: make(chan struct{}, 1)}
	s.events.mu.Lock()
	defer s.events.mu.Unlock()
	s.events.subs[sub] = struct{}{}
	return sub, nil
}

// transition publishes from, runs op and publishes to; if op fails, it
// publishes the state the Machine was left in, with the error. From just
// before from is published until op has returned (or panicked), ListMachines
// reports the Machine as doing, not as the Runtime sees it; so a subscriber
// that reads the list again on an event never sees the Runtime's view of a
// VM half up or half down.
func (s *Service) transition(ctx context.Context, name domain.MachineName, doing Status, from, to MachineState, op func() error) error {
	err := func() error {
		defer s.busy.begin(name, doing)()
		s.publish(name, from, nil)
		return op()
	}()
	if err != nil {
		s.publish(name, s.state(ctx, name), err)
		return err
	}
	s.publish(name, to, nil)
	return nil
}

// status is the Machine's status: starting or stopping while a start or
// stop is in progress, otherwise the Runtime's.
func (s *Service) status(ctx context.Context, name domain.MachineName) (Status, error) {
	if status, ok := s.busy.doing(name); ok {
		return status, nil
	}
	return s.d.Runtime.Status(ctx, name)
}

// state is the Machine's state as the Runtime sees it.
func (s *Service) state(ctx context.Context, name domain.MachineName) MachineState {
	status, err := s.d.Runtime.Status(ctx, name)
	switch {
	case err != nil:
		return MachineBroken
	case status == StatusRunning:
		return MachineRunning
	case status == StatusStopped:
		return MachineStopped
	case status == StatusNotCreated:
		return MachineCreated
	default:
		return MachineBroken
	}
}

// busy tracks the starts and stops in progress. One Machine may have
// several at once: the Runtime runs them one after the other, and the
// Machine is reported as doing the first begun until it ends.
type busy struct {
	mu  sync.Mutex
	ops map[domain.MachineName][]*Status
}

// begin records that the Machine is doing st and returns what ends it.
func (b *busy) begin(name domain.MachineName, st Status) (end func()) {
	op := &st
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.ops == nil {
		b.ops = map[domain.MachineName][]*Status{}
	}
	b.ops[name] = append(b.ops[name], op)
	return func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		ops := slices.DeleteFunc(b.ops[name], func(o *Status) bool { return o == op })
		if len(ops) == 0 {
			delete(b.ops, name)
			return
		}
		b.ops[name] = ops
	}
}

// doing is what the Machine is doing, if a start or stop is in progress.
func (b *busy) doing(name domain.MachineName) (Status, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if ops := b.ops[name]; len(ops) > 0 {
		return *ops[0], true
	}
	return "", false
}

func (s *Service) publish(name domain.MachineName, state MachineState, err error) {
	ev := Event{Machine: name.String(), State: state}
	if err != nil {
		ev.Error, ev.Cause = err.Error(), err
	}
	s.events.publish(ev)
}
