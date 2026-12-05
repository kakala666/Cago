// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// AgentName identifies an Agent, e.g. "claude-code". It follows the Machine
// name syntax but must already be lowercase and has no reserved words.
type AgentName struct {
	value string
}

// AgentNameError reports an invalid Agent name.
type AgentNameError struct {
	Input string
}

func (e *AgentNameError) Error() string {
	return fmt.Sprintf("invalid agent name %q: use lowercase letters, digits and '-'", e.Input)
}

// ParseAgentName validates an Agent name.
func ParseAgentName(s string) (AgentName, error) {
	if nameSyntaxProblem(s) != "" || strings.ToLower(s) != s {
		return AgentName{}, &AgentNameError{Input: s}
	}
	return AgentName{value: s}, nil
}

// String returns the name.
func (n AgentName) String() string { return n.value }

// AgentDefinition describes how to install, update, configure and launch an
// Agent. Built-in and user-defined Agents use the same definition.
type AgentDefinition struct {
	Name        AgentName
	Description string
	Install     string      // shell command run inside the Machine; required
	Update      string      // shell command; optional
	ConfigDirs  []GuestPath // user-level configuration directories, inside ~
	RequiredEnv []EnvName   // e.g. ANTHROPIC_API_KEY, prompted for in the UI
	Command     string      // launch command, e.g. "claude"; required
}

// AgentDefinitionError reports an invalid Agent definition.
type AgentDefinitionError struct {
	Agent   string
	Problem string
}

func (e *AgentDefinitionError) Error() string {
	return fmt.Sprintf("invalid agent definition %q: %s", e.Agent, e.Problem)
}

// Validate checks the required fields and that config directories lie inside ~.
func (d AgentDefinition) Validate() error {
	fail := func(problem string) error { return &AgentDefinitionError{Agent: d.Name.value, Problem: problem} }
	home := GuestPath{value: GuestHome}
	switch {
	case d.Name == (AgentName{}):
		return fail("name is required")
	case strings.TrimSpace(d.Install) == "":
		return fail("install command is required")
	case strings.TrimSpace(d.Command) == "":
		return fail("launch command is required")
	}
	for _, dir := range d.ConfigDirs {
		if _, inside := dir.relativeTo(home); !inside {
			return fail(fmt.Sprintf("config directory %s must be inside %s", dir, GuestHome))
		}
	}
	return nil
}

// MergeAgentCatalogs combines the built-in Agent definitions with the user's.
// A user definition replaces the built-in one of the same name. The result is
// sorted by name. Each list must be valid and free of duplicate names.
func MergeAgentCatalogs(builtin, user []AgentDefinition) ([]AgentDefinition, error) {
	byName := map[string]AgentDefinition{}
	for _, list := range [][]AgentDefinition{builtin, user} {
		seen := map[string]bool{}
		for _, d := range list {
			if err := d.Validate(); err != nil {
				return nil, err
			}
			if seen[d.Name.value] {
				return nil, &AgentDefinitionError{Agent: d.Name.value, Problem: "defined more than once"}
			}
			seen[d.Name.value] = true
			byName[d.Name.value] = d
		}
	}
	catalog := make([]AgentDefinition, 0, len(byName))
	for _, d := range byName {
		catalog = append(catalog, d)
	}
	slices.SortFunc(catalog, func(a, b AgentDefinition) int { return cmp.Compare(a.Name.value, b.Name.value) })
	return catalog, nil
}

// AgentSelection is a Machine's choice of an Agent to install.
type AgentSelection struct {
	Name       AgentName
	AutoUpdate bool // update every time the Machine starts; off by default
}

// ResolvedAgent is a selected Agent with its definition.
type ResolvedAgent struct {
	Definition AgentDefinition
	AutoUpdate bool
}

// UnknownAgentError reports a selected Agent missing from the catalog.
type UnknownAgentError struct {
	Name string
}

func (e *UnknownAgentError) Error() string {
	return fmt.Sprintf("unknown agent %q", e.Name)
}

// ResolveAgents looks up the selected Agents in the catalog, keeping their order.
func ResolveAgents(selected []AgentSelection, catalog []AgentDefinition) ([]ResolvedAgent, error) {
	resolved := make([]ResolvedAgent, 0, len(selected))
	for _, sel := range selected {
		i := slices.IndexFunc(catalog, func(d AgentDefinition) bool { return d.Name == sel.Name })
		if i < 0 {
			return nil, &UnknownAgentError{Name: sel.Name.value}
		}
		resolved = append(resolved, ResolvedAgent{Definition: catalog[i], AutoUpdate: sel.AutoUpdate})
	}
	return resolved, nil
}

// ConfigMountsUnder returns one Mount per config directory, mapping
// ~/<rel> inside the Machine to base/<rel> on the host. base is either a
// Cago-managed Identity directory or the host user's home.
func (d AgentDefinition) ConfigMountsUnder(base HostPath, writable bool) []Mount {
	home := GuestPath{value: GuestHome}
	mounts := make([]Mount, 0, len(d.ConfigDirs))
	for _, dir := range d.ConfigDirs {
		rel, _ := dir.relativeTo(home) // Validate guarantees dirs lie inside ~
		mounts = append(mounts, Mount{Host: base.Join(rel), Target: dir, Writable: writable})
	}
	return mounts
}
