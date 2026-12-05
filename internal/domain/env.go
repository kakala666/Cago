// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain

import "fmt"

// EnvName is a valid environment variable name: [A-Za-z_][A-Za-z0-9_]*.
type EnvName struct {
	value string
}

// EnvNameError reports an invalid environment variable name.
type EnvNameError struct {
	Input string
}

func (e *EnvNameError) Error() string {
	return fmt.Sprintf("invalid environment variable name %q", e.Input)
}

// ParseEnvName validates an environment variable name.
func ParseEnvName(s string) (EnvName, error) {
	if s == "" || !isLetter(s[0]) && s[0] != '_' {
		return EnvName{}, &EnvNameError{Input: s}
	}
	for i := range len(s) {
		if c := s[i]; !isLetter(c) && !isDigit(c) && c != '_' {
			return EnvName{}, &EnvNameError{Input: s}
		}
	}
	return EnvName{value: s}, nil
}

// String returns the name.
func (n EnvName) String() string {
	return n.value
}

func isDigit(c byte) bool {
	return '0' <= c && c <= '9'
}
