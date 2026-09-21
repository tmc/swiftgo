package swiftgen

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

// TestMethodBindingSuppliesTypeKinds asserts that every swiftmangle.Func
// literal in methodBinding names TypeKinds.
//
// swiftmangle.Func.TypeKinds is documented as required for a nested nominal:
// the mangler writes a nested type's enclosing declaration as an entity of its
// own, so it needs that enclosing type's kind, and a type spelling does not
// carry one. Omitting the field costs nothing for a top-level receiver and
// refuses every nested one with `type "Foundation.URL" needs a nominal kind`
// -- reporting the ENCLOSING type, which is the tell.
//
// This was a live omission: methodBinding was the only MangleFunc call site on
// the receiver path without it, while its four siblings in this file all
// supplied it. It cost the eight URL.FormatStyle builder methods, measured in
// docs/specs/formatstyle-mangler-typekinds-2026-09-21.md, and it was invisible
// at HEAD because three gates in front of it refuse those rows first. A
// behavioural test cannot reach it until they lift, so the shape of the call
// is what is pinned here.
func TestMethodBindingSuppliesTypeKinds(t *testing.T) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "bind_receiver.go", nil, 0)
	if err != nil {
		t.Fatalf("parsing bind_receiver.go: %v", err)
	}

	fn := namedFuncDecl(file, "methodBinding")
	if fn == nil {
		t.Fatal("no methodBinding in bind_receiver.go: this test is pinned to a function that has been renamed or moved, and it cannot guard what it cannot find")
	}

	literals := 0
	ast.Inspect(fn, func(n ast.Node) bool {
		lit, ok := n.(*ast.CompositeLit)
		if !ok {
			return true
		}
		sel, ok := lit.Type.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if pkg, ok := sel.X.(*ast.Ident); !ok || pkg.Name != "swiftmangle" || sel.Sel.Name != "Func" {
			return true
		}
		literals++
		if !litHasField(lit, "TypeKinds") {
			t.Errorf("swiftmangle.Func literal at %s omits TypeKinds; a nested receiver cannot be mangled without the kind of each enclosing type", fset.Position(lit.Pos()))
		}
		return true
	})

	// Without this the test passes by finding nothing, which is how a
	// renamed field or a refactored call site would read as a green.
	if literals == 0 {
		t.Fatal("no swiftmangle.Func literal found in methodBinding; the call site has moved and this test no longer guards it")
	}
}

// namedFuncDecl returns the declaration of the named function or method, or nil.
func namedFuncDecl(file *ast.File, name string) *ast.FuncDecl {
	for _, d := range file.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Name.Name == name {
			return fn
		}
	}
	return nil
}

// litHasField reports whether the composite literal names the given field.
func litHasField(lit *ast.CompositeLit, name string) bool {
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		if id, ok := kv.Key.(*ast.Ident); ok && id.Name == name {
			return true
		}
	}
	return false
}
