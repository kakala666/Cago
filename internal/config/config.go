// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Package config reads and writes Cago's YAML configuration files
// (machine.yaml, identity.yaml) and converts them to and from domain values.
package config

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/goccy/go-yaml"
	"github.com/goccy/go-yaml/ast"
	"github.com/goccy/go-yaml/parser"

	"github.com/kakala666/cago/internal/domain"
)

// APIVersion is the only configuration format version this build reads and writes.
const APIVersion = "cago/v1"

// HeaderError reports a file with a missing or unsupported apiVersion or the wrong kind.
type HeaderError struct {
	APIVersion string
	Kind       string
	WantKind   string
}

func (e *HeaderError) Error() string {
	if e.APIVersion != APIVersion {
		return fmt.Sprintf("unsupported apiVersion %q (want %q)", e.APIVersion, APIVersion)
	}
	return fmt.Sprintf("unexpected kind %q (want %q)", e.Kind, e.WantKind)
}

// FieldError reports an invalid value, naming the field it came from
// (e.g. "egress.proxy" or "mounts[0].host"). Err is usually a domain error.
type FieldError struct {
	Field string
	Err   error
}

func (e *FieldError) Error() string { return e.Field + ": " + e.Err.Error() }

func (e *FieldError) Unwrap() error { return e.Err }

func fieldErr(field string, err error) error {
	return &FieldError{Field: field, Err: err}
}

type header struct {
	APIVersion string `yaml:"apiVersion"`
	Kind       string `yaml:"kind"`
}

// decode checks the header, then decodes data strictly into v.
func decode(data []byte, wantKind string, v any) error {
	var h header
	if err := yaml.Unmarshal(data, &h); err != nil {
		return syntaxErr(err)
	}
	if h.APIVersion != APIVersion || h.Kind != wantKind {
		return &HeaderError{APIVersion: h.APIVersion, Kind: h.Kind, WantKind: wantKind}
	}
	if err := yaml.UnmarshalWithOptions(data, v, yaml.DisallowUnknownField()); err != nil {
		return syntaxErr(err)
	}
	return nil
}

// ErrSyntax marks YAML syntax and structure errors.
var ErrSyntax = errors.New("invalid configuration file")

// SyntaxError is a YAML syntax or structure error. It is ErrSyntax.
type SyntaxError struct {
	// Line is where it is, from 1; 0 if not known.
	Line int
	msg  string
}

func (e *SyntaxError) Error() string { return ErrSyntax.Error() + ": " + e.msg }

func (e *SyntaxError) Unwrap() error { return ErrSyntax }

// syntaxErr formats a YAML error with its line and column but without the
// annotated source excerpt, which could print a secret from a nearby line.
func syntaxErr(err error) error {
	e := &SyntaxError{msg: yaml.FormatError(err, false, false)}
	if ye, ok := errors.AsType[yaml.Error](err); ok && ye.GetToken() != nil {
		e.Line = ye.GetToken().Position.Line
	}
	return e
}

// FieldOf returns the path of the field err is about (e.g. "resources.disk"),
// "" if it names none.
//
// An error from combining a Machine with its Identity names the field of
// the Machine's configuration; one about the Identity's configuration alone
// names the field there, but none when it is about a Machine (when the
// error names the Identity).
func FieldOf(err error) string {
	if fe, ok := errors.AsType[*FieldError](err); ok {
		return fe.Field
	}
	if e, ok := errors.AsType[*domain.SelectedToolError](err); ok {
		return fmt.Sprintf("tools[%d]", e.Index)
	}
	if e, ok := errors.AsType[*domain.ToolDuplicateError](err); ok {
		return fmt.Sprintf("tools[%d]", e.Index)
	}
	if e, ok := errors.AsType[*domain.PortForwardConflictError](err); ok {
		return fmt.Sprintf("portForwards[%d]", e.Index)
	}
	if e, ok := errors.AsType[*domain.MountConflictError](err); ok {
		return entryField("mounts", e.At, e.Identity)
	}
	if e, ok := errors.AsType[*domain.SyncMountError](err); ok {
		return entryField("mounts", e.At, e.Identity)
	}
	if e, ok := errors.AsType[*domain.EnvConflictError](err); ok {
		return entryField("secrets", e.At, "")
	}
	if e, ok := errors.AsType[*domain.ControlCharError](err); ok {
		return e.Field
	}
	if re, ok := errors.AsType[*domain.ResourcesError](err); ok && re.Resource != "" {
		return "resources." + re.Resource
	}
	if _, ok := errors.AsType[*domain.UnknownIdentityError](err); ok {
		return "identity"
	}
	return ""
}

// entryField is the path of at in list ("mounts[1]"): if it is the
// Machine's, or the Identity's checked on its own (identity is "" then).
func entryField(list string, at domain.Entry, identity string) string {
	if !at.Known() || at.Owner == domain.OwnedByIdentity && identity != "" {
		return ""
	}
	return fmt.Sprintf("%s[%d]", list, at.Index)
}

// FieldLine returns the line, from 1, where the field at path (e.g.
// "mounts[1].host") is written in the YAML document data. A field not
// written is looked for as its parent, and so on; 0 if none is, or data is
// not YAML.
func FieldLine(data []byte, path string) int {
	file, err := parser.ParseBytes(data, 0)
	if err != nil || len(file.Docs) == 0 {
		return 0
	}
	node, line := file.Docs[0].Body, 0
	for _, step := range pathSteps(path) {
		next, at := child(node, step)
		if next == nil {
			break
		}
		node, line = next, at
	}
	return line
}

// pathSteps splits "mounts[1].host" into "mounts", "[1]", "host".
func pathSteps(path string) []string {
	var steps []string
	for part := range strings.SplitSeq(path, ".") {
		key, rest, _ := strings.Cut(part, "[")
		if key != "" {
			steps = append(steps, key)
		}
		for rest != "" {
			var index string
			index, rest, _ = strings.Cut(rest, "]")
			steps = append(steps, "["+index+"]")
			rest = strings.TrimPrefix(rest, "[")
		}
	}
	return steps
}

// child returns the value of node at step, a key or "[i]", and the line
// where it is written: its key's, or its entry's. nil if there is none.
func child(node ast.Node, step string) (value ast.Node, line int) {
	if index, ok := strings.CutPrefix(step, "["); ok {
		seq, isSeq := node.(*ast.SequenceNode)
		i, err := strconv.Atoi(strings.TrimSuffix(index, "]"))
		if !isSeq || err != nil || i < 0 || i >= len(seq.Values) {
			return nil, 0
		}
		return seq.Values[i], seq.Values[i].GetToken().Position.Line
	}
	var pairs []*ast.MappingValueNode
	switch n := node.(type) {
	case *ast.MappingNode:
		pairs = n.Values
	case *ast.MappingValueNode:
		pairs = []*ast.MappingValueNode{n}
	}
	for _, kv := range pairs {
		if kv.Key.GetToken().Value == step {
			return kv.Value, kv.Key.GetToken().Position.Line
		}
	}
	return nil, 0
}
