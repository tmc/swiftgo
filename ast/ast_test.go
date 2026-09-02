package ast

import (
	"fmt"
	"strings"
	"testing"
)

func TestASTPipeline(t *testing.T) {
	input := `
func testComplexStructures() {
    let x = 1; let y = 2
    if x > 0 { print("positive") } else { print("negative") }

    let z = [
        1,
        2,
        3
    ]

    let dict = ["key": "value", "key2": "value2"]

    // Nested function calls
    let result = complex(add(1, 2), multiply(3, 4))
}
`

	// 1. Lex
	lexer := NewLexer(input)

	// 2. Parse
	parser := NewParser(lexer)
	decls := parser.ParseProgram()

	// 3. Transform
	transformer := &Transformer{
		Visit: func(n Node) Node {
			// Example transformation: Replace "print" with "fmt.Println"
			if call, ok := n.(*CallExpr); ok {
				if ident, ok := call.Fun.(*Identifier); ok {
					if ident.Name == "print" {
						ident.Name = "fmt.Println"
					}
				}
			}
			return n
		},
	}

	var transformedDecls []Decl
	for _, d := range decls {
		if res := transformer.Walk(d); res != nil {
			transformedDecls = append(transformedDecls, res.(Decl))
		}
	}

	// 4. Generate
	gen := &Generator{}

	var output strings.Builder
	for _, d := range transformedDecls {
		if fd, ok := d.(*FuncDecl); ok {
			gen.generateFuncDecl(fd)
			output.WriteString(gen.buf.String())
			gen.buf.Reset()
		}
	}

	generated := output.String()
	fmt.Println("Generated Code:")
	fmt.Println(generated)

	expectedContains := []string{
		"fmt.Println(\"positive\")",
		"z := []int{1, 2, 3}",
		"dict := map[string]string{\"key\": \"value\", \"key2\": \"value2\"}",
	}

	for _, exp := range expectedContains {
		if !strings.Contains(generated, exp) {
			t.Errorf("Expected output to contain %q", exp)
		}
	}
}

func TestOptionalTests(t *testing.T) {
	input := `
import Foundation
import MLX
import XCTest

class OptionalTests: XCTestCase {
    func testOptionalVar() {
        var value: String? = nil
        value = "hello"
        XCTAssertNotNil(value)
    }
}
`
	lexer := NewLexer(input)
	parser := NewParser(lexer)
	decls := parser.ParseProgram()

	// Type mapping rule
	typeRule := Rule{
		Name: "Type mapping",
		Match: func(n Node) bool {
			id, ok := n.(*Identifier)
			return ok && (id.Name == "String")
		},
		Apply: func(n Node) Node {
			return &Identifier{Name: "string"}
		},
	}

	rules := []Rule{typeRule}

	var transformedDecls []Decl
	for _, d := range decls {
		res := ApplyRules(d, rules)
		if res != nil {
			transformedDecls = append(transformedDecls, res.(Decl))
		}
	}

	gen := &Generator{}
	var output strings.Builder
	for _, d := range transformedDecls {
		gen.generateDecl(d)
		output.WriteString(gen.buf.String())
		output.WriteString("\n")
		gen.buf.Reset()
	}

	generated := output.String()
	fmt.Println("Generated OptionalTests Code:")
	fmt.Println(generated)

	expectedContains := []string{
		"import \"Foundation\"",
		"type OptionalTests struct",      // Now generates struct instead of comment
		"NewOptionalTests := func() *OptionalTests", // Constructor function
	}

	for _, exp := range expectedContains {
		if !strings.Contains(generated, exp) {
			t.Errorf("Expected output to contain %q", exp)
		}
	}
}

func TestMLXRules(t *testing.T) {
	input := `
func testMLXRules() {
    MLXRandom.seed(123)
    let z = zeros([2, 3])
}
`
	lexer := NewLexer(input)
	parser := NewParser(lexer)
	decls := parser.ParseProgram()

	rules := GetMLXRules()

	var transformedDecls []Decl
	for _, d := range decls {
		res := ApplyRules(d, rules)
		if res != nil {
			transformedDecls = append(transformedDecls, res.(Decl))
		}
	}

	gen := &Generator{}
	var output strings.Builder
	for _, d := range transformedDecls {
		if fd, ok := d.(*FuncDecl); ok {
			gen.generateFuncDecl(fd)
			output.WriteString(gen.buf.String())
			gen.buf.Reset()
		}
	}

	generated := output.String()
	fmt.Println("Generated MLX Code:")
	fmt.Println(generated)

	expectedContains := []string{
		"_ = random.Seed(123)",
		"z := mlx.Zeros([]int{2, 3}, mlx.Float32)",
	}

	for _, exp := range expectedContains {
		if !strings.Contains(generated, exp) {
			t.Errorf("Expected output to contain %q", exp)
		}
	}
}
