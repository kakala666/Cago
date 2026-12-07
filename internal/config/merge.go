// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"errors"
	"reflect"
	"slices"
	"strings"

	"github.com/goccy/go-yaml"
	"github.com/goccy/go-yaml/ast"
	"github.com/goccy/go-yaml/lexer"
	"github.com/goccy/go-yaml/parser"
	"github.com/goccy/go-yaml/token"
)

// merge applies to the YAML document text the change from the document
// from to the document to, keeping the rest of text as written: its
// comments, the order of its keys, its quotes and the fields it leaves out.
//
// from is what text says, written as this package writes it; to is the same
// document changed. Only the keys whose value changes are touched: a key
// whose value changes has it replaced, a key no longer in to is deleted
// (with the comment lines just above it), a key not written in text is
// added at the end of its mapping. A key that text leaves out but from
// writes (a default) is only written when its value changes, and then only
// what changes in it. Sequences correspond by position: an entry that
// changes is replaced whole, entries are added at the end or removed from
// it. Without a change, text is returned as is.
func merge(text, from, to []byte) ([]byte, error) {
	before, err := view(from)
	if err != nil {
		return nil, err
	}
	after, err := view(to)
	if err != nil {
		return nil, err
	}
	if reflect.DeepEqual(before, after) {
		return text, nil
	}
	e, err := newEditor(text)
	if err != nil {
		return nil, err
	}
	b, bok := before.(yaml.MapSlice)
	a, aok := after.(yaml.MapSlice)
	pairs := pairsOf(e.body)
	if !bok || !aok || len(pairs) == 0 {
		return nil, errors.New("a configuration document is a mapping")
	}
	end := 0
	for _, kv := range pairs {
		end = max(end, e.entryEnd(kv))
	}
	e.mapping(pairs, b, a, end, keyIndent(pairs[0]))
	return e.apply()
}

// view decodes a document written by this package, its mappings in order.
func view(data []byte) (any, error) {
	var v any
	if err := yaml.UnmarshalWithOptions(data, &v, yaml.UseOrderedMap()); err != nil {
		return nil, syntaxErr(err)
	}
	return v, nil
}

// normalize ends every line of text with "\n", the last one included.
func normalize(text []byte) []byte {
	s := strings.ReplaceAll(string(text), "\r\n", "\n")
	if s != "" && !strings.HasSuffix(s, "\n") {
		s += "\n"
	}
	return []byte(s)
}

// editor collects changes to a document's text, line by line.
type editor struct {
	text  string
	lines []string // without their "\n"
	start []int    // the byte offset of each line
	// comment is the byte offset, in its line, of a comment written after
	// a value, by line (from 1).
	comment map[int]int
	body    ast.Node
	edits   []textEdit
}

// textEdit replaces text[from:to].
type textEdit struct {
	from, to int
	text     string
}

func newEditor(text []byte) (*editor, error) {
	s := string(normalize(text))
	file, err := parser.ParseBytes([]byte(s), parser.ParseComments)
	if err != nil {
		return nil, syntaxErr(err)
	}
	if len(file.Docs) != 1 {
		return nil, errors.New("a configuration file is one YAML document")
	}
	e := &editor{text: s, comment: map[int]int{}, body: file.Docs[0].Body}
	e.lines = strings.Split(strings.TrimSuffix(s, "\n"), "\n")
	offset := 0
	for _, l := range e.lines {
		e.start = append(e.start, offset)
		offset += len(l) + 1
	}
	for _, tk := range lexer.Tokenize(s) {
		if tk.Type != token.CommentType || tk.Position.Line < 1 || tk.Position.Line > len(e.lines) {
			continue
		}
		line := tk.Position.Line
		if _, seen := e.comment[line]; !seen {
			e.comment[line] = byteColumn(e.lines[line-1], tk.Position.Column)
		}
	}
	return e, nil
}

// byteColumn is the byte offset in line of column, counted in runes from 1
// as the YAML lexer counts.
func byteColumn(line string, column int) int {
	n := 1
	for i := range line {
		if n == column {
			return i
		}
		n++
	}
	return len(line)
}

func (e *editor) apply() ([]byte, error) {
	slices.SortStableFunc(e.edits, func(x, y textEdit) int { return x.from - y.from })
	var b strings.Builder
	at := 0
	for _, ed := range e.edits {
		if ed.from < at {
			return nil, errors.New("overlapping changes to a configuration file")
		}
		b.WriteString(e.text[at:ed.from])
		b.WriteString(ed.text)
		at = ed.to
	}
	b.WriteString(e.text[at:])
	return []byte(b.String()), nil
}

// lineEnd is the offset just past line's "\n".
func (e *editor) lineEnd(line int) int {
	return e.start[line-1] + len(e.lines[line-1]) + 1
}

func (e *editor) replaceLines(first, last int, text string) {
	e.edits = append(e.edits, textEdit{from: e.start[first-1], to: e.lineEnd(last), text: text})
}

func (e *editor) insertAfter(line int, text string) {
	at := e.lineEnd(line)
	e.edits = append(e.edits, textEdit{from: at, to: at, text: text})
}

func indentOf(line string) int { return len(line) - len(strings.TrimLeft(line, " ")) }

func isBlank(line string) bool { return strings.TrimSpace(line) == "" }

func isComment(line string) bool { return strings.HasPrefix(strings.TrimSpace(line), "#") }

// extent is the last line of what starts at line first at indent: the lines
// after it indented more, and the comments among them. With dash, lines
// starting a sequence entry at indent are in it too (a sequence written
// at the indent of its key).
func (e *editor) extent(first, indent int, dash bool) int {
	last := first
	for i := first + 1; i <= len(e.lines); i++ {
		l := e.lines[i-1]
		switch {
		case isBlank(l):
			continue
		case isComment(l):
			if indentOf(l) > indent {
				last = i
			}
			continue
		case indentOf(l) > indent || dash && indentOf(l) == indent && strings.HasPrefix(l[indent:], "-"):
			last = i
		default:
			return last
		}
	}
	return last
}

// headComments is the first of the comment lines at indent just above line.
func (e *editor) headComments(line, indent int) int {
	for line > 1 && isComment(e.lines[line-2]) && indentOf(e.lines[line-2]) == indent {
		line--
	}
	return line
}

func keyLine(kv *ast.MappingValueNode) int { return kv.Key.GetToken().Position.Line }

func keyIndent(kv *ast.MappingValueNode) int { return kv.Key.GetToken().Position.Column - 1 }

func (e *editor) entryEnd(kv *ast.MappingValueNode) int {
	return e.extent(keyLine(kv), keyIndent(kv), true)
}

// pairsOf is the entries of a mapping written in block style, nil for any
// other node.
func pairsOf(node ast.Node) []*ast.MappingValueNode {
	switch n := node.(type) {
	case *ast.MappingNode:
		if !n.IsFlowStyle {
			return n.Values
		}
	case *ast.MappingValueNode:
		if !n.IsFlowStyle {
			return []*ast.MappingValueNode{n}
		}
	}
	return nil
}

func isFlow(node ast.Node) bool {
	switch n := node.(type) {
	case *ast.MappingNode:
		return n.IsFlowStyle
	case *ast.MappingValueNode:
		return n.IsFlowStyle
	case *ast.SequenceNode:
		return n.IsFlowStyle
	}
	return false
}

func get(m yaml.MapSlice, key any) (any, bool) {
	for _, item := range m {
		if item.Key == key {
			return item.Value, true
		}
	}
	return nil, false
}

func find(pairs []*ast.MappingValueNode, key any) *ast.MappingValueNode {
	k, ok := key.(string)
	if !ok {
		return nil
	}
	for _, kv := range pairs {
		if kv.Key.GetToken().Value == k {
			return kv
		}
	}
	return nil
}

// mapping changes the entries pairs, from b to a. New keys are added after
// line end, at indent.
func (e *editor) mapping(pairs []*ast.MappingValueNode, b, a yaml.MapSlice, end, indent int) {
	var added strings.Builder
	for _, item := range a {
		was, ok := get(b, item.Key)
		if ok && reflect.DeepEqual(was, item.Value) {
			continue
		}
		kv := find(pairs, item.Key)
		if kv == nil {
			added.WriteString(render(item.Key, sparse(was, item.Value), indent))
			continue
		}
		e.entry(kv, was, item.Value)
	}
	for _, item := range b {
		if _, kept := get(a, item.Key); kept {
			continue
		}
		if kv := find(pairs, item.Key); kv != nil {
			first := e.headComments(keyLine(kv), keyIndent(kv))
			e.replaceLines(first, e.entryEnd(kv), "")
		}
	}
	// Last, so that what is added to a nested mapping ending at the same
	// line comes before.
	if added.Len() > 0 {
		e.insertAfter(end, added.String())
	}
}

// entry changes the value of kv, written in the text, from b (nil if from
// left it out) to a.
func (e *editor) entry(kv *ast.MappingValueNode, b, a any) {
	line, indent, end := keyLine(kv), keyIndent(kv), e.entryEnd(kv)
	bm, bIsMap := b.(yaml.MapSlice)
	am, aIsMap := a.(yaml.MapSlice)
	if pairs := pairsOf(kv.Value); bIsMap && aIsMap && len(pairs) > 0 {
		e.mapping(pairs, bm, am, end, keyIndent(pairs[0]))
		return
	}
	bs, bIsSeq := b.([]any)
	as, aIsSeq := a.([]any)
	if seq, ok := kv.Value.(*ast.SequenceNode); ok && !seq.IsFlowStyle && bIsSeq && aIsSeq &&
		len(seq.Entries) == len(bs) && len(bs) > 0 {
		e.sequence(seq, bs, as)
		return
	}
	value, flow := a, false
	if isFlow(kv.Value) && line == end {
		if was, err := view([]byte(e.valueText(kv))); err == nil {
			value, flow = patch(was, b, a), true
		}
	}
	if line == end && (flow || !isCollection(value)) {
		if text, ok := renderInline(value, flow); ok {
			e.replaceValue(kv, text)
			return
		}
	}
	// "x: ...", at indent: the key as written, then the rest.
	rest := render("x", value, indent)[indent+1:]
	e.replaceLines(line, end, rawKey(e.lines[line-1], kv)+rest)
}

func isCollection(v any) bool {
	switch v.(type) {
	case yaml.MapSlice, []any:
		return true
	}
	return false
}

// valueRange is where kv's value is written on its key's line: after the
// ":", before a comment.
func (e *editor) valueRange(kv *ast.MappingValueNode) (from, to int) {
	line := keyLine(kv)
	l := e.lines[line-1]
	from = byteColumn(l, kv.Start.Position.Column) + 1
	to = len(l)
	if c, ok := e.comment[line]; ok && c >= from {
		to = c
	}
	return from, to
}

func (e *editor) valueText(kv *ast.MappingValueNode) string {
	from, to := e.valueRange(kv)
	return e.lines[keyLine(kv)-1][from:to]
}

// replaceValue writes text as kv's value on its key's line, keeping the
// spaces around it and a comment after it.
func (e *editor) replaceValue(kv *ast.MappingValueNode, text string) {
	from, to := e.valueRange(kv)
	l := e.lines[keyLine(kv)-1]
	region := l[from:to]
	lead := region[:len(region)-len(strings.TrimLeft(region, " \t"))]
	trail := region[len(strings.TrimRight(region, " \t")):]
	if lead == "" {
		lead = " "
	}
	if trail == "" && to < len(l) {
		trail = " "
	}
	if len(strings.TrimSpace(region)) == 0 && to == len(l) {
		trail = ""
	}
	base := e.start[keyLine(kv)-1]
	e.edits = append(e.edits, textEdit{from: base + from, to: base + to, text: lead + text + trail})
}

// rawKey is the key of kv as written on its line, with the indent before it.
func rawKey(line string, kv *ast.MappingValueNode) string {
	return line[:byteColumn(line, kv.Start.Position.Column)]
}

// sequence changes the block sequence seq, written in the text, from b to
// a: by position, each entry that changes replaced whole.
func (e *editor) sequence(seq *ast.SequenceNode, b, a []any) {
	indent := seq.Entries[0].Start.Position.Column - 1
	first := func(i int) int { return seq.Entries[i].Start.Position.Line }
	last := func(i int) int { return e.extent(first(i), indent, false) }
	for i := range min(len(a), len(b)) {
		if !reflect.DeepEqual(a[i], b[i]) {
			e.replaceLines(first(i), last(i), renderEntry(a[i], indent))
		}
	}
	for i := len(a); i < len(b); i++ {
		e.replaceLines(e.headComments(first(i), indent), last(i), "")
	}
	if len(a) > len(b) {
		var added strings.Builder
		for _, v := range a[len(b):] {
			added.WriteString(renderEntry(v, indent))
		}
		e.insertAfter(last(len(b)-1), added.String())
	}
}

// sparse is what a sets that b does not: for mappings, only the keys whose
// value changes, so that defaults stay unwritten.
func sparse(b, a any) any {
	bm, bIsMap := b.(yaml.MapSlice)
	am, aIsMap := a.(yaml.MapSlice)
	if !bIsMap || !aIsMap {
		return a
	}
	var out yaml.MapSlice
	for _, item := range am {
		was, ok := get(bm, item.Key)
		if ok && reflect.DeepEqual(was, item.Value) {
			continue
		}
		out = append(out, yaml.MapItem{Key: item.Key, Value: sparse(was, item.Value)})
	}
	return out
}

// patch is merge for decoded values: was, as written, changed from b to a.
func patch(was, b, a any) any {
	if reflect.DeepEqual(b, a) {
		return was
	}
	wm, wIsMap := was.(yaml.MapSlice)
	bm, bIsMap := b.(yaml.MapSlice)
	am, aIsMap := a.(yaml.MapSlice)
	if wIsMap && bIsMap && aIsMap {
		var out yaml.MapSlice
		for _, item := range wm {
			now, kept := get(am, item.Key)
			before, known := get(bm, item.Key)
			switch {
			case !kept && known:
				continue
			case kept:
				item.Value = patch(item.Value, before, now)
			}
			out = append(out, item)
		}
		for _, item := range am {
			if _, written := get(wm, item.Key); !written {
				before, _ := get(bm, item.Key)
				if !reflect.DeepEqual(before, item.Value) {
					out = append(out, yaml.MapItem{Key: item.Key, Value: sparse(before, item.Value)})
				}
			}
		}
		return out
	}
	ws, wIsSeq := was.([]any)
	bs, bIsSeq := b.([]any)
	as, aIsSeq := a.([]any)
	if wIsSeq && bIsSeq && aIsSeq && len(ws) == len(bs) {
		out := slices.Clone(ws[:min(len(ws), len(as))])
		for i := range out {
			if !reflect.DeepEqual(bs[i], as[i]) {
				out[i] = as[i]
			}
		}
		return append(out, as[min(len(ws), len(as)):]...)
	}
	return a
}

// render writes the mapping entry key: value at indent, as this package
// writes files.
func render(key, value any, indent int) string {
	out, err := encode(yaml.MapSlice{{Key: key, Value: value}})
	if err != nil {
		panic(err) // unreachable: value was decoded from YAML
	}
	return indented(string(out), indent)
}

// renderEntry writes value as a sequence entry at indent.
func renderEntry(value any, indent int) string {
	out := render("x", []any{value}, 0)
	// "x:\n  - ...": the entry, indented by 2.
	_, entry, _ := strings.Cut(out, "\n")
	var b strings.Builder
	for l := range strings.SplitAfterSeq(entry, "\n") {
		if l != "" {
			b.WriteString(strings.Repeat(" ", indent) + strings.TrimPrefix(l, "  "))
		}
	}
	return b.String()
}

// renderInline writes value on one line: flow style for a collection.
// false if it takes more than a line.
func renderInline(value any, flow bool) (string, bool) {
	opts := []yaml.EncodeOption{yaml.Indent(2)}
	if flow {
		opts = append(opts, yaml.Flow(true))
	}
	out, err := yaml.MarshalWithOptions(value, opts...)
	if err != nil {
		return "", false
	}
	s := strings.TrimSuffix(string(out), "\n")
	if strings.Contains(s, "\n") {
		return "", false
	}
	return s, true
}

func indented(s string, indent int) string {
	if indent == 0 {
		return s
	}
	var b strings.Builder
	pad := strings.Repeat(" ", indent)
	for l := range strings.SplitAfterSeq(s, "\n") {
		if l != "" && l != "\n" {
			b.WriteString(pad)
		}
		b.WriteString(l)
	}
	return b.String()
}
