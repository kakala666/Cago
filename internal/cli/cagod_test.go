// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package cli_test

import (
	"bytes"
	"context"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gotest.tools/v3/assert"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/cli"
	"github.com/kakala666/cago/internal/i18n"
)

// fakeCagod stands in for cagod as the CLI sees it: unreachable until it has
// been started and its startup time has passed.
type fakeCagod struct {
	mu       sync.Mutex
	running  bool
	readyAt  time.Time
	startup  time.Duration // how long a started cagod takes to listen
	startErr error         // what starting it fails with
	exited   chan error    // what the started cagod reports when it exits; nil: it does not
	neverUp  bool          // a started cagod never listens
	machines []string
}

const cagodLog = `C:\Users\me\.cago\cagod.log`

func (f *fakeCagod) connect(context.Context) (cagov1.CagoServiceClient, func(), error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.running && !f.neverUp && !time.Now().Before(f.readyAt) {
		return upClient{machines: f.machines}, func() {}, nil
	}
	return downClient{}, func() {}, nil
}

func (f *fakeCagod) start(context.Context) (cli.Cagod, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.startErr != nil {
		return cli.Cagod{Log: cagodLog}, f.startErr
	}
	f.running = true
	f.readyAt = time.Now().Add(f.startup)
	return cli.Cagod{Log: cagodLog, Exited: f.exited}, nil
}

// downClient fails every call as gRPC does when nothing listens on the endpoint.
type downClient struct{ cagov1.CagoServiceClient }

func (downClient) GetVersion(context.Context, *cagov1.GetVersionRequest, ...grpc.CallOption) (*cagov1.GetVersionResponse, error) {
	return nil, status.Error(codes.Unavailable, "connection refused")
}

func (downClient) ListMachines(context.Context, *cagov1.ListMachinesRequest, ...grpc.CallOption) (*cagov1.ListMachinesResponse, error) {
	return nil, status.Error(codes.Unavailable, "connection refused")
}

type upClient struct {
	cagov1.CagoServiceClient
	machines []string
}

func (upClient) GetVersion(context.Context, *cagov1.GetVersionRequest, ...grpc.CallOption) (*cagov1.GetVersionResponse, error) {
	return &cagov1.GetVersionResponse{Cago: "1.2.3", Lima: "2.0.0"}, nil
}

func (u upClient) ListMachines(context.Context, *cagov1.ListMachinesRequest, ...grpc.CallOption) (*cagov1.ListMachinesResponse, error) {
	resp := &cagov1.ListMachinesResponse{}
	for _, name := range u.machines {
		resp.Machines = append(resp.Machines, &cagov1.MachineSummary{Name: name})
	}
	return resp, nil
}

func runWithCagod(ctx context.Context, f *fakeCagod, lang i18n.Lang, args ...string) result {
	var stdout, stderr bytes.Buffer
	code := cli.Run(ctx, cli.Env{
		Args:       args,
		Stdin:      strings.NewReader(""),
		Stdout:     &stdout,
		Stderr:     &stderr,
		Lang:       lang,
		Connect:    f.connect,
		StartCagod: f.start,
	})
	return result{code: code, stdout: stdout.String(), stderr: stderr.String()}
}

func TestCommandStartsCagodWhenItIsNotRunning(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := &fakeCagod{startup: 3 * time.Second, machines: []string{"work"}}

		res := runWithCagod(t.Context(), f, i18n.English, "ls")
		assert.Equal(t, res.code, 0, res.stderr)
		assert.Assert(t, strings.Contains(res.stdout, "work"), "the command ran once cagod was up: %s", res.stdout)
		assert.Assert(t, strings.Contains(res.stderr, "starting it in the background"), res.stderr)
	})
}
