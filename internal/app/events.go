// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"sync"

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
// one of Progress, Port or Sync is set, its start got that far, one of its
// Port Forwards changed, or the sync of one of its synced Mounts did.
type Event struct {
	Machine string
	// Dropped counts the events dropped just before this one because the
	// subscriber read too slowly.
	Dropped int
	State   MachineState
	// Error is why the operation that led to State failed, if it did.
	Error    string
	Progress *StartProgress
	Port     *PortChange
	Sync     *MountSyncStatus
}

// WatchMachines publishes the changes of the running Machines' Port Forwards
// and synced Mounts until ctx is done.
func (s *Service) WatchMachines(ctx context.Context) error {
	return s.d.Runtime.Watch(ctx, func(name domain.MachineName, c MachineChange) {
		s.events.publish(Event{Machine: name.String(), Port: c.Port, Sync: c.Sync})
	})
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
// publishes the state the Machine was left in, with the error.
func (s *Service) transition(ctx context.Context, name domain.MachineName, from, to MachineState, op func() error) error {
	s.publish(name, from, nil)
	if err := op(); err != nil {
		s.publish(name, s.state(ctx, name), err)
		return err
	}
	s.publish(name, to, nil)
	return nil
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

func (s *Service) publish(name domain.MachineName, state MachineState, err error) {
	ev := Event{Machine: name.String(), State: state}
	if err != nil {
		ev.Error = err.Error()
	}
	s.events.publish(ev)
}
