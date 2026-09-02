package ast

import (
	"strings"
	"testing"
)

func TestBinaryOperatorRule(t *testing.T) {
	// Test the BinaryOperatorRule using a real code snippet
	// Swift: let r = (a * 5) ** 2
	// Expected Go: r := mlx.Power(mlx.Multiply(a, mlx.NewScalar(5)), mlx.NewScalar(2))

	input := `func test() {
    let r = (a * 5) ** 2
}`

	// First, test the lexer
	lexer := NewLexer(input)
	t.Log("Tokens:")
	for {
		tok := lexer.NextToken()
		t.Logf("  %v: %q", tok.Type, tok.Literal)
		if tok.Type == EOF {
			break
		}
	}

	// Now parse
	lexer = NewLexer(input)
	parser := NewParser(lexer)
	decls := parser.ParseProgram()

	if len(decls) == 0 {
		t.Fatal("No declarations parsed")
	}

	gen := &Generator{}
	for _, d := range decls {
		gen.generateDecl(d)
	}
	beforeResult := gen.buf.String()
	t.Logf("Before transform:\n%s", beforeResult)

	// Check what the AST looks like
	var inspectExpr func(e Expr, indent string)
	inspectExpr = func(e Expr, indent string) {
		if e == nil {
			return
		}
		switch v := e.(type) {
		case *BinaryExpr:
			t.Logf("%sBinaryExpr: Op=%q", indent, v.Op)
			t.Logf("%s  Left:", indent)
			inspectExpr(v.Left, indent+"    ")
			t.Logf("%s  Right:", indent)
			inspectExpr(v.Right, indent+"    ")
		case *ParenExpr:
			t.Logf("%sParenExpr:", indent)
			inspectExpr(v.X, indent+"  ")
		case *Identifier:
			t.Logf("%sIdentifier: %s", indent, v.Name)
		case *BasicLit:
			t.Logf("%sBasicLit: %s %s", indent, v.Kind, v.Value)
		default:
			t.Logf("%s%T", indent, e)
		}
	}

	for _, d := range decls {
		if fn, ok := d.(*FuncDecl); ok {
			if fn.Body != nil {
				for _, stmt := range fn.Body.List {
					if ds, ok := stmt.(*DeclStmt); ok {
						if vd, ok := ds.Decl.(*VarDecl); ok {
							t.Log("VarDecl expression tree:")
							inspectExpr(vd.Value, "  ")
						}
					}
				}
			}
		}
	}

	// Check if BinaryOperatorRule matches and applies
	// Note: We need a TypeContext where 'a' is an array
	tc := NewTypeContext()
	tc.SetVar("a", TypeArray)
	SetCurrentTypeContext(tc)
	defer SetCurrentTypeContext(nil)

	// Check DefaultRules
	t.Logf("Number of DefaultRules: %d", len(DefaultRules))
	for i, r := range DefaultRules {
		t.Logf("  Rule %d: %s", i, r.Name)
	}

	// Apply all registered rules with TypeContext
	for i, d := range decls {
		if transformed := ApplyRulesWithTypes(d, DefaultRules, tc); transformed != nil {
			decls[i] = transformed.(Decl)
		}
	}

	gen2 := &Generator{}
	for _, d := range decls {
		gen2.generateDecl(d)
	}
	afterResult := gen2.buf.String()
	t.Logf("After transform:\n%s", afterResult)

	// Should transform ** to Power
	if strings.Contains(afterResult, "* *2") || strings.Contains(afterResult, "** 2") {
		t.Errorf("Power operator not transformed correctly: %s", afterResult)
	}
	if !strings.Contains(afterResult, "Power") {
		t.Errorf("Expected Power in output: %s", afterResult)
	}
}

func TestOperatorPrecedence(t *testing.T) {
	// Test case: a + b * c should parse as a + (b * c), not (a + b) * c
	// This is the standard mathematical precedence: * binds tighter than +
	input := `func test() {
    let result = gradient + weightDecay * parameter
}`

	lexer := NewLexer(input)
	parser := NewParser(lexer)
	decls := parser.ParseProgram()

	if len(decls) == 0 {
		t.Fatal("No declarations parsed")
	}

	// Inspect the AST structure
	var inspectExpr func(e Expr, indent string)
	inspectExpr = func(e Expr, indent string) {
		if e == nil {
			return
		}
		switch v := e.(type) {
		case *BinaryExpr:
			t.Logf("%sBinaryExpr: Op=%q", indent, v.Op)
			t.Logf("%s  Left:", indent)
			inspectExpr(v.Left, indent+"    ")
			t.Logf("%s  Right:", indent)
			inspectExpr(v.Right, indent+"    ")
		case *Identifier:
			t.Logf("%sIdentifier: %s", indent, v.Name)
		default:
			t.Logf("%s%T", indent, e)
		}
	}

	// Extract the expression and check structure
	fn := decls[0].(*FuncDecl)
	ds := fn.Body.List[0].(*DeclStmt)
	vd := ds.Decl.(*VarDecl)

	t.Log("Parsed expression tree:")
	inspectExpr(vd.Value, "  ")

	// The correct parse should be:
	//   BinaryExpr: Op="+"
	//     Left: Identifier: gradient
	//     Right: BinaryExpr: Op="*"
	//       Left: Identifier: weightDecay
	//       Right: Identifier: parameter
	//
	// WRONG parse would be:
	//   BinaryExpr: Op="*"
	//     Left: BinaryExpr: Op="+"
	//       Left: Identifier: gradient
	//       Right: Identifier: weightDecay
	//     Right: Identifier: parameter

	binExpr, ok := vd.Value.(*BinaryExpr)
	if !ok {
		t.Fatalf("Expected BinaryExpr at top level, got %T", vd.Value)
	}

	// The root should be +, not *
	if binExpr.Op != "+" {
		t.Errorf("Expected root operator to be '+', got %q", binExpr.Op)
	}

	// Left should be "gradient"
	leftIdent, ok := binExpr.Left.(*Identifier)
	if !ok {
		t.Errorf("Expected left of + to be Identifier, got %T", binExpr.Left)
	} else if leftIdent.Name != "gradient" {
		t.Errorf("Expected left of + to be 'gradient', got %q", leftIdent.Name)
	}

	// Right should be a BinaryExpr with *
	rightBin, ok := binExpr.Right.(*BinaryExpr)
	if !ok {
		t.Errorf("Expected right of + to be BinaryExpr, got %T", binExpr.Right)
	} else if rightBin.Op != "*" {
		t.Errorf("Expected right operator to be '*', got %q", rightBin.Op)
	}

	// Now test generation with TypeContext to trigger transformation
	tc := NewTypeContext()
	// Assume variables are arrays
	tc.SetVar("gradient", TypeArray)
	tc.SetVar("weightDecay", TypeArray)
	tc.SetVar("parameter", TypeArray)
	SetCurrentTypeContext(tc)
	defer SetCurrentTypeContext(nil)

	for i, d := range decls {
		if transformed := ApplyRulesWithTypes(d, DefaultRules, tc); transformed != nil {
			decls[i] = transformed.(Decl)
		}
	}

	gen := &Generator{}
	for _, d := range decls {
		gen.generateDecl(d)
	}
	result := gen.buf.String()
	t.Logf("Generated code:\n%s", result)

	// Should generate: mlx.Add(gradient, mlx.Multiply(weightDecay, parameter))
	// NOT: mlx.Multiply(mlx.Add(gradient, weightDecay), parameter)
	if strings.Contains(result, "Multiply(mlx.Add") {
		t.Errorf("Incorrect precedence: * should bind tighter than +\nGot: %s", result)
	}
	if !strings.Contains(result, "Add") || !strings.Contains(result, "Multiply") {
		t.Errorf("Expected both Add and Multiply in output: %s", result)
	}
}

func TestOperatorPrecedenceComplex(t *testing.T) {
	// Test more complex precedence cases
	tests := []struct {
		name     string
		input    string
		rootOp   string
		wantLeft string // Expected type or identifier at left of root
	}{
		{
			name:     "multiply binds tighter than subtract",
			input:    "let x = a - b * c",
			rootOp:   "-",
			wantLeft: "a",
		},
		{
			name:     "divide binds tighter than add",
			input:    "let x = a + b / c",
			rootOp:   "+",
			wantLeft: "a",
		},
		{
			name:     "comparison binds looser than arithmetic",
			input:    "let x = a + b < c * d",
			rootOp:   "<",
			wantLeft: "BinaryExpr", // a + b is the left side
		},
		{
			name:     "logical and binds looser than comparison",
			input:    "let x = a < b && c > d",
			rootOp:   "&&",
			wantLeft: "BinaryExpr", // a < b is the left side
		},
		{
			name:     "logical or binds loosest",
			input:    "let x = a && b || c && d",
			rootOp:   "||",
			wantLeft: "BinaryExpr", // a && b is the left side
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := "func test() {\n    " + tt.input + "\n}"
			lexer := NewLexer(input)
			parser := NewParser(lexer)
			decls := parser.ParseProgram()

			if len(decls) == 0 {
				t.Fatal("No declarations parsed")
			}

			fn := decls[0].(*FuncDecl)
			ds := fn.Body.List[0].(*DeclStmt)
			vd := ds.Decl.(*VarDecl)

			binExpr, ok := vd.Value.(*BinaryExpr)
			if !ok {
				t.Fatalf("Expected BinaryExpr at top level, got %T", vd.Value)
			}

			if binExpr.Op != tt.rootOp {
				t.Errorf("Expected root operator to be %q, got %q", tt.rootOp, binExpr.Op)
			}

			// Check left side
			if tt.wantLeft == "BinaryExpr" {
				if _, ok := binExpr.Left.(*BinaryExpr); !ok {
					t.Errorf("Expected left to be BinaryExpr, got %T", binExpr.Left)
				}
			} else {
				if id, ok := binExpr.Left.(*Identifier); !ok {
					t.Errorf("Expected left to be Identifier, got %T", binExpr.Left)
				} else if id.Name != tt.wantLeft {
					t.Errorf("Expected left identifier %q, got %q", tt.wantLeft, id.Name)
				}
			}
		})
	}
}

func TestPowerOperator(t *testing.T) {
	// Wrapper to call TestBinaryOperatorRule
	TestBinaryOperatorRule(t)
}
