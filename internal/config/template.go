// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"fmt"

	"github.com/kakala666/cago/internal/domain"
)

type templateFile struct {
	APIVersion string `yaml:"apiVersion"`
	Kind       string `yaml:"kind"`
	Name       string `yaml:"name"`
	// Description is one text, or "{en: ..., zh: ...}".
	Description any `yaml:"description,omitempty"`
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
	description, err := parseDescription(f.Description)
	if err != nil {
		return domain.Template{}, fieldErr("description", err)
	}
	m := domain.NewMachine(domain.MachineName{})
	if err := applyBody(&m, f.MachineBody); err != nil {
		return domain.Template{}, err
	}
	if err := m.Validate(); err != nil {
		return domain.Template{}, err
	}
	return domain.Template{Name: name, Description: description, Machine: m}, nil
}

// FormatTemplate renders a Template file, e.g. for export.
func FormatTemplate(t domain.Template) ([]byte, error) {
	return encode(templateFile{
		APIVersion:  APIVersion,
		Kind:        "Template",
		Name:        t.Name.String(),
		Description: formatDescription(t.Description),
		MachineBody: formatBody(t.Machine),
	})
}

type toolDefinitionFile struct {
	APIVersion   string   `yaml:"apiVersion"`
	Kind         string   `yaml:"kind"`
	Name         string   `yaml:"name"`
	Description  any      `yaml:"description,omitempty"` // as a Template's
	Versions     []string `yaml:"versions,omitempty"`
	Default      bool     `yaml:"default,omitempty"`
	AsRoot       bool     `yaml:"asRoot,omitempty"`
	NeedsNetwork bool     `yaml:"needsNetwork,omitempty"`
	Requires     []string `yaml:"requires,omitempty"`
	Script       string   `yaml:"script"`
	Update       string   `yaml:"update,omitempty"`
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
	description, err := parseDescription(f.Description)
	if err != nil {
		return domain.ToolDefinition{}, fieldErr("description", err)
	}
	d := domain.ToolDefinition{
		Name: name, Description: description, Versions: f.Versions,
		Default: f.Default, AsRoot: f.AsRoot, NeedsNetwork: f.NeedsNetwork, Script: f.Script, Update: f.Update,
	}
	for i, req := range f.Requires {
		n, err := domain.ParseToolName(req)
		if err != nil {
			return domain.ToolDefinition{}, fieldErr(fmt.Sprintf("requires[%d]", i), err)
		}
		d.Requires = append(d.Requires, n)
	}
	if err := d.Validate(); err != nil {
		return domain.ToolDefinition{}, err
	}
	return d, nil
}
