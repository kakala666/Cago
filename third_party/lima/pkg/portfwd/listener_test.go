// SPDX-FileCopyrightText: Copyright The Lima Authors
// SPDX-License-Identifier: Apache-2.0

package portfwd

import (
	"context"
	"errors"
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/lima-vm/lima/v2/pkg/freeport"
	"gotest.tools/v3/assert"
)

func hasUDPListener(p *ClosableListeners, k string) bool {
	p.udpListenersRW.Lock()
	defer p.udpListenersRW.Unlock()
	_, ok := p.udpListeners[k]
	return ok
}

func waitUDPListener(p *ClosableListeners, k string) bool {
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if hasUDPListener(p, k) {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return false
}

// (Cago) An automatic forward whose host port is taken, by the host or by
// another VM, listens on another free port of the same host IP instead of
// not forwarding at all, and reports the address it chose.
func TestForwardTCPAnyPortFallsBackWhenTaken(t *testing.T) {
	t.Run("by a host program", func(t *testing.T) {
		var lc net.ListenConfig
		taken, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
		assert.NilError(t, err)
		defer taken.Close()
		testFallback(t, taken)
	})
	// On Windows this used to "succeed" on the same port (SO_REUSEADDR).
	t.Run("by another VM's forwarder", func(t *testing.T) {
		taken, err := NewClosableListener().listenConfig.Listen(t.Context(), "tcp", "127.0.0.1:0")
		assert.NilError(t, err)
		defer taken.Close()
		testFallback(t, taken)
	})
}

func testFallback(t *testing.T, taken net.Listener) {
	t.Helper()
	hostAddress := taken.Addr().String()
	guestAddress := "127.0.0.1:3000"

	p := NewClosableListener()
	defer p.Close()
	dialContext := func(_ context.Context, _, _ string) (net.Conn, error) {
		return nil, errors.New("dial is not expected in this test")
	}

	bound := make(chan string, 1)
	go p.forwardTCPAnyPort(t.Context(), dialContext, hostAddress, guestAddress, func(addr string, _ error) { bound <- addr })

	var got string
	select {
	case got = <-bound:
	case <-time.After(5 * time.Second):
		assert.Assert(t, false, "timed out waiting for the listener")
	}
	host, port, err := net.SplitHostPort(got)
	assert.NilError(t, err)
	assert.Equal(t, host, "127.0.0.1")
	assert.Assert(t, got != hostAddress && port != "0", got)

	var d net.Dialer
	conn, err := d.DialContext(t.Context(), "tcp", got)
	assert.NilError(t, err, "the fallback port accepts connections")
	conn.Close()

	// Removing the forward by its original addresses closes the fallback listener.
	p.Remove(t.Context(), "tcp", hostAddress, guestAddress)
	deadline := time.Now().Add(5 * time.Second)
	for {
		c, err := d.DialContext(t.Context(), "tcp", got)
		if err != nil {
			break
		}
		c.Close()
		assert.Assert(t, time.Now().Before(deadline), "fallback listener still open after Remove")
		time.Sleep(10 * time.Millisecond)
	}
}

// A guest can report a port it has already reported, e.g. after the guest agent
// reconnects. The duplicate has to be a no-op, not a teardown of the live listener.
func TestForwardUDPDuplicateKeepsListener(t *testing.T) {
	port, err := freeport.UDP()
	assert.NilError(t, err)
	hostAddress := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	guestAddress := "127.0.0.1:60000"
	k := key("udp", hostAddress, guestAddress)

	p := NewClosableListener()
	defer p.Close()

	dialContext := func(_ context.Context, _, _ string) (net.Conn, error) {
		return nil, errors.New("dial is not expected in this test")
	}

	served := make(chan struct{})
	go func() {
		defer close(served)
		p.forwardUDP(t.Context(), dialContext, hostAddress, guestAddress)
	}()
	assert.Assert(t, waitUDPListener(p, k), "timed out waiting for the UDP listener to be registered")

	p.forwardUDP(t.Context(), dialContext, hostAddress, guestAddress)

	assert.Assert(t, hasUDPListener(p, k), "duplicate forward closed the existing listener")
	select {
	case <-served:
		assert.Assert(t, false, "duplicate forward stopped the running listener")
	case <-time.After(100 * time.Millisecond):
	}
}
