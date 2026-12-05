// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain_test

import (
	"errors"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/domain"
)

func TestParseEgressMode_AcceptsKnownModes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		input string
		want  domain.EgressMode
	}{
		{"direct", domain.EgressDirect},
		{"proxy", domain.EgressProxy},
		{"offline", domain.EgressOffline},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			t.Parallel()
			got, err := domain.ParseEgressMode(tt.input)
			assert.NilError(t, err)
			assert.Equal(t, got, tt.want)
		})
	}
}

func TestParseEgressMode_RejectsUnknownModes(t *testing.T) {
	t.Parallel()
	for _, input := range []string{"", "Direct", "PROXY", "nat", "vpn", " offline"} {
		t.Run(input, func(t *testing.T) {
			t.Parallel()
			_, err := domain.ParseEgressMode(input)
			var egressErr *domain.EgressError
			assert.Assert(t, errors.As(err, &egressErr), "expected *EgressError for %q, got %v", input, err)
			assert.Equal(t, egressErr.Reason, domain.EgressUnknownMode)
		})
	}
}
