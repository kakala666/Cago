// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain_test

import (
	"errors"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/domain"
)

func TestParseGuestPath_AcceptsAndNormalizes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"absolute path", "/opt/tools", "/opt/tools"},
		{"trailing slash is removed", "/opt/tools/", "/opt/tools"},
		{"dot and dot-dot are resolved", "/opt/./x/../tools", "/opt/tools"},
		{"tilde is the cago home", "~", "/home/cago"},
		{"tilde slash expands", "~/.claude", "/home/cago/.claude"},
		{"tilde path is normalized", "~/.claude/", "/home/cago/.claude"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := domain.ParseGuestPath(tt.input)
			assert.NilError(t, err)
			assert.Equal(t, got.String(), tt.want)
		})
	}
}

func TestParseGuestPath_RejectsInvalidPaths(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		input  string
		reason domain.GuestPathReason
	}{
		{"empty", "", domain.GuestPathEmpty},
		{"relative", "foo/bar", domain.GuestPathNotAbsolute},
		{"windows path", `C:\Users\me`, domain.GuestPathNotAbsolute},
		{"another user's home", "~alice/x", domain.GuestPathUnsupportedTilde},
		{"root", "/", domain.GuestPathRoot},
		{"cleans to root", "/home/..", domain.GuestPathRoot},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := domain.ParseGuestPath(tt.input)
			var pathErr *domain.GuestPathError
			assert.Assert(t, errors.As(err, &pathErr), "expected *GuestPathError, got %v", err)
			assert.Equal(t, pathErr.Reason, tt.reason)
		})
	}
}
