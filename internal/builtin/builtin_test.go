// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package builtin_test

import (
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/builtin"
	"github.com/kakala666/cago/internal/domain"
)

func TestAgents_AreValidAndComplete(t *testing.T) {
	t.Parallel()
	agents, err := builtin.Agents()
	assert.NilError(t, err)

	catalog, err := domain.MergeAgentCatalogs(agents, nil)
	assert.NilError(t, err, "built-in agents must form a valid catalog")
	var names []string
	for _, d := range catalog {
		names = append(names, d.Name.String()+"="+d.Command)
	}
	assert.DeepEqual(t, names, []string{
		"claude-code=claude", "codex=codex", "gemini-cli=gemini", "opencode=opencode", "pi=pi",
	})
}

func TestTemplates_AreValidAndUseBuiltInAgents(t *testing.T) {
	t.Parallel()
	agents, err := builtin.Agents()
	assert.NilError(t, err)
	templates, err := builtin.Templates()
	assert.NilError(t, err)

	var names []string
	for _, tpl := range templates {
		names = append(names, tpl.Name.String())
		_, err := domain.ResolveAgents(tpl.Machine.Agents, agents)
		assert.NilError(t, err, "template %s refers to an unknown agent", tpl.Name)
		assert.Assert(t, tpl.Machine.Identity == nil, "built-in templates must not assume an Identity")
	}
	assert.DeepEqual(t, names, []string{"claude-code-dev", "codex-dev", "offline-analysis"})
}

var _ app.Catalog = builtin.Catalog{}
