// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui

import "strings"

// Rect is an area of the screens, in device-independent pixels.
type Rect struct {
	X, Y, Width, Height int
}

// How much of the window must be on a screen for it to open where it was:
// its title bar, which it is moved by, across at least this width.
const (
	titleBarHeight = 32
	visibleWidth   = 100
)

// PlaceWindow returns the bounds to open the UI's window with, from those
// saved when it last closed: their size, at least least, and their position
// if the window's title bar is on one of the screens now there (their work
// areas), nil otherwise, as when the screen it was on was unplugged, to open
// it at the default position. Nothing saved, it returns nil.
func PlaceWindow(saved *WindowBounds, least WindowBounds, screens []Rect) *WindowBounds {
	if saved == nil {
		return nil
	}
	out := WindowBounds{Width: max(saved.Width, least.Width), Height: max(saved.Height, least.Height)}
	if p := saved.Position; p != nil {
		bar := Rect{X: p.X, Y: p.Y, Width: out.Width, Height: titleBarHeight}
		for _, s := range screens {
			w, h := overlap(bar, s)
			if w >= visibleWidth && h >= titleBarHeight {
				out.Position = &Point{X: p.X, Y: p.Y}
				break
			}
		}
	}
	return &out
}

// overlap returns the width and height of where a and b overlap.
func overlap(a, b Rect) (width, height int) {
	width = min(a.X+a.Width, b.X+b.Width) - max(a.X, b.X)
	height = min(a.Y+a.Height, b.Y+b.Height) - max(a.Y, b.Y)
	return max(width, 0), max(height, 0)
}

// WindowPositionKnown reports whether the UI can read and set its window's
// position on goos, with getenv the environment: not on Wayland, where no
// program can, and where Wails reads it as 0, 0 without telling. GTK uses
// the backend GDK_BACKEND names first, otherwise Wayland when there is a
// Wayland session.
func WindowPositionKnown(goos string, getenv func(string) string) bool {
	if goos != "linux" {
		return true
	}
	if b := getenv("GDK_BACKEND"); b != "" {
		first, _, _ := strings.Cut(b, ",")
		switch strings.TrimSpace(first) {
		case "x11":
			return true
		case "wayland":
			return false
		}
	}
	return getenv("WAYLAND_DISPLAY") == "" && getenv("XDG_SESSION_TYPE") != "wayland"
}
