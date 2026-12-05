// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain_test

import (
	"errors"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/domain"
)

func agentName(t *testing.T, s string) domain.AgentName {
	t.Helper()
	n, err := domain.ParseAgentName(s)
	assert.NilError(t, err)
	return n
}

func guestPath(t *testing.T, s string) domain.GuestPath {
	t.Helper()
	p, err := domain.ParseGuestPath(s)
	assert.NilError(t, err)
	return p
}

func TestParseAgentName(t *testing.T) {
	t.Parallel()
	for _, s := range []string{"claude-code", "codex", "gemini-cli", "opencode", "pi", "ls"} {
		assert.Equal(t, agentName(t, s).String(), s)
	}
	for _, s := range []string{"", "Claude", "1agent", "agent-", "my agent", "abcdefghijklmnopqrstuvwxyz0123456"} {
		_, err := domain.ParseAgentName(s)
		var nameErr *domain.AgentNameError
		assert.Assert(t, errors.As(err, &nameErr), "expected *AgentNameError for %q, got %v", s, err)
	}
}

func validAgent(t *testing.T) domain.AgentDefinition {
	t.Helper()
	return domain.AgentDefinition{
		Name:        agentName(t, "claude-code"),
		Description: "Anthropic Claude Code CLI",
		Install:     "npm install -g @anthropic-ai/claude-code",
		Update:      "npm update -g @anthropic-ai/claude-code",
		ConfigDirs:  []domain.GuestPath{guestPath(t, "~/.claude")},
		Command:     "claude",
	}
}

func TestAgentDefinition_Validate(t *testing.T) {
	t.Parallel()
	assert.NilError(t, validAgent(t).Validate())

	noUpdate := validAgent(t)
	noUpdate.Update = ""
	assert.NilError(t, noUpdate.Validate(), "update command is optional")

	for name, mutate := range map[string]func(*domain.AgentDefinition){
		"missing name":            func(d *domain.AgentDefinition) { d.Name = domain.AgentName{} },
		"missing install":         func(d *domain.AgentDefinition) { d.Install = "  " },
		"missing command":         func(d *domain.AgentDefinition) { d.Command = "" },
		"config dir outside home": func(d *domain.AgentDefinition) { d.ConfigDirs = []domain.GuestPath{guestPath(t, "/etc/claude")} },
		"config dir is home":      func(d *domain.AgentDefinition) { d.ConfigDirs = []domain.GuestPath{guestPath(t, "~")} },
	} {
		d := validAgent(t)
		mutate(&d)
		var defErr *domain.AgentDefinitionError
		assert.Assert(t, errors.As(d.Validate(), &defErr), name)
	}
}

func definition(t *testing.T, name, install string) domain.AgentDefinition {
	t.Helper()
	return domain.AgentDefinition{Name: agentName(t, name), Install: install, Command: name}
}

func TestMergeAgentCatalogs_UserDefinitionsOverrideBuiltIns(t *testing.T) {
	t.Parallel()
	builtin := []domain.AgentDefinition{
		definition(t, "codex", "npm i -g @openai/codex"),
		definition(t, "claude-code", "npm i -g @anthropic-ai/claude-code"),
	}
	user := []domain.AgentDefinition{
		definition(t, "claude-code", "curl -fsSL https://example.invalid/install.sh | bash"),
		definition(t, "aider", "pipx install aider-chat"),
	}

	got, err := domain.MergeAgentCatalogs(builtin, user)

	assert.NilError(t, err)
	var summary []string
	for _, d := range got {
		summary = append(summary, d.Name.String()+": "+d.Install)
	}
	assert.DeepEqual(t, summary, []string{
		"aider: pipx install aider-chat",
		"claude-code: curl -fsSL https://example.invalid/install.sh | bash",
		"codex: npm i -g @openai/codex",
	})
}

func TestMergeAgentCatalogs_RejectsDuplicatesAndInvalidDefinitions(t *testing.T) {
	t.Parallel()
	dup := []domain.AgentDefinition{definition(t, "codex", "a"), definition(t, "codex", "b")}
	_, err := domain.MergeAgentCatalogs(nil, dup)
	var defErr *domain.AgentDefinitionError
	assert.Assert(t, errors.As(err, &defErr), "duplicate user definitions")

	_, err = domain.MergeAgentCatalogs(dup, nil)
	assert.Assert(t, errors.As(err, &defErr), "duplicate built-in definitions")

	invalid := definition(t, "codex", "")
	_, err = domain.MergeAgentCatalogs(nil, []domain.AgentDefinition{invalid})
	assert.Assert(t, errors.As(err, &defErr), "invalid definition")
}

func TestResolveAgents_FindsSelectedAgentsInTheCatalog(t *testing.T) {
	t.Parallel()
	catalog := []domain.AgentDefinition{definition(t, "claude-code", "x"), definition(t, "codex", "y")}
	selected := []domain.AgentSelection{
		{Name: agentName(t, "codex"), AutoUpdate: true},
		{Name: agentName(t, "claude-code")},
	}

	got, err := domain.ResolveAgents(selected, catalog)

	assert.NilError(t, err)
	assert.Equal(t, len(got), 2)
	assert.Equal(t, got[0].Definition.Name.String(), "codex")
	assert.Assert(t, got[0].AutoUpdate)
	assert.Equal(t, got[1].Definition.Name.String(), "claude-code")
	assert.Assert(t, !got[1].AutoUpdate, "auto-update is off by default")

	_, err = domain.ResolveAgents([]domain.AgentSelection{{Name: agentName(t, "gemini-cli")}}, catalog)
	var unknown *domain.UnknownAgentError
	assert.Assert(t, errors.As(err, &unknown))
	assert.Equal(t, unknown.Name, "gemini-cli")
}

func TestAgentDefinition_ConfigMountsUnder(t *testing.T) {
	t.Parallel()
	opencode := domain.AgentDefinition{
		Name: agentName(t, "opencode"), Install: "x", Command: "opencode",
		ConfigDirs: []domain.GuestPath{guestPath(t, "~/.config/opencode"), guestPath(t, "~/.local/share/opencode")},
	}
	tests := []struct {
		name string
		base string
		want []mountView
	}{
		{
			name: "a Cago-managed Identity directory",
			base: `C:\Users\me\AppData\Local\Cago\identities\work\opencode`,
			want: []mountView{
				{`C:\Users\me\AppData\Local\Cago\identities\work\opencode\.config\opencode`, "/home/cago/.config/opencode", true},
				{`C:\Users\me\AppData\Local\Cago\identities\work\opencode\.local\share\opencode`, "/home/cago/.local/share/opencode", true},
			},
		},
		{
			name: "the host user's own home",
			base: "/Users/me",
			want: []mountView{
				{"/Users/me/.config/opencode", "/home/cago/.config/opencode", true},
				{"/Users/me/.local/share/opencode", "/home/cago/.local/share/opencode", true},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			base, err := domain.ParseHostPath(tt.base)
			assert.NilError(t, err)
			assert.DeepEqual(t, viewMounts(opencode.ConfigMountsUnder(base, true)), tt.want)
		})
	}
}
