// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui_test

import (
	"slices"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/cagodtest"
	"github.com/kakala666/cago/internal/i18n"
	"github.com/kakala666/cago/internal/ui"
)

// toolsWith are settings with the default Tools on or off, the Tools named
// and the language.
func toolsWith(defaults bool, language string, tools ...ui.ToolSettings) ui.MachineSettings {
	return ui.MachineSettings{DefaultTools: defaults, Tools: tools, Locale: ui.LocaleSettings{Language: language}}
}

func TestToolPlan_Options(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	s := ui.NewMachineService(connect(t, d, i18n.Chinese), &picker{})

	plan, err := s.ToolPlan(t.Context(), toolsWith(true, ""))

	assert.NilError(t, err)
	// apptest.Catalog's Tools, by name.
	var names []string
	for _, o := range plan.Options {
		names = append(names, o.Name)
	}
	assert.DeepEqual(t, names, []string{"bun", "cjk-fonts", "claude-code", "git", "node"})
	fonts := plan.Options[1]
	assert.Equal(t, fonts.Description, "中日韩字体", "in the UI's language")
	assert.Assert(t, fonts.Default)
	node := plan.Options[4]
	assert.DeepEqual(t, node.Versions, []string{"24", "22"})
	claude := plan.Options[2]
	assert.DeepEqual(t, claude.Requires, []string{"node"})
	assert.Assert(t, claude.Updatable && !node.Updatable)
	assert.DeepEqual(t, plan.Dependencies, []ui.RequiredTool{})
	assert.DeepEqual(t, plan.LocaleTools, []string{})
}

func TestToolPlan_DependenciesComeWithWhatRequiresThem(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	s := ui.NewMachineService(connect(t, d, i18n.English), &picker{})

	without, err := s.ToolPlan(t.Context(), toolsWith(false, "en_US.UTF-8", ui.ToolSettings{Name: "claude-code"}))
	assert.NilError(t, err)
	with, err := s.ToolPlan(t.Context(), toolsWith(true, "en_US.UTF-8", ui.ToolSettings{Name: "claude-code"}))
	assert.NilError(t, err)

	assert.DeepEqual(t, without.Dependencies, []ui.RequiredTool{{Name: "node", RequiredBy: []string{"claude-code"}}})
	assert.DeepEqual(t, with.Dependencies, []ui.RequiredTool{}) // node is a default Tool
}

func TestToolPlan_LanguageAddsFontsOnlyWithoutTheDefaultTools(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	s := ui.NewMachineService(connect(t, d, i18n.English), &picker{})

	for _, tc := range []struct {
		name     string
		settings ui.MachineSettings
		want     []string
	}{
		{"Japanese, no default Tools", toolsWith(false, "ja_JP.UTF-8"), []string{"cjk-fonts"}},
		{"Japanese, default Tools", toolsWith(true, "ja_JP.UTF-8"), []string{}},
		{"English, no default Tools", toolsWith(false, "en_US.UTF-8"), []string{}},
		// apptest.Host's language is Chinese.
		{"the host's, no default Tools", toolsWith(false, ""), []string{"cjk-fonts"}},
		{"Chinese, fonts chosen", toolsWith(false, "zh_CN.UTF-8", ui.ToolSettings{Name: "cjk-fonts"}), []string{}},
	} {
		plan, err := s.ToolPlan(t.Context(), tc.settings)

		assert.NilError(t, err, tc.name)
		assert.DeepEqual(t, plan.LocaleTools, tc.want)
	}
}

func TestToolPlan_AProblemKeepsTheOptions(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	s := ui.NewMachineService(connect(t, d, i18n.English), &picker{})

	plan, err := s.ToolPlan(t.Context(), toolsWith(true, "", ui.ToolSettings{Name: "node", Version: "8"}))

	assert.NilError(t, err)
	assert.Assert(t, plan.Problem != nil)
	assert.Equal(t, plan.Problem.Field, "tools[0]")
	assert.Equal(t, len(plan.Options), 5)
}

func TestLocaleChoices(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	s := ui.NewMachineService(connect(t, d, i18n.English), &picker{})

	got, err := s.LocaleChoices(t.Context())

	assert.NilError(t, err)
	assert.Equal(t, got.HostLanguage, "zh_CN.UTF-8", "apptest.Host's")
	assert.Equal(t, got.HostTimezone, "Asia/Shanghai")
	assert.Assert(t, slices.ContainsFunc(got.Languages, func(o ui.LocaleOption) bool {
		return o.Value == "ja_JP.UTF-8" && o.Label != ""
	}), "%v", got.Languages)
	assert.Assert(t, slices.Contains(got.Timezones, "Europe/Berlin"), "%v", got.Timezones)
	assert.Assert(t, slices.Contains(got.Timezones, "UTC"))
}

func TestChooseMountFolder(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	p := &picker{dir: "D:/code"}
	s := ui.NewMachineService(connect(t, d, i18n.Chinese), p)

	got, err := s.ChooseMountFolder(t.Context(), "D:/old")

	assert.NilError(t, err)
	assert.Equal(t, got, "D:/code")
	assert.Equal(t, p.start, "D:/old")
	assert.Equal(t, p.title, "选择要挂载的文件夹")
}
