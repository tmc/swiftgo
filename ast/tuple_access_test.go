package ast

import (
    "strings"
    "testing"
)

func TestTupleAccessTransform(t *testing.T) {
    code := `x.shape.0`
    lexer := NewLexer(code)
    parser := NewParser(lexer)
    stmts := parser.ParseBody()

    if len(stmts) == 0 {
        t.Fatal("No statements parsed")
    }

    // Apply rules
    transformed := ApplyRules(&BlockStmt{List: stmts}, DefaultRules)

    // Generate code
    gen := &Generator{}
    output := gen.Generate(transformed.(*BlockStmt).List)

    t.Logf("Transformed output: %s", output)

    // Should produce x.Shape().MustIndex(0) not x.Shape().0
    // MustIndex is correct for MLX arrays since shape returns *mlx.Array
    if strings.Contains(output, ".0") {
        t.Error("Output still contains .0, should be [0] or MustIndex(0)")
    }
    // Accept either [0] (for primitive slices) or MustIndex(0) (for MLX arrays)
    if !strings.Contains(output, "[0]") && !strings.Contains(output, "MustIndex(0)") {
        t.Error("Output should contain [0] or MustIndex(0)")
    }
}

func TestSliceMapClosureParam(t *testing.T) {
    code := `items.map { $0.0 }`
    lexer := NewLexer(code)
    parser := NewParser(lexer)
    stmts := parser.ParseBody()

    if len(stmts) == 0 {
        t.Fatal("No statements parsed")
    }

    // Apply rules
    transformed := ApplyRules(&BlockStmt{List: stmts}, DefaultRules)

    // Generate code
    gen := &Generator{}
    output := gen.Generate(transformed.(*BlockStmt).List)

    // Should not contain $0 - should be replaced with x
    if strings.Contains(output, "$0") {
        t.Errorf("Output still contains $0, should be replaced. Got: %s", output)
    }
    // Should not have bare .0 tuple access (should be transformed to indexing)
    if strings.Contains(output, ".0") && !strings.Contains(output, "MustIndex(0)") {
        t.Errorf("Output still contains untransformed .0. Got: %s", output)
    }
}
