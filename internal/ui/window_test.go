// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui_test

import (
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/ui"
)

func TestPlaceWindow(t *testing.T) {
	t.Parallel()
	least := ui.WindowBounds{Width: 960, Height: 600}
	// A laptop's screen, and an external one to its left, a little higher.
	laptop := ui.Rect{X: 0, Y: 0, Width: 1920, Height: 1040}
	external := ui.Rect{X: -2560, Y: -200, Width: 2560, Height: 1400}
	at := func(x, y int) *ui.Point { return &ui.Point{X: x, Y: y} }
	for _, tc := range []struct {
		name    string
		saved   *ui.WindowBounds
		screens []ui.Rect
		want    *ui.WindowBounds
	}{
		{"never saved", nil, []ui.Rect{laptop}, nil},
		{
			"where it was",
			&ui.WindowBounds{Width: 1400, Height: 900, Position: at(100, 50)},
			[]ui.Rect{laptop},
			&ui.WindowBounds{Width: 1400, Height: 900, Position: at(100, 50)},
		},
		{
			"on the other screen",
			&ui.WindowBounds{Width: 1400, Height: 900, Position: at(-2000, -100)},
			[]ui.Rect{laptop, external},
			&ui.WindowBounds{Width: 1400, Height: 900, Position: at(-2000, -100)},
		},
		{
			"that screen is gone: the size, at the default position",
			&ui.WindowBounds{Width: 1400, Height: 900, Position: at(-2000, -100)},
			[]ui.Rect{laptop},
			&ui.WindowBounds{Width: 1400, Height: 900},
		},
		{
			"its title bar off the screen",
			&ui.WindowBounds{Width: 1400, Height: 900, Position: at(100, 1030)},
			[]ui.Rect{laptop},
			&ui.WindowBounds{Width: 1400, Height: 900},
		},
		{
			"hardly anything of it on the screen",
			&ui.WindowBounds{Width: 1400, Height: 900, Position: at(1900, 50)},
			[]ui.Rect{laptop},
			&ui.WindowBounds{Width: 1400, Height: 900},
		},
		{
			"partly off the screen, its title bar on it",
			&ui.WindowBounds{Width: 1400, Height: 900, Position: at(1000, 600)},
			[]ui.Rect{laptop},
			&ui.WindowBounds{Width: 1400, Height: 900, Position: at(1000, 600)},
		},
		{
			// Screens not known yet: no position can be trusted.
			"no screens",
			&ui.WindowBounds{Width: 1400, Height: 900, Position: at(100, 50)},
			nil,
			&ui.WindowBounds{Width: 1400, Height: 900},
		},
		{
			"Wayland: the size alone",
			&ui.WindowBounds{Width: 1400, Height: 900},
			[]ui.Rect{laptop},
			&ui.WindowBounds{Width: 1400, Height: 900},
		},
		{
			"maximised: to open maximised, over its normal bounds",
			&ui.WindowBounds{Width: 1400, Height: 900, Position: at(100, 50), Maximised: true},
			[]ui.Rect{laptop},
			&ui.WindowBounds{Width: 1400, Height: 900, Position: at(100, 50), Maximised: true},
		},
		{
			"maximised on a screen that is gone: maximised at the default position",
			&ui.WindowBounds{Width: 1400, Height: 900, Position: at(-2000, -100), Maximised: true},
			[]ui.Rect{laptop},
			&ui.WindowBounds{Width: 1400, Height: 900, Maximised: true},
		},
		{
			"never smaller than the least size",
			&ui.WindowBounds{Width: 400, Height: 300, Position: at(100, 50)},
			[]ui.Rect{laptop},
			&ui.WindowBounds{Width: 960, Height: 600, Position: at(100, 50)},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.DeepEqual(t, ui.PlaceWindow(tc.saved, least, tc.screens), tc.want)
		})
	}
}

func TestWindowMemory(t *testing.T) {
	t.Parallel()
	at := func(x, y int) *ui.Point { return &ui.Point{X: x, Y: y} }
	opened := ui.WindowBounds{Width: 1200, Height: 800, Position: at(100, 50)}
	normal := func(x, y, w, h int) ui.WindowState {
		return ui.WindowState{Bounds: ui.Rect{X: x, Y: y, Width: w, Height: h}}
	}
	maximised := ui.WindowState{Bounds: ui.Rect{X: -8, Y: -8, Width: 1936, Height: 1056}, Maximised: true}
	for _, tc := range []struct {
		name          string
		positionKnown bool
		seen          []ui.WindowState
		closing       ui.WindowState
		want          *ui.WindowBounds
	}{
		{
			"closed as it is", true, nil, normal(300, 200, 1400, 900),
			&ui.WindowBounds{Width: 1400, Height: 900, Position: at(300, 200)},
		},
		{
			"Wayland: the size alone", false, nil, normal(0, 0, 1400, 900),
			&ui.WindowBounds{Width: 1400, Height: 900},
		},
		{
			"closed maximised: the bounds it opened with, to go back to", true, nil, maximised,
			&ui.WindowBounds{Width: 1200, Height: 800, Position: at(100, 50), Maximised: true},
		},
		{
			"moved and resized, then maximised: the bounds it last had", true,
			[]ui.WindowState{normal(300, 200, 1400, 900), maximised},
			maximised,
			&ui.WindowBounds{Width: 1400, Height: 900, Position: at(300, 200), Maximised: true},
		},
		{
			"Wayland, maximised: the size it last had", false,
			[]ui.WindowState{normal(0, 0, 1400, 900), maximised},
			maximised,
			&ui.WindowBounds{Width: 1400, Height: 900, Maximised: true},
		},
		{
			"maximised, then back to normal", true,
			[]ui.WindowState{maximised, normal(100, 50, 1200, 800)},
			normal(100, 50, 1200, 800),
			&ui.WindowBounds{Width: 1200, Height: 800, Position: at(100, 50)},
		},
		{
			"minimised: nothing to save, the saved bounds stay", true, nil,
			ui.WindowState{Bounds: ui.Rect{X: -32000, Y: -32000, Width: 160, Height: 28}, Minimised: true},
			nil,
		},
		{
			"full screen: nothing to save", true, nil,
			ui.WindowState{Bounds: ui.Rect{Width: 1920, Height: 1080}, Fullscreen: true},
			nil,
		},
		{"no size: nothing to save", true, nil, normal(0, 0, 0, 0), nil},
		{
			"a minimised or empty window is not its normal bounds", true,
			[]ui.WindowState{{Bounds: ui.Rect{X: -32000, Y: -32000, Width: 160, Height: 28}, Minimised: true}, normal(0, 0, 0, 0)},
			maximised,
			&ui.WindowBounds{Width: 1200, Height: 800, Position: at(100, 50), Maximised: true},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m := ui.NewWindowMemory(opened, tc.positionKnown)
			for _, s := range tc.seen {
				m.Observe(s)
			}
			assert.DeepEqual(t, m.Closing(tc.closing), tc.want)
		})
	}
}

func TestWindowPositionKnown(t *testing.T) {
	t.Parallel()
	env := func(kv ...string) func(string) string {
		return func(k string) string {
			for i := 0; i < len(kv); i += 2 {
				if kv[i] == k {
					return kv[i+1]
				}
			}
			return ""
		}
	}
	for _, tc := range []struct {
		name string
		goos string
		env  func(string) string
		want bool
	}{
		{"Windows", "windows", env("WAYLAND_DISPLAY", "wayland-0"), true},
		{"X11", "linux", env("DISPLAY", ":0", "XDG_SESSION_TYPE", "x11"), true},
		{"Wayland", "linux", env("WAYLAND_DISPLAY", "wayland-0", "DISPLAY", ":0"), false},
		{"Wayland session", "linux", env("XDG_SESSION_TYPE", "wayland", "DISPLAY", ":0"), false},
		// GDK_BACKEND decides which GTK uses, as XWayland does on a Wayland session.
		{"XWayland", "linux", env("WAYLAND_DISPLAY", "wayland-0", "GDK_BACKEND", "x11"), true},
		{"X11 first", "linux", env("WAYLAND_DISPLAY", "wayland-0", "GDK_BACKEND", "x11,wayland"), true},
		{"Wayland asked for", "linux", env("DISPLAY", ":0", "GDK_BACKEND", "wayland"), false},
		{"any backend", "linux", env("WAYLAND_DISPLAY", "wayland-0", "GDK_BACKEND", "*"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, ui.WindowPositionKnown(tc.goos, tc.env), tc.want)
		})
	}
}
