// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package builtin_test

import (
	"errors"
	"strings"
	"testing"
	"unicode"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/builtin"
	"github.com/kakala666/cago/internal/domain"
)

func TestTemplates_AreExamplesUsingBuiltInTools(t *testing.T) {
	t.Parallel()
	tools, err := builtin.Tools()
	assert.NilError(t, err)
	templates, err := builtin.Templates()
	assert.NilError(t, err)

	var names []string
	for _, tpl := range templates {
		names = append(names, tpl.Name.String())
		_, err := domain.ResolveTools(tpl.Machine.Tools, tpl.Machine.DefaultTools, tools)
		assert.NilError(t, err, "template %s refers to an unknown tool", tpl.Name)
		assert.Assert(t, tpl.Machine.Identity == nil, "built-in templates must not assume an Identity")
	}
	assert.DeepEqual(t, names, []string{"claude-code-dev", "codex-dev", "offline-analysis"})
}

// A built-in Template's file is the one shipped, not a formatted copy.
func TestCatalog_TemplateFile(t *testing.T) {
	t.Parallel()
	name, err := domain.ParseTemplateName("offline-analysis")
	assert.NilError(t, err)

	tpl, data, err := builtin.Catalog{}.TemplateFile(name)

	assert.NilError(t, err)
	assert.Equal(t, tpl.Name, name)
	assert.Equal(t, string(data), "apiVersion: cago/v1\nkind: Template\nname: offline-analysis\n"+
		"description:\n  en: \"Example: offline analysis, with no access to external networks\"\n"+
		"  zh: \"示例：离线分析，不能访问外部网络\"\negress:\n  mode: offline\n")

	ghost, err := domain.ParseTemplateName("ghost")
	assert.NilError(t, err)
	_, _, err = builtin.Catalog{}.TemplateFile(ghost)
	assert.Assert(t, errors.Is(err, domain.ErrNotFound))
}

// Built-in descriptions come in English and in Chinese, each in its own
// language.
func TestDescriptions_InEnglishAndChinese(t *testing.T) {
	t.Parallel()
	tools, err := builtin.Tools()
	assert.NilError(t, err)
	templates, err := builtin.Templates()
	assert.NilError(t, err)
	descriptions := map[string]domain.Description{}
	for _, d := range tools {
		descriptions["tool "+d.Name.String()] = d.Description
	}
	for _, tpl := range templates {
		descriptions["template "+tpl.Name.String()] = tpl.Description
	}
	hasHan := func(s string) bool {
		return strings.ContainsFunc(s, func(r rune) bool { return unicode.Is(unicode.Han, r) })
	}
	for what, d := range descriptions {
		assert.Assert(t, d.English != "" && !hasHan(d.English), "%s: English %q", what, d.English)
		assert.Assert(t, hasHan(d.Chinese), "%s: Chinese %q", what, d.Chinese)
	}
}

func TestTools_FormACatalog(t *testing.T) {
	t.Parallel()
	tools, err := builtin.Tools()
	assert.NilError(t, err)
	catalog, err := domain.MergeToolCatalogs(tools, nil)
	assert.NilError(t, err, "every required Tool is built in, and none requires itself")

	var defaults, optional []string
	for _, d := range catalog {
		if d.Default {
			defaults = append(defaults, d.Name.String())
		} else {
			optional = append(optional, d.Name.String())
		}
	}
	// ADR-0014: the Golden Image holds the default ones.
	assert.DeepEqual(t, defaults, []string{"build-tools", "cjk-fonts", "curl", "git", "jq", "node", "ripgrep", "unzip"})
	assert.DeepEqual(t, optional, []string{"bun", "claude-code", "codex", "gemini-cli", "opencode", "pi", "uv"})

	resolved, err := domain.ResolveTools(nil, true, catalog)
	assert.NilError(t, err)
	for _, r := range resolved {
		if r.Definition.Name.String() == "node" {
			assert.Equal(t, r.Version, "24", "Node.js defaults to its current LTS line")
		}
	}
}

func TestTools_AICodingToolsComeWithNodeAndUpdate(t *testing.T) {
	t.Parallel()
	tools, err := builtin.Tools()
	assert.NilError(t, err)
	for _, name := range []string{"claude-code", "codex", "gemini-cli", "opencode", "pi"} {
		n, err := domain.ParseToolName(name)
		assert.NilError(t, err)
		resolved, err := domain.ResolveTools([]domain.ToolSelection{{Name: n, Update: true}}, false, tools)
		assert.NilError(t, err, name)
		assert.Equal(t, resolved[0].Definition.Name.String(), "node", "%s is installed with npm", name)
		assert.Assert(t, !resolved[1].Definition.AsRoot, "%s installs into ~, so that it can update itself", name)
	}
}

var _ app.Catalog = builtin.Catalog{}
