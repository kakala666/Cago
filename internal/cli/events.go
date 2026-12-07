// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"fmt"
	"io"
	"sync"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
)

// failureGrace is how long a failed operation waits for cagod's report of
// where the Machine was left, which follows the progress so far: the output
// then stops at the step that failed.
const failureGrace = 2 * time.Second

// successGrace is how long a successful operation waits for the event of
// done, which cagod sent before answering. The event may still be lost: cagod
// drops a slow caller's oldest events, and may stop sending altogether.
const successGrace = 2 * time.Second

// watching runs op while showing the named Machine's state changes and start
// progress, until it reaches done. Without events (an older cagod) it just
// runs op. Once op fails, nothing more is shown but the step that failed.
// Once op succeeds, its result stands: the command does not wait for done
// beyond successGrace, nor at all once events were dropped.
func (c *cmdCtx) watching(client cagov1.CagoServiceClient, name string, done cagov1.MachineState, op func() error) error {
	return c.watchingOn(c.env.Stdout, c.env.StdoutTerminal, client, name, done, op)
}

// watchingOn is watching that shows the events on out, a terminal if tty.
func (c *cmdCtx) watchingOn(out io.Writer, tty bool, client cagov1.CagoServiceClient, name string, done cagov1.MachineState, op func() error) error {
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

	v := &eventView{c: c, machine: name, out: out, tty: tty}
	shown := make(chan struct{})
	dropped := make(chan struct{}) // closed once events were dropped
	go func() {
		defer close(shown)
		lost := false
		for {
			ev, err := stream.Recv()
			if err != nil {
				return
			}
			// The event is shown before the drop is reported: once it is,
			// the view may stop and the event would be lost.
			more := v.show(ev, done)
			if ev.GetDropped() > 0 && !lost {
				lost = true
				close(dropped)
			}
			if !more {
				return
			}
		}
	}()

	if err := op(); err != nil {
		// A failure of the operation itself (an internal error) comes after
		// the events of its progress; one that kept it from starting has none.
		if status.Code(err) == codes.Internal {
			select {
			case <-shown:
			case <-time.After(failureGrace):
			}
		}
		v.fail()
		cancel()
		<-shown
		return err
	}
	select {
	case <-shown:
	case <-dropped:
	case <-time.After(successGrace):
	}
	v.stop()
	cancel()
	<-shown
	return nil
}

// eventView shows a Machine's events as they arrive. On a terminal a start's
// progress is drawn in place; elsewhere only each new step is printed.
type eventView struct {
	c       *cmdCtx
	machine string
	out     io.Writer
	tty     bool // out is a terminal

	mu      sync.Mutex
	stopped bool
	stage   cagov1.StartStage // the step shown last
	open    bool              // the last line is drawn in place, not yet ended
}

// show shows ev and reports whether to go on: not after done, nor after a
// report of a failure, nor once stopped.
func (v *eventView) show(ev *cagov1.WatchEventsResponse, done cagov1.MachineState) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.stopped {
		return false
	}
	if p := ev.GetStartProgress(); p != nil {
		v.progress(p)
		return true
	}
	st := ev.GetMachineState()
	if st == nil {
		return true
	}
	if st.GetError() != "" {
		return false // the operation reports the failure itself
	}
	v.endLine()
	v.say("event.machine-state", ev.GetMachine(), v.c.state(st.GetState()))
	return st.GetState() != done
}

func (v *eventView) progress(p *cagov1.StartProgress) {
	stage := v.c.stage(p.GetStage())
	if stage == "" {
		return
	}
	changed := p.GetStage() != v.stage
	v.stage = p.GetStage()
	if !v.tty {
		if changed {
			v.say("event.machine-state", v.machine, stage)
		}
		return
	}
	if changed {
		v.endLine()
	}
	text := v.c.p.T("event.machine-state", v.machine, stage)
	if count := v.c.count(p); count != "" {
		text += " " + count
	}
	_, _ = io.WriteString(v.out, "\r\x1b[K"+text)
	v.open = true
}

func (v *eventView) endLine() {
	if v.open {
		_, _ = io.WriteString(v.out, "\n")
		v.open = false
	}
}

func (v *eventView) say(key string, a ...any) {
	v.c.printf(v.out, "%s\n", v.c.p.T(key, a...))
}

// stop stops showing events.
func (v *eventView) stop() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.stopped = true
	v.endLine()
}

// fail stops showing events and names the step that failed, if any.
func (v *eventView) fail() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.stopped = true
	v.endLine()
	if stage := v.c.stage(v.stage); stage != "" {
		v.say("event.stage-failed", v.machine, stage)
	}
}

func (c *cmdCtx) stage(s cagov1.StartStage) string {
	switch s {
	case cagov1.StartStage_START_STAGE_DOWNLOADING_IMAGE:
		return c.p.T("stage.downloading")
	case cagov1.StartStage_START_STAGE_BOOTING:
		return c.p.T("stage.booting")
	case cagov1.StartStage_START_STAGE_PROVISIONING:
		return c.p.T("stage.provisioning")
	case cagov1.StartStage_START_STAGE_SYNCING:
		return c.p.T("stage.syncing")
	default:
		return ""
	}
}

// count renders a step's count, if it has one: bytes while downloading,
// files while syncing.
func (c *cmdCtx) count(p *cagov1.StartProgress) string {
	done, total := p.GetDone(), p.GetTotal()
	switch {
	case p.GetStage() == cagov1.StartStage_START_STAGE_DOWNLOADING_IMAGE && total > 0:
		return c.p.T("progress.bytes", sizeText(done), sizeText(total), done*100/total)
	case p.GetStage() == cagov1.StartStage_START_STAGE_DOWNLOADING_IMAGE && done > 0:
		return sizeText(done)
	case p.GetStage() == cagov1.StartStage_START_STAGE_SYNCING && total > 0:
		return c.p.T("progress.files", done, total)
	default:
		return ""
	}
}

// sizeText renders n in binary units, e.g. "150.0 MiB".
func sizeText(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	v := float64(n) / 1024
	for _, unit := range []string{"KiB", "MiB", "GiB"} {
		if v < 1024 {
			return fmt.Sprintf("%.1f %s", v, unit)
		}
		v /= 1024
	}
	return fmt.Sprintf("%.1f TiB", v)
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
