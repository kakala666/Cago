// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"strings"
	"sync"
)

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
// it at the default position; and maximised if it was. Nothing saved, it
// returns nil.
func PlaceWindow(saved *WindowBounds, least WindowBounds, screens []Rect) *WindowBounds {
	if saved == nil {
		return nil
	}
	out := WindowBounds{
		Width:     max(saved.Width, least.Width),
		Height:    max(saved.Height, least.Height),
		Maximised: saved.Maximised,
	}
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

// WindowState is how the window is at a moment: its bounds and whether it
// is maximised, minimised or full screen.
type WindowState struct {
	Bounds                           Rect
	Maximised, Minimised, Fullscreen bool
}

// normal reports whether the window is at its normal bounds, which are the
// ones to save.
func (s WindowState) normal() bool {
	return !s.Maximised && !s.Minimised && !s.Fullscreen && s.Bounds.Width > 0 && s.Bounds.Height > 0
}

// WindowMemory follows the window's normal bounds while it is open, to save
// them when it closes, also maximised, over the bounds it is to go back to.
// It is safe for concurrent use.
type WindowMemory struct {
	positionKnown bool
	mu            sync.Mutex
	normal        WindowBounds
}

// NewWindowMemory returns the memory of a window opened at the normal bounds
// opened; where its position is not known (positionKnown false, on
// Wayland), it keeps the size alone.
func NewWindowMemory(opened WindowBounds, positionKnown bool) *WindowMemory {
	m := &WindowMemory{positionKnown: positionKnown, normal: opened}
	m.normal.Maximised = false
	if !positionKnown {
		m.normal.Position = nil
	}
	return m
}

// Observe takes the window's state after it moved or changed size; only its
// normal bounds count.
func (m *WindowMemory) Observe(s WindowState) {
	if !s.normal() {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.normal = m.bounds(s.Bounds)
}

// Closing returns what to save of the window as it closes in state s: its
// bounds; maximised, the normal bounds it last had, and that it was
// maximised. Minimised, full screen or with no size, its bounds are not the
// ones to open it with: it returns nil, to keep what was saved.
func (m *WindowMemory) Closing(s WindowState) *WindowBounds {
	m.mu.Lock()
	defer m.mu.Unlock()
	switch {
	case s.normal():
		out := m.bounds(s.Bounds)
		return &out
	case s.Maximised && !s.Minimised && !s.Fullscreen:
		out := m.normal
		out.Maximised = true
		return &out
	}
	return nil
}

// bounds returns r as normal bounds to save; m.mu is held.
func (m *WindowMemory) bounds(r Rect) WindowBounds {
	out := WindowBounds{Width: r.Width, Height: r.Height}
	if m.positionKnown {
		out.Position = &Point{X: r.X, Y: r.Y}
	}
	return out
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
