// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"context"
	"errors"
	"reflect"

	"github.com/goccy/go-yaml"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/config"
)

// MachineSettings are the parts of a Machine's configuration the settings
// form edits. They are named and nested as in machine.yaml, so the path of
// a field in an error (e.g. "resources.disk") names the form's field too;
// the form groups them into sections. A field the form covers is added here
// with its machine.yaml name; the rest of the configuration is edited in
// the YAML and kept as it is by the form.
type MachineSettings struct {
	// DisplayName is "" for none.
	DisplayName string `json:"displayName" yaml:"displayName"`
	// Identity is the bound Identity's name, "" for none.
	Identity  string           `json:"identity" yaml:"identity"`
	Resources ResourceSettings `json:"resources" yaml:"resources"`
	AutoStart bool             `json:"autoStart" yaml:"autoStart"`
	// IdleStop is how long the Machine may idle before it stops, as "30m"
	// or "2h"; "" for never.
	IdleStop string `json:"idleStop" yaml:"idleStop"`
}

// ResourceSettings are what the Machine is given of the host, as the form
// edits them. The disk can only grow.
type ResourceSettings struct {
	CPUs   int    `json:"cpus" yaml:"cpus"`
	Memory string `json:"memory" yaml:"memory"` // e.g. "8GiB"
	Disk   string `json:"disk" yaml:"disk"`
}

// MachineConfig is a Machine's configuration, to edit: the whole
// machine.yaml, the form's part of it, and the version it is at, to save
// with. Version is "" from a cagod that has none: saves are not checked.
type MachineConfig struct {
	YAML     string          `json:"yaml"`
	Settings MachineSettings `json:"settings"`
	Version  string          `json:"version"`
}

// Config returns the named Machine's configuration, to edit.
func (s *MachineService) Config(ctx context.Context, name string) (MachineConfig, error) {
	c, err := s.b.client(ctx)
	if err != nil {
		return MachineConfig{}, err
	}
	resp, err := c.GetMachineConfig(ctx, &cagov1.GetMachineConfigRequest{Name: name})
	if err != nil {
		return MachineConfig{}, s.b.uiErrorAbout(err, name)
	}
	settings, err := s.YAMLToSettings(resp.GetYaml())
	if err != nil {
		return MachineConfig{}, err
	}
	return MachineConfig{YAML: resp.GetYaml(), Settings: settings, Version: resp.GetVersion()}, nil
}

// YAMLToSettings reads the form's part of a machine.yaml text, as the form
// shows it after the YAML was edited. A text cagod would refuse fails with
// the field and the line it is about.
func (s *MachineService) YAMLToSettings(text string) (MachineSettings, error) {
	m, err := config.ParseMachine([]byte(text))
	if err != nil {
		return MachineSettings{}, s.b.configError(err, text)
	}
	// Read from the formatted text, which writes every field as the form
	// does: the effective resources, durations as "30m".
	data, err := config.FormatMachine(m)
	if err != nil {
		return MachineSettings{}, s.b.uiError(err)
	}
	var settings MachineSettings
	if err := yaml.Unmarshal(data, &settings); err != nil {
		return MachineSettings{}, s.b.uiError(err)
	}
	return settings, nil
}

// SettingsToYAML writes settings into the machine.yaml text, keeping
// everything else in it, and returns the result, formatted as cagod does.
// A setting cagod would refuse fails with its field.
func (s *MachineService) SettingsToYAML(text string, settings MachineSettings) (string, error) {
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		if _, parseErr := config.ParseMachine([]byte(text)); parseErr != nil {
			err = parseErr
		}
		return "", s.b.configError(err, text)
	}
	form, err := asMap(settings)
	if err != nil {
		return "", s.b.uiError(err)
	}
	if doc == nil {
		doc = map[string]any{}
	}
	merge(doc, form)
	merged, err := yaml.Marshal(doc)
	if err != nil {
		return "", s.b.uiError(err)
	}
	m, err := config.ParseMachine(merged)
	if err != nil {
		return "", s.b.configError(err, string(merged))
	}
	out, err := config.FormatMachine(m)
	if err != nil {
		return "", s.b.uiError(err)
	}
	return string(out), nil
}

// SaveConfig replaces the named Machine's configuration with the
// machine.yaml text, if it is still at version, the one the text was read
// at (code config-changed if not; "" not to check), and returns the version
// it is at now. It takes effect at the next start. An error about a field
// or a line of the text says which (Field, Line). The text must name the
// Machine (code machine-renamed).
func (s *MachineService) SaveConfig(ctx context.Context, name, text, version string) (string, error) {
	c, err := s.b.client(ctx)
	if err != nil {
		return "", err
	}
	// The API replaces the Machine the text names: another name would
	// overwrite another Machine.
	local, localErr := config.ParseMachine([]byte(text))
	if localErr == nil && local.Name.String() != name {
		return "", &ServiceError{
			Code: CodeRenamed, Message: s.b.printer().T("error.machine-renamed", name),
			Field: "name", Line: config.FieldLine([]byte(text), "name"),
		}
	}
	resp, err := c.ApplyMachineConfig(ctx, &cagov1.ApplyMachineConfigRequest{Yaml: text, Version: version})
	if err != nil {
		return "", withLine(s.b.uiErrorAbout(err, name), text, localErr)
	}
	return resp.GetVersion(), nil
}

// withLine adds to e, cagod's refusal of a configuration text, the line of
// text it is about: where its field is written, or where the syntax breaks
// (localErr, what config said of text).
func withLine(e *ServiceError, text string, localErr error) *ServiceError {
	switch {
	case e.Field != "":
		e.Line = config.FieldLine([]byte(text), e.Field)
	case e.Code == CodeConfigSyntax:
		if se, ok := errors.AsType[*config.SyntaxError](localErr); ok {
			e.Line = se.Line
		}
	}
	return e
}

// configError is the UI error of a configuration text that config refuses:
// what cagod would say, with where in text.
func (b *Backend) configError(err error, text ...string) *ServiceError {
	e := &ServiceError{Code: CodeInvalidConfig, Message: b.printer().T("error.invalid-config", err.Error()), Field: config.FieldOf(err)}
	if se, ok := errors.AsType[*config.SyntaxError](err); ok {
		e.Code, e.Line = CodeConfigSyntax, se.Line
	}
	if e.Field != "" && len(text) > 0 {
		e.Line = config.FieldLine([]byte(text[0]), e.Field)
	}
	return e
}

// asMap is v as the map its YAML decodes to.
func asMap(v any) (map[string]any, error) {
	data, err := yaml.Marshal(v)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	err = yaml.Unmarshal(data, &m)
	return m, err
}

// merge writes the form's values into doc. An empty value removes its
// field, leaving the default; a nested map merges field by field, so the
// fields the form does not cover stay.
func merge(doc, form map[string]any) {
	for k, v := range form {
		if sub, ok := v.(map[string]any); ok {
			into, _ := doc[k].(map[string]any)
			if into == nil {
				into = map[string]any{}
			}
			merge(into, sub)
			if len(into) == 0 {
				delete(doc, k)
			} else {
				doc[k] = into
			}
			continue
		}
		if empty(v) {
			delete(doc, k)
		} else {
			doc[k] = v
		}
	}
}

func empty(v any) bool {
	if v == nil {
		return true
	}
	r := reflect.ValueOf(v)
	return r.IsZero() || (r.Kind() == reflect.Slice || r.Kind() == reflect.Map) && r.Len() == 0
}
