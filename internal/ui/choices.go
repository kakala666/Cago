// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"context"
	"errors"
	"fmt"
	"slices"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/i18n"
)

// ToolOption is a Tool the settings form offers.
type ToolOption struct {
	Name string `json:"name"`
	// Description is in the UI's language when the Tool has one in it.
	Description string `json:"description"`
	// Default Tools are installed unless the Machine turns them off.
	Default bool `json:"default"`
	// Preinstalled in the Golden Image, at its default version.
	Preinstalled bool `json:"preinstalled"`
	// Versions to choose from, the default first; none for a Tool without.
	Versions []string `json:"versions"`
	// Requires are the Tools that come with it.
	Requires []string `json:"requires"`
	// Updatable Tools can be updated at every start.
	Updatable bool `json:"updatable"`
}

// RequiredTool is a Tool a Machine gets only because others require it.
type RequiredTool struct {
	Name       string   `json:"name"`
	RequiredBy []string `json:"requiredBy"`
}

// ToolPlan is what a choice of Tools comes to, worked out as cagod does at
// start: the Tools to choose from, and those that come without being chosen.
type ToolPlan struct {
	Options []ToolOption `json:"options"`
	// Dependencies are the Tools that come only with others, in the order
	// they are installed.
	Dependencies []RequiredTool `json:"dependencies"`
	// LocaleTools are the Tools that come only because of the language, as
	// the fonts Chinese, Japanese and Korean need.
	LocaleTools []string `json:"localeTools"`
	// Problem is why the choice cannot be worked out, e.g. a version the
	// Tool does not offer; the options stand.
	Problem *ServiceError `json:"problem,omitempty"`
}

// ToolPlan returns what the Tools of settings come to: settings'
// DefaultTools, Tools and language (the host's when it follows the host).
func (s *MachineService) ToolPlan(ctx context.Context, settings MachineSettings) (ToolPlan, error) {
	c, err := s.b.client(ctx)
	if err != nil {
		return ToolPlan{}, err
	}
	resp, err := c.ListTools(ctx, &cagov1.ListToolsRequest{})
	if err != nil {
		return ToolPlan{}, s.b.uiError(err)
	}
	plan := ToolPlan{Options: []ToolOption{}, Dependencies: []RequiredTool{}, LocaleTools: []string{}}
	var catalog []domain.ToolDefinition
	for _, t := range resp.GetTools() {
		plan.Options = append(plan.Options, s.toolOption(t))
		if d, ok := toolDefinition(t); ok {
			catalog = append(catalog, d)
		}
	}

	m := domain.Machine{DefaultTools: settings.DefaultTools}
	for i, t := range settings.Tools {
		name, err := domain.ParseToolName(t.Name)
		if err != nil {
			plan.Problem = s.toolProblem(err, i)
			return plan, nil
		}
		m.Tools = append(m.Tools, domain.ToolSelection{Name: name, Version: t.Version, Update: t.Update})
	}
	language := settings.Locale.Language
	if language == "" {
		if v, err := c.GetVersion(ctx, &cagov1.GetVersionRequest{}); err == nil {
			language = v.GetHostLanguage()
		}
	}
	// An invalid language is the language field's error, not the Tools'.
	m.Locale.Language, _ = domain.ParseLanguage(language)

	resolved, err := domain.ResolveMachineTools(m, catalog)
	if err != nil {
		plan.Problem = s.toolProblem(err, slices.IndexFunc(settings.Tools, func(t ToolSettings) bool {
			return t.Name == unresolvedTool(err)
		}))
		return plan, nil
	}
	for _, r := range resolved {
		name := r.Definition.Name.String()
		switch {
		case r.Sources[0] == domain.ToolDependency:
			dep := RequiredTool{Name: name, RequiredBy: []string{}}
			for _, other := range resolved {
				if slices.Contains(other.Definition.Requires, r.Definition.Name) {
					dep.RequiredBy = append(dep.RequiredBy, other.Definition.Name.String())
				}
			}
			plan.Dependencies = append(plan.Dependencies, dep)
		case slices.Equal(r.Sources, []domain.ToolSource{domain.ToolLocale}):
			plan.LocaleTools = append(plan.LocaleTools, name)
		}
	}
	return plan, nil
}

func (s *MachineService) toolOption(t *cagov1.ToolSummary) ToolOption {
	o := ToolOption{
		Name: t.GetName(), Description: t.GetDescription(), Default: t.GetDefault(), Preinstalled: t.GetPreinstalled(),
		Versions: append([]string{}, t.GetVersions()...), Requires: append([]string{}, t.GetRequires()...),
		Updatable: t.GetUpdatable(),
	}
	if s.b.printer().Lang() == i18n.Chinese && t.GetDescriptionZh() != "" {
		o.Description = t.GetDescriptionZh()
	}
	return o
}

// toolDefinition is as much of a Tool's definition as resolving a choice
// needs; false for one cagod would not list.
func toolDefinition(t *cagov1.ToolSummary) (domain.ToolDefinition, bool) {
	name, err := domain.ParseToolName(t.GetName())
	if err != nil {
		return domain.ToolDefinition{}, false
	}
	d := domain.ToolDefinition{Name: name, Versions: t.GetVersions(), Default: t.GetDefault(), Script: "-"}
	if t.GetUpdatable() {
		d.Update = "-"
	}
	for _, r := range t.GetRequires() {
		req, err := domain.ParseToolName(r)
		if err != nil {
			return domain.ToolDefinition{}, false
		}
		d.Requires = append(d.Requires, req)
	}
	return d, true
}

// unresolvedTool is the Tool err, from resolving Tools, is about.
func unresolvedTool(err error) string {
	if e, ok := errors.AsType[*domain.UnknownToolError](err); ok {
		return e.Name
	}
	if e, ok := errors.AsType[*domain.ToolVersionError](err); ok {
		return e.Tool
	}
	if e, ok := errors.AsType[*domain.ToolUpdateError](err); ok {
		return e.Tool
	}
	return ""
}

// toolProblem is err, about the i-th Tool chosen (-1 for none), as cagod
// would refuse it.
func (s *MachineService) toolProblem(err error, i int) *ServiceError {
	e := &ServiceError{Code: CodeInvalidConfig, Message: s.b.printer().T("error.invalid-config", err.Error())}
	if i >= 0 {
		e.Field = fmt.Sprintf("tools[%d]", i)
	}
	return e
}

// LocaleOption is a language to choose from.
type LocaleOption struct {
	Value string `json:"value"` // e.g. "zh_CN.UTF-8"
	Label string `json:"label"` // its own name for itself
}

// LocaleChoices are what the form offers for the language and time zone:
// the common ones (others valid may be entered too), and the host's, which
// a Machine that follows the host gets.
type LocaleChoices struct {
	// HostLanguage and HostTimezone are "" when cagod could not tell; the
	// Machine then keeps its image's default.
	HostLanguage string         `json:"hostLanguage"`
	HostTimezone string         `json:"hostTimezone"`
	Languages    []LocaleOption `json:"languages"`
	Timezones    []string       `json:"timezones"`
}

// commonLanguages are offered first; each is named in itself, which reads
// the same in any UI language.
var commonLanguages = []LocaleOption{
	{"en_US.UTF-8", "English (United States)"},
	{"en_GB.UTF-8", "English (United Kingdom)"},
	{"zh_CN.UTF-8", "中文（简体）"},
	{"zh_TW.UTF-8", "中文（繁體）"},
	{"zh_HK.UTF-8", "中文（香港）"},
	{"ja_JP.UTF-8", "日本語"},
	{"ko_KR.UTF-8", "한국어"},
	{"de_DE.UTF-8", "Deutsch"},
	{"fr_FR.UTF-8", "Français"},
	{"es_ES.UTF-8", "Español"},
	{"pt_BR.UTF-8", "Português (Brasil)"},
	{"ru_RU.UTF-8", "Русский"},
	{"C.UTF-8", "C (POSIX)"},
}

var commonTimezones = []string{
	"UTC",
	"Asia/Shanghai", "Asia/Hong_Kong", "Asia/Taipei", "Asia/Tokyo", "Asia/Seoul", "Asia/Singapore",
	"Asia/Kolkata", "Asia/Dubai",
	"Europe/London", "Europe/Berlin", "Europe/Paris", "Europe/Moscow",
	"America/New_York", "America/Chicago", "America/Denver", "America/Los_Angeles", "America/Sao_Paulo",
	"Australia/Sydney",
}

// LocaleChoices returns the languages and time zones to choose from, and
// the host's.
func (s *MachineService) LocaleChoices(ctx context.Context) (LocaleChoices, error) {
	c, err := s.b.client(ctx)
	if err != nil {
		return LocaleChoices{}, err
	}
	v, err := c.GetVersion(ctx, &cagov1.GetVersionRequest{})
	if err != nil {
		return LocaleChoices{}, s.b.uiError(err)
	}
	return LocaleChoices{
		HostLanguage: v.GetHostLanguage(),
		HostTimezone: v.GetHostTimezone(),
		Languages:    slices.Clone(commonLanguages),
		Timezones:    slices.Clone(commonTimezones),
	}, nil
}

// ChooseMountFolder asks the user for a host folder to mount, with the
// system's dialog opened at start ("" for the system's choice). It returns
// "" when the user cancels.
func (s *MachineService) ChooseMountFolder(_ context.Context, start string) (string, error) {
	dir, err := s.folder.ChooseFolder(s.b.printer().T("machines.choose-mount"), start)
	if err != nil {
		return "", s.b.uiError(err)
	}
	return dir, nil
}
