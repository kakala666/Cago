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

func TestEgressConstructors(t *testing.T) {
	t.Parallel()
	assert.Equal(t, domain.DirectEgress().Mode(), domain.EgressDirect)
	assert.Equal(t, domain.OfflineEgress().Mode(), domain.EgressOffline)
	_, hasProxy := domain.DirectEgress().Proxy()
	assert.Assert(t, !hasProxy)

	p, err := domain.ParseProxy("socks5://127.0.0.1:1080")
	assert.NilError(t, err)
	e := domain.ProxyEgress(p)
	assert.Equal(t, e.Mode(), domain.EgressProxy)
	got, hasProxy := e.Proxy()
	assert.Assert(t, hasProxy)
	assert.Equal(t, got.String(), "socks5://127.0.0.1:1080")

	assert.Equal(t, domain.Egress{}.Mode(), domain.EgressDirect, "the zero Egress is Direct")
}
