// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package i18n_test

import (
	"regexp"
	"strconv"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/i18n"
)

var verb = regexp.MustCompile(`%(?:\[(\d+)\])?[-+# 0-9.]*[a-zA-Z]`)

// argsUsed returns which arguments (1-based) a format string refers to,
// following fmt's rules for explicit indexes such as %[2]s.
func argsUsed(format string) map[int]bool {
	used := map[int]bool{}
	next := 1
	for _, m := range verb.FindAllStringSubmatch(format, -1) {
		if m[1] != "" {
			n, _ := strconv.Atoi(m[1])
			next = n
		}
		used[next] = true
		next++
	}
	return used
}

func TestCatalog_EveryMessageHasBothLanguagesWithTheSameVerbs(t *testing.T) {
	t.Parallel()
	en, zh := i18n.New(i18n.English), i18n.New(i18n.Chinese)
	for _, key := range i18n.Keys() {
		e, z := en.Raw(key), zh.Raw(key)
		assert.Assert(t, e != "" && z != "", "%s needs both languages", key)
		assert.DeepEqual(t, argsUsed(z), argsUsed(e))
	}
}

func TestDetect(t *testing.T) {
	t.Parallel()
	env := func(v string) func(string) string {
		return func(k string) string {
			if k == "CAGO_LANG" {
				return v
			}
			return ""
		}
	}
	assert.Equal(t, i18n.Detect(env(""), "zh_CN.UTF-8"), i18n.Chinese)
	assert.Equal(t, i18n.Detect(env(""), "en_US.UTF-8"), i18n.English)
	assert.Equal(t, i18n.Detect(env(""), ""), i18n.English)
	assert.Equal(t, i18n.Detect(env("en"), "zh_CN.UTF-8"), i18n.English, "CAGO_LANG wins")
	assert.Equal(t, i18n.Detect(env("zh"), "en_US.UTF-8"), i18n.Chinese)
}

func TestT_FormatsAndFallsBackToTheKey(t *testing.T) {
	t.Parallel()
	p := i18n.New(i18n.Chinese)
	assert.Equal(t, p.T("machine.created", "work"), "已创建机器 work。")
	assert.Equal(t, p.T("no.such.key"), "no.such.key")
}
