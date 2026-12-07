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
// was, if that is still on a screen. It saves both in prefs when it closes.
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
	if place := ui.PlaceWindow(saved, least, nil); place != nil {
		opts.Width, opts.Height = place.Width, place.Height
	}
	win := app.Window.NewWithOptions(opts)

	if saved != nil && saved.Position != nil {
		var once sync.Once
		// Every load of the page tells; only the first matters.
		win.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
			once.Do(func() {
				place := ui.PlaceWindow(saved, least, screens(app))
				if place.Position != nil {
					win.SetPosition(place.Position.X, place.Position.Y)
				}
			})
		})
	}

	// Before the window goes, while its bounds can be read.
	win.RegisterHook(events.Common.WindowClosing, func(*application.WindowEvent) {
		// Maximised, minimised or full screen, its bounds are not the ones
		// to open it with: the last saved are kept.
		if win.IsMaximised() || win.IsMinimised() || win.IsFullscreen() {
			return
		}
		b := win.Bounds()
		if b.Width <= 0 || b.Height <= 0 {
			return
		}
		w := ui.WindowBounds{Width: b.Width, Height: b.Height}
		if positionKnown {
			w.Position = &ui.Point{X: b.X, Y: b.Y}
		}
		// Nothing to tell the user as the UI closes: the next one opens
		// at the default size and position.
		_ = prefs.SetWindow(w)
	})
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
