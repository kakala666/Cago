// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package controlchar_test

import (
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/controlchar"
)

// around puts the character r between "a" and "b".
func around(r rune) string { return "a" + string(r) + "b" }

func TestIn_FindsWhatBreaksALine(t *testing.T) {
	t.Parallel()
	for _, ok := range []string{"", "公司账号", "Work (team) - 2", "emoji " + string(rune(0x1f642))} {
		assert.Assert(t, !controlchar.In(ok), "%q", ok)
	}
	for name, r := range map[string]rune{
		"newline": '\n', "tab": '\t', "NUL": 0, "DEL": 0x7f, "C1": 0x85,
		"line separator": 0x2028, "paragraph separator": 0x2029,
		"zero-width space": 0x200b, "zero-width joiner": 0x200d, "word joiner": 0x2060, "BOM": 0xfeff,
		"right-to-left override": 0x202e, "isolate": 0x2067, "RLM": 0x200f, "Arabic letter mark": 0x061c,
	} {
		assert.Assert(t, controlchar.In(around(r)), name)
	}
}

func TestToSpaces_ReplacesControlCharactersWithSpaces(t *testing.T) {
	t.Parallel()
	assert.Equal(t, controlchar.ToSpaces(around('\n')+string(rune(0x202e))+"!"), "a b !")
	assert.Equal(t, controlchar.ToSpaces("公司账号"), "公司账号")
}
