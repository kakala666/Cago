// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package client

import (
	"context"
	"fmt"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
)

// Cagod is a cagod started in the background.
type Cagod struct {
	// Log is the file cagod logs to, set even when starting it failed.
	Log string
	// Exited receives why cagod exited, if it does; nil if that is not known.
	Exited <-chan error
}

// EnsureOptions is what Ensure needs from its caller.
type EnsureOptions struct {
	// Connect opens a connection to the Installation's cagod. As with
	// Connect, a cagod that is not running shows as Unavailable on the first
	// call. Nil means Connect.
	Connect func(ctx context.Context) (cagov1.CagoServiceClient, func(), error)
	// Start starts the Installation's cagod in the background; nil leaves
	// cagod alone, and Ensure only connects.
	Start func(ctx context.Context) (Cagod, error)
	// Starting, if set, is called just before cagod is started, so the
	// caller can say so.
	Starting func()
	// Version is the caller's version, compared with that of a cagod that is
	// already running; empty compares nothing.
	Version string
	// PIDFile is where cagod records its process ID, for the hint when the
	// versions differ.
	PIDFile string
}

// Conn is a connection to a cagod that answers.
type Conn struct {
	Client cagov1.CagoServiceClient
	// Close closes the connection.
	Close func()
	// Mismatch is set when the cagod that was already running is of
	// another version than the caller.
	Mismatch *VersionMismatch
}

// VersionMismatch is what to tell the user when cagod is of another version
// than the caller, as after an upgrade while the old cagod keeps running:
// stopping the process recorded in PIDFile restarts it.
type VersionMismatch struct {
	Version string // the caller's
	Cagod   string // the running cagod's
	PIDFile string
}

// Ensure connects to the Installation's cagod. When it is not running and
// opts.Start is set, Ensure starts it in the background and waits until it
// answers.
func Ensure(ctx context.Context, opts EnsureOptions) (Conn, error) {
	if opts.Connect == nil {
		opts.Connect = Connect
	}
	c, closeConn, err := opts.Connect(ctx)
	if err != nil || opts.Start == nil {
		return Conn{Client: c, Close: closeConn}, err
	}
	v, err := c.GetVersion(ctx, &cagov1.GetVersionRequest{})
	if status.Code(err) != codes.Unavailable {
		conn := Conn{Client: c, Close: closeConn}
		if err == nil && opts.Version != "" && v.GetCago() != opts.Version {
			conn.Mismatch = &VersionMismatch{Version: opts.Version, Cagod: v.GetCago(), PIDFile: opts.PIDFile}
		}
		return conn, nil
	}
	closeConn()
	return start(ctx, opts)
}

// How long a cagod started in the background has to become ready, and how
// often Ensure checks.
const (
	StartTimeout = 30 * time.Second
	pollInterval = 100 * time.Millisecond
)

func start(ctx context.Context, opts EnsureOptions) (Conn, error) {
	if opts.Starting != nil {
		opts.Starting()
	}
	d, err := opts.Start(ctx)
	if err != nil {
		return Conn{}, &StartError{Failure: StartFailed, Err: err, Log: d.Log}
	}
	waitCtx, cancel := context.WithTimeout(ctx, StartTimeout)
	defer cancel()
	tick := time.NewTicker(pollInterval)
	defer tick.Stop()
	for {
		if conn, ok := probe(waitCtx, opts.Connect); ok {
			return conn, nil
		}
		select {
		case <-tick.C:
		case <-waitCtx.Done():
			if err := ctx.Err(); err != nil {
				return Conn{}, err
			}
			return Conn{}, &StartError{Failure: StartTimedOut, Log: d.Log, Timeout: StartTimeout}
		case err := <-d.Exited:
			// Another caller may have started a cagod first; this one then
			// exits, as the endpoint is taken.
			if conn, ok := probe(ctx, opts.Connect); ok {
				return conn, nil
			}
			return Conn{}, &StartError{Failure: StartExited, Err: err, Log: d.Log}
		}
	}
}

// StartFailure is how starting cagod in the background failed.
type StartFailure int

// How starting cagod can fail.
const (
	// StartFailed: cagod could not be started at all.
	StartFailed StartFailure = iota + 1
	// StartExited: cagod exited before it answered.
	StartExited
	// StartTimedOut: cagod did not answer within StartTimeout.
	StartTimedOut
)

// StartError reports that cagod, not running, could not be started in the
// background. Its log tells why.
type StartError struct {
	Failure StartFailure
	// Err is the cause, for StartFailed and StartExited.
	Err error
	// Log is the file cagod logs to.
	Log string
	// Timeout is how long Ensure waited, for StartTimedOut.
	Timeout time.Duration
}

func (e *StartError) Error() string {
	switch e.Failure {
	case StartFailed:
		return fmt.Sprintf("could not start cagod: %v (log: %s)", e.Err, e.Log)
	case StartExited:
		return fmt.Sprintf("cagod exited while starting: %v (log: %s)", e.Err, e.Log)
	default:
		return fmt.Sprintf("cagod did not become ready within %s (log: %s)", e.Timeout, e.Log)
	}
}

func (e *StartError) Unwrap() error { return e.Err }

// probe reports whether cagod answers on a new connection.
func probe(ctx context.Context, connect func(context.Context) (cagov1.CagoServiceClient, func(), error)) (Conn, bool) {
	c, closeConn, err := connect(ctx)
	if err != nil {
		return Conn{}, false
	}
	if _, err := c.GetVersion(ctx, &cagov1.GetVersionRequest{}); err != nil {
		closeConn()
		return Conn{}, false
	}
	return Conn{Client: c, Close: closeConn}, true
}
