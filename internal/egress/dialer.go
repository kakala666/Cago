// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package egress

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"golang.org/x/net/proxy"

	"github.com/kakala666/cago/internal/domain"
)

// ErrOffline is the error of every connection of an Offline Machine.
var ErrOffline = errors.New("the machine is offline")

// Offline is the Dialer of the Offline mode: it connects nowhere.
var Offline Dialer = offline{}

type offline struct{}

func (offline) DialContext(context.Context, string, string) (net.Conn, error) {
	return nil, ErrOffline
}

// ProxyDialer returns the Dialer of the Proxy mode: every connection goes
// through p, which also resolves the destination's name. When p cannot be
// reached the connection fails; it never falls back to a direct one.
// password is p's, kept apart from p because configuration never holds it.
func ProxyDialer(p domain.Proxy, password string) (Dialer, error) {
	return ProxyDialerWithTLS(p, password, nil)
}

// ProxyDialerWithTLS is ProxyDialer with the TLS configuration used to reach
// an https proxy (nil: the system's roots).
func ProxyDialerWithTLS(p domain.Proxy, password string, tlsConfig *tls.Config) (Dialer, error) {
	addr := net.JoinHostPort(p.Host(), strconv.Itoa(int(p.Port())))
	switch p.Scheme() {
	case domain.ProxyHTTP, domain.ProxyHTTPS:
		d := &connectDialer{addr: addr, user: p.Username(), password: password}
		if p.Scheme() == domain.ProxyHTTPS {
			if tlsConfig == nil {
				tlsConfig = &tls.Config{MinVersion: tls.VersionTLS12}
			}
			tlsConfig = tlsConfig.Clone()
			if tlsConfig.ServerName == "" {
				tlsConfig.ServerName = p.Host()
			}
			d.tls = tlsConfig
		}
		return d, nil
	case domain.ProxySOCKS5:
		var auth *proxy.Auth
		if p.Username() != "" {
			auth = &proxy.Auth{User: p.Username(), Password: password}
		}
		d, err := proxy.SOCKS5("tcp", addr, auth, &net.Dialer{})
		if err != nil {
			return nil, err
		}
		cd, ok := d.(proxy.ContextDialer)
		if !ok {
			return nil, errors.New("SOCKS5 dialer without DialContext")
		}
		return cd, nil
	default:
		return nil, fmt.Errorf("unsupported proxy scheme %q", p.Scheme())
	}
}

// connectDialer tunnels through an HTTP proxy with CONNECT, over TLS to the
// proxy itself when tls is set.
type connectDialer struct {
	addr     string
	user     string
	password string
	tls      *tls.Config
}

func (d *connectDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	if network != "tcp" {
		return nil, fmt.Errorf("an HTTP proxy cannot carry %s", network)
	}
	var conn net.Conn
	var err error
	if d.tls != nil {
		td := &tls.Dialer{Config: d.tls}
		conn, err = td.DialContext(ctx, "tcp", d.addr)
	} else {
		var nd net.Dialer
		conn, err = nd.DialContext(ctx, "tcp", d.addr)
	}
	if err != nil {
		return nil, fmt.Errorf("proxy %s: %w", d.addr, err)
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	req := &http.Request{
		Method: http.MethodConnect,
		URL:    &url.URL{Opaque: address},
		Host:   address,
		Header: http.Header{},
	}
	if d.user != "" {
		creds := base64.StdEncoding.EncodeToString([]byte(d.user + ":" + d.password))
		req.Header.Set("Proxy-Authorization", "Basic "+creds)
	}
	if err := req.Write(conn); err != nil {
		conn.Close()
		return nil, fmt.Errorf("proxy %s: %w", d.addr, err)
	}
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, req)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("proxy %s: %w", d.addr, err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		conn.Close()
		return nil, fmt.Errorf("proxy %s refused CONNECT %s: %s", d.addr, address, resp.Status)
	}
	_ = conn.SetDeadline(time.Time{})
	// What the destination sent right after the response (an SSH banner,
	// say) may already be in br.
	return &bufferedConn{Conn: conn, r: io.MultiReader(br, conn)}, nil
}

type bufferedConn struct {
	net.Conn
	r io.Reader
}

func (c *bufferedConn) Read(p []byte) (int, error) { return c.r.Read(p) }

// CloseWrite half-closes when the connection to the proxy can.
func (c *bufferedConn) CloseWrite() error {
	if cw, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}
	return c.Close()
}
