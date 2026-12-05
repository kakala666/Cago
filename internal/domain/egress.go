// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain

import "fmt"

// EgressMode is how a Machine reaches external networks (see Egress in GLOSSARY.md).
type EgressMode string

// Egress modes.
const (
	EgressDirect  EgressMode = "direct"
	EgressProxy   EgressMode = "proxy"
	EgressOffline EgressMode = "offline"
)

// EgressReason is a stable code explaining why an Egress setting was rejected.
type EgressReason string

// Reasons an Egress setting can be rejected.
const (
	EgressUnknownMode EgressReason = "unknown-mode"
)

// EgressError reports an invalid Egress setting.
type EgressError struct {
	Input  string
	Reason EgressReason
}

func (e *EgressError) Error() string {
	return fmt.Sprintf("invalid egress %q: %s", e.Input, e.Reason)
}

// ParseEgressMode parses an Egress mode as written in configuration files.
// It is case-sensitive: configuration files use the lowercase spelling only.
func ParseEgressMode(s string) (EgressMode, error) {
	switch m := EgressMode(s); m {
	case EgressDirect, EgressProxy, EgressOffline:
		return m, nil
	default:
		return "", &EgressError{Input: s, Reason: EgressUnknownMode}
	}
}
