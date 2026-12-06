// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

//go:build integration

package secrets_test

import (
	"crypto/rand"
	"errors"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/secrets"
)

// TestKeyring_RealCredentialStore round-trips a value through the host
// credential store (in CI: Windows Credential Manager, and the Secret Service
// of gnome-keyring on Linux).
func TestKeyring_RealCredentialStore(t *testing.T) {
	k := secrets.NewKeyring("cago-integration-test")
	owner := "cago-test-" + rand.Text()[:12]
	t.Cleanup(func() { _ = k.DeleteSecret(t.Context(), domain.FromMachine, owner, "TOKEN") })

	assert.NilError(t, k.SetSecret(t.Context(), domain.FromMachine, owner, "TOKEN", "multi\nline ünïcode"))
	v, err := k.Secret(t.Context(), domain.FromMachine, owner, "TOKEN")
	assert.NilError(t, err)
	assert.Equal(t, v, "multi\nline ünïcode")

	assert.NilError(t, k.DeleteSecret(t.Context(), domain.FromMachine, owner, "TOKEN"))
	_, err = k.Secret(t.Context(), domain.FromMachine, owner, "TOKEN")
	assert.Assert(t, errors.Is(err, domain.ErrNotFound))
}
