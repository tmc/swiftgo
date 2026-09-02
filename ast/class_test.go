package ast

import (
	"strings"
	"testing"
)

func TestParseClassWithInheritance(t *testing.T) {
	input := `class C: Module {
    var child = Linear(256, 256)
    var other = Sigmoid()
}`

	l := NewLexer(input)
	p := NewParser(l)
	stmts := p.ParseBody()

	if len(stmts) != 1 {
		t.Fatalf("expected 1 statement, got %d", len(stmts))
	}

	declStmt, ok := stmts[0].(*DeclStmt)
	if !ok {
		t.Fatalf("expected DeclStmt, got %T", stmts[0])
	}

	classDecl, ok := declStmt.Decl.(*ClassDecl)
	if !ok {
		t.Fatalf("expected ClassDecl, got %T", declStmt.Decl)
	}

	t.Logf("Class name: %s", classDecl.Name.Name)
	if classDecl.Inherit != nil {
		t.Logf("Inherits from: %s", classDecl.Inherit.Name)
	}

	if classDecl.Name.Name != "C" {
		t.Errorf("expected class name 'C', got %s", classDecl.Name.Name)
	}

	if classDecl.Inherit == nil {
		t.Error("expected inheritance, got nil")
	} else if classDecl.Inherit.Name != "Module" {
		t.Errorf("expected to inherit from 'Module', got %s", classDecl.Inherit.Name)
	}

	if len(classDecl.Members) != 2 {
		t.Fatalf("expected 2 members, got %d", len(classDecl.Members))
	}

	// Check each field
	for i, member := range classDecl.Members {
		vd, ok := member.(*VarDecl)
		if !ok {
			t.Errorf("member %d: expected VarDecl, got %T", i, member)
			continue
		}
		t.Logf("Field %d: %s", i, vd.Name.Name)
		if vd.Value != nil {
			if call, ok := vd.Value.(*CallExpr); ok {
				if id, ok := call.Fun.(*Identifier); ok {
					t.Logf("  Value is CallExpr with Fun.Name = %q", id.Name)
				}
			}
		}
	}
}

func TestParseClassWithModuleInfoAttribute(t *testing.T) {
	input := `class C: Module {
    @ModuleInfo
    var child = Linear(256, 256)
    var other = Sigmoid()
}`

	l := NewLexer(input)
	p := NewParser(l)
	stmts := p.ParseBody()

	if len(stmts) != 1 {
		t.Fatalf("expected 1 statement, got %d", len(stmts))
	}

	declStmt, ok := stmts[0].(*DeclStmt)
	if !ok {
		t.Fatalf("expected DeclStmt, got %T", stmts[0])
	}

	classDecl, ok := declStmt.Decl.(*ClassDecl)
	if !ok {
		t.Fatalf("expected ClassDecl, got %T", declStmt.Decl)
	}

	t.Logf("Class name: %s", classDecl.Name.Name)

	// Should still have 2 members (attribute is skipped)
	if len(classDecl.Members) != 2 {
		t.Errorf("expected 2 members (attribute should be skipped), got %d", len(classDecl.Members))
		for i, m := range classDecl.Members {
			t.Logf("  member %d: %T", i, m)
		}
	}
}

func TestInferGoTypeForNNLayers(t *testing.T) {
	tests := []struct {
		swiftInit string
		want      string
	}{
		{"Linear(256, 256)", "*nn.Linear"},
		{"Sigmoid()", "*nn.Sigmoid"},
		{"ReLU()", "*nn.ReLU"},
		{"GELU()", "*nn.GELU"},
		{"LayerNorm(10)", "*nn.LayerNorm"},
		{"Embedding(100, 128)", "*nn.Embedding"},
		{"Conv2d(3, 64, 3)", "*nn.Conv2d"},
		{"Dropout(0.1)", "*nn.Dropout"},
		{"QuantizedLinear(256, 256)", "*nn.QuantizedLinear"},
		{"CustomClass()", "*CustomClass"},
		{"nn.NewLinear(256, 256)", "*nn.Linear"},
		{"nn.NewSigmoid()", "*nn.Sigmoid"},
		// NewX() constructor should strip New prefix for type
		{"NewC()", "*C"},
		{"NewFeedForward()", "*FeedForward"},
	}

	for _, tt := range tests {
		t.Run(tt.swiftInit, func(t *testing.T) {
			// Parse as a var declaration to get the expression
			input := "let x = " + tt.swiftInit
			l := NewLexer(input)
			p := NewParser(l)
			stmts := p.ParseBody()

			if len(stmts) == 0 {
				t.Fatal("expected at least one statement")
			}

			declStmt, ok := stmts[0].(*DeclStmt)
			if !ok {
				t.Fatalf("expected DeclStmt, got %T", stmts[0])
			}
			varDecl, ok := declStmt.Decl.(*VarDecl)
			if !ok {
				t.Fatalf("expected VarDecl, got %T", declStmt.Decl)
			}

			got := inferGoType(varDecl.Value)
			t.Logf("inferGoType(%s) = %s", tt.swiftInit, got)

			if got != tt.want {
				t.Errorf("inferGoType(%s) = %s, want %s", tt.swiftInit, got, tt.want)
			}
		})
	}
}

func TestGenerateClassDecl(t *testing.T) {
	input := `class C: Module {
    @ModuleInfo
    var child = Linear(256, 256)
    var other = Sigmoid()
}`

	l := NewLexer(input)
	p := NewParser(l)
	stmts := p.ParseBody()

	g := &Generator{}
	output := g.Generate(stmts)

	t.Logf("Generated output:\n%s", output)

	// Check that the struct embeds BaseModule (pointer type)
	if !strings.Contains(output, "*nn.BaseModule") {
		t.Errorf("expected '*nn.BaseModule' pointer embedding in output")
	}

	// Check that the struct has correct field types with struct tags
	if !strings.Contains(output, "Child *nn.Linear") {
		t.Errorf("expected 'Child *nn.Linear' in output")
	}
	if !strings.Contains(output, "Other *nn.Sigmoid") {
		t.Errorf("expected 'Other *nn.Sigmoid' in output")
	}

	// Check struct tags use unified mlx:"name" format
	if !strings.Contains(output, "`mlx:\"child\"`") {
		t.Errorf("expected struct tag `mlx:\"child\"` in output")
	}
	if !strings.Contains(output, "`mlx:\"other\"`") {
		t.Errorf("expected struct tag `mlx:\"other\"` in output")
	}

	// Check constructor uses proper Go constructors
	if !strings.Contains(output, "nn.MustNewLinear(256, 256, true, nil)") {
		t.Errorf("expected 'nn.MustNewLinear(256, 256, true, nil)' in constructor")
	}
}

func TestGenerateClassDeclWithAttributeKeys(t *testing.T) {
	input := `class FeedForward: Module {
    @ModuleInfo(key: "feed_forward")
    var w1 = Linear(256, 256)
    @ParameterInfo(key: "weight")
    var weight: MLXArray
    var other = Sigmoid()
}`

	l := NewLexer(input)
	p := NewParser(l)
	stmts := p.ParseBody()

	g := &Generator{}
	output := g.Generate(stmts)

	t.Logf("Generated output:\n%s", output)

	// Check that @ModuleInfo(key: "feed_forward") extracts the key
	if !strings.Contains(output, "`mlx:\"feed_forward\"`") {
		t.Errorf("expected struct tag `mlx:\"feed_forward\"` from @ModuleInfo(key: ...)")
	}

	// Check that @ParameterInfo(key: "weight") extracts the key
	if !strings.Contains(output, "`mlx:\"weight\"`") {
		t.Errorf("expected struct tag `mlx:\"weight\"` from @ParameterInfo(key: ...)")
	}

	// Check that field without attribute uses lowercase field name
	if !strings.Contains(output, "`mlx:\"other\"`") {
		t.Errorf("expected struct tag `mlx:\"other\"` for unannotated field")
	}
}

func TestGenerateClassDeclWithTypeAnnotations(t *testing.T) {
	input := `class Test: Module {
    @ModuleInfo var c: Linear
    @ModuleInfo var d: Linear?
}`

	l := NewLexer(input)
	p := NewParser(l)
	stmts := p.ParseBody()

	g := &Generator{}
	output := g.Generate(stmts)

	t.Logf("Generated output:\n%s", output)

	// Check that Linear type annotation generates *nn.Linear
	if !strings.Contains(output, "C *nn.Linear") {
		t.Errorf("expected 'C *nn.Linear' for type annotation, got:\n%s", output)
	}

	// Check that Linear? optional type generates *nn.Linear (already a pointer)
	if !strings.Contains(output, "D *nn.Linear") {
		t.Errorf("expected 'D *nn.Linear' for optional type annotation, got:\n%s", output)
	}
}

func TestIsTypeCheckParsing(t *testing.T) {
	// Wrap in an if statement to parse as expression
	input := `if x is QuantizedLinear { }`

	l := NewLexer(input)
	p := NewParser(l)
	stmts := p.ParseBody()

	if len(stmts) == 0 {
		t.Fatal("expected at least one statement")
	}

	ifStmt, ok := stmts[0].(*IfStmt)
	if !ok {
		t.Fatalf("expected IfStmt, got %T", stmts[0])
	}

	t.Logf("Parsed condition: %T", ifStmt.Cond)

	bin, ok := ifStmt.Cond.(*BinaryExpr)
	if !ok {
		t.Fatalf("expected BinaryExpr, got %T", ifStmt.Cond)
	}

	t.Logf("BinaryExpr: Left=%T, Op=%s, Right=%T", bin.Left, bin.Op, bin.Right)

	if bin.Op != "is" {
		t.Errorf("expected op 'is', got %s", bin.Op)
	}

	leftID, ok := bin.Left.(*Identifier)
	if !ok {
		t.Errorf("expected Left to be Identifier, got %T", bin.Left)
	} else if leftID.Name != "x" {
		t.Errorf("expected left to be 'x', got %s", leftID.Name)
	}

	rightID, ok := bin.Right.(*Identifier)
	if !ok {
		t.Errorf("expected Right to be Identifier, got %T", bin.Right)
	} else if rightID.Name != "QuantizedLinear" {
		t.Errorf("expected right to be 'QuantizedLinear', got %s", rightID.Name)
	}
}

func TestIsTypeCheckTransformation(t *testing.T) {
	// Wrap in an if statement to parse as expression
	input := `if x is QuantizedLinear { }`

	l := NewLexer(input)
	p := NewParser(l)
	stmts := p.ParseBody()

	if len(stmts) == 0 {
		t.Fatal("expected at least one statement")
	}

	ifStmt, ok := stmts[0].(*IfStmt)
	if !ok {
		t.Fatalf("expected IfStmt, got %T", stmts[0])
	}

	expr := ifStmt.Cond

	// Apply the IsTypeCheckRule
	rules := GetMLXRules()
	var isRule Rule
	for _, r := range rules {
		if r.Name == "is type check" {
			isRule = r
			break
		}
	}

	if isRule.Name == "" {
		t.Fatal("IsTypeCheckRule not found in GetMLXRules()")
	}

	if !isRule.Match(expr) {
		t.Fatal("IsTypeCheckRule should match 'x is QuantizedLinear'")
	}

	result := isRule.Apply(expr)
	t.Logf("Transformed result: %T", result)

	call, ok := result.(*CallExpr)
	if !ok {
		t.Fatalf("expected CallExpr, got %T", result)
	}

	// The result should be an immediately-invoked function literal
	if _, ok := call.Fun.(*FuncLit); !ok {
		t.Errorf("expected FuncLit as Fun, got %T", call.Fun)
	}

	// Generate output
	stmt := &ExprStmt{X: call}
	g := &Generator{}
	output := g.Generate([]Stmt{stmt})
	t.Logf("Generated: %s", output)

	// Should generate: func() { _, ok := x.(*nn.QuantizedLinear); return ok }()
	if !strings.Contains(output, "*nn.QuantizedLinear") {
		t.Errorf("expected type assertion with '*nn.QuantizedLinear' in output, got: %s", output)
	}
	if !strings.Contains(output, "return ok") {
		t.Errorf("expected 'return ok' in output, got: %s", output)
	}
}

func TestQuantizeTransformation(t *testing.T) {
	// Parse as expression statement
	input := `let result = quantize(model: m)`

	l := NewLexer(input)
	p := NewParser(l)
	stmts := p.ParseBody()

	if len(stmts) == 0 {
		t.Fatal("expected at least one statement")
	}

	declStmt, ok := stmts[0].(*DeclStmt)
	if !ok {
		t.Fatalf("expected DeclStmt, got %T", stmts[0])
	}
	varDecl, ok := declStmt.Decl.(*VarDecl)
	if !ok {
		t.Fatalf("expected VarDecl, got %T", declStmt.Decl)
	}

	expr := varDecl.Value

	// Apply the QuantizeRule
	rules := GetMLXRules()
	var quantizeRule Rule
	for _, r := range rules {
		if r.Name == "quantize to nn.Quantize" {
			quantizeRule = r
			break
		}
	}

	if quantizeRule.Name == "" {
		t.Fatal("QuantizeRule not found in GetMLXRules()")
	}

	if !quantizeRule.Match(expr) {
		t.Fatal("QuantizeRule should match 'quantize(model: m)'")
	}

	result := quantizeRule.Apply(expr)
	t.Logf("Transformed result: %T", result)

	call, ok := result.(*CallExpr)
	if !ok {
		t.Fatalf("expected CallExpr, got %T", result)
	}

	// Generate output
	stmt := &ExprStmt{X: call}
	g := &Generator{}
	output := g.Generate([]Stmt{stmt})
	t.Logf("Generated: %s", output)

	if !strings.Contains(output, "nn.Quantize(m, nil)") {
		t.Errorf("expected 'nn.Quantize(m, nil)' in output, got: %s", output)
	}
}

func TestDeviceConstructorRule(t *testing.T) {
	input := `let d = Device(gpu, index: 3)`

	l := NewLexer(input)
	p := NewParser(l)
	stmts := p.ParseBody()

	if len(stmts) == 0 {
		t.Fatal("expected at least one statement")
	}

	declStmt, ok := stmts[0].(*DeclStmt)
	if !ok {
		t.Fatalf("expected DeclStmt, got %T", stmts[0])
	}
	varDecl, ok := declStmt.Decl.(*VarDecl)
	if !ok {
		t.Fatalf("expected VarDecl, got %T", declStmt.Decl)
	}

	// Find and apply DeviceConstructorRule
	rules := GetMLXRules()
	var deviceRule Rule
	for _, r := range rules {
		if r.Name == "Device constructor" {
			deviceRule = r
			break
		}
	}

	if deviceRule.Name == "" {
		t.Fatal("DeviceConstructorRule not found")
	}

	if !deviceRule.Match(varDecl.Value) {
		t.Fatal("DeviceConstructorRule should match Device(gpu, index: 3)")
	}

	result := deviceRule.Apply(varDecl.Value)

	// Generate output
	stmt := &ExprStmt{X: result.(Expr)}
	g := &Generator{}
	output := g.Generate([]Stmt{stmt})
	t.Logf("Generated: %s", output)

	if !strings.Contains(output, "mlx.NewDevice(mlx.GPU, 3)") {
		t.Errorf("expected 'mlx.NewDevice(mlx.GPU, 3)' in output, got: %s", output)
	}
}

func TestDeviceStaticPropertyRule(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"let d = Device.gpu", "mlx.GPUDevice"},
		{"let d = Device.cpu", "mlx.CPUDevice"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			l := NewLexer(tt.input)
			p := NewParser(l)
			stmts := p.ParseBody()

			if len(stmts) == 0 {
				t.Fatal("expected at least one statement")
			}

			declStmt := stmts[0].(*DeclStmt)
			varDecl := declStmt.Decl.(*VarDecl)

			// Find DeviceStaticPropertyRule
			rules := GetMLXRules()
			var rule Rule
			for _, r := range rules {
				if r.Name == "Device static properties" {
					rule = r
					break
				}
			}

			if !rule.Match(varDecl.Value) {
				t.Fatalf("Rule should match %s", tt.input)
			}

			result := rule.Apply(varDecl.Value)

			stmt := &ExprStmt{X: result.(Expr)}
			g := &Generator{}
			output := strings.TrimSpace(g.Generate([]Stmt{stmt}))
			t.Logf("Generated: %s", output)

			if output != tt.want {
				t.Errorf("got %s, want %s", output, tt.want)
			}
		})
	}
}

func TestDeviceDefaultDeviceRule(t *testing.T) {
	input := `let d = Device.defaultDevice()`

	l := NewLexer(input)
	p := NewParser(l)
	stmts := p.ParseBody()

	if len(stmts) == 0 {
		t.Fatal("expected at least one statement")
	}

	declStmt := stmts[0].(*DeclStmt)
	varDecl := declStmt.Decl.(*VarDecl)

	// Find DeviceDefaultDeviceRule
	rules := GetMLXRules()
	var rule Rule
	for _, r := range rules {
		if r.Name == "Device.defaultDevice()" {
			rule = r
			break
		}
	}

	if !rule.Match(varDecl.Value) {
		t.Fatal("Rule should match Device.defaultDevice()")
	}

	result := rule.Apply(varDecl.Value)

	stmt := &ExprStmt{X: result.(Expr)}
	g := &Generator{}
	output := strings.TrimSpace(g.Generate([]Stmt{stmt}))
	t.Logf("Generated: %s", output)

	if output != "mlx.DefaultDevice()" {
		t.Errorf("got %s, want mlx.DefaultDevice()", output)
	}
}

func TestMultiLabeledSubscriptParsing(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{
			input: `let x = a[stride: -1, axis: 0]`,
			want:  "strideSlice", // Updated: A0D1's stride helper implementation
		},
		{
			input: `let x = a[from: 1, stride: 2, axis: 0]`,
			want:  "strideSliceFrom", // Updated: A0D1's stride helper implementation
		},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			l := NewLexer(tt.input)
			p := NewParser(l)
			stmts := p.ParseBody()

			if len(stmts) == 0 {
				t.Fatal("expected at least one statement")
			}

			declStmt, ok := stmts[0].(*DeclStmt)
			if !ok {
				t.Fatalf("expected DeclStmt, got %T", stmts[0])
			}
			varDecl, ok := declStmt.Decl.(*VarDecl)
			if !ok {
				t.Fatalf("expected VarDecl, got %T", declStmt.Decl)
			}

			// Check that it parsed as MultiLabeledIndexExpr
			multi, ok := varDecl.Value.(*MultiLabeledIndexExpr)
			if !ok {
				t.Fatalf("expected MultiLabeledIndexExpr, got %T", varDecl.Value)
			}

			t.Logf("Parsed MultiLabeledIndexExpr with %d args", len(multi.Args))
			for i, arg := range multi.Args {
				t.Logf("  Arg %d: %s", i, arg.Label)
			}

			// Generate and check output
			g := &Generator{}
			output := g.Generate(stmts)
			t.Logf("Generated: %s", output)

			if !strings.Contains(output, tt.want) {
				t.Errorf("expected %q in output, got: %s", tt.want, output)
			}
		})
	}
}

func TestFieldCapitalization(t *testing.T) {
	// Test that m.Module.child becomes m.Module.Child
	input := `m.Module.child = x`

	l := NewLexer(input)
	p := NewParser(l)
	stmts := p.ParseBody()

	g := &Generator{}
	output := g.Generate(stmts)

	t.Logf("Generated output: %s", output)

	if !strings.Contains(output, "m.Module.Child") {
		t.Errorf("expected 'm.Module.Child' but got: %s", output)
	}
}

