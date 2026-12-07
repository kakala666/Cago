// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/kakala666/cago/internal/ui"
)

// Each of internal/ui's events, registered so that the generated bindings
// give the frontend its type (ui/bindings/events). internal/ui's
// TestEventsRegistered checks that none is missing.
func init() {
	application.RegisterEvent[ui.MachineStateEvent](ui.EventMachineState)
	application.RegisterEvent[ui.StartProgressEvent](ui.EventStartProgress)
	application.RegisterEvent[ui.PortChangedEvent](ui.EventPortChanged)
	application.RegisterEvent[ui.MountSyncEvent](ui.EventMountSync)
	application.RegisterEvent[ui.MachineConfigEvent](ui.EventMachineConfig)
	application.RegisterEvent[ui.SnapshotEvent](ui.EventSnapshot)
	application.RegisterEvent[ui.IdentityEvent](ui.EventIdentity)
	application.RegisterEvent[ui.CagodConnectionEvent](ui.EventCagodConnection)
	application.RegisterEvent[ui.ReloadEvent](ui.EventReload)
}

// emitter emits internal/ui's events through Wails.
type emitter struct {
	events *application.EventManager // set once the app exists, before it runs
}

func (e *emitter) Emit(ev ui.Event) {
	e.events.Emit(ev.EventName(), ev)
}
