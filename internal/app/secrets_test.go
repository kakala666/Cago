// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package app_test

import (
	"errors"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/config"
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

	assert.NilError(t, errOf(h.svc.SetSecret(t.Context(), app.ProxyScope("work"), domain.ProxyPasswordName, "hunter2")))

	assert.DeepEqual(t, h.secrets.All(), map[string]string{"proxy/work/password": "hunter2"})
	assert.Equal(t, len(must(h.store.LoadMachine(m.Name)).Layer.Secrets), 0)
	assert.NilError(t, h.svc.StartMachine(t.Context(), "work"))
	assert.Equal(t, len(h.runtime.LastSpec(m.Name).Secrets), 0, "not one of the Machine's Secrets")

	assert.NilError(t, errOf(h.svc.DeleteSecret(t.Context(), app.ProxyScope("work"), domain.ProxyPasswordName)))
	assert.Equal(t, len(h.secrets.All()), 0)
}

func TestSetProxyPassword_NeedsAProxyWithAUsername(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "direct"}))
	must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "anonymous"}))
	withProxy(t, h, "anonymous", "http://proxy.example:3128")

	var noUser *app.NoProxyUserError
	assert.Assert(t, errors.As(errOf(h.svc.SetSecret(t.Context(), app.ProxyScope("direct"), domain.ProxyPasswordName, "x")), &noUser))
	assert.Equal(t, noUser.Machine, "direct")
	assert.Assert(t, errors.As(errOf(h.svc.SetSecret(t.Context(), app.ProxyScope("anonymous"), domain.ProxyPasswordName, "x")), &noUser))
	assert.Assert(t, errors.Is(errOf(h.svc.SetSecret(t.Context(), app.ProxyScope("ghost"), domain.ProxyPasswordName, "x")), domain.ErrNotFound))
	assert.Equal(t, len(h.secrets.All()), 0, "nothing was stored")
}

func TestDeletingAMachineRemovesItsProxyPassword(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"}))
	withProxy(t, h, "work", "http://alice@proxy.example:3128")
	assert.NilError(t, errOf(h.svc.SetSecret(t.Context(), app.ProxyScope("work"), domain.ProxyPasswordName, "hunter2")))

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

func TestSecretStatus_SaysWhichSecretsHaveAValue(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"}))
	must(h.svc.CreateIdentity(t.Context(), "team"))
	assert.NilError(t, errOf(h.svc.SetSecret(t.Context(), app.MachineScope("work"), "GH_TOKEN", "v")))
	assert.NilError(t, h.svc.UpdateMachine(t.Context(), "work", func(m *domain.Machine) error {
		m.Layer.Secrets = append(m.Layer.Secrets, "FORGOTTEN") // declared in the file, never set
		return nil
	}))
	assert.NilError(t, errOf(h.svc.SetSecret(t.Context(), app.IdentityScope("team"), "API_KEY", "v")))

	assert.DeepEqual(t, must(h.svc.SecretStatus(t.Context(), app.MachineScope("work"), nil)), []app.SecretState{
		{Name: "GH_TOKEN", Set: true}, {Name: "FORGOTTEN", Set: false},
	})
	assert.DeepEqual(t, must(h.svc.SecretStatus(t.Context(), app.IdentityScope("team"), nil)), []app.SecretState{
		{Name: "API_KEY", Set: true},
	})
	// Names asked for: one the configuration does not declare has no value,
	// even if the credential store still has one.
	assert.NilError(t, h.secrets.SetSecret(t.Context(), domain.FromIdentity, "team", "LEFTOVER", "v"))
	assert.DeepEqual(t, must(h.svc.SecretStatus(t.Context(), app.IdentityScope("team"), []string{"LEFTOVER", "API_KEY"})),
		[]app.SecretState{{Name: "LEFTOVER", Set: false}, {Name: "API_KEY", Set: true}})
}

func TestSecretStatus_Errors(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"}))
	assert.NilError(t, errOf(h.svc.SetSecret(t.Context(), app.MachineScope("work"), "GH_TOKEN", "v")))

	assert.Assert(t, errors.Is(errOf(h.svc.SecretStatus(t.Context(), app.MachineScope("ghost"), nil)), domain.ErrNotFound))
	assert.Assert(t, errors.Is(errOf(h.svc.SecretStatus(t.Context(), app.IdentityScope("ghost"), nil)), domain.ErrNotFound))
	unreachable := errors.New("credential store unreachable")
	h.secrets.Fail(unreachable)
	assert.Assert(t, errors.Is(errOf(h.svc.SecretStatus(t.Context(), app.MachineScope("work"), nil)), unreachable),
		"a store that cannot tell is not \"not set\"")
	assert.Assert(t, errors.Is(errOf(proxyPasswordSet(t, h, "work")), unreachable))
}

// proxyPasswordSet is whether the Machine's proxy password has a value,
// as the Secrets of its proxy scope say.
func proxyPasswordSet(t *testing.T, h harness, machine string) (bool, error) {
	t.Helper()
	states, err := h.svc.SecretStatus(t.Context(), app.ProxyScope(machine), nil)
	if err != nil {
		return false, err
	}
	assert.DeepEqual(t, len(states), 1)
	assert.Equal(t, states[0].Name, domain.ProxyPasswordName)
	return states[0].Set, nil
}

func TestProxyPasswordSet(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"}))
	withProxy(t, h, "work", "http://alice@proxy.example:3128")

	assert.Equal(t, must(proxyPasswordSet(t, h, "work")), false)
	assert.NilError(t, errOf(h.svc.SetSecret(t.Context(), app.ProxyScope("work"), domain.ProxyPasswordName, "hunter2")))
	assert.Equal(t, must(proxyPasswordSet(t, h, "work")), true)
	assert.Assert(t, errors.Is(errOf(proxyPasswordSet(t, h, "ghost")), domain.ErrNotFound))
}

// A saved proxy that no longer takes the password kept for it loses it:
// the password of another account or proxy must not linger.
func TestSavingAMachine_DeletesAStaleProxyPassword(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		after func(t *testing.T) domain.Egress
		kept  bool
	}{
		{"saved as it was", proxyEgress("http://alice@proxy.example:3128"), true},
		{"the same proxy written another way", proxyEgress("http://alice@Proxy.Example:3128/"), true},
		{"direct", func(*testing.T) domain.Egress { return domain.DirectEgress() }, false},
		{"offline", func(*testing.T) domain.Egress { return domain.OfflineEgress() }, false},
		{"another host", proxyEgress("http://alice@other.example:3128"), false},
		{"another port", proxyEgress("http://alice@proxy.example:8080"), false},
		{"no username", proxyEgress("http://proxy.example:3128"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			m := must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"}))
			withProxy(t, h, "work", "http://alice@proxy.example:3128")
			assert.NilError(t, errOf(h.svc.SetSecret(t.Context(), app.ProxyScope("work"), domain.ProxyPasswordName, "hunter2")))
			changed := must(h.store.LoadMachine(m.Name))
			changed.Egress = tt.after(t)

			must(h.svc.ReplaceMachine(t.Context(), changed, nil, ""))

			_, kept := h.secrets.All()["proxy/work/password"]
			assert.Equal(t, kept, tt.kept)
		})
	}
}

// Deleting the stale password comes after the save, which stands if it
// fails: the error says the password is left, with the saved version.
func TestSavingAMachine_ReportsAProxyPasswordItCouldNotDelete(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	m := must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"}))
	withProxy(t, h, "work", "http://alice@proxy.example:3128")
	assert.NilError(t, errOf(h.svc.SetSecret(t.Context(), app.ProxyScope("work"), domain.ProxyPasswordName, "hunter2")))
	unreachable := errors.New("credential store unreachable")
	h.secrets.Fail(unreachable)
	changed := must(h.store.LoadMachine(m.Name))
	changed.Egress = domain.DirectEgress()

	version, err := h.svc.ReplaceMachine(t.Context(), changed, nil, "")

	var left *app.ProxyPasswordLeftError
	assert.Assert(t, errors.As(err, &left))
	assert.Equal(t, left.Machine, "work")
	assert.Assert(t, errors.Is(err, unreachable))
	saved, current, err := h.store.LoadMachineVersion(m.Name)
	assert.NilError(t, err)
	assert.Equal(t, saved.Egress.Mode(), domain.EgressDirect, "saved all the same")
	assert.Equal(t, version, current)
}

// A Machine with comments moved off its proxy keeps them, whether the
// change comes as YAML (cago edit) or from Cago: the stale password goes
// all the same.
func TestSavingAMachine_OffItsProxyKeepsTheCommentsAndDeletesThePassword(t *testing.T) {
	t.Parallel()
	const (
		proxied = "# for the build\napiVersion: cago/v1\nkind: Machine\nname: work\n" +
			"egress:\n  mode: proxy # the office\n  proxy: http://alice@proxy.example:3128\n"
		direct = "# for the build\napiVersion: cago/v1\nkind: Machine\nname: work\n" +
			"egress:\n  mode: direct # the office\n"
	)
	tests := []struct {
		name string
		save func(t *testing.T, h harness) error
	}{
		{"as YAML", func(t *testing.T, h harness) error {
			t.Helper()
			m := must(config.ParseMachine([]byte(direct)))
			_, err := h.svc.ReplaceMachine(t.Context(), m, []byte(direct), "")
			return err
		}},
		{"from Cago", func(t *testing.T, h harness) error {
			t.Helper()
			return h.svc.UpdateMachine(t.Context(), "work", func(m *domain.Machine) error {
				m.Egress = domain.DirectEgress()
				return nil
			})
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"}))
			m := must(config.ParseMachine([]byte(proxied)))
			must(h.svc.ReplaceMachine(t.Context(), m, []byte(proxied), ""))
			assert.NilError(t, errOf(h.svc.SetSecret(t.Context(), app.ProxyScope("work"), domain.ProxyPasswordName, "hunter2")))

			assert.NilError(t, tt.save(t, h))

			data, _, err := h.svc.MachineFile(t.Context(), "work")
			assert.NilError(t, err)
			assert.Equal(t, string(data), direct, "the comments kept")
			_, kept := h.secrets.All()["proxy/work/password"]
			assert.Assert(t, !kept, "the stale password deleted")
		})
	}
}

func proxyEgress(s string) func(t *testing.T) domain.Egress {
	return func(t *testing.T) domain.Egress {
		t.Helper()
		return domain.ProxyEgress(must(domain.ParseProxy(s)))
	}
}

// errOf is the error of a call that also returns a value.
func errOf[T any](_ T, err error) error { return err }
