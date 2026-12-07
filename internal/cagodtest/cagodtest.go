// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Package cagodtest runs a cagod in the test's process, for testing what
// talks to it (the CLI, the desktop UI's Go services): the real gRPC server
// and application over an in-memory bufconn connection, with the fake
// runtime, in-memory secrets and a store in a temporary directory. Only
// tests use it.
package cagodtest

import (
	"context"
	"net"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
	"gotest.tools/v3/assert"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/app/apptest"
	"github.com/kakala666/cago/internal/runtime/fake"
	"github.com/kakala666/cago/internal/server"
	"github.com/kakala666/cago/internal/store"
)

// The versions the test cagod reports.
const (
	Version     = "1.2.3"
	LimaVersion = "2.0.0"
)

// Options are what a test may change about its cagod. The zero value is a
// host with plenty of resources.
type Options struct {
	Host apptest.Host
}

// Cagod is a cagod running in the test's process until the test ends.
type Cagod struct {
	// Client is connected to it.
	Client cagov1.CagoServiceClient
	// Runtime is the fake runtime its Machines run on.
	Runtime *fake.Runtime
	// Secrets is its credential store.
	Secrets *apptest.Secrets
	// Store holds its files, for a test to write what the API would refuse.
	Store *store.Store
}

// New starts a cagod for t, stopped when t ends.
func New(t testing.TB, opts Options) *Cagod {
	t.Helper()
	st, err := store.Open(t.TempDir())
	assert.NilError(t, err)
	rt := fake.New()
	secrets := apptest.NewSecrets()
	svc := app.New(app.Deps{
		Store: st, Runtime: rt, Secrets: secrets, Images: apptest.Image{}, Host: opts.Host, Catalog: apptest.Catalog{},
	})

	// As cagod does, publish the changes of running Machines.
	ctx, cancel := context.WithCancel(t.Context())
	watched := make(chan struct{})
	go func() {
		defer close(watched)
		_ = svc.WatchMachines(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		<-watched
	})

	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer()
	cagov1.RegisterCagoServiceServer(srv, server.New(svc, server.Versions{Cago: Version, Lima: LimaVersion}))
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	conn, err := grpc.NewClient("passthrough:///bufconn",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	assert.NilError(t, err)
	t.Cleanup(func() { conn.Close() })
	return &Cagod{Client: cagov1.NewCagoServiceClient(conn), Runtime: rt, Secrets: secrets, Store: st}
}

// Connect returns Client, for where a connect function is wanted, as by
// client.Ensure. Closing it leaves the connection open for the test.
func (c *Cagod) Connect(context.Context) (cagov1.CagoServiceClient, func(), error) {
	return c.Client, func() {}, nil
}
