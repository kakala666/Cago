// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"cmp"
	"context"
	"slices"

	"github.com/kakala666/cago/internal/domain"
)

// GetMachine returns a Machine's configuration.
func (s *Service) GetMachine(_ context.Context, name string) (domain.Machine, error) {
	return s.load(name)
}

// ReplaceMachine replaces a Machine's whole configuration (e.g. after `cago
// edit`), with the same checks as UpdateMachine.
func (s *Service) ReplaceMachine(ctx context.Context, m domain.Machine) error {
	return s.UpdateMachine(ctx, m.Name.String(), func(current *domain.Machine) error {
		*current = m
		return nil
	})
}

// ListIdentities lists Identities; files that cannot be loaded are problems.
func (s *Service) ListIdentities(_ context.Context) ([]domain.Identity, []domain.LoadProblem) {
	return s.d.Store.ListIdentities()
}

// GetIdentity returns an Identity's configuration.
func (s *Service) GetIdentity(_ context.Context, name string) (domain.Identity, error) {
	return s.loadIdentity(name)
}

// ReplaceIdentity replaces an existing Identity's whole configuration.
func (s *Service) ReplaceIdentity(_ context.Context, id domain.Identity) error {
	if _, err := s.d.Store.LoadIdentity(id.Name); err != nil {
		return err
	}
	if err := id.Validate(); err != nil {
		return err
	}
	return s.d.Store.SaveIdentity(id)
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

// AgentSummary is an Agent definition and whether it is Cago's built-in one.
type AgentSummary struct {
	Definition domain.AgentDefinition
	BuiltIn    bool
}

// ListAgents lists the Agent catalog: built-ins, replaced or extended by the
// user's definitions.
func (s *Service) ListAgents(_ context.Context) ([]AgentSummary, []domain.LoadProblem, error) {
	builtin, err := s.d.Catalog.Agents()
	if err != nil {
		return nil, nil, err
	}
	user, problems := s.d.Store.ListAgents()
	catalog, err := domain.MergeAgentCatalogs(builtin, user)
	if err != nil {
		return nil, nil, err
	}
	list := make([]AgentSummary, 0, len(catalog))
	for _, d := range catalog {
		isUser := slices.ContainsFunc(user, func(u domain.AgentDefinition) bool { return u.Name == d.Name })
		list = append(list, AgentSummary{Definition: d, BuiltIn: !isUser})
	}
	return list, problems, nil
}
