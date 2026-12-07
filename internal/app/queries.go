// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"cmp"
	"context"
	"slices"

	"github.com/kakala666/cago/internal/domain"
)

// GetMachine returns a Machine's configuration and its version.
func (s *Service) GetMachine(_ context.Context, name string) (domain.Machine, string, error) {
	n, err := domain.ParseMachineName(name)
	if err != nil {
		return domain.Machine{}, "", err
	}
	return s.d.Store.LoadMachineVersion(n)
}

// MachineFile returns a Machine's file as written and its version.
func (s *Service) MachineFile(_ context.Context, name string) (data []byte, version string, _ error) {
	n, err := domain.ParseMachineName(name)
	if err != nil {
		return nil, "", err
	}
	_, data, version, err = s.d.Store.LoadMachineFile(n)
	return data, version, err
}

// IdentityFile returns an Identity's file as written and its version.
func (s *Service) IdentityFile(_ context.Context, name string) (data []byte, version string, _ error) {
	n, err := domain.ParseIdentityName(name)
	if err != nil {
		return nil, "", err
	}
	_, data, version, err = s.d.Store.LoadIdentityFile(n)
	return data, version, err
}

// MachineTools returns the Tools the named Machine gets when it next starts,
// each with why: resolved as at start, its language following the host
// replaced by the host's.
func (s *Service) MachineTools(_ context.Context, name string) ([]domain.ResolvedTool, error) {
	m, err := s.load(name)
	if err != nil {
		return nil, err
	}
	return s.tools(s.withHostLanguage(m))
}

// ReplaceMachine replaces a Machine's whole configuration (e.g. after `cago
// edit`), with the same checks as UpdateMachine, and returns its new
// version. A caller that read the configuration at version fails with
// ConfigChangedError if it changed since; an empty version is not checked.
// text is m as written, which replaces the file as written; nil writes m
// into the file, changing it only where m does. A proxy password the new
// configuration no longer takes (another proxy host, port or username, or
// no proxy) is deleted once it is saved; if that fails, the error is a
// ProxyPasswordLeftError and version is still the one saved.
func (s *Service) ReplaceMachine(ctx context.Context, m domain.Machine, text []byte, version string) (string, error) {
	return s.updateMachine(ctx, m.Name.String(), version, text, func(current *domain.Machine) error {
		*current = m
		return nil
	})
}

// ListIdentities lists Identities; files that cannot be loaded are problems.
func (s *Service) ListIdentities(_ context.Context) ([]domain.Identity, []domain.LoadProblem) {
	return s.d.Store.ListIdentities()
}

// GetIdentity returns an Identity's configuration and its version.
func (s *Service) GetIdentity(_ context.Context, name string) (domain.Identity, string, error) {
	n, err := domain.ParseIdentityName(name)
	if err != nil {
		return domain.Identity{}, "", err
	}
	return s.d.Store.LoadIdentityVersion(n)
}

// ReplaceIdentity replaces an existing Identity's whole configuration and
// returns its new version. A caller that read the configuration at version
// fails with ConfigChangedError if it changed since; an empty version is
// not checked. text is id as written, as ReplaceMachine's.
func (s *Service) ReplaceIdentity(_ context.Context, id domain.Identity, text []byte, version string) (string, error) {
	defer s.lockIdentity(id.Name.String())()
	before, current, err := s.d.Store.LoadIdentityVersion(id.Name)
	if err != nil {
		return "", err
	}
	if err := checkVersion(IdentityConfig, id.Name.String(), version, current); err != nil {
		return "", err
	}
	// Refused when saved, not when read, as a Machine's display name.
	if id.Description != before.Description {
		if err := domain.CheckText("description", id.Description); err != nil {
			return "", err
		}
	}
	if err := id.Validate(); err != nil {
		return "", err
	}
	return s.saveIdentity(id, text)
}

// saveIdentity saves an existing Identity, with text as Store.SaveIdentity,
// and publishes the change. Call it while holding the Identity's lock.
func (s *Service) saveIdentity(id domain.Identity, text []byte) (string, error) {
	saved, err := s.d.Store.SaveIdentity(id, text)
	if err != nil {
		return "", err
	}
	s.events.publish(Event{Identity: &IdentityChange{Name: id.Name.String(), Change: ChangeModified, Version: saved}})
	return saved, nil
}

// TemplateSummary is a Template and whether it ships with Cago.
type TemplateSummary struct {
	Template domain.Template
	BuiltIn  bool
}

// ListTemplates lists built-in and user Templates, sorted by name. A user
// Template replaces the built-in one of the same name.
func (s *Service) ListTemplates(_ context.Context) ([]TemplateSummary, []domain.LoadProblem, error) {
	builtin, err := s.d.Catalog.Templates()
	if err != nil {
		return nil, nil, err
	}
	user, problems := s.d.Store.ListTemplates()
	byName := map[domain.TemplateName]TemplateSummary{}
	for _, t := range builtin {
		byName[t.Name] = TemplateSummary{Template: t, BuiltIn: true}
	}
	for _, t := range user {
		byName[t.Name] = TemplateSummary{Template: t}
	}
	list := make([]TemplateSummary, 0, len(byName))
	for _, t := range byName {
		list = append(list, t)
	}
	slices.SortFunc(list, func(a, b TemplateSummary) int {
		return cmp.Compare(a.Template.Name.String(), b.Template.Name.String())
	})
	return list, problems, nil
}

// ToolSummary is a Tool definition and whether it is Cago's built-in one.
type ToolSummary struct {
	Definition domain.ToolDefinition
	BuiltIn    bool
}

// ListTools lists the Tool catalog: built-ins, replaced or extended by the
// user's definitions.
func (s *Service) ListTools(_ context.Context) ([]ToolSummary, []domain.LoadProblem, error) {
	builtin, err := s.d.Catalog.Tools()
	if err != nil {
		return nil, nil, err
	}
	user, problems := s.d.Store.ListTools()
	catalog, err := domain.MergeToolCatalogs(builtin, user)
	if err != nil {
		return nil, nil, err
	}
	list := make([]ToolSummary, 0, len(catalog))
	for _, d := range catalog {
		list = append(list, ToolSummary{Definition: d, BuiltIn: d.BuiltIn})
	}
	return list, problems, nil
}
