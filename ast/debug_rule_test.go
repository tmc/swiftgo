package ast

import (
	"testing"
)

func TestMLXRandomUniformRangeDebug(t *testing.T) {
	input := `let x = MLXRandom.uniform(0 ..< 10, key: key)`

	lexer := NewLexer(input)
	parser := NewParser(lexer)

	// Parse as program
	decls := parser.ParseProgram()
	if len(decls) == 0 {
		t.Fatal("no decls")
	}

	vd, ok := decls[0].(*VarDecl)
	if !ok {
		t.Fatalf("expected VarDecl, got %T", decls[0])
	}

	expr := vd.Value
	t.Logf("Parsed expr type: %T", expr)
	
	if call, ok := expr.(*CallExpr); ok {
		t.Logf("Function: %T", call.Fun)
		t.Logf("Args count: %d", len(call.Args))
		for i, arg := range call.Args {
			t.Logf("  Arg %d: label=%q, value=%T", i, arg.Label, arg.Value)
			if bin, ok := arg.Value.(*BinaryExpr); ok {
				t.Logf("    BinaryExpr: left=%T, op=%s, right=%T", bin.Left, bin.Op, bin.Right)
			}
		}
	}
	
	// Check if rule matches
	rule := MLXRandomUniformRangeRule()
	matched := rule.Match(expr)
	t.Logf("Rule matched: %v", matched)
	
	if matched {
		result := rule.Apply(expr)
		t.Logf("Result type: %T", result)
		if call, ok := result.(*CallExpr); ok {
			t.Logf("Result args count: %d", len(call.Args))
			for i, arg := range call.Args {
				t.Logf("  Result arg %d: label=%q, value=%T", i, arg.Label, arg.Value)
				if id, ok := arg.Value.(*Identifier); ok {
					t.Logf("    Identifier: %s", id.Name)
				}
			}
		}
	}
}
