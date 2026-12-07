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
