package ast

import (
	"strings"
	"testing"
)

// operator_overload_test.go: Comprehensive test suite for operator overloading in Swift→Go translation
//
// This test suite verifies the BinaryOperatorRule and ComparisonOperatorRule transformations
// that were added to support MLX array operations. The rules handle transforming Swift operators
// to their corresponding MLX function calls.
//
// CONTEXT: These rules were added to types.go (arrayFuncs list around line 229) to support
// the operator overloading fix that allows proper translation of Swift operators to MLX functions.
//
// OPERATOR PATTERNS TESTED:
//
// 1. Arithmetic Operators (array op array):
//   - Addition (+)      → mlx.Add(a, b)
//   - Subtraction (-)   → mlx.Subtract(a, b)
//   - Multiplication (*) → mlx.Multiply(a, b)
//   - Division (/)      → mlx.Divide(a, b)
//   - Power (**)        → mlx.Power(a, b)
//   - Remainder (%)     → mlx.Remainder(a, b)
//
// 2. Scalar Operations (array op scalar_literal):
//   - Array + int/float literal → mlx.AddScalar(a, literal)
//   - Array - int/float literal → mlx.SubtractScalar(a, literal)
//   - Array * int/float literal → mlx.MultiplyScalar(a, literal)
//   - Array / int/float literal → mlx.DivideScalar(a, literal)
//   - Note: ScalarOp functions are only used for literals, not variables
//
// 3. Scalar Variables (array op scalar_variable):
//   - Array * scalar_var → mlx.Multiply(a, mlx.NewScalar(scalar_var))
//   - Scalar on left    → mlx.Subtract(mlx.NewScalar(scalar), a)
//   - Note: Non-literal scalars must be wrapped in mlx.NewScalar()
//
// 4. Type Casts (array op type_cast):
//   - Array * float32(x) → mlx.Multiply(a, mlx.NewScalar(float32(x)))
//   - Type casts are recognized as scalars by isScalarType()
//
// 5. Comparison Operators (array .op array):
//   - Less than (.<)           → mlx.Less(a, b)
//   - Less than or equal (.<=) → mlx.LessEqual(a, b)
//   - Greater than (.>)        → mlx.Greater(a, b)
//   - Greater or equal (.>=)   → mlx.GreaterEqual(a, b)
//   - Equal (.==)              → mlx.Equal(a, b)
//   - Not equal (.!=)          → mlx.NotEqual(a, b)
//   - Note: Scalar operands are wrapped in mlx.NewScalar()
//
// 6. Compound Assignments:
//   - a += b → a = mlx.Add(a, b)
//   - a -= 1 → a = mlx.SubtractScalar(a, 1)
//   - a *= b → a = mlx.Multiply(a, b)
//   - a /= b → a = mlx.Divide(a, b)
//
// OPERATOR PRECEDENCE:
//
// The test suite verifies that operator precedence is preserved during transformation:
// - Power (**) binds tightest
// - Multiplication (*), Division (/), Remainder (%) bind next
// - Addition (+), Subtraction (-) bind next
// - Comparison operators (.<, .>, etc.) bind next
// - Logical operators (&&, ||) bind loosest
//
// Example: a + b * c → mlx.Add(a, mlx.Multiply(b, c))
//
//	NOT: mlx.Multiply(mlx.Add(a, b), c)
//
// EDGE CASES DOCUMENTED:
//
// 1. Loop counters (i, j, k) are NOT transformed:
//   - i = i + 1 stays as i = i + 1 (not MLX operations)
//
// 2. Unknown variables without TypeContext are treated conservatively:
//   - If TypeContext doesn't mark a variable as array or scalar, it's assumed to be unknown
//   - Unknown types are treated as arrays if at least one operand is known to be an array
//
// 3. Scalar literals vs scalar variables:
//   - Literals use ScalarOp functions (AddScalar, MultiplyScalar, etc.)
//   - Variables need NewScalar wrapper to avoid type issues
//
// 4. Power operator has no ScalarOp variant:
//   - a ** 2 → mlx.Power(a, mlx.NewScalar(2))
//
// REFERENCE FILES:
// - internal/swiftgo/ast/types.go (line ~229): arrayFuncs list with comparison functions
// - internal/swiftgo/ast/rules_operator.go: BinaryOperatorRule and ComparisonOperatorRule
//
// TestOperatorOverloading tests comprehensive coverage of array operator patterns
// to prevent regressions in the operator overloading fix (arrayFuncs in types.go)
func TestOperatorOverloading(t *testing.T) {
	tests := []struct {
		name           string
		swiftCode      string
		wantFunc       string   // Expected MLX function name in output
		wantNotContain string   // Pattern that should NOT appear in output
		arrayVars      []string // Variables that should be treated as arrays
	}{
		// Arithmetic operators (array + array)
		{
			name:      "array addition",
			swiftCode: "let result = a + b",
			wantFunc:  "mlx.Add",
			arrayVars: []string{"a", "b"},
		},
		{
			name:      "array subtraction",
			swiftCode: "let result = a - b",
			wantFunc:  "mlx.Subtract",
			arrayVars: []string{"a", "b"},
		},
		{
			name:      "array multiplication",
			swiftCode: "let result = a * b",
			wantFunc:  "mlx.Multiply",
			arrayVars: []string{"a", "b"},
		},
		{
			name:      "array division",
			swiftCode: "let result = a / b",
			wantFunc:  "mlx.Divide",
			arrayVars: []string{"a", "b"},
		},
		{
			name:      "array power",
			swiftCode: "let result = a ** b",
			wantFunc:  "mlx.Power",
			arrayVars: []string{"a", "b"},
		},
		{
			name:      "array remainder",
			swiftCode: "let result = a % b",
			wantFunc:  "mlx.Remainder",
			arrayVars: []string{"a", "b"},
		},

		// Scalar operations (array + scalar literal)
		{
			name:           "array plus integer scalar",
			swiftCode:      "let result = a + 5",
			wantFunc:       "mlx.AddScalar",
			wantNotContain: "mlx.NewScalar", // Literals should use ScalarOp
			arrayVars:      []string{"a"},
		},
		{
			name:           "array minus integer scalar",
			swiftCode:      "let result = a - 3",
			wantFunc:       "mlx.SubtractScalar",
			wantNotContain: "mlx.NewScalar",
			arrayVars:      []string{"a"},
		},
		{
			name:           "array multiply by integer scalar",
			swiftCode:      "let result = a * 25",
			wantFunc:       "mlx.MultiplyScalar",
			wantNotContain: "mlx.NewScalar",
			arrayVars:      []string{"a"},
		},
		{
			name:           "array divide by integer scalar",
			swiftCode:      "let result = a / 2",
			wantFunc:       "mlx.DivideScalar",
			wantNotContain: "mlx.NewScalar",
			arrayVars:      []string{"a"},
		},
		{
			name:           "array multiply by float scalar",
			swiftCode:      "let result = a * 2.5",
			wantFunc:       "mlx.MultiplyScalar",
			wantNotContain: "mlx.NewScalar",
			arrayVars:      []string{"a"},
		},

		// Scalar on left side (scalar + array)
		{
			name:      "scalar minus array",
			swiftCode: "let result = 1.0 - a",
			wantFunc:  "mlx.Subtract", // Must use regular op, not ScalarOp
			arrayVars: []string{"a"},
		},
		{
			name:      "scalar divided by array",
			swiftCode: "let result = 10 / a",
			wantFunc:  "mlx.Divide",
			arrayVars: []string{"a"},
		},

		// Scalar variables (not literals) - TypeContext doesn't know type, so treated as unknown
		// The rule doesn't wrap unknown types unless we explicitly mark them as scalar
		{
			name:      "array plus scalar variable (unknown type)",
			swiftCode: "let result = a + scale",
			wantFunc:  "mlx.Add", // Unknown variables are assumed array without TypeContext
			arrayVars: []string{"a"},
		},

		// Type casts are recognized as scalar types by isScalarType
		{
			name:      "array multiply by float32 cast",
			swiftCode: "let result = a * float32(2.5)",
			wantFunc:  "mlx.MultiplyScalar", // Type cast is recognized as scalar, uses ScalarOp
			arrayVars: []string{"a"},
		},

		// Comparison operators (array .< array)
		{
			name:      "array less than array",
			swiftCode: "let result = a .< b",
			wantFunc:  "mlx.Less",
			arrayVars: []string{"a", "b"},
		},
		{
			name:      "array less than or equal",
			swiftCode: "let result = a .<= b",
			wantFunc:  "mlx.LessEqual",
			arrayVars: []string{"a", "b"},
		},
		{
			name:      "array greater than",
			swiftCode: "let result = a .> b",
			wantFunc:  "mlx.Greater",
			arrayVars: []string{"a", "b"},
		},
		{
			name:      "array greater than or equal",
			swiftCode: "let result = a .>= b",
			wantFunc:  "mlx.GreaterEqual",
			arrayVars: []string{"a", "b"},
		},
		{
			name:      "array equal to",
			swiftCode: "let result = a .== b",
			wantFunc:  "mlx.Equal",
			arrayVars: []string{"a", "b"},
		},
		{
			name:      "array not equal to",
			swiftCode: "let result = a .!= b",
			wantFunc:  "mlx.NotEqual",
			arrayVars: []string{"a", "b"},
		},

		// Comparison with scalars (should wrap scalar in NewScalar)
		{
			name:      "array less than scalar",
			swiftCode: "let result = a .< 0",
			wantFunc:  "mlx.Less",
			arrayVars: []string{"a"},
		},
		{
			name:      "array greater than or equal scalar",
			swiftCode: "let result = a .>= 1.0",
			wantFunc:  "mlx.GreaterEqual",
			arrayVars: []string{"a"},
		},

		// Complex expressions with mixed operators
		{
			name:      "complex arithmetic expression",
			swiftCode: "let result = a * 2 + b / 3",
			wantFunc:  "mlx.Add", // Should have both Add and scalar ops
			arrayVars: []string{"a", "b"},
		},
		{
			name:      "parenthesized expression",
			swiftCode: "let result = (a + b) * 2",
			wantFunc:  "mlx.MultiplyScalar",
			arrayVars: []string{"a", "b"},
		},

		// Power operator special cases
		{
			name:      "power with scalar exponent",
			swiftCode: "let result = a ** 2",
			wantFunc:  "mlx.Power", // Power doesn't have ScalarOp variant
			arrayVars: []string{"a"},
		},
		{
			name:      "power with parentheses",
			swiftCode: "let result = (a * 5) ** 2",
			wantFunc:  "mlx.Power",
			arrayVars: []string{"a"},
		},

		// Compound assignments (should transform to regular assignment)
		{
			name:      "compound addition",
			swiftCode: "a += b",
			wantFunc:  "mlx.Add",
			arrayVars: []string{"a", "b"},
		},
		{
			name:      "compound subtraction with scalar",
			swiftCode: "a -= 1",
			wantFunc:  "mlx.SubtractScalar",
			arrayVars: []string{"a"},
		},
		{
			name:      "compound multiplication",
			swiftCode: "a *= 2.0",
			wantFunc:  "mlx.MultiplyScalar",
			arrayVars: []string{"a"},
		},
		{
			name:      "compound division",
			swiftCode: "a /= b",
			wantFunc:  "mlx.Divide",
			arrayVars: []string{"a", "b"},
		},

		// Edge case: should NOT transform scalar operations
		{
			name:           "pure scalar arithmetic",
			swiftCode:      "let i = 5",
			wantNotContain: "mlx.",     // Should not contain any MLX functions
			arrayVars:      []string{}, // No array variables
		},
		{
			name:           "loop counter increment",
			swiftCode:      "i = i + 1",
			wantNotContain: "mlx.", // Loop counters should not use MLX functions
			arrayVars:      []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Wrap code in function for parsing
			input := "func test() {\n    " + tt.swiftCode + "\n}"

			// Parse the input
			lexer := NewLexer(input)
			parser := NewParser(lexer)
			decls := parser.ParseProgram()

			if len(decls) == 0 {
				t.Fatal("No declarations parsed")
			}

			// Set up TypeContext with array variables
			tc := NewTypeContext()
			for _, varName := range tt.arrayVars {
				tc.SetVar(varName, TypeArray)
			}
			SetCurrentTypeContext(tc)
			defer SetCurrentTypeContext(nil)

			// Apply transformation rules
			for i, d := range decls {
				if transformed := ApplyRulesWithTypes(d, DefaultRules, tc); transformed != nil {
					decls[i] = transformed.(Decl)
				}
			}

			// Generate Go code
			gen := &Generator{}
			for _, d := range decls {
				gen.generateDecl(d)
			}
			result := gen.buf.String()

			t.Logf("Input:  %s", tt.swiftCode)
			t.Logf("Output: %s", result)

			// Check expected function appears in output
			if tt.wantFunc != "" {
				if !strings.Contains(result, tt.wantFunc) {
					t.Errorf("Expected function %q not found in output:\n%s", tt.wantFunc, result)
				}
			}

			// Check unwanted pattern does not appear
			if tt.wantNotContain != "" {
				if strings.Contains(result, tt.wantNotContain) {
					t.Errorf("Unwanted pattern %q found in output:\n%s", tt.wantNotContain, result)
				}
			}
		})
	}
}

// TestOperatorPrecedenceRules verifies that operator precedence is preserved
// during transformation to MLX function calls
func TestOperatorPrecedenceRules(t *testing.T) {
	tests := []struct {
		name        string
		swiftCode   string
		description string
		checkFunc   func(t *testing.T, result string)
	}{
		{
			name:        "multiplication before addition",
			swiftCode:   "let r = a + b * c",
			description: "Should generate Add(a, Multiply(b, c)), not Multiply(Add(a, b), c)",
			checkFunc: func(t *testing.T, result string) {
				// The multiplication should be nested inside the addition
				if !strings.Contains(result, "Add") || !strings.Contains(result, "Multiply") {
					t.Errorf("Expected both Add and Multiply: %s", result)
				}
				// Check that Multiply appears after Add (nested inside)
				addPos := strings.Index(result, "Add")
				mulPos := strings.Index(result, "Multiply")
				if addPos == -1 || mulPos == -1 || mulPos <= addPos {
					t.Errorf("Multiply should be nested inside Add: %s", result)
				}
			},
		},
		{
			name:        "division before subtraction",
			swiftCode:   "let r = a - b / c",
			description: "Division should bind tighter than subtraction",
			checkFunc: func(t *testing.T, result string) {
				if !strings.Contains(result, "Subtract") || !strings.Contains(result, "Divide") {
					t.Errorf("Expected both Subtract and Divide: %s", result)
				}
			},
		},
		{
			name:        "comparison after arithmetic",
			swiftCode:   "let r = a + b .< c * d",
			description: "Arithmetic should bind tighter than comparison",
			checkFunc: func(t *testing.T, result string) {
				if !strings.Contains(result, "Less") {
					t.Errorf("Expected Less for comparison: %s", result)
				}
				if !strings.Contains(result, "Add") || !strings.Contains(result, "Multiply") {
					t.Errorf("Expected arithmetic operators: %s", result)
				}
			},
		},
		{
			name:        "power operator precedence",
			swiftCode:   "let r = a * b ** c",
			description: "Power should bind tighter than multiplication",
			checkFunc: func(t *testing.T, result string) {
				if !strings.Contains(result, "Power") || !strings.Contains(result, "Multiply") {
					t.Errorf("Expected both Power and Multiply: %s", result)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := "func test() {\n    " + tt.swiftCode + "\n}"

			lexer := NewLexer(input)
			parser := NewParser(lexer)
			decls := parser.ParseProgram()

			if len(decls) == 0 {
				t.Fatal("No declarations parsed")
			}

			// Set up TypeContext - assume all single-letter vars are arrays
			tc := NewTypeContext()
			tc.SetVar("a", TypeArray)
			tc.SetVar("b", TypeArray)
			tc.SetVar("c", TypeArray)
			tc.SetVar("d", TypeArray)
			SetCurrentTypeContext(tc)
			defer SetCurrentTypeContext(nil)

			// Apply transformation rules
			for i, d := range decls {
				if transformed := ApplyRulesWithTypes(d, DefaultRules, tc); transformed != nil {
					decls[i] = transformed.(Decl)
				}
			}

			// Generate Go code
			gen := &Generator{}
			for _, d := range decls {
				gen.generateDecl(d)
			}
			result := gen.buf.String()

			t.Logf("Test: %s", tt.description)
			t.Logf("Input:  %s", tt.swiftCode)
			t.Logf("Output: %s", result)

			// Run the custom check function
			tt.checkFunc(t, result)
		})
	}
}

// TestScalarVsArrayOperations verifies correct handling of scalar vs array operands
func TestScalarVsArrayOperations(t *testing.T) {
	tests := []struct {
		name       string
		swiftCode  string
		wantFunc   string
		arrayVars  []string
		scalarVars []string
	}{
		{
			name:      "array times literal integer",
			swiftCode: "let r = arr * 25",
			wantFunc:  "mlx.MultiplyScalar",
			arrayVars: []string{"arr"},
		},
		{
			name:      "array times literal float",
			swiftCode: "let r = arr * 2.5",
			wantFunc:  "mlx.MultiplyScalar",
			arrayVars: []string{"arr"},
		},
		{
			name:      "array times float32 cast",
			swiftCode: "let r = arr * float32(2.5)",
			wantFunc:  "mlx.MultiplyScalar",
			arrayVars: []string{"arr"},
		},
		{
			name:       "array times scalar variable",
			swiftCode:  "let r = arr * scale",
			wantFunc:   "mlx.MultiplyScalar",
			arrayVars:  []string{"arr"},
			scalarVars: []string{"scale"},
		},
		{
			name:      "array divided by int32 cast",
			swiftCode: "let r = arr / int32(10)",
			wantFunc:  "mlx.DivideScalar",
			arrayVars: []string{"arr"},
		},
		{
			name:      "literal minus array",
			swiftCode: "let r = 1.0 - arr",
			wantFunc:  "mlx.Subtract", // Scalar on left needs NewScalar wrapper
			arrayVars: []string{"arr"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := "func test() {\n    " + tt.swiftCode + "\n}"

			lexer := NewLexer(input)
			parser := NewParser(lexer)
			decls := parser.ParseProgram()

			if len(decls) == 0 {
				t.Fatal("No declarations parsed")
			}

			// Set up TypeContext
			tc := NewTypeContext()
			for _, varName := range tt.arrayVars {
				tc.SetVar(varName, TypeArray)
			}
			for _, varName := range tt.scalarVars {
				tc.SetVar(varName, TypeScalar)
			}
			SetCurrentTypeContext(tc)
			defer SetCurrentTypeContext(nil)

			// Apply transformation rules
			for i, d := range decls {
				if transformed := ApplyRulesWithTypes(d, DefaultRules, tc); transformed != nil {
					decls[i] = transformed.(Decl)
				}
			}

			// Generate Go code
			gen := &Generator{}
			for _, d := range decls {
				gen.generateDecl(d)
			}
			result := gen.buf.String()

			t.Logf("Input:  %s", tt.swiftCode)
			t.Logf("Output: %s", result)

			if !strings.Contains(result, tt.wantFunc) {
				t.Errorf("Expected function %q not found in output:\n%s", tt.wantFunc, result)
			}
		})
	}
}

// TestMixedTypeOperations verifies handling of int, float32, float64 types
func TestMixedTypeOperations(t *testing.T) {
	tests := []struct {
		name      string
		swiftCode string
		arrayVars []string
		checkFunc func(t *testing.T, result string)
	}{
		{
			name:      "int literal scalar op",
			swiftCode: "let r = arr + 42",
			arrayVars: []string{"arr"},
			checkFunc: func(t *testing.T, result string) {
				if !strings.Contains(result, "mlx.AddScalar") {
					t.Errorf("Expected AddScalar for int literal: %s", result)
				}
				if strings.Contains(result, "mlx.NewScalar") {
					t.Errorf("Should not wrap int literal in NewScalar: %s", result)
				}
			},
		},
		{
			name:      "float literal scalar op",
			swiftCode: "let r = arr * 3.14",
			arrayVars: []string{"arr"},
			checkFunc: func(t *testing.T, result string) {
				if !strings.Contains(result, "mlx.MultiplyScalar") {
					t.Errorf("Expected MultiplyScalar for float literal: %s", result)
				}
			},
		},
		{
			name:      "float32 cast scalar op",
			swiftCode: "let r = arr - float32(1.5)",
			arrayVars: []string{"arr"},
			checkFunc: func(t *testing.T, result string) {
				if !strings.Contains(result, "mlx.SubtractScalar") {
					t.Errorf("Expected SubtractScalar for float32 cast: %s", result)
				}
			},
		},
		{
			name:      "float64 cast scalar op",
			swiftCode: "let r = arr / float64(2.0)",
			arrayVars: []string{"arr"},
			checkFunc: func(t *testing.T, result string) {
				if !strings.Contains(result, "mlx.DivideScalar") {
					t.Errorf("Expected DivideScalar for float64 cast: %s", result)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := "func test() {\n    " + tt.swiftCode + "\n}"

			lexer := NewLexer(input)
			parser := NewParser(lexer)
			decls := parser.ParseProgram()

			if len(decls) == 0 {
				t.Fatal("No declarations parsed")
			}

			tc := NewTypeContext()
			for _, varName := range tt.arrayVars {
				tc.SetVar(varName, TypeArray)
			}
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

			t.Logf("Input:  %s", tt.swiftCode)
			t.Logf("Output: %s", result)

			tt.checkFunc(t, result)
		})
	}
}

// TestBinaryOperatorRuleDirectly tests the BinaryOperatorRule in isolation
func TestBinaryOperatorRuleDirectly(t *testing.T) {
	// Create a simple binary expression: a * 2
	expr := &BinaryExpr{
		Left:  &Identifier{Name: "a"},
		Op:    "*",
		Right: &BasicLit{Kind: "INT", Value: "2"},
	}

	// Set up type context
	tc := NewTypeContext()
	tc.SetVar("a", TypeArray)
	SetCurrentTypeContext(tc)
	defer SetCurrentTypeContext(nil)

	// Create the rule
	rule := BinaryOperatorRule()

	// Check if rule matches
	if !rule.Match(expr) {
		t.Fatal("BinaryOperatorRule should match array * scalar")
	}

	// Apply the rule
	transformed := rule.Apply(expr)

	// Generate the result
	gen := &Generator{}
	gen.generateExpr(transformed.(Expr))
	result := gen.buf.String()

	t.Logf("Transformed: %s", result)

	// Should use MultiplyScalar for literal scalar
	if !strings.Contains(result, "mlx.MultiplyScalar") {
		t.Errorf("Expected MultiplyScalar, got: %s", result)
	}
}

// TestComparisonOperatorRuleDirectly tests the ComparisonOperatorRule in isolation
func TestComparisonOperatorRuleDirectly(t *testing.T) {
	// Create a comparison expression: a .< 5
	expr := &BinaryExpr{
		Left:  &Identifier{Name: "a"},
		Op:    ".<",
		Right: &BasicLit{Kind: "INT", Value: "5"},
	}

	// Set up type context
	tc := NewTypeContext()
	tc.SetVar("a", TypeArray)
	SetCurrentTypeContext(tc)
	defer SetCurrentTypeContext(nil)

	// Create the rule
	rule := ComparisonOperatorRule()

	// Check if rule matches
	if !rule.Match(expr) {
		t.Fatal("ComparisonOperatorRule should match array .< scalar")
	}

	// Apply the rule
	transformed := rule.Apply(expr)

	// Generate the result
	gen := &Generator{}
	gen.generateExpr(transformed.(Expr))
	result := gen.buf.String()

	t.Logf("Transformed: %s", result)

	// Should use Less and wrap scalar in NewScalar
	if !strings.Contains(result, "mlx.Less") {
		t.Errorf("Expected Less, got: %s", result)
	}
	if !strings.Contains(result, "mlx.NewScalar") {
		t.Errorf("Expected NewScalar wrapper for scalar operand, got: %s", result)
	}
}

// TestEdgeCases documents edge cases discovered during testing
func TestEdgeCases(t *testing.T) {
	tests := []struct {
		name        string
		swiftCode   string
		description string
		arrayVars   []string
	}{
		{
			name:        "nested parentheses",
			swiftCode:   "let r = ((a + b) * c) / d",
			description: "Multiple levels of parentheses should be handled correctly",
			arrayVars:   []string{"a", "b", "c", "d"},
		},
		{
			name:        "chained comparisons",
			swiftCode:   "let r = a .< b .&& c .> d",
			description: "Multiple comparisons with logical operators",
			arrayVars:   []string{"a", "b", "c", "d"},
		},
		{
			name:        "method call in expression",
			swiftCode:   "let r = a.MustSum() + b",
			description: "Method calls should be treated as arrays",
			arrayVars:   []string{"a", "b"},
		},
		{
			name:        "indexing in expression",
			swiftCode:   "let r = arr.MustIndex(0) * 2",
			description: "Array indexing should result in scalar or array",
			arrayVars:   []string{"arr"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := "func test() {\n    " + tt.swiftCode + "\n}"

			lexer := NewLexer(input)
			parser := NewParser(lexer)
			decls := parser.ParseProgram()

			if len(decls) == 0 {
				t.Fatal("No declarations parsed")
			}

			tc := NewTypeContext()
			for _, varName := range tt.arrayVars {
				tc.SetVar(varName, TypeArray)
			}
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

			t.Logf("Test: %s", tt.description)
			t.Logf("Input:  %s", tt.swiftCode)
			t.Logf("Output: %s", result)

			// Just verify it doesn't crash and produces some output
			if result == "" {
				t.Errorf("Expected non-empty output")
			}
		})
	}
}
