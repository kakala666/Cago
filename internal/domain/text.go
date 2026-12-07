// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain

import (
	"fmt"
	"strings"
)

// ControlCharError reports a text for people, such as a description or a
// display name, holding a character that would break the line it is shown
// on or hide what follows: a line break, a tab, another control character,
// a zero-width or a bidirectional control character. Field is the text's,
// as machine.yaml or identity.yaml writes it ("displayName").
type ControlCharError struct {
	Field string
}

func (e *ControlCharError) Error() string {
	return fmt.Sprintf("%s must be one line, without tabs, control or invisible characters", e.Field)
}

// CheckText refuses s, the text at field, if it holds a control character
// (see ControlCharError). Texts are checked when they are saved, not when
// read: files written before keep working, shown with DisplayText.
func CheckText(field, s string) error {
	if strings.ContainsFunc(s, isControlChar) {
		return &ControlCharError{Field: field}
	}
	return nil
}

// DisplayText is s with each control character (see ControlCharError)
// replaced by a space, safe to show on one line.
func DisplayText(s string) string {
	if !strings.ContainsFunc(s, isControlChar) {
		return s
	}
	return strings.Map(func(r rune) rune {
		if isControlChar(r) {
			return ' '
		}
		return r
	}, s)
}

func isControlChar(r rune) bool {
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
