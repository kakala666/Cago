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

// IdentityInUseError reports an Identity still bound to Machines.
type IdentityInUseError struct {
	Identity string
	Machines []string
}

func (e *IdentityInUseError) Error() string {
	return fmt.Sprintf("identity %q is used by: %s", e.Identity, strings.Join(e.Machines, ", "))
}

// CreateIdentity stores a new, empty Identity.
func (s *Service) CreateIdentity(ctx context.Context, name string) (domain.Identity, error) {
	n, err := domain.ParseIdentityName(name)
	if err != nil {
		return domain.Identity{}, err
	}
	id := domain.Identity{Name: n}
	if _, err := s.CreateIdentityFrom(ctx, id, nil); err != nil {
		return domain.Identity{}, err
	}
	return id, nil
}

// CreateIdentityFrom stores a new Identity with the whole configuration id,
// if it is valid, and returns the version stored; an invalid one stores
// nothing. text is id as written, stored as written; nil writes only what
// id sets.
func (s *Service) CreateIdentityFrom(_ context.Context, id domain.Identity, text []byte) (string, error) {
	if err := domain.CheckText("description", id.Description); err != nil {
		return "", err
	}
	if err := id.Validate(); err != nil {
		return "", err
	}
	defer s.lockIdentity(id.Name.String())()
	version, err := s.d.Store.CreateIdentity(id, text)
	if err != nil {
		return "", err
	}
	s.events.publish(Event{Identity: &IdentityChange{Name: id.Name.String(), Change: ChangeCreated, Version: version}})
	return version, nil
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
	if err := s.deleteIdentity(id.Name); err != nil {
		return err
	}
	return s.forgetSecrets(ctx, domain.FromIdentity, id.Name.String(), id.Layer.Secrets)
}

// deleteIdentity deletes the Identity's files and publishes it.
func (s *Service) deleteIdentity(name domain.IdentityName) error {
	defer s.lockIdentity(name.String())()
	if err := s.d.Store.DeleteIdentity(name); err != nil {
		return err
	}
	s.events.publish(Event{Identity: &IdentityChange{Name: name.String(), Change: ChangeDeleted}})
	return nil
}

func (s *Service) loadIdentity(name string) (domain.Identity, error) {
	n, err := domain.ParseIdentityName(name)
	if err != nil {
		return domain.Identity{}, err
	}
	return s.d.Store.LoadIdentity(n)
}
