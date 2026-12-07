// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain_test

import (
	"errors"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/domain"
)

// around puts the character r between "a" and "b".
func around(r rune) string { return "a" + string(r) + "b" }

func TestCheckText_RefusesWhatBreaksALine(t *testing.T) {
	t.Parallel()
	for _, ok := range []string{"", "公司账号", "Work (team) - 2", "emoji " + string(rune(0x1f642))} {
		assert.NilError(t, domain.CheckText("description", ok))
	}
	for name, r := range map[string]rune{
		"newline": '\n', "tab": '\t', "NUL": 0, "DEL": 0x7f, "C1": 0x85,
		"line separator": 0x2028, "paragraph separator": 0x2029,
		"zero-width space": 0x200b, "zero-width joiner": 0x200d, "word joiner": 0x2060, "BOM": 0xfeff,
		"right-to-left override": 0x202e, "isolate": 0x2067, "RLM": 0x200f, "Arabic letter mark": 0x061c,
	} {
		err := domain.CheckText("description", around(r))
		var cc *domain.ControlCharError
		assert.Assert(t, errors.As(err, &cc), name)
		assert.Equal(t, cc.Field, "description")
	}
}

func TestDisplayText_ReplacesControlCharactersWithSpaces(t *testing.T) {
	t.Parallel()
	assert.Equal(t, domain.DisplayText(around('\n')+string(rune(0x202e))+"!"), "a b !")
	assert.Equal(t, domain.DisplayText("公司账号"), "公司账号")
}
