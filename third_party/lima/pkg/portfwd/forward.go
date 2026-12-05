// SPDX-FileCopyrightText: Copyright The Lima Authors
// SPDX-License-Identifier: Apache-2.0

package portfwd

import (
	"context"
	"net"
	"strings"

	"github.com/lima-vm/lima/v2/pkg/guestagent/api"
	"github.com/lima-vm/lima/v2/pkg/hostagent/events"
	"github.com/lima-vm/lima/v2/pkg/limatype"
	"github.com/lima-vm/lima/v2/pkg/limayaml"
	"github.com/sirupsen/logrus"
)

var IPv4loopback1 = limayaml.IPv4loopback1

type Forwarder struct {
	rules             []limatype.PortForward
	ignoreTCP         bool
	ignoreUDP         bool
	closableListeners *ClosableListeners
	onEvent           func(*events.PortForwardEvent)
}

func NewPortForwarder(rules []limatype.PortForward, ignoreTCP, ignoreUDP bool, onEvent func(*events.PortForwardEvent)) *Forwarder {
	return &Forwarder{
		rules:             rules,
		ignoreTCP:         ignoreTCP,
		ignoreUDP:         ignoreUDP,
		closableListeners: NewClosableListener(),
		onEvent:           onEvent,
	}
}

func (fw *Forwarder) emitEvent(ev *events.PortForwardEvent) {
	if fw.onEvent != nil {
		fw.onEvent(ev)
	}
}

func (fw *Forwarder) Close() error {
	return fw.closableListeners.Close()
}

func (fw *Forwarder) ForwardStatic(ctx context.Context, dialContext func(ctx context.Context, network string, addr string) (net.Conn, error), protocol, hostAddr, guestAddr string) {
	fw.closableListeners.Forward(ctx, dialContext, protocol, hostAddr, guestAddr)
}

func (fw *Forwarder) OnEvent(ctx context.Context, dialContext func(ctx context.Context, network string, addr string) (net.Conn, error), ev *api.Event) {
	for _, f := range ev.AddedLocalPorts {
		// Before forwarding, check if any static rule matches this port otherwise it will be forwarded twice and cause a port conflict
		if fw.isPortStaticallyForwarded(f) {
			continue
		}
		rule, local, remote := fw.forwardingRule(f)
		if local == "" {
			if !fw.ignoreTCP && f.Protocol == "tcp" {
				logrus.Infof("Not forwarding TCP %s", remote)
				fw.emitEvent(&events.PortForwardEvent{
					Type:      events.PortForwardEventNotForwarding,
					Protocol:  f.Protocol,
					GuestAddr: remote,
				})
			}
			if !fw.ignoreUDP && f.Protocol == "udp" {
				logrus.Infof("Not forwarding UDP %s", remote)
				fw.emitEvent(&events.PortForwardEvent{
					Type:      events.PortForwardEventNotForwarding,
					Protocol:  f.Protocol,
					GuestAddr: remote,
				})
			}
			continue
		}
		if f.Protocol == limatype.ProtoTCP && rule != nil && rule.HostSocket == "" {
			fw.forwardTCP(ctx, dialContext, rule, local, remote)
			continue
		}
		logrus.Infof("Forwarding %s from %s to %s", strings.ToUpper(f.Protocol), remote, local)
		fw.emitEvent(&events.PortForwardEvent{
			Type:      events.PortForwardEventForwarding,
			Protocol:  f.Protocol,
			GuestAddr: remote,
			HostAddr:  local,
		})
		fw.closableListeners.Forward(ctx, dialContext, f.Protocol, local, remote)
	}
	for _, f := range ev.RemovedLocalPorts {
		local, remote := fw.forwardingAddresses(f)
		if local == "" {
			continue
		}
		fw.emitEvent(&events.PortForwardEvent{
			Type:      events.PortForwardEventStopping,
			Protocol:  f.Protocol,
			GuestAddr: remote,
			HostAddr:  local,
		})
		fw.closableListeners.Remove(ctx, f.Protocol, local, remote)
		logrus.Debugf("Port forwarding closed proto:%s host:%s guest:%s", f.Protocol, local, remote)
	}
}

// forwardTCP (Cago) forwards a TCP port and reports it once the host side
// listens. A rule covering a range of ports (automatic forwarding, by default
// to the same port number) moves to another free port when that one is
// taken, so Machines and host programs using the same port do not collide; a
// rule for one port (an explicit mapping) fails visibly instead.
func (fw *Forwarder) forwardTCP(ctx context.Context, dialContext func(ctx context.Context, network string, addr string) (net.Conn, error), rule *limatype.PortForward, local, remote string) {
	anyPort := rule.GuestPortRange[0] != rule.GuestPortRange[1]
	go fw.closableListeners.forwardTCPWith(ctx, dialContext, local, remote, anyPort, func(actual string, err error) {
		if err != nil {
			fw.emitEvent(&events.PortForwardEvent{
				Type:      events.PortForwardEventFailed,
				Protocol:  limatype.ProtoTCP,
				GuestAddr: remote,
				HostAddr:  local,
				Error:     err.Error(),
			})
			return
		}
		if actual != local {
			logrus.Infof("Host address %s is in use; forwarding TCP from %s to %s instead", local, remote, actual)
		} else {
			logrus.Infof("Forwarding TCP from %s to %s", remote, actual)
		}
		fw.emitEvent(&events.PortForwardEvent{
			Type:      events.PortForwardEventForwarding,
			Protocol:  limatype.ProtoTCP,
			GuestAddr: remote,
			HostAddr:  actual,
		})
	})
}

func (fw *Forwarder) forwardingAddresses(guest *api.IPPort) (hostAddr, guestAddr string) {
	_, hostAddr, guestAddr = fw.forwardingRule(guest)
	return hostAddr, guestAddr
}

// forwardingRule returns the rule forwarding guest, if any, with the addresses.
func (fw *Forwarder) forwardingRule(guest *api.IPPort) (rule *limatype.PortForward, hostAddr, guestAddr string) {
	// rule.Proto is limited to tcp, udp and any by limayaml validation, and the guest
	// agent only ever reports tcp or udp. Without this check any other value would
	// match none of the rules that name a protocol, so it would skip an `ignore` rule
	// and then be forwarded by the catch-all rule the caller appends last.
	if guest.Protocol != limatype.ProtoTCP && guest.Protocol != limatype.ProtoUDP {
		logrus.Debugf("Not forwarding %s: unsupported protocol %#q", guest.HostString(), guest.Protocol)
		return nil, "", guest.HostString()
	}
	guestIP := net.ParseIP(guest.Ip)
	for i := range fw.rules {
		rule := &fw.rules[i]
		if rule.GuestSocket != "" {
			continue
		}
		if rule.Proto != limatype.ProtoAny && rule.Proto != guest.Protocol {
			continue
		}
		if guest.Port < int32(rule.GuestPortRange[0]) || guest.Port > int32(rule.GuestPortRange[1]) {
			continue
		}
		switch {
		case guestIP.IsUnspecified():
		case guestIP.Equal(rule.GuestIP):
		case guestIP.Equal(net.IPv6loopback) && rule.GuestIP.Equal(IPv4loopback1):
		case rule.GuestIP.IsUnspecified() && !*rule.GuestIPMustBeZero:
			// When GuestIPMustBeZero is true, then 0.0.0.0 must be an exact match, which is already
			// handled above by the guestIP.IsUnspecified() condition.
		default:
			continue
		}
		if rule.Ignore {
			if guestIP.IsUnspecified() && !rule.GuestIP.IsUnspecified() {
				continue
			}
			break
		}
		return rule, hostAddress(*rule, guest), guest.HostString()
	}
	return nil, "", guest.HostString()
}

func (fw *Forwarder) isPortStaticallyForwarded(guest *api.IPPort) bool {
	for _, rule := range fw.rules {
		if !rule.Static {
			continue
		}
		if guest.Port >= int32(rule.GuestPortRange[0]) && guest.Port <= int32(rule.GuestPortRange[1]) {
			return true
		}
	}
	return false
}

func hostAddress(rule limatype.PortForward, guest *api.IPPort) string {
	if rule.HostSocket != "" {
		return rule.HostSocket
	}
	host := &api.IPPort{Ip: rule.HostIP.String()}
	if guest.Port == 0 {
		// guest is a socket
		host.Port = int32(rule.HostPort)
	} else {
		host.Port = guest.Port + int32(rule.HostPortRange[0]-rule.GuestPortRange[0])
	}
	return host.HostString()
}
