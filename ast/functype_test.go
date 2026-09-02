package ast

import (
	"strings"
	"testing"
)

func TestFuncTypeParsing(t *testing.T) {
	// Test that func types are being parsed correctly
	testCases := []struct {
		input string
	}{
		{"let f: ([MLXArray]) -> [MLXArray]"},
		{"let g: (Int, Float) -> String"},
	}

	for _, tc := range testCases {
		t.Run(tc.input, func(t *testing.T) {
			lexer := NewLexer(tc.input)
			parser := NewParser(lexer)
			decls := parser.ParseProgram()

			if len(decls) == 0 {
				t.Fatal("No declarations parsed")
			}

			vd, ok := decls[0].(*VarDecl)
			if !ok {
				t.Fatalf("Expected VarDecl, got %T", decls[0])
			}

			t.Logf("VarDecl: Tok=%q Name=%q Type=%T Value=%T", vd.Tok, vd.Name.Name, vd.Type, vd.Value)
			if vd.Type != nil {
				t.Logf("  Type: %#v", vd.Type)
			}
		})
	}
}

func TestFuncTypeTransformation(t *testing.T) {
	// Test Swift function type parsing and generation
	testCases := []struct {
		input    string
		contains string // expected substring in output
	}{
		{"let f: ([MLXArray]) -> [MLXArray]", "func([]*mlx.Array) []*mlx.Array"},
		{"let g: (Int, Float) -> String", "func(int, float32) string"}, // Swift types -> Go types
		{"let h: ([MLXArray], Int) -> MLXArray", "func([]*mlx.Array, int) *mlx.Array"},
		{"let callback: () -> Void", "func()"},
		{"let transform: (MLXArray) -> MLXArray", "func(*mlx.Array) *mlx.Array"},
		{"let nested: (Int) -> ((MLXArray, MLXArray), MLXArray?)", "func(int) (*mlx.Array, *mlx.Array, *mlx.Array)"},
	}

	for _, tc := range testCases {
		t.Run(tc.input, func(t *testing.T) {
			lexer := NewLexer(tc.input)
			parser := NewParser(lexer)
			decls := parser.ParseProgram()

			if len(decls) == 0 {
				t.Fatal("No declarations parsed")
			}

			// Apply all registered rules
			for i, d := range decls {
				decls[i] = ApplyRules(d, DefaultRules).(Decl)
			}

			gen := &Generator{}
			for _, d := range decls {
				gen.generateDecl(d)
			}
			result := gen.buf.String()
			t.Logf("Input: %s", tc.input)
			t.Logf("Output: %s", result)

			if !strings.Contains(result, tc.contains) {
				t.Errorf("Expected output to contain %q, got: %s", tc.contains, result)
			}
		})
	}
}

func TestSliceTypeTransformation(t *testing.T) {
	testCases := []struct {
		input    string
		contains string
	}{
		{"let arr: [MLXArray]", "[]*mlx.Array"},
		{"let arr: [Int]", "[]int"},       // Int -> int via mapType
		{"let arr: [String]", "[]string"}, // String -> string via mapType
	}

	for _, tc := range testCases {
		t.Run(tc.input, func(t *testing.T) {
			lexer := NewLexer(tc.input)
			parser := NewParser(lexer)
			decls := parser.ParseProgram()

			if len(decls) == 0 {
				t.Fatal("No declarations parsed")
			}

			// Apply all registered rules
			for i, d := range decls {
				decls[i] = ApplyRules(d, DefaultRules).(Decl)
			}

			gen := &Generator{}
			for _, d := range decls {
				gen.generateDecl(d)
			}
			result := gen.buf.String()
			t.Logf("Input: %s", tc.input)
			t.Logf("Output: %s", result)

			if !strings.Contains(result, tc.contains) {
				t.Errorf("Expected output to contain %q, got: %s", tc.contains, result)
			}
		})
	}
}

// TestMLXArrayScalarConstruction verifies that MLXArray scalar constructor calls
// become mlx.NewArrayFromScalar to create true scalars (shape []), not 1D arrays
func TestMLXArrayScalarConstruction(t *testing.T) {
	testCases := []struct {
		input         string
		shouldHave    string
		shouldNotHave string
	}{
		// MLXArray(scalar) should become mlx.NewArrayFromScalar for true scalar shape []
		{"let x = MLXArray(10)", "mlx.NewArrayFromScalar(10, mlx.Int32)", "mlx.NewArray("},
		// Float literal should use Float64 dtype (default for literals)
		{"let x = MLXArray(3.14)", "mlx.NewArrayFromScalar(3.14, mlx.Float64)", "mlx.NewArray("},
		// Negative int
		{"let x = MLXArray(-5)", "mlx.NewArrayFromScalar(-5, mlx.Int32)", ""},
		// Negative float
		{"let x = MLXArray(-2.5)", "mlx.NewArrayFromScalar(-2.5, mlx.Float64)", ""},
	}

	for _, tc := range testCases {
		t.Run(tc.input, func(t *testing.T) {
			lexer := NewLexer(tc.input)
			parser := NewParser(lexer)
			decls := parser.ParseProgram()

			if len(decls) == 0 {
				t.Fatal("No declarations parsed")
			}

			// Apply all registered rules
			for i, d := range decls {
				decls[i] = ApplyRules(d, DefaultRules).(Decl)
			}

			gen := &Generator{}
			for _, d := range decls {
				gen.generateDecl(d)
			}
			result := gen.buf.String()
			t.Logf("Input: %s", tc.input)
			t.Logf("Output: %s", result)

			if !strings.Contains(result, tc.shouldHave) {
				t.Errorf("Expected output to contain %q, got: %s", tc.shouldHave, result)
			}
			if tc.shouldNotHave != "" && strings.Contains(result, tc.shouldNotHave) {
				t.Errorf("Expected output NOT to contain %q, got: %s", tc.shouldNotHave, result)
			}
		})
	}
}
