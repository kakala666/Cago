// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"runtime"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/kakala666/cago/internal/ui"
)

// openWindow opens the UI's window with opts, as large as it was when it
// last closed and, where the program can know it (not on Wayland), where it
// was, if that is still on a screen; maximised if it was. It saves them in
// prefs when it closes: maximised, the normal bounds it last had, to go back
// to.
func openWindow(app *application.App, prefs *ui.UIPrefsFile, opts application.WebviewWindowOptions) {
	positionKnown := ui.WindowPositionKnown(runtime.GOOS, os.Getenv)
	least := ui.WindowBounds{Width: opts.MinWidth, Height: opts.MinHeight}
	saved := prefs.Window()
	if saved != nil && !positionKnown {
		saved.Position = nil
	}
	// The screens are known only once the app runs: the window opens at the
	// default position with its size, and moves where it was as soon as its
	// page is up.
	opened := ui.WindowBounds{Width: opts.Width, Height: opts.Height}
	if place := ui.PlaceWindow(saved, least, nil); place != nil {
		opts.Width, opts.Height = place.Width, place.Height
		opened = ui.WindowBounds{Width: place.Width, Height: place.Height, Position: saved.Position}
	}
	maximised := saved != nil && saved.Maximised
	moves := saved != nil && saved.Position != nil
	// Nowhere to move it first: it opens maximised. Otherwise it maximises
	// once moved, on the screen it was on: a maximised window moved is no
	// longer laid over its screen.
	if maximised && !moves {
		opts.StartState = application.WindowStateMaximised
	}
	win := app.Window.NewWithOptions(opts)
	memory := ui.NewWindowMemory(opened, positionKnown)

	var once sync.Once
	// Every load of the page tells; only the first matters.
	win.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		once.Do(func() {
			if moves {
				place := ui.PlaceWindow(saved, least, screens(app))
				if place.Position != nil {
					win.SetPosition(place.Position.X, place.Position.Y)
				}
			}
			// Where it is now, at the default position if it could not
			// move where it was.
			memory.Observe(windowState(win))
			if moves && maximised {
				win.Maximise()
			}
		})
	})
	// Its normal bounds as the user changes them, to go back to when it
	// closes maximised.
	for _, ev := range []events.WindowEventType{events.Common.WindowDidMove, events.Common.WindowDidResize} {
		win.OnWindowEvent(ev, func(*application.WindowEvent) { memory.Observe(windowState(win)) })
	}

	// Before the window goes, while its bounds can be read.
	win.RegisterHook(events.Common.WindowClosing, func(*application.WindowEvent) {
		if w := memory.Closing(windowState(win)); w != nil {
			// Nothing to tell the user as the UI closes: the next one opens
			// at the default size and position.
			_ = prefs.SetWindow(*w)
		}
	})
}

// windowState returns how win is now.
func windowState(win *application.WebviewWindow) ui.WindowState {
	b := win.Bounds()
	return ui.WindowState{
		Bounds:     ui.Rect{X: b.X, Y: b.Y, Width: b.Width, Height: b.Height},
		Maximised:  win.IsMaximised(),
		Minimised:  win.IsMinimised(),
		Fullscreen: win.IsFullscreen(),
	}
}

// screens returns the work areas of the screens, in device-independent
// pixels, as window positions are.
func screens(app *application.App) []ui.Rect {
	var out []ui.Rect
	for _, s := range app.Screen.GetAll() {
		a := s.WorkArea
		out = append(out, ui.Rect{X: a.X, Y: a.Y, Width: a.Width, Height: a.Height})
	}
	return out
}
