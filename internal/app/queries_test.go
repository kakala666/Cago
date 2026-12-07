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

func TestGetAndReplaceMachine(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"}))

	m, err := h.svc.GetMachine(t.Context(), "work")
	assert.NilError(t, err)
	m.Resources.CPUs = 2
	m.DisplayName = "edited"
	assert.NilError(t, h.svc.ReplaceMachine(t.Context(), m))

	again := must(h.svc.GetMachine(t.Context(), "work"))
	assert.Equal(t, again.DisplayName, "edited")
	assert.Equal(t, again.Resources.CPUs, 2)

	shrink := again
	shrink.Resources.Disk = must(domain.ParseSize("20GiB"))
	var resErr *domain.ResourcesError
	assert.Assert(t, errors.As(h.svc.ReplaceMachine(t.Context(), shrink), &resErr), "same checks as UpdateMachine")

	ghost := domain.NewMachine(must(domain.ParseMachineName("ghost")))
	assert.Assert(t, errors.Is(h.svc.ReplaceMachine(t.Context(), ghost), domain.ErrNotFound))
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

	id := must(h.svc.GetIdentity(t.Context(), "work"))
	id.Git = domain.GitConfig{UserName: "kakala666", Email: "a@example.com"}
	id.Description = "公司账号"
	assert.NilError(t, h.svc.ReplaceIdentity(t.Context(), id))
	assert.Equal(t, must(h.svc.GetIdentity(t.Context(), "work")).Git.UserName, "kakala666")
	ids, _ = h.svc.ListIdentities(t.Context())
	assert.Equal(t, ids[1].Description, "公司账号", "ListIdentities returns the description")

	ghost := domain.Identity{Name: must(domain.ParseIdentityName("ghost"))}
	assert.Assert(t, errors.Is(h.svc.ReplaceIdentity(t.Context(), ghost), domain.ErrNotFound))
}

func TestListTemplates_UserTemplatesOverrideBuiltIns(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	own := domain.Template{
		Name:        must(domain.ParseTemplateName("claude-code-dev")),
		Description: "mine",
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
		got = append(got, s.Template.Name.String()+"/"+origin+"/"+s.Template.Description)
	}
	assert.DeepEqual(t, got, []string{"claude-code-dev/user/mine", "team/user/mine"})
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
