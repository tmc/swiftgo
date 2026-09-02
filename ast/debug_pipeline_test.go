package ast

import (
	"testing"
)

func TestMLXRandomUniformFullPipeline(t *testing.T) {
	input := `let x = MLXRandom.uniform(0 ..< 10, key: key)`

	lexer := NewLexer(input)
	parser := NewParser(lexer)
	decls := parser.ParseProgram()
	if len(decls) == 0 {
		t.Fatal("no decls")
	}

	// Apply rules one by one
	t.Log("Before any rules:")
	gen := &Generator{}
	t.Logf("  %s", gen.Generate([]Stmt{&DeclStmt{Decl: decls[0]}}))

	// Try applying rules in order
	for i, rule := range DefaultRules {
		before := gen.Generate([]Stmt{&DeclStmt{Decl: decls[0]}})
		decls[0] = ApplyRules(decls[0], []Rule{rule}).(*VarDecl)
		after := gen.Generate([]Stmt{&DeclStmt{Decl: decls[0]}})
		if before != after {
			t.Logf("Rule %d (%s) changed output:", i, rule.Name)
			t.Logf("  Before: %s", before)
			t.Logf("  After:  %s", after)
		}
	}
}
