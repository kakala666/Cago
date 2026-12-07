// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package client_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gotest.tools/v3/assert"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/client"
)

const (
	cagodLog     = `C:\Users\me\.cago\cagod.log`
	cagodPIDFile = `C:\Users\me\.cago\cagod.pid`
)

// fakeCagod stands in for the Installation's cagod: unreachable until it has
// been started and its startup time has passed.
type fakeCagod struct {
	mu       sync.Mutex
	version  string
	running  bool
	readyAt  time.Time
	startup  time.Duration // how long a started cagod takes to listen
	startErr error         // what starting it fails with
	exited   chan error    // what the started cagod reports when it exits; nil: it does not
	neverUp  bool          // a started cagod never listens
	starts   int
}

func (f *fakeCagod) connect(context.Context) (cagov1.CagoServiceClient, func(), error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.running && !f.neverUp && !time.Now().Before(f.readyAt) {
		return upClient{version: f.version}, func() {}, nil
	}
	return downClient{}, func() {}, nil
}

func (f *fakeCagod) start(context.Context) (client.Cagod, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.starts++
	if f.startErr != nil {
		return client.Cagod{Log: cagodLog}, f.startErr
	}
	f.running = true
	f.readyAt = time.Now().Add(f.startup)
	return client.Cagod{Log: cagodLog, Exited: f.exited}, nil
}

func (f *fakeCagod) startCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.starts
}

// downClient fails every call as gRPC does when nothing listens on the endpoint.
type downClient struct{ cagov1.CagoServiceClient }

func (downClient) GetVersion(context.Context, *cagov1.GetVersionRequest, ...grpc.CallOption) (*cagov1.GetVersionResponse, error) {
	return nil, status.Error(codes.Unavailable, "connection refused")
}

type upClient struct {
	cagov1.CagoServiceClient
	version string
}

func (u upClient) GetVersion(context.Context, *cagov1.GetVersionRequest, ...grpc.CallOption) (*cagov1.GetVersionResponse, error) {
	return &cagov1.GetVersionResponse{Cago: u.version, Lima: "2.0.0"}, nil
}

// ensure runs client.Ensure as a cago of version 1.2.3 and reports whether it
// said it was starting cagod.
func ensure(ctx context.Context, f *fakeCagod) (client.Conn, bool, error) {
	var starting bool
	conn, err := client.Ensure(ctx, client.EnsureOptions{
		Connect:  f.connect,
		Start:    f.start,
		Starting: func() { starting = true },
		Version:  "1.2.3",
		PIDFile:  cagodPIDFile,
	})
	return conn, starting, err
}

func TestEnsure_RunningCagodIsUsedAsItIs(t *testing.T) {
	t.Parallel()
	f := &fakeCagod{running: true, version: "1.2.3"}

	conn, starting, err := ensure(t.Context(), f)
	assert.NilError(t, err)
	defer conn.Close()
	v, err := conn.Client.GetVersion(t.Context(), &cagov1.GetVersionRequest{})
	assert.NilError(t, err)
	assert.Equal(t, v.GetCago(), "1.2.3")
	assert.Assert(t, !starting)
	assert.Equal(t, f.startCount(), 0)
	assert.Assert(t, conn.Mismatch == nil)
}

func TestEnsure_CagodThatIsNotRunningIsStartedAndWaitedFor(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := &fakeCagod{version: "1.2.3", startup: 3 * time.Second}
		began := time.Now()

		conn, starting, err := ensure(t.Context(), f)
		assert.NilError(t, err)
		defer conn.Close()
		_, err = conn.Client.GetVersion(t.Context(), &cagov1.GetVersionRequest{})
		assert.NilError(t, err, "connected to the started cagod")
		assert.Assert(t, starting, "said it was starting cagod")
		assert.Equal(t, f.startCount(), 1)
		assert.Assert(t, time.Since(began) >= 3*time.Second, "waited until cagod answered")
		assert.Assert(t, time.Since(began) < 4*time.Second, "not much longer")
	})
}

func TestEnsure_WithoutStartOnlyConnects(t *testing.T) {
	t.Parallel()
	f := &fakeCagod{}
	conn, err := client.Ensure(t.Context(), client.EnsureOptions{Connect: f.connect})
	assert.NilError(t, err)
	defer conn.Close()
	_, err = conn.Client.GetVersion(t.Context(), &cagov1.GetVersionRequest{})
	assert.Equal(t, status.Code(err), codes.Unavailable)
	assert.Equal(t, f.startCount(), 0)
}

func TestEnsure_RunningCagodOfAnotherVersionIsAMismatch(t *testing.T) {
	t.Parallel()
	f := &fakeCagod{running: true, version: "1.1.0"}

	conn, _, err := ensure(t.Context(), f)
	assert.NilError(t, err, "the connection is still usable")
	defer conn.Close()
	assert.DeepEqual(t, conn.Mismatch, &client.VersionMismatch{Version: "1.2.3", Cagod: "1.1.0", PIDFile: cagodPIDFile})
}

func TestEnsure_VersionsAreNotComparedWithoutOne(t *testing.T) {
	t.Parallel()
	f := &fakeCagod{running: true, version: "1.1.0"}

	conn, err := client.Ensure(t.Context(), client.EnsureOptions{Connect: f.connect, Start: f.start})
	assert.NilError(t, err)
	defer conn.Close()
	assert.Assert(t, conn.Mismatch == nil)
}

func TestEnsure_CagodThatCannotStartIsReportedWithItsLog(t *testing.T) {
	t.Parallel()
	cause := errors.New(`exec: "cagod": file not found`)
	f := &fakeCagod{startErr: cause}

	_, _, err := ensure(t.Context(), f)
	se, ok := errors.AsType[*client.StartError](err)
	assert.Assert(t, ok, "%v", err)
	assert.Equal(t, se.Failure, client.StartFailed)
	assert.Equal(t, se.Log, cagodLog)
	assert.Assert(t, errors.Is(err, cause), "keeps the reason: %v", err)
}

func TestEnsure_CagodThatExitsWhileStartingIsReportedWithItsLog(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		cause := errors.New("exit status 1")
		exited := make(chan error, 1)
		exited <- cause
		f := &fakeCagod{neverUp: true, exited: exited}
		began := time.Now()

		_, _, err := ensure(t.Context(), f)
		se, ok := errors.AsType[*client.StartError](err)
		assert.Assert(t, ok, "%v", err)
		assert.Equal(t, se.Failure, client.StartExited)
		assert.Equal(t, se.Log, cagodLog)
		assert.Assert(t, errors.Is(err, cause), "keeps the reason: %v", err)
		assert.Assert(t, time.Since(began) < time.Second, "no waiting for the timeout once cagod has exited")
	})
}

func TestEnsure_CagodThatNeverAnswersTimesOut(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := &fakeCagod{neverUp: true}
		began := time.Now()

		_, _, err := ensure(t.Context(), f)
		se, ok := errors.AsType[*client.StartError](err)
		assert.Assert(t, ok, "%v", err)
		assert.Equal(t, se.Failure, client.StartTimedOut)
		assert.Equal(t, se.Timeout, 30*time.Second)
		assert.Equal(t, se.Log, cagodLog)
		assert.Equal(t, time.Since(began), 30*time.Second)
	})
}

func TestEnsure_CallerGivingUpIsNoStartError(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := &fakeCagod{neverUp: true}
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()

		_, _, err := ensure(ctx, f)
		assert.ErrorIs(t, err, context.DeadlineExceeded)
		_, ok := errors.AsType[*client.StartError](err)
		assert.Assert(t, !ok, "%v", err)
	})
}

// Two callers may start a cagod at once; the one that finds the endpoint
// taken exits, and its caller uses the other.
func TestEnsure_CagodExitingBecauseAnotherIsRunningIsNoError(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		exited := make(chan error, 1)
		exited <- errors.New("exit status 1")
		f := &fakeCagod{exited: exited, startup: time.Hour, version: "1.2.3"}
		var once sync.Once
		connect := func(ctx context.Context) (cagov1.CagoServiceClient, func(), error) {
			if len(exited) == 0 { // the started cagod has exited: the other one is up
				once.Do(func() { f.mu.Lock(); f.readyAt = time.Now(); f.mu.Unlock() })
			}
			return f.connect(ctx)
		}

		conn, err := client.Ensure(t.Context(), client.EnsureOptions{Connect: connect, Start: f.start})
		assert.NilError(t, err)
		defer conn.Close()
		_, err = conn.Client.GetVersion(t.Context(), &cagov1.GetVersionRequest{})
		assert.NilError(t, err)
	})
}
