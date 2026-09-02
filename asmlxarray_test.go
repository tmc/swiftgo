package swiftgo_test

import (
	"testing"
	"github.com/tmc/swiftgo/ast"
)

func TestAsMLXArrayTranslation(t *testing.T) {
	code := `let i = 10
let intArray = i.asMLXArray(dtype: nil)`

	l := ast.NewLexer(code)
	p := ast.NewParser(l)
	stmts := p.ParseBody()

	t.Logf("Parsed %d statements:", len(stmts))
	for i, stmt := range stmts {
		t.Logf("  [%d] %T", i, stmt)
		if ds, ok := stmt.(*ast.DeclStmt); ok {
			if vd, ok := ds.Decl.(*ast.VarDecl); ok {
				t.Logf("      VarDecl: name=%s, value=%T", vd.Name.Name, vd.Value)
				if vd.Value != nil {
					t.Logf("      value: %#v", vd.Value)
				}
			}
		}
		if es, ok := stmt.(*ast.ExprStmt); ok {
			t.Logf("      ExprStmt.X: %T = %#v", es.X, es.X)
		}
	}
}
