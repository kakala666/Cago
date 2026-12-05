// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package egress_test

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/egress"
)

// echoServer accepts connections on the host and echoes them.
func echoServer(t *testing.T) string {
	t.Helper()
	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	assert.NilError(t, err)
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() { _, _ = io.Copy(c, c); c.Close() }()
		}
	}()
	return ln.Addr().String()
}

// targets records the destinations a test proxy was asked for, and connects
// every one of them to the echo server: the names must reach the proxy
// unresolved.
type targets struct {
	mu   sync.Mutex
	seen []string
	echo string
}

func (r *targets) connect(ctx context.Context, dest string) (net.Conn, error) {
	r.mu.Lock()
	r.seen = append(r.seen, dest)
	r.mu.Unlock()
	var d net.Dialer
	return d.DialContext(ctx, "tcp", r.echo)
}

func (r *targets) list() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.seen...)
}

// connectProxy is an HTTP CONNECT proxy that requires user alice, password s3cret.
func connectProxy(r *targets) http.Handler {
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte("alice:s3cret"))
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodConnect {
			http.Error(w, "CONNECT only", http.StatusMethodNotAllowed)
			return
		}
		if req.Header.Get("Proxy-Authorization") != want {
			w.Header().Set("Proxy-Authenticate", `Basic realm="test"`)
			w.WriteHeader(http.StatusProxyAuthRequired)
			return
		}
		out, err := r.connect(req.Context(), req.Host)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		in, buf, err := http.NewResponseController(w).Hijack()
		if err != nil {
			out.Close()
			return
		}
		go func() { _, _ = io.Copy(out, buf); out.Close() }()
		_, _ = io.Copy(in, out)
		in.Close()
	})
}

func certPool(srv *httptest.Server) *x509.CertPool {
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	return pool
}

func proxyAt(t *testing.T, rawURL string) domain.Proxy {
	t.Helper()
	p, err := domain.ParseProxy(rawURL)
	assert.NilError(t, err)
	return p
}

func dialThrough(t *testing.T, d egress.Dialer, address string) (net.Conn, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	return d.DialContext(ctx, "tcp", address)
}

func TestProxyDialer_HTTPConnect(t *testing.T) {
	t.Parallel()
	r := &targets{echo: echoServer(t)}
	srv := httptest.NewServer(connectProxy(r))
	t.Cleanup(srv.Close)
	u := "http://alice@" + srv.Listener.Addr().String()

	d, err := egress.ProxyDialer(proxyAt(t, u), "s3cret")
	assert.NilError(t, err)
	c, err := dialThrough(t, d, "example.test:443")
	assert.NilError(t, err)
	defer c.Close()
	roundTrip(t, c, "through the CONNECT tunnel")
	assert.DeepEqual(t, r.list(), []string{"example.test:443"})

	d, err = egress.ProxyDialer(proxyAt(t, u), "wrong")
	assert.NilError(t, err)
	_, err = dialThrough(t, d, "example.test:443")
	assert.ErrorContains(t, err, "407")
}

func TestProxyDialer_HTTPS(t *testing.T) {
	t.Parallel()
	r := &targets{echo: echoServer(t)}
	srv := httptest.NewTLSServer(connectProxy(r))
	t.Cleanup(srv.Close)
	p := proxyAt(t, "https://alice@"+srv.Listener.Addr().String())

	d, err := egress.ProxyDialerWithTLS(p, "s3cret", &tls.Config{RootCAs: certPool(srv), MinVersion: tls.VersionTLS12})
	assert.NilError(t, err)
	c, err := dialThrough(t, d, "example.test:443")
	assert.NilError(t, err)
	defer c.Close()
	roundTrip(t, c, "TLS to the proxy, then CONNECT")
	assert.DeepEqual(t, r.list(), []string{"example.test:443"})
}

func TestProxyDialer_SOCKS5(t *testing.T) {
	t.Parallel()
	r := &targets{echo: echoServer(t)}
	addr := socks5Server(t, r, "alice", "s3cret")

	d, err := egress.ProxyDialer(proxyAt(t, "socks5://alice@"+addr), "s3cret")
	assert.NilError(t, err)
	c, err := dialThrough(t, d, "example.test:443")
	assert.NilError(t, err)
	defer c.Close()
	roundTrip(t, c, "through SOCKS5")
	assert.DeepEqual(t, r.list(), []string{"example.test:443"}) // the proxy resolves the name, not the host

	d, err = egress.ProxyDialer(proxyAt(t, "socks5://alice@"+addr), "wrong")
	assert.NilError(t, err)
	_, err = dialThrough(t, d, "example.test:443")
	assert.Assert(t, err != nil, "a rejected login fails")
}

// A proxy that cannot be reached fails the connection; it never falls back
// to a direct one (ADR-0003).
func TestProxyDialer_UnreachableProxyFails(t *testing.T) {
	t.Parallel()
	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	assert.NilError(t, err)
	addr := ln.Addr().String()
	ln.Close() // nothing listens there any more
	echo := echoServer(t)

	for _, scheme := range []string{"http", "socks5"} {
		d, err := egress.ProxyDialer(proxyAt(t, scheme+"://"+addr), "")
		assert.NilError(t, err)
		_, err = dialThrough(t, d, echo)
		assert.Assert(t, err != nil, "%s: must fail, not connect directly", scheme)
	}
}

func TestOfflineDialerRefusesEverything(t *testing.T) {
	t.Parallel()
	_, err := dialThrough(t, egress.Offline, echoServer(t))
	assert.Assert(t, errors.Is(err, egress.ErrOffline), "%v", err)
}

// socks5Server is a minimal SOCKS5 server (RFC 1928, with RFC 1929
// username/password) supporting CONNECT.
func socks5Server(t *testing.T, r *targets, user, password string) string {
	t.Helper()
	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	assert.NilError(t, err)
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go serveSOCKS5(t.Context(), c, r, user, password)
		}
	}()
	return ln.Addr().String()
}

func serveSOCKS5(ctx context.Context, c net.Conn, r *targets, user, password string) {
	defer c.Close()
	br := bufio.NewReader(c)
	head := make([]byte, 2)
	if _, err := io.ReadFull(br, head); err != nil || head[0] != 5 {
		return
	}
	if _, err := io.ReadFull(br, make([]byte, head[1])); err != nil {
		return
	}
	_, _ = c.Write([]byte{5, 2}) // username/password
	auth := make([]byte, 2)
	if _, err := io.ReadFull(br, auth); err != nil {
		return
	}
	u := make([]byte, auth[1])
	_, _ = io.ReadFull(br, u)
	plen, _ := br.ReadByte()
	p := make([]byte, plen)
	_, _ = io.ReadFull(br, p)
	if string(u) != user || string(p) != password {
		_, _ = c.Write([]byte{1, 1})
		return
	}
	_, _ = c.Write([]byte{1, 0})
	req := make([]byte, 4)
	if _, err := io.ReadFull(br, req); err != nil || req[1] != 1 {
		return
	}
	var host string
	switch req[3] {
	case 1:
		ip := make([]byte, 4)
		_, _ = io.ReadFull(br, ip)
		host = net.IP(ip).String()
	case 3:
		n, _ := br.ReadByte()
		name := make([]byte, n)
		_, _ = io.ReadFull(br, name)
		host = string(name)
	default:
		return
	}
	portBytes := make([]byte, 2)
	_, _ = io.ReadFull(br, portBytes)
	dest := net.JoinHostPort(host, strconv.Itoa(int(binary.BigEndian.Uint16(portBytes))))
	out, err := r.connect(ctx, dest)
	if err != nil {
		_, _ = c.Write([]byte{5, 5, 0, 1, 0, 0, 0, 0, 0, 0})
		return
	}
	defer out.Close()
	_, _ = c.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0})
	go func() { _, _ = io.Copy(out, br); out.Close() }()
	_, _ = io.Copy(c, out)
}
