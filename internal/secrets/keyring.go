// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Package secrets keeps Secret values in the host credential store: Windows
// Credential Manager, the macOS Keychain or the Linux Secret Service.
package secrets

import (
	"context"
	"errors"
	"fmt"

	dbus "github.com/godbus/dbus/v5"
	"github.com/zalando/go-keyring"

	"github.com/kakala666/cago/internal/app"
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

// systemKeyring is the host credential store. On Linux it first checks that
// the D-Bus session bus, where the Secret Service runs, can be reached, which
// go-keyring's errors do not tell apart.
type systemKeyring struct{}

func (systemKeyring) Get(s, u string) (string, error) {
	if err := reachSessionBus(); err != nil {
		return "", err
	}
	return keyring.Get(s, u)
}

func (systemKeyring) Set(s, u, v string) error {
	if err := reachSessionBus(); err != nil {
		return err
	}
	return keyring.Set(s, u, v)
}

func (systemKeyring) Delete(s, u string) error {
	if err := reachSessionBus(); err != nil {
		return err
	}
	return keyring.Delete(s, u)
}

// noSessionBusError reports that the D-Bus session bus cannot be reached.
type noSessionBusError struct{ err error }

func (e *noSessionBusError) Error() string {
	return "cannot reach the D-Bus session bus: " + e.err.Error()
}
func (e *noSessionBusError) Unwrap() error { return e.err }

// serviceUnknown is the D-Bus error for a call to a name nothing owns, as
// when no Secret Service is installed.
const serviceUnknown = "org.freedesktop.DBus.Error.ServiceUnknown"

// dbusErrorName is the name of the D-Bus error in err's chain, if any.
func dbusErrorName(err error) string {
	if e, ok := errors.AsType[dbus.Error](err); ok {
		return e.Name
	}
	if e, ok := errors.AsType[*dbus.Error](err); ok {
		return e.Name
	}
	return ""
}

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

// mapErr names the key, never the value, maps "not found" to the domain error,
// and a missing Secret Service to the Host Check that explains it.
func mapErr(key string, err error) error {
	noBus, isNoBus := errors.AsType[*noSessionBusError](err)
	switch {
	case err == nil:
		return nil
	case isNoBus:
		return fmt.Errorf("secret %s: %w", key, &app.SecretStoreError{Check: domain.HostCheck{
			Name: "secret-service", Status: domain.HostCheckFailed, Reason: domain.SecretServiceNoSessionBus,
			Details: map[string]string{"error": noBus.err.Error()},
		}})
	case dbusErrorName(err) == serviceUnknown:
		return fmt.Errorf("secret %s: %w", key, &app.SecretStoreError{Check: domain.HostCheck{
			Name: "secret-service", Status: domain.HostCheckFailed, Reason: domain.SecretServiceMissing,
		}})
	case errors.Is(err, keyring.ErrNotFound):
		return fmt.Errorf("secret %s: %w", key, domain.ErrNotFound)
	case errors.Is(err, keyring.ErrSetDataTooBig):
		return fmt.Errorf("secret %s is too large for the credential store", key)
	default:
		return fmt.Errorf("credential store, secret %s: %w", key, err)
	}
}
