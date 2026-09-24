package swiftgen

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

// TestReceiverPathSuppliesTypeKinds asserts that every swiftmangle.Func
// literal on the receiver-binding path names TypeKinds.
//
// swiftmangle.Func.TypeKinds is documented as required for a nested nominal:
// the mangler writes a nested type's enclosing declaration as an entity of its
// own, so it needs that enclosing type's kind, and a type spelling does not
// carry one. Omitting the field costs nothing for a top-level receiver and
// refuses every nested one with `type "Foundation.URL" needs a nominal kind`
// -- reporting the ENCLOSING type, which is the tell.
//
// This was a live omission: methodBinding was the only MangleFunc call site on
// the receiver path without it, while its four siblings in bind_receiver.go
// all supplied it. It cost the eight URL.FormatStyle builder methods, measured
// in docs/specs/formatstyle-mangler-typekinds-2026-09-21.md, and it was
// invisible at HEAD because three gates in front of it refuse those rows
// first. A behavioural test cannot reach it until they lift, so the shape of
// the call is what is pinned here.
//
// methodBinding's body is now methodBindingWhy, which reports the check that
// refused a method instead of false; methodBinding is a one-line wrapper and
// holds no literal, so the body is what is pinned.
//
// The population is not "the functions that looked similar". methodBindingWhy
// dispatches to hashIntoMethodBinding (bind_receiver.go:954) and
// asyncMethodBinding (bind_receiver.go:1010) and returns what they answer, handing
// each the SAME typeName and the same *receiverGroup. They are not siblings of
// the fixed call; they are two early exits out of it, taken before the literal
// that was fixed is reached. So whatever nested receiver methodBinding can
// see, those two see as well -- which is a derivation, not a resemblance, and
// is why exactly these three are listed.
//
// Two other MangleFunc call sites in this package still omit TypeKinds and are
// deliberately NOT listed: bind.go:516 passes no Nominal at all (a top-level
// existential producer, so the enclosing-kind half of manglingTypeKinds would
// be a no-op by construction), and objcselector.go:142 mangles an
// Objective-C class, which is never nested. Their remaining exposure is the
// other half of the helper -- kinds for PARAMETER and RESULT spellings -- a
// different mechanism that no run here has shown to lose a row. Listing them
// without that measurement would be an aggregate that proves nothing per
// entry.
func TestReceiverPathSuppliesTypeKinds(t *testing.T) {
	sites := []struct{ file, fn string }{
		{"bind_receiver.go", "methodBindingWhy"},
		{"hasher.go", "hashIntoMethodBinding"},
		{"asyncmember.go", "asyncMethodBinding"},
	}
	for _, site := range sites {
		t.Run(site.fn, func(t *testing.T) {
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, site.file, nil, 0)
			if err != nil {
				t.Fatalf("parsing %s: %v", site.file, err)
			}

			fn := namedFuncDecl(file, site.fn)
			if fn == nil {
				t.Fatalf("no %s in %s: this test is pinned to a function that has been renamed or moved, and it cannot guard what it cannot find", site.fn, site.file)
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

			// Without this the subtest passes by finding nothing,
			// which is how a renamed field or a refactored call
			// site would read as a green.
			if literals == 0 {
				t.Fatalf("no swiftmangle.Func literal found in %s; the call site has moved and this test no longer guards it", site.fn)
			}
		})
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
