// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
)

// Cagod is a cagod the CLI started in the background.
type Cagod struct {
	// Log is the file cagod logs to, set even when starting it failed.
	Log string
	// Exited receives why cagod exited, if it does; nil if that is not known.
	Exited <-chan error
}

// How long a cagod started by the CLI has to become ready, and how often the
// CLI checks.
const (
	cagodStartTimeout = 30 * time.Second
	cagodPollInterval = 100 * time.Millisecond
)

// connect returns a client for the Installation's cagod. When cagod is not
// running and StartCagod is set, it starts cagod in the background and waits
// until it answers.
func (c *cmdCtx) connect() (cagov1.CagoServiceClient, func(), error) {
	client, closeConn, err := c.env.Connect(c.ctx)
	if err != nil || c.env.StartCagod == nil {
		return client, closeConn, err
	}
	v, err := client.GetVersion(c.ctx, &cagov1.GetVersionRequest{})
	if status.Code(err) != codes.Unavailable {
		if err == nil {
			c.checkVersion(v.GetCago())
		}
		return client, closeConn, nil
	}
	closeConn()
	return c.startCagod()
}

func (c *cmdCtx) startCagod() (cagov1.CagoServiceClient, func(), error) {
	c.printf(c.env.Stderr, "%s\n", c.p.T("cagod.starting"))
	d, err := c.env.StartCagod(c.ctx)
	if err != nil {
		return nil, nil, &localizedError{key: "error.cagod-start", args: []any{err, d.Log}}
	}
	ctx, cancel := context.WithTimeout(c.ctx, cagodStartTimeout)
	defer cancel()
	tick := time.NewTicker(cagodPollInterval)
	defer tick.Stop()
	for {
		if client, closeConn, ok := c.probe(ctx); ok {
			return client, closeConn, nil
		}
		select {
		case <-tick.C:
		case <-ctx.Done():
			if err := c.ctx.Err(); err != nil {
				return nil, nil, err
			}
			return nil, nil, &localizedError{key: "error.cagod-timeout", args: []any{cagodStartTimeout, d.Log}}
		case err := <-d.Exited:
			// Another cago may have started a cagod first; this one then
			// exits, as the endpoint is taken.
			if client, closeConn, ok := c.probe(c.ctx); ok {
				return client, closeConn, nil
			}
			return nil, nil, &localizedError{key: "error.cagod-exited", args: []any{err, d.Log}}
		}
	}
}

// probe reports whether cagod answers on a new connection.
func (c *cmdCtx) probe(ctx context.Context) (cagov1.CagoServiceClient, func(), bool) {
	client, closeConn, err := c.env.Connect(ctx)
	if err != nil {
		return nil, nil, false
	}
	if _, err := client.GetVersion(ctx, &cagov1.GetVersionRequest{}); err != nil {
		closeConn()
		return nil, nil, false
	}
	return client, closeConn, true
}

// checkVersion warns when a running cagod is of another version than this
// cago, as after an upgrade while the old cagod keeps running.
func (c *cmdCtx) checkVersion(cagod string) {
	if c.env.Version == "" || cagod == c.env.Version {
		return
	}
	c.printf(c.env.Stderr, "%s\n", c.p.T("cagod.version-mismatch", c.env.Version, cagod, c.env.CagodPIDFile))
}

// localizedError is an error the CLI words itself.
type localizedError struct {
	key  string
	args []any
}

func (e *localizedError) Error() string { return e.key }
