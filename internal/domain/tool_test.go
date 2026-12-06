// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain_test

import (
	"errors"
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

// catalog has two default Tools, one with versions, and an optional one.
func catalog(t *testing.T) []domain.ToolDefinition {
	t.Helper()
	return []domain.ToolDefinition{
		{Name: toolName(t, "node"), Versions: []string{"24", "22"}, Default: true, AsRoot: true, NeedsNetwork: true, Script: "install node $VERSION"},
		{Name: toolName(t, "git"), Default: true, AsRoot: true, NeedsNetwork: true, Script: "apt-get install -y git"},
		{Name: toolName(t, "bun"), NeedsNetwork: true, Script: "curl bun.sh | bash"},
	}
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
