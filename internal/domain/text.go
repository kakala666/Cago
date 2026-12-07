// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain

import (
	"fmt"

	"github.com/kakala666/cago/internal/controlchar"
)

// ControlCharError reports a text for people, such as a description or a
// display name, holding a character that would break the line it is shown
// on or hide what follows: a line break, a tab, another control character,
// a zero-width or a bidirectional control character (package controlchar).
// Field is the text's, as machine.yaml or identity.yaml writes it
// ("displayName").
type ControlCharError struct {
	Field string
}

func (e *ControlCharError) Error() string {
	return fmt.Sprintf("%s must be one line, without tabs, control or invisible characters", e.Field)
}

// CheckText refuses s, the text at field, if it holds a control character
// (see ControlCharError). Texts are checked when they are saved, not when
// read: files written before keep working, shown with controlchar.ToSpaces.
func CheckText(field, s string) error {
	if controlchar.In(s) {
		return &ControlCharError{Field: field}
	}
	return nil
}
