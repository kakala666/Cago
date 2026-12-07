// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain_test

import (
	"errors"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/domain"
)

func TestParseTemplateName(t *testing.T) {
	t.Parallel()
	n, err := domain.ParseTemplateName("claude-code-dev")
	assert.NilError(t, err)
	assert.Equal(t, n.String(), "claude-code-dev")
	for _, s := range []string{"", "Dev", "1dev", "dev-"} {
		_, err := domain.ParseTemplateName(s)
		var nameErr *domain.TemplateNameError
		assert.Assert(t, errors.As(err, &nameErr), s)
	}
}

func richTemplate(t *testing.T) domain.Template {
	t.Helper()
	m := newMachine(t)
	m.Layer.Env = map[string]string{"A": "1"}
	m.Layer.Secrets = []string{"TOKEN"}
	m.Layer.Mounts = []domain.Mount{mount(t, `D:\code`, "/work", true)}
	m.Layer.StartupScripts = []domain.Script{{Content: "echo hi"}}
	pf, err := domain.NewPortForward(3000, 0, false)
	assert.NilError(t, err)
	m.PortForwards = []domain.PortForward{pf}
	m.Tools = []domain.ToolSelection{{Name: toolName(t, "codex")}}
	id, err := domain.ParseIdentityName("work")
	assert.NilError(t, err)
	m.Identity = &id
	name, err := domain.ParseTemplateName("dev")
	assert.NilError(t, err)
	return domain.Template{Name: name, Description: domain.Description{English: "dev box"}, Machine: m}
}

func TestTemplate_InstantiateCopiesTheConfiguration(t *testing.T) {
	t.Parallel()
	tpl := richTemplate(t)
	name, err := domain.ParseMachineName("project-a")
	assert.NilError(t, err)

	m := tpl.Instantiate(name)

	assert.Equal(t, m.Name.String(), "project-a")
	assert.Equal(t, m.Identity.String(), "work")
	m.Layer.Env["A"] = "changed"
	m.Layer.Secrets[0] = "CHANGED"
	m.Layer.Mounts[0].Writable = false
	m.Layer.StartupScripts[0].Content = "changed"
	m.PortForwards[0].LAN = true
	m.Tools[0].Update = true
	other, err := domain.ParseIdentityName("other")
	assert.NilError(t, err)
	*m.Identity = other

	again := tpl.Instantiate(name)
	assert.Equal(t, again.Layer.Env["A"], "1")
	assert.Equal(t, again.Layer.Secrets[0], "TOKEN")
	assert.Assert(t, again.Layer.Mounts[0].Writable)
	assert.Equal(t, again.Layer.StartupScripts[0].Content, "echo hi")
	assert.Assert(t, !again.PortForwards[0].LAN)
	assert.Assert(t, !again.Tools[0].Update)
	assert.Equal(t, again.Identity.String(), "work")
}

func TestTemplateFromMachine_CopiesAndDropsTheName(t *testing.T) {
	t.Parallel()
	src := richTemplate(t).Machine
	name, err := domain.ParseTemplateName("exported")
	assert.NilError(t, err)

	tpl := domain.TemplateFromMachine(src, name, "exported from work")

	assert.Equal(t, tpl.Machine.Name, domain.MachineName{}, "a Template has no Machine name")
	assert.Equal(t, tpl.Machine.Identity.String(), "work", "only the suggested Identity name is kept")
	src.Layer.Env["A"] = "changed"
	assert.Equal(t, tpl.Machine.Layer.Env["A"], "1")
}
