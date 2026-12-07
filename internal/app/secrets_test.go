// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package app_test

import (
	"errors"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/domain"
)

func TestSetSecret_DeclaresAndStoresIt(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	m := must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"}))
	must(h.svc.CreateIdentity(t.Context(), "team"))

	assert.NilError(t, errOf(h.svc.SetSecret(t.Context(), app.MachineScope("work"), "GH_TOKEN", "v1")))
	assert.NilError(t, errOf(h.svc.SetSecret(t.Context(), app.MachineScope("work"), "GH_TOKEN", "v2")))
	assert.NilError(t, errOf(h.svc.SetSecret(t.Context(), app.IdentityScope("team"), "ANTHROPIC_API_KEY", "sk")))

	assert.DeepEqual(t, must(h.store.LoadMachine(m.Name)).Layer.Secrets, []string{"GH_TOKEN"})
	team := must(h.store.LoadIdentity(must(domain.ParseIdentityName("team"))))
	assert.DeepEqual(t, team.Layer.Secrets, []string{"ANTHROPIC_API_KEY"})
	assert.Equal(t, h.secrets.All()["machine/work/GH_TOKEN"], "v2")
	assert.Equal(t, h.secrets.All()["identity/team/ANTHROPIC_API_KEY"], "sk")
}

func TestSetSecret_Errors(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"}))
	assert.NilError(t, h.svc.UpdateMachine(t.Context(), "work", func(m *domain.Machine) error {
		m.Layer.Env = map[string]string{"PLAIN": "x"}
		return nil
	}))

	var nameErr *domain.EnvNameError
	assert.Assert(t, errors.As(errOf(h.svc.SetSecret(t.Context(), app.MachineScope("work"), "BAD-NAME", "x")), &nameErr))
	var conflict *domain.EnvConflictError
	assert.Assert(t, errors.As(errOf(h.svc.SetSecret(t.Context(), app.MachineScope("work"), "PLAIN", "x")), &conflict))
	assert.Assert(t, errors.Is(errOf(h.svc.SetSecret(t.Context(), app.MachineScope("ghost"), "TOKEN", "x")), domain.ErrNotFound))
	assert.Equal(t, len(h.secrets.All()), 0, "nothing was stored")
}

func TestDeleteSecret(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	m := must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"}))
	assert.NilError(t, errOf(h.svc.SetSecret(t.Context(), app.MachineScope("work"), "GH_TOKEN", "v")))

	assert.NilError(t, errOf(h.svc.DeleteSecret(t.Context(), app.MachineScope("work"), "GH_TOKEN")))

	assert.Equal(t, len(must(h.store.LoadMachine(m.Name)).Layer.Secrets), 0)
	assert.Equal(t, len(h.secrets.All()), 0)
	assert.Assert(t, errors.Is(errOf(h.svc.DeleteSecret(t.Context(), app.MachineScope("work"), "GH_TOKEN")), domain.ErrNotFound))
}

// withProxy gives the Machine the Proxy Egress mode with proxyURL.
func withProxy(t *testing.T, h harness, machine, proxyURL string) {
	t.Helper()
	p := must(domain.ParseProxy(proxyURL))
	assert.NilError(t, h.svc.UpdateMachine(t.Context(), machine, func(m *domain.Machine) error {
		m.Egress = domain.ProxyEgress(p)
		return nil
	}))
}

// The proxy password lives only in the credential store: it is not declared
// in the configuration, and never given to the Machine as a Secret.
func TestSetProxyPassword(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	m := must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"}))
	withProxy(t, h, "work", "socks5://alice@proxy.example:1080")

	assert.NilError(t, h.svc.SetProxyPassword(t.Context(), "work", "hunter2"))

	assert.DeepEqual(t, h.secrets.All(), map[string]string{"proxy/work/password": "hunter2"})
	assert.Equal(t, len(must(h.store.LoadMachine(m.Name)).Layer.Secrets), 0)
	assert.NilError(t, h.svc.StartMachine(t.Context(), "work"))
	assert.Equal(t, len(h.runtime.LastSpec(m.Name).Secrets), 0, "not one of the Machine's Secrets")

	assert.NilError(t, h.svc.DeleteProxyPassword(t.Context(), "work"))
	assert.Equal(t, len(h.secrets.All()), 0)
}

func TestSetProxyPassword_NeedsAProxyWithAUsername(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "direct"}))
	must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "anonymous"}))
	withProxy(t, h, "anonymous", "http://proxy.example:3128")

	var noUser *app.NoProxyUserError
	assert.Assert(t, errors.As(h.svc.SetProxyPassword(t.Context(), "direct", "x"), &noUser))
	assert.Equal(t, noUser.Machine, "direct")
	assert.Assert(t, errors.As(h.svc.SetProxyPassword(t.Context(), "anonymous", "x"), &noUser))
	assert.Assert(t, errors.Is(h.svc.SetProxyPassword(t.Context(), "ghost", "x"), domain.ErrNotFound))
	assert.Equal(t, len(h.secrets.All()), 0, "nothing was stored")
}

func TestDeletingAMachineRemovesItsProxyPassword(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"}))
	withProxy(t, h, "work", "http://alice@proxy.example:3128")
	assert.NilError(t, h.svc.SetProxyPassword(t.Context(), "work", "hunter2"))

	assert.NilError(t, h.svc.DeleteMachine(t.Context(), "work"))
	assert.Equal(t, len(h.secrets.All()), 0)
}

func TestDeletingAMachineOrIdentityRemovesItsSecrets(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"}))
	must(h.svc.CreateIdentity(t.Context(), "team"))
	assert.NilError(t, errOf(h.svc.SetSecret(t.Context(), app.MachineScope("work"), "GH_TOKEN", "v")))
	assert.NilError(t, errOf(h.svc.SetSecret(t.Context(), app.IdentityScope("team"), "API_KEY", "v")))

	assert.NilError(t, h.svc.DeleteMachine(t.Context(), "work"))
	assert.NilError(t, h.svc.DeleteIdentity(t.Context(), "team"))

	assert.Equal(t, len(h.secrets.All()), 0, "no orphaned credentials are left behind")
}

// errOf is the error of a call that also returns a value.
func errOf[T any](_ T, err error) error { return err }
