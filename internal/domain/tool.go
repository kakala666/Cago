// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// ToolName identifies a Tool, e.g. "node". It follows the Machine name syntax
// but must already be lowercase and has no reserved words.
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
	Description Description
	// Versions to choose from, the default first; none for a Tool without
	// versions.
	Versions []string
	// BuiltIn is set for a definition that ships with Cago, not one the user
	// defines or replaces; MergeToolCatalogs sets it.
	BuiltIn bool
	// Default Tools are installed unless a Machine opts out. The built-in
	// ones come preinstalled, at their default version, in the Golden Image.
	Default      bool
	AsRoot       bool
	NeedsNetwork bool // its script downloads what the image lacks
	Script       string
	// Requires names the Tools installed before it, which come with it.
	Requires []ToolName
	// Update, if any, updates the Tool; a Machine may run it at every start.
	Update string
}

// DefaultVersion is the version installed when none is asked for.
func (d ToolDefinition) DefaultVersion() string {
	if len(d.Versions) == 0 {
		return ""
	}
	return d.Versions[0]
}

// Preinstalled reports whether the Golden Image holds the Tool at the
// version: a built-in default Tool at its default version, since the image is
// built from the built-in definitions (ADR-0014).
func (d ToolDefinition) Preinstalled(version string) bool {
	return d.BuiltIn && d.Default && version == d.DefaultVersion()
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
// sorted by name, its built-in definitions marked BuiltIn. Each list must be
// valid and free of duplicate names.
func MergeToolCatalogs(builtin, user []ToolDefinition) ([]ToolDefinition, error) {
	byName := map[string]ToolDefinition{}
	for i, list := range [][]ToolDefinition{builtin, user} {
		seen := map[string]bool{}
		for _, d := range list {
			if err := d.Validate(); err != nil {
				return nil, err
			}
			if seen[d.Name.value] {
				return nil, &ToolDefinitionError{Tool: d.Name.value, Problem: "defined more than once"}
			}
			seen[d.Name.value] = true
			d.BuiltIn = i == 0
			byName[d.Name.value] = d
		}
	}
	catalog := make([]ToolDefinition, 0, len(byName))
	for _, d := range byName {
		catalog = append(catalog, d)
	}
	slices.SortFunc(catalog, func(a, b ToolDefinition) int { return cmp.Compare(a.Name.value, b.Name.value) })
	if err := checkRequires(byName); err != nil {
		return nil, err
	}
	return catalog, nil
}

// checkRequires checks that every required Tool exists and that no Tool
// requires itself, directly or through others.
func checkRequires(byName map[string]ToolDefinition) error {
	const (
		visiting = 1
		done     = 2
	)
	state := map[string]int{}
	var visit func(name string, path []string) error
	visit = func(name string, path []string) error {
		switch state[name] {
		case done:
			return nil
		case visiting:
			return &ToolDefinitionError{Tool: path[0], Problem: "requires itself: " + strings.Join(append(path, name), " → ")}
		}
		state[name] = visiting
		for _, req := range byName[name].Requires {
			if _, ok := byName[req.value]; !ok {
				return &ToolDefinitionError{Tool: name, Problem: fmt.Sprintf("requires unknown tool %q", req.value)}
			}
			if err := visit(req.value, append(path, name)); err != nil {
				return err
			}
		}
		state[name] = done
		return nil
	}
	names := make([]string, 0, len(byName))
	for name := range byName {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		if err := visit(name, nil); err != nil {
			return err
		}
	}
	return nil
}

// ToolSelection is a Machine's choice of a Tool, at a version ("" for the
// default one).
type ToolSelection struct {
	Name    ToolName
	Version string
	Update  bool // update it at every start; off by default
}

// ToolSource is why a Machine gets a Tool.
type ToolSource string

// The reasons for a Tool, in the order they are listed.
const (
	ToolSelected   ToolSource = "selected"   // the Machine selects it
	ToolDefault    ToolSource = "default"    // a default Tool, not opted out of
	ToolDependency ToolSource = "dependency" // another Tool requires it
	ToolLocale     ToolSource = "locale"     // the language needs it (ADR-0015)
)

var toolSourceOrder = []ToolSource{ToolSelected, ToolDefault, ToolDependency, ToolLocale}

// ResolvedTool is a Tool to install at a version.
type ResolvedTool struct {
	Definition ToolDefinition
	Version    string
	Update     bool // run its update at every start
	// Sources are all the reasons for it, in the order of toolSourceOrder:
	// the first is the main one.
	Sources []ToolSource
}

// Preinstalled reports whether the Golden Image holds the Tool at its
// version.
func (r ResolvedTool) Preinstalled() bool { return r.Definition.Preinstalled(r.Version) }

func (r *ResolvedTool) addSource(s ToolSource) {
	if slices.Contains(r.Sources, s) {
		return
	}
	r.Sources = append(r.Sources, s)
	slices.SortFunc(r.Sources, func(a, b ToolSource) int {
		return cmp.Compare(slices.Index(toolSourceOrder, a), slices.Index(toolSourceOrder, b))
	})
}

// Script is the Tool's script with its version: the Provision Script a
// Machine runs, and what builds the Golden Image. A change of version changes
// it, so that it runs again.
func (r ResolvedTool) Script() string {
	return r.withVersion(r.Definition.Script)
}

// UpdateScript is the Tool's update with its version: the Startup Script of a
// Machine that updates the Tool at every start.
func (r ResolvedTool) UpdateScript() string {
	return r.withVersion(r.Definition.Update)
}

func (r ResolvedTool) withVersion(script string) string {
	return "export VERSION='" + strings.ReplaceAll(r.Version, "'", `'\''`) + "'\n" + script
}

// ToolUpdateError reports an update asked of a Tool that has none.
type ToolUpdateError struct {
	Tool string
}

func (e *ToolUpdateError) Error() string {
	return fmt.Sprintf("tool %q has no update to run at start", e.Tool)
}

// UnknownToolError reports a selected Tool missing from the catalog.
type UnknownToolError struct {
	Name string
}

func (e *UnknownToolError) Error() string {
	return fmt.Sprintf("unknown tool %q", e.Name)
}

// SelectedToolError is Err, about the Index-th Tool selected, from 0.
type SelectedToolError struct {
	Index int
	Err   error
}

func (e *SelectedToolError) Error() string { return e.Err.Error() }

func (e *SelectedToolError) Unwrap() error { return e.Err }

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
// withDefaults is off) in catalog order, then the selected ones, each preceded
// by the Tools it requires. A Tool is installed at the version selected for
// it, or else at its default one. Each says why it is installed.
func ResolveTools(selected []ToolSelection, withDefaults bool, catalog []ToolDefinition) ([]ResolvedTool, error) {
	return resolveTools(selected, withDefaults, nil, catalog)
}

// ResolveMachineTools returns the Tools the Machine gets (see ResolveTools),
// with those its language needs last. A language that follows the host must
// be resolved to the host's first: as it is, it needs none.
func ResolveMachineTools(m Machine, catalog []ToolDefinition) ([]ResolvedTool, error) {
	return resolveTools(m.Tools, m.DefaultTools, localeTools(m.Locale.Language), catalog)
}

func resolveTools(selected []ToolSelection, withDefaults bool, locale []ToolName, catalog []ToolDefinition) ([]ResolvedTool, error) {
	byName := map[string]ToolDefinition{}
	for _, d := range catalog {
		byName[d.Name.value] = d
	}
	type want struct {
		name   string
		source ToolSource
	}
	var wanted []want
	if withDefaults {
		for _, d := range catalog {
			if d.Default {
				wanted = append(wanted, want{d.Name.value, ToolDefault})
			}
		}
	}
	chosen := map[string]ToolSelection{}
	for i, sel := range selected {
		d, ok := byName[sel.Name.value]
		switch {
		case !ok:
			return nil, &SelectedToolError{Index: i, Err: &UnknownToolError{Name: sel.Name.value}}
		case sel.Version != "" && !slices.Contains(d.Versions, sel.Version):
			return nil, &SelectedToolError{Index: i, Err: &ToolVersionError{Tool: d.Name.value, Version: sel.Version, Available: d.Versions}}
		case sel.Update && strings.TrimSpace(d.Update) == "":
			return nil, &SelectedToolError{Index: i, Err: &ToolUpdateError{Tool: d.Name.value}}
		}
		chosen[sel.Name.value] = sel
		wanted = append(wanted, want{sel.Name.value, ToolSelected})
	}
	for _, name := range locale {
		wanted = append(wanted, want{name.value, ToolLocale})
	}

	var tools []ResolvedTool
	index := map[string]int{} // where a Tool is in tools, -1 while adding it
	var add func(name string, source ToolSource) error
	add = func(name string, source ToolSource) error {
		if i, ok := index[name]; ok {
			if i >= 0 {
				tools[i].addSource(source)
			}
			return nil // -1 also ends a loop in a catalog not checked by MergeToolCatalogs
		}
		index[name] = -1
		d, ok := byName[name]
		if !ok {
			return &UnknownToolError{Name: name}
		}
		for _, req := range d.Requires {
			if err := add(req.value, ToolDependency); err != nil {
				return err
			}
		}
		version := cmp.Or(chosen[name].Version, d.DefaultVersion())
		index[name] = len(tools)
		tools = append(tools, ResolvedTool{Definition: d, Version: version, Update: chosen[name].Update, Sources: []ToolSource{source}})
		return nil
	}
	for _, w := range wanted {
		if err := add(w.name, w.source); err != nil {
			return nil, err
		}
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
	return "", &ImageKindError{Input: s}
}

// ImageKindError reports an Image kind that is neither golden nor minimal.
type ImageKindError struct {
	Input string
}

func (e *ImageKindError) Error() string {
	return fmt.Sprintf("unknown image %q: use %q or %q", e.Input, GoldenImage, MinimalImage)
}

// ToolsToDownload names the Tools that need the network, in order: those the
// image does not already hold, which a Machine downloads at first boot, and
// those it updates at every start.
func ToolsToDownload(tools []ResolvedTool, image ImageKind) []string {
	var out []string
	for _, r := range tools {
		preinstalled := image == GoldenImage && r.Preinstalled()
		if r.Update || r.Definition.NeedsNetwork && !preinstalled {
			out = append(out, r.Definition.Name.value)
		}
	}
	return out
}
