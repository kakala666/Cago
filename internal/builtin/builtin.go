// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Package builtin holds the Agent definitions and Templates shipped with Cago.
// They are released with each Cago version; users override or extend them
// with their own files in the data directory.
package builtin

import (
	"cmp"
	"embed"
	"fmt"
	"io/fs"
	"slices"

	"github.com/kakala666/cago/internal/config"
	"github.com/kakala666/cago/internal/domain"
)

// The built-in Agents install with "npm install -g" without sudo: the golden
// image sets the npm global prefix inside ~ so Agents can also update themselves.
//
//go:embed agents/*.yaml
var agentFiles embed.FS

//go:embed templates/*.yaml
var templateFiles embed.FS

// The default Tools also build the Golden Image (ADR-0014).
//
//go:embed tools/*.yaml
var toolFiles embed.FS

// Tools returns the built-in Tool definitions, sorted by name.
func Tools() ([]domain.ToolDefinition, error) {
	defs, err := parseAll(toolFiles, "tools", config.ParseTool)
	slices.SortFunc(defs, func(a, b domain.ToolDefinition) int { return cmp.Compare(a.Name.String(), b.Name.String()) })
	return defs, err
}

// Agents returns the built-in Agent definitions, sorted by name.
func Agents() ([]domain.AgentDefinition, error) {
	defs, err := parseAll(agentFiles, "agents", config.ParseAgent)
	slices.SortFunc(defs, func(a, b domain.AgentDefinition) int { return cmp.Compare(a.Name.String(), b.Name.String()) })
	return defs, err
}

// Templates returns the built-in Templates, sorted by name.
func Templates() ([]domain.Template, error) {
	tpls, err := parseAll(templateFiles, "templates", config.ParseTemplate)
	slices.SortFunc(tpls, func(a, b domain.Template) int { return cmp.Compare(a.Name.String(), b.Name.String()) })
	return tpls, err
}

func parseAll[T any](fsys embed.FS, dir string, parse func([]byte) (T, error)) ([]T, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, err
	}
	out := make([]T, 0, len(entries))
	for _, e := range entries {
		data, err := fsys.ReadFile(dir + "/" + e.Name())
		if err != nil {
			return nil, err
		}
		v, err := parse(data)
		if err != nil {
			return nil, fmt.Errorf("built-in %s/%s: %w", dir, e.Name(), err)
		}
		out = append(out, v)
	}
	return out, nil
}

// Catalog exposes the built-in Agents, Templates and Tools through the
// app.Catalog interface.
type Catalog struct{}

// Agents returns the built-in Agent definitions.
func (Catalog) Agents() ([]domain.AgentDefinition, error) { return Agents() }

// Templates returns the built-in Templates.
func (Catalog) Templates() ([]domain.Template, error) { return Templates() }

// Tools returns the built-in Tool definitions.
func (Catalog) Tools() ([]domain.ToolDefinition, error) { return Tools() }
