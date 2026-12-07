// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package egress

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sirupsen/logrus"
)

// forwarderStats counts what the UDP and ping forwarders did, so that a lost
// datagram or ping says where it was lost.
type forwarderStats struct {
	framesDropped   atomic.Int64 // frames to the Machine dropped: QEMU was not reading
	udpOpened       atomic.Int64 // sessions opened
	udpIdle         atomic.Int64 // sessions closed for being idle
	udpEvicted      atomic.Int64 // sessions closed to make room for a new one
	udpRefused      atomic.Int64 // datagrams answered with port unreachable
	udpDropped      atomic.Int64 // datagrams to the Machine the stack could not take
	udpHostDropped  atomic.Int64 // datagrams from the Machine not forwarded (Host Access, addresses)
	udpErrors       atomic.Int64 // sessions ended by an error
	pingsSent       atomic.Int64 // echo requests sent from the host
	pingsAnswered   atomic.Int64 // echo replies given to the Machine
	pingsUnanswered atomic.Int64 // echo requests that got no reply in time
	pingsDropped    atomic.Int64 // echo requests not sent: too many in flight
	pingErrors      atomic.Int64 // echo requests that could not be sent
}

// rateLog logs a warning of each kind at most once per interval, with how
// many were held back since, so that a Machine flooding the forwarders cannot
// flood the log.
type rateLog struct {
	now      func() time.Time
	interval time.Duration

	mu   sync.Mutex
	last map[string]time.Time
	held map[string]int
}

func newRateLog(now func() time.Time, interval time.Duration) *rateLog {
	return &rateLog{now: now, interval: interval, last: map[string]time.Time{}, held: map[string]int{}}
}

// warn logs msg under kind unless one of the same kind was logged less than
// the interval ago.
func (l *rateLog) warn(kind string, err error, format string, args ...any) {
	now := l.now()
	l.mu.Lock()
	if last, ok := l.last[kind]; ok && now.Sub(last) < l.interval {
		l.held[kind]++
		l.mu.Unlock()
		return
	}
	held := l.held[kind]
	l.last[kind] = now
	l.held[kind] = 0
	l.mu.Unlock()
	msg := fmt.Sprintf(format, args...)
	if held > 0 {
		msg = fmt.Sprintf("%s (%d more like it not logged)", msg, held)
	}
	logrus.WithError(err).Warn("egress: " + msg)
}
