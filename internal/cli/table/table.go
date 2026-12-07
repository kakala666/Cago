// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Package table lays out the CLI's tables in columns by the width text takes
// on a terminal, so that Chinese, two columns wide, lines up.
//
// The layout is text/tabwriter's, as the CLI used it (padding 2, padded with
// spaces): every cell but a row's last is padded to its column's width; a
// column lines up over each run of consecutive rows that have it, and a row
// without it starts a new run. Only the width differs: tabwriter counts
// runes.
package table

import (
	"bytes"
	"io"
	"strings"

	"github.com/mattn/go-runewidth"
)

// padding is the space between two columns.
const padding = 2

// widths counts the cells a string takes, whatever the locale: East Asian
// wide and fullwidth characters and emoji take two, East Asian ambiguous ones
// (·, …, —, °) one, combining and zero-width characters none. go-runewidth's
// default would count ambiguous ones as two under a CJK locale; terminals
// commonly show them as one, and the output should not depend on the
// environment.
var widths = &runewidth.Condition{EastAsianWidth: false, StrictEmojiNeutral: true}

// Table collects rows and writes them aligned on Flush.
type Table struct {
	w    io.Writer
	rows [][]string
}

// New returns a Table writing to w.
func New(w io.Writer) *Table { return &Table{w: w} }

// Row adds a row. Control characters in a cell (a tab, a line break, an
// invisible character) show as spaces, so that a cell stays in its column.
func (t *Table) Row(cells ...string) {
	row := make([]string, len(cells))
	for i, c := range cells {
		row[i] = displayText(c)
	}
	t.rows = append(t.rows, row)
}

// Flush writes the rows added since the last Flush.
func (t *Table) Flush() error {
	rows := t.rows
	t.rows = nil
	// pad[i][j] is how wide row i's cell j is laid out; a row's last cell
	// is not padded and has none.
	pad := make([][]int, len(rows))
	for i, r := range rows {
		pad[i] = make([]int, max(len(r)-1, 0))
	}
	for col := 0; ; col++ {
		found := false
		for i := 0; i < len(rows); {
			if col >= len(pad[i]) {
				i++
				continue
			}
			found = true
			end, w := i, 0
			for ; end < len(rows) && col < len(pad[end]); end++ {
				w = max(w, widths.StringWidth(rows[end][col]))
			}
			for ; i < end; i++ {
				pad[i][col] = w + padding
			}
		}
		if !found {
			break
		}
	}

	var b bytes.Buffer
	for i, r := range rows {
		for j, c := range r {
			b.WriteString(c)
			if j < len(pad[i]) {
				b.WriteString(strings.Repeat(" ", pad[i][j]-widths.StringWidth(c)))
			}
		}
		b.WriteByte('\n')
	}
	_, err := t.w.Write(b.Bytes())
	return err
}

// displayText is s with each control character replaced by a space: C0, DEL,
// C1, the line and paragraph separators, zero-width characters and
// bidirectional controls, the characters Cago refuses in descriptions and
// display names. Texts saved before, or outside Cago, may still hold them.
func displayText(s string) string {
	if !strings.ContainsFunc(s, isControlChar) {
		return s
	}
	return strings.Map(func(r rune) rune {
		if isControlChar(r) {
			return ' '
		}
		return r
	}, s)
}

func isControlChar(r rune) bool {
	switch {
	case r < 0x20, r == 0x7f, r >= 0x80 && r <= 0x9f: // C0, DEL, C1
		return true
	case r == 0x2028, r == 0x2029: // line and paragraph separators
		return true
	case r >= 0x200b && r <= 0x200f, r == 0x2060, r == 0xfeff: // zero-width; LRM, RLM
		return true
	case r >= 0x202a && r <= 0x202e, r >= 0x2066 && r <= 0x2069, r == 0x061c: // bidirectional controls
		return true
	}
	return false
}
