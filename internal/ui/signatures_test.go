// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"gotest.tools/v3/assert"
	is "gotest.tools/v3/assert/cmp"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/ui"
)

// services are the services cmd/cago-ui registers with Wails: every type of
// the package whose name ends in Service.
var services = []any{
	&ui.AppService{},
	&ui.HostCheckService{},
	&ui.IdentityService{},
	&ui.MachineService{},
	&ui.SettingsService{},
	&ui.SnapshotService{},
	&ui.TemplateService{},
	&ui.ToolService{},
	&ui.UIPrefsService{},
}

// TestServicesListed checks that services lists every service, so that the
// checks below see each of them.
func TestServicesListed(t *testing.T) {
	t.Parallel()
	fset := token.NewFileSet()
	entries, err := os.ReadDir(".")
	assert.NilError(t, err)
	var declared []string
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, e.Name(), nil, parser.SkipObjectResolution)
		assert.NilError(t, err)
		for _, d := range f.Decls {
			g, ok := d.(*ast.GenDecl)
			if !ok || g.Tok != token.TYPE {
				continue
			}
			for _, s := range g.Specs {
				if name := s.(*ast.TypeSpec).Name.Name; ast.IsExported(name) && strings.HasSuffix(name, "Service") {
					declared = append(declared, name)
				}
			}
		}
	}
	var listed []string
	for _, s := range services {
		listed = append(listed, reflect.TypeOf(s).Elem().Name())
	}
	slices.Sort(declared)
	slices.Sort(listed)
	assert.DeepEqual(t, listed, declared)
}

// TestNoAPITypes checks that the services' exported methods take and return
// no type of cagod's API, nor of protobuf or gRPC, however deeply nested: the
// frontend gets the shapes internal/ui defines (docs/ARCHITECTURE.md §10).
func TestNoAPITypes(t *testing.T) {
	t.Parallel()
	for _, s := range services {
		typ := reflect.TypeOf(s)
		for m := range typ.Methods() {
			// The receiver, the first parameter, is the service itself.
			for _, p := range slices.Concat(slices.Collect(m.Type.Ins())[1:], slices.Collect(m.Type.Outs())) {
				assert.Assert(t, is.Len(apiTypes(p, map[reflect.Type]bool{}), 0), "%s.%s", typ.Elem().Name(), m.Name)
			}
		}
	}
}

var forbiddenPackages = []string{
	"github.com/kakala666/cago/api/",
	"google.golang.org/protobuf/",
	"google.golang.org/grpc",
	"google.golang.org/genproto/",
}

// apiTypes returns the API types in typ, however deeply nested.
func apiTypes(typ reflect.Type, seen map[reflect.Type]bool) []string {
	if seen[typ] {
		return nil
	}
	seen[typ] = true
	var found []string
	for _, p := range forbiddenPackages {
		if strings.HasPrefix(typ.PkgPath(), p) {
			found = append(found, typ.PkgPath()+"."+typ.Name())
		}
	}
	switch typ.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Array, reflect.Chan:
		found = append(found, apiTypes(typ.Elem(), seen)...)
	case reflect.Map:
		found = append(found, apiTypes(typ.Key(), seen)...)
		found = append(found, apiTypes(typ.Elem(), seen)...)
	case reflect.Struct:
		for f := range typ.Fields() {
			found = append(found, apiTypes(f.Type, seen)...)
		}
	}
	return found
}

// TestAPITypes_Nested makes sure the check above finds a nested API type.
func TestAPITypes_Nested(t *testing.T) {
	t.Parallel()
	type leaky struct {
		Rows []struct {
			Status map[string]*cagov1.MachineStatus
		}
	}
	assert.DeepEqual(t, apiTypes(reflect.TypeFor[leaky](), map[reflect.Type]bool{}),
		[]string{"github.com/kakala666/cago/api/gen/cago/v1.MachineStatus"})
}
