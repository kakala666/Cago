// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain_test

import (
	"errors"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/domain"
)

func TestParseEnvName(t *testing.T) {
	t.Parallel()
	valid := []string{"PATH", "ANTHROPIC_API_KEY", "_private", "a1", "lower_case"}
	for _, input := range valid {
		t.Run("accepts "+input, func(t *testing.T) {
			t.Parallel()
			got, err := domain.ParseEnvName(input)
			assert.NilError(t, err)
			assert.Equal(t, got.String(), input)
		})
	}
	invalid := []string{"", "1PATH", "MY-VAR", "MY VAR", "A=B", "ÄPFEL", "PATH\n"}
	for _, input := range invalid {
		t.Run("rejects "+input, func(t *testing.T) {
			t.Parallel()
			_, err := domain.ParseEnvName(input)
			var envErr *domain.EnvNameError
			assert.Assert(t, errors.As(err, &envErr), "expected *EnvNameError for %q, got %v", input, err)
		})
	}
}
