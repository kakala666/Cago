// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"sync"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
)

// watching runs op while showing the named Machine's state changes, until it
// reaches done. Without events (an older cagod) it just runs op. Once op
// fails, nothing more is shown, so the output stops at the failed step.
func (c *cmdCtx) watching(client cagov1.CagoServiceClient, name string, done cagov1.MachineState, op func() error) error {
	ctx, cancel := context.WithCancel(c.ctx)
	defer cancel()
	stream, err := client.WatchEvents(ctx, &cagov1.WatchEventsRequest{Machine: name})
	if err != nil {
		return op()
	}
	// Once the headers arrive, every event op causes will be streamed.
	if md, err := stream.Header(); err != nil || md == nil {
		return op()
	}

	var mu sync.Mutex
	quiet := false
	shown := make(chan struct{})
	go func() {
		defer close(shown)
		for {
			ev, err := stream.Recv()
			if err != nil {
				return
			}
			st := ev.GetMachineState()
			if st == nil {
				continue
			}
			mu.Lock()
			if !quiet {
				c.say("event.machine-state", ev.GetMachine(), c.state(st.GetState()))
			}
			mu.Unlock()
			if st.GetState() == done {
				return
			}
		}
	}()

	if err := op(); err != nil {
		mu.Lock()
		quiet = true
		mu.Unlock()
		cancel()
		<-shown
		return err
	}
	<-shown
	return nil
}

func (c *cmdCtx) state(s cagov1.MachineState) string {
	switch s {
	case cagov1.MachineState_MACHINE_STATE_CREATED:
		return c.p.T("state.created")
	case cagov1.MachineState_MACHINE_STATE_STARTING:
		return c.p.T("state.starting")
	case cagov1.MachineState_MACHINE_STATE_RUNNING:
		return c.p.T("status.running")
	case cagov1.MachineState_MACHINE_STATE_STOPPING:
		return c.p.T("state.stopping")
	case cagov1.MachineState_MACHINE_STATE_STOPPED:
		return c.p.T("status.stopped")
	case cagov1.MachineState_MACHINE_STATE_DELETED:
		return c.p.T("state.deleted")
	case cagov1.MachineState_MACHINE_STATE_BROKEN:
		return c.p.T("status.broken")
	default:
		return c.p.T("status.unknown")
	}
}
