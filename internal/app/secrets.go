// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/kakala666/cago/internal/domain"
)

// SecretScope says whether a Secret belongs to a Machine or an Identity.
type SecretScope struct {
	origin domain.SecretOrigin
	owner  string
}

// MachineScope addresses the Secrets of a Machine.
func MachineScope(machine string) SecretScope {
	return SecretScope{origin: domain.FromMachine, owner: machine}
}

// IdentityScope addresses the Secrets of an Identity.
func IdentityScope(identity string) SecretScope {
	return SecretScope{origin: domain.FromIdentity, owner: identity}
}

// SecretList is the Secrets a Machine or an Identity declares after a change
// of them, and the version of its configuration with them.
type SecretList struct {
	Names   []string
	Version string
}

// SetSecret stores a Secret value and declares the name in the Machine's or
// Identity's configuration. A plain variable of the same name is a conflict.
func (s *Service) SetSecret(ctx context.Context, scope SecretScope, name, value string) (SecretList, error) {
	if _, err := domain.ParseEnvName(name); err != nil {
		return SecretList{}, err
	}
	return s.editLayer(scope, func(owner string, l *domain.Layer) error {
		if _, plain := l.Env[name]; plain {
			return &domain.EnvConflictError{Name: name}
		}
		if !slices.Contains(l.Secrets, name) {
			l.Secrets = append(l.Secrets, name)
		}
		// Store the value before the configuration refers to it.
		return s.d.Secrets.SetSecret(ctx, scope.origin, owner, name, value)
	})
}

// DeleteSecret removes a Secret from the configuration and the credential store.
func (s *Service) DeleteSecret(ctx context.Context, scope SecretScope, name string) (SecretList, error) {
	var owner string
	list, err := s.editLayer(scope, func(o string, l *domain.Layer) error {
		i := slices.Index(l.Secrets, name)
		if i < 0 {
			return fmt.Errorf("secret %s: %w", name, domain.ErrNotFound)
		}
		l.Secrets = slices.Delete(l.Secrets, i, i+1)
		owner = o
		return nil
	})
	if err != nil {
		return SecretList{}, err
	}
	return list, s.forgetSecrets(ctx, scope.origin, owner, []string{name})
}

// NoProxyUserError reports a proxy password for a Machine whose Egress has no
// proxy with a username to use it with.
type NoProxyUserError struct {
	Machine string
}

func (e *NoProxyUserError) Error() string {
	return fmt.Sprintf("machine %s has no proxy with a username", e.Machine)
}

// SetProxyPassword stores the password of the Machine's proxy. It lives only
// in the credential store: cago-supervisor reads it there to reach the
// proxy, and it is never given to the Machine.
func (s *Service) SetProxyPassword(ctx context.Context, machine, password string) error {
	m, err := s.load(machine)
	if err != nil {
		return err
	}
	if p, ok := m.Egress.Proxy(); !ok || p.Username() == "" {
		return &NoProxyUserError{Machine: m.Name.String()}
	}
	return s.d.Secrets.SetSecret(ctx, domain.FromProxy, m.Name.String(), domain.ProxyPasswordName, password)
}

// DeleteProxyPassword removes the password of the Machine's proxy.
func (s *Service) DeleteProxyPassword(ctx context.Context, machine string) error {
	m, err := s.load(machine)
	if err != nil {
		return err
	}
	return s.d.Secrets.DeleteSecret(ctx, domain.FromProxy, m.Name.String(), domain.ProxyPasswordName)
}

// editLayer loads the scope's configuration, applies edit to its layer and
// saves the result if it is still valid, holding the configuration's lock
// as a save does. It returns the Secrets declared after.
func (s *Service) editLayer(scope SecretScope, edit func(owner string, l *domain.Layer) error) (SecretList, error) {
	if scope.origin == domain.FromIdentity {
		n, err := domain.ParseIdentityName(scope.owner)
		if err != nil {
			return SecretList{}, err
		}
		defer s.lockIdentity(n.String())()
		id, err := s.d.Store.LoadIdentity(n)
		if err != nil {
			return SecretList{}, err
		}
		if err := edit(id.Name.String(), &id.Layer); err != nil {
			return SecretList{}, err
		}
		if err := id.Validate(); err != nil {
			return SecretList{}, err
		}
		saved, err := s.saveIdentity(id, nil)
		return secretList(id.Layer, saved), err
	}
	n, err := domain.ParseMachineName(scope.owner)
	if err != nil {
		return SecretList{}, err
	}
	defer s.lockMachine(n.String())()
	m, err := s.d.Store.LoadMachine(n)
	if err != nil {
		return SecretList{}, err
	}
	if err := edit(m.Name.String(), &m.Layer); err != nil {
		return SecretList{}, err
	}
	if err := m.Validate(); err != nil {
		return SecretList{}, err
	}
	saved, err := s.saveMachine(m, nil)
	return secretList(m.Layer, saved), err
}

func secretList(l domain.Layer, version string) SecretList {
	if version == "" {
		return SecretList{}
	}
	return SecretList{Names: append([]string{}, l.Secrets...), Version: version}
}

// forgetSecrets deletes Secret values, ignoring ones that are already gone.
func (s *Service) forgetSecrets(ctx context.Context, origin domain.SecretOrigin, owner string, names []string) error {
	for _, name := range names {
		if err := s.d.Secrets.DeleteSecret(ctx, origin, owner, name); err != nil && !errors.Is(err, domain.ErrNotFound) {
			return err
		}
	}
	return nil
}
