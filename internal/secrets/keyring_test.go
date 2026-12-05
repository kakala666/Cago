// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package secrets_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/secrets"
)

var _ app.SecretStore = (*secrets.Keyring)(nil)

func TestKeyring_SetGetDelete(t *testing.T) {
	t.Parallel()
	backend := secrets.NewMemoryBackend()
	k := secrets.NewKeyringWithBackend(backend, "cago")

	assert.NilError(t, k.SetSecret(t.Context(), domain.FromIdentity, "work", "ANTHROPIC_API_KEY", "sk-ant-1"))

	v, err := k.Secret(t.Context(), domain.FromIdentity, "work", "ANTHROPIC_API_KEY")
	assert.NilError(t, err)
	assert.Equal(t, v, "sk-ant-1")
	// The Windows credential target users will see in Credential Manager.
	assert.DeepEqual(t, backend.Keys(), []string{"cago:identity/work/ANTHROPIC_API_KEY"})

	_, err = k.Secret(t.Context(), domain.FromMachine, "work", "ANTHROPIC_API_KEY")
	assert.Assert(t, errors.Is(err, domain.ErrNotFound), "machine and identity scopes are separate")

	assert.NilError(t, k.DeleteSecret(t.Context(), domain.FromIdentity, "work", "ANTHROPIC_API_KEY"))
	_, err = k.Secret(t.Context(), domain.FromIdentity, "work", "ANTHROPIC_API_KEY")
	assert.Assert(t, errors.Is(err, domain.ErrNotFound))
	assert.Assert(t, errors.Is(k.DeleteSecret(t.Context(), domain.FromIdentity, "work", "ANTHROPIC_API_KEY"), domain.ErrNotFound))
}

func TestKeyring_IsPerInstallation(t *testing.T) {
	t.Parallel()
	backend := secrets.NewMemoryBackend()
	daily := secrets.NewKeyringWithBackend(backend, "cago")
	test := secrets.NewKeyringWithBackend(backend, "cago-3f9a2c11")

	assert.NilError(t, daily.SetSecret(t.Context(), domain.FromMachine, "e2e", "TOKEN", "real"))
	assert.NilError(t, test.SetSecret(t.Context(), domain.FromMachine, "e2e", "TOKEN", "test"))
	v, err := daily.Secret(t.Context(), domain.FromMachine, "e2e", "TOKEN")
	assert.NilError(t, err)
	assert.Equal(t, v, "real", "another Installation's Secret of the same name is separate")
	assert.DeepEqual(t, backend.Keys(), []string{"cago-3f9a2c11:machine/e2e/TOKEN", "cago:machine/e2e/TOKEN"})
}

func TestKeyring_ErrorsNeverContainTheValue(t *testing.T) {
	t.Parallel()
	const value = "sk-should-never-appear"
	k := secrets.NewKeyringWithBackend(secrets.NewMemoryBackend(), "cago")
	big := value
	for len(big) <= 2560 {
		big += value
	}
	err := k.SetSecret(t.Context(), domain.FromMachine, "work", "TOKEN", big)
	assert.ErrorContains(t, err, "too large")
	assert.Assert(t, !errors.Is(err, domain.ErrNotFound))
	assert.Assert(t, !strings.Contains(fmt.Sprintf("%+v", err), value))
}
