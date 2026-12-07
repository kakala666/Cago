// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain_test

import (
	"errors"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/domain"
)

func TestParseLanguage_AcceptsAndNormalizes(t *testing.T) {
	t.Parallel()
	tests := []struct{ input, want string }{
		{"zh_CN.UTF-8", "zh_CN.UTF-8"},
		{"zh_CN", "zh_CN.UTF-8"},
		{"zh-CN", "zh_CN.UTF-8"},
		{"en_US.utf8", "en_US.UTF-8"},
		{"ja_JP", "ja_JP.UTF-8"},
		{"C.UTF-8", "C.UTF-8"},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			t.Parallel()
			got, err := domain.ParseLanguage(tt.input)
			assert.NilError(t, err)
			assert.Equal(t, got.String(), tt.want)
		})
	}
}

func TestParseLanguage_RejectsInvalid(t *testing.T) {
	t.Parallel()
	for _, input := range []string{"", "chinese", "zh_CN.GBK", "ZH_cn", "zh_CN.UTF-8 ", "z_CN", "zh__CN"} {
		t.Run(input, func(t *testing.T) {
			t.Parallel()
			_, err := domain.ParseLanguage(input)
			var localeErr *domain.LocaleError
			assert.Assert(t, errors.As(err, &localeErr), "expected *LocaleError for %q, got %v", input, err)
		})
	}
}

func TestLanguage_NeedsCJKFonts(t *testing.T) {
	t.Parallel()
	tests := []struct {
		input string
		want  bool
	}{
		{"zh_CN", true},
		{"zh_TW", true},
		{"ja_JP", true},
		{"ko_KR", true},
		{"en_US", false},
		{"de_DE", false},
		{"C.UTF-8", false},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			t.Parallel()
			lang, err := domain.ParseLanguage(tt.input)
			assert.NilError(t, err)
			assert.Equal(t, lang.NeedsCJKFonts(), tt.want)
		})
	}
}

func TestParseTimezone(t *testing.T) {
	t.Parallel()
	follow, err := domain.ParseTimezone("")
	assert.NilError(t, err)
	assert.Assert(t, follow.FollowsHost(), "empty timezone follows the host")

	for _, input := range []string{"Asia/Shanghai", "America/Argentina/Buenos_Aires", "UTC", "Etc/GMT-8"} {
		tz, err := domain.ParseTimezone(input)
		assert.NilError(t, err, input)
		assert.Equal(t, tz.String(), input)
		assert.Assert(t, !tz.FollowsHost())
	}
	for _, input := range []string{"Asia/Shang hai", "../etc/passwd", "/Asia/Shanghai", "Asia/", "Asia//Shanghai", "8"} {
		_, err := domain.ParseTimezone(input)
		var localeErr *domain.LocaleError
		assert.Assert(t, errors.As(err, &localeErr), "expected *LocaleError for %q, got %v", input, err)
	}
}

func TestLanguage_ZeroValueFollowsHost(t *testing.T) {
	t.Parallel()
	assert.Assert(t, domain.Language{}.FollowsHost())
	lang, err := domain.ParseLanguage("zh_CN")
	assert.NilError(t, err)
	assert.Assert(t, !lang.FollowsHost())
}

// Choosing a CJK language is a shortcut (ADR-0015) that selects the
// cjk-fonts Tool.
func TestLocaleTools_CJKLanguagesSelectTheFontsTool(t *testing.T) {
	t.Parallel()
	zh, err := domain.ParseLanguage("zh_CN")
	assert.NilError(t, err)
	en, err := domain.ParseLanguage("en_US")
	assert.NilError(t, err)
	tools := append(catalog(t), domain.ToolDefinition{
		Name: toolName(t, "cjk-fonts"), BuiltIn: true, Default: true, Script: "apt-get install -y fonts-noto-cjk",
	})
	machine := func(lang domain.Language, defaults bool, selected ...string) domain.Machine {
		m := domain.NewMachine(domain.MachineName{})
		m.Locale.Language = lang
		m.DefaultTools = defaults
		for _, s := range selected {
			m.Tools = append(m.Tools, domain.ToolSelection{Name: toolName(t, s)})
		}
		return m
	}
	resolve := func(m domain.Machine) []string {
		got, err := domain.ResolveMachineTools(m, tools)
		assert.NilError(t, err)
		return sources(got)
	}

	assert.DeepEqual(t, resolve(machine(zh, false, "bun")), []string{"bun@ [selected]", "cjk-fonts@ [locale]"})
	assert.DeepEqual(t, resolve(machine(en, false, "bun")), []string{"bun@ [selected]"})
	// Following the host is resolved first: alone, it selects nothing.
	assert.DeepEqual(t, resolve(machine(domain.Language{}, false, "bun")), []string{"bun@ [selected]"})
	// Already a default Tool, or selected: the language is a reason as well.
	assert.DeepEqual(t, resolve(machine(zh, true)), []string{
		"node@24 [default]", "git@ [default]", "cjk-fonts@ [default locale]",
	})
	assert.DeepEqual(t, resolve(machine(zh, false, "cjk-fonts")), []string{"cjk-fonts@ [selected locale]"})
}
