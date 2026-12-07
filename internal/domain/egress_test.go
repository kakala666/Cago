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

func TestProxyPasswordStale(t *testing.T) {
	t.Parallel()
	proxy := func(s string) domain.Egress {
		p, err := domain.ParseProxy(s)
		assert.NilError(t, err)
		return domain.ProxyEgress(p)
	}
	before := proxy("http://alice@proxy.example:3128")
	tests := []struct {
		name  string
		after domain.Egress
		want  bool
	}{
		{"saved as it was", proxy("http://alice@proxy.example:3128"), false},
		{"written another way", proxy("http://alice@PROXY.Example:3128/"), false},
		{"another scheme to the same proxy", proxy("https://alice@proxy.example:3128"), false},
		{"another host", proxy("http://alice@other.example:3128"), true},
		{"another port", proxy("http://alice@proxy.example:8080"), true},
		{"another username", proxy("http://bob@proxy.example:3128"), true},
		{"no username", proxy("http://proxy.example:3128"), true},
		{"direct", domain.DirectEgress(), true},
		{"offline", domain.OfflineEgress(), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, domain.ProxyPasswordStale(before, tt.after), tt.want)
		})
	}
	// Without a username before, there is no password to be stale.
	assert.Assert(t, !domain.ProxyPasswordStale(proxy("http://proxy.example:3128"), domain.DirectEgress()))
	assert.Assert(t, !domain.ProxyPasswordStale(domain.DirectEgress(), proxy("http://alice@proxy.example:3128")))
}
