// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain_test

import (
	"errors"
	"fmt"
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
	bun := domain.ToolSelection{Name: toolName(t, "bun")}
	fonts := domain.ToolSelection{Name: toolName(t, "cjk-fonts")}

	assert.Equal(t, fmt.Sprint(domain.WithLocaleTools([]domain.ToolSelection{bun}, zh)), fmt.Sprint([]domain.ToolSelection{bun, fonts}))
	assert.Equal(t, fmt.Sprint(domain.WithLocaleTools([]domain.ToolSelection{bun}, en)), fmt.Sprint([]domain.ToolSelection{bun}))
	// Already selected, perhaps at a version.
	assert.Equal(t, fmt.Sprint(domain.WithLocaleTools([]domain.ToolSelection{fonts}, zh)), fmt.Sprint([]domain.ToolSelection{fonts}))
}
