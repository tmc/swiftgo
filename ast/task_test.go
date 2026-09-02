package ast

import (
	"testing"
)

func TestTaskParsing(t *testing.T) {
	code := `Task {
    let a = ones([2, 3])
    print(a)
}`
	lexer := NewLexer(code)
	parser := NewParser(lexer)
	expr := parser.parseExpression(LOWEST)
	t.Logf("Parsed: %#v", expr)
	t.Logf("Type: %T", expr)
	if call, ok := expr.(*CallExpr); ok {
		t.Logf("Fun: %#v", call.Fun)
		t.Logf("Fun type: %T", call.Fun)
		t.Logf("Args count: %d", len(call.Args))
		for i, arg := range call.Args {
			t.Logf("Arg[%d]: Label=%q, Value=%#v", i, arg.Label, arg.Value)
		}
	}
}
