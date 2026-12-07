// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package config_test

import (
	"errors"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/config"
	"github.com/kakala666/cago/internal/domain"
)

const fullIdentity = `apiVersion: cago/v1
kind: Identity
name: Work
description: 公司账号
git:
  userName: kakala666
  email: someone@example.com
ssh:
  keys:
    - C:/Users/me/.ssh/id_ed25519_work
env:
  CLAUDE_CODE_USE_BEDROCK: "0"
secrets: [ANTHROPIC_API_KEY]
mounts:
  - host: C:/Users/me/AppData/Local/Cago/identities/work/claude-code/.claude
    target: ~/.claude
    writable: true
startupScripts:
  - content: echo hello
`

func TestParseIdentity_FullFile(t *testing.T) {
	t.Parallel()
	id, err := config.ParseIdentity([]byte(fullIdentity))

	assert.NilError(t, err)
	assert.Equal(t, id.Name.String(), "work")
	assert.Equal(t, id.Description, "公司账号")
	assert.Equal(t, id.Git, domain.GitConfig{UserName: "kakala666", Email: "someone@example.com"})
	assert.Equal(t, len(id.SSH.Keys), 1)
	assert.Equal(t, id.SSH.Keys[0].String(), `C:\Users\me\.ssh\id_ed25519_work`)
	assert.Assert(t, !id.SSH.HostAgent)
	assert.DeepEqual(t, id.Layer.Env, map[string]string{"CLAUDE_CODE_USE_BEDROCK": "0"})
	assert.DeepEqual(t, id.Layer.Secrets, []string{"ANTHROPIC_API_KEY"})
	assert.Equal(t, id.Layer.Mounts[0].Target.String(), "/home/cago/.claude")
	assert.DeepEqual(t, id.Layer.StartupScripts, []domain.Script{{Content: "echo hello"}})
}

func TestParseIdentity_Errors(t *testing.T) {
	t.Parallel()
	_, err := config.ParseIdentity([]byte("apiVersion: cago/v1\nkind: Machine\nname: work\n"))
	var headerErr *config.HeaderError
	assert.Assert(t, errors.As(err, &headerErr), "wrong kind")

	for field, doc := range map[string]string{
		"name":        "name: 'my work'\n",
		"ssh.keys[0]": "name: w\nssh: {keys: [relative/key]}\n",
		"ssh":         "name: w\nssh: {keys: ['C:/k'], hostAgent: true}\n",
		"env.A-B":     "name: w\nenv: {A-B: x}\n",
	} {
		_, err := config.ParseIdentity([]byte("apiVersion: cago/v1\nkind: Identity\n" + doc))
		var fieldErr *config.FieldError
		assert.Assert(t, errors.As(err, &fieldErr), "%s: got %v", field, err)
		assert.Equal(t, fieldErr.Field, field)
	}

	_, err = config.ParseIdentity([]byte("apiVersion: cago/v1\nkind: Identity\nname: w\n" +
		"env: {TOKEN: x}\nsecrets: [TOKEN]\n"))
	var conflict *domain.EnvConflictError
	assert.Assert(t, errors.As(err, &conflict), "the whole Identity is validated, got %v", err)
}
