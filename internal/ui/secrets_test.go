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

func TestMachineSecretStatus(t *testing.T) {
	t.Parallel()
	r := newEditRig(t, i18n.English)
	ctx := t.Context()
	_, err := r.d.Client.SetSecret(ctx, &cagov1.SetSecretRequest{
		Scope: &cagov1.SecretScope{Owner: &cagov1.SecretScope_Machine{Machine: "work"}}, Name: "GH_TOKEN", Value: "v",
	})
	assert.NilError(t, err)

	got, err := r.s.SecretStatus(ctx, "work")

	assert.NilError(t, err)
	assert.DeepEqual(t, got, ui.SecretStatus{Known: true, Secrets: []ui.SecretState{{Name: "GH_TOKEN", Set: true}}})

	// Declared by hand, never set; and a proxy with its password.
	edited := strings.Replace(r.yamlOf(t, "work"), "- GH_TOKEN", "- GH_TOKEN\n  - FORGOTTEN", 1)
	edited += "egress:\n  mode: proxy\n  proxy: http://alice@proxy.example:3128\n"
	_, err = r.s.SaveConfig(ctx, "work", edited, "")
	assert.NilError(t, err)
	assert.NilError(t, r.s.SetProxyPassword(ctx, "work", "hunter2"))
	got, err = r.s.SecretStatus(ctx, "work")
	assert.NilError(t, err)
	assert.DeepEqual(t, got, ui.SecretStatus{
		Known:         true,
		Secrets:       []ui.SecretState{{Name: "GH_TOKEN", Set: true}, {Name: "FORGOTTEN", Set: false}},
		ProxyPassword: true,
	})

	_, err = r.s.SecretStatus(ctx, "ghost")
	uiErr, ok := errors.AsType[*ui.ServiceError](err)
	assert.Assert(t, ok, "got %v", err)
	assert.Equal(t, uiErr.Code, "not-found")
}

func TestIdentitySecretStatus(t *testing.T) {
	t.Parallel()
	r := newIdentityRig(t, i18n.English)
	ctx := t.Context()

	got, err := r.s.SecretStatus(ctx, "work")
	assert.NilError(t, err)
	assert.DeepEqual(t, got, ui.SecretStatus{Known: true, Secrets: []ui.SecretState{}})

	_, err = r.s.SetSecret(ctx, "work", "API_KEY", "s3cret")
	assert.NilError(t, err)
	got, err = r.s.SecretStatus(ctx, "work")
	assert.NilError(t, err)
	assert.DeepEqual(t, got, ui.SecretStatus{Known: true, Secrets: []ui.SecretState{{Name: "API_KEY", Set: true}}})
}

// oldCagod is a cagod from before GetSecretStatus.
type oldCagod struct {
	cagov1.CagoServiceClient
}

func (oldCagod) GetSecretStatus(context.Context, *cagov1.GetSecretStatusRequest, ...grpc.CallOption) (*cagov1.GetSecretStatusResponse, error) {
	return nil, status.Error(codes.Unimplemented, "unknown method GetSecretStatus")
}

// An older cagod cannot tell: that is not "not set".
func TestSecretStatus_FromAnOlderCagodIsUnknown(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	_, err := d.Client.CreateMachine(t.Context(), &cagov1.CreateMachineRequest{Name: "work"})
	assert.NilError(t, err)
	b := connectTo(t, oldCagod{d.Client})

	got, err := ui.NewMachineService(b, &picker{}).SecretStatus(t.Context(), "work")
	assert.NilError(t, err)
	assert.DeepEqual(t, got, ui.SecretStatus{Known: false, Secrets: []ui.SecretState{}})
	got, err = ui.NewIdentityService(b, &picker{}).SecretStatus(t.Context(), "home")
	assert.NilError(t, err)
	assert.DeepEqual(t, got, ui.SecretStatus{Known: false, Secrets: []ui.SecretState{}})
}

// noListCagod is a cagod from before ListMachines, standing for any RPC
// newer than the cagod.
type noListCagod struct {
	cagov1.CagoServiceClient
}

func (noListCagod) ListMachines(context.Context, *cagov1.ListMachinesRequest, ...grpc.CallOption) (*cagov1.ListMachinesResponse, error) {
	return nil, status.Error(codes.Unimplemented, "unknown method ListMachines")
}

// An RPC the cagod does not know says it is too old and how to restart it,
// as the CLI does.
func TestErrors_AnOlderCagodIsTooOld(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	const pidFile = `C:\Users\me\.cago\cagod.pid`
	b := ui.Connect(t.Context(), i18n.New(i18n.Chinese), client.EnsureOptions{
		Connect: func(context.Context) (cagov1.CagoServiceClient, func(), error) {
			return noListCagod{d.Client}, func() {}, nil
		},
		PIDFile: pidFile,
	})
	t.Cleanup(b.Close)

	_, err := ui.NewMachineService(b, &picker{}).List(t.Context())

	uiErr, ok := errors.AsType[*ui.ServiceError](err)
	assert.Assert(t, ok, "got %v", err)
	assert.Equal(t, uiErr.Code, ui.CodeCagodTooOld)
	assert.Equal(t, uiErr.Message,
		`cagod 版本过旧，不支持这项操作。要重启 cagod，请结束进程号记录在 C:\Users\me\.cago\cagod.pid 中的进程，再重新打开界面。`)
}

// A save that drops the proxy deletes its password; one that cannot is
// saved all the same, and says how to remove the password by hand.
func TestSaveConfig_ReportsAProxyPasswordLeft(t *testing.T) {
	t.Parallel()
	r := newEditRig(t, i18n.Chinese)
	ctx := t.Context()
	direct := r.yamlOf(t, "work")
	proxied := direct + "egress:\n  mode: proxy\n  proxy: http://alice@proxy.example:3128\n"
	saved, err := r.s.SaveConfig(ctx, "work", proxied, "")
	assert.NilError(t, err)
	assert.Equal(t, saved.ProxyPasswordLeft, "")
	assert.NilError(t, r.s.SetProxyPassword(ctx, "work", "hunter2"))
	r.d.Secrets.Fail(errors.New("locked"))

	saved, err = r.s.SaveConfig(ctx, "work", direct, saved.Version)

	assert.NilError(t, err)
	assert.Assert(t, saved.Version != "")
	assert.Assert(t, strings.HasPrefix(saved.ProxyPasswordLeft, "机器 work 的设置已保存，但新设置不再使用的旧代理密码没能删除："), saved.ProxyPasswordLeft)
	assert.Assert(t, strings.Contains(saved.ProxyPasswordLeft, "proxy/work/"), saved.ProxyPasswordLeft)
	cfg, err := r.s.Config(ctx, "work")
	assert.NilError(t, err)
	assert.Equal(t, cfg.Version, saved.Version)
}
