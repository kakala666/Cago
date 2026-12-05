// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain_test

import (
	"errors"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/domain"
)

func TestParseSize(t *testing.T) {
	t.Parallel()
	tests := []struct {
		input string
		bytes uint64
		text  string
	}{
		{"512MiB", 512 << 20, "512MiB"},
		{"4GiB", 4 << 30, "4GiB"},
		{"1TiB", 1 << 40, "1TiB"},
		{"1024MiB", 1 << 30, "1GiB"},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			t.Parallel()
			got, err := domain.ParseSize(tt.input)
			assert.NilError(t, err)
			assert.Equal(t, got.Bytes(), tt.bytes)
			assert.Equal(t, got.String(), tt.text)
		})
	}
	for _, input := range []string{"", "4", "4GB", "4 GiB", "-1GiB", "0GiB", "1.5GiB", "GiB", "99999999999TiB"} {
		_, err := domain.ParseSize(input)
		var sizeErr *domain.SizeError
		assert.Assert(t, errors.As(err, &sizeErr), "expected *SizeError for %q, got %v", input, err)
	}
}

func TestResources_Defaults(t *testing.T) {
	t.Parallel()
	r := domain.DefaultResources()
	assert.Equal(t, r.CPUs, 4)
	assert.Equal(t, r.Memory.String(), "4GiB")
	assert.Equal(t, r.Disk.String(), "100GiB")
	assert.NilError(t, r.Validate())
}

func TestResources_ValidateMinimums(t *testing.T) {
	t.Parallel()
	size := func(s string) domain.Size {
		v, err := domain.ParseSize(s)
		assert.NilError(t, err)
		return v
	}
	ok := domain.Resources{CPUs: 1, Memory: size("1GiB"), Disk: size("10GiB")}
	assert.NilError(t, ok.Validate())
	for name, r := range map[string]domain.Resources{
		"no CPU":      {CPUs: 0, Memory: size("1GiB"), Disk: size("10GiB")},
		"tiny memory": {CPUs: 1, Memory: size("512MiB"), Disk: size("10GiB")},
		"tiny disk":   {CPUs: 1, Memory: size("1GiB"), Disk: size("9GiB")},
	} {
		var resErr *domain.ResourcesError
		assert.Assert(t, errors.As(r.Validate(), &resErr), name)
	}
}

func TestResources_DiskCanOnlyGrow(t *testing.T) {
	t.Parallel()
	before := domain.DefaultResources()
	grown := before
	grown.Disk, _ = domain.ParseSize("200GiB")
	assert.NilError(t, domain.ValidateResourceChange(before, grown))

	shrunk := before
	shrunk.Disk, _ = domain.ParseSize("50GiB")
	var resErr *domain.ResourcesError
	assert.Assert(t, errors.As(domain.ValidateResourceChange(before, shrunk), &resErr))
}

func TestMiB(t *testing.T) {
	t.Parallel()
	assert.Equal(t, domain.MiB(3481).String(), "3481MiB")
	assert.Equal(t, domain.MiB(4096).String(), "4GiB")
	assert.Equal(t, domain.MiB(1).Bytes(), uint64(1<<20))
}
