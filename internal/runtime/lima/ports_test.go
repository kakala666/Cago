// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package lima

import (
	"strings"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/app"
)

// The host agent's event log, as Lima writes it: one JSON event per line.
const eventLog = `{"time":"2026-12-05T14:43:40Z","status":{"sshLocalPort":40971}}
{"time":"2026-12-05T14:43:51Z","status":{"portForward":{"type":"not-forwarding","protocol":"tcp","guestAddr":"0.0.0.0:22"}}}
{"time":"2026-12-05T14:43:52Z","status":{"portForward":{"type":"forwarding","protocol":"tcp","guestAddr":"0.0.0.0:3000","hostAddr":"127.0.0.1:52011"}}}
{"time":"2026-12-05T14:43:52Z","status":{"portForward":{"type":"forwarding","protocol":"tcp","guestAddr":"0.0.0.0:8080","hostAddr":"127.0.0.1:8080"}}}
{"time":"2026-12-05T14:43:53Z","status":{"portForward":{"type":"failed","protocol":"tcp","guestAddr":"0.0.0.0:5432","hostAddr":"127.0.0.1:15432","error":"listen tcp 127.0.0.1:15432: bind: address already in use"}}}
{"time":"2026-12-05T14:43:53Z","status":{"running":true,"sshLocalPort":40971}}
{"time":"2026-12-05T14:50:00Z","status":{"portForward":{"type":"stopping","protocol":"tcp","guestAddr":"0.0.0.0:8080","hostAddr":"127.0.0.1:8080"}}}
not json at all
`

func TestPortsFromEvents(t *testing.T) {
	t.Parallel()
	got := portsFromEvents(strings.NewReader(eventLog))
	assert.DeepEqual(t, got, []app.PortStatus{
		{Protocol: "tcp", Guest: "0.0.0.0:3000", Host: "127.0.0.1:52011"}, // moved off a taken port
		{Protocol: "tcp", Guest: "0.0.0.0:5432", Host: "127.0.0.1:15432", Error: "listen tcp 127.0.0.1:15432: bind: address already in use"},
		// 8080 stopped (the guest closed it); 22 was never forwarded.
	})
}

func TestPortsFromEventsOfANewBoot(t *testing.T) {
	t.Parallel()
	assert.Equal(t, len(portsFromEvents(strings.NewReader(""))), 0)
}
