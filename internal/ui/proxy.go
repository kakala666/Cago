// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"context"

	"github.com/kakala666/cago/internal/config"
	"github.com/kakala666/cago/internal/domain"
)

// ProxyAccount is what the Egress the form has come to means for the proxy
// password, worked out as cagod does when it saves: the form asks for a
// password and tells of the one stored from it.
type ProxyAccount struct {
	// HasUser is whether the Egress is a proxy whose address names a user,
	// who needs a password.
	HasUser bool `json:"hasUser"`
	// PasswordNeeded is whether it is another account than the one saved
	// (another host, port or username, the host in any case), which the
	// password stored, if any, is not for.
	PasswordNeeded bool `json:"passwordNeeded"`
	// PasswordDropped is whether saving it deletes the password stored for
	// the proxy saved, which no longer belongs to it.
	PasswordDropped bool `json:"passwordDropped"`
	// Problem is why the Egress is not valid, about egress.proxy or
	// egress.mode; the rest is then false.
	Problem *ServiceError `json:"problem,omitempty"`
}

// ProxyAccount returns what after, the Egress the form has come to, means for
// the proxy password of before, the Egress saved.
func (s *MachineService) ProxyAccount(_ context.Context, before, after EgressSettings) ProxyAccount {
	next, err := config.ParseEgress(string(after.Mode), after.Proxy)
	if err != nil {
		return ProxyAccount{Problem: s.b.localError(err, "")}
	}
	// A saved Egress that is not valid has no password stored for it.
	saved, _ := config.ParseEgress(string(before.Mode), before.Proxy)
	p, ok := next.Proxy()
	if !ok || p.Username() == "" {
		return ProxyAccount{PasswordDropped: domain.ProxyPasswordStale(saved, next)}
	}
	old, ok := saved.Proxy()
	stale := domain.ProxyPasswordStale(saved, next)
	return ProxyAccount{
		HasUser:         true,
		PasswordNeeded:  !ok || old.Username() == "" || stale,
		PasswordDropped: stale,
	}
}
