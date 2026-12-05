// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package config_test

import (
	"errors"
	"testing"

	"gotest.tools/v3/assert"
	"gotest.tools/v3/golden"

	"github.com/kakala666/cago/internal/config"
	"github.com/kakala666/cago/internal/domain"
)

const teamTemplate = `apiVersion: cago/v1
kind: Template
name: team-dev
description: 团队统一的开发环境
identity: work
resources:
  cpus: 6
  memory: 8GiB
agents:
  - name: claude-code
  - name: codex
locale:
  language: zh_CN
provisionScripts:
  - content: |
      sudo apt-get install -y ripgrep fd-find
`

func TestParseTemplate(t *testing.T) {
	t.Parallel()
	tpl, err := config.ParseTemplate([]byte(teamTemplate))

	assert.NilError(t, err)
	assert.Equal(t, tpl.Name.String(), "team-dev")
	assert.Equal(t, tpl.Description, "团队统一的开发环境")
	assert.Equal(t, tpl.Machine.Identity.String(), "work")
	assert.Equal(t, tpl.Machine.Resources.CPUs, 6)
	assert.Equal(t, tpl.Machine.Resources.Disk, domain.DefaultResources().Disk, "unset fields keep defaults")
	assert.Equal(t, len(tpl.Machine.Agents), 2)
	assert.Equal(t, len(tpl.Machine.Layer.ProvisionScripts), 1)
}

func TestFormatTemplate_GoldenAndRoundTrip(t *testing.T) {
	t.Parallel()
	tpl, err := config.ParseTemplate([]byte(teamTemplate))
	assert.NilError(t, err)

	out, err := config.FormatTemplate(tpl)

	assert.NilError(t, err)
	golden.Assert(t, string(out), "template-team.golden.yaml")
	again, err := config.ParseTemplate(out)
	assert.NilError(t, err)
	second, err := config.FormatTemplate(again)
	assert.NilError(t, err)
	assert.Equal(t, string(second), string(out))
}

func TestParseTemplate_Errors(t *testing.T) {
	t.Parallel()
	for field, doc := range map[string]string{
		"name":           "name: Team\n",
		"egress.mode":    "name: t\negress: {mode: vpn}\n",
		"agents[0].name": "name: t\nagents: [{name: 'Bad Name'}]\n",
	} {
		_, err := config.ParseTemplate([]byte("apiVersion: cago/v1\nkind: Template\n" + doc))
		var fieldErr *config.FieldError
		assert.Assert(t, errors.As(err, &fieldErr), "%s: got %v", field, err)
		assert.Equal(t, fieldErr.Field, field)
	}
	_, err := config.ParseTemplate([]byte("apiVersion: cago/v1\nkind: Template\nname: t\ndisplayName: x\n"))
	assert.ErrorContains(t, err, "displayName", "a Template has no displayName")
}

const customAgent = `apiVersion: cago/v1
kind: Agent
name: aider
description: AI pair programming in your terminal
install: |
  pipx install aider-chat
update: pipx upgrade aider-chat
configDirs: [~/.aider]
requiredEnv: [OPENAI_API_KEY]
command: aider
`

func TestParseAgent(t *testing.T) {
	t.Parallel()
	d, err := config.ParseAgent([]byte(customAgent))

	assert.NilError(t, err)
	assert.Equal(t, d.Name.String(), "aider")
	assert.Equal(t, d.Install, "pipx install aider-chat\n")
	assert.Equal(t, d.Update, "pipx upgrade aider-chat")
	assert.Equal(t, d.ConfigDirs[0].String(), "/home/cago/.aider")
	assert.Equal(t, d.RequiredEnv[0].String(), "OPENAI_API_KEY")
	assert.Equal(t, d.Command, "aider")
}

func TestParseAgent_Errors(t *testing.T) {
	t.Parallel()
	for field, doc := range map[string]string{
		"name":           "name: Aider\ninstall: x\ncommand: aider\n",
		"configDirs[0]":  "name: a\ninstall: x\ncommand: a\nconfigDirs: [relative]\n",
		"requiredEnv[0]": "name: a\ninstall: x\ncommand: a\nrequiredEnv: [A-B]\n",
	} {
		_, err := config.ParseAgent([]byte("apiVersion: cago/v1\nkind: Agent\n" + doc))
		var fieldErr *config.FieldError
		assert.Assert(t, errors.As(err, &fieldErr), "%s: got %v", field, err)
		assert.Equal(t, fieldErr.Field, field)
	}
	_, err := config.ParseAgent([]byte("apiVersion: cago/v1\nkind: Agent\nname: a\ncommand: a\n"))
	var defErr *domain.AgentDefinitionError
	assert.Assert(t, errors.As(err, &defErr), "missing install command, got %v", err)
}
