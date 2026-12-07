// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Package controlchar holds the one rule for the characters that break the
// line a text for people is shown on, or hide what follows: C0, DEL, C1, the
// line and paragraph separators, zero-width characters and bidirectional
// controls. The domain refuses them in descriptions and display names; the
// server and the CLI's tables show them as spaces.
//
// It uses only the standard library, so that every layer may depend on it.
package controlchar

import "strings"

// Is reports whether r is a control character.
func Is(r rune) bool {
	switch {
	case r < 0x20, r == 0x7f, r >= 0x80 && r <= 0x9f: // C0, DEL, C1
		return true
	case r == 0x2028, r == 0x2029: // line and paragraph separators
		return true
	case r >= 0x200b && r <= 0x200f, r == 0x2060, r == 0xfeff: // zero-width; LRM, RLM
		return true
	case r >= 0x202a && r <= 0x202e, r >= 0x2066 && r <= 0x2069, r == 0x061c: // bidirectional controls
		return true
	}
	return false
}

// In reports whether s holds a control character.
func In(s string) bool { return strings.ContainsFunc(s, Is) }

// ToSpaces is s with each control character replaced by a space, safe to
// show on one line.
func ToSpaces(s string) string {
	if !In(s) {
		return s
	}
	return strings.Map(func(r rune) rune {
		if Is(r) {
			return ' '
		}
		return r
	}, s)
}
