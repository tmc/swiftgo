package swiftgen

import (
	"bytes"
	"go/ast"
	"go/token"
	"testing"
)

// TestOwnedStringReleasedBeforeCall pins the release a constructor owes on
// the String it builds for an argument. FromUTF8 answers the String at +1.
// A consumed parameter passes that +1 to the callee, but only once the call
// is made: a failure before it -- metadata, the result buffer, or Execute
// refusing before it calls -- still holds the String and must release it. A
// success or a throw must not, because the callee took it
// (TestOwnedArgumentConsumedOnThrow). A borrowed parameter is released on
// every exit.
//
// So a consumed String's deferred release is guarded by a flag, and the flag
// is set after the Execute error check (TestConsumedMarkedBeforeThrowCheck
// pins where). An unguarded release frees storage the value owns; no release
// leaks the String on every exit before the call.
func TestOwnedStringReleasedBeforeCall(t *testing.T) {
	for _, test := range []struct {
		name     string
		param    string
		borrowed bool
		isClass  bool
		throws   bool
		failable bool
	}{
		{name: "struct/string", param: "string"},
		{name: "struct/string/throws", param: "string", throws: true},
		{name: "struct/string/failable", param: "string", failable: true},
		{name: "class/string", param: "string", isClass: true},
		{name: "struct/optional", param: "OptionalString"},
		{name: "class/optional/throws", param: "OptionalString", isClass: true, throws: true},
		{name: "struct/string/borrowed", param: "string", borrowed: true},
		{name: "struct/optional/borrowed", param: "OptionalString", borrowed: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			receiver := ReceiverBinding{
				GoName:   "Style",
				TypeName: "Style",
				IsClass:  test.isClass,
				Initializers: []InitializerBinding{{
					GoName:         "NewStyle",
					PlanName:       "StyleInit",
					Params:         []string{"int", test.param},
					CallerDestroys: []bool{true, test.borrowed},
					Throws:         test.throws,
					Failable:       test.failable,
				}},
			}
			var b bytes.Buffer
			(&Generator{Module: "M"}).emitReceiver(&b, "m", receiver)
			body := constructorBody(t, b.String(), "NewStyle")

			var releases []*ast.DeferStmt
			for _, stmt := range body {
				if d, ok := stmt.(*ast.DeferStmt); ok && releasesString(d, "swiftString1") {
					releases = append(releases, d)
				}
			}
			if len(releases) != 1 {
				t.Fatalf("NewStyle defers %d releases of swiftString1, want 1:\n%s", len(releases), b.String())
			}
			guard := releaseGuard(releases[0])
			if test.borrowed {
				if guard != "" {
					t.Errorf("borrowed swiftString1 is released only if !%s; the caller owns it on every exit", guard)
				}
				return
			}
			if guard != "consumed1" {
				t.Errorf("consumed swiftString1 is released unconditionally (guard %q): the success path frees storage the value owns", guard)
			}
		})
	}
}

// releasesString reports whether d defers a call to v.Release.
func releasesString(d *ast.DeferStmt, v string) bool {
	found := false
	ast.Inspect(d, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Release" {
			return true
		}
		if x, ok := sel.X.(*ast.Ident); ok && x.Name == v {
			found = true
		}
		return true
	})
	return found
}

// releaseGuard answers the flag the deferred release is conditioned on, as
// if !flag { ... }, and "" when the release is unconditional.
func releaseGuard(d *ast.DeferStmt) string {
	lit, ok := d.Call.Fun.(*ast.FuncLit)
	if !ok || len(lit.Body.List) != 1 {
		return ""
	}
	is, ok := lit.Body.List[0].(*ast.IfStmt)
	if !ok {
		return ""
	}
	not, ok := is.Cond.(*ast.UnaryExpr)
	if !ok || not.Op != token.NOT {
		return ""
	}
	id, ok := not.X.(*ast.Ident)
	if !ok {
		return ""
	}
	return id.Name
}
