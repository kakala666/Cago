// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain_test

import (
	"errors"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/domain"
)

func TestParseHostPath_AcceptsAndNormalizes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"windows path", `C:\Users\me\.claude`, `C:\Users\me\.claude`},
		{"windows forward slashes", "C:/Users/me/.claude", `C:\Users\me\.claude`},
		{"windows drive letter is uppercased", `d:\code`, `D:\code`},
		{"windows trailing separator is removed", `D:\code\`, `D:\code`},
		{"windows dot-dot is resolved", `D:\code\x\..\app`, `D:\code\app`},
		{"windows drive root", `D:\`, `D:\`},
		{"posix path", "/home/me/.claude/", "/home/me/.claude"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := domain.ParseHostPath(tt.input)
			assert.NilError(t, err)
			assert.Equal(t, got.String(), tt.want)
		})
	}
}

func TestParseHostPath_RejectsInvalidPaths(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		input  string
		reason domain.HostPathReason
	}{
		{"empty", "", domain.HostPathEmpty},
		{"relative", `code\app`, domain.HostPathNotAbsolute},
		{"drive-relative", "C:code", domain.HostPathNotAbsolute},
		{"tilde", `~\.claude`, domain.HostPathNotAbsolute},
		{"UNC share is not supported yet", `\\server\share\x`, domain.HostPathUnsupported},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := domain.ParseHostPath(tt.input)
			var pathErr *domain.HostPathError
			assert.Assert(t, errors.As(err, &pathErr), "expected *HostPathError, got %v", err)
			assert.Equal(t, pathErr.Reason, tt.reason)
		})
	}
}

func TestHostPath_Equal(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		a, b string
		want bool
	}{
		{"windows ignores case and separators", `C:\Users\Me\.claude`, "c:/users/me/.claude/", true},
		{"windows different paths", `C:\Users\me\a`, `C:\Users\me\b`, false},
		{"posix is case-sensitive", "/home/Me", "/home/me", false},
		{"posix same path", "/home/me/", "/home/me", true},
		{"windows and posix never match", `C:\home\me`, "/home/me", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			a, err := domain.ParseHostPath(tt.a)
			assert.NilError(t, err)
			b, err := domain.ParseHostPath(tt.b)
			assert.NilError(t, err)
			assert.Equal(t, a.Equal(b), tt.want)
			assert.Equal(t, b.Equal(a), tt.want, "Equal must be symmetric")
		})
	}
}

func TestHostPath_Slash(t *testing.T) {
	t.Parallel()
	for input, want := range map[string]string{
		`C:\Users\me\.claude`: "C:/Users/me/.claude",
		`D:\`:                 "D:/",
		"/home/me":            "/home/me",
	} {
		p, err := domain.ParseHostPath(input)
		assert.NilError(t, err)
		assert.Equal(t, p.Slash(), want)
		back, err := domain.ParseHostPath(p.Slash())
		assert.NilError(t, err)
		assert.Assert(t, back.Equal(p), "Slash form must parse back to the same path")
	}
}
