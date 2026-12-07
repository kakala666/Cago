// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package cli_test

import (
	"bytes"
	"context"
	"errors"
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
	"github.com/kakala666/cago/internal/client"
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

func (f *fakeCagod) start(context.Context) (client.Cagod, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.startErr != nil {
		return client.Cagod{Log: cagodLog}, f.startErr
	}
	f.running = true
	f.readyAt = time.Now().Add(f.startup)
	return client.Cagod{Log: cagodLog, Exited: f.exited}, nil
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

// CreateSnapshot is an older cagod's, which knows no notes.
func (upClient) CreateSnapshot(context.Context, *cagov1.CreateSnapshotRequest, ...grpc.CallOption) (*cagov1.CreateSnapshotResponse, error) {
	return &cagov1.CreateSnapshotResponse{}, nil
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

func TestRunningCagodIsNotStartedAgain(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	assert.Equal(t, r.run(t, "", i18n.English, "create", "work").code, 0)

	var stdout, stderr bytes.Buffer
	code := cli.Run(t.Context(), cli.Env{
		Args:   []string{"ls"},
		Stdin:  strings.NewReader(""),
		Stdout: &stdout,
		Stderr: &stderr,
		Connect: func(context.Context) (cagov1.CagoServiceClient, func(), error) {
			return r.client, func() {}, nil
		},
		StartCagod: func(context.Context) (client.Cagod, error) {
			return client.Cagod{Log: cagodLog}, errors.New("a second cagod was started")
		},
	})
	assert.Equal(t, code, 0, stderr.String())
	assert.Equal(t, stderr.String(), "")
	assert.Assert(t, strings.Contains(stdout.String(), "work"), stdout.String())
}

func TestCagodThatCannotStartIsReportedWithItsLog(t *testing.T) {
	t.Parallel()
	f := &fakeCagod{startErr: errors.New(`exec: "cagod": file not found`)}

	res := runWithCagod(t.Context(), f, i18n.English, "ls")
	assert.Equal(t, res.code, 1)
	assert.Assert(t, strings.Contains(res.stderr, `Could not start cagod: exec: "cagod": file not found`), res.stderr)
	assert.Assert(t, strings.Contains(res.stderr, cagodLog), res.stderr)

	res = runWithCagod(t.Context(), f, i18n.Chinese, "ls")
	assert.Assert(t, strings.Contains(res.stderr, "无法启动 cagod"), res.stderr)
	assert.Assert(t, strings.Contains(res.stderr, cagodLog), res.stderr)
}

func TestCagodThatNeverAnswersTimesOut(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := &fakeCagod{neverUp: true}
		began := time.Now()

		res := runWithCagod(t.Context(), f, i18n.English, "ls")
		assert.Equal(t, res.code, 1)
		assert.Assert(t, strings.Contains(res.stderr, "cagod did not become ready within 30s"), res.stderr)
		assert.Assert(t, strings.Contains(res.stderr, cagodLog), res.stderr)
		assert.Equal(t, time.Since(began), 30*time.Second)

		res = runWithCagod(t.Context(), f, i18n.Chinese, "ls")
		assert.Assert(t, strings.Contains(res.stderr, "cagod 在 30s 内没有就绪"), res.stderr)
	})
}

func TestCagodThatExitsWhileStartingIsReported(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		exited := make(chan error, 1)
		exited <- errors.New("exit status 1")
		f := &fakeCagod{neverUp: true, exited: exited}
		began := time.Now()

		res := runWithCagod(t.Context(), f, i18n.English, "ls")
		assert.Equal(t, res.code, 1)
		assert.Assert(t, strings.Contains(res.stderr, "cagod exited while starting: exit status 1"), res.stderr)
		assert.Assert(t, strings.Contains(res.stderr, cagodLog), res.stderr)
		assert.Assert(t, time.Since(began) < time.Second, "no waiting for the timeout once cagod has exited")
	})
}

// Two commands may start a cagod at once; the one that finds the endpoint
// taken exits, and its command uses the other.
func TestCagodExitingBecauseAnotherIsRunningIsNoError(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		exited := make(chan error, 1)
		exited <- errors.New("exit status 1")
		f := &fakeCagod{exited: exited, startup: time.Hour, machines: []string{"work"}}
		var once sync.Once
		connect := func(ctx context.Context) (cagov1.CagoServiceClient, func(), error) {
			if len(exited) == 0 { // the started cagod has exited: the other one is up
				once.Do(func() { f.mu.Lock(); f.readyAt = time.Now(); f.mu.Unlock() })
			}
			return f.connect(ctx)
		}
		var stdout, stderr bytes.Buffer
		code := cli.Run(t.Context(), cli.Env{
			Args: []string{"ls"}, Stdin: strings.NewReader(""), Stdout: &stdout, Stderr: &stderr,
			Connect: connect, StartCagod: f.start,
		})
		assert.Equal(t, code, 0, stderr.String())
		assert.Assert(t, strings.Contains(stdout.String(), "work"), stdout.String())
	})
}
