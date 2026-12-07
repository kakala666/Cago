// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain_test

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/domain"
)

func toolName(t *testing.T, s string) domain.ToolName {
	t.Helper()
	n, err := domain.ParseToolName(s)
	assert.NilError(t, err)
	return n
}

func guestPath(t *testing.T, s string) domain.GuestPath {
	t.Helper()
	p, err := domain.ParseGuestPath(s)
	assert.NilError(t, err)
	return p
}

// catalog has two built-in default Tools, one with versions, and optional
// ones.
func catalog(t *testing.T) []domain.ToolDefinition {
	t.Helper()
	return []domain.ToolDefinition{
		{Name: toolName(t, "node"), Versions: []string{"24", "22"}, BuiltIn: true, Default: true, AsRoot: true, NeedsNetwork: true, Script: "install node $VERSION"},
		{Name: toolName(t, "git"), BuiltIn: true, Default: true, AsRoot: true, NeedsNetwork: true, Script: "apt-get install -y git"},
		{Name: toolName(t, "bun"), NeedsNetwork: true, Script: "curl bun.sh | bash"},
		{
			Name: toolName(t, "claude-code"), Requires: []domain.ToolName{toolName(t, "node")}, NeedsNetwork: true,
			Script: "npm install -g claude-code", Update: "npm install -g claude-code@latest",
		},
	}
}

func TestAToolBringsWhatItRequiresBeforeIt(t *testing.T) {
	t.Parallel()
	claude := domain.ToolSelection{Name: toolName(t, "claude-code")}
	got, err := domain.ResolveTools([]domain.ToolSelection{claude}, false, catalog(t))
	assert.NilError(t, err)
	assert.DeepEqual(t, names(got), []string{"node@24", "claude-code@"})

	// The user's version of a requirement wins, wherever they list it.
	node22 := domain.ToolSelection{Name: toolName(t, "node"), Version: "22"}
	got, err = domain.ResolveTools([]domain.ToolSelection{claude, node22}, false, catalog(t))
	assert.NilError(t, err)
	assert.DeepEqual(t, names(got), []string{"node@22", "claude-code@"})

	// With the defaults, node is there already, before it.
	got, err = domain.ResolveTools([]domain.ToolSelection{claude}, true, catalog(t))
	assert.NilError(t, err)
	assert.DeepEqual(t, names(got), []string{"node@24", "git@", "claude-code@"})
}

func TestACatalogMustHoldWhatItsToolsRequire(t *testing.T) {
	t.Parallel()
	missing := domain.ToolDefinition{Name: toolName(t, "a"), Script: "true", Requires: []domain.ToolName{toolName(t, "b")}}
	_, err := domain.MergeToolCatalogs([]domain.ToolDefinition{missing}, nil)
	assert.ErrorContains(t, err, `requires unknown tool "b"`)

	b := domain.ToolDefinition{Name: toolName(t, "b"), Script: "true", Requires: []domain.ToolName{toolName(t, "a")}}
	_, err = domain.MergeToolCatalogs([]domain.ToolDefinition{missing, b}, nil)
	var defErr *domain.ToolDefinitionError
	assert.Assert(t, errors.As(err, &defErr))
	assert.ErrorContains(t, err, "requires itself")
}

func TestToolsUpdatingAtEveryStart(t *testing.T) {
	t.Parallel()
	sel := []domain.ToolSelection{{Name: toolName(t, "claude-code"), Update: true}}
	got, err := domain.ResolveTools(sel, false, catalog(t))
	assert.NilError(t, err)
	assert.Equal(t, got[0].Update, false, "node is only required")
	assert.Equal(t, got[1].Update, true)
	assert.Equal(t, got[1].UpdateScript(), "export VERSION=''\nnpm install -g claude-code@latest")
	assert.DeepEqual(t, domain.ToolsToDownload(got[:1], domain.GoldenImage), []string(nil))
	assert.DeepEqual(t, domain.ToolsToDownload(got, domain.GoldenImage), []string{"claude-code"})

	// An update needs the network even when the image holds the Tool.
	nodeUpdates := []domain.ToolDefinition{{Name: toolName(t, "node"), Default: true, NeedsNetwork: true, Script: "x", Update: "y"}}
	got, err = domain.ResolveTools([]domain.ToolSelection{{Name: toolName(t, "node"), Update: true}}, true, nodeUpdates)
	assert.NilError(t, err)
	assert.DeepEqual(t, domain.ToolsToDownload(got, domain.GoldenImage), []string{"node"})

	_, err = domain.ResolveTools([]domain.ToolSelection{{Name: toolName(t, "git"), Update: true}}, true, catalog(t))
	assert.ErrorContains(t, err, `tool "git" has no update`)
}

func names(tools []domain.ResolvedTool) []string {
	var out []string
	for _, r := range tools {
		out = append(out, r.Definition.Name.String()+"@"+r.Version)
	}
	return out
}

func TestToolDefinitionValidate(t *testing.T) {
	t.Parallel()
	for problem, d := range map[string]domain.ToolDefinition{
		"name is required":            {Script: "true"},
		"script is required":          {Name: toolName(t, "x")},
		"version 22 is listed twice":  {Name: toolName(t, "x"), Script: "true", Versions: []string{"22", "22"}},
		"version \"\" is not allowed": {Name: toolName(t, "x"), Script: "true", Versions: []string{""}},
	} {
		var defErr *domain.ToolDefinitionError
		assert.Assert(t, errors.As(d.Validate(), &defErr), problem)
		assert.ErrorContains(t, d.Validate(), problem)
	}
	assert.NilError(t, catalog(t)[0].Validate())
}

func TestDefaultToolsComeFirstAtTheirDefaultVersions(t *testing.T) {
	t.Parallel()
	got, err := domain.ResolveTools(nil, true, catalog(t))
	assert.NilError(t, err)
	assert.DeepEqual(t, names(got), []string{"node@24", "git@"})
}

func TestSelectedToolsAddToOrChangeTheDefaults(t *testing.T) {
	t.Parallel()
	selected := []domain.ToolSelection{
		{Name: toolName(t, "bun")},
		{Name: toolName(t, "node"), Version: "22"},
	}
	got, err := domain.ResolveTools(selected, true, catalog(t))
	assert.NilError(t, err)
	assert.DeepEqual(t, names(got), []string{"node@22", "git@", "bun@"})
}

func TestWithoutDefaultToolsOnlyTheSelectedOnes(t *testing.T) {
	t.Parallel()
	got, err := domain.ResolveTools([]domain.ToolSelection{{Name: toolName(t, "bun")}}, false, catalog(t))
	assert.NilError(t, err)
	assert.DeepEqual(t, names(got), []string{"bun@"})
}

func TestUnknownToolsAndVersionsAreRefused(t *testing.T) {
	t.Parallel()
	_, err := domain.ResolveTools([]domain.ToolSelection{{Name: toolName(t, "deno")}}, true, catalog(t))
	var unknown *domain.UnknownToolError
	assert.Assert(t, errors.As(err, &unknown), "got %v", err)
	assert.Equal(t, unknown.Name, "deno")

	_, err = domain.ResolveTools([]domain.ToolSelection{{Name: toolName(t, "node"), Version: "18"}}, true, catalog(t))
	var version *domain.ToolVersionError
	assert.Assert(t, errors.As(err, &version), "got %v", err)
	assert.DeepEqual(t, version.Available, []string{"24", "22"})

	_, err = domain.ResolveTools([]domain.ToolSelection{{Name: toolName(t, "git"), Version: "2"}}, true, catalog(t))
	assert.Assert(t, errors.As(err, &version), "a Tool without versions takes none: %v", err)
}

func TestWhatAGoldenImageAlreadyHolds(t *testing.T) {
	t.Parallel()
	selected := []domain.ToolSelection{
		{Name: toolName(t, "bun")},
		{Name: toolName(t, "node"), Version: "22"},
	}
	tools, err := domain.ResolveTools(selected, true, catalog(t))
	assert.NilError(t, err)

	// The golden image holds the default Tools at their default versions:
	// git, but neither node 22 nor bun.
	assert.DeepEqual(t, domain.ToolsToDownload(tools, domain.GoldenImage), []string{"node", "bun"})
	assert.DeepEqual(t, domain.ToolsToDownload(tools, domain.MinimalImage), []string{"node", "git", "bun"})

	defaults, err := domain.ResolveTools(nil, true, catalog(t))
	assert.NilError(t, err)
	assert.Equal(t, len(domain.ToolsToDownload(defaults, domain.GoldenImage)), 0)

	// The image holds the built-in definition: one the user defines, or
	// replaces, is not in it, even as a default Tool.
	own := domain.ToolDefinition{Name: toolName(t, "git"), Default: true, NeedsNetwork: true, Script: "build git"}
	merged, err := domain.MergeToolCatalogs(catalog(t), []domain.ToolDefinition{own})
	assert.NilError(t, err)
	tools, err = domain.ResolveTools(nil, true, merged)
	assert.NilError(t, err)
	assert.DeepEqual(t, domain.ToolsToDownload(tools, domain.GoldenImage), []string{"git"})
}

func TestPreinstalledMeansBuiltInDefaultAtItsDefaultVersion(t *testing.T) {
	t.Parallel()
	own := domain.ToolDefinition{Name: toolName(t, "git"), Default: true, Script: "build git"}
	merged, err := domain.MergeToolCatalogs(catalog(t), []domain.ToolDefinition{own})
	assert.NilError(t, err)
	got := map[string]bool{}
	for _, d := range merged {
		got[d.Name.String()] = d.Preinstalled(d.DefaultVersion())
	}
	assert.DeepEqual(t, got, map[string]bool{"node": true, "git": false, "bun": false, "claude-code": false})
	assert.Assert(t, !merged[slices.IndexFunc(merged, func(d domain.ToolDefinition) bool { return d.Name.String() == "node" })].Preinstalled("22"))
}

func TestMergeToolCatalogsMarksTheBuiltIns(t *testing.T) {
	t.Parallel()
	builtin := []domain.ToolDefinition{{Name: toolName(t, "git"), Script: "x"}, {Name: toolName(t, "jq"), Script: "x"}}
	user := []domain.ToolDefinition{
		{Name: toolName(t, "git"), Script: "y", BuiltIn: true}, // a user file cannot claim to be built in
		{Name: toolName(t, "deno"), Script: "y"},
	}
	merged, err := domain.MergeToolCatalogs(builtin, user)
	assert.NilError(t, err)
	got := map[string]bool{}
	for _, d := range merged {
		got[d.Name.String()] = d.BuiltIn
	}
	assert.DeepEqual(t, got, map[string]bool{"deno": false, "git": false, "jq": true})
}

// sources lists each Tool with why it is installed.
func sources(tools []domain.ResolvedTool) []string {
	var out []string
	for _, r := range tools {
		s := fmt.Sprint(r.Sources)
		out = append(out, r.Definition.Name.String()+"@"+r.Version+" "+s)
	}
	return out
}

func TestEachToolSaysWhyItIsInstalled(t *testing.T) {
	t.Parallel()
	sel := []domain.ToolSelection{{Name: toolName(t, "claude-code")}, {Name: toolName(t, "bun")}}
	got, err := domain.ResolveTools(sel, true, catalog(t))
	assert.NilError(t, err)
	// node is a default Tool, and claude-code requires it.
	assert.DeepEqual(t, sources(got), []string{
		"node@24 [default dependency]",
		"git@ [default]",
		"claude-code@ [selected]",
		"bun@ [selected]",
	})

	// Selected as well: every reason, the selection first.
	sel = append(sel, domain.ToolSelection{Name: toolName(t, "node"), Version: "22"})
	got, err = domain.ResolveTools(sel, false, catalog(t))
	assert.NilError(t, err)
	assert.DeepEqual(t, sources(got), []string{
		"node@22 [selected dependency]",
		"claude-code@ [selected]",
		"bun@ [selected]",
	})
}

func TestParseImageKind(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]domain.ImageKind{"golden": domain.GoldenImage, "minimal": domain.MinimalImage} {
		got, err := domain.ParseImageKind(in)
		assert.NilError(t, err)
		assert.Equal(t, got, want)
	}
	_, err := domain.ParseImageKind("ubuntu")
	assert.ErrorContains(t, err, "golden")
}
