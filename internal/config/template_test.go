// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package config_test

import (
	"errors"
	"strings"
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
tools:
  - claude-code
  - codex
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
	assert.Equal(t, tpl.Description, domain.Description{English: "团队统一的开发环境"}, "the only description")
	assert.Equal(t, tpl.Machine.Identity.String(), "work")
	assert.Equal(t, tpl.Machine.Resources.CPUs, 6)
	assert.Equal(t, tpl.Machine.Resources.Disk, domain.DefaultResources().Disk, "unset fields keep defaults")
	assert.Equal(t, len(tpl.Machine.Tools), 2)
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

// A description is one text, taken as the English one, or one in each
// language.
func TestTemplateDescription_InEnglishAndChinese(t *testing.T) {
	t.Parallel()
	single, err := config.ParseTemplate([]byte("apiVersion: cago/v1\nkind: Template\nname: t\ndescription: 团队的环境\n"))
	assert.NilError(t, err)
	assert.Equal(t, single.Description, domain.Description{English: "团队的环境"})

	const both = "apiVersion: cago/v1\nkind: Template\nname: t\ndescription:\n  en: Team box\n  zh: 团队的环境\n"
	tpl, err := config.ParseTemplate([]byte(both))
	assert.NilError(t, err)
	assert.Equal(t, tpl.Description, domain.Description{English: "Team box", Chinese: "团队的环境"})
	out, err := config.FormatTemplate(tpl)
	assert.NilError(t, err)
	assert.Assert(t, strings.HasPrefix(string(out), both), "%s", out)
	single.Description = domain.Description{English: "Team box"}
	out, err = config.FormatTemplate(single)
	assert.NilError(t, err)
	assert.Assert(t, strings.Contains(string(out), "\ndescription: Team box\n"), "one text when there is no Chinese: %s", out)

	for _, doc := range []string{
		"description: {en: a, fr: b}\n",
		"description: {zh: 只有中文}\n",
		"description: [a]\n",
		"description: {en: [a]}\n",
	} {
		_, err := config.ParseTemplate([]byte("apiVersion: cago/v1\nkind: Template\nname: t\n" + doc))
		var fieldErr *config.FieldError
		assert.Assert(t, errors.As(err, &fieldErr), "%s: got %v", doc, err)
		assert.Equal(t, fieldErr.Field, "description")
	}
}

func TestParseTemplate_Errors(t *testing.T) {
	t.Parallel()
	for field, doc := range map[string]string{
		"name":        "name: Team\n",
		"egress.mode": "name: t\negress: {mode: vpn}\n",
		"tools[0]":    "name: t\ntools: ['Bad Name']\n",
	} {
		_, err := config.ParseTemplate([]byte("apiVersion: cago/v1\nkind: Template\n" + doc))
		var fieldErr *config.FieldError
		assert.Assert(t, errors.As(err, &fieldErr), "%s: got %v", field, err)
		assert.Equal(t, fieldErr.Field, field)
	}
	_, err := config.ParseTemplate([]byte("apiVersion: cago/v1\nkind: Template\nname: t\ndisplayName: x\n"))
	assert.ErrorContains(t, err, "displayName", "a Template has no displayName")
}
