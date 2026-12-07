// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Package ui holds the desktop UI's Go services, which its frontend calls
// through the bindings Wails generates (docs/ARCHITECTURE.md §10). They
// translate cagod's API into what the UI shows and localize it; the business
// stays in cagod. The package does not import Wails, so it builds and tests
// anywhere: cmd/cago-ui registers the services with Wails.
//
// Exported methods of the services take and return the types defined here,
// never those of api/gen.
package ui

import (
	"context"
	"sync"
	"sync/atomic"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/client"
	"github.com/kakala666/cago/internal/i18n"
)

// Backend is the services' shared connection to cagod. Connecting, which may
// start cagod, happens in the background, so the window opens at once; the
// services' methods wait for it.
type Backend struct {
	// p is the language of messages; the user switches it while the UI
	// runs (UIPrefsService.SetLanguage).
	p     atomic.Pointer[i18n.Printer]
	ready chan struct{}

	// Set before ready is closed.
	conn client.Conn
	err  error

	closeOnce sync.Once

	// reconnecting is set while Watch has lost its subscription.
	reconnecting atomic.Bool

	// pidFile is where cagod records its process ID, for the hint on
	// restarting a cagod too old.
	pidFile string
}

// Connect connects to the Installation's cagod in the background with
// client.Ensure, which starts cagod when opts.Start is set and it is not
// running. Messages are in p's language.
func Connect(ctx context.Context, p i18n.Printer, opts client.EnsureOptions) *Backend {
	b := &Backend{ready: make(chan struct{}), pidFile: opts.PIDFile}
	b.p.Store(&p)
	go func() {
		defer close(b.ready)
		b.conn, b.err = client.Ensure(ctx, opts)
	}()
	return b
}

// printer returns what translates messages into the UI's language now.
func (b *Backend) printer() i18n.Printer { return *b.p.Load() }

// setLang switches the language of messages.
func (b *Backend) setLang(l i18n.Lang) {
	p := i18n.New(l)
	b.p.Store(&p)
}

// Close closes the connection, once connecting has ended.
func (b *Backend) Close() {
	b.closeOnce.Do(func() {
		<-b.ready
		if b.err == nil && b.conn.Close != nil {
			b.conn.Close()
		}
	})
}

// wait waits until connecting has ended or ctx is done.
func (b *Backend) wait(ctx context.Context) error {
	select {
	case <-b.ready:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// client returns the client of a cagod that answered, or the UI error of why
// there is none.
func (b *Backend) client(ctx context.Context) (cagov1.CagoServiceClient, error) {
	if err := b.wait(ctx); err != nil {
		return nil, b.uiError(err)
	}
	if b.err != nil {
		return nil, b.uiError(b.err)
	}
	return b.conn.Client, nil
}
