// SPDX-FileCopyrightText: Copyright The Lima Authors
// SPDX-License-Identifier: Apache-2.0

package portfwd

import (
	"context"
	"errors"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lima-vm/lima/v2/pkg/guestagent/api"
	"github.com/lima-vm/lima/v2/pkg/hostagent/events"
	"github.com/lima-vm/lima/v2/pkg/limatype"
	"github.com/lima-vm/lima/v2/pkg/limayaml"
	"gotest.tools/v3/assert"
)

// testForwarder returns a forwarder configured to disable TCP forwarding, followed
// by the catch-all rule that the host agent always appends last.
func testForwarder() *Forwarder {
	rules := []limatype.PortForward{
		{GuestPortRange: [2]int{1, 65535}, Proto: limatype.ProtoTCP, Ignore: true},
		{},
	}
	for i := range rules {
		limayaml.FillPortForwardDefaults(&rules[i], "", limatype.User{}, nil)
	}
	return &Forwarder{rules: rules}
}

// (Cago) A port the guest opens is forwarded automatically to the same host
// port; when that is taken, another free port is used and the event names it.
// A port the user mapped explicitly is not moved.
func TestOnEventMovesAutomaticForwardsOffTakenPorts(t *testing.T) {
	var lc net.ListenConfig
	taken, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	assert.NilError(t, err)
	defer taken.Close()
	_, portStr, _ := net.SplitHostPort(taken.Addr().String())
	port, _ := strconv.Atoi(portStr)

	forwardings := func(explicit bool) []*events.PortForwardEvent {
		var rules []limatype.PortForward
		if explicit {
			rules = append(rules, limatype.PortForward{GuestPort: port, HostPort: port})
		}
		rules = append(rules, limatype.PortForward{}) // the catch-all rule the host agent appends
		for i := range rules {
			limayaml.FillPortForwardDefaults(&rules[i], "", limatype.User{}, nil)
		}
		got := make(chan *events.PortForwardEvent, 4)
		fw := NewPortForwarder(rules, false, false, func(ev *events.PortForwardEvent) { got <- ev })
		defer fw.Close()
		dial := func(context.Context, string, string) (net.Conn, error) { return nil, errors.New("no dial") }
		fw.OnEvent(t.Context(), dial, &api.Event{AddedLocalPorts: []*api.IPPort{{Protocol: "tcp", Ip: "0.0.0.0", Port: int32(port)}}})
		var evs []*events.PortForwardEvent
		for {
			select {
			case ev := <-got:
				evs = append(evs, ev)
			case <-time.After(500 * time.Millisecond):
				return evs
			}
		}
	}

	evs := forwardings(false)
	assert.Equal(t, len(evs), 1)
	assert.Equal(t, evs[0].Type, events.PortForwardEventForwarding)
	assert.Assert(t, evs[0].HostAddr != taken.Addr().String() && strings.HasPrefix(evs[0].HostAddr, "127.0.0.1:"), evs[0].HostAddr)

	evs = forwardings(true)
	assert.Equal(t, len(evs), 1)
	assert.Equal(t, evs[0].Type, events.PortForwardEventFailed, "an explicit mapping fails visibly instead")
	assert.Equal(t, evs[0].HostAddr, taken.Addr().String())
}

func TestForwardingAddressesRejectsUnknownProto(t *testing.T) {
	fw := testForwarder()
	for _, proto := range []string{"tcp6", "TCP", "any", ""} {
		hostAddr, _ := fw.forwardingAddresses(&api.IPPort{Ip: "127.0.0.1", Port: 8080, Protocol: proto})
		assert.Equal(t, hostAddr, "", "proto %#q", proto)
	}
}

func TestForwardingAddressesHonorsIgnoredProto(t *testing.T) {
	fw := testForwarder()
	tcpAddr, _ := fw.forwardingAddresses(&api.IPPort{Ip: "127.0.0.1", Port: 8080, Protocol: limatype.ProtoTCP})
	assert.Equal(t, tcpAddr, "")
	udpAddr, _ := fw.forwardingAddresses(&api.IPPort{Ip: "127.0.0.1", Port: 8080, Protocol: limatype.ProtoUDP})
	assert.Equal(t, udpAddr, "127.0.0.1:8080")
}

// ignoreAllForwarder returns a forwarder built from the catch-all rule that the documentation
// gives for disabling port forwarding, followed by the catch-all rule that the host agent always
// appends last.
func ignoreAllForwarder(guestIPMustBeZero *bool) *Forwarder {
	rules := []limatype.PortForward{
		{GuestIP: net.IPv4zero, GuestIPMustBeZero: guestIPMustBeZero, Proto: limatype.ProtoAny, Ignore: true},
		{},
	}
	for i := range rules {
		limayaml.FillPortForwardDefaults(&rules[i], "", limatype.User{}, nil)
	}
	return &Forwarder{rules: rules}
}

func TestForwardingAddressesIgnoresAllPorts(t *testing.T) {
	fw := ignoreAllForwarder(new(false))
	for _, ip := range []string{"0.0.0.0", "127.0.0.1", "::1", "192.168.5.15"} {
		for _, proto := range []string{limatype.ProtoTCP, limatype.ProtoUDP} {
			hostAddr, _ := fw.forwardingAddresses(&api.IPPort{Ip: ip, Port: 8080, Protocol: proto})
			assert.Equal(t, hostAddr, "", "guestIP %#q, proto %#q", ip, proto)
		}
	}
	// Leaving guestIPMustBeZero unset is not equivalent: it defaults to true when guestIP is
	// 0.0.0.0, so the rule no longer matches ports bound to a specific address in the guest.
	fw = ignoreAllForwarder(nil)
	hostAddr, _ := fw.forwardingAddresses(&api.IPPort{Ip: "127.0.0.1", Port: 8080, Protocol: limatype.ProtoTCP})
	assert.Equal(t, hostAddr, "127.0.0.1:8080")
}
