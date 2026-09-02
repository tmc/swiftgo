package ast

import (
	"strings"
	"testing"
)

func TestTypedFuncLitBinaryOperator(t *testing.T) {
	// Create a TypedFuncLit: func(x *mlx.Array) *mlx.Array { return x * 2 }
	funcLit := &TypedFuncLit{
		Params:     []FuncParam{{Name: "x", Type: "*mlx.Array"}},
		ReturnType: "*mlx.Array",
		Body: &BlockStmt{
			List: []Stmt{
				&ReturnStmt{
					Results: []Expr{
						&BinaryExpr{
							Left:  &Identifier{Name: "x"},
							Op:    "*",
							Right: &BasicLit{Kind: "INT", Value: "2"},
						},
					},
				},
			},
		},
	}

	// Apply rules including BinaryOperatorRule
	rules := []Rule{BinaryOperatorRule()}
	result := ApplyRules(funcLit, rules)

	// Generate the result
	gen := &Generator{}
	gen.generateExpr(result.(Expr))
	output := gen.buf.String()

	t.Logf("Generated output: %s", output)

	// Check that x * 2 was transformed to mlx.MultiplyScalar(x, 2)
	if strings.Contains(output, "x * 2") {
		t.Errorf("Binary operator not transformed: still contains 'x * 2'")
	}
	if !strings.Contains(output, "mlx.MultiplyScalar") && !strings.Contains(output, "mlx.Multiply") {
		t.Errorf("Expected mlx.MultiplyScalar or mlx.Multiply, got: %s", output)
	}
}
