// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain

import (
	"fmt"
	"path"
	"strings"
)

// GuestHome is the home directory of the default user inside every Machine (ADR-0009).
const GuestHome = "/home/cago"

// GuestPath is a normalized absolute path inside a Machine.
type GuestPath struct {
	value string
}

// GuestPathReason is a stable code explaining why a guest path was rejected.
type GuestPathReason string

// Reasons a guest path can be rejected.
const (
	GuestPathEmpty            GuestPathReason = "empty"
	GuestPathNotAbsolute      GuestPathReason = "not-absolute"
	GuestPathUnsupportedTilde GuestPathReason = "unsupported-tilde" // e.g. ~alice
	GuestPathRoot             GuestPathReason = "root"              // mounting over / cannot work
)

// GuestPathError reports an invalid guest path.
type GuestPathError struct {
	Input  string
	Reason GuestPathReason
}

func (e *GuestPathError) Error() string {
	return fmt.Sprintf("invalid path in machine %q: %s", e.Input, e.Reason)
}

// ParseGuestPath validates and normalizes a path inside a Machine. "~" and
// "~/..." refer to the home of the default user (GuestHome).
func ParseGuestPath(s string) (GuestPath, error) {
	fail := func(r GuestPathReason) (GuestPath, error) {
		return GuestPath{}, &GuestPathError{Input: s, Reason: r}
	}
	expanded := s
	switch {
	case s == "":
		return fail(GuestPathEmpty)
	case s == "~" || strings.HasPrefix(s, "~/"):
		expanded = GuestHome + s[1:]
	case strings.HasPrefix(s, "~"):
		return fail(GuestPathUnsupportedTilde)
	case !strings.HasPrefix(s, "/"):
		return fail(GuestPathNotAbsolute)
	}
	cleaned := path.Clean(expanded)
	if cleaned == "/" {
		return fail(GuestPathRoot)
	}
	return GuestPath{value: cleaned}, nil
}

// String returns the normalized path.
func (p GuestPath) String() string {
	return p.value
}

// relativeTo returns p relative to parent if p lies strictly inside parent.
func (p GuestPath) relativeTo(parent GuestPath) (string, bool) {
	rel, ok := strings.CutPrefix(p.value, parent.value+"/")
	return rel, ok
}
