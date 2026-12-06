// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Package client connects to cagod's local endpoint.
package client

import (
	"context"
	"net"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/platform"
)

// Connect returns a client for the current user's cagod. The connection is
// made lazily: if cagod is not running, the first call fails with Unavailable.
// The endpoint is local and restricted to the current user, so the channel
// needs no transport security.
func Connect(_ context.Context) (cagov1.CagoServiceClient, func(), error) {
	env, err := platform.CurrentEnv()
	if err != nil {
		return nil, nil, err
	}
	dataDir, err := platform.ConfigDir(env)
	if err != nil {
		return nil, nil, err
	}
	ep, err := platform.EndpointFor(env, dataDir)
	if err != nil {
		return nil, nil, err
	}
	conn, err := grpc.NewClient("passthrough:///cagod",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return platform.Dial(ctx, ep) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, nil, err
	}
	return cagov1.NewCagoServiceClient(conn), func() { conn.Close() }, nil
}
