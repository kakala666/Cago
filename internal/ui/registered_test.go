// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strings"
	"testing"

	"gotest.tools/v3/assert"
)

// TestEventsRegistered checks that cmd/cago-ui registers every event of the
// package with Wails, which alone gives the frontend its type; it reads the
// source, so that this package's tests need no Wails.
func TestEventsRegistered(t *testing.T) {
	t.Parallel()
	fset := token.NewFileSet()

	// Every type of the package with an EventName method.
	var declared []string
	entries, err := os.ReadDir(".")
	assert.NilError(t, err)
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, e.Name(), nil, parser.SkipObjectResolution)
		assert.NilError(t, err)
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || fn.Name.Name != "EventName" {
				continue
			}
			if id, ok := fn.Recv.List[0].Type.(*ast.Ident); ok {
				declared = append(declared, id.Name)
			}
		}
	}

	// Every application.RegisterEvent[ui.T](...) in cmd/cago-ui.
	var registered []string
	f, err := parser.ParseFile(fset, "../../cmd/cago-ui/events.go", nil, parser.SkipObjectResolution)
	assert.NilError(t, err)
	ast.Inspect(f, func(n ast.Node) bool {
		idx, ok := n.(*ast.IndexExpr)
		if !ok {
			return true
		}
		if fun, ok := idx.X.(*ast.SelectorExpr); ok && fun.Sel.Name == "RegisterEvent" {
			if arg, ok := idx.Index.(*ast.SelectorExpr); ok {
				registered = append(registered, arg.Sel.Name)
			}
		}
		return true
	})

	slices.Sort(declared)
	slices.Sort(registered)
	assert.Assert(t, len(declared) > 0)
	assert.DeepEqual(t, registered, declared)
}
