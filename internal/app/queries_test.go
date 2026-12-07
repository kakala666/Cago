// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package app_test

import (
	"errors"
	"fmt"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/domain"
)

func TestGetAndReplaceMachine(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"}))

	m, _, err := h.svc.GetMachine(t.Context(), "work")
	assert.NilError(t, err)
	m.Resources.CPUs = 2
	m.DisplayName = "edited"
	_, err = h.svc.ReplaceMachine(t.Context(), m, nil, "")
	assert.NilError(t, err)

	again, _, err := h.svc.GetMachine(t.Context(), "work")
	assert.NilError(t, err)
	assert.Equal(t, again.DisplayName, "edited")
	assert.Equal(t, again.Resources.CPUs, 2)

	shrink := again
	shrink.Resources.Disk = must(domain.ParseSize("20GiB"))
	var resErr *domain.ResourcesError
	_, err = h.svc.ReplaceMachine(t.Context(), shrink, nil, "")
	assert.Assert(t, errors.As(err, &resErr), "same checks as UpdateMachine")

	ghost := domain.NewMachine(must(domain.ParseMachineName("ghost")))
	_, err = h.svc.ReplaceMachine(t.Context(), ghost, nil, "")
	assert.Assert(t, errors.Is(err, domain.ErrNotFound))
}

func TestIdentitiesQueriesAndReplace(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	must(h.svc.CreateIdentity(t.Context(), "work"))
	must(h.svc.CreateIdentity(t.Context(), "home"))

	ids, problems := h.svc.ListIdentities(t.Context())
	assert.Equal(t, len(problems), 0)
	assert.Equal(t, len(ids), 2)
	assert.Equal(t, ids[0].Name.String(), "home")

	id, _, err := h.svc.GetIdentity(t.Context(), "work")
	assert.NilError(t, err)
	id.Git = domain.GitConfig{UserName: "kakala666", Email: "a@example.com"}
	id.Description = "公司账号"
	_, err = h.svc.ReplaceIdentity(t.Context(), id, nil, "")
	assert.NilError(t, err)
	again, _, err := h.svc.GetIdentity(t.Context(), "work")
	assert.NilError(t, err)
	assert.Equal(t, again.Git.UserName, "kakala666")
	ids, _ = h.svc.ListIdentities(t.Context())
	assert.Equal(t, ids[1].Description, "公司账号", "ListIdentities returns the description")

	ghost := domain.Identity{Name: must(domain.ParseIdentityName("ghost"))}
	_, err = h.svc.ReplaceIdentity(t.Context(), ghost, nil, "")
	assert.Assert(t, errors.Is(err, domain.ErrNotFound))
}

func TestListTemplates_UserTemplatesOverrideBuiltIns(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	own := domain.Template{
		Name:        must(domain.ParseTemplateName("claude-code-dev")),
		Description: domain.Description{English: "mine"},
		Machine:     domain.NewMachine(domain.MachineName{}),
	}
	assert.NilError(t, h.store.SaveTemplate(own))
	extra := own
	extra.Name = must(domain.ParseTemplateName("team"))
	assert.NilError(t, h.store.SaveTemplate(extra))

	list, problems, err := h.svc.ListTemplates(t.Context())

	assert.NilError(t, err)
	assert.Equal(t, len(problems), 0)
	var got []string
	for _, s := range list {
		origin := "user"
		if s.BuiltIn {
			origin = "built-in"
		}
		got = append(got, s.Template.Name.String()+"/"+origin+"/"+s.Template.Description.English)
	}
	assert.DeepEqual(t, got, []string{"claude-code-dev/user/mine", "team/user/mine"})
}

// installed lists the Machine's Tools with why each is installed.
func installed(t *testing.T, h harness, name string) []string {
	t.Helper()
	tools, err := h.svc.MachineTools(t.Context(), name)
	assert.NilError(t, err)
	var got []string
	for _, r := range tools {
		got = append(got, fmt.Sprint(r.Definition.Name, "@", r.Version, " ", r.Sources))
	}
	return got
}

func TestMachineTools_AsAtStart(t *testing.T) {
	t.Parallel()
	h := newHarness(t) // the host's language is Chinese
	m := must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"}))

	// Following the host's language, the default fonts are also the
	// language's; node is a default Tool that claude-code requires.
	assert.NilError(t, h.svc.UpdateMachine(t.Context(), "work", func(m *domain.Machine) error {
		m.Tools = []domain.ToolSelection{{Name: must(domain.ParseToolName("claude-code"))}}
		return nil
	}))
	assert.DeepEqual(t, installed(t, h, "work"), []string{
		"cjk-fonts@ [default locale]",
		"git@ [default]",
		"node@24 [default dependency]",
		"claude-code@ [selected]",
	})

	// Without the defaults, in English: only what is selected, and what it
	// requires.
	assert.NilError(t, h.svc.UpdateMachine(t.Context(), "work", func(m *domain.Machine) error {
		m.DefaultTools = false
		m.Locale.Language = must(domain.ParseLanguage("en_US"))
		return nil
	}))
	assert.DeepEqual(t, installed(t, h, "work"), []string{"node@24 [dependency]", "claude-code@ [selected]"})

	// A Tool that is no longer defined: an error says which.
	m.Tools = []domain.ToolSelection{{Name: must(domain.ParseToolName("deno"))}}
	_, err := h.store.SaveMachine(m, nil)
	assert.NilError(t, err)
	_, err = h.svc.MachineTools(t.Context(), "work")
	var unknown *domain.UnknownToolError
	assert.Assert(t, errors.As(err, &unknown), "got %v", err)
	assert.Equal(t, unknown.Name, "deno")

	_, err = h.svc.MachineTools(t.Context(), "ghost")
	assert.Assert(t, errors.Is(err, domain.ErrNotFound))
}

func TestListTools_MarksBuiltIns(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	list, problems, err := h.svc.ListTools(t.Context())

	assert.NilError(t, err)
	assert.Equal(t, len(problems), 0)
	var got []string
	for _, s := range list {
		assert.Assert(t, s.BuiltIn)
		got = append(got, s.Definition.Name.String())
	}
	assert.DeepEqual(t, got, []string{"bun", "cjk-fonts", "claude-code", "git", "node"})
}
