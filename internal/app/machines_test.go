// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package app_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/runtime/fake"
	"github.com/kakala666/cago/internal/store"
)

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// fakeSecrets is an in-memory credential store keyed by "origin/owner/name".
type fakeSecrets map[string]string

func (f fakeSecrets) Secret(_ context.Context, origin domain.SecretOrigin, owner, name string) (string, error) {
	v, ok := f[fmt.Sprintf("%s/%s/%s", origin, owner, name)]
	if !ok {
		return "", domain.ErrNotFound
	}
	return v, nil
}

func (f fakeSecrets) SetSecret(_ context.Context, origin domain.SecretOrigin, owner, name, value string) error {
	f[fmt.Sprintf("%s/%s/%s", origin, owner, name)] = value
	return nil
}

func (f fakeSecrets) DeleteSecret(_ context.Context, origin domain.SecretOrigin, owner, name string) error {
	key := fmt.Sprintf("%s/%s/%s", origin, owner, name)
	if _, ok := f[key]; !ok {
		return domain.ErrNotFound
	}
	delete(f, key)
	return nil
}

type fixedImage struct{}

func (fixedImage) Image(context.Context) (domain.Image, error) {
	return domain.Image{Location: "https://images.example.invalid/debian13.qcow2", Arch: "x86_64", Digest: "sha256:00"}, nil
}

type fixedHost struct{}

func (fixedHost) Language() domain.Language { return must(domain.ParseLanguage("zh_CN")) }
func (fixedHost) Timezone() domain.Timezone { return must(domain.ParseTimezone("Asia/Shanghai")) }
func (fixedHost) HomeDir() domain.HostPath  { return must(domain.ParseHostPath("C:/Users/me")) }

type fixedCatalog struct{}

func (fixedCatalog) Agents() ([]domain.AgentDefinition, error) {
	return []domain.AgentDefinition{
		{
			Name: must(domain.ParseAgentName("claude-code")), Install: "npm i -g claude", Command: "claude",
			ConfigDirs: []domain.GuestPath{must(domain.ParseGuestPath("~/.claude"))},
		},
		{Name: must(domain.ParseAgentName("codex")), Install: "npm i -g codex", Command: "codex"},
	}, nil
}

func (fixedCatalog) Templates() ([]domain.Template, error) {
	m := domain.NewMachine(domain.MachineName{})
	m.Agents = []domain.AgentSelection{{Name: must(domain.ParseAgentName("claude-code"))}}
	return []domain.Template{{Name: must(domain.ParseTemplateName("claude-code-dev")), Machine: m}}, nil
}

type harness struct {
	svc     *app.Service
	runtime *fake.Runtime
	store   *store.Store
	secrets fakeSecrets
}

func newHarness(t *testing.T) harness {
	t.Helper()
	st := must(store.Open(t.TempDir()))
	rt := fake.New()
	secrets := fakeSecrets{}
	svc := app.New(app.Deps{
		Store: st, Runtime: rt, Secrets: secrets, Images: fixedImage{}, Host: fixedHost{}, Catalog: fixedCatalog{},
	})
	return harness{svc: svc, runtime: rt, store: st, secrets: secrets}
}

func TestCreateMachine_FromABuiltInTemplate(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	m, err := h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "Work", Template: "claude-code-dev"})

	assert.NilError(t, err)
	assert.Equal(t, m.Name.String(), "work")
	assert.Equal(t, len(m.Agents), 1)
	saved := must(h.store.LoadMachine(m.Name))
	assert.Equal(t, saved.Agents[0].Name.String(), "claude-code")
	assert.Equal(t, must(h.runtime.Status(t.Context(), m.Name)), app.StatusNotCreated,
		"the VM itself is created on first start")
}

func TestCreateMachine_Rejections(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	_, err := h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"})
	assert.NilError(t, err)

	tests := []struct {
		name string
		req  app.CreateMachineRequest
		is   error
		as   any
	}{
		{"existing name", app.CreateMachineRequest{Name: "WORK"}, domain.ErrExists, nil},
		{"unknown template", app.CreateMachineRequest{Name: "a", Template: "nope"}, domain.ErrNotFound, nil},
		{"unknown identity", app.CreateMachineRequest{Name: "b", Identity: "ghost"}, domain.ErrNotFound, nil},
		{"invalid name", app.CreateMachineRequest{Name: "ls"}, nil, new(*domain.MachineNameError)},
	}
	for _, tt := range tests {
		_, err := h.svc.CreateMachine(t.Context(), tt.req)
		if tt.is != nil {
			assert.Assert(t, errors.Is(err, tt.is), "%s: got %v", tt.name, err)
		} else {
			assert.Assert(t, errors.As(err, tt.as), "%s: got %v", tt.name, err)
		}
	}
}

func createIdentity(t *testing.T, h harness) {
	t.Helper()
	id := domain.Identity{
		Name: must(domain.ParseIdentityName("work")),
		Layer: domain.Layer{
			Env:     map[string]string{"FROM_IDENTITY": "1"},
			Secrets: []string{"ANTHROPIC_API_KEY"},
			Mounts: []domain.Mount{{
				Host:     must(domain.ParseHostPath(`C:\ids\work\claude`)),
				Target:   must(domain.ParseGuestPath("~/.claude")),
				Writable: true,
			}},
		},
	}
	assert.NilError(t, h.store.CreateIdentity(id))
}

func TestStartMachine_AssemblesTheFullSpec(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	createIdentity(t, h)
	h.secrets["identity/work/ANTHROPIC_API_KEY"] = "sk-ant-test"
	m := must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{
		Name: "work", Template: "claude-code-dev", Identity: "work",
	}))

	assert.NilError(t, h.svc.StartMachine(t.Context(), "work"))

	assert.Equal(t, must(h.runtime.Status(t.Context(), m.Name)), app.StatusRunning)
	spec := h.runtime.LastSpec(m.Name)
	assert.Equal(t, spec.Combined.Env["FROM_IDENTITY"], "1", "the Identity is combined in")
	assert.Equal(t, spec.Combined.Mounts[0].Target.String(), "/home/cago/.claude")
	assert.DeepEqual(t, spec.Secrets, map[string]string{"ANTHROPIC_API_KEY": "sk-ant-test"})
	assert.Equal(t, spec.Agents[0].Definition.Command, "claude", "Agents are resolved in the catalog")
	assert.Equal(t, spec.Machine.Locale.Language.String(), "zh_CN.UTF-8", "follow-the-host is resolved")
	assert.Equal(t, spec.Machine.Locale.Timezone.String(), "Asia/Shanghai")
	assert.Equal(t, spec.Image.Arch, "x86_64")
}

func TestStartMachine_RefusesWhenASecretIsMissing(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	createIdentity(t, h)
	m := must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work", Identity: "work"}))

	err := h.svc.StartMachine(t.Context(), "work")

	var missing *app.MissingSecretError
	assert.Assert(t, errors.As(err, &missing), "got %v", err)
	assert.Equal(t, missing.Name, "ANTHROPIC_API_KEY")
	assert.Equal(t, missing.Origin, domain.FromIdentity)
	assert.Equal(t, must(h.runtime.Status(t.Context(), m.Name)), app.StatusNotCreated, "nothing was started")
}

func TestStopAndDeleteMachine(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	m := must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"}))
	assert.NilError(t, h.svc.StartMachine(t.Context(), "work"))

	assert.NilError(t, h.svc.StopMachine(t.Context(), "work"))
	assert.Equal(t, must(h.runtime.Status(t.Context(), m.Name)), app.StatusStopped)

	assert.NilError(t, h.svc.StartMachine(t.Context(), "work"))
	assert.NilError(t, h.svc.DeleteMachine(t.Context(), "work"), "a running Machine is stopped, then deleted")
	assert.Equal(t, must(h.runtime.Status(t.Context(), m.Name)), app.StatusNotCreated)
	_, err := h.store.LoadMachine(m.Name)
	assert.Assert(t, errors.Is(err, domain.ErrNotFound))

	assert.Assert(t, errors.Is(h.svc.StopMachine(t.Context(), "work"), domain.ErrNotFound))
	assert.Assert(t, errors.Is(h.svc.DeleteMachine(t.Context(), "work"), domain.ErrNotFound))
}

func TestUpdateMachine_ValidatesTheChange(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"}))

	err := h.svc.UpdateMachine(t.Context(), "work", func(m *domain.Machine) error {
		m.Resources.Disk = must(domain.ParseSize("50GiB"))
		return nil
	})
	var resErr *domain.ResourcesError
	assert.Assert(t, errors.As(err, &resErr), "the disk can only grow, got %v", err)

	assert.NilError(t, h.svc.UpdateMachine(t.Context(), "work", func(m *domain.Machine) error {
		m.Resources.CPUs = 2
		return nil
	}))
	assert.Equal(t, must(h.store.LoadMachine(must(domain.ParseMachineName("work")))).Resources.CPUs, 2)

	err = h.svc.UpdateMachine(t.Context(), "work", func(m *domain.Machine) error {
		m.Agents = []domain.AgentSelection{{Name: must(domain.ParseAgentName("gemini-cli"))}}
		return nil
	})
	var unknown *domain.UnknownAgentError
	assert.Assert(t, errors.As(err, &unknown), "agents are checked against the catalog, got %v", err)
}

func TestListMachines_IncludesStatus(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "beta"}))
	must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "alpha"}))
	assert.NilError(t, h.svc.StartMachine(t.Context(), "beta"))

	list, problems, err := h.svc.ListMachines(t.Context())

	assert.NilError(t, err)
	assert.Equal(t, len(problems), 0)
	var got []string
	for _, s := range list {
		got = append(got, s.Machine.Name.String()+"="+string(s.Status))
	}
	assert.DeepEqual(t, got, []string{"alpha=not-created", "beta=running"})
}
