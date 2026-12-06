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

func TestTools_DefaultsAndVersions(t *testing.T) {
	t.Parallel()
	tools, err := builtin.Tools()
	assert.NilError(t, err)
	var defaults, optional []string
	for _, d := range tools {
		assert.NilError(t, d.Validate())
		if d.Default {
			defaults = append(defaults, d.Name.String())
		} else {
			optional = append(optional, d.Name.String())
		}
	}
	// ADR-0014: the Golden Image holds the default ones.
	assert.DeepEqual(t, defaults, []string{"build-tools", "cjk-fonts", "curl", "git", "jq", "node", "ripgrep", "unzip"})
	assert.DeepEqual(t, optional, []string{"bun", "uv"})

	resolved, err := domain.ResolveTools(nil, true, tools)
	assert.NilError(t, err)
	for _, r := range resolved {
		if r.Definition.Name.String() == "node" {
			assert.Equal(t, r.Version, "24", "Node.js defaults to its current LTS line")
		}
	}
}

var _ app.Catalog = builtin.Catalog{}
