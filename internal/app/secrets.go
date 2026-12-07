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

// SecretScope says whether a Secret belongs to a Machine, an Identity, or
// a Machine's proxy.
type SecretScope struct {
	origin domain.SecretOrigin
	owner  string
}

// ProxyScope addresses the password of a Machine's proxy, its one Secret
// (domain.ProxyPasswordName). It lives only in the credential store:
// cago-supervisor reads it there to reach the proxy, it is not declared in
// the configuration, and it is never given to the Machine.
func ProxyScope(machine string) SecretScope {
	return SecretScope{origin: domain.FromProxy, owner: machine}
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
// A proxy's password is only stored, whatever name is given; it changes no
// configuration, so the list is empty.
func (s *Service) SetSecret(ctx context.Context, scope SecretScope, name, value string) (SecretList, error) {
	if scope.origin == domain.FromProxy {
		return SecretList{}, s.setProxyPassword(ctx, scope.owner, value)
	}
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

// DeleteSecret removes a Secret from the configuration and the credential
// store; a proxy's password, from the credential store.
func (s *Service) DeleteSecret(ctx context.Context, scope SecretScope, name string) (SecretList, error) {
	if scope.origin == domain.FromProxy {
		return SecretList{}, s.deleteProxyPassword(ctx, scope.owner)
	}
	var owner string
	list, err := s.editLayer(scope, func(o string, l *domain.Layer) error {
		i := slices.Index(l.Secrets, name)
		if i < 0 {
			return domain.NotFound(domain.SecretEntry, name)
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

// setProxyPassword stores the password of the Machine's proxy, which needs
// a username to go with it.
func (s *Service) setProxyPassword(ctx context.Context, machine, password string) error {
	m, err := s.load(machine)
	if err != nil {
		return err
	}
	if p, ok := m.Egress.Proxy(); !ok || p.Username() == "" {
		return &NoProxyUserError{Machine: m.Name.String()}
	}
	return s.d.Secrets.SetSecret(ctx, domain.FromProxy, m.Name.String(), domain.ProxyPasswordName, password)
}

// deleteProxyPassword removes the password of the Machine's proxy.
func (s *Service) deleteProxyPassword(ctx context.Context, machine string) error {
	m, err := s.load(machine)
	if err != nil {
		return err
	}
	return s.d.Secrets.DeleteSecret(ctx, domain.FromProxy, m.Name.String(), domain.ProxyPasswordName)
}

// SecretState is whether a Secret has a value; the value is never read out.
type SecretState struct {
	Name string
	Set  bool
}

// SecretStatus reports whether the Secrets of the scope's Machine or
// Identity have a value: those of names, or, if names is empty, every one
// its configuration declares, in order. A name it does not declare has
// none. It reads the configuration without its lock, so a status read
// while a Secret is being set may be the one before. A proxy has its
// password alone, whatever names are given.
func (s *Service) SecretStatus(ctx context.Context, scope SecretScope, names []string) ([]SecretState, error) {
	if scope.origin == domain.FromProxy {
		set, err := s.proxyPasswordSet(ctx, scope.owner)
		if err != nil {
			return nil, err
		}
		return []SecretState{{Name: domain.ProxyPasswordName, Set: set}}, nil
	}
	owner, declared, err := s.declaredSecrets(scope)
	if err != nil {
		return nil, err
	}
	if len(names) == 0 {
		names = declared
	}
	states := make([]SecretState, 0, len(names))
	for _, name := range names {
		set := false
		if slices.Contains(declared, name) {
			if set, err = s.hasSecret(ctx, scope.origin, owner, name); err != nil {
				return nil, err
			}
		}
		states = append(states, SecretState{Name: name, Set: set})
	}
	return states, nil
}

// proxyPasswordSet reports whether the password of the Machine's proxy has
// a value.
func (s *Service) proxyPasswordSet(ctx context.Context, machine string) (bool, error) {
	m, err := s.load(machine)
	if err != nil {
		return false, err
	}
	return s.hasSecret(ctx, domain.FromProxy, m.Name.String(), domain.ProxyPasswordName)
}

// declaredSecrets is the scope's owner, as its configuration names it, and
// the Secrets it declares.
func (s *Service) declaredSecrets(scope SecretScope) (owner string, declared []string, err error) {
	if scope.origin == domain.FromIdentity {
		n, err := domain.ParseIdentityName(scope.owner)
		if err != nil {
			return "", nil, err
		}
		id, err := s.d.Store.LoadIdentity(n)
		if err != nil {
			return "", nil, err
		}
		return id.Name.String(), id.Layer.Secrets, nil
	}
	m, err := s.load(scope.owner)
	if err != nil {
		return "", nil, err
	}
	return m.Name.String(), m.Layer.Secrets, nil
}

// hasSecret reports whether a Secret has a value. A store that cannot tell
// is an error, not "no value".
func (s *Service) hasSecret(ctx context.Context, origin domain.SecretOrigin, owner, name string) (bool, error) {
	_, err := s.d.Secrets.Secret(ctx, origin, owner, name)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, domain.ErrNotFound):
		return false, nil
	default:
		return false, err
	}
}

// ProxyPasswordLeftError reports that a Machine's configuration was saved
// with a proxy that no longer takes the password kept for the one before,
// but that password could not be deleted. The save stands.
type ProxyPasswordLeftError struct {
	Machine string
	Err     error
}

func (e *ProxyPasswordLeftError) Error() string {
	return fmt.Sprintf("machine %s was saved, but its old proxy password could not be deleted: %v", e.Machine, e.Err)
}

func (e *ProxyPasswordLeftError) Unwrap() error { return e.Err }

// forgetStaleProxyPassword deletes the proxy password kept for before once
// after, the configuration saved, no longer takes it.
func (s *Service) forgetStaleProxyPassword(ctx context.Context, before, after domain.Machine) error {
	if !domain.ProxyPasswordStale(before.Egress, after.Egress) {
		return nil
	}
	name := after.Name.String()
	if err := s.forgetSecrets(ctx, domain.FromProxy, name, []string{domain.ProxyPasswordName}); err != nil {
		return &ProxyPasswordLeftError{Machine: name, Err: err}
	}
	return nil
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
