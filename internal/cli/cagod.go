// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/client"
)

// connect returns a client for the Installation's cagod. When cagod is not
// running and StartCagod is set, it starts cagod in the background and waits
// until it answers; it warns on stderr when a running cagod is of another
// version than this cago.
func (c *cmdCtx) connect() (cagov1.CagoServiceClient, func(), error) {
	conn, err := client.Ensure(c.ctx, client.EnsureOptions{
		Connect:  c.env.Connect,
		Start:    c.env.StartCagod,
		Starting: func() { c.printf(c.env.Stderr, "%s\n", c.p.T("cagod.starting")) },
		Version:  c.env.Version,
		PIDFile:  c.env.CagodPIDFile,
	})
	if err != nil {
		return nil, nil, err
	}
	if m := conn.Mismatch; m != nil {
		c.printf(c.env.Stderr, "%s\n", c.p.T("cagod.version-mismatch", m.Version, m.Cagod, m.PIDFile))
	}
	return conn.Client, conn.Close, nil
}
