// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui_test

import (
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/cagodtest"
	"github.com/kakala666/cago/internal/i18n"
	"github.com/kakala666/cago/internal/ui"
)

func proxyAt(url string) ui.EgressSettings {
	return ui.EgressSettings{Mode: ui.EgressProxy, Proxy: url}
}

// The cases of domain.ProxyPasswordStale, as the form asks them.
func TestProxyAccount(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	s := ui.NewMachineService(connect(t, d, i18n.English), &picker{})
	alice := proxyAt("http://alice@proxy.example:3128")
	tests := []struct {
		name          string
		before, after ui.EgressSettings
		want          ui.ProxyAccount
	}{
		{"saved as it was", alice, alice, ui.ProxyAccount{HasUser: true}},
		{"written another way", alice, proxyAt("http://alice@PROXY.Example:3128/"), ui.ProxyAccount{HasUser: true}},
		{"another scheme to the same proxy", alice, proxyAt("https://alice@proxy.example:3128"), ui.ProxyAccount{HasUser: true}},
		{
			"another host", alice, proxyAt("http://alice@other.example:3128"),
			ui.ProxyAccount{HasUser: true, PasswordNeeded: true, PasswordDropped: true},
		},
		{
			"another port", alice, proxyAt("http://alice@proxy.example:8080"),
			ui.ProxyAccount{HasUser: true, PasswordNeeded: true, PasswordDropped: true},
		},
		{
			"another username", alice, proxyAt("http://bob@proxy.example:3128"),
			ui.ProxyAccount{HasUser: true, PasswordNeeded: true, PasswordDropped: true},
		},
		{"no username", alice, proxyAt("http://proxy.example:3128"), ui.ProxyAccount{PasswordDropped: true}},
		{"direct", alice, ui.EgressSettings{Mode: ui.EgressDirect}, ui.ProxyAccount{PasswordDropped: true}},
		{"offline", alice, ui.EgressSettings{Mode: ui.EgressOffline}, ui.ProxyAccount{PasswordDropped: true}},
		{
			"a username where there was none", proxyAt("http://proxy.example:3128"), alice,
			ui.ProxyAccount{HasUser: true, PasswordNeeded: true},
		},
		{"a proxy where there was none", ui.EgressSettings{Mode: ui.EgressDirect}, alice, ui.ProxyAccount{HasUser: true, PasswordNeeded: true}},
		{"nothing saved yet", ui.EgressSettings{}, alice, ui.ProxyAccount{HasUser: true, PasswordNeeded: true}},
		{"none before or after", ui.EgressSettings{Mode: ui.EgressDirect}, ui.EgressSettings{}, ui.ProxyAccount{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.DeepEqual(t, s.ProxyAccount(t.Context(), tt.before, tt.after), tt.want)
		})
	}
}

func TestProxyAccount_AnInvalidAddressIsAProblemOfItsField(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	s := ui.NewMachineService(connect(t, d, i18n.English), &picker{})
	alice := proxyAt("http://alice@proxy.example:3128")
	for _, tc := range []struct {
		after ui.EgressSettings
		code  string
	}{
		{proxyAt(""), "egress/proxy-required"},
		{proxyAt("http://alice@proxy.example"), "proxy/missing-port"},
		{proxyAt("ftp://alice@proxy.example:21"), "proxy/unsupported-scheme"},
		{proxyAt("http://alice:pw@proxy.example:3128"), "proxy/password-in-file"},
	} {
		got := s.ProxyAccount(t.Context(), alice, tc.after)

		assert.Assert(t, got.Problem != nil, "%q", tc.after.Proxy)
		assert.Equal(t, got.Problem.Code, tc.code)
		assert.Equal(t, got.Problem.Field, "egress.proxy")
		assert.Assert(t, got.Problem.Message != "")
		// What the address would be is unknown: the stored password is
		// neither asked for nor said to be dropped, until it is valid.
		assert.DeepEqual(t, got, ui.ProxyAccount{Problem: got.Problem})
	}

	// An address saved that is no longer valid leaves no password to keep.
	got := s.ProxyAccount(t.Context(), proxyAt("http://alice@proxy.example"), alice)
	assert.DeepEqual(t, got, ui.ProxyAccount{HasUser: true, PasswordNeeded: true})
}
