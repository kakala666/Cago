// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain_test

import (
	"errors"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/domain"
)

func TestParseIdentityName(t *testing.T) {
	t.Parallel()
	for input, want := range map[string]string{"work": "work", "Personal": "personal", "ls": "ls"} {
		got, err := domain.ParseIdentityName(input)
		assert.NilError(t, err, input)
		assert.Equal(t, got.String(), want)
	}
	for _, input := range []string{"", "1work", "my work", "work-"} {
		_, err := domain.ParseIdentityName(input)
		var nameErr *domain.IdentityNameError
		assert.Assert(t, errors.As(err, &nameErr), "expected *IdentityNameError for %q, got %v", input, err)
	}
}
