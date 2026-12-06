// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// ToolName identifies a Tool, e.g. "node". It follows the Agent name syntax.
type ToolName struct {
	value string
}

// ToolNameError reports an invalid Tool name.
type ToolNameError struct {
	Input string
}

func (e *ToolNameError) Error() string {
	return fmt.Sprintf("invalid tool name %q: use lowercase letters, digits and '-'", e.Input)
}

// ParseToolName validates a Tool name.
func ParseToolName(s string) (ToolName, error) {
	if nameSyntaxProblem(s) != "" || strings.ToLower(s) != s {
		return ToolName{}, &ToolNameError{Input: s}
	}
	return ToolName{value: s}, nil
}

// String returns the name.
func (n ToolName) String() string { return n.value }

// ToolDefinition describes how to install a Tool (ADR-0014). Its script runs
// as a Provision Script with VERSION set, and exits at once when the Machine
// already has the Tool at that version.
type ToolDefinition struct {
	Name        ToolName
	Description string
	// Versions to choose from, the default first; none for a Tool without
	// versions.
	Versions []string
	// Default Tools are installed unless a Machine opts out, and come
	// preinstalled, at their default version, in the Golden Image.
	Default      bool
	AsRoot       bool
	NeedsNetwork bool // its script downloads what the image lacks
	Script       string
}

// DefaultVersion is the version installed when none is asked for.
func (d ToolDefinition) DefaultVersion() string {
	if len(d.Versions) == 0 {
		return ""
	}
	return d.Versions[0]
}

// ToolDefinitionError reports an invalid Tool definition.
type ToolDefinitionError struct {
	Tool    string
	Problem string
}

func (e *ToolDefinitionError) Error() string {
	return fmt.Sprintf("invalid tool definition %q: %s", e.Tool, e.Problem)
}

// Validate checks the required fields and the versions.
func (d ToolDefinition) Validate() error {
	fail := func(problem string) error { return &ToolDefinitionError{Tool: d.Name.value, Problem: problem} }
	switch {
	case d.Name == (ToolName{}):
		return fail("name is required")
	case strings.TrimSpace(d.Script) == "":
		return fail("script is required")
	}
	seen := map[string]bool{}
	for _, v := range d.Versions {
		switch {
		case strings.TrimSpace(v) == "":
			return fail(`version "" is not allowed`)
		case seen[v]:
			return fail(fmt.Sprintf("version %s is listed twice", v))
		}
		seen[v] = true
	}
	return nil
}

// MergeToolCatalogs combines the built-in Tool definitions with the user's.
// A user definition replaces the built-in one of the same name. The result is
// sorted by name. Each list must be valid and free of duplicate names.
func MergeToolCatalogs(builtin, user []ToolDefinition) ([]ToolDefinition, error) {
	byName := map[string]ToolDefinition{}
	for _, list := range [][]ToolDefinition{builtin, user} {
		seen := map[string]bool{}
		for _, d := range list {
			if err := d.Validate(); err != nil {
				return nil, err
			}
			if seen[d.Name.value] {
				return nil, &ToolDefinitionError{Tool: d.Name.value, Problem: "defined more than once"}
			}
			seen[d.Name.value] = true
			byName[d.Name.value] = d
		}
	}
	catalog := make([]ToolDefinition, 0, len(byName))
	for _, d := range byName {
		catalog = append(catalog, d)
	}
	slices.SortFunc(catalog, func(a, b ToolDefinition) int { return cmp.Compare(a.Name.value, b.Name.value) })
	return catalog, nil
}

// ToolSelection is a Machine's choice of a Tool, at a version ("" for the
// default one).
type ToolSelection struct {
	Name    ToolName
	Version string
}

// ResolvedTool is a Tool to install at a version.
type ResolvedTool struct {
	Definition ToolDefinition
	Version    string
}

// Script is the Tool's script with its version: the Provision Script a
// Machine runs, and what builds the Golden Image. A change of version changes
// it, so that it runs again.
func (r ResolvedTool) Script() string {
	return "export VERSION='" + strings.ReplaceAll(r.Version, "'", `'\''`) + "'\n" + r.Definition.Script
}

// UnknownToolError reports a selected Tool missing from the catalog.
type UnknownToolError struct {
	Name string
}

func (e *UnknownToolError) Error() string {
	return fmt.Sprintf("unknown tool %q", e.Name)
}

// ToolVersionError reports a version a Tool does not offer.
type ToolVersionError struct {
	Tool      string
	Version   string
	Available []string
}

func (e *ToolVersionError) Error() string {
	if len(e.Available) == 0 {
		return fmt.Sprintf("tool %q has no versions to choose from", e.Tool)
	}
	return fmt.Sprintf("tool %q has no version %q; choose from %s", e.Tool, e.Version, strings.Join(e.Available, ", "))
}

// ResolveTools returns the Tools a Machine gets: the default ones (unless
// withDefaults is off) at their default versions, in catalog order, changed
// or followed by the selected ones.
func ResolveTools(selected []ToolSelection, withDefaults bool, catalog []ToolDefinition) ([]ResolvedTool, error) {
	var tools []ResolvedTool
	if withDefaults {
		for _, d := range catalog {
			if d.Default {
				tools = append(tools, ResolvedTool{Definition: d, Version: d.DefaultVersion()})
			}
		}
	}
	for _, sel := range selected {
		i := slices.IndexFunc(catalog, func(d ToolDefinition) bool { return d.Name == sel.Name })
		if i < 0 {
			return nil, &UnknownToolError{Name: sel.Name.value}
		}
		d := catalog[i]
		version := sel.Version
		if version == "" {
			version = d.DefaultVersion()
		} else if !slices.Contains(d.Versions, version) {
			return nil, &ToolVersionError{Tool: d.Name.value, Version: version, Available: d.Versions}
		}
		if j := slices.IndexFunc(tools, func(r ResolvedTool) bool { return r.Definition.Name == sel.Name }); j >= 0 {
			tools[j].Version = version
			continue
		}
		tools = append(tools, ResolvedTool{Definition: d, Version: version})
	}
	return tools, nil
}

// ImageKind is the Image a Machine boots from (GLOSSARY).
type ImageKind string

// The Images Cago provides.
const (
	GoldenImage  ImageKind = "golden"
	MinimalImage ImageKind = "minimal"
)

// ParseImageKind validates an Image kind.
func ParseImageKind(s string) (ImageKind, error) {
	switch k := ImageKind(s); k {
	case GoldenImage, MinimalImage:
		return k, nil
	}
	return "", fmt.Errorf("unknown image %q: use %q or %q", s, GoldenImage, MinimalImage)
}

// ToolsToDownload names the Tools that the image does not already hold, in
// order: those a Machine must download at first boot.
func ToolsToDownload(tools []ResolvedTool, image ImageKind) []string {
	var out []string
	for _, r := range tools {
		d := r.Definition
		preinstalled := image == GoldenImage && d.Default && r.Version == d.DefaultVersion()
		if d.NeedsNetwork && !preinstalled {
			out = append(out, d.Name.value)
		}
	}
	return out
}
