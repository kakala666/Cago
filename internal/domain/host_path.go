// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain

import (
	"fmt"
	"path"
	"strings"
)

// HostPath is a normalized absolute path on the host. It is purely lexical:
// it never touches the file system. Windows drive paths follow Windows rules
// (case-insensitive, '\' and '/' are equivalent); other paths follow POSIX rules.
type HostPath struct {
	value   string
	windows bool
}

// HostPathReason is a stable code explaining why a host path was rejected.
type HostPathReason string

// Reasons a host path can be rejected.
const (
	HostPathEmpty       HostPathReason = "empty"
	HostPathNotAbsolute HostPathReason = "not-absolute"
	HostPathUnsupported HostPathReason = "unsupported" // e.g. UNC shares, not supported yet
)

// HostPathError reports an invalid host path.
type HostPathError struct {
	Input  string
	Reason HostPathReason
}

func (e *HostPathError) Error() string {
	return fmt.Sprintf("invalid host path %q: %s", e.Input, e.Reason)
}

// ParseHostPath validates and normalizes a host path.
func ParseHostPath(s string) (HostPath, error) {
	fail := func(r HostPathReason) (HostPath, error) {
		return HostPath{}, &HostPathError{Input: s, Reason: r}
	}
	switch {
	case s == "":
		return fail(HostPathEmpty)
	case strings.HasPrefix(s, `\\`) || strings.HasPrefix(s, "//"):
		return fail(HostPathUnsupported)
	case isWindowsDrivePath(s):
		drive := strings.ToUpper(s[:1]) + ":"
		rest := path.Clean("/" + strings.ReplaceAll(s[2:], `\`, "/"))
		return HostPath{value: drive + strings.ReplaceAll(rest, "/", `\`), windows: true}, nil
	case strings.HasPrefix(s, "/"):
		return HostPath{value: path.Clean(s)}, nil
	default:
		return fail(HostPathNotAbsolute)
	}
}

// isWindowsDrivePath reports whether s looks like "C:\..." or "C:/...".
func isWindowsDrivePath(s string) bool {
	return len(s) >= 3 && isLetter(s[0]) && s[1] == ':' && (s[2] == '\\' || s[2] == '/')
}

// String returns the normalized path.
func (p HostPath) String() string {
	return p.value
}

// Equal reports whether p and o name the same host path.
func (p HostPath) Equal(o HostPath) bool {
	if p.windows != o.windows {
		return false
	}
	if p.windows {
		return strings.EqualFold(p.value, o.value)
	}
	return p.value == o.value
}

// Join appends a '/'-separated relative path to p.
func (p HostPath) Join(rel string) HostPath {
	if !p.windows {
		return HostPath{value: path.Join(p.value, rel)}
	}
	return HostPath{value: strings.TrimSuffix(p.value, `\`) + `\` + strings.ReplaceAll(rel, "/", `\`), windows: true}
}

// Slash returns the path with forward slashes ("C:/Users/me"), the form used
// in configuration files because it needs no escaping.
func (p HostPath) Slash() string {
	return strings.ReplaceAll(p.value, `\`, "/")
}

// RelativeTo returns p relative to base, with '/' separators, if p is base or
// lies inside it. Windows paths compare case-insensitively.
func (p HostPath) RelativeTo(base HostPath) (string, bool) {
	if p.windows != base.windows {
		return "", false
	}
	sep := "/"
	if p.windows {
		sep = `\`
	}
	value, prefix := p.value, strings.TrimSuffix(base.value, sep)
	if p.windows {
		value, prefix = strings.ToLower(value), strings.ToLower(prefix)
	}
	if value == prefix {
		return "", true
	}
	if !strings.HasPrefix(value, prefix+sep) {
		return "", false
	}
	return strings.ReplaceAll(p.value[len(prefix)+len(sep):], `\`, "/"), true
}
