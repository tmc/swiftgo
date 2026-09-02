package ast

import (
	"strings"
	"testing"
)

func TestMultiLineStringParsing(t *testing.T) {
	input := `let source = """
uint elem = thread_position_in_grid.x;
out1[elem] = a[elem];
"""`
	
	lexer := NewLexer(input)
	parser := NewParser(lexer)
	decls := parser.ParseProgram()
	
	if len(decls) == 0 {
		t.Fatal("No declarations parsed")
	}
	
	vd, ok := decls[0].(*VarDecl)
	if !ok {
		t.Fatalf("Expected VarDecl, got %T", decls[0])
	}
	
	t.Logf("VarDecl: Name=%s Type=%T Value=%T", vd.Name.Name, vd.Type, vd.Value)
	
	lit, ok := vd.Value.(*BasicLit)
	if !ok {
		t.Fatalf("Expected BasicLit value, got %T", vd.Value)
	}
	
	t.Logf("BasicLit: Kind=%s Value=%s", lit.Kind, lit.Value)
	
	if lit.Kind != "STRING" {
		t.Errorf("Expected STRING kind, got %s", lit.Kind)
	}
	
	if !strings.HasPrefix(lit.Value, "MULTILINE:") {
		t.Errorf("Expected MULTILINE prefix, got: %s", lit.Value)
	}
	
	// Apply rules and generate
	for i, d := range decls {
		decls[i] = ApplyRules(d, DefaultRules).(Decl)
	}
	
	gen := &Generator{}
	for _, d := range decls {
		gen.generateDecl(d)
	}
	result := gen.buf.String()
	t.Logf("Generated: %s", result)
	
	// Should contain backtick string with dedented content
	if !strings.Contains(result, "`") || !strings.Contains(result, "uint elem") {
		t.Errorf("Expected backtick string with 'uint elem' in output, got: %s", result)
	}
}

func TestForInWithArrayLiteral(t *testing.T) {
	input := `func test() {
		for x in [63, 129, 400] {
			print(x)
		}
	}`
	
	lexer := NewLexer(input)
	parser := NewParser(lexer)
	decls := parser.ParseProgram()
	
	if len(decls) == 0 {
		t.Fatal("No declarations parsed")
	}
	
	fd, ok := decls[0].(*FuncDecl)
	if !ok {
		t.Fatalf("Expected FuncDecl, got %T", decls[0])
	}
	
	if fd.Body == nil || len(fd.Body.List) == 0 {
		t.Fatal("Expected function body with statements")
	}
	
	forStmt, ok := fd.Body.List[0].(*ForStmt)
	if !ok {
		t.Fatalf("Expected ForStmt, got %T", fd.Body.List[0])
	}
	
	t.Logf("ForStmt.Init: %T", forStmt.Init)
	t.Logf("ForStmt.In: %T", forStmt.In)
	
	// The In expression should be an ArrayLit
	arrLit, ok := forStmt.In.(*ArrayLit)
	if !ok {
		t.Fatalf("Expected ArrayLit for In, got %T: %#v", forStmt.In, forStmt.In)
	}
	
	if len(arrLit.Elements) != 3 {
		t.Errorf("Expected 3 elements, got %d", len(arrLit.Elements))
	}
	
	// Generate and check output
	gen := &Generator{}
	gen.generateForStmt(forStmt)
	result := gen.buf.String()
	t.Logf("Generated: %s", result)
	
	// Should contain range over the array
	if !strings.Contains(result, "range []int{63, 129, 400}") {
		t.Errorf("Expected 'range []int{63, 129, 400}' in output, got: %s", result)
	}
}

func TestNestedForInWithIdentifier(t *testing.T) {
	input := `func test() {
		let dTypes = [DType.float32, DType.float16]
		for SEQUENCE_LENGTH in [63, 129, 400] {
			for dtype in dTypes {
				let B = 2
			}
		}
	}`

	lexer := NewLexer(input)
	parser := NewParser(lexer)
	decls := parser.ParseProgram()

	if len(decls) == 0 {
		t.Fatal("No declarations parsed")
	}

	fd, ok := decls[0].(*FuncDecl)
	if !ok {
		t.Fatalf("Expected FuncDecl, got %T", decls[0])
	}

	if fd.Body == nil || len(fd.Body.List) < 2 {
		t.Fatalf("Expected function body with at least 2 statements, got %d", len(fd.Body.List))
	}

	// Second statement should be outer for loop
	outerFor, ok := fd.Body.List[1].(*ForStmt)
	if !ok {
		t.Fatalf("Expected outer ForStmt, got %T", fd.Body.List[1])
	}

	t.Logf("Outer ForStmt.Init: %T", outerFor.Init)
	t.Logf("Outer ForStmt.In: %T = %#v", outerFor.In, outerFor.In)

	// Check outer loop iterates over array literal
	if _, ok := outerFor.In.(*ArrayLit); !ok {
		t.Fatalf("Expected outer loop In to be ArrayLit, got %T", outerFor.In)
	}

	// Inner loop should iterate over identifier (dTypes)
	if outerFor.Body == nil || len(outerFor.Body.List) == 0 {
		t.Fatal("Expected outer loop body with statements")
	}

	innerFor, ok := outerFor.Body.List[0].(*ForStmt)
	if !ok {
		t.Fatalf("Expected inner ForStmt, got %T", outerFor.Body.List[0])
	}

	t.Logf("Inner ForStmt.Init: %T", innerFor.Init)
	t.Logf("Inner ForStmt.In: %T = %#v", innerFor.In, innerFor.In)

	// Inner loop should iterate over an identifier, not a call expression
	if id, ok := innerFor.In.(*Identifier); ok {
		if id.Name != "dTypes" {
			t.Errorf("Expected inner loop In to be 'dTypes', got '%s'", id.Name)
		}
	} else {
		t.Fatalf("Expected inner loop In to be Identifier, got %T", innerFor.In)
	}

	// Generate and verify output
	gen := &Generator{}
	gen.generateForStmt(outerFor)
	result := gen.buf.String()
	t.Logf("Generated:\n%s", result)

	// Should contain proper range over dTypes (identifier), not dTypes(func()...)
	if strings.Contains(result, "dTypes(func()") {
		t.Errorf("Should not have trailing closure syntax in for-in")
	}
	if !strings.Contains(result, "range dTypes") {
		t.Errorf("Expected 'range dTypes' in output, got: %s", result)
	}
}
