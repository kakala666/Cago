// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain_test

import (
	"errors"
	"strings"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/domain"
)

func TestParseIdentityName(t *testing.T) {
	t.Parallel()
	for input, want := range map[string]string{"work": "work", "Personal": "personal", "ls": "ls"} {
		got, err := domain.ParseIdentityName(input)
		assert.NilError(t, err, input)
		assert.Equal(t, got.String(), want)
	}
	for _, input := range []string{"", "1work", "my work", "work-"} {
		_, err := domain.ParseIdentityName(input)
		var nameErr *domain.IdentityNameError
		assert.Assert(t, errors.As(err, &nameErr), "expected *IdentityNameError for %q, got %v", input, err)
	}
}

// The git name and email are a shortcut (ADR-0015): they become the
// Identity's first Provision Script, run as the Machine's user.
func TestIdentity_GitShortcutIsAProvisionScript(t *testing.T) {
	t.Parallel()
	user := domain.Script{Content: "echo mine"}
	id := domain.Identity{
		Layer: domain.Layer{ProvisionScripts: []domain.Script{user}},
		Git:   domain.GitConfig{UserName: "Ann O'Neil", Email: "ann@example.com"},
	}

	layer := id.EffectiveLayer()

	assert.Equal(t, len(layer.ProvisionScripts), 2)
	git := layer.ProvisionScripts[0]
	assert.Assert(t, !git.AsRoot)
	assert.Equal(t, git.Content, "if ! command -v git >/dev/null; then\n"+
		"  echo 'cago: git is not installed; skipping its user name and email' >&2\n  exit 0\nfi\n"+
		`git config --global user.name 'Ann O'\''Neil'`+"\n"+
		"git config --global user.email 'ann@example.com'\n")
	assert.DeepEqual(t, layer.ProvisionScripts[1], user)
	assert.Equal(t, len(id.Layer.ProvisionScripts), 1, "the Identity itself is unchanged")

	onlyName := domain.Identity{Git: domain.GitConfig{UserName: "Ann"}}
	assert.Assert(t, !strings.Contains(onlyName.EffectiveLayer().ProvisionScripts[0].Content, "user.email"))
	assert.Equal(t, len(domain.Identity{}.EffectiveLayer().ProvisionScripts), 0, "no git settings, no script")
}
