// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/kakala666/cago/internal/domain"
)

// ConfigSource says where one-click Agent configuration lives on the host.
type ConfigSource int

// Agent configuration sources.
const (
	// ConfigInIdentity keeps the Agent's configuration in a directory Cago
	// manages for the Identity, one subdirectory per Agent.
	ConfigInIdentity ConfigSource = iota
	// ConfigFromHostHome shares the host user's own Agent configuration.
	ConfigFromHostHome
)

// IdentityInUseError reports an Identity still bound to Machines.
type IdentityInUseError struct {
	Identity string
	Machines []string
}

func (e *IdentityInUseError) Error() string {
	return fmt.Sprintf("identity %q is used by: %s", e.Identity, strings.Join(e.Machines, ", "))
}

// CreateIdentity stores a new, empty Identity.
func (s *Service) CreateIdentity(_ context.Context, name string) (domain.Identity, error) {
	n, err := domain.ParseIdentityName(name)
	if err != nil {
		return domain.Identity{}, err
	}
	id := domain.Identity{Name: n}
	if err := s.d.Store.CreateIdentity(id); err != nil {
		return domain.Identity{}, err
	}
	return id, nil
}

// DeleteIdentity deletes an Identity and the directories Cago manages for it.
// It refuses while Machines are bound to the Identity.
func (s *Service) DeleteIdentity(ctx context.Context, name string) error {
	id, err := s.loadIdentity(name)
	if err != nil {
		return err
	}
	machines, _ := s.d.Store.ListMachines()
	var users []string
	for _, m := range machines {
		if m.Identity != nil && *m.Identity == id.Name {
			users = append(users, m.Name.String())
		}
	}
	if len(users) > 0 {
		slices.Sort(users)
		return &IdentityInUseError{Identity: id.Name.String(), Machines: users}
	}
	if err := s.d.Store.DeleteIdentity(id.Name); err != nil {
		return err
	}
	return s.forgetSecrets(ctx, domain.FromIdentity, id.Name.String(), id.Layer.Secrets)
}

// AddAgentConfig adds writable Mounts for an Agent's configuration directories
// to an Identity: Agents write back logins and refreshed tokens.
func (s *Service) AddAgentConfig(_ context.Context, identity, agent string, source ConfigSource) error {
	id, err := s.loadIdentity(identity)
	if err != nil {
		return err
	}
	name, err := domain.ParseAgentName(agent)
	if err != nil {
		return err
	}
	catalog, err := s.agentCatalog()
	if err != nil {
		return err
	}
	resolved, err := domain.ResolveAgents([]domain.AgentSelection{{Name: name}}, catalog)
	if err != nil {
		return err
	}
	def := resolved[0].Definition
	if len(def.ConfigDirs) == 0 {
		return &domain.AgentDefinitionError{Agent: agent, Problem: "declares no configuration directories"}
	}
	base := s.d.Host.HomeDir()
	if source == ConfigInIdentity {
		base = s.d.Store.IdentityDir(id.Name).Join(agent)
	}
	mounts := def.ConfigMountsUnder(base, true)
	id.Layer.Mounts = append(id.Layer.Mounts, mounts...)
	if err := id.Validate(); err != nil {
		return err
	}
	if source == ConfigInIdentity {
		for _, m := range mounts {
			if err := s.d.Store.EnsureDir(m.Host); err != nil {
				return err
			}
		}
	}
	return s.d.Store.SaveIdentity(id)
}

func (s *Service) loadIdentity(name string) (domain.Identity, error) {
	n, err := domain.ParseIdentityName(name)
	if err != nil {
		return domain.Identity{}, err
	}
	return s.d.Store.LoadIdentity(n)
}
