// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gotest.tools/v3/assert"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/cagodtest"
	"github.com/kakala666/cago/internal/client"
	"github.com/kakala666/cago/internal/i18n"
	"github.com/kakala666/cago/internal/ui"
)

func TestAppInfo(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	app := ui.NewAppService(connect(t, d, i18n.Chinese), "1.2.3")
	assert.DeepEqual(t, app.Info(), ui.AppInfo{Lang: "zh", Version: "1.2.3"})
}

func TestCagod_Ready(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	b := ui.Connect(t.Context(), i18n.New(i18n.English), client.EnsureOptions{
		Connect: d.Connect,
		Start:   func(context.Context) (client.Cagod, error) { return client.Cagod{}, errors.New("not to be started") },
		Version: cagodtest.Version,
	})
	t.Cleanup(b.Close)
	st, err := ui.NewAppService(b, cagodtest.Version).Cagod(t.Context())
	assert.NilError(t, err)
	assert.DeepEqual(t, st, ui.CagodStatus{Ready: true})
}

func TestCagod_VersionMismatch(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	b := ui.Connect(t.Context(), i18n.New(i18n.English), client.EnsureOptions{
		Connect: d.Connect,
		Start:   func(context.Context) (client.Cagod, error) { return client.Cagod{}, errors.New("not to be started") },
		Version: "2.0.0",
		PIDFile: `C:\Users\me\.cago\cagod.pid`,
	})
	t.Cleanup(b.Close)
	st, err := ui.NewAppService(b, "2.0.0").Cagod(t.Context())
	assert.NilError(t, err)
	assert.DeepEqual(t, st, ui.CagodStatus{Ready: true, Mismatch: &ui.VersionMismatch{
		UI: "2.0.0", Cagod: cagodtest.Version, PIDFile: `C:\Users\me\.cago\cagod.pid`,
	}})
}

// downClient fails every call as gRPC does when nothing listens on the endpoint.
type downClient struct{ cagov1.CagoServiceClient }

func (downClient) GetVersion(context.Context, *cagov1.GetVersionRequest, ...grpc.CallOption) (*cagov1.GetVersionResponse, error) {
	return nil, status.Error(codes.Unavailable, "connection refused")
}

func TestCagod_StartFails(t *testing.T) {
	t.Parallel()
	const log = `C:\Users\me\.cago\cagod.log`
	for _, tc := range []struct {
		lang i18n.Lang
		want string
	}{
		{i18n.English, "Could not start cagod: cagod.exe not found. Its log: " + log},
		{i18n.Chinese, "无法启动 cagod：cagod.exe not found。日志：" + log},
	} {
		b := ui.Connect(t.Context(), i18n.New(tc.lang), client.EnsureOptions{
			Connect: func(context.Context) (cagov1.CagoServiceClient, func(), error) {
				return downClient{}, func() {}, nil
			},
			Start: func(context.Context) (client.Cagod, error) {
				return client.Cagod{Log: log}, errors.New("cagod.exe not found")
			},
		})
		t.Cleanup(b.Close)
		st, err := ui.NewAppService(b, "1.2.3").Cagod(t.Context())
		assert.NilError(t, err)
		assert.DeepEqual(t, st, ui.CagodStatus{Problem: tc.want, Log: log})

		// The services report it too.
		_, err = ui.NewMachineService(b, &picker{}).List(t.Context())
		uiErr, ok := errors.AsType[*ui.ServiceError](err)
		assert.Assert(t, ok, "%v", err)
		assert.Equal(t, uiErr.Code, ui.CodeCagodStart)
		assert.Assert(t, strings.Contains(uiErr.Message, log), uiErr.Message)
	}
}
