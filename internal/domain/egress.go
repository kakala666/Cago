// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain

import (
	"fmt"
	"strings"
)

// EgressMode is how a Machine reaches external networks (see Egress in GLOSSARY.md).
type EgressMode string

// Egress modes.
const (
	EgressDirect  EgressMode = "direct"
	EgressProxy   EgressMode = "proxy"
	EgressOffline EgressMode = "offline"
)

// EgressReason is a stable code explaining why an Egress setting was rejected.
type EgressReason string

// Reasons an Egress setting can be rejected.
const (
	EgressUnknownMode EgressReason = "unknown-mode"
)

// EgressError reports an invalid Egress setting.
type EgressError struct {
	Input  string
	Reason EgressReason
}

func (e *EgressError) Error() string {
	return fmt.Sprintf("invalid egress %q: %s", e.Input, e.Reason)
}

// ParseEgressMode parses an Egress mode as written in configuration files.
// It is case-sensitive: configuration files use the lowercase spelling only.
func ParseEgressMode(s string) (EgressMode, error) {
	switch m := EgressMode(s); m {
	case EgressDirect, EgressProxy, EgressOffline:
		return m, nil
	default:
		return "", &EgressError{Input: s, Reason: EgressUnknownMode}
	}
}

// Egress is a Machine's Egress setting. The zero value is Direct.
type Egress struct {
	mode  EgressMode
	proxy *Proxy
}

// DirectEgress returns the Direct mode: ordinary NAT access.
func DirectEgress() Egress { return Egress{mode: EgressDirect} }

// OfflineEgress returns the Offline mode: no access to external networks.
func OfflineEgress() Egress { return Egress{mode: EgressOffline} }

// ProxyEgress returns the Proxy mode: all traffic is forced through p,
// and the Machine has no network when p is unreachable (ADR-0003).
func ProxyEgress(p Proxy) Egress { return Egress{mode: EgressProxy, proxy: &p} }

// Mode returns the Egress mode.
func (e Egress) Mode() EgressMode {
	if e.mode == "" {
		return EgressDirect
	}
	return e.mode
}

// Proxy returns the proxy of the Proxy mode.
func (e Egress) Proxy() (Proxy, bool) {
	if e.proxy == nil {
		return Proxy{}, false
	}
	return *e.proxy, true
}

// ProxyPasswordStale reports whether the proxy password kept for before, a
// proxy with a username, no longer belongs to after: after is not a proxy,
// or one at another host or port, or with another username. The host is
// compared without regard to case; the scheme does not matter, as the
// same account may be reached either way.
func ProxyPasswordStale(before, after Egress) bool {
	old, ok := before.Proxy()
	if !ok || old.Username() == "" {
		return false
	}
	p, ok := after.Proxy()
	return !ok || !strings.EqualFold(p.Host(), old.Host()) || p.Port() != old.Port() || p.Username() != old.Username()
}
