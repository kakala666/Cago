// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package table_test

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
	"text/tabwriter"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/cli/table"
)

func render(rows ...[]string) string {
	var b bytes.Buffer
	t := table.New(&b)
	for _, r := range rows {
		t.Row(r...)
	}
	if err := t.Flush(); err != nil {
		panic(err)
	}
	return b.String()
}

// tabwriterOutput is what the CLI printed before: text/tabwriter with a
// padding of 2, each row's cells joined by tabs.
func tabwriterOutput(rows ...[]string) string {
	var b bytes.Buffer
	w := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	for _, r := range rows {
		fmt.Fprintf(w, "%s\n", strings.Join(r, "\t"))
	}
	if err := w.Flush(); err != nil {
		panic(err)
	}
	return b.String()
}

func TestASCII_LikeTabwriter(t *testing.T) {
	t.Parallel()
	cases := map[string][][]string{
		"aligned": {
			{"NAME", "DESCRIPTION", "SECRETS", "MOUNTS"},
			{"home", "-", "-", "0"},
			{"work", "Company account", "GH_TOKEN", "0"},
		},
		"empty cells":           {{"", "b", ""}, {"aaa", "", "c"}},
		"one column":            {{"NAME"}, {"work"}},
		"no rows":               {},
		"trailing spaces":       {{"a ", "b "}, {"c", "d"}},
		"ragged":                {{"a", "b", "c"}, {"long"}, {"x", "yy", "z"}, {"xxx", "y"}},
		"last column is ragged": {{"a", "bbbbbbbb"}, {"aaaa", "b"}},
	}
	for name, rows := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, render(rows...), tabwriterOutput(rows...))
		})
	}
}

func TestASCII_LikeTabwriter_Random(t *testing.T) {
	t.Parallel()
	r := rand.New(rand.NewPCG(52, 52))
	for range 2000 {
		rows := make([][]string, r.IntN(6))
		for i := range rows {
			rows[i] = make([]string, 1+r.IntN(5))
			for j := range rows[i] {
				rows[i][j] = strings.Repeat(string(rune('a'+r.IntN(3))), r.IntN(7))
			}
		}
		assert.Equal(t, render(rows...), tabwriterOutput(rows...), "%q", rows)
	}
}

func TestChinese_AlignsByDisplayWidth(t *testing.T) {
	t.Parallel()
	got := render(
		[]string{"名称", "说明", "机密", "挂载"},
		[]string{"home", "-", "-", "0"},
		[]string{"work", "公司账号 Company", "GH_TOKEN", "0"},
	)
	assert.Equal(t, got, ""+
		"名称  说明              机密      挂载\n"+
		"home  -                 -         0\n"+
		"work  公司账号 Company  GH_TOKEN  0\n")
}

// char spells a character the source should not hold as is: an invisible
// or combining one.
func char(code rune) string { return string(code) }

func TestWidthRules(t *testing.T) {
	t.Parallel()
	// Each first cell below is as wide as "xx" on a terminal, so "|" lines up.
	cases := map[string]string{
		"wide":                  "汉",
		"fullwidth punctuation": "，",
		"emoji":                 "😀",
		"ambiguous is narrow":   "·…",
		"ambiguous degree":      "°—",
		"combining mark":        "e" + char(0x0301) + "x",
	}
	for name, cell := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, render([]string{cell, "|"}, []string{"xx", "|"}), cell+"  |\nxx  |\n")
		})
	}
}

func TestControlCharactersShowAsSpaces(t *testing.T) {
	t.Parallel()
	got := render(
		[]string{"a\tb", "c"},
		[]string{"line\nbreak", "d" + char(0x2028) + "e"},
		[]string{"zero" + char(0x200b) + "width", char(0x202e) + "left"},
	)
	assert.Equal(t, got, ""+
		"a b         c\n"+
		"line break  d e\n"+
		"zero width   left\n")
}
