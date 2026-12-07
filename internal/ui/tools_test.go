// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"gotest.tools/v3/assert"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/cagodtest"
	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/i18n"
	"github.com/kakala666/cago/internal/ui"
)

func TestToolList(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	s := ui.NewToolService(connect(t, d, i18n.English))
	dir := filepath.Join(d.Store.ConfigDir().String(), "tools")
	assert.NilError(t, os.MkdirAll(dir, 0o755))
	assert.NilError(t, os.WriteFile(filepath.Join(dir, "broken.yaml"), []byte("nope: 1\n"), 0o600))

	got, err := s.List(t.Context())

	assert.NilError(t, err)
	names := []string{}
	for _, tool := range got.Tools {
		names = append(names, tool.Name)
	}
	assert.DeepEqual(t, names, []string{"bun", "cjk-fonts", "claude-code", "git", "node"})
	assert.DeepEqual(t, got.Tools[4], ui.ToolRow{
		Name: "node", BuiltIn: true, Default: true, Preinstalled: true,
		Versions: []string{"24", "22"}, Requires: []string{},
	})
	assert.DeepEqual(t, got.Tools[1], ui.ToolRow{
		Name: "cjk-fonts", Description: "CJK fonts", DescriptionZh: "中日韩字体",
		BuiltIn: true, Default: true, Preinstalled: true, Versions: []string{}, Requires: []string{},
	})
	assert.DeepEqual(t, got.Tools[2], ui.ToolRow{
		Name: "claude-code", BuiltIn: true, Updatable: true, Versions: []string{}, Requires: []string{"node"},
	})
	assert.Equal(t, len(got.Problems), 1)
	assert.Equal(t, got.Problems[0].Name, "broken")
}

// toolRig is a cagod with Machines that get node for different reasons, and
// one whose Tools cannot be worked out.
func newToolRig(t *testing.T) *cagodtest.Cagod {
	t.Helper()
	d := cagodtest.New(t, cagodtest.Options{})
	ctx := t.Context()
	for name, yaml := range map[string]string{
		// node 22 selected, and required by claude-code.
		"app": "apiVersion: cago/v1\nkind: Machine\nname: app\ntools:\n  - node: 22\n  - claude-code\n",
		// node as a default Tool.
		"plain": "apiVersion: cago/v1\nkind: Machine\nname: plain\n",
		// No default Tools: only what claude-code requires.
		"lean": "apiVersion: cago/v1\nkind: Machine\nname: lean\ndefaultTools: false\ntools:\n  - claude-code\n",
		// No Tools at all.
		"bare":  "apiVersion: cago/v1\nkind: Machine\nname: bare\ndefaultTools: false\n",
		"stale": "",
	} {
		_, err := d.Client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: name})
		assert.NilError(t, err)
		if yaml != "" {
			_, err = d.Client.ApplyMachineConfig(ctx, &cagov1.ApplyMachineConfigRequest{Yaml: yaml})
			assert.NilError(t, err)
		}
	}
	// A Tool no longer defined, which the API would refuse.
	stale, err := domain.ParseMachineName("stale")
	assert.NilError(t, err)
	deno, err := domain.ParseToolName("deno")
	assert.NilError(t, err)
	m, err := d.Store.LoadMachine(stale)
	assert.NilError(t, err)
	m.Tools = []domain.ToolSelection{{Name: deno}}
	_, err = d.Store.SaveMachine(m, nil)
	assert.NilError(t, err)
	return d
}

func TestToolDetail(t *testing.T) {
	t.Parallel()
	d := newToolRig(t)
	s := ui.NewToolService(connect(t, d, i18n.English))

	got, err := s.Detail(t.Context(), "node")

	assert.NilError(t, err)
	assert.DeepEqual(t, got, ui.ToolDetail{
		ToolRow: ui.ToolRow{
			Name: "node", BuiltIn: true, Default: true, Preinstalled: true,
			Versions: []string{"24", "22"}, Requires: []string{},
		},
		// The Machines that get it, by name, with every reason.
		Machines: []ui.ToolMachine{
			{Machine: "app", Version: "22", Source: ui.ToolSelected, Sources: []ui.ToolSource{ui.ToolSelected, ui.ToolDefault, ui.ToolDependency}},
			{Machine: "lean", Version: "24", Source: ui.ToolDependency, Sources: []ui.ToolSource{ui.ToolDependency}},
			{Machine: "plain", Version: "24", Source: ui.ToolDefault, Sources: []ui.ToolSource{ui.ToolDefault}},
		},
		Unresolved: []string{"stale"},
	})
}

func TestToolDetail_Locale(t *testing.T) {
	t.Parallel()
	d := newToolRig(t)
	s := ui.NewToolService(connect(t, d, i18n.English))

	got, err := s.Detail(t.Context(), "cjk-fonts")

	assert.NilError(t, err)
	byName := map[string]ui.ToolMachine{}
	for _, m := range got.Machines {
		byName[m.Machine] = m
	}
	// The test host's language is Chinese: a Machine without default Tools
	// still gets the fonts.
	assert.DeepEqual(t, byName["bare"].Sources, []ui.ToolSource{ui.ToolLocale})
	assert.DeepEqual(t, byName["plain"].Sources, []ui.ToolSource{ui.ToolDefault, ui.ToolLocale})
}

func TestToolDetail_NotFound(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	s := ui.NewToolService(connect(t, d, i18n.Chinese))

	_, err := s.Detail(t.Context(), "ghost")

	uiErr, ok := errors.AsType[*ui.ServiceError](err)
	assert.Assert(t, ok, "got %v", err)
	assert.DeepEqual(t, *uiErr, ui.ServiceError{Code: "not-found", Message: "工具 ghost 不存在。"})
}
