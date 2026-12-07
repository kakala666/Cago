// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"reflect"
	"testing"

	"gotest.tools/v3/assert"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/app"
)

// TestToEvent_EveryKindHasItsOwn guards against a new kind of app.Event
// left out of toEvent, which would send it as a Machine state.
func TestToEvent_EveryKindHasItsOwn(t *testing.T) {
	t.Parallel()
	typ := reflect.TypeFor[app.Event]()
	kinds := 0
	for i := range typ.NumField() {
		f := typ.Field(i)
		if f.Type.Kind() != reflect.Pointer {
			continue
		}
		kinds++
		var ev app.Event
		reflect.ValueOf(&ev).Elem().Field(i).Set(reflect.New(f.Type.Elem()))
		resp := toEvent(ev)
		assert.Assert(t, resp != nil, "%s is not sent", f.Name)
		_, isState := resp.GetEvent().(*cagov1.WatchEventsResponse_MachineState)
		assert.Assert(t, !isState && resp.GetEvent() != nil, "%s is sent as %T", f.Name, resp.GetEvent())
	}
	assert.Assert(t, kinds >= 6)

	assert.Assert(t, toEvent(app.Event{Machine: "work"}) == nil, "an event of no kind known is not sent")
	state := toEvent(app.Event{Machine: "work", State: app.MachineRunning})
	assert.Equal(t, state.GetMachineState().GetState(), cagov1.MachineState_MACHINE_STATE_RUNNING)
}
