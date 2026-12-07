// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package egress

import (
	"time"

	"github.com/sirupsen/logrus"
)

// options are the forwarders' clock, limits, Pinger and log; tests set them
// (export_test.go), New fills in the rest.
type options struct {
	now            func() time.Time
	pinger         Pinger
	udpIdle        time.Duration
	udpMaxSessions int
	pingTimeout    time.Duration
	log            *logrus.Logger
}

func (o options) withDefaults() options {
	if o.now == nil {
		o.now = time.Now
	}
	if o.pinger == nil {
		o.pinger = hostPinger{}
	}
	if o.udpIdle == 0 {
		o.udpIdle = udpIdleTimeout
	}
	if o.udpMaxSessions == 0 {
		o.udpMaxSessions = udpMaxSessions
	}
	if o.pingTimeout == 0 {
		o.pingTimeout = pingTimeout
	}
	if o.log == nil {
		o.log = logrus.StandardLogger()
	}
	return o
}
