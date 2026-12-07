// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// TemplateName identifies a Template. It follows the Tool name syntax.
type TemplateName struct {
	value string
}

// TemplateNameError reports an invalid Template name.
type TemplateNameError struct {
	Input string
}

func (e *TemplateNameError) Error() string {
	return fmt.Sprintf("invalid template name %q: use lowercase letters, digits and '-'", e.Input)
}

// ParseTemplateName validates a Template name.
func ParseTemplateName(s string) (TemplateName, error) {
	if nameSyntaxProblem(s) != "" || strings.ToLower(s) != s {
		return TemplateName{}, &TemplateNameError{Input: s}
	}
	return TemplateName{value: s}, nil
}

// String returns the name.
func (n TemplateName) String() string { return n.value }

// Template is a reusable Machine configuration (see GLOSSARY.md). Its Machine
// has no name; it may name a suggested Identity but never holds its contents.
type Template struct {
	Name        TemplateName
	Description Description
	Machine     Machine
}

// Instantiate creates a Machine configuration from the Template. The result
// is a deep copy: later changes to either side do not affect the other.
func (t Template) Instantiate(name MachineName) Machine {
	m := cloneMachine(t.Machine)
	m.Name = name
	return m
}

// TemplateFromMachine exports a Machine's configuration as a Template, with
// one description, kept as English.
func TemplateFromMachine(m Machine, name TemplateName, description string) Template {
	c := cloneMachine(m)
	c.Name = MachineName{}
	c.DisplayName = ""
	return Template{Name: name, Description: Description{English: description}, Machine: c}
}

// cloneMachine deep-copies every slice, map and pointer of m.
func cloneMachine(m Machine) Machine {
	c := m
	if m.Identity != nil {
		id := *m.Identity
		c.Identity = &id
	}
	c.HostAccess = HostAccess{ports: slices.Clone(m.HostAccess.ports)}
	c.PortForwards = slices.Clone(m.PortForwards)
	c.Tools = slices.Clone(m.Tools)
	c.Layer = Layer{
		Env:              maps.Clone(m.Layer.Env),
		Secrets:          slices.Clone(m.Layer.Secrets),
		Mounts:           slices.Clone(m.Layer.Mounts),
		ProvisionScripts: slices.Clone(m.Layer.ProvisionScripts),
		StartupScripts:   slices.Clone(m.Layer.StartupScripts),
	}
	return c
}
