// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"gotest.tools/v3/assert"
	is "gotest.tools/v3/assert/cmp"
)

// globalNames are names TypeScript and the browser already give, which a
// generated binding of the same name would shadow wherever the frontend
// imports it: the JavaScript built-ins, TypeScript's utility types and the
// most common DOM types.
var globalNames = []string{
	// JavaScript.
	"AggregateError", "Array", "ArrayBuffer", "Atomics", "BigInt", "Boolean", "DataView", "Date",
	"Error", "EvalError", "Function", "Generator", "Infinity", "Intl", "Iterator", "JSON", "Map",
	"Math", "NaN", "Number", "Object", "Promise", "Proxy", "RangeError", "ReferenceError", "Reflect",
	"RegExp", "Set", "String", "Symbol", "SyntaxError", "TypeError", "URIError", "WeakMap", "WeakRef",
	"WeakSet",
	// TypeScript.
	"Awaited", "Capitalize", "ConstructorParameters", "Exclude", "Extract", "InstanceType",
	"Lowercase", "NonNullable", "Omit", "Parameters", "Partial", "Pick", "Readonly", "ReadonlyArray",
	"Record", "Required", "ReturnType", "Uncapitalize", "Uppercase",
	// The DOM.
	"AbortController", "Blob", "Comment", "Document", "Element", "Event", "EventTarget", "File",
	"FormData", "Headers", "History", "Image", "Location", "Navigator", "Node", "Notification",
	"Option", "Range", "Request", "Response", "Selection", "Storage", "Text", "URL", "Window",
	"Worker",
}

var exportedName = regexp.MustCompile(`(?m)^export\s+(?:declare\s+)?(?:interface|type|enum|class|const|let|var|function)\s+(\w+)`)

// shadowing returns the names a TypeScript source exports that are global
// names.
func shadowing(src string) []string {
	var found []string
	for _, m := range exportedName.FindAllStringSubmatch(src, -1) {
		if slices.Contains(globalNames, m[1]) {
			found = append(found, m[1])
		}
	}
	return found
}

// TestBindingsShadowNoGlobal checks that no generated binding is named as a
// global, such as Error, Map or Set: importing it would hide the global in
// that module. Rename the Go type instead.
func TestBindingsShadowNoGlobal(t *testing.T) {
	t.Parallel()
	var files int
	err := filepath.WalkDir("../../ui/bindings", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".ts") {
			return err
		}
		files++
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		assert.Check(t, is.Len(shadowing(string(src)), 0), "%s exports a global name", path)
		return nil
	})
	assert.NilError(t, err)
	assert.Assert(t, files > 0)
}

// TestShadowing makes sure the check above finds an exported global name.
func TestShadowing(t *testing.T) {
	t.Parallel()
	src := "export interface Error {\n}\nexport enum Mode {\n}\nexport type Set = string;\n// export interface Map {}\n"
	assert.Assert(t, is.DeepEqual(shadowing(src), []string{"Error", "Set"}))
}
