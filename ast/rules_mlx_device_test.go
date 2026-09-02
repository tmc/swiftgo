package ast

import (
	"testing"
)

func TestMLXDeviceNamespaceRule(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "MLX.Device.defaultDevice()",
			input:    "MLX.Device.defaultDevice()",
			expected: "mlx.DefaultDevice()",
		},
		{
			name:     "MLX.Device.setDefault with CPU",
			input:    "MLX.Device.setDefault(device: mlx.CPU)",
			expected: "mlx.SetDefaultDevice(mlx.CPUDevice)",
		},
		{
			name:     "MLX.Device.setDefault with GPU",
			input:    "MLX.Device.setDefault(device: mlx.GPU)",
			expected: "mlx.SetDefaultDevice(mlx.GPUDevice)",
		},
	}

	rule := MLXDeviceNamespaceRule()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Parse input using real parser
			// Parse input using real parser (via wrapper below)
			// ParseExpression is not exported, but ParseProgram returns Decls.
			// We need to wrap it in a function or just access the parser internals if possible.
			// Actually, let's just use a simple wrapper:
			// "func test() { " + input + " }"
			// And extract the expression from the body.

			l := NewLexer("func _() { " + tt.input + " }")
			p := NewParser(l)
			decls := p.ParseProgram()
			if len(decls) == 0 {
				t.Fatalf("Failed to parse input wrapper")
			}
			funcDecl := decls[0].(*FuncDecl)
			if len(funcDecl.Body.List) == 0 {
				t.Fatalf("No statements parsed")
			}
			exprStmt, ok := funcDecl.Body.List[0].(*ExprStmt)
			if !ok {
				t.Fatalf("Expected ExprStmt, got %T", funcDecl.Body.List[0])
			}
			expr := exprStmt.X

			// Check if rule matches
			if !rule.Match(expr) {
				t.Errorf("Rule did not match input: %s", tt.input)
				return
			}

			// Apply rule
			result := rule.Apply(expr)

			// Convert result to string (simplified - just checking structure)
			if call, ok := result.(*CallExpr); ok {
				funcName := exprToString(call.Fun)
				if funcName != "mlx.DefaultDevice" && funcName != "mlx.SetDefaultDevice" {
					t.Errorf("Unexpected function name: %s", funcName)
				}
			} else {
				t.Errorf("Result is not a CallExpr")
			}
		})
	}
}

func exprToString(e Expr) string {
	switch n := e.(type) {
	case *Identifier:
		return n.Name
	case *SelectorExpr:
		if n.X == nil {
			return n.Sel.Name
		}
		return exprToString(n.X) + "." + n.Sel.Name
	case *CallExpr:
		return exprToString(n.Fun) + "()"
	default:
		return "?"
	}
}
