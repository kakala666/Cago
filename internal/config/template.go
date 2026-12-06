// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"fmt"

	"github.com/kakala666/cago/internal/domain"
)

type templateFile struct {
	APIVersion  string `yaml:"apiVersion"`
	Kind        string `yaml:"kind"`
	Name        string `yaml:"name"`
	Description string `yaml:"description,omitempty"`
	MachineBody `yaml:",inline"`
}

// ParseTemplate parses and validates a Template file (kind: Template).
func ParseTemplate(data []byte) (domain.Template, error) {
	var f templateFile
	if err := decode(data, "Template", &f); err != nil {
		return domain.Template{}, err
	}
	name, err := domain.ParseTemplateName(f.Name)
	if err != nil {
		return domain.Template{}, fieldErr("name", err)
	}
	m := domain.NewMachine(domain.MachineName{})
	if err := applyBody(&m, f.MachineBody); err != nil {
		return domain.Template{}, err
	}
	if err := m.Validate(); err != nil {
		return domain.Template{}, err
	}
	return domain.Template{Name: name, Description: f.Description, Machine: m}, nil
}

// FormatTemplate renders a Template file, e.g. for export.
func FormatTemplate(t domain.Template) ([]byte, error) {
	return encode(templateFile{
		APIVersion:  APIVersion,
		Kind:        "Template",
		Name:        t.Name.String(),
		Description: t.Description,
		MachineBody: formatBody(t.Machine),
	})
}

type toolDefinitionFile struct {
	APIVersion   string   `yaml:"apiVersion"`
	Kind         string   `yaml:"kind"`
	Name         string   `yaml:"name"`
	Description  string   `yaml:"description,omitempty"`
	Versions     []string `yaml:"versions,omitempty"`
	Default      bool     `yaml:"default,omitempty"`
	AsRoot       bool     `yaml:"asRoot,omitempty"`
	NeedsNetwork bool     `yaml:"needsNetwork,omitempty"`
	Script       string   `yaml:"script"`
}

// ParseTool parses and validates a Tool definition file (kind: Tool).
func ParseTool(data []byte) (domain.ToolDefinition, error) {
	var f toolDefinitionFile
	if err := decode(data, "Tool", &f); err != nil {
		return domain.ToolDefinition{}, err
	}
	name, err := domain.ParseToolName(f.Name)
	if err != nil {
		return domain.ToolDefinition{}, fieldErr("name", err)
	}
	d := domain.ToolDefinition{
		Name: name, Description: f.Description, Versions: f.Versions,
		Default: f.Default, AsRoot: f.AsRoot, NeedsNetwork: f.NeedsNetwork, Script: f.Script,
	}
	if err := d.Validate(); err != nil {
		return domain.ToolDefinition{}, err
	}
	return d, nil
}

type agentDefinitionFile struct {
	APIVersion  string   `yaml:"apiVersion"`
	Kind        string   `yaml:"kind"`
	Name        string   `yaml:"name"`
	Description string   `yaml:"description,omitempty"`
	Install     string   `yaml:"install"`
	Update      string   `yaml:"update,omitempty"`
	ConfigDirs  []string `yaml:"configDirs,omitempty"`
	RequiredEnv []string `yaml:"requiredEnv,omitempty"`
	Command     string   `yaml:"command"`
}

// ParseAgent parses and validates an Agent definition file (kind: Agent).
func ParseAgent(data []byte) (domain.AgentDefinition, error) {
	var f agentDefinitionFile
	if err := decode(data, "Agent", &f); err != nil {
		return domain.AgentDefinition{}, err
	}
	name, err := domain.ParseAgentName(f.Name)
	if err != nil {
		return domain.AgentDefinition{}, fieldErr("name", err)
	}
	d := domain.AgentDefinition{
		Name:        name,
		Description: f.Description,
		Install:     f.Install,
		Update:      f.Update,
		Command:     f.Command,
	}
	for i, dir := range f.ConfigDirs {
		p, err := domain.ParseGuestPath(dir)
		if err != nil {
			return domain.AgentDefinition{}, fieldErr(fmt.Sprintf("configDirs[%d]", i), err)
		}
		d.ConfigDirs = append(d.ConfigDirs, p)
	}
	for i, env := range f.RequiredEnv {
		n, err := domain.ParseEnvName(env)
		if err != nil {
			return domain.AgentDefinition{}, fieldErr(fmt.Sprintf("requiredEnv[%d]", i), err)
		}
		d.RequiredEnv = append(d.RequiredEnv, n)
	}
	if err := d.Validate(); err != nil {
		return domain.AgentDefinition{}, err
	}
	return d, nil
}
