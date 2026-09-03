package swiftgo

import (
	"regexp"
	"strings"

	"github.com/tmc/swiftgo/ast"
)

// Translator converts Swift code to Go code using AST.
type Translator struct {
	// scalarVars are variable names known to be scalar types (Float, Int, etc.)
	scalarVars map[string]bool
	// arrayVars are variable names known to be array types (MLXArray, etc.)
	arrayVars map[string]bool
}

// NewTranslator creates a new translator.
func NewTranslator() *Translator {
	return &Translator{
		scalarVars: make(map[string]bool),
		arrayVars:  make(map[string]bool),
	}
}

// SetScalarVar marks a variable name as having a scalar type.
// This helps the translator correctly wrap scalar values with mlx.NewScalar()
// when they're used in expressions with MLX arrays.
func (t *Translator) SetScalarVar(name string) {
	t.scalarVars[name] = true
}

// SetScalarVars marks multiple variable names as having scalar types.
func (t *Translator) SetScalarVars(names []string) {
	for _, name := range names {
		t.scalarVars[name] = true
	}
}

// SetArrayVar marks a variable name as having an array type (MLXArray).
// This prevents the translator from incorrectly wrapping array variables with mlx.NewScalar().
func (t *Translator) SetArrayVar(name string) {
	t.arrayVars[name] = true
}

// SetArrayVars marks multiple variable names as having array types.
func (t *Translator) SetArrayVars(names []string) {
	for _, name := range names {
		t.arrayVars[name] = true
	}
}

// preprocessSwift transforms Swift patterns the parser can't handle
func preprocessSwift(body string) string {
	// Transform "for (i, v) in x.enumerated()" to "for i__TUPLE__v in [x]"
	// This encodes tuple patterns AND removes .enumerated() in one step
	// Go's range naturally provides (index, value) so we just need to decode the tuple
	// Note: Use ${1}, ${2}, ${3} because $1_ gets interpreted as group "$1_"
	// IMPORTANT: Wrap collection in [...] to prevent parser treating { as trailing closure
	// (ArrayLit is NOT callable, so parser won't consume the { as trailing closure)
	// Generator will unwrap the single-element array wrapper
	enumeratedForPattern := regexp.MustCompile(`for\s+\((\w+)\s*,\s*(\w+)\)\s+in\s+(\w+(?:\.\w+)*)\.enumerated\(\)\s*\{`)
	body = enumeratedForPattern.ReplaceAllString(body, "for ${1}__TUPLE__${2} in [${3}] {")

	// Also handle non-enumerated tuple patterns: for (i, v) in x {
	// Wrap collection to break trailing closure ambiguity
	tupleForPattern := regexp.MustCompile(`for\s+\((\w+)\s*,\s*(\w+)\)\s+in\s+(\w+(?:\.\w+)*)\s*\{`)
	body = tupleForPattern.ReplaceAllString(body, "for ${1}__TUPLE__${2} in [${3}] {")

	// Remove XCTest diagnostic parameters that cause parser issues and garbage generation
	// e.g. ", file: StaticString = #filePath, line: UInt = #line"
	// Match both parameter orderings and variations
	diagnosticParamsPattern := regexp.MustCompile(`,\s*(?:file|line):\s*(?:StaticString|UInt)\s*=\s*#(?:filePath|file|line)(?:\s*,\s*(?:file|line):\s*(?:StaticString|UInt)\s*=\s*#(?:filePath|file|line))*`)
	body = diagnosticParamsPattern.ReplaceAllString(body, "")

	// Rewrite Range operators inside array literals to avoid parser ambiguity
	// 0... -> RangeFrom(0)   (also handles (-3)... → RangeFrom(-3))
	rangeFromPattern := regexp.MustCompile(`(\b\d+)\.\.\.`)
	body = rangeFromPattern.ReplaceAllString(body, "RangeFrom($1)")
	// Handle parenthesized expressions before ...: (-3)... → RangeFrom(-3)
	parenRangeFromPattern := regexp.MustCompile(`\((-?\d+)\)\.\.\.`)
	body = parenRangeFromPattern.ReplaceAllString(body, "RangeFrom($1)")

	// ...2 -> RangeTo(2)
	rangeToPattern := regexp.MustCompile(`\.\.\.(\b\d+)`)
	body = rangeToPattern.ReplaceAllString(body, "RangeTo($1)")

	// while -> for
	// Simple text replacement is risky but effective for basic loops
	// Note: We use \b to match whole word
	body = regexp.MustCompile(`\bwhile\b`).ReplaceAllString(body, "for")

	// try -> empty
	body = regexp.MustCompile(`\btry\b`).ReplaceAllString(body, "")

	// ?? -> DefaultIfNil(a, b)
	// Matches: identifier ?? literal/identifier
	// This is a heuristic.
	coalescePattern := regexp.MustCompile(`(\w+)\s*\?\?\s*(\w+)`)
	body = coalescePattern.ReplaceAllString(body, "DefaultIfNil($1, $2)")

	// Ranges in subscripts
	// [..<x] -> [:x]
	body = strings.ReplaceAll(body, "[..<", "[:")
	// [x...] -> [x:] for identifier-based postfix ranges (e.g. y[prefillStepSize...])
	// Use regex to only match word chars before ...] (not ) which is handled by parenRangeFromPattern above)
	rangeFromSubscriptPattern := regexp.MustCompile(`(\w)\.\.\.(\])`)
	body = rangeFromSubscriptPattern.ReplaceAllString(body, "$1:$2")

	// Handle type annotations with ? (e.g. var x: Type? = nil)
	// We strip the type for now to let Go infer or use interface{}
	// var name: Type? = nil -> var name = nil
	body = regexp.MustCompile(`var\s+(\w+)\s*:\s*[A-Z]\w+(?:\.[A-Z]\w+)*\?`).ReplaceAllString(body, "var $1")

	return body
}

// TranslateBody translates a Swift code block to Go.
func (t *Translator) TranslateBody(body string) string {
	// 0. Preprocess Swift patterns
	body = preprocessSwift(body)

	// 1. Lex & Parse
	l := ast.NewLexer(body)
	p := ast.NewParser(l)
	stmts := p.ParseBody()

	// 1.5. Collect class names for later transformation
	classNames := collectClassNames(stmts)

	// 2. Transform with shared type context across all statements
	typeCtx := ast.NewTypeContext()

	// Pre-populate scalar variable types from hints
	for name := range t.scalarVars {
		typeCtx.SetVar(name, ast.TypeScalar)
	}

	// Pre-populate array variable types from hints
	for name := range t.arrayVars {
		typeCtx.SetVar(name, ast.TypeArray)
	}
	var activeStmts []ast.Stmt
	for _, stmt := range stmts {
		// Apply default rules with type context
		res := ast.ApplyRulesWithTypes(stmt, ast.DefaultRules, typeCtx)

		// Handle nil result (removal)
		if res == nil {
			continue
		}

		// Type assertion back to Stmt
		if s, ok := res.(ast.Stmt); ok {
			activeStmts = append(activeStmts, s)
		} else if decl, ok := res.(ast.Decl); ok {
			activeStmts = append(activeStmts, &ast.DeclStmt{Decl: decl})
		} else {
			// Should be Stmt
			if node, ok := res.(ast.Node); ok {
				// Try to wrap in ExprStmt if it's an Expr?
				if expr, ok := node.(ast.Expr); ok {
					activeStmts = append(activeStmts, &ast.ExprStmt{X: expr})
				}
			}
		}
	}

	// 2.5. Transform class instantiation and property access
	if len(classNames) > 0 {
		activeStmts = transformClassUsage(activeStmts, classNames)
	}

	// 3. Generate (with type context still active for type inference during code gen)
	ast.SetCurrentTypeContext(typeCtx)
	defer ast.SetCurrentTypeContext(nil)
	g := &ast.Generator{}
	return g.Generate(activeStmts)
}

// TranslateFuncBody translates a Swift code block to Go within a function context.
// This allows proper error handling generation using the specified return types.
// returnTypes should be a comma-separated string of Go types (e.g. "*mlx.Array, *mlx.Array").
func (t *Translator) TranslateFuncBody(body string, returnTypes string) string {
	// 0. Preprocess Swift patterns
	body = preprocessSwift(body)

	// 1. Lex & Parse
	l := ast.NewLexer(body)
	p := ast.NewParser(l)
	stmts := p.ParseBody()

	// 2. Wrap in synthetic FuncDecl
	funcDecl := &ast.FuncDecl{
		Name:       &ast.Identifier{Name: "synthetic_wrapper"},
		Body:       &ast.BlockStmt{List: stmts},
		Throws:     true,
		ReturnType: returnTypes, // e.g. "*mlx.Array, *mlx.Array"
	}

	// 3. Transform
	typeCtx := ast.NewTypeContext()
	for name := range t.scalarVars {
		typeCtx.SetVar(name, ast.TypeScalar)
	}
	for name := range t.arrayVars {
		typeCtx.SetVar(name, ast.TypeArray)
	}

	// Apply rules to the FuncDecl
	res := ast.ApplyRulesWithTypes(funcDecl, ast.DefaultRules, typeCtx)

	// 4. Generate
	ast.SetCurrentTypeContext(typeCtx)
	defer ast.SetCurrentTypeContext(nil)
	g := &ast.Generator{}

	// We wrap the result decl (which is likely the FuncDecl) in a DeclStmt
	// because Generate expects []Stmt
	var fullOutput string
	if decl, ok := res.(ast.Decl); ok {
		fullOutput = g.Generate([]ast.Stmt{&ast.DeclStmt{Decl: decl}})
	} else {
		// Fallback if rule transformed Decl to Stmt? Unlikely for FuncDecl.
		return "// Error: Translation failed to produce FuncDecl"
	}

	// 5. Strip wrapper
	// Find first { and last }
	start := strings.Index(fullOutput, "{\n")
	if start == -1 {
		return fullOutput
	}
	end := strings.LastIndex(fullOutput, "}")
	if end == -1 {
		return fullOutput
	}

	// Return content between braces, trimmed
	return strings.TrimSpace(fullOutput[start+2 : end])
}

// collectClassNames extracts class names from ClassDecl statements
func collectClassNames(stmts []ast.Stmt) map[string]bool {
	names := make(map[string]bool)
	for _, stmt := range stmts {
		if ds, ok := stmt.(*ast.DeclStmt); ok {
			if cd, ok := ds.Decl.(*ast.ClassDecl); ok {
				names[cd.Name.Name] = true
			}
		}
	}
	return names
}

// transformClassUsage transforms M() to NewM() and m.x to m.X for defined classes
func transformClassUsage(stmts []ast.Stmt, classNames map[string]bool) []ast.Stmt {
	// Also track variables that are instances of classes
	classInstances := make(map[string]string) // varName -> className

	transformer := &ast.Transformer{
		Visit: func(n ast.Node) ast.Node {
			switch node := n.(type) {
			case *ast.VarDecl:
				// Track: let m = M() or let m = NewM()
				if call, ok := node.Value.(*ast.CallExpr); ok {
					if id, ok := call.Fun.(*ast.Identifier); ok {
						if classNames[id.Name] {
							classInstances[node.Name.Name] = id.Name
						}
					}
				}
			case *ast.CallExpr:
				// Transform M() to NewM() for class constructors
				if id, ok := node.Fun.(*ast.Identifier); ok {
					if classNames[id.Name] {
						return &ast.CallExpr{
							Fun:  &ast.Identifier{Name: "New" + id.Name},
							Args: node.Args,
						}
					}
				}
			case *ast.SelectorExpr:
				// Transform m.x to m.X for class instance property access
				if id, ok := node.X.(*ast.Identifier); ok {
					if _, isInstance := classInstances[id.Name]; isInstance {
						// Capitalize the selector
						selName := node.Sel.Name
						if len(selName) > 0 && selName[0] >= 'a' && selName[0] <= 'z' {
							capitalizedName := string(selName[0]-32) + selName[1:]
							return &ast.SelectorExpr{
								X:   node.X,
								Sel: &ast.Identifier{Name: capitalizedName},
							}
						}
					}
				}
			}
			return n
		},
	}

	var result []ast.Stmt
	for _, stmt := range stmts {
		// First pass: collect class instances from this statement
		collectInstancesFromStmt(stmt, classNames, classInstances)

		// Second pass: transform
		transformed := transformer.Walk(stmt)
		if transformed != nil {
			result = append(result, transformed.(ast.Stmt))
		} else {
			result = append(result, stmt)
		}
	}
	return result
}

// collectInstancesFromStmt collects class instance variable names from a statement
func collectInstancesFromStmt(stmt ast.Stmt, classNames map[string]bool, instances map[string]string) {
	switch s := stmt.(type) {
	case *ast.DeclStmt:
		if vd, ok := s.Decl.(*ast.VarDecl); ok {
			if call, ok := vd.Value.(*ast.CallExpr); ok {
				if id, ok := call.Fun.(*ast.Identifier); ok {
					if classNames[id.Name] {
						instances[vd.Name.Name] = id.Name
					}
				}
			}
		}
	}
}

// TranslateLine translates a single line (wrapper for TranslateBody).
func (t *Translator) TranslateLine(line string) string {
	return t.TranslateBody(line)
}

// PreprocessBlocks is a no-op as block handling is done via AST.
func (t *Translator) PreprocessBlocks(lines []string) []string {
	return lines
}

// TranslationResult contains both extracted classes and translated body.
type TranslationResult struct {
	// ExtractedClasses are class definitions found in the body.
	// These should be generated at package level.
	ExtractedClasses []*ast.ExtractedClass
	// Body is the translated Go code with classes removed.
	Body string
	// ClassNames maps original Swift class names to Go type names.
	ClassNames map[string]string
}

// TranslateBodyWithExtraction translates a Swift code block to Go,
// extracting inline class definitions for package-level generation.
// Use this for test bodies that may contain inline class definitions.
func (t *Translator) TranslateBodyWithExtraction(body string, testName string) *TranslationResult {
	// 0. Preprocess Swift patterns
	body = preprocessSwift(body)

	// 1. Lex & Parse
	l := ast.NewLexer(body)
	p := ast.NewParser(l)
	stmts := p.ParseBody()

	// 2. Extract inline class declarations
	extractedClasses, stmtsWithoutClasses := ast.ExtractClasses(stmts)

	// 3. Build class name mapping (original -> prefixed)
	classNames := make(map[string]string)
	for _, ec := range extractedClasses {
		// Prefix with test name to avoid conflicts
		prefix := testName + "_"
		ec.Prefix = prefix
		classNames[ec.Name] = prefix + ec.Name
	}

	// Also collect class names for transformation
	allClassNames := make(map[string]bool)
	for name := range classNames {
		allClassNames[name] = true
	}

	// 4. Transform with shared type context
	typeCtx := ast.NewTypeContext()

	// Pre-populate scalar variable types from hints
	for name := range t.scalarVars {
		typeCtx.SetVar(name, ast.TypeScalar)
	}
	for name := range t.arrayVars {
		typeCtx.SetVar(name, ast.TypeArray)
	}

	var activeStmts []ast.Stmt
	for _, stmt := range stmtsWithoutClasses {
		res := ast.ApplyRulesWithTypes(stmt, ast.DefaultRules, typeCtx)
		if res == nil {
			continue
		}
		if s, ok := res.(ast.Stmt); ok {
			activeStmts = append(activeStmts, s)
		} else if node, ok := res.(ast.Node); ok {
			if expr, ok := node.(ast.Expr); ok {
				activeStmts = append(activeStmts, &ast.ExprStmt{X: expr})
			}
		}
	}

	// 5. Transform class usage (with prefixed names)
	if len(classNames) > 0 {
		activeStmts = transformClassUsageWithPrefix(activeStmts, allClassNames, classNames)
	}

	// 6. Generate body without classes
	ast.SetCurrentTypeContext(typeCtx)
	defer ast.SetCurrentTypeContext(nil)
	g := &ast.Generator{}
	translatedBody := g.GenerateWithoutClasses(activeStmts)

	return &TranslationResult{
		ExtractedClasses: extractedClasses,
		Body:             translatedBody,
		ClassNames:       classNames,
	}
}

// transformClassUsageWithPrefix transforms M() to NewTestName_M() and m.x to m.X for defined classes
func transformClassUsageWithPrefix(stmts []ast.Stmt, classNames map[string]bool, prefixedNames map[string]string) []ast.Stmt {
	classInstances := make(map[string]string) // varName -> className

	transformer := &ast.Transformer{
		Visit: func(n ast.Node) ast.Node {
			switch node := n.(type) {
			case *ast.VarDecl:
				if call, ok := node.Value.(*ast.CallExpr); ok {
					if id, ok := call.Fun.(*ast.Identifier); ok {
						if classNames[id.Name] {
							classInstances[node.Name.Name] = id.Name
						}
					}
				}
			case *ast.CallExpr:
				if id, ok := node.Fun.(*ast.Identifier); ok {
					if classNames[id.Name] {
						prefixedName := prefixedNames[id.Name]
						return &ast.CallExpr{
							Fun:  &ast.Identifier{Name: "New" + prefixedName},
							Args: node.Args,
						}
					}
				}
			case *ast.SelectorExpr:
				if id, ok := node.X.(*ast.Identifier); ok {
					if _, isInstance := classInstances[id.Name]; isInstance {
						selName := node.Sel.Name
						if len(selName) > 0 && selName[0] >= 'a' && selName[0] <= 'z' {
							capitalizedName := string(selName[0]-32) + selName[1:]
							return &ast.SelectorExpr{
								X:   node.X,
								Sel: &ast.Identifier{Name: capitalizedName},
							}
						}
					}
				}
			}
			return n
		},
	}

	var result []ast.Stmt
	for _, stmt := range stmts {
		collectInstancesFromStmtWithPrefix(stmt, classNames, classInstances)
		transformed := transformer.Walk(stmt)
		if transformed != nil {
			result = append(result, transformed.(ast.Stmt))
		} else {
			result = append(result, stmt)
		}
	}
	return result
}

func collectInstancesFromStmtWithPrefix(stmt ast.Stmt, classNames map[string]bool, instances map[string]string) {
	switch s := stmt.(type) {
	case *ast.DeclStmt:
		if vd, ok := s.Decl.(*ast.VarDecl); ok {
			if call, ok := vd.Value.(*ast.CallExpr); ok {
				if id, ok := call.Fun.(*ast.Identifier); ok {
					if classNames[id.Name] {
						instances[vd.Name.Name] = id.Name
					}
				}
			}
		}
	}
}

// GeneratePackageLevelClasses generates Go code for extracted classes at package level.
func GeneratePackageLevelClasses(classes []*ast.ExtractedClass) string {
	var result string
	g := &ast.Generator{}
	for _, ec := range classes {
		result += g.GeneratePackageLevelClass(ec.Decl, ec.Prefix)
		result += "\n"
	}
	return result
}
