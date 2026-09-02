package swiftgo_test

import (
	"testing"
	"github.com/tmc/swiftgo/ast"
)

func TestDebugVar(t *testing.T) {
	input := `
func testOptionalVar() {
    var value: String? = nil
    value = "hello"
    XCTAssertNotNil(value)
}
`
	lexer := ast.NewLexer(input)
	parser := ast.NewParser(lexer)
	stmts := parser.ParseBody()
	
	t.Logf("Parsed %d statements", len(stmts))
	for i, s := range stmts {
		t.Logf("[%d] %T", i, s)
		if ds, ok := s.(*ast.DeclStmt); ok {
			if fd, ok := ds.Decl.(*ast.FuncDecl); ok {
				t.Logf("    FuncDecl: %s", fd.Name.Name)
				if fd.Body != nil {
					t.Logf("    Body has %d stmts", len(fd.Body.List))
					for j, bs := range fd.Body.List {
						t.Logf("      [%d] %T", j, bs)
					}
				}
			}
		}
	}
}
