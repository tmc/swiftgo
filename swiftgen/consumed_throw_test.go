package swiftgen

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"testing"
)

// TestConsumedMarkedBeforeThrowCheck pins where a constructor marks a
// consumed argument taken. The callee consumes an @in argument on every exit,
// the throw included (TestOwnedArgumentConsumedOnThrow measures it), so the
// mark belongs directly after the Execute error check -- the last point at
// which the call had not been made -- and before the x21 check that answers a
// throw. A mark after that check leaves a thrown call's copy to the deferred
// Destroy, which destroys it a second time.
func TestConsumedMarkedBeforeThrowCheck(t *testing.T) {
	for _, test := range []struct {
		name     string
		isClass  bool
		throws   bool
		failable bool
	}{
		{name: "struct/throws", throws: true},
		{name: "class/throws", isClass: true, throws: true},
		{name: "struct"},
		{name: "class", isClass: true},
		{name: "struct/failable", failable: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			receiver := ReceiverBinding{
				GoName:   "Style",
				TypeName: "Style",
				IsClass:  test.isClass,
				Initializers: []InitializerBinding{{
					GoName:         "NewStyle",
					PlanName:       "StyleInit",
					Params:         []string{"*Option", "string", "*Option"},
					CallerDestroys: []bool{false, false, false},
					Throws:         test.throws,
					Failable:       test.failable,
				}},
			}
			var b bytes.Buffer
			(&Generator{Module: "M"}).emitReceiver(&b, "m", receiver)
			body := constructorBody(t, b.String(), "NewStyle")

			execute, failed, marked, thrown := -1, -1, map[string]int{}, -1
			for i, stmt := range body {
				switch {
				case execute < 0 && callsExecute(stmt, "StyleInit"):
					execute = i
				case execute >= 0 && failed < 0 && isGoErrCheck(stmt):
					failed = i
				case isFlagSet(stmt):
					marked[stmt.(*ast.AssignStmt).Lhs[0].(*ast.Ident).Name] = i
				case isErrCheck(stmt):
					thrown = i
				}
			}
			if execute < 0 || failed < 0 {
				t.Fatalf("NewStyle has no StyleInit call followed by its error check:\n%s", b.String())
			}
			for _, flag := range []string{"consumed0", "consumed2"} {
				at, ok := marked[flag]
				if !ok {
					t.Errorf("NewStyle never marks %s taken", flag)
					continue
				}
				// A Go-side failure at the Execute error check made
				// no call and must leave the copy to the deferred
				// Destroy.
				if at < failed {
					t.Errorf("NewStyle marks %s at statement %d, before the Execute error check at %d", flag, at, failed)
				}
				if test.throws && at > thrown {
					t.Errorf("NewStyle marks %s at statement %d, after the throw check at %d: a thrown call's copy is destroyed twice", flag, at, thrown)
				}
			}
			if _, ok := marked["consumed1"]; ok {
				t.Errorf("NewStyle marks consumed1, but a string argument has no copy to mark")
			}
			if test.throws && thrown < 0 {
				t.Fatalf("throwing NewStyle has no .Err check:\n%s", b.String())
			}
		})
	}
}

// constructorBody parses the emitted source and returns the top-level
// statements of the named handle method.
func constructorBody(t *testing.T, src, name string) []ast.Stmt {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), "emitted.go", "package m\n"+src, 0)
	if err != nil {
		t.Fatalf("parse emitted source: %v\n%s", err, src)
	}
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if ok && fn.Name.Name == name && fn.Recv != nil {
			return fn.Body.List
		}
	}
	t.Fatalf("no method %s in emitted source:\n%s", name, src)
	return nil
}

// callsExecute reports whether stmt assigns the result of plan's Execute.
func callsExecute(stmt ast.Stmt, plan string) bool {
	as, ok := stmt.(*ast.AssignStmt)
	if !ok || len(as.Rhs) != 1 {
		return false
	}
	call, ok := as.Rhs[0].(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Execute" {
		return false
	}
	x, ok := sel.X.(*ast.Ident)
	return ok && x.Name == planVar(plan)
}

// isFlagSet reports whether stmt is consumedN = true.
func isFlagSet(stmt ast.Stmt) bool {
	as, ok := stmt.(*ast.AssignStmt)
	if !ok || as.Tok != token.ASSIGN || len(as.Lhs) != 1 || len(as.Rhs) != 1 {
		return false
	}
	lhs, ok := as.Lhs[0].(*ast.Ident)
	rhs, ok2 := as.Rhs[0].(*ast.Ident)
	return ok && ok2 && strings.HasPrefix(lhs.Name, "consumed") && rhs.Name == "true"
}

// isGoErrCheck reports whether stmt is if err != nil { ... }.
func isGoErrCheck(stmt ast.Stmt) bool {
	is, ok := stmt.(*ast.IfStmt)
	if !ok || is.Init != nil {
		return false
	}
	cond, ok := is.Cond.(*ast.BinaryExpr)
	if !ok || cond.Op != token.NEQ {
		return false
	}
	x, ok := cond.X.(*ast.Ident)
	return ok && x.Name == "err"
}

// isErrCheck reports whether stmt is if X.Err != 0 { ... }.
func isErrCheck(stmt ast.Stmt) bool {
	is, ok := stmt.(*ast.IfStmt)
	if !ok {
		return false
	}
	cond, ok := is.Cond.(*ast.BinaryExpr)
	if !ok || cond.Op != token.NEQ {
		return false
	}
	sel, ok := cond.X.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "Err"
}
