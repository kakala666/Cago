// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package server_test

import (
	"errors"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gotest.tools/v3/assert"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/domain"
)

func machineScope(name string) *cagov1.SecretScope {
	return &cagov1.SecretScope{Owner: &cagov1.SecretScope_Machine{Machine: name}}
}

func proxyScope(name string) *cagov1.SecretScope {
	return &cagov1.SecretScope{Owner: &cagov1.SecretScope_Proxy{Proxy: name}}
}

// statusOf is the statuses as "NAME=true" for comparing.
func statusOf(t *testing.T, resp *cagov1.GetSecretStatusResponse, err error) []string {
	t.Helper()
	assert.NilError(t, err)
	var out []string
	for _, s := range resp.GetSecrets() {
		set := "unset"
		if s.GetSet() {
			set = "set"
		}
		out = append(out, s.GetName()+"="+set)
	}
	return out
}

func TestGetSecretStatus(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()
	_, err := e.client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "work"})
	assert.NilError(t, err)
	_, err = e.client.CreateIdentity(ctx, &cagov1.CreateIdentityRequest{Name: "team"})
	assert.NilError(t, err)
	_, err = e.client.SetSecret(ctx, &cagov1.SetSecretRequest{Scope: machineScope("work"), Name: "GH_TOKEN", Value: "sk-never-sent"})
	assert.NilError(t, err)
	name, err := domain.ParseMachineName("work")
	assert.NilError(t, err)
	m, err := e.store.LoadMachine(name)
	assert.NilError(t, err)
	m.Layer.Secrets = append(m.Layer.Secrets, "FORGOTTEN")
	m.Egress = domain.ProxyEgress(mustProxy(t, "http://alice@proxy.example:3128"))
	_, err = e.store.SaveMachine(m, nil)
	assert.NilError(t, err)

	resp, err := e.client.GetSecretStatus(ctx, &cagov1.GetSecretStatusRequest{Scope: machineScope("work")})
	assert.DeepEqual(t, statusOf(t, resp, err), []string{"GH_TOKEN=set", "FORGOTTEN=unset"})
	assert.Assert(t, !strings.Contains(resp.String(), "sk-never-sent"))
	resp, err = e.client.GetSecretStatus(ctx, &cagov1.GetSecretStatusRequest{
		Scope: &cagov1.SecretScope{Owner: &cagov1.SecretScope_Identity{Identity: "team"}}, Names: []string{"UNDECLARED"},
	})
	assert.DeepEqual(t, statusOf(t, resp, err), []string{"UNDECLARED=unset"})

	resp, err = e.client.GetSecretStatus(ctx, &cagov1.GetSecretStatusRequest{Scope: proxyScope("work")})
	assert.DeepEqual(t, statusOf(t, resp, err), []string{"password=unset"})
	_, err = e.client.SetSecret(ctx, &cagov1.SetSecretRequest{Scope: proxyScope("work"), Value: "hunter2"})
	assert.NilError(t, err)
	resp, err = e.client.GetSecretStatus(ctx, &cagov1.GetSecretStatusRequest{Scope: proxyScope("work")})
	assert.DeepEqual(t, statusOf(t, resp, err), []string{"password=set"})

	_, err = e.client.GetSecretStatus(ctx, &cagov1.GetSecretStatusRequest{Scope: machineScope("ghost")})
	assert.Equal(t, status.Code(err), codes.NotFound)
	_, err = e.client.GetSecretStatus(ctx, &cagov1.GetSecretStatusRequest{})
	assert.Equal(t, status.Code(err), codes.InvalidArgument, "a scope is required")
}

func TestApplyMachineConfig_DeletesAStaleProxyPassword(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()
	_, err := e.client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "work"})
	assert.NilError(t, err)
	got, err := e.client.GetMachineConfig(ctx, &cagov1.GetMachineConfigRequest{Name: "work"})
	assert.NilError(t, err)
	proxied := got.GetYaml() + "egress:\n  mode: proxy\n  proxy: http://alice@proxy.example:3128\n"
	_, err = e.client.ApplyMachineConfig(ctx, &cagov1.ApplyMachineConfigRequest{Yaml: proxied})
	assert.NilError(t, err)
	_, err = e.client.SetSecret(ctx, &cagov1.SetSecretRequest{Scope: proxyScope("work"), Value: "hunter2"})
	assert.NilError(t, err)

	resp, err := e.client.ApplyMachineConfig(ctx, &cagov1.ApplyMachineConfigRequest{Yaml: proxied})
	assert.NilError(t, err)
	assert.Assert(t, resp.GetProxyPasswordLeft() == nil)
	assert.Equal(t, e.secrets.All()["proxy/work/password"], "hunter2", "saved as it was: kept")

	resp, err = e.client.ApplyMachineConfig(ctx, &cagov1.ApplyMachineConfigRequest{Yaml: got.GetYaml()})
	assert.NilError(t, err)
	assert.Assert(t, resp.GetProxyPasswordLeft() == nil)
	_, kept := e.secrets.All()["proxy/work/password"]
	assert.Assert(t, !kept, "direct again: deleted")
}

// A credential store that cannot be reached refuses the Secret with
// secret-store and the Host Check that says why.
func TestSetSecret_SecretStoreUnreachable(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()
	_, err := e.client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "work"})
	assert.NilError(t, err)
	e.secrets.Fail(&app.SecretStoreError{Check: domain.HostCheck{
		Name: "secret-service", Status: domain.HostCheckFailed, Reason: domain.SecretServiceMissing,
	}})

	_, err = e.client.SetSecret(ctx, &cagov1.SetSecretRequest{Scope: machineScope("work"), Name: "TOKEN", Value: "v"})

	code, info := errorInfo(t, err)
	assert.Equal(t, code, codes.FailedPrecondition)
	assert.Equal(t, info.GetReason(), "secret-store")
	assert.Equal(t, info.GetMetadata()["check"], "secret-service")
}

// A password that cannot be deleted does not fail the save: the response
// has the new version, and says why, as an error would.
func TestApplyMachineConfig_ReportsAProxyPasswordLeft(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()
	_, err := e.client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "work"})
	assert.NilError(t, err)
	got, err := e.client.GetMachineConfig(ctx, &cagov1.GetMachineConfigRequest{Name: "work"})
	assert.NilError(t, err)
	proxied := got.GetYaml() + "egress:\n  mode: proxy\n  proxy: http://alice@proxy.example:3128\n"
	_, err = e.client.ApplyMachineConfig(ctx, &cagov1.ApplyMachineConfigRequest{Yaml: proxied})
	assert.NilError(t, err)
	_, err = e.client.SetSecret(ctx, &cagov1.SetSecretRequest{Scope: proxyScope("work"), Value: "hunter2"})
	assert.NilError(t, err)
	e.secrets.Fail(errors.Join(errors.New("locked"), &app.SecretStoreError{Check: domain.HostCheck{
		Name: "secret-service", Status: domain.HostCheckFailed, Reason: domain.SecretServiceMissing,
	}}))

	resp, err := e.client.ApplyMachineConfig(ctx, &cagov1.ApplyMachineConfigRequest{Yaml: got.GetYaml()})

	assert.NilError(t, err)
	assert.Assert(t, resp.GetVersion() != "")
	left := resp.GetProxyPasswordLeft()
	assert.Equal(t, left.GetReason(), "secret-store")
	assert.Equal(t, left.GetMetadata()["check"], "secret-service")
	assert.Assert(t, strings.Contains(left.GetMessage(), "old proxy password"))
	assert.Assert(t, !strings.Contains(left.GetMessage(), "hunter2"))
	saved, err := e.client.GetMachineConfig(ctx, &cagov1.GetMachineConfigRequest{Name: "work"})
	assert.NilError(t, err)
	assert.Equal(t, saved.GetVersion(), resp.GetVersion())
	assert.Equal(t, saved.GetYaml(), got.GetYaml(), "saved as written, without the proxy")
}

func mustProxy(t *testing.T, s string) domain.Proxy {
	t.Helper()
	p, err := domain.ParseProxy(s)
	assert.NilError(t, err)
	return p
}
