// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain_test

import (
	"errors"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/domain"
)

func TestParseMachineName_AcceptsValidNames(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"lowercase letters", "work", "work"},
		{"uppercase is normalized to lowercase", "Work", "work"},
		{"exactly 32 characters", "abcdefghijklmnopqrstuvwxyz012345", "abcdefghijklmnopqrstuvwxyz012345"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := domain.ParseMachineName(tt.input)
			assert.NilError(t, err)
			assert.Equal(t, got.String(), tt.want)
		})
	}
}

func TestParseMachineName_RejectsInvalidNames(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		input  string
		reason domain.MachineNameReason
	}{
		{"empty", "", domain.MachineNameEmpty},
		{"contains space", "my work", domain.MachineNameInvalidChar},
		{"contains underscore", "my_work", domain.MachineNameInvalidChar},
		{"starts with digit", "1work", domain.MachineNameMustStartWithLetter},
		{"starts with hyphen", "-work", domain.MachineNameMustStartWithLetter},
		{"ends with hyphen", "work-", domain.MachineNameEndsWithHyphen},
		{"33 characters", "abcdefghijklmnopqrstuvwxyz0123456", domain.MachineNameTooLong},
		{"reserved word", "ls", domain.MachineNameReserved},
		{"reserved word in uppercase", "LS", domain.MachineNameReserved},
		{"another reserved word", "run", domain.MachineNameReserved},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := domain.ParseMachineName(tt.input)
			var nameErr *domain.MachineNameError
			assert.Assert(t, errors.As(err, &nameErr), "expected *MachineNameError, got %v", err)
			assert.Equal(t, nameErr.Reason, tt.reason)
		})
	}
}

// FuzzParseMachineName checks invariants that must hold for any accepted input.
func FuzzParseMachineName(f *testing.F) {
	for _, seed := range []string{
		"work", "Work", "my-dev-2", "", "-", "a-", "1a", "ls", "LS",
		"\u212Awork", // KELVIN SIGN lowercases to ASCII 'k'; must not sneak in
		"wörk", "ｗｏｒｋ", "work\x00",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		got, err := domain.ParseMachineName(input)
		if err != nil {
			return
		}
		name := got.String()
		assert.Assert(t, len(name) >= 1 && len(name) <= 32, "length out of range: %q", name)
		assert.Equal(t, len(name), len(input), "normalization must not change the length of %q", input)
		for _, c := range []byte(name) {
			assert.Assert(t, c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-',
				"unexpected byte %q in %q (input %q)", c, name, input)
		}
		again, err := domain.ParseMachineName(name)
		assert.NilError(t, err, "normalized name %q must parse again", name)
		assert.Equal(t, again.String(), name)
	})
}

func TestReservedMachineNames_AreSortedAndRejected(t *testing.T) {
	t.Parallel()
	names := domain.ReservedMachineNames()
	assert.Assert(t, len(names) > 10)
	for i, n := range names {
		if i > 0 {
			assert.Assert(t, names[i-1] < n, "sorted")
		}
		_, err := domain.ParseMachineName(n)
		assert.Assert(t, err != nil, "%s must be rejected", n)
	}
}
