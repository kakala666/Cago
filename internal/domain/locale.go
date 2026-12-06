// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain

import (
	"fmt"
	"slices"
	"strings"
)

// Language is a POSIX locale name with UTF-8 encoding, such as "zh_CN.UTF-8".
// The zero value follows the host's language.
type Language struct {
	value string
}

// Timezone is an IANA time zone name, or the zero value to follow the host.
type Timezone struct {
	value string
}

// Locale is the language and time zone of a Machine (see GLOSSARY.md).
type Locale struct {
	Language Language
	Timezone Timezone
}

// LocaleError reports an invalid language or time zone.
type LocaleError struct {
	Input string
	What  string // "language" or "timezone"
}

func (e *LocaleError) Error() string {
	return fmt.Sprintf("invalid %s %q", e.What, e.Input)
}

// ParseLanguage accepts "ll_CC", "ll-CC" or "ll_CC.UTF-8" (and "C.UTF-8")
// and normalizes it to "ll_CC.UTF-8". Only UTF-8 is supported.
func ParseLanguage(s string) (Language, error) {
	fail := func() (Language, error) { return Language{}, &LocaleError{Input: s, What: "language"} }
	name, encoding, hasEncoding := strings.Cut(s, ".")
	if hasEncoding && !strings.EqualFold(encoding, "UTF-8") && !strings.EqualFold(encoding, "utf8") {
		return fail()
	}
	if name == "C" && hasEncoding {
		return Language{value: "C.UTF-8"}, nil
	}
	lang, country, ok := strings.Cut(strings.Replace(name, "-", "_", 1), "_")
	if !ok || !isAll(lang, isLower, 2, 3) || !isAll(country, isUpper, 2, 2) {
		return fail()
	}
	return Language{value: lang + "_" + country + ".UTF-8"}, nil
}

// String returns the normalized locale name, or "" when following the host.
func (l Language) String() string { return l.value }

// FollowsHost reports whether the Machine uses the host's language.
func (l Language) FollowsHost() bool { return l.value == "" }

// NeedsCJKFonts reports whether the language needs Chinese, Japanese or Korean fonts.
func (l Language) NeedsCJKFonts() bool {
	lang, _, _ := strings.Cut(l.value, "_")
	return lang == "zh" || lang == "ja" || lang == "ko"
}

// cjkFonts is the Tool a CJK language selects.
var cjkFonts = ToolName{value: "cjk-fonts"}

// WithLocaleTools adds the Tools the language is a shortcut for (ADR-0015):
// cjk-fonts for Chinese, Japanese and Korean, unless already selected.
func WithLocaleTools(selected []ToolSelection, lang Language) []ToolSelection {
	if !lang.NeedsCJKFonts() || slices.ContainsFunc(selected, func(s ToolSelection) bool { return s.Name == cjkFonts }) {
		return selected
	}
	return append(slices.Clone(selected), ToolSelection{Name: cjkFonts})
}

// ParseTimezone accepts an IANA time zone name such as "Asia/Shanghai"; the
// empty string means "follow the host". Only the form is checked, not whether
// the zone exists.
func ParseTimezone(s string) (Timezone, error) {
	if s == "" {
		return Timezone{}, nil
	}
	for part := range strings.SplitSeq(s, "/") {
		if part == "" || !isLetter(part[0]) || !isTimezoneChars(part) {
			return Timezone{}, &LocaleError{Input: s, What: "timezone"}
		}
	}
	return Timezone{value: s}, nil
}

// String returns the zone name, or "" when following the host.
func (t Timezone) String() string { return t.value }

// FollowsHost reports whether the Machine uses the host's time zone.
func (t Timezone) FollowsHost() bool { return t.value == "" }

func isTimezoneChars(s string) bool {
	for i := range len(s) {
		if c := s[i]; !isLetter(c) && !isDigit(c) && c != '_' && c != '-' && c != '+' {
			return false
		}
	}
	return true
}

func isLower(c byte) bool { return 'a' <= c && c <= 'z' }
func isUpper(c byte) bool { return 'A' <= c && c <= 'Z' }

// isAll reports whether s has between minLen and maxLen bytes, all satisfying ok.
func isAll(s string, ok func(byte) bool, minLen, maxLen int) bool {
	if len(s) < minLen || len(s) > maxLen {
		return false
	}
	for i := range len(s) {
		if !ok(s[i]) {
			return false
		}
	}
	return true
}
