// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain

import (
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

// ProxyScheme is the protocol used to reach a proxy server.
type ProxyScheme string

// Supported proxy schemes.
const (
	ProxyHTTP   ProxyScheme = "http"
	ProxyHTTPS  ProxyScheme = "https" // TLS to the proxy server itself
	ProxySOCKS5 ProxyScheme = "socks5"
)

// proxySchemes maps accepted URL schemes to their canonical ProxyScheme.
// socks5h is an alias: Cago always resolves DNS through the proxy (ADR-0003).
var proxySchemes = map[string]ProxyScheme{
	"http":    ProxyHTTP,
	"https":   ProxyHTTPS,
	"socks5":  ProxySOCKS5,
	"socks5h": ProxySOCKS5,
}

// ProxyReason is a stable code explaining why a proxy URL was rejected.
type ProxyReason string

// Reasons a proxy URL can be rejected.
const (
	ProxyEmpty             ProxyReason = "empty"
	ProxyMalformed         ProxyReason = "malformed"
	ProxyUnsupportedScheme ProxyReason = "unsupported-scheme"
	ProxyMissingHost       ProxyReason = "missing-host"
	ProxyInvalidHost       ProxyReason = "invalid-host"
	ProxyMissingPort       ProxyReason = "missing-port"
	ProxyInvalidPort       ProxyReason = "invalid-port"
	ProxyUnexpectedPath    ProxyReason = "unexpected-path" // path, query or fragment
)

// ProxyError reports an invalid proxy URL. It deliberately does not keep the
// input, which may contain a password.
type ProxyError struct {
	Reason ProxyReason
}

func (e *ProxyError) Error() string {
	return fmt.Sprintf("invalid proxy: %s", e.Reason)
}

// Proxy is a validated proxy endpoint used by the Proxy Egress mode.
type Proxy struct {
	scheme   ProxyScheme
	host     string
	port     uint16
	username string
	// password sits behind a pointer so that fmt, when it prints a Proxy held in
	// an unexported field (bypassing String and GoString), shows an address
	// instead of the password. Nil means no password.
	password *secret
}

type secret struct{ value string }

// ParseProxy parses a proxy URL such as "socks5://user:pass@127.0.0.1:1080".
func ParseProxy(s string) (Proxy, error) {
	if s == "" {
		return Proxy{}, &ProxyError{Reason: ProxyEmpty}
	}
	u, err := url.Parse(s)
	if err != nil {
		// Do not wrap err: url.Parse errors echo the input, which may hold a password.
		return Proxy{}, &ProxyError{Reason: ProxyMalformed}
	}
	scheme, ok := proxySchemes[u.Scheme]
	if !ok {
		return Proxy{}, &ProxyError{Reason: ProxyUnsupportedScheme}
	}
	if u.Path != "" && u.Path != "/" || u.RawQuery != "" || u.Fragment != "" {
		return Proxy{}, &ProxyError{Reason: ProxyUnexpectedPath}
	}
	if u.Hostname() == "" {
		return Proxy{}, &ProxyError{Reason: ProxyMissingHost}
	}
	if !validProxyHost(u) {
		return Proxy{}, &ProxyError{Reason: ProxyInvalidHost}
	}
	if u.Port() == "" {
		return Proxy{}, &ProxyError{Reason: ProxyMissingPort}
	}
	port, err := strconv.ParseUint(u.Port(), 10, 16)
	if err != nil || port == 0 {
		return Proxy{}, &ProxyError{Reason: ProxyInvalidPort}
	}
	p := Proxy{scheme: scheme, host: u.Hostname(), port: uint16(port)}
	if u.User != nil {
		p.username = u.User.Username()
		if pw, ok := u.User.Password(); ok && pw != "" {
			p.password = &secret{value: pw}
		}
	}
	return p, nil
}

// validProxyHost accepts a bracketed IPv6 address (optionally with a zone),
// an IPv4 address or a host name made of letters, digits, '-', '_' and '.'.
func validProxyHost(u *url.URL) bool {
	host := u.Hostname()
	if strings.HasPrefix(u.Host, "[") {
		addr, err := netip.ParseAddr(host)
		return err == nil && addr.Is6() && isHostLabelChars(addr.Zone())
	}
	return isHostLabelChars(host)
}

// isHostLabelChars reports whether s consists only of letters, digits, '-', '_' and '.'.
// It is used for host names and IPv6 zones (e.g. "eth0" on Linux, "12" on Windows).
func isHostLabelChars(s string) bool {
	for i := range len(s) {
		switch c := s[i]; {
		case isLetter(c), '0' <= c && c <= '9', c == '-', c == '_', c == '.':
		default:
			return false
		}
	}
	return true
}

// Scheme returns the proxy protocol.
func (p Proxy) Scheme() ProxyScheme { return p.scheme }

// Host returns the proxy host name or IP address, without brackets.
func (p Proxy) Host() string { return p.host }

// Port returns the proxy port.
func (p Proxy) Port() uint16 { return p.port }

// Username returns the user name used to authenticate to the proxy, if any.
func (p Proxy) Username() string { return p.username }

// Password returns the password used to authenticate to the proxy, if any.
// It must never be logged; String and GoString redact it.
func (p Proxy) Password() string {
	if p.password == nil {
		return ""
	}
	return p.password.value
}

// String returns the proxy URL with the password replaced by "***".
func (p Proxy) String() string {
	userinfo := ""
	if p.username != "" {
		userinfo = url.User(p.username).String()
		if p.password != nil {
			userinfo += ":***"
		}
		userinfo += "@"
	}
	// Re-escape '%' (e.g. an IPv6 zone such as fe80::1%eth0) so the result parses again.
	host := strings.ReplaceAll(p.host, "%", "%25")
	return string(p.scheme) + "://" + userinfo + net.JoinHostPort(host, strconv.Itoa(int(p.port)))
}

// GoString makes %#v print the redacted form as well.
func (p Proxy) GoString() string {
	return "domain.Proxy(" + strconv.Quote(p.String()) + ")"
}
