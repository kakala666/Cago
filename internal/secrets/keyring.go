// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Package secrets keeps Secret values in the host credential store: Windows
// Credential Manager, the macOS Keychain or the Linux Secret Service.
package secrets

import (
	"context"
	"errors"
	"fmt"

	"github.com/zalando/go-keyring"

	"github.com/kakala666/cago/internal/domain"
)

// maxValueLen is Windows Credential Manager's limit, applied on every platform
// so a configuration behaves the same everywhere.
const maxValueLen = 2560

// backend is the credential store API, replaceable in tests.
type backend interface {
	Get(service, user string) (string, error)
	Set(service, user, value string) error
	Delete(service, user string) error
}

type systemKeyring struct{}

func (systemKeyring) Get(s, u string) (string, error) { return keyring.Get(s, u) }
func (systemKeyring) Set(s, u, v string) error        { return keyring.Set(s, u, v) }
func (systemKeyring) Delete(s, u string) error        { return keyring.Delete(s, u) }

// Keyring implements app.SecretStore on the host credential store.
type Keyring struct {
	b backend
	// service is the Installation's namespace (platform.Namespace). On
	// Windows the credential target is "<service>:<origin>/<owner>/<name>",
	// e.g. "cago:identity/work/ANTHROPIC_API_KEY".
	service string
}

// NewKeyring returns a Keyring backed by the host credential store, keeping
// the Secrets of the Installation named namespace.
func NewKeyring(namespace string) *Keyring {
	return &Keyring{b: systemKeyring{}, service: namespace}
}

func user(origin domain.SecretOrigin, owner, name string) string {
	return fmt.Sprintf("%s/%s/%s", origin, owner, name)
}

// Secret reads a Secret value; a missing one is domain.ErrNotFound.
func (k *Keyring) Secret(_ context.Context, origin domain.SecretOrigin, owner, name string) (string, error) {
	u := user(origin, owner, name)
	v, err := k.b.Get(k.service, u)
	return v, mapErr(u, err)
}

// SetSecret stores a Secret value. Errors never include the value.
func (k *Keyring) SetSecret(_ context.Context, origin domain.SecretOrigin, owner, name, value string) error {
	u := user(origin, owner, name)
	if len(value) > maxValueLen {
		return fmt.Errorf("secret %s is too large: at most %d bytes", u, maxValueLen)
	}
	return mapErr(u, k.b.Set(k.service, u, value))
}

// DeleteSecret removes a Secret value; a missing one is domain.ErrNotFound.
func (k *Keyring) DeleteSecret(_ context.Context, origin domain.SecretOrigin, owner, name string) error {
	u := user(origin, owner, name)
	return mapErr(u, k.b.Delete(k.service, u))
}

// mapErr names the key, never the value, and maps "not found" to the domain error.
func mapErr(key string, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, keyring.ErrNotFound):
		return fmt.Errorf("secret %s: %w", key, domain.ErrNotFound)
	case errors.Is(err, keyring.ErrSetDataTooBig):
		return fmt.Errorf("secret %s is too large for the credential store", key)
	default:
		return fmt.Errorf("credential store, secret %s: %w", key, err)
	}
}
