// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/domain"
)

// proxyView is what a caller can observe about a parsed Proxy.
type proxyView struct {
	Scheme   domain.ProxyScheme
	Host     string
	Port     uint16
	Username string
	Password string
}

func viewOf(p domain.Proxy) proxyView {
	return proxyView{p.Scheme(), p.Host(), p.Port(), p.Username(), p.Password()}
}

func TestParseProxy_AcceptsValidProxies(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		input string
		want  proxyView
	}{
		{"http with hostname", "http://proxy:3128", proxyView{Scheme: domain.ProxyHTTP, Host: "proxy", Port: 3128}},
		{"https", "https://proxy.example.com:443", proxyView{Scheme: domain.ProxyHTTPS, Host: "proxy.example.com", Port: 443}},
		{"socks5 with IPv4", "socks5://127.0.0.1:1080", proxyView{Scheme: domain.ProxySOCKS5, Host: "127.0.0.1", Port: 1080}},
		{"uppercase scheme is normalized", "SOCKS5://127.0.0.1:1080", proxyView{Scheme: domain.ProxySOCKS5, Host: "127.0.0.1", Port: 1080}},
		{"socks5h is an alias of socks5", "socks5h://127.0.0.1:1080", proxyView{Scheme: domain.ProxySOCKS5, Host: "127.0.0.1", Port: 1080}},
		{"IPv6 host", "socks5://[::1]:1080", proxyView{Scheme: domain.ProxySOCKS5, Host: "::1", Port: 1080}},
		{"username and password", "socks5://alice:s3cret@127.0.0.1:1080", proxyView{Scheme: domain.ProxySOCKS5, Host: "127.0.0.1", Port: 1080, Username: "alice", Password: "s3cret"}},
		{"username only", "http://alice@proxy:3128", proxyView{Scheme: domain.ProxyHTTP, Host: "proxy", Port: 3128, Username: "alice"}},
		{"trailing slash is allowed", "http://proxy:3128/", proxyView{Scheme: domain.ProxyHTTP, Host: "proxy", Port: 3128}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := domain.ParseProxy(tt.input)
			assert.NilError(t, err)
			assert.DeepEqual(t, viewOf(got), tt.want)
		})
	}
}

func TestParseProxy_RejectsInvalidProxies(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		input  string
		reason domain.ProxyReason
	}{
		{"empty", "", domain.ProxyEmpty},
		{"shadowsocks", "ss://127.0.0.1:8388", domain.ProxyUnsupportedScheme},
		{"vmess link", "vmess://eyJhZGQiOiIxLjIuMy40In0", domain.ProxyUnsupportedScheme},
		{"ftp", "ftp://proxy:21", domain.ProxyUnsupportedScheme},
		{"missing scheme", "proxy:3128", domain.ProxyUnsupportedScheme},
		{"missing host", "socks5://:1080", domain.ProxyMissingHost},
		{"unbracketed IPv6", "socks5://::10", domain.ProxyInvalidHost},
		{"IPv6 zone with invalid character", "socks5://[fe80::1%25%20]:1080", domain.ProxyInvalidHost},
		{"host with invalid character", "http://pro!xy:3128", domain.ProxyInvalidHost},
		{"missing port", "http://proxy", domain.ProxyMissingPort},
		{"empty port", "http://proxy:", domain.ProxyMissingPort},
		{"port zero", "http://proxy:0", domain.ProxyInvalidPort},
		{"port above 65535", "http://proxy:65536", domain.ProxyInvalidPort},
		{"path", "http://proxy:3128/pac", domain.ProxyUnexpectedPath},
		{"query", "http://proxy:3128?x=1", domain.ProxyUnexpectedPath},
		{"fragment", "http://proxy:3128#x", domain.ProxyUnexpectedPath},
		{"non-numeric port", "http://proxy:abc", domain.ProxyMalformed},
		{"unclosed IPv6 bracket", "socks5://[::1:1080", domain.ProxyMalformed},
		{"invalid escape", "http://%zz:3128", domain.ProxyMalformed},
		{"bracketed non-IPv6", "socks5://[proxy]:1080", domain.ProxyMalformed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := domain.ParseProxy(tt.input)
			var proxyErr *domain.ProxyError
			assert.Assert(t, errors.As(err, &proxyErr), "expected *ProxyError, got %v", err)
			assert.Equal(t, proxyErr.Reason, tt.reason)
		})
	}
}

func TestProxy_StringRedactsPassword(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"with password", "socks5://alice:s3cret@127.0.0.1:1080", "socks5://alice:***@127.0.0.1:1080"},
		{"username only", "http://alice@proxy:3128", "http://alice@proxy:3128"},
		{"no credentials", "http://proxy:3128", "http://proxy:3128"},
		{"IPv6 host keeps brackets", "socks5://[::1]:1080", "socks5://[::1]:1080"},
		{"alias is shown canonically", "socks5h://127.0.0.1:1080", "socks5://127.0.0.1:1080"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p, err := domain.ParseProxy(tt.input)
			assert.NilError(t, err)
			assert.Equal(t, p.String(), tt.want)
		})
	}
}

func TestProxy_NeverLeaksPasswordWhenFormatted(t *testing.T) {
	t.Parallel()
	const password = "s3cret-Pa55"
	p, err := domain.ParseProxy("socks5://alice:" + password + "@127.0.0.1:1080")
	assert.NilError(t, err)

	type holder struct{ proxy domain.Proxy } // unexported field: fmt bypasses String()
	outputs := map[string]string{
		"%v":                      fmt.Sprintf("%v", p), //nolint:gocritic // the point is to exercise fmt, not String
		"%+v":                     fmt.Sprintf("%+v", p),
		"%#v":                     fmt.Sprintf("%#v", p),
		"%s":                      fmt.Sprintf("%s", p), //nolint:gocritic,staticcheck // the point is to exercise fmt, not String
		"%+v of pointer":          fmt.Sprintf("%+v", &p),
		"%+v in unexported field": fmt.Sprintf("%+v", holder{p}),
		"%#v in unexported field": fmt.Sprintf("%#v", holder{p}),
	}
	for format, out := range outputs {
		assert.Assert(t, !strings.Contains(out, password), "%s leaked the password: %s", format, out)
	}
}

func TestParseProxy_ErrorsNeverLeakPassword(t *testing.T) {
	t.Parallel()
	const password = "s3cret-Pa55"
	for _, input := range []string{
		"socks5://alice:" + password + "@127.0.0.1:abc", // malformed
		"socks5://alice:" + password + "@127.0.0.1:0",   // invalid port
		"socks5://alice:" + password + "@127.0.0.1",     // missing port
		"socks5://alice:" + password + "@:1080",         // missing host
		"ss://alice:" + password + "@127.0.0.1:1080",    // unsupported scheme
		"http://alice:" + password + "@proxy:3128/x",    // unexpected path
		"http://alice:" + password + "@[::1:3128",       // unclosed bracket
	} {
		_, err := domain.ParseProxy(input)
		assert.Assert(t, err != nil, "expected an error for %q", input)
		assert.Assert(t, !strings.Contains(err.Error(), password), "error leaked the password: %v", err)
		assert.Assert(t, !strings.Contains(fmt.Sprintf("%+v", err), password), "%%+v of error leaked the password")
	}
}

// FuzzParseProxy checks that ParseProxy never panics and that the redacted
// String form of any accepted proxy parses back to the same endpoint.
func FuzzParseProxy(f *testing.F) {
	for _, seed := range []string{
		"http://proxy:3128", "https://proxy.example.com:443", "socks5://127.0.0.1:1080",
		"SOCKS5H://[::1]:1080", "socks5://alice:s3cret@127.0.0.1:1080", "http://alice@proxy:3128/",
		"http://al%40ice:p%3Ass@proxy:3128", "socks5://[fe80::1%25eth0]:1080",
		"", "proxy:3128", "http://proxy", "http://proxy:0", "http://%zz:1", "socks5://[::1:1080",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		p, err := domain.ParseProxy(input)
		if err != nil {
			return
		}
		again, err := domain.ParseProxy(p.String())
		assert.NilError(t, err, "String() of %q produced an unparsable %q", input, p.String())
		assert.Equal(t, again.Scheme(), p.Scheme())
		assert.Equal(t, again.Host(), p.Host())
		assert.Equal(t, again.Port(), p.Port())
		assert.Equal(t, again.Username(), p.Username())
	})
}
