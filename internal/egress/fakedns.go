// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package egress

import (
	"encoding/binary"
	"net"
	"strings"
	"sync"

	"github.com/miekg/dns"
	"gvisor.dev/gvisor/pkg/tcpip"
)

// Stand-in addresses come from 198.18.0.0/15, reserved for benchmarking
// (RFC 2544), so they never collide with a real destination.
const (
	fakeBase = 198<<24 | 18<<16
	fakeSize = 1 << 17
)

// fakeIPs gives each name the Machine looks up a stand-in IPv4 address, and
// turns the address back into the name when the Machine connects to it.
// Once all addresses are used, the oldest are given out again.
type fakeIPs struct {
	mu     sync.Mutex
	next   uint32
	byName map[string]uint32
	byIP   map[uint32]string
}

func newFakeIPs() *fakeIPs {
	return &fakeIPs{next: 1, byName: map[string]uint32{}, byIP: map[uint32]string{}}
}

// canonicalName lowercases a DNS name and drops the final dot.
func canonicalName(name string) string {
	return strings.TrimSuffix(strings.ToLower(name), ".")
}

func (f *fakeIPs) ipFor(name string) net.IP {
	name = canonicalName(name)
	f.mu.Lock()
	defer f.mu.Unlock()
	n, ok := f.byName[name]
	if !ok {
		n = f.next
		f.next = f.next%(fakeSize-2) + 1 // skip the network and broadcast addresses
		if old, used := f.byIP[n]; used {
			delete(f.byName, old)
		}
		f.byName[name] = n
		f.byIP[n] = name
	}
	ip := make(net.IP, 4)
	binary.BigEndian.PutUint32(ip, fakeBase+n)
	return ip
}

// nameFor tells whether addr is a stand-in address (fake) and, if a name
// was given it (known), which. A nil fakeIPs has no stand-ins.
func (f *fakeIPs) nameFor(addr tcpip.Address) (name string, fake, known bool) {
	if f == nil || addr.Len() != 4 {
		return "", false, false
	}
	b := addr.As4()
	ip := binary.BigEndian.Uint32(b[:])
	if ip < fakeBase || ip >= fakeBase+fakeSize {
		return "", false, false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	name, known = f.byIP[ip-fakeBase]
	return name, true, known
}

// dnsHandler answers the Machine's DNS queries outside the Direct mode
// without asking anyone: A with a stand-in address (Proxy), AAAA with none,
// everything else refused. Offline, everything is refused.
type dnsHandler struct {
	fake *fakeIPs // nil: offline
}

func (h dnsHandler) ServeDNS(w dns.ResponseWriter, r *dns.Msg) {
	m := new(dns.Msg)
	m.SetReply(r)
	m.RecursionAvailable = true
	if h.fake == nil || len(r.Question) != 1 {
		m.Rcode = dns.RcodeRefused
		_ = w.WriteMsg(m)
		return
	}
	q := r.Question[0]
	switch q.Qtype {
	case dns.TypeA:
		m.Answer = append(m.Answer, &dns.A{
			Hdr: dns.RR_Header{Name: q.Name, Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 60},
			A:   h.fake.ipFor(q.Name),
		})
	case dns.TypeAAAA:
		// No answer: the stand-ins are IPv4, and the Machine has no IPv6.
	default:
		m.Rcode = dns.RcodeRefused
	}
	_ = w.WriteMsg(m)
}
