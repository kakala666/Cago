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

// wholeMachine is a Machine configured beyond what a name and a Template
// give, as the new-machine wizard sends it.
func wholeMachine(t *testing.T, name string) domain.Machine {
	t.Helper()
	m := domain.NewMachine(must(domain.ParseMachineName(name)))
	m.DisplayName = "Work"
	m.Resources.CPUs = 2
	m.Resources.Disk = must(domain.ParseSize("20GiB")) // smaller than the default: a new Machine may
	m.Tools = []domain.ToolSelection{{Name: must(domain.ParseToolName("bun"))}}
	m.Layer.Env = map[string]string{"EDITOR": "vim"}
	return m
}

func TestCreateMachineFrom_StoresTheWholeConfiguration(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	ctx := t.Context()
	sub := must(h.svc.Subscribe(""))
	defer sub.Close()
	m := wholeMachine(t, "work")

	version, err := h.svc.CreateMachineFrom(ctx, m, nil)

	assert.NilError(t, err)
	saved, current, err := h.svc.GetMachine(ctx, "work")
	assert.NilError(t, err)
	assert.Equal(t, version, current, "the version of what was stored")
	assert.Equal(t, saved.DisplayName, "Work")
	assert.Equal(t, saved.Resources, m.Resources, "as given, though the disk is below the default")
	assert.Equal(t, saved.Tools[0].Name.String(), "bun")
	assert.DeepEqual(t, saved.Layer.Env, m.Layer.Env)
	assert.DeepEqual(t, next(t, sub), app.Event{Machine: "work", State: app.MachineCreated})
	assert.Equal(t, must(h.runtime.Status(ctx, m.Name)), app.StatusNotCreated)
}

func TestCreateMachineFrom_StoresNothingInvalid(t *testing.T) {
	t.Parallel()
	ghost := must(domain.ParseIdentityName("ghost"))
	tests := []struct {
		name   string
		change func(*domain.Machine)
		check  func(t *testing.T, err error)
	}{
		{"unknown tool", func(m *domain.Machine) {
			m.Tools = []domain.ToolSelection{{Name: must(domain.ParseToolName("nope"))}}
		}, func(t *testing.T, err error) {
			_, ok := errors.AsType[*domain.UnknownToolError](err)
			assert.Assert(t, ok, "got %v", err)
		}},
		{"too little disk", func(m *domain.Machine) {
			m.Resources.Disk = must(domain.ParseSize("1GiB"))
		}, func(t *testing.T, err error) {
			_, ok := errors.AsType[*domain.ResourcesError](err)
			assert.Assert(t, ok, "got %v", err)
		}},
		{"unknown identity", func(m *domain.Machine) { m.Identity = &ghost }, func(t *testing.T, err error) {
			unknown, ok := errors.AsType[*domain.UnknownIdentityError](err)
			assert.Assert(t, ok, "got %v", err)
			assert.Equal(t, unknown.Identity, ghost)
			assert.Assert(t, errors.Is(err, domain.ErrNotFound), "still not found")
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			m := wholeMachine(t, "work")
			tt.change(&m)

			_, err := h.svc.CreateMachineFrom(t.Context(), m, nil)

			tt.check(t, err)
			list, _, err := h.svc.ListMachines(t.Context())
			assert.NilError(t, err)
			assert.Equal(t, len(list), 0, "no Machine left behind")
		})
	}
}

func TestCreateMachineFrom_RefusesAnExistingName(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work", DisplayName: "first"}))

	_, err := h.svc.CreateMachineFrom(t.Context(), wholeMachine(t, "work"), nil)

	assert.Assert(t, errors.Is(err, domain.ErrExists), "got %v", err)
	m := must(h.store.LoadMachine(must(domain.ParseMachineName("work"))))
	assert.Equal(t, m.DisplayName, "first", "the existing one is kept")
}

func TestNewMachine_IsWhatCreateMachineStores(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	ctx := t.Context()

	m, text, err := h.svc.NewMachine(ctx, app.CreateMachineRequest{Name: "Work", Template: "claude-code-dev"})
	assert.NilError(t, err)
	list, _, _ := h.svc.ListMachines(ctx)
	assert.Equal(t, len(list), 0, "nothing stored yet")
	version, err := h.svc.CreateMachineFrom(ctx, m, text)
	assert.NilError(t, err)

	saved, current, _ := h.svc.GetMachine(ctx, "work")
	assert.Equal(t, version, current)
	assert.Equal(t, saved.Tools[0].Name.String(), "claude-code", "from the Template")
}

func TestCreateMachine_WritesOnlyWhatIsGiven(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	ctx := t.Context()

	_, err := h.svc.CreateMachine(ctx, app.CreateMachineRequest{Name: "work", Template: "claude-code-dev"})
	assert.NilError(t, err)

	data, _, err := h.svc.MachineFile(ctx, "work")
	assert.NilError(t, err)
	assert.Equal(t, string(data), "apiVersion: cago/v1\nkind: Machine\nname: work\ntools:\n  - claude-code\n",
		"what the Template writes, as it writes it, and no defaults")
}

func TestReplaceMachine_StoresTheTextAsWritten(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	ctx := t.Context()
	_, err := h.svc.CreateMachine(ctx, app.CreateMachineRequest{Name: "work"})
	assert.NilError(t, err)
	text := "# for the build\napiVersion: cago/v1\nkind: Machine\nname: work\nresources:\n  cpus: 2 # enough\n"
	m, err := config.ParseMachine([]byte(text))
	assert.NilError(t, err)

	version, err := h.svc.ReplaceMachine(ctx, m, []byte(text), "")
	assert.NilError(t, err)

	data, current, err := h.svc.MachineFile(ctx, "work")
	assert.NilError(t, err)
	assert.Equal(t, string(data), text, "comments, and no memory or disk written")
	assert.Equal(t, current, version)
	read, _, err := h.svc.GetMachine(ctx, "work")
	assert.NilError(t, err)
	assert.Equal(t, read.Resources.Memory, domain.DefaultResources().Memory, "the defaults filled in when read")
}

func TestUpdateMachine_ChangesTheFileInPlace(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	ctx := t.Context()
	_, err := h.svc.CreateMachine(ctx, app.CreateMachineRequest{Name: "work"})
	assert.NilError(t, err)
	text := "apiVersion: cago/v1\nkind: Machine\nname: work\n# the project\nsecrets:\n  - A # first\n"
	m, err := config.ParseMachine([]byte(text))
	assert.NilError(t, err)
	_, err = h.svc.ReplaceMachine(ctx, m, []byte(text), "")
	assert.NilError(t, err)

	_, err = h.svc.SetSecret(ctx, app.MachineScope("work"), "B", "value")
	assert.NilError(t, err)

	data, _, err := h.svc.MachineFile(ctx, "work")
	assert.NilError(t, err)
	assert.Equal(t, string(data), text+"  - B\n", "the comments kept, the new name added")
}

func TestCreateMachine_AnUnknownIdentityIsAboutTheIdentity(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	_, err := h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work", Identity: "ghost"})

	_, ok := errors.AsType[*domain.UnknownIdentityError](err)
	assert.Assert(t, ok, "got %v", err)
}

func TestCreateIdentityFrom_StoresTheWholeConfiguration(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	ctx := t.Context()
	sub := must(h.svc.Subscribe(""))
	defer sub.Close()
	id := domain.Identity{Name: must(domain.ParseIdentityName("team")), Description: "公司账号"}
	id.Git.UserName = "me"
	id.Layer.Env = map[string]string{"FROM_IDENTITY": "1"}

	version, err := h.svc.CreateIdentityFrom(ctx, id, nil)

	assert.NilError(t, err)
	saved, current, err := h.svc.GetIdentity(ctx, "team")
	assert.NilError(t, err)
	assert.Equal(t, version, current)
	assert.Equal(t, saved.Description, "公司账号")
	assert.Equal(t, saved.Git, id.Git)
	assert.DeepEqual(t, saved.Layer.Env, id.Layer.Env)
	assert.DeepEqual(t, next(t, sub), app.Event{Identity: &app.IdentityChange{
		Name: "team", Change: app.ChangeCreated, Version: version,
	}})
}

func TestCreateIdentityFrom_StoresNothingInvalid(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	id := domain.Identity{Name: must(domain.ParseIdentityName("team"))}
	id.Layer.Env = map[string]string{"TOKEN": "x"}
	id.Layer.Secrets = []string{"TOKEN"} // both a variable and a Secret

	_, err := h.svc.CreateIdentityFrom(t.Context(), id, nil)

	assert.Assert(t, err != nil)
	list, _ := h.svc.ListIdentities(t.Context())
	assert.Equal(t, len(list), 0, "no Identity left behind")

	must(h.svc.CreateIdentity(t.Context(), "home"))
	_, err = h.svc.CreateIdentityFrom(t.Context(), domain.Identity{Name: must(domain.ParseIdentityName("home"))}, nil)
	assert.Assert(t, errors.Is(err, domain.ErrExists), "got %v", err)
}
