package ast

import (
	"bytes"
	"fmt"
	"strings"
)

type Generator struct {
	buf           bytes.Buffer
	paramScope    map[string]bool   // tracks function/closure parameter names to detect shadowing
	varRenames    map[string]string // tracks variable renames for shadowed variables (old -> new)
	TargetPackage string            // target Go package name (e.g., "nn") to avoid self-imports
}

// pushParams adds function/closure parameters to scope for shadowing detection.
func (g *Generator) pushParams(names []string) {
	if g.paramScope == nil {
		g.paramScope = make(map[string]bool)
	}
	for _, name := range names {
		g.paramScope[name] = true
	}
}

// clearParams removes all parameters and renames from scope.
func (g *Generator) clearParams() {
	g.paramScope = nil
	g.varRenames = nil
}

// unwrapParenExpr removes outer ParenExpr wrapper from an expression.
// Used to avoid double parens like mlx.To((-3)) when the inner expression
// already has parens from Swift's negative number syntax.
func unwrapParenExpr(e Expr) Expr {
	if paren, ok := e.(*ParenExpr); ok {
		return paren.X
	}
	return e
}

// isParam checks if a name is a current function/closure parameter.
func (g *Generator) isParam(name string) bool {
	return g.paramScope != nil && g.paramScope[name]
}

// addRename registers a variable rename for shadowing.
func (g *Generator) addRename(oldName, newName string) {
	if g.varRenames == nil {
		g.varRenames = make(map[string]string)
	}
	g.varRenames[oldName] = newName
}

// getRename returns the renamed variable name, or the original if not renamed.
func (g *Generator) getRename(name string) string {
	if g.varRenames != nil {
		if newName, ok := g.varRenames[name]; ok {
			return newName
		}
	}
	return name
}

// writeTypeNameWithNNPrefix writes a type name with nn. prefix if it's a known NN type.
// This is used when generating type assertions in if-let statements.
func (g *Generator) writeTypeNameWithNNPrefix(typeName string) {
	if isNNType(typeName) {
		g.buf.WriteString("nn.")
	}
	g.buf.WriteString(typeName)
}

// isArrayIndexPattern checks if the indices look like array variable names
// used for element-wise advanced indexing (i1, i2, rows, cols, etc.)
func (g *Generator) isArrayIndexPattern(indices []Expr) bool {
	arrayIndexNames := map[string]bool{
		"i1": true, "i2": true, "i3": true,
		"rows": true, "cols": true,
		"indices": true, "idx": true,
	}
	for _, idx := range indices {
		id, ok := idx.(*Identifier)
		if !ok {
			return false
		}
		if !arrayIndexNames[id.Name] {
			return false
		}
	}
	return true
}

func (g *Generator) Generate(stmts []Stmt) string {
	g.buf.Reset()
	for _, stmt := range stmts {
		g.generateStmt(stmt)
		g.buf.WriteString("\n")
	}
	return g.buf.String()
}

// ExtractedClass represents a class extracted from inline test code.
type ExtractedClass struct {
	Name   string // Original class name
	Decl   *ClassDecl
	Prefix string // Test name prefix for disambiguation (e.g., "TestFoo_")
}

// ExtractClasses separates ClassDecl statements from other statements.
// Returns (extracted classes, remaining statements).
func ExtractClasses(stmts []Stmt) ([]*ExtractedClass, []Stmt) {
	var classes []*ExtractedClass
	var remaining []Stmt

	for _, stmt := range stmts {
		if ds, ok := stmt.(*DeclStmt); ok {
			if cd, ok := ds.Decl.(*ClassDecl); ok {
				classes = append(classes, &ExtractedClass{
					Name: cd.Name.Name,
					Decl: cd,
				})
				continue
			}
		}
		remaining = append(remaining, stmt)
	}

	return classes, remaining
}

// GeneratePackageLevelClass generates a class as a package-level type with proper
// function declaration (not a function literal) for the constructor.
func (g *Generator) GeneratePackageLevelClass(d *ClassDecl, prefix string) string {
	g.buf.Reset()

	className := d.Name.Name
	if prefix != "" {
		className = prefix + d.Name.Name
	}

	// Private Swift classes become unexported Go types (lowercase first letter)
	if d.IsPrivate {
		className = Uncapitalize(className)
	}

	// Check if this class inherits from Module
	isModule := d.Inherit != nil && d.Inherit.Name == "Module"

	// Collect fields and init method
	var fields []*VarDecl
	var initMethod *FuncDecl

	for _, member := range d.Members {
		switch m := member.(type) {
		case *VarDecl:
			fields = append(fields, m)
		case *FuncDecl:
			if m.Name.Name == "init" {
				initMethod = m
			}
		}
	}

	// Generate struct type
	g.buf.WriteString("type ")
	g.buf.WriteString(className)
	g.buf.WriteString(" struct {\n")

	// Embed BaseModule if this is a Module subclass (pointer type)
	if isModule {
		if g.TargetPackage == "nn" {
			g.buf.WriteString("\t*BaseModule\n")
		} else {
			g.buf.WriteString("\t*nn.BaseModule\n")
		}
	}

	for _, field := range fields {
		// Capitalize field name for export
		fieldName := field.Name.Name
		origName := fieldName
		if len(fieldName) > 0 {
			fieldName = strings.ToUpper(fieldName[:1]) + fieldName[1:]
		}

		g.buf.WriteString("\t")
		g.buf.WriteString(fieldName)
		g.buf.WriteString(" ")

		var fieldType string
		if field.Type != nil {
			// Check for tuple type (FuncType with no results)
			if ft, ok := field.Type.(*FuncType); ok && len(ft.Results) == 0 {
				// Check if all tuple elements have the same type (homogeneous tuple)
				if len(ft.Params) > 0 {
					var paramTypes []string
					for _, param := range ft.Params {
						paramTypes = append(paramTypes, extractTypeStringFromExpr(param))
					}
					if commonType := isHomogeneousTuple(paramTypes); commonType != "" {
						// Homogeneous tuple -> array type
						g.buf.WriteString(fmt.Sprintf("[%d]%s", len(ft.Params), commonType))
					} else {
						// Heterogeneous tuple -> anonymous struct
						g.buf.WriteString("struct {\n")
						for i, param := range ft.Params {
							g.buf.WriteString(fmt.Sprintf("\t\tV%d ", i))
							g.generateFieldType(param)
							g.buf.WriteString("\n")
						}
						g.buf.WriteString("\t}")
					}
				}
			} else {
				fieldType = g.generateFieldType(field.Type)
			}
		} else if field.Value != nil {
			fieldType = inferGoType(field.Value)
			g.buf.WriteString(fieldType)
		} else {
			g.buf.WriteString("interface{}")
			fieldType = "interface{}"
		}

		// Add struct tags for Module fields
		if isModule {
			tagName := origName
			if key := field.GetAttributeKey("ModuleInfo"); key != "" {
				tagName = key
			} else if key := field.GetAttributeKey("ParameterInfo"); key != "" {
				tagName = key
			}
			g.buf.WriteString(" `mlx:\"")
			g.buf.WriteString(tagName)
			g.buf.WriteString("\"`")
		}
		g.buf.WriteString("\n")
	}
	g.buf.WriteString("}\n\n")

	// Check if init method has a config parameter
	var configParam *FuncParam
	if initMethod != nil {
		for _, p := range initMethod.Params {
			if strings.Contains(strings.ToLower(p.Name), "config") ||
				strings.Contains(strings.ToLower(p.Type), "config") ||
				strings.Contains(strings.ToLower(p.Type), "configuration") {
				configParam = &p
				break
			}
		}
	}

	// Generate constructor with config parameter if available
	g.buf.WriteString("func New")
	g.buf.WriteString(className)
	g.buf.WriteString("(")
	if configParam != nil {
		paramName := configParam.Name
		if paramName == "_" || paramName == "" {
			paramName = "config"
		}
		paramType := mapType(configParam.Type)
		// Ensure config is a pointer type
		if !strings.HasPrefix(paramType, "*") {
			paramType = "*" + paramType
		}
		g.buf.WriteString(paramName)
		g.buf.WriteString(" ")
		g.buf.WriteString(paramType)
	}
	g.buf.WriteString(") *")
	g.buf.WriteString(className)
	g.buf.WriteString(" {\n")

	// Initialize with BaseModule if needed
	if isModule {
		g.buf.WriteString("\tm := &")
		g.buf.WriteString(className)
		g.buf.WriteString("{\n")
		if g.TargetPackage == "nn" {
			g.buf.WriteString("\t\tBaseModule: NewBaseModule(),\n")
		} else {
			g.buf.WriteString("\t\tBaseModule: nn.NewBaseModule(),\n")
		}

		// Generate field initializers from var declarations with values
		for _, field := range fields {
			if field.Value != nil {
				fieldName := field.Name.Name
				if len(fieldName) > 0 {
					fieldName = strings.ToUpper(fieldName[:1]) + fieldName[1:]
				}
				g.buf.WriteString("\t\t")
				g.buf.WriteString(fieldName)
				g.buf.WriteString(": ")
				g.generateExpr(transformNNConstructor(field.Value))
				g.buf.WriteString(",\n")
			}
		}
		g.buf.WriteString("\t}\n")
		g.buf.WriteString("\treturn m\n")
	} else {
		g.buf.WriteString("\tm := &")
		g.buf.WriteString(className)
		g.buf.WriteString("{}\n")

		// For private classes or classes with complex init patterns, generate stub constructor
		// Skip field initializers and init body translation as they often contain
		// Swift-specific patterns that don't translate cleanly to Go
		if d.IsPrivate {
			g.buf.WriteString("\treturn m\n")
		} else {
			// Generate field initializers for simple cases
			for _, field := range fields {
				if field.Value != nil {
					// Skip complex initializers (closures, type calls, etc.)
					if isComplexInitializer(field.Value) {
						continue
					}
					fieldName := field.Name.Name
					if len(fieldName) > 0 {
						fieldName = strings.ToUpper(fieldName[:1]) + fieldName[1:]
					}
					g.buf.WriteString("\tm.")
					g.buf.WriteString(fieldName)
					g.buf.WriteString(" = ")
					g.generateExpr(transformNNConstructor(field.Value))
					g.buf.WriteString("\n")
				}
			}

			// Generate init body if present (only for non-complex cases)
			if initMethod != nil && initMethod.Body != nil && !hasComplexInitBody(initMethod.Body) {
				for _, stmt := range initMethod.Body.List {
					g.buf.WriteString("\t")
					transformedStmt := transformSelfToM(stmt)
					g.generateStmt(transformedStmt)
					g.buf.WriteString("\n")
				}
			}
			g.buf.WriteString("\treturn m\n")
		}
	}

	g.buf.WriteString("}\n")

	// Collect property names for implicit self transformation
	var propertyNames []string
	for _, member := range d.Members {
		if varDecl, ok := member.(*VarDecl); ok {
			propertyNames = append(propertyNames, varDecl.Name.Name)
		}
	}

	// Generate methods from class members
	for _, member := range d.Members {
		if funcDecl, ok := member.(*FuncDecl); ok {
			// Convert callAsFunction to Forward method
			if funcDecl.Name.Name == "callAsFunction" {
				g.generateForwardMethod(className, funcDecl, propertyNames)
			}
		}
	}

	return g.buf.String()
}

// generateForwardMethod generates a Forward method from Swift's callAsFunction.
// Swift: func callAsFunction(_ x: MLXArray) -> MLXArray { ... }
// Go: func (m *ClassName) Forward(x *mlx.Array) *mlx.Array { ... }
func (g *Generator) generateForwardMethod(className string, funcDecl *FuncDecl, propertyNames []string) {
	g.buf.WriteString("\n")

	// Generate method signature
	g.buf.WriteString("func (m *")
	g.buf.WriteString(className)
	g.buf.WriteString(") Forward(")

	// Generate parameters
	for i, param := range funcDecl.Params {
		if i > 0 {
			g.buf.WriteString(", ")
		}
		g.buf.WriteString(param.Name)
		g.buf.WriteString(" ")
		// Transform Swift types to Go types
		g.buf.WriteString(mapType(param.Type))
	}
	g.buf.WriteString(")")

	// Generate return type
	if funcDecl.ReturnType != "" {
		g.buf.WriteString(" ")
		// Transform Swift types to Go types
		g.buf.WriteString(mapType(funcDecl.ReturnType))
	}

	// Generate body
	if funcDecl.Body != nil {
		g.buf.WriteString(" {\n")
		// Transform self references to m references and generate statements
		for _, stmt := range funcDecl.Body.List {
			g.buf.WriteString("\t")
			// First apply standard self.x -> m.X transformation
			transformedStmt := transformSelfToM(stmt)
			// Then apply implicit self transformation (bare property names)
			transformedStmt = transformImplicitSelfToM(transformedStmt, propertyNames)
			// Apply DefaultRules for other transformations (.init(x) -> x, etc.)
			if len(DefaultRules) > 0 {
				tc := GetCurrentTypeContext()
				if tc == nil {
					tc = NewTypeContext()
					SetCurrentTypeContext(tc)
					defer SetCurrentTypeContext(nil)
				}
				if transformed := ApplyRulesWithTypes(transformedStmt, DefaultRules, tc); transformed != nil {
					if s, ok := transformed.(Stmt); ok {
						transformedStmt = s
					}
				}
			}
			g.generateStmt(transformedStmt)
			g.buf.WriteString("\n")
		}
		g.buf.WriteString("}")
	}
	g.buf.WriteString("\n")
}

// GenerateWithoutClasses generates statements, skipping ClassDecl nodes.
// Used after classes have been extracted to package level.
func (g *Generator) GenerateWithoutClasses(stmts []Stmt) string {
	g.buf.Reset()
	for _, stmt := range stmts {
		// Skip ClassDecl statements
		if ds, ok := stmt.(*DeclStmt); ok {
			if _, ok := ds.Decl.(*ClassDecl); ok {
				continue
			}
		}
		g.generateStmt(stmt)
		g.buf.WriteString("\n")
	}
	return g.buf.String()
}

func (g *Generator) generateStmt(stmt Stmt) {
	if stmt == nil {
		return
	}
	switch s := stmt.(type) {
	case *DeclStmt:
		g.generateDecl(s.Decl)
	case *IfStmt:
		g.generateIfStmt(s)
	case *GuardStmt:
		g.generateGuardStmt(s)
	case *SwitchStmt:
		g.generateSwitchStmt(s)
	case *ForStmt:
		g.generateForStmt(s)
	case *BlockStmt:
		g.generateBlockStmt(s)
	case *ExprStmt:
		g.generateExpr(s.X)
	case *ReturnStmt:
		g.generateReturnStmt(s)
	case *DeferStmt:
		g.generateDeferStmt(s)
	case *GoStmt:
		g.generateGoStmt(s)
	case *TryCatchStmt:
		g.generateTryCatchStmt(s)
	}
}

func (g *Generator) generateDecl(decl Decl) {
	switch d := decl.(type) {
	case *VarDecl:
		g.generateVarDecl(d)
	case *TupleVarDecl:
		g.generateTupleVarDecl(d)
	case *FuncDecl:
		g.generateFuncDecl(d)
	case *ClassDecl:
		g.generateClassDecl(d)
	case *ImportDecl:
		g.generateImportDecl(d)
	}
}

func (g *Generator) generateVarDecl(d *VarDecl) {
	// let x = 1 -> x := 1
	// var x: Int = 1 -> var x int = 1
	// let f: Type (type annotation without value) -> var f Type

	// Track type information for variable based on value
	if tc := GetCurrentTypeContext(); tc != nil && d.Name != nil && d.Value != nil {
		// Use full type inference to properly track variable types
		inferredType := tc.InferType(d.Value)
		if inferredType != TypeUnknown {
			tc.SetVar(d.Name.Name, inferredType)
		} else {
			// Fallback: explicitly track primitive slices
			switch v := d.Value.(type) {
			case *TypedArrayLit:
				// Variable holds a primitive slice like []int32, []float32
				tc.SetVar(d.Name.Name, TypePrimitiveSlice)
				tc.SetElementType(d.Name.Name, v.Type)
			case *ArrayLit:
				// Variable holds a primitive slice but we don't know the element type yet
				tc.SetVar(d.Name.Name, TypePrimitiveSlice)
			}
		}
	}

	// If we have a type but no value, use var declaration (Go doesn't allow := without a value)
	if d.Type != nil && d.Value == nil {
		g.buf.WriteString("var ")
		g.buf.WriteString(d.Name.Name)
		g.buf.WriteString(" ")
		g.generateExpr(d.Type)
		return
	}

	if d.Tok == "let" || (d.Tok == "var" && d.Type == nil) {
		// Check if the value is a call to an error-returning function
		needsErrorHandling := false
		extraBlanks := 0 // number of extra blank identifiers needed (for 3+ return values)
		// Check if the value is a call to SVD (returns []*mlx.Array, assign [1] for S values)
		isSvdSingleAssign := false
		// Extract the call from the value, which may be wrapped in TryExpr
		valueExpr := d.Value
		if tryExpr, ok := valueExpr.(*TryExpr); ok {
			valueExpr = tryExpr.X
		}
		if call, ok := valueExpr.(*CallExpr); ok {
			funcName := getFuncNameFromExpr(call.Fun)
			// List of functions known to return (value, error)
			errorReturningFuncs := map[string]bool{
				"random.Normal":  true,
				"random.Uniform": true,
				"random.Randint": true,
				"mlx.Add":        true,
				"mlx.Subtract":   true,
				"mlx.Multiply":   true,
				"mlx.Divide":     true,
				"mlx.Load":       true,
			}
			// Functions that return 3 values (value, extra, error)
			threeValueFuncs := map[string]bool{
				"mlx.LoadSafetensors": true, // returns (tensors, metadata, error)
			}
			// Note: .Item() is now transformed to .MustItem() by PropertyAccessRule
			if errorReturningFuncs[funcName] {
				needsErrorHandling = true
			}
			if threeValueFuncs[funcName] {
				needsErrorHandling = true
				extraBlanks = 1 // need _, _ for metadata and error
			}
			// SVD returns []*mlx.Array; when assigned to single var, Swift returns S values
			if funcName == "linalg.MustSvd" || funcName == "linalg.Svd" {
				isSvdSingleAssign = true
			}
		}

		// Handle variable shadowing: Swift allows 'let x = x[0]' where x shadows param x
		// In Go, we rename to xResult and track the rename for SUBSEQUENT references
		// Important: generate value FIRST (uses original param name), then register rename
		varName := d.Name.Name
		isShadowing := g.isParam(varName) && varName != "_"
		if isShadowing {
			varName = varName + "Result"
		}
		g.buf.WriteString(varName)
		if needsErrorHandling {
			for i := 0; i <= extraBlanks; i++ {
				g.buf.WriteString(", _")
			}
		}
		// Blank identifier _ can't use := (it's predeclared), must use =
		if d.Name.Name == "_" {
			g.buf.WriteString(" = ")
		} else {
			g.buf.WriteString(" := ")
		}
		// Generate value BEFORE registering rename (RHS uses original param name)
		g.generateExpr(d.Value)
		// NOW register the rename for subsequent references
		if isShadowing {
			g.addRename(d.Name.Name, varName)
		}
		// For SVD single assignment, add [1] to get S values
		if isSvdSingleAssign {
			g.buf.WriteString("[1]")
		}
	} else {
		g.buf.WriteString("var ")
		g.buf.WriteString(d.Name.Name)
		g.buf.WriteString(" ")
		g.generateExpr(d.Type)
		if d.Value != nil {
			g.buf.WriteString(" = ")
			g.generateExpr(d.Value)
		}
	}
}

func getFuncNameFromExpr(expr Expr) string {
	if id, ok := expr.(*Identifier); ok {
		return id.Name
	}
	if sel, ok := expr.(*SelectorExpr); ok {
		if x, ok := sel.X.(*Identifier); ok {
			return x.Name + "." + sel.Sel.Name
		}
	}
	return ""
}

func (g *Generator) generateTupleVarDecl(d *TupleVarDecl) {
	// Functions that return []*mlx.Array instead of multiple return values
	sliceReturningFuncs := map[string]bool{
		"linalg.MustSvd": true,
		"linalg.Svd":     true,
	}

	// Check if we need slice element extraction
	if call, ok := d.Value.(*CallExpr); ok {
		funcName := getFuncName(call.Fun)
		if sliceReturningFuncs[funcName] {
			// Generate: result := funcCall(); varName := result[index]
			g.buf.WriteString("_svdResult := ")
			g.generateExpr(d.Value)
			g.buf.WriteString("\n")
			for i, name := range d.Names {
				if name.Name != "_" {
					g.buf.WriteString(name.Name)
					g.buf.WriteString(fmt.Sprintf(" := _svdResult[%d]\n", i))
				}
			}
			return
		}
	}

	// Standard Go multiple assignment: a, b := expr
	for i, name := range d.Names {
		if i > 0 {
			g.buf.WriteString(", ")
		}
		g.buf.WriteString(name.Name)
	}
	g.buf.WriteString(" := ")
	g.generateExpr(d.Value)
}

func (g *Generator) generateFuncDecl(d *FuncDecl) {
	// Swift nested functions become Go closure assignments
	// func f(_ x: [MLXArray]) -> [MLXArray] { ... } -> f := func(x []*mlx.Array) []*mlx.Array { ... }
	g.buf.WriteString(d.Name.Name)
	g.buf.WriteString(" := func(")
	var paramNames []string
	filteredParams := make([]FuncParam, 0, len(d.Params)+1)

	// Special case: 'check' helper usually needs 't' because rules inject it in calls
	if d.Name.Name == "check" {
		filteredParams = append(filteredParams, FuncParam{Name: "t", Type: "*testing.T"})
	}

	for _, param := range d.Params {
		// Skip diagnostic parameters
		if strings.Contains(param.Type, "#filePath") || strings.Contains(param.Type, "#line") || strings.Contains(param.Type, "#file") {
			continue
		}
		filteredParams = append(filteredParams, param)
	}

	for i, param := range filteredParams {
		if i > 0 {
			g.buf.WriteString(", ")
		}
		g.buf.WriteString(param.Name)
		g.buf.WriteString(" ")

		// Strip default value from type if present
		typeStr := param.Type
		if idx := strings.Index(typeStr, "="); idx != -1 {
			typeStr = strings.TrimSpace(typeStr[:idx])
		}

		// If it's *testing.T, it's already Go type, don't map
		if typeStr == "*testing.T" {
			g.buf.WriteString(typeStr)
		} else {
			g.buf.WriteString(mapType(typeStr))
		}
		paramNames = append(paramNames, param.Name)
	}
	g.buf.WriteString(")")
	// Track params for shadowing detection in body
	g.pushParams(paramNames)
	// Register parameter types in TypeContext for correct code generation
	// This ensures slice indexing (x[0]) vs array indexing (x.MustIndex(0)) is correct
	if tc := GetCurrentTypeContext(); tc != nil {
		for _, param := range filteredParams {
			if param.Type != "" {
				typeStr := param.Type
				if idx := strings.Index(typeStr, "="); idx != -1 {
					typeStr = strings.TrimSpace(typeStr[:idx])
				}
				goType := mapType(typeStr)
				if goType == "[]*mlx.Array" {
					tc.SetVar(param.Name, TypeArraySlice)
				} else if goType == "*mlx.Array" {
					tc.SetVar(param.Name, TypeArray)
				} else if isScalarGoType(goType) {
					tc.SetVar(param.Name, TypeScalar)
				} else if isPrimitiveSliceGoType(goType) {
					tc.SetVar(param.Name, TypePrimitiveSlice)
				}
			}
		}
	}

	// Handle 'throws' in return type
	if d.Throws {
		if d.ReturnType != "" {
			g.buf.WriteString(" (")
			g.buf.WriteString(mapType(d.ReturnType))
			g.buf.WriteString(", error)")
		} else {
			g.buf.WriteString(" error")
		}
	} else if d.ReturnType != "" {
		g.buf.WriteString(" ")
		g.buf.WriteString(mapType(d.ReturnType))
	}
	g.buf.WriteString(" ")

	// Handle Swift implicit return: if function has return type and body is a single expression,
	// wrap it in an explicit return statement
	if d.ReturnType != "" && d.Body != nil && len(d.Body.List) == 1 && !d.Throws {
		if exprStmt, ok := d.Body.List[0].(*ExprStmt); ok {
			// Single expression - make it an explicit return
			d.Body.List[0] = &ReturnStmt{Results: []Expr{exprStmt.X}}
		}
	}

	// Generate body, with error handling for throws functions
	if d.Throws {
		g.buf.WriteString("{\n")
		// Transform each statement in the body
		for _, stmt := range d.Body.List {
			g.buf.WriteString("\t")
			g.generateStmtWithThrowsHandling(stmt, d.ReturnType)
			g.buf.WriteString("\n")
		}
		g.buf.WriteString("}")
	} else {
		g.generateBlockStmt(d.Body)
	}
	g.clearParams()
}

// generateStmtWithThrowsHandling generates a statement within a throwing function,
// adding error handling for 'try' expressions.
func (g *Generator) generateStmtWithThrowsHandling(stmt Stmt, funcReturnType string) {
	if stmt == nil {
		return
	}
	switch s := stmt.(type) {
	case *DeclStmt:
		// Handle 'let x = try foo()'
		if vd, ok := s.Decl.(*VarDecl); ok {
			if tryExpr, ok := vd.Value.(*TryExpr); ok {
				g.buf.WriteString(vd.Name.Name)
				g.buf.WriteString(", err := ")
				g.generateExpr(tryExpr.X)
				g.buf.WriteString("\n")
				g.buf.WriteString("\tif err != nil {\n")
				g.buf.WriteString("\t\treturn ")
				if funcReturnType != "" {
					g.buf.WriteString(getZeroValue(funcReturnType) + ", ")
				}
				g.buf.WriteString("err\n\t}")
				return
			}
		}
		g.generateDecl(s.Decl)
	case *ExprStmt:
		// Handle 'try foo()'
		if tryExpr, ok := s.X.(*TryExpr); ok {
			g.buf.WriteString("_, err := ") // Use _ for return value if not assigned
			g.generateExpr(tryExpr.X)
			g.buf.WriteString("\n")
			g.buf.WriteString("\tif err != nil {\n")
			g.buf.WriteString("\t\treturn ")
			if funcReturnType != "" {
				g.buf.WriteString(getZeroValue(funcReturnType) + ", ")
			}
			g.buf.WriteString("err\n\t}")
			return
		}
		g.generateExpr(s.X)
	case *ReturnStmt:
		g.buf.WriteString("return ")
		if len(s.Results) > 0 {
			for i, expr := range s.Results {
				if i > 0 {
					g.buf.WriteString(", ")
				}
				// Check for tuple unpacking in return: return (a, b) -> return a, b
				if paren, ok := expr.(*ParenExpr); ok {
					// If parens contain a comma-separated list (ArrayLit from parseGroupedExpression), unwrap it
					if arr, ok := paren.X.(*ArrayLit); ok {
						for j, elem := range arr.Elements {
							if j > 0 {
								g.buf.WriteString(", ")
							}
							g.generateExpr(elem)
						}
						continue
					}
				}
				// Check for direct ArrayLit which represents tuple in parser
				if arr, ok := expr.(*ArrayLit); ok {
					for j, elem := range arr.Elements {
						if j > 0 {
							g.buf.WriteString(", ")
						}
						g.generateExpr(elem)
					}
					continue
				}
				g.generateExpr(expr)
			}
			g.buf.WriteString(", nil") // Return nil for error
		} else {
			if funcReturnType != "" {
				g.buf.WriteString(getZeroValue(funcReturnType) + ", ")
			}
			g.buf.WriteString("nil") // Return nil for error
		}
	default:
		g.generateStmt(stmt)
	}
}

// getZeroValue returns the zero value string for a given Go type string.
// Supports comma-separated types for multiple return values.
func getZeroValue(goType string) string {
	// Handle multiple types (comma-separated)
	if strings.Contains(goType, ",") {
		parts := strings.Split(goType, ",")
		var zeros []string
		for _, p := range parts {
			zeros = append(zeros, getZeroValue(strings.TrimSpace(p)))
		}
		return strings.Join(zeros, ", ")
	}

	switch goType {
	case "int", "int32", "int64":
		return "0"
	case "float32", "float64":
		return "0.0"
	case "bool":
		return "false"
	case "string":
		return `""`
	default:
		if strings.HasPrefix(goType, "[]") || strings.HasPrefix(goType, "map[") || strings.HasPrefix(goType, "*") {
			return "nil"
		}
		return "struct{}{}" // Generic struct zero value
	}
}

func (g *Generator) generateClassDecl(d *ClassDecl) {
	// Generate Go struct type for Swift class
	className := d.Name.Name

	// Check if this class inherits from Module
	isModule := d.Inherit != nil && d.Inherit.Name == "Module"

	// Collect fields and init method
	var fields []*VarDecl
	var initMethod *FuncDecl

	for _, member := range d.Members {
		switch m := member.(type) {
		case *VarDecl:
			fields = append(fields, m)
		case *FuncDecl:
			if m.Name.Name == "init" {
				initMethod = m
			}
		}
	}

	// Generate struct type
	g.buf.WriteString("type ")
	g.buf.WriteString(className)
	g.buf.WriteString(" struct {\n")

	// Embed BaseModule if this is a Module subclass (pointer type)
	if isModule {
		if g.TargetPackage == "nn" {
			g.buf.WriteString("\t*BaseModule\n")
		} else {
			g.buf.WriteString("\t*nn.BaseModule\n")
		}
	}

	for _, field := range fields {
		// Capitalize field name for export
		fieldName := field.Name.Name
		origName := fieldName
		if len(fieldName) > 0 {
			fieldName = strings.ToUpper(fieldName[:1]) + fieldName[1:]
		}

		g.buf.WriteString("\t")
		g.buf.WriteString(fieldName)
		g.buf.WriteString(" ")

		var fieldType string
		if field.Type != nil {
			fieldType = g.generateFieldType(field.Type)
		} else if field.Value != nil {
			fieldType = inferGoType(field.Value)
			g.buf.WriteString(fieldType)
		} else {
			g.buf.WriteString("interface{}")
			fieldType = "interface{}"
		}

		// Add struct tags for Module fields
		// Unified format: `mlx:"name"` for all fields
		// Use key from @ModuleInfo(key: "x") or @ParameterInfo(key: "x") if specified
		// Otherwise default to lowercase field name
		if isModule {
			tagName := origName // default to original Swift field name (lowercase)

			// Check for explicit key in @ModuleInfo or @ParameterInfo
			if key := field.GetAttributeKey("ModuleInfo"); key != "" {
				tagName = key
			} else if key := field.GetAttributeKey("ParameterInfo"); key != "" {
				tagName = key
			}

			g.buf.WriteString(" `mlx:\"")
			g.buf.WriteString(tagName)
			g.buf.WriteString("\"`")
		}
		g.buf.WriteString("\n")
	}
	g.buf.WriteString("}\n")

	// Generate constructor function
	g.buf.WriteString("New")
	g.buf.WriteString(className)
	g.buf.WriteString(" := func() *")
	g.buf.WriteString(className)
	g.buf.WriteString(" {\n")
	g.buf.WriteString("\tm := &")
	g.buf.WriteString(className)
	g.buf.WriteString("{}\n")

	// Generate field initializers from var declarations with values
	for _, field := range fields {
		if field.Value != nil {
			fieldName := field.Name.Name
			if len(fieldName) > 0 {
				fieldName = strings.ToUpper(fieldName[:1]) + fieldName[1:]
			}
			g.buf.WriteString("\tm.")
			g.buf.WriteString(fieldName)
			g.buf.WriteString(" = ")
			// Transform Swift constructor to Go constructor
			g.generateExpr(transformNNConstructor(field.Value))
			g.buf.WriteString("\n")
		}
	}

	// Generate init body if present, transforming self.x to m.X
	if initMethod != nil && initMethod.Body != nil {
		for _, stmt := range initMethod.Body.List {
			g.buf.WriteString("\t")
			transformedStmt := transformSelfToM(stmt)
			g.generateStmt(transformedStmt)
			g.buf.WriteString("\n")
		}
	}

	g.buf.WriteString("\treturn m\n")
	g.buf.WriteString("}\n")
}

// generateFieldType generates a Go type string for a struct field type annotation.
// It handles identifiers, optional types, slice types, and function types.
func (g *Generator) generateFieldType(typeExpr Expr) string {
	switch t := typeExpr.(type) {
	case *Identifier:
		goType := mapType(t.Name)
		g.buf.WriteString(goType)
		return goType
	case *OptionalType:
		// For optional types, check if inner type maps to a pointer
		if id, ok := t.Type.(*Identifier); ok {
			goType := mapType(id.Name)
			if len(goType) > 0 && goType[0] == '*' {
				// Already a pointer type (e.g., *nn.Linear), use it directly
				g.buf.WriteString(goType)
				return goType
			}
			// Non-pointer type, add *
			result := "*" + goType
			g.buf.WriteString(result)
			return result
		}
		// Fall through to default handling
		g.buf.WriteString("*")
		g.generateExpr(t.Type)
		return "*unknown"
	case *SliceType:
		// Handle [Int] -> []int, [MLXArray] -> []*mlx.Array
		g.buf.WriteString("[]")
		elemType := g.generateFieldType(t.Elem)
		return "[]" + elemType
	case *FuncType:
		// Check if this is a Swift tuple type (no results)
		if len(t.Results) == 0 {
			// (Type1, Type2, ...)
			g.buf.WriteString("(")
			var paramTypes []string
			for i, param := range t.Params {
				if i > 0 {
					g.buf.WriteString(", ")
				}
				pt := g.generateFieldType(param)
				paramTypes = append(paramTypes, pt)
			}
			g.buf.WriteString(")")
			return "(" + strings.Join(paramTypes, ", ") + ")"
		}

		// Handle function types: (Params) -> Return
		g.buf.WriteString("func(")
		var paramTypes []string
		for i, param := range t.Params {
			if i > 0 {
				g.buf.WriteString(", ")
			}
			paramTypes = append(paramTypes, g.generateFieldType(param))
		}
		g.buf.WriteString(")")

		if len(t.Results) > 0 {
			g.buf.WriteString(" ")
			g.generateFieldType(t.Results[0])
		}
		return "func"
	default:
		// For other types, use generateExpr
		g.generateExpr(typeExpr)
		return "unknown"
	}
}

func (g *Generator) generateImportDecl(d *ImportDecl) {
	g.buf.WriteString("import \"")
	g.buf.WriteString(d.Module)
	g.buf.WriteString("\"")
}

func (g *Generator) generateIfStmt(s *IfStmt) {
	// Check if this is an "if let" pattern
	if ifLet, ok := s.Cond.(*IfLetExpr); ok {
		g.generateIfLetStmt(ifLet, s.Body, s.Else)
		return
	}

	g.buf.WriteString("if ")
	g.generateExpr(s.Cond)
	g.buf.WriteString(" ")
	g.generateBlockStmt(s.Body)
	if s.Else != nil {
		g.buf.WriteString(" else ")
		if elseIf, ok := s.Else.(*IfStmt); ok {
			g.generateIfStmt(elseIf)
		} else {
			g.generateStmt(s.Else)
		}
	}
}

// generateIfLetStmt generates Go code for Swift's "if let" optional binding
// Swift: if let x = expr { body } else { elseBody }
// Go: if x := expr; x != nil { body } else { elseBody }
// Swift: if let x = expr as? Type { body }
// Go: if x, ok := expr.(*Type); ok { body }
// Swift: if let x = expr, condition { body }
// Go: if x := expr; x != nil && condition { body }
func (g *Generator) generateIfLetStmt(ifLet *IfLetExpr, body *BlockStmt, elseStmt Stmt) {
	if len(ifLet.Bindings) == 0 {
		return
	}

	// Handle single binding without type cast
	if len(ifLet.Bindings) == 1 && ifLet.Bindings[0].TypeCast == nil {
		binding := ifLet.Bindings[0]

		// Special handling for "if let c = cache?.first" pattern
		if opt, ok := binding.Value.(*OptionalChainingExpr); ok {
			if opt.Sel.Name == "first" {
				g.buf.WriteString("if ")
				g.generateExpr(opt.X)
				// Assume X is a slice or pointer to slice
				// Check for nil if it's a pointer (heuristic)
				g.buf.WriteString(" != nil && len(*")
				g.generateExpr(opt.X)
				g.buf.WriteString(") > 0 {\n")
				g.buf.WriteString("\t")
				g.buf.WriteString(binding.Name.Name)
				g.buf.WriteString(" := (*")
				g.generateExpr(opt.X)
				g.buf.WriteString(")[0]\n")

				// Generate body content directly (without unnecessary braces if possible, but BlockStmt needs them?)
				// generateBlockStmt output { ... }, so we can't just call it inside our opened brace.
				// We need to strip braces from GenerateBlockStmt or iterate list.
				for _, stmt := range body.List {
					g.buf.WriteString("\t")
					g.generateStmt(stmt)
					g.buf.WriteString("\n")
				}
				g.buf.WriteString("}")
				if elseStmt != nil {
					g.buf.WriteString(" else ")
					g.generateStmt(elseStmt)
				}
				return
			}
		}

		g.buf.WriteString("if ")
		g.buf.WriteString(binding.Name.Name)
		g.buf.WriteString(" := ")
		g.generateExpr(binding.Value)
		g.buf.WriteString("; ")
		g.buf.WriteString(binding.Name.Name)
		g.buf.WriteString(" != nil")

		// Add additional conditions with &&
		for _, cond := range ifLet.Conditions {
			g.buf.WriteString(" && ")
			g.generateExpr(cond)
		}

		g.buf.WriteString(" ")
		g.generateBlockStmt(body)
		if elseStmt != nil {
			g.buf.WriteString(" else ")
			g.generateStmt(elseStmt)
		}
		return
	}

	// Handle binding with type cast (as? Type)
	if len(ifLet.Bindings) == 1 && ifLet.Bindings[0].TypeCast != nil {
		binding := ifLet.Bindings[0]
		g.buf.WriteString("if ")
		g.buf.WriteString(binding.Name.Name)
		g.buf.WriteString(", ok := ")
		g.generateExpr(binding.Value)
		g.buf.WriteString(".(*")
		g.writeTypeNameWithNNPrefix(binding.TypeCast.Name)
		g.buf.WriteString("); ok")

		// Add additional conditions with &&
		for _, cond := range ifLet.Conditions {
			g.buf.WriteString(" && ")
			g.generateExpr(cond)
		}

		g.buf.WriteString(" ")
		g.generateBlockStmt(body)
		if elseStmt != nil {
			g.buf.WriteString(" else ")
			g.generateStmt(elseStmt)
		}
		return
	}

	// Handle multiple bindings - nest the if statements
	// Swift: if let a = expr1, let b = expr2 as? Type { body }
	// Go: if a := expr1; a != nil { if b, ok := expr2.(*Type); ok { body } }
	g.generateNestedIfLet(ifLet.Bindings, 0, ifLet.Conditions, body, elseStmt)
}

// generateNestedIfLet generates nested if statements for multiple if-let bindings
func (g *Generator) generateNestedIfLet(bindings []*IfLetBinding, idx int, conditions []Expr, body *BlockStmt, elseStmt Stmt) {
	if idx >= len(bindings) {
		g.generateBlockStmt(body)
		return
	}

	binding := bindings[idx]
	isLast := idx == len(bindings)-1

	g.buf.WriteString("if ")
	if binding.TypeCast != nil {
		// Type cast binding: if x, ok := expr.(*Type); ok
		g.buf.WriteString(binding.Name.Name)
		g.buf.WriteString(", ok := ")
		g.generateExpr(binding.Value)
		g.buf.WriteString(".(*")
		g.writeTypeNameWithNNPrefix(binding.TypeCast.Name)
		g.buf.WriteString("); ok")

		// Add conditions to the last binding
		if isLast {
			for _, cond := range conditions {
				g.buf.WriteString(" && ")
				g.generateExpr(cond)
			}
		}

		g.buf.WriteString(" ")
	} else {
		// Simple binding: if x := expr; x != nil
		g.buf.WriteString(binding.Name.Name)
		g.buf.WriteString(" := ")
		g.generateExpr(binding.Value)
		g.buf.WriteString("; ")
		g.buf.WriteString(binding.Name.Name)
		g.buf.WriteString(" != nil")

		// Add conditions to the last binding
		if isLast {
			for _, cond := range conditions {
				g.buf.WriteString(" && ")
				g.generateExpr(cond)
			}
		}

		g.buf.WriteString(" ")
	}

	if isLast {
		g.generateBlockStmt(body)
		if elseStmt != nil {
			g.buf.WriteString(" else ")
			g.generateStmt(elseStmt)
		}
	} else {
		g.buf.WriteString("{\n")
		g.generateNestedIfLet(bindings, idx+1, conditions, body, elseStmt)
		g.buf.WriteString("\n}")
	}
}

func (g *Generator) generateGuardStmt(s *GuardStmt) {
	// Check if this is "guard let" pattern
	if ifLet, ok := s.Cond.(*IfLetExpr); ok && len(ifLet.Bindings) > 0 {
		// guard let x = expr else { body }
		// Go: x := expr; if x == nil { body }
		for _, binding := range ifLet.Bindings {
			g.buf.WriteString(binding.Name.Name)
			g.buf.WriteString(" := ")
			g.generateExpr(binding.Value)
			g.buf.WriteString("\n")
		}

		// Generate the nil check
		g.buf.WriteString("if ")
		for i, binding := range ifLet.Bindings {
			if i > 0 {
				g.buf.WriteString(" || ")
			}
			g.buf.WriteString(binding.Name.Name)
			g.buf.WriteString(" == nil")
		}
		g.buf.WriteString(" ")
		if s.Body != nil {
			g.generateBlockStmt(s.Body)
		} else {
			g.buf.WriteString("{}")
		}
		return
	}

	// guard cond else { body } -> if !cond { body }
	g.buf.WriteString("if !(")
	g.generateExpr(s.Cond)
	g.buf.WriteString(") ")
	g.generateBlockStmt(s.Body)
}

func (g *Generator) generateSwitchStmt(s *SwitchStmt) {
	g.buf.WriteString("switch ")
	g.generateExpr(s.Tag)
	g.buf.WriteString(" {\n")
	for _, cc := range s.Body {
		if cc.List == nil {
			g.buf.WriteString("default:\n")
		} else {
			g.buf.WriteString("case ")
			for i, x := range cc.List {
				if i > 0 {
					g.buf.WriteString(", ")
				}
				g.generateExpr(x)
			}
			g.buf.WriteString(":\n")
		}
		for _, stmt := range cc.Body {
			g.generateStmt(stmt)
			g.buf.WriteString("\n")
		}
	}
	g.buf.WriteString("}")
}

func (g *Generator) generateForStmt(s *ForStmt) {
	// Go 1.22+ range over integers: for i := range N (single var only)
	// Go range over slice: for _, v := range slice OR for i, v := range slice

	// Determine if this is a C-style for loop (from 0..<N) or collection iteration
	// Heuristic: if In is a BasicLit (integer), it's from 0..<N
	// If In is an identifier, check if it's likely a count/size (use C-style) or a collection (use for-range)

	// C-style for loop: for i := 0; i < N; i++
	// Only use C-style if In is an integer literal
	if _, ok := s.In.(*BasicLit); ok {
		if id, ok := s.Init.(*Identifier); ok {
			// If the loop variable is underscore (_), use Go 1.22's range over int
			// Swift: for _ in 0..<N -> Go: for range N
			if id.Name == "_" {
				g.buf.WriteString("for range ")
				g.generateExpr(s.In)
				g.buf.WriteString(" ")
				g.generateBlockStmt(s.Body)
				return
			}
			// Generate: for i := 0; i < N; i++
			g.buf.WriteString("for ")
			g.generateExpr(s.Init)
			g.buf.WriteString(" := 0; ")
			g.generateExpr(s.Init)
			g.buf.WriteString(" < ")
			g.generateExpr(s.In)
			g.buf.WriteString("; ")
			g.generateExpr(s.Init)
			g.buf.WriteString("++ ")
			g.generateBlockStmt(s.Body)
			return
		}
	}

	// Check if In is an identifier - need to distinguish between count and collection
	// Use heuristics: if name suggests count/size/iteration, use C-style, otherwise use for-range
	if id, ok := s.In.(*Identifier); ok {
		if _, ok := s.Init.(*Identifier); ok {
			// Heuristics for range variables (use C-style):
			// - ends with Count, Size, Length, Iterations, Epochs, Steps
			// - common names: iterations, epochs, steps, count, size, length, n, N
			name := id.Name
			isRangeVar := strings.HasSuffix(name, "Count") ||
				strings.HasSuffix(name, "Size") ||
				strings.HasSuffix(name, "Length") ||
				strings.HasSuffix(name, "Iterations") ||
				strings.HasSuffix(name, "Epochs") ||
				strings.HasSuffix(name, "Steps") ||
				name == "iterations" ||
				name == "epochs" ||
				name == "steps" ||
				name == "count" ||
				name == "size" ||
				name == "length" ||
				name == "n" ||
				name == "N"

			if isRangeVar {
				// Generate: for i := 0; i < iterations; i++
				g.buf.WriteString("for ")
				g.generateExpr(s.Init)
				g.buf.WriteString(" := 0; ")
				g.generateExpr(s.Init)
				g.buf.WriteString(" < ")
				g.generateExpr(s.In)
				g.buf.WriteString("; ")
				g.generateExpr(s.Init)
				g.buf.WriteString("++ ")
				g.generateBlockStmt(s.Body)
				return
			}
			// Otherwise fall through to for-range handling
		}
	}

	// Check if In is a CallExpr that looks like a size/count (for C-style loop)
	// Pattern: for i := 0; i < expr.Dim(0); i++
	if call, ok := s.In.(*CallExpr); ok {
		if sel, ok := call.Fun.(*SelectorExpr); ok {
			methodName := sel.Sel.Name
			// Methods that indicate array size/count
			isSizeMethod := methodName == "Dim" || methodName == "Count" || methodName == "Len" || methodName == "Size"
			if isSizeMethod {
				if loopVar, ok := s.Init.(*Identifier); ok {
					// Generate C-style for loop
					g.buf.WriteString("for ")
					g.buf.WriteString(loopVar.Name)
					g.buf.WriteString(" := 0; ")
					g.buf.WriteString(loopVar.Name)
					g.buf.WriteString(" < ")
					g.generateExpr(s.In)
					g.buf.WriteString("; ")
					g.buf.WriteString(loopVar.Name)
					g.buf.WriteString("++ ")
					g.generateBlockStmt(s.Body)
					return
				}
			}
		}
	}

	// Check if Init has __TUPLE__ encoding (from preprocessor for enumerated)
	if id, ok := s.Init.(*Identifier); ok && strings.Contains(id.Name, "__TUPLE__") {
		parts := strings.Split(id.Name, "__TUPLE__")
		if len(parts) == 2 {
			g.buf.WriteString("for ")
			g.buf.WriteString(parts[0])
			g.buf.WriteString(", ")
			g.buf.WriteString(parts[1])
			g.buf.WriteString(" := range ")
			// Unwrap array literal wrapper [x] -> x (added by preprocessor)
			inExpr := s.In
			if arr, ok := s.In.(*ArrayLit); ok && len(arr.Elements) == 1 {
				inExpr = arr.Elements[0]
			}
			g.generateExpr(inExpr)
			g.buf.WriteString(" ")
			g.generateBlockStmt(s.Body)
			return
		}
	}

	// Check for tuple destructuring in for loop: for (a, b) in ...
	// Handles nested tuples: for (i, (a, b)) in ...
	if isTuplePattern(s.Init) {
		g.buf.WriteString("for _, _item := range ")
		g.generateExpr(s.In)
		g.buf.WriteString(" {\n")
		// Generate destructuring assignments
		g.generateDestructuring("_item", s.Init)
		// Generate original body statements
		for _, stmt := range s.Body.List {
			g.generateStmt(stmt)
			g.buf.WriteString("\n")
		}
		g.buf.WriteString("}")
		return
	}

	// Check for C-style loop (In == nil)
	if s.In == nil {
		g.buf.WriteString("for ")
		g.generateExpr(s.Init)
		g.buf.WriteString(" ")
		g.generateBlockStmt(s.Body)
		return
	}

	// Default: for _, v := range collection
	g.buf.WriteString("for _, ")
	g.generateExpr(s.Init)
	g.buf.WriteString(" := range ")
	g.generateExpr(s.In)
	g.buf.WriteString(" ")
	g.generateBlockStmt(s.Body)
}

// isTuplePattern checks if an expression is a tuple pattern (ParenExpr or ArrayLit)
func isTuplePattern(e Expr) bool {
	if _, ok := e.(*ParenExpr); ok {
		return true
	}
	if _, ok := e.(*ArrayLit); ok {
		return true
	}
	return false
}

// generateDestructuring generates assignments to destructure a source variable into a pattern
func (g *Generator) generateDestructuring(source string, pattern Expr) {
	switch p := pattern.(type) {
	case *Identifier:
		// Simple assignment: name := source
		g.buf.WriteString(p.Name)
		g.buf.WriteString(" := ")
		g.buf.WriteString(source)
		g.buf.WriteString("\n")
	case *ParenExpr:
		// Unwrap parens
		g.generateDestructuring(source, p.X)
	case *ArrayLit:
		// Tuple/Array pattern: [a, b]
		for i, elem := range p.Elements {
			// Check if element is a placeholder "_"
			if id, ok := elem.(*Identifier); ok && id.Name == "_" {
				continue
			}
			// Generate source[i] access
			// Note: This assumes source is an array/slice or supports indexing
			// For generic 'any' or 'interface{}', we might need type assertions
			subSource := fmt.Sprintf("%s[%d]", source, i)
			g.generateDestructuring(subSource, elem)
		}
	}
}

func (g *Generator) generateBlockStmt(s *BlockStmt) {
	if s == nil {
		return
	}
	g.buf.WriteString("{\n")
	for _, stmt := range s.List {
		g.generateStmt(stmt)
		g.buf.WriteString("\n")
	}
	g.buf.WriteString("}")
}

func (g *Generator) generateReturnStmt(s *ReturnStmt) {
	g.buf.WriteString("return")
	if len(s.Results) > 0 {
		g.buf.WriteString(" ")
		for i, expr := range s.Results {
			if i > 0 {
				g.buf.WriteString(", ")
			}
			// Check for tuple unpacking in return: return (a, b) -> return a, b
			if paren, ok := expr.(*ParenExpr); ok {
				// If parens contain a comma-separated list (ArrayLit from parseGroupedExpression), unwrap it
				if arr, ok := paren.X.(*ArrayLit); ok {
					for j, elem := range arr.Elements {
						if j > 0 {
							g.buf.WriteString(", ")
						}
						g.generateExpr(elem)
					}
					continue
				}
			}
			// Check for direct ArrayLit which represents tuple in parser
			if arr, ok := expr.(*ArrayLit); ok {
				for j, elem := range arr.Elements {
					if j > 0 {
						g.buf.WriteString(", ")
					}
					g.generateExpr(elem)
				}
				continue
			}
			g.generateExpr(expr)
		}
	}
}

func (g *Generator) generateDeferStmt(s *DeferStmt) {
	g.buf.WriteString("defer func() ")
	g.generateBlockStmt(s.Body)
	g.buf.WriteString("()")
}

func (g *Generator) generateGoStmt(s *GoStmt) {
	g.buf.WriteString("go ")
	g.generateExpr(s.Call)
}

// generateTryCatchStmt generates Go error handling for Swift do/try/catch blocks.
// Swift: do { let x = try foo() } catch { print(error) }
// Go: x, err := foo(); if err != nil { /* catch body */ }
//
// This handles the common test pattern:
//
//	do { try m.update(...); XCTFail("should have thrown") } catch { print(error) }
//
// which becomes:
//
//	if err := m.Update(...); err == nil { t.Fatal("should have thrown") }
func (g *Generator) generateTryCatchStmt(s *TryCatchStmt) {
	// Special handling for the "expect error" pattern
	// Swift: do { try someCall(); XCTFail(...) } catch { print(error) }
	// Go: if err := someCall(); err == nil { t.Fatal("should have thrown") }
	if s.Body != nil && len(s.Body.List) > 0 {
		var throwingCallStmt *ExprStmt
		var hasXCTFail bool
		for _, stmt := range s.Body.List {
			if exprStmt, ok := stmt.(*ExprStmt); ok {
				// Unwrap TryExpr if present to get the actual call
				innerExpr := exprStmt.X
				if tryExpr, isTryExpr := innerExpr.(*TryExpr); isTryExpr {
					innerExpr = tryExpr.X
				}
				if call, isCall := innerExpr.(*CallExpr); isCall {
					funcName := getFuncName(call.Fun)
					if funcName == "XCTFail" || funcName == "t.Fatal" {
						hasXCTFail = true
					} else {
						throwingCallStmt = exprStmt
					}
				}
			}
		}

		if hasXCTFail && throwingCallStmt != nil {
			g.buf.WriteString("if err := ")
			// Generate the throwing call expression
			var expr Expr
			if tryExpr, ok := throwingCallStmt.X.(*TryExpr); ok {
				expr = tryExpr.X
			} else {
				expr = throwingCallStmt.X
			}
			g.generateExpr(expr)
			// Only add () if it's not already a CallExpr
			if _, isCall := expr.(*CallExpr); !isCall {
				g.buf.WriteString("()")
			}
			g.buf.WriteString("; err == nil {\n")
			g.buf.WriteString("\tt.Fatal(\"should have thrown\")\n")
			g.buf.WriteString("}\n")
			return
		}
	}

	// General do/try/catch translation
	// For each statement in the 'do' block:
	//   - If it's `let x = try func()`, transform to `x, err := func()`
	//   - If it's `try func()`, transform to `err := func()`
	//   - If `err != nil`, then generate the catch block.
	var deferredStmts []Stmt
	for _, stmt := range s.Body.List {
		isErrorAssignment := false
		var declName string
		var throwingExpr Expr

		if ds, ok := stmt.(*DeclStmt); ok {
			if vd, ok := ds.Decl.(*VarDecl); ok {
				if tryExpr, ok := vd.Value.(*TryExpr); ok {
					declName = vd.Name.Name
					throwingExpr = tryExpr.X
					isErrorAssignment = true
				}
			}
		} else if es, ok := stmt.(*ExprStmt); ok {
			if tryExpr, ok := es.X.(*TryExpr); ok {
				throwingExpr = tryExpr.X
				isErrorAssignment = true
			}
		}

		if isErrorAssignment {
			// Generate the call to the throwing function
			if declName != "" {
				g.buf.WriteString(declName)
				g.buf.WriteString(", ")
			}
			g.buf.WriteString("err := ")
			g.generateExpr(throwingExpr)
			// Only add () if it's not already a CallExpr
			if _, isCall := throwingExpr.(*CallExpr); !isCall {
				g.buf.WriteString("()")
			}
			g.buf.WriteString("\n")

			// Generate if err != nil { ... }
			g.buf.WriteString("if err != nil {\n")
			if s.CatchBody != nil {
				// Replace implicit 'error' variable with 'err'
				g.generateBlockStmtWithErrVar(s.CatchBody, "err")
			}
			g.buf.WriteString("}\n")

		} else {
			// Regular statement in the 'do' block
			deferredStmts = append(deferredStmts, stmt)
		}
	}

	// Generate any remaining statements that were not error-related assignments
	for _, stmt := range deferredStmts {
		g.generateStmt(stmt)
		g.buf.WriteString("\n")
	}

}

// generateBlockStmtWithErrVar generates a block statement, replacing any 'error' identifier with 'errVarName'
func (g *Generator) generateBlockStmtWithErrVar(s *BlockStmt, errVarName string) {
	if s == nil {
		return
	}
	g.buf.WriteString("{\n")
	for _, stmt := range s.List {
		// Create a transformer to replace 'error' with errVarName
		transformer := &ErrorVarTransformer{oldVar: "error", newVar: errVarName}
		transformedStmt := transformer.Transform(stmt)
		g.generateStmt(transformedStmt.(Stmt)) // Type assertion here
		g.buf.WriteString("\n")
	}
	g.buf.WriteString("}\n")
}

// ErrorVarTransformer transforms Identifier nodes from oldVar to newVar.
type ErrorVarTransformer struct {
	oldVar string
	newVar string
}

func (t *ErrorVarTransformer) Transform(n Node) Node {
	if n == nil {
		return nil
	}
	switch node := n.(type) {
	case *Identifier:
		if node.Name == t.oldVar {
			return &Identifier{BaseNode: node.BaseNode, Name: t.newVar}
		}
	case *ExprStmt:
		node.X = t.Transform(node.X).(Expr)
	case *BlockStmt:
		for i, stmt := range node.List {
			node.List[i] = t.Transform(stmt).(Stmt)
		}
	case *ReturnStmt:
		for i, res := range node.Results {
			node.Results[i] = t.Transform(res).(Expr)
		}
	case *CallExpr:
		node.Fun = t.Transform(node.Fun).(Expr)
		for i, arg := range node.Args {
			node.Args[i].Value = t.Transform(arg.Value).(Expr)
		}
	case *SelectorExpr:
		node.X = t.Transform(node.X).(Expr)
		// Don't transform Sel, it's a field name
	case *BinaryExpr:
		node.Left = t.Transform(node.Left).(Expr)
		node.Right = t.Transform(node.Right).(Expr)
	case *UnaryExpr:
		node.X = t.Transform(node.X).(Expr)
	case *ParenExpr:
		node.X = t.Transform(node.X).(Expr)
	case *TryExpr: // Don't descend into TryExpr, it will be handled by parent logic
		return node
		// Add other statement/expression types as needed
	}
	return n
}

func (g *Generator) generateExpr(expr Expr) {
	switch e := expr.(type) {
	case *Identifier:
		// Apply any variable renames from shadowing
		name := g.getRename(e.Name)

		// Workaround for mysterious duplication bug (e.g. Float32Float32, CpuCpu)
		if len(name) > 3 && len(name)%2 == 0 {
			half := len(name) / 2
			h1 := name[:half]
			h2 := name[half:]
			if h1 == h2 { // Case-sensitive exact match
				// Check if it looks like a known type/device/constant
				known := map[string]bool{
					"Float16": true, "Float32": true, "Float64": true, "Bfloat16": true,
					"Int8": true, "Int16": true, "Int32": true, "Int64": true,
					"Uint8": true, "Uint16": true, "Uint32": true, "Uint64": true,
					"Bool": true,
					"Cpu":  true, "Gpu": true, "CPU": true, "GPU": true,
					"AccessCopy": true, "AccessNoCopyIfContiguous": true,
					"Copy": true, "NoCopy": true,
				}
				if known[h1] {
					name = h1
					// Fix casing for Cpu/Gpu -> CPU/GPU if needed
					if name == "Cpu" {
						name = "CPU"
					}
					if name == "Gpu" {
						name = "GPU"
					}

					// If we are here, we are printing a standalone Identifier (not the Sel part of a SelectorExpr).
					// Known MLX types/constants should be prefixed with "mlx." if they appear standalone.
					// This handles the case where Float32Float32 -> Float32 -> mlx.Float32
					mlxTypes := map[string]bool{
						"Float16": true, "Float32": true, "Float64": true, "Bfloat16": true,
						"Int8": true, "Int16": true, "Int32": true, "Int64": true,
						"Uint8": true, "Uint16": true, "Uint32": true, "Uint64": true,
						"Bool": true, "CPU": true, "GPU": true,
						"AccessCopy": true, "AccessNoCopyIfContiguous": true,
					}
					if mlxTypes[name] {
						name = "mlx." + name
					} else if name == "Copy" {
						name = "mlx.AccessCopy"
					} else if name == "NoCopy" {
						name = "mlx.AccessNoCopyIfContiguous"
					}
				}
			}
		}
		g.buf.WriteString(name)
	case *BasicLit:
		if e.Kind == "STRING" && strings.HasPrefix(e.Value, "MULTILINE:") {
			// Multi-line string: output as Go backtick string with clean formatting
			// Indent each line for readability within Go code
			content := e.Value[len("MULTILINE:"):]
			lines := strings.Split(content, "\n")
			g.buf.WriteString("`\n")
			for i, line := range lines {
				if line != "" {
					g.buf.WriteString("\t")
				}
				g.buf.WriteString(line)
				if i < len(lines)-1 {
					g.buf.WriteString("\n")
				}
			}
			g.buf.WriteString("\n`")
		} else {
			g.buf.WriteString(e.Value)
		}
	case *BinaryExpr:
		// Handle Swift range operators
		if e.Op == "..<" || e.Op == "..." {
			if e.Left == nil && e.Right != nil {
				// Prefix range: ..<X -> mlx.To(X)
				g.buf.WriteString("mlx.To(")
				g.generateExpr(unwrapParenExpr(e.Right))
				g.buf.WriteString(")")
			} else if e.Left != nil && e.Right == nil {
				// Postfix range: X... -> mlx.From(X)
				g.buf.WriteString("mlx.From(")
				g.generateExpr(unwrapParenExpr(e.Left))
				g.buf.WriteString(")")
			} else if e.Left != nil && e.Right != nil {
				// Full range: X ..< Y -> mlx.R(X, Y), X ... Y -> mlx.R(X, Y+1)
				g.buf.WriteString("mlx.R(")
				g.generateExpr(unwrapParenExpr(e.Left))
				g.buf.WriteString(", ")
				if e.Op == "..." {
					g.generateExpr(unwrapParenExpr(e.Right))
					g.buf.WriteString("+1")
				} else {
					g.generateExpr(unwrapParenExpr(e.Right))
				}
				g.buf.WriteString(")")
			} else {
				// Fallback: just output as-is
				g.buf.WriteString(e.Op)
			}
		} else if e.Op == "=" {
			// Handle assignment
			// Check for subscript assignment: arr[idx] = val
			// e.Left might be IndexExpr, LabeledIndexExpr, or MultiLabeledIndexExpr
			if idxExpr, ok := e.Left.(*IndexExpr); ok {
				g.generateExpr(idxExpr.X)
				g.buf.WriteString(".IndexPut(")
				g.generateExpr(e.Right)
				g.buf.WriteString(", ")
				for i, idx := range idxExpr.Indices {
					if i > 0 {
						g.buf.WriteString(", ")
					}
					g.generateExpr(idx)
				}
				g.buf.WriteString(")")
			} else if labeledIdx, ok := e.Left.(*LabeledIndexExpr); ok {
				// Labeled subscript assignment: a[stride: -1] = val -> strideSliceSet(a, -1, -1, val)
				if labeledIdx.Label == "stride" {
					g.buf.WriteString("strideSliceSet(")
					g.generateExpr(labeledIdx.X)
					g.buf.WriteString(", ")
					g.generateExpr(labeledIdx.Value)
					g.buf.WriteString(", -1, ")
					g.generateExpr(e.Right)
					g.buf.WriteString(")")
				} else {
					// Generic labeled subscript assignment
					g.generateExpr(labeledIdx.X)
					g.buf.WriteString("[")
					g.buf.WriteString(labeledIdx.Label)
					g.buf.WriteString(": ")
					g.generateExpr(labeledIdx.Value)
					g.buf.WriteString("] = ")
					g.generateExpr(e.Right)
				}
			} else if multiIdx, ok := e.Left.(*MultiLabeledIndexExpr); ok {
				// Multi-labeled subscript assignment: a[stride: -2, axis: 1] = val -> strideSliceSet(a, stride, axis, val)
				if isStrideAxisSubscript(multiIdx.Args) {
					stride, axis := extractStrideAxis(multiIdx.Args)
					g.buf.WriteString("strideSliceSet(")
					g.generateExpr(multiIdx.X)
					g.buf.WriteString(", ")
					g.generateExpr(stride)
					g.buf.WriteString(", ")
					g.generateExpr(axis)
					g.buf.WriteString(", ")
					g.generateExpr(e.Right)
					g.buf.WriteString(")")
				} else if isFromStrideAxisSubscript(multiIdx.Args) {
					from, stride, axis := extractFromStrideAxis(multiIdx.Args)
					g.buf.WriteString("strideSliceFromSet(")
					g.generateExpr(multiIdx.X)
					g.buf.WriteString(", ")
					g.generateExpr(from)
					g.buf.WriteString(", ")
					g.generateExpr(stride)
					g.buf.WriteString(", ")
					g.generateExpr(axis)
					g.buf.WriteString(", ")
					g.generateExpr(e.Right)
					g.buf.WriteString(")")
				} else {
					// Generic multi-labeled subscript assignment
					g.generateExpr(multiIdx.X)
					g.buf.WriteString("[")
					for i, arg := range multiIdx.Args {
						if i > 0 {
							g.buf.WriteString(", ")
						}
						g.buf.WriteString(arg.Label)
						g.buf.WriteString(": ")
						g.generateExpr(arg.Value)
					}
					g.buf.WriteString("] = ")
					g.generateExpr(e.Right)
				}
			} else {
				g.generateExpr(e.Left)
				g.buf.WriteString(" ")
				g.buf.WriteString(e.Op)
				g.buf.WriteString(" ")
				g.generateExpr(e.Right)
			}
		} else {
			g.generateExpr(e.Left)
			g.buf.WriteString(" ")
			g.buf.WriteString(e.Op)
			g.buf.WriteString(" ")
			g.generateExpr(e.Right)
		}
	case *UnaryExpr:
		// Handle prefix range operators: ..<X -> mlx.To(X)
		if e.Op == "..<" {
			g.buf.WriteString("mlx.To(")
			g.generateExpr(e.X)
			g.buf.WriteString(")")
		} else {
			g.buf.WriteString(e.Op)
			g.generateExpr(e.X)
		}
	case *TypeAssertExpr:
		g.generateExpr(e.X)
		g.buf.WriteString(".(")
		// Map Swift types to Go types
		if id, ok := e.Type.(*Identifier); ok {
			g.buf.WriteString(mapType(id.Name))
		} else {
			g.generateExpr(e.Type)
		}
		g.buf.WriteString(")")
	case *TypeCastExpr:
		// Swift type casts translate to Go type assertions
		// as! T -> x.(T) - forced cast, panics if fails (Go type assertion)
		// as? T -> x.(T) with ok check (usually in if-let, handled separately)
		// as T -> x.(T) - guaranteed cast (same as as! in Go)
		g.generateExpr(e.X)
		g.buf.WriteString(".(")
		// Map Swift types to Go types
		if id, ok := e.Type.(*Identifier); ok {
			g.buf.WriteString(mapType(id.Name))
		} else {
			g.generateExpr(e.Type)
		}
		g.buf.WriteString(")")
	case *ParenExpr:
		g.buf.WriteString("(")
		g.generateExpr(e.X)
		g.buf.WriteString(")")
	case *TernaryExpr:
		// func() T { if cond { return then } return else }()
		// We need to infer type T. For now assume it's same as 'then' expr?
		// Or use interface{}?
		// Let's try to do it inline if possible or use helper.
		// Since we don't handle generics well here, let's use a closure.
		g.buf.WriteString("func() interface{} { if ")
		g.generateExpr(e.Cond)
		g.buf.WriteString(" { return ")
		g.generateExpr(e.Then)
		g.buf.WriteString(" }; return ")
		g.generateExpr(e.Else)
		g.buf.WriteString(" }()")
	case *IfExpr:
		retType := inferGoType(e)
		g.buf.WriteString("func() " + retType + " {\n")

		// Recursively build nested IfStmt with explicit returns
		var makeStmt func(e *IfExpr) *IfStmt
		makeStmt = func(start *IfExpr) *IfStmt {
			thenBlock := addImplicitReturn(start.Then)
			var elseStmt Stmt
			if start.Else != nil {
				if nestedIf, ok := start.Else.(*IfExpr); ok {
					// Recursively convert IfExpr to IfStmt
					// IfExpr implements Stmt so we can just put it, but we need to transform it
					// to apply implicit returns.

					// However, generateIfStmt expects Else to be *IfStmt or Block.
					// If we construct a proper IfStmt, generateIfStmt handles it.
					// So elseStmt should be *IfStmt.
					elseStmt = makeStmt(nestedIf)
				} else if block, ok := start.Else.(*BlockStmt); ok {
					elseStmt = addImplicitReturn(block)
				}
			}
			return &IfStmt{
				BaseNode: start.BaseNode,
				Cond:     start.Cond,
				Body:     thenBlock,
				Else:     elseStmt,
			}
		}

		stmt := makeStmt(e)
		// We need to indent the body of the closure
		g.generateIfStmt(stmt)
		g.buf.WriteString("}()")
	case *OptionalChainingExpr:
		// Handles x?.prop -> func() *T { if x == nil { return nil }; return x.Prop }()
		// Limitation: doesn't know return type T easily without analysis.
		// Using interface{} for now, or maybe rely on type inference if we knew more.
		// Let's try to assume x is a pointer and accessing Prop returns something.
		g.buf.WriteString("func() interface{} { if ")
		g.generateExpr(e.X)
		g.buf.WriteString(" == nil { return nil }; return ")
		g.generateExpr(e.X)
		g.buf.WriteString(".")
		name := e.Sel.Name
		if len(name) > 0 {
			name = strings.ToUpper(name[:1]) + name[1:]
		}
		g.buf.WriteString(name)
		g.buf.WriteString(" }()")
	case *CallExpr:
		// Check for implicit .stride(to: -1) which might be parsed as CallExpr(SelectorExpr(nil, "stride"))
		// Swift: arr[0..., .stride(to: -1)]
		if sel, ok := e.Fun.(*SelectorExpr); ok && sel.X == nil && sel.Sel.Name == "stride" {
			// Generate appropriate MLX stride/slice helper
			// Assuming .stride(to: -1) maps to something like mlx.Arg(0, -1, 1) or mlx.Slice(nil, nil, -1)
			// For now, mapping to mlx.Arg(0, -1, 1) as a placeholder for reversed slice
			g.buf.WriteString("mlx.Arg(0, -1, 1)")
			return
		}

		// Check for type initializer calls: [String: String]() -> make(map[string]string)
		// or [Type]() -> make([]Type, 0)
		if len(e.Args) == 0 {
			switch funType := e.Fun.(type) {
			case *MapType:
				g.buf.WriteString("make(")
				g.generateExpr(funType)
				g.buf.WriteString(")")
				return
			case *SliceType:
				g.buf.WriteString("make(")
				g.generateExpr(funType)
				g.buf.WriteString(", 0)")
				return
			case *DictLit:
				// Check if this DictLit looks like a type (e.g., [String: String]() -> map[string]string)
				// This happens when parser treats [Type: Type] as a dict literal
				if isTypelikeDictLit(funType) {
					g.buf.WriteString("make(map[")
					// Generate key type
					g.generateTypeFromExpr(funType.Keys[0])
					g.buf.WriteString("]")
					// Generate value type
					g.generateTypeFromExpr(funType.Values[0])
					g.buf.WriteString(")")
					return
				}
			}
		}
		// Check for generic function call: f[T](args) represented as IndexExpr
		// Handles both simple identifiers and selector expressions (mlx.NewScalar[T])
		// Generate Go generic syntax: FuncName[TypeArg](args) or pkg.FuncName[TypeArg](args)
		if indexExpr, ok := e.Fun.(*IndexExpr); ok {
			// Handle simple identifier: FuncName[T](args)
			if id, ok := indexExpr.X.(*Identifier); ok {
				g.buf.WriteString(id.Name)
				g.buf.WriteString("[")
				for i, idx := range indexExpr.Indices {
					if i > 0 {
						g.buf.WriteString(", ")
					}
					g.generateExpr(idx)
				}
				g.buf.WriteString("]")
				g.buf.WriteString("(")
				for i, arg := range e.Args {
					if i > 0 {
						g.buf.WriteString(", ")
					}
					g.generateExpr(arg.Value)
				}
				g.buf.WriteString(")")
				return
			}
			// Handle selector expression: pkg.FuncName[T](args) (e.g., mlx.NewScalar[float16])
			if sel, ok := indexExpr.X.(*SelectorExpr); ok {
				g.generateExpr(sel)
				g.buf.WriteString("[")
				for i, idx := range indexExpr.Indices {
					if i > 0 {
						g.buf.WriteString(", ")
					}
					g.generateExpr(idx)
				}
				g.buf.WriteString("]")
				g.buf.WriteString("(")
				for i, arg := range e.Args {
					if i > 0 {
						g.buf.WriteString(", ")
					}
					g.generateExpr(arg.Value)
				}
				g.buf.WriteString(")")
				return
			}
		}
		g.generateExpr(e.Fun)
		g.buf.WriteString("(")
		// Check if any arg wants to be on its own line
		hasNewlines := false
		for _, arg := range e.Args {
			if arg.Newline {
				hasNewlines = true
				break
			}
		}
		for i, arg := range e.Args {
			if hasNewlines && arg.Newline {
				g.buf.WriteString("\n\t\t")
			} else if i > 0 {
				g.buf.WriteString(", ")
			}
			g.generateExpr(arg.Value)
			// Add "..." suffix for variadic arguments
			if arg.Variadic {
				g.buf.WriteString("...")
			}
			// Add trailing comma for multiline args (Go allows trailing comma)
			if hasNewlines {
				g.buf.WriteString(",")
			}
			if arg.Comment != "" {
				g.buf.WriteString(" // ")
				g.buf.WriteString(arg.Comment)
			}
		}
		if hasNewlines {
			g.buf.WriteString("\n\t")
		}
		g.buf.WriteString(")")
	case *ClosureExpr:
		g.buf.WriteString("func(")
		var paramNames []string
		for i, param := range e.Params {
			if i > 0 {
				g.buf.WriteString(", ")
			}
			g.buf.WriteString(param.Name)
			if param.Type != "" {
				g.buf.WriteString(" ")
				g.buf.WriteString(mapType(param.Type))
			}
			paramNames = append(paramNames, param.Name)
		}
		g.buf.WriteString(")")
		if e.ReturnType != "" {
			g.buf.WriteString(" ")
			g.buf.WriteString(mapType(e.ReturnType))
		}
		g.buf.WriteString(" ")
		g.pushParams(paramNames)
		// Register parameter types in TypeContext for correct code generation
		// This ensures slice indexing (x[0]) vs array indexing (x.MustIndex(0)) is correct
		if tc := GetCurrentTypeContext(); tc != nil {
			for _, param := range e.Params {
				if param.Type != "" {
					goType := mapType(param.Type)
					if goType == "[]*mlx.Array" {
						tc.SetVar(param.Name, TypeArraySlice)
					} else if goType == "*mlx.Array" {
						tc.SetVar(param.Name, TypeArray)
					} else if isScalarGoType(goType) {
						tc.SetVar(param.Name, TypeScalar)
					} else if isPrimitiveSliceGoType(goType) {
						tc.SetVar(param.Name, TypePrimitiveSlice)
					}
				}
			}
		}
		g.generateBlockStmt(e.Body)
		g.clearParams()
	case *FuncLit:
		// Anonymous function literal: func() { ... }
		g.buf.WriteString("func(")
		var paramNames []string
		for i, param := range e.Params {
			if i > 0 {
				g.buf.WriteString(", ")
			}
			g.buf.WriteString(param.Name)
			paramNames = append(paramNames, param.Name)
		}
		g.buf.WriteString(") ")
		g.pushParams(paramNames)
		g.generateBlockStmt(e.Body)
		g.clearParams()
	case *TypedFuncLit:
		// Typed anonymous function literal: func(i int) *mlx.Array { ... }
		g.buf.WriteString("func(")
		var paramNames []string
		for i, param := range e.Params {
			if i > 0 {
				g.buf.WriteString(", ")
			}
			g.buf.WriteString(param.Name)
			if param.Type != "" {
				g.buf.WriteString(" ")
				g.buf.WriteString(mapType(param.Type))
			}
			paramNames = append(paramNames, param.Name)
		}
		g.buf.WriteString(")")
		if e.ReturnType != "" {
			g.buf.WriteString(" ")
			g.buf.WriteString(mapType(e.ReturnType))
		}
		g.buf.WriteString(" ")
		g.pushParams(paramNames)
		g.generateBlockStmt(e.Body)
		g.clearParams()
	case *MethodRefExpr:
		// Swift method reference: Type.method(label:) -> Go: Type.MethodLabel
		// For now, output a comment placeholder since Go doesn't have direct equivalent
		// The generator that uses this should handle it specially
		g.buf.WriteString("/* method ref: ")
		g.generateExpr(e.Method)
		g.buf.WriteString("(")
		for i, label := range e.Labels {
			if i > 0 {
				g.buf.WriteString(", ")
			}
			g.buf.WriteString(label)
			g.buf.WriteString(":")
		}
		g.buf.WriteString(") */")
		g.buf.WriteString("nil") // Placeholder value
	case *ArrayLit:
		// Attempt to infer type from first element
		typ := inferArrayElementType(e.Elements)
		g.buf.WriteString("[]" + typ + "{")
		for i, el := range e.Elements {
			if i > 0 {
				g.buf.WriteString(", ")
			}
			g.generateExpr(el)
		}
		g.buf.WriteString("}")
	case *TypedArrayLit:
		// Typed array literal with explicit Go type
		g.buf.WriteString("[]" + e.Type + "{")
		for i, el := range e.Elements {
			if i > 0 {
				g.buf.WriteString(", ")
			}
			g.generateExpr(el)
		}
		g.buf.WriteString("}")
	case *FixedArrayLit:
		// Fixed-size array literal like [2]int{1, 2}
		fmt.Fprintf(&g.buf, "[%d]%s{", e.Size, e.Type)
		for i, el := range e.Elements {
			if i > 0 {
				g.buf.WriteString(", ")
			}
			g.generateExpr(el)
		}
		g.buf.WriteString("}")
	case *CompositeLit:
		// Go composite literal: Type{elem1, elem2, ...}
		g.generateExpr(e.Type)
		g.buf.WriteString("{")
		for i, el := range e.Elts {
			if i > 0 {
				g.buf.WriteString(", ")
			}
			g.generateExpr(el)
		}
		g.buf.WriteString("}")
	case *SelectorExpr:
		if e.X == nil {
			// Implicit member access (Swift .enumCase) that wasn't transformed by rules.
			// This is invalid Go syntax - output a placeholder to make the error visible.
			g.buf.WriteString("/* UNTRANSLATED: .")
			g.buf.WriteString(e.Sel.Name)
			g.buf.WriteString(" */nil")
			return
		}
		g.generateExpr(e.X)
		g.buf.WriteString(".")
		// Capitalize field name if it starts with lowercase (Go exported fields)
		fieldName := e.Sel.Name
		if len(fieldName) > 0 && fieldName[0] >= 'a' && fieldName[0] <= 'z' {
			// Check if this looks like a struct field access (not a method call)
			// Methods typically have specific names we should preserve
			if !isKnownMethod(fieldName) {
				fieldName = strings.ToUpper(fieldName[:1]) + fieldName[1:]
			}
		}
		g.buf.WriteString(fieldName)
	case *SliceIndexExpr:
		// Go slice indexing: s[0] (not MLX array)
		g.generateExpr(e.X)
		g.buf.WriteString("[")
		g.generateExpr(e.Index)
		g.buf.WriteString("]")
	case *GenericInstExpr:
		// Go generic type instantiation: Type[T] or mlx.ToSlice[float32]
		g.generateExpr(e.X)
		g.buf.WriteString("[")
		for i, arg := range e.TypeArgs {
			if i > 0 {
				g.buf.WriteString(", ")
			}
			g.generateExpr(arg)
		}
		g.buf.WriteString("]")
	case *IndexExpr:
		// Check if any index is a range expression (BinaryExpr with ..< or ..., or UnaryExpr with ..<)
		hasRangeIndex := false
		for _, idx := range e.Indices {
			if bin, ok := idx.(*BinaryExpr); ok && (bin.Op == "..<" || bin.Op == "...") {
				hasRangeIndex = true
				break
			}
			if unary, ok := idx.(*UnaryExpr); ok && unary.Op == "..<" {
				hasRangeIndex = true
				break
			}
		}

		// Check if X is a call to a method that returns a slice (not an MLX array)
		// In that case, use bracket notation instead of .Index()
		useBracketNotation := isSliceReturningExpr(e.X)

		// Check if e.X is a CallExpr to makeIntSlice
		if call, ok := e.X.(*CallExpr); ok {
			if id, ok := call.Fun.(*Identifier); ok {
				if id.Name == "makeIntSlice" {
					useBracketNotation = true
				}
			}
		}

		// Check if this is multi-array indexing (all indices are array variable names)
		// Swift's a[i1, i2] does element-wise indexing, but Go's MustIndex does outer product
		// For element-wise, we need to use MustGather
		isMultiArrayIndex := len(e.Indices) == 2 && !hasRangeIndex && !useBracketNotation && g.isArrayIndexPattern(e.Indices)

		if isMultiArrayIndex {
			// Element-wise array indexing: a[i1, i2] -> mlx.Reshape(mlx.Gather(...), broadcastShape(i1, i2)...)
			// Note: Using broadcastShape helper to handle cases where i1 and i2 have different shapes
			g.buf.WriteString("mlx.Reshape(mlx.Gather(")
			g.generateExpr(e.X)
			g.buf.WriteString(", []*mlx.Array{")
			g.generateExpr(e.Indices[0])
			g.buf.WriteString(", ")
			g.generateExpr(e.Indices[1])
			g.buf.WriteString("}, []int{0, 1}, []int{1, 1}), broadcastShape(")
			g.generateExpr(e.Indices[0])
			g.buf.WriteString(", ")
			g.generateExpr(e.Indices[1])
			g.buf.WriteString(")...)")
		} else if hasRangeIndex {
			// Check if base is a primitive slice - use Go slice notation instead of .MustIndex()
			isPrimitiveSlice := false
			if id, ok := e.X.(*Identifier); ok {
				if tc := GetCurrentTypeContext(); tc != nil {
					if tc.GetVar(id.Name) == TypePrimitiveSlice {
						isPrimitiveSlice = true
					}
				}
			}

			if isPrimitiveSlice && len(e.Indices) == 1 {
				// Primitive slice with range: arr[start..<end] -> arr[start:end]
				if bin, ok := e.Indices[0].(*BinaryExpr); ok && (bin.Op == "..<" || bin.Op == "...") {
					g.generateExpr(e.X)
					g.buf.WriteString("[")
					if bin.Left != nil {
						g.generateExpr(bin.Left)
					}
					g.buf.WriteString(":")
					if bin.Right != nil {
						g.generateExpr(bin.Right)
						if bin.Op == "..." {
							g.buf.WriteString("+1")
						}
					}
					g.buf.WriteString("]")
				} else {
					// Fallback for other patterns
					g.generateExpr(e.X)
					g.buf.WriteString("[")
					g.generateExpr(e.Indices[0])
					g.buf.WriteString("]")
				}
			} else {
				// MLX array range subscript: a[1 ..< 3] -> a.MustIndex(mlx.R(1, 3))
				g.generateExpr(e.X)
				g.buf.WriteString(".MustIndex(")
				for i, index := range e.Indices {
					if i > 0 {
						g.buf.WriteString(", ")
					}
					if bin, ok := index.(*BinaryExpr); ok && (bin.Op == "..<" || bin.Op == "...") {
						// Handle range expressions in subscripts
						if bin.Right == nil {
							// Postfix range: X... -> mlx.From(X)
							g.buf.WriteString("mlx.From(")
							g.generateExpr(unwrapParenExpr(bin.Left))
							g.buf.WriteString(")")
						} else if bin.Left == nil {
							// Prefix range: ..<X -> mlx.To(X)
							g.buf.WriteString("mlx.To(")
							g.generateExpr(unwrapParenExpr(bin.Right))
							g.buf.WriteString(")")
						} else {
							// Full range: X ..< Y -> mlx.R(X, Y), X ... Y -> mlx.R(X, Y+1)
							g.buf.WriteString("mlx.R(")
							g.generateExpr(unwrapParenExpr(bin.Left))
							g.buf.WriteString(", ")
							if bin.Op == "..." {
								// Closed/inclusive range: need to add 1 to make it exclusive for mlx.R
								g.generateExpr(unwrapParenExpr(bin.Right))
								g.buf.WriteString("+1")
							} else {
								g.generateExpr(unwrapParenExpr(bin.Right))
							}
							g.buf.WriteString(")")
						}
					} else if unary, ok := index.(*UnaryExpr); ok && unary.Op == "..<" {
						// Prefix range as UnaryExpr: ..<X -> mlx.To(X)
						g.buf.WriteString("mlx.To(")
						g.generateExpr(unwrapParenExpr(unary.X))
						g.buf.WriteString(")")
					} else {
						g.generateExpr(index)
					}
				}
				g.buf.WriteString(")")
			}
		} else if useBracketNotation {
			// Slice access: shape[0] -> Shape()[0]
			g.generateExpr(e.X)
			g.buf.WriteString("[")
			for i, index := range e.Indices {
				if i > 0 {
					g.buf.WriteString("][")
				}
				g.generateExpr(index)
			}
			g.buf.WriteString("]")
		} else {
			// MLX array index: a[0] -> a.MustIndex(0)
			g.generateExpr(e.X)
			g.buf.WriteString(".MustIndex(")
			for i, index := range e.Indices {
				if i > 0 {
					g.buf.WriteString(", ")
				}
				g.generateExpr(index)
			}
			g.buf.WriteString(")")
		}
	case *LabeledIndexExpr:
		// Swift labeled subscript: result[unwrapping: "a"] -> result.MustGet("a")
		// For "unwrapping" label, generate MustGet method call
		if e.Label == "unwrapping" {
			g.generateExpr(e.X)
			g.buf.WriteString(".MustGet(")
			g.generateExpr(e.Value)
			g.buf.WriteString(")")
		} else if e.Label == "stride" {
			// Swift: a[stride: -1] -> strideSlice(a, -1, -1) (default axis is last dimension)
			g.buf.WriteString("strideSlice(")
			g.generateExpr(e.X)
			g.buf.WriteString(", ")
			g.generateExpr(e.Value)
			g.buf.WriteString(", -1)")
		} else {
			// For other labels, generate a generic subscript call
			g.generateExpr(e.X)
			g.buf.WriteString("[")
			g.buf.WriteString(e.Label)
			g.buf.WriteString(": ")
			g.generateExpr(e.Value)
			g.buf.WriteString("]")
		}
	case *MultiLabeledIndexExpr:
		// Multi-argument labeled subscript - check for stride patterns
		// Swift: a[stride: -1, axis: 0] -> strideSlice(a, -1, 0)
		// Swift: a[from: 1, stride: 2, axis: -1] -> strideSliceFrom(a, 1, 2, -1)
		if isStrideAxisSubscript(e.Args) {
			stride, axis := extractStrideAxis(e.Args)
			g.buf.WriteString("strideSlice(")
			g.generateExpr(e.X)
			g.buf.WriteString(", ")
			g.generateExpr(stride)
			g.buf.WriteString(", ")
			g.generateExpr(axis)
			g.buf.WriteString(")")
		} else if isFromStrideAxisSubscript(e.Args) {
			from, stride, axis := extractFromStrideAxis(e.Args)
			g.buf.WriteString("strideSliceFrom(")
			g.generateExpr(e.X)
			g.buf.WriteString(", ")
			g.generateExpr(from)
			g.buf.WriteString(", ")
			g.generateExpr(stride)
			g.buf.WriteString(", ")
			g.generateExpr(axis)
			g.buf.WriteString(")")
		} else if isIndexAxisSubscript(e.Args) {
			// Swift: a[1, axis: -1] -> mlx.SqueezeAxis(a.MustTakeAxis(mlx.NewArray([]int{1}), int32(-1)), int(axis))
			// Pattern: [positional_index, axis: axis_value]
			index, axis := extractIndexAxis(e.Args)
			g.buf.WriteString("mlx.SqueezeAxis(")
			g.generateExpr(e.X)
			g.buf.WriteString(".MustTakeAxis(mlx.NewArray([]int{")
			g.generateExpr(index)
			g.buf.WriteString("}), int32(")
			g.generateExpr(axis)
			g.buf.WriteString(")), int(")
			g.generateExpr(axis)
			g.buf.WriteString("))")
		} else {
			// Default: generate as method call based on labels
			g.generateExpr(e.X)
			g.buf.WriteString(".")
			// Determine method name from labels
			methodName := multiLabeledMethodName(e.Args)
			g.buf.WriteString(methodName)
			g.buf.WriteString("(")
			for i, arg := range e.Args {
				if i > 0 {
					g.buf.WriteString(", ")
				}
				g.generateExpr(arg.Value)
				if arg.Variadic {
					g.buf.WriteString("...")
				}
			}
			g.buf.WriteString(")")
		}
	case *OptionalType:
		// Check if the inner type is already a pointer type (like MLXArray -> *mlx.Array)
		// In that case, don't add another * as the pointer is already nullable
		if id, ok := e.Type.(*Identifier); ok {
			goType := mapType(id.Name)
			if len(goType) > 0 && goType[0] == '*' {
				// Already a pointer type, just use it directly
				g.buf.WriteString(goType)
				return
			}
		}
		g.buf.WriteString("*") // Pointer for optional
		g.generateExpr(e.Type)
	case *DictLit:
		// Infer value type from first value
		valueType := "string"
		if len(e.Values) > 0 {
			valueType = inferDictValueType(e.Values[0])
		}
		g.buf.WriteString("map[string]" + valueType + "{")
		for i, k := range e.Keys {
			if i > 0 {
				g.buf.WriteString(", ")
			}
			g.generateExpr(k)
			g.buf.WriteString(": ")
			g.generateExpr(e.Values[i])
		}
		g.buf.WriteString("}")
	case *SliceType:
		// Swift [MLXArray] -> Go []*mlx.Array
		g.buf.WriteString("[]")
		g.generateExpr(e.Elem)
	case *MapType:
		// Swift [String: MLXArray] -> Go map[string]*mlx.Array
		g.buf.WriteString("map[")
		g.generateExpr(e.Key)
		g.buf.WriteString("]")
		g.generateExpr(e.Value)
	case *FuncType:
		// Check if this is a Swift tuple type (no results)
		if len(e.Results) == 0 {
			// (Type1, Type2, ...)
			g.buf.WriteString("(")
			for i, param := range e.Params {
				if i > 0 {
					g.buf.WriteString(", ")
				}
				g.generateTypeFromExpr(param)
			}
			g.buf.WriteString(")")
			return
		}

		// Swift (ParamTypes) -> ReturnType -> Go func(ParamTypes) ReturnType
		g.buf.WriteString("func(")
		for i, param := range e.Params {
			if i > 0 {
				g.buf.WriteString(", ")
			}
			g.generateTypeFromExpr(param)
		}
		g.buf.WriteString(")")

		if len(e.Results) > 0 {
			g.buf.WriteString(" ")

			// Collect all return types, flattening any tuples
			var flatResults []Expr
			var flatten func(Expr)
			flatten = func(expr Expr) {
				if ft, ok := expr.(*FuncType); ok && len(ft.Results) == 0 {
					// Tuple type - flatten its params
					for _, p := range ft.Params {
						flatten(p)
					}
				} else {
					flatResults = append(flatResults, expr)
				}
			}

			for _, ret := range e.Results {
				flatten(ret)
			}

			if len(flatResults) == 1 {
				g.generateTypeFromExpr(flatResults[0])
			} else {
				g.buf.WriteString("(")
				for i, ret := range flatResults {
					if i > 0 {
						g.buf.WriteString(", ")
					}
					g.generateTypeFromExpr(ret)
				}
				g.buf.WriteString(")")
			}
		}
	case *TryExpr:
		// Swift try expressions - for now, just emit the inner expression
		// The actual error handling is done in TryCatchStmt generation
		// In a simple case like `let x = try foo()`, this becomes `x := foo()`
		// The caller (TryCatchStmt) handles adding error checking
		g.generateExpr(e.X)
	case *TypeExpr:
		// Handle basic type mapping
		goType := mapType(e.Name)

		if len(e.Generics) > 0 {
			// This is a generic type instantiation

			// Special handling for NestedItem
			if e.Name == "NestedItem" {
				// NestedItem<Key, Value> -> *mlx.NestedItem[Value]
				g.buf.WriteString("*mlx.NestedItem[")
				if len(e.Generics) >= 2 {
					g.generateExpr(e.Generics[1])
				} else if len(e.Generics) == 1 {
					g.generateExpr(e.Generics[0])
				} else {
					g.buf.WriteString("interface{}")
				}
				g.buf.WriteString("]")
				return
			}
			if e.Name == "NestedDictionary" {
				// NestedDictionary<Key, Value> -> *mlx.NestedDictionary[Value]
				g.buf.WriteString("*mlx.NestedDictionary[")
				if len(e.Generics) >= 2 {
					g.generateExpr(e.Generics[1])
				} else if len(e.Generics) == 1 {
					g.generateExpr(e.Generics[0])
				} else {
					g.buf.WriteString("interface{}")
				}
				g.buf.WriteString("]")
				return
			}

			// Special handling for Complex<Float> -> complex64, Complex<Double> -> complex128
			if e.Name == "Complex" && len(e.Generics) == 1 {
				if id, ok := e.Generics[0].(*Identifier); ok {
					switch id.Name {
					case "Float":
						g.buf.WriteString("complex64")
						return
					case "Double":
						g.buf.WriteString("complex128")
						return
					}
				}
				// Default Complex -> complex64
				g.buf.WriteString("complex64")
				return
			}

			// Default generic handling: Type[T]
			g.buf.WriteString(goType)
			g.buf.WriteString("[")
			for i, gen := range e.Generics {
				if i > 0 {
					g.buf.WriteString(", ")
				}
				g.generateExpr(gen)
			}
			g.buf.WriteString("]")
		} else {
			g.buf.WriteString(goType)
		}
	}
}

// generateTypeFromExpr generates Go type from a Swift type expression
func (g *Generator) generateTypeFromExpr(e Expr) {
	if e == nil {
		return
	}
	switch t := e.(type) {
	case *Identifier:
		g.buf.WriteString(mapType(t.Name))
	case *OptionalType:
		// Check if inner type maps to an already-nilable Go type (pointer, slice, map)
		// to avoid generating **Type for things like MLXArray?
		if isNilableType(t.Type) {
			// Already nilable, just generate inner
			g.generateTypeFromExpr(t.Type)
		} else {
			g.buf.WriteString("*")
			g.generateTypeFromExpr(t.Type)
		}
	case *SliceType:
		g.buf.WriteString("[]")
		g.generateTypeFromExpr(t.Elem)
	case *MapType:
		g.buf.WriteString("map[")
		g.generateTypeFromExpr(t.Key)
		g.buf.WriteString("]")
		g.generateTypeFromExpr(t.Value)
	case *DictLit:
		// Fallback for when parser produces DictLit in type position (e.g. [String:String])
		if len(t.Keys) > 0 && len(t.Values) > 0 {
			g.buf.WriteString("map[")
			g.generateTypeFromExpr(t.Keys[0])
			g.buf.WriteString("]")
			g.generateTypeFromExpr(t.Values[0])
		}
	case *ArrayLit:
		// Fallback for [T] parsed as ArrayLit
		if len(t.Elements) > 0 {
			g.buf.WriteString("[]")
			g.generateTypeFromExpr(t.Elements[0])
		}
	default:
		// Fallback: generate the expression as-is
		g.generateExpr(e)
	}
}

// isNilableType checks if the type expression corresponds to a Go type that is naturally nilable
func isNilableType(e Expr) bool {
	switch t := e.(type) {
	case *SliceType, *MapType, *OptionalType:
		return true
	case *Identifier:
		// Check mapped type
		mapped := mapType(t.Name)
		return isNilableGoType(mapped)
	case *UnaryExpr:
		// UnaryExpr with "*" operator represents a pointer type, which is nilable
		if t.Op == "*" {
			return true
		}
	case *SelectorExpr:
		// SelectorExpr like mlx.Array - check if it's a pointer type when used in contexts
		// For types like *mlx.Array represented as SelectorExpr, we generate the full type
		// This is typically already a pointer type
		return false
	}
	return false
}

// isNilableGoType checks if a Go type string is naturally nilable (pointer, slice, map, interface).
func isNilableGoType(goType string) bool {
	return strings.HasPrefix(goType, "*") ||
		strings.HasPrefix(goType, "[]") ||
		strings.HasPrefix(goType, "map[") ||
		goType == "interface{}" ||
		goType == "any"
}

// swiftOnlyTypes are types that only exist in Swift and should be filtered out of generated Go code.
var swiftOnlyTypes = map[string]bool{
	"KeyedDecodingContainer":       true,
	"Decoder":                      true,
	"CodingKey":                    true,
	"JSONDecoder":                  true,
	"KeyedEncodingContainer":       true,
	"Encoder":                      true,
	"JSONEncoder":                  true,
	"SingleValueDecodingContainer": true,
	"SingleValueEncodingContainer": true,
	"UnkeyedDecodingContainer":     true,
	"UnkeyedEncodingContainer":     true,
}

// isSwiftOnlyType checks if a type name is a Swift-only type that should be filtered out.
func isSwiftOnlyType(typeName string) bool {
	// Check the base type name (without generics or modifiers)
	baseName := typeName
	if idx := strings.Index(typeName, "<"); idx != -1 {
		baseName = typeName[:idx]
	}
	if strings.HasPrefix(baseName, "*") {
		baseName = baseName[1:]
	}
	if strings.HasPrefix(baseName, "[]") {
		baseName = baseName[2:]
	}
	return swiftOnlyTypes[baseName]
}

// ========================================
// High-level generation APIs for code generators
// ========================================

// GenerateProtocol generates a Go interface from a Swift protocol declaration.
// Handles protocol inheritance, method signatures, and property getters.
//
// Example:
//
//	protocol KVCache: Evaluatable {
//	  var offset: Int { get }
//	  func update(keys: MLXArray, values: MLXArray) -> (MLXArray, MLXArray)
//	}
//
// Generates:
//
//	type KVCache interface {
//	  Evaluatable
//	  Offset() int
//	  Update(keys *mlx.Array, values *mlx.Array) (*mlx.Array, *mlx.Array)
//	}
func GenerateProtocol(proto *ProtocolDecl) string {
	if proto == nil || proto.Name == nil {
		return ""
	}

	var buf strings.Builder

	// Doc comment
	if proto.Doc != "" {
		for _, line := range strings.Split(proto.Doc, "\n") {
			line = strings.TrimSpace(line)
			if line != "" {
				buf.WriteString("// ")
				buf.WriteString(line)
				buf.WriteString("\n")
			}
		}
	}

	// Interface declaration
	buf.WriteString("type ")
	buf.WriteString(proto.Name.Name)
	buf.WriteString(" interface {\n")

	// Inherited protocols (embedded interfaces)
	if len(proto.Inherits) > 0 {
		for _, inh := range proto.Inherits {
			buf.WriteString("\t")
			buf.WriteString(inh.Name)
			buf.WriteString("\n")
		}
		buf.WriteString("\n")
	}

	// Methods and properties - track seen methods to skip overloaded duplicates
	// (Go interfaces don't support method overloading)
	seenMethods := make(map[string]bool)
	for _, member := range proto.Members {
		switch m := member.(type) {
		case *FullFuncDecl:
			if m.Name == nil || seenMethods[m.Name.Name] {
				continue
			}
			seenMethods[m.Name.Name] = true
			// Generate method signature
			sig := generateMethodSignature(m)
			if sig != "" {
				buf.WriteString("\t")
				buf.WriteString(sig)
				buf.WriteString("\n")
			}
		case *FuncDecl:
			if m.Name == nil || seenMethods[m.Name.Name] {
				continue
			}
			seenMethods[m.Name.Name] = true
			// Generate method signature from FuncDecl
			sig := generateFuncDeclMethodSignature(m)
			if sig != "" {
				buf.WriteString("\t")
				buf.WriteString(sig)
				buf.WriteString("\n")
			}
		case *PropertyDecl:
			// Properties become getter methods
			propName := Capitalize(m.Name.Name)
			propType := "interface{}"
			if m.Type != nil {
				propType = extractTypeString(m.Type)
			}
			buf.WriteString("\t")
			buf.WriteString(propName)
			buf.WriteString("() ")
			buf.WriteString(propType)
			buf.WriteString("\n")
		case *VarDecl:
			// Handle VarDecl as property (Parser returns VarDecl for protocol members)
			propName := Capitalize(m.Name.Name)
			propType := "interface{}"
			if m.Type != nil {
				propType = extractTypeString(m.Type)
			}
			buf.WriteString("\t")
			buf.WriteString(propName)
			buf.WriteString("() ")
			buf.WriteString(propType)
			buf.WriteString("\n")
		}
	}

	buf.WriteString("}")

	return buf.String()
}

// GenerateMethod generates a Go method for a struct from a Swift function declaration.
// The method will have a panic("not implemented") stub body.
//
// Example:
//
//	func (c *KVCacheSimple) Update(keys *mlx.Array, values *mlx.Array) (*mlx.Array, *mlx.Array) {
//	  // TODO: implement
//	  panic("not implemented")
//	}
func GenerateMethod(receiverType string, fn *FullFuncDecl) string {
	if fn == nil || fn.Name == nil {
		return ""
	}

	var buf strings.Builder

	name := Capitalize(fn.Name.Name)

	// Method comment
	buf.WriteString("// ")
	buf.WriteString(name)
	buf.WriteString(" is generated from Swift.\n")

	// Method signature
	buf.WriteString("func (c *")
	buf.WriteString(receiverType)
	buf.WriteString(") ")
	buf.WriteString(name)
	buf.WriteString("(")

	// Parameters
	var params []string
	for _, p := range fn.Params {
		paramName := p.InternalName
		if paramName == "" {
			paramName = p.ExternalName
		}
		paramName = avoidGoKeywords(paramName)
		paramType := "interface{}"
		if p.Type != nil {
			paramType = extractTypeString(p.Type)
		}
		params = append(params, fmt.Sprintf("%s %s", paramName, paramType))
	}
	buf.WriteString(strings.Join(params, ", "))
	buf.WriteString(")")

	// Return type
	if fn.ReturnType != nil {
		returnType := extractTypeString(fn.ReturnType)
		if returnType != "" {
			buf.WriteString(" ")
			buf.WriteString(returnType)
		}
	}

	// Method body (stub)
	buf.WriteString(" {\n")
	buf.WriteString("\t// TODO: implement\n")
	buf.WriteString("\tpanic(\"not implemented\")\n")
	buf.WriteString("}")

	return buf.String()
}

// GenerateTopLevelFunc generates a Go top-level function from a Swift function declaration.
// The function will have a panic("not implemented") stub body.
//
// Example:
//
//	func CreateCausalMask(n int, offset int) *mlx.Array {
//	  // TODO: implement
//	  panic("not implemented")
//	}
func GenerateTopLevelFunc(fn *FuncDecl) string {
	if fn == nil || fn.Name == nil {
		return ""
	}

	var buf strings.Builder

	name := Capitalize(fn.Name.Name)

	// Function comment
	buf.WriteString("// ")
	buf.WriteString(name)
	buf.WriteString(" is generated from Swift top-level function.\n")

	// Function signature
	buf.WriteString("func ")
	buf.WriteString(name)
	buf.WriteString("(")

	// Parameters - FuncDecl uses []FuncParam
	var params []string
	for _, p := range fn.Params {
		paramName := avoidGoKeywords(p.Name)
		paramType := p.Type
		if paramType == "" {
			paramType = "interface{}"
		}
		params = append(params, fmt.Sprintf("%s %s", paramName, paramType))
	}
	buf.WriteString(strings.Join(params, ", "))
	buf.WriteString(")")

	// Return type
	if fn.ReturnType != "" {
		retTypes := flattenFunctionReturnTypes(fn.ReturnType)
		if fn.Throws {
			retTypes = append(retTypes, "error")
		}

		if len(retTypes) > 1 {
			buf.WriteString(" (")
			buf.WriteString(strings.Join(retTypes, ", "))
			buf.WriteString(")")
		} else if len(retTypes) == 1 {
			buf.WriteString(" ")
			buf.WriteString(retTypes[0])
		}
	} else if fn.Throws {
		buf.WriteString(" error")
	}

	// Function body (stub)
	buf.WriteString(" {\n")
	buf.WriteString("\t// TODO: implement\n")
	buf.WriteString("\tpanic(\"not implemented\")\n")
	buf.WriteString("}")

	return buf.String()
}

// GenerateClass generates a Go struct with constructor and methods from a Swift class.
// This is an alias for GeneratePackageLevelClass with empty prefix for backward compatibility.
func GenerateClass(d *ClassDecl) string {
	g := &Generator{}
	return g.GeneratePackageLevelClass(d, "")
}

// GenerateClassWithRules generates a Go struct after applying AST transformation rules
// to the init body. This handles complex Swift expressions like MLXArray(0 ..< N),
// log(), exp(), etc. by transforming them to valid Go equivalents.
func GenerateClassWithRules(d *ClassDecl) string {
	return GenerateClassWithRulesForPackage(d, "")
}

// GenerateClassWithRulesForPackage generates a Go struct for a specific target package.
// When targetPackage is "nn", it uses local BaseModule instead of nn.BaseModule.
func GenerateClassWithRulesForPackage(d *ClassDecl, targetPackage string) string {
	if d == nil {
		return ""
	}
	// Apply rules to init method body
	transformed := ApplyRulesToClass(d)
	g := &Generator{TargetPackage: targetPackage}
	return g.GeneratePackageLevelClass(transformed, "")
}

// ApplyRulesToClass applies AST transformation rules to a class declaration.
// It transforms field values and init method body to convert Swift expressions to Go.
func ApplyRulesToClass(d *ClassDecl) *ClassDecl {
	if d == nil || len(DefaultRules) == 0 {
		return d
	}

	tc := NewTypeContext()
	SetCurrentTypeContext(tc)
	defer SetCurrentTypeContext(nil)

	// Clone the class to avoid mutating the original
	result := &ClassDecl{
		BaseNode:      d.BaseNode,
		Name:          d.Name,
		Inherit:       d.Inherit,
		IsPrivate:     d.IsPrivate,
		BaseClass:     d.BaseClass,
		Documentation: d.Documentation,
		Properties:    make([]*VarDecl, len(d.Properties)),
		Functions:     d.Functions,
		Members:       make([]Decl, len(d.Members)),
	}
	copy(result.Members, d.Members)

	// Transform field values and properties
	for i, prop := range d.Properties {
		if prop != nil && prop.Value != nil {
			transformed := ApplyRulesWithTypes(prop.Value, DefaultRules, tc)
			if expr, ok := transformed.(Expr); ok {
				newProp := &VarDecl{
					BaseNode:   prop.BaseNode,
					Name:       prop.Name,
					Type:       prop.Type,
					Tok:        prop.Tok,
					Value:      expr,
					Attributes: prop.Attributes,
				}
				result.Properties[i] = newProp
			} else {
				result.Properties[i] = prop
			}
		} else {
			result.Properties[i] = prop
		}
	}

	// Transform member VarDecls and init method
	for i, member := range result.Members {
		switch m := member.(type) {
		case *VarDecl:
			if m.Value != nil {
				transformed := ApplyRulesWithTypes(m.Value, DefaultRules, tc)
				if expr, ok := transformed.(Expr); ok {
					result.Members[i] = &VarDecl{
						BaseNode:   m.BaseNode,
						Name:       m.Name,
						Type:       m.Type,
						Tok:        m.Tok,
						Value:      expr,
						Attributes: m.Attributes,
					}
				}
			}
		case *FuncDecl:
			if m.Name != nil && m.Name.Name == "init" && m.Body != nil {
				// Apply rules to the init body statements
				transformedBody := applyRulesToBlockWithTC(m.Body, tc)
				result.Members[i] = &FuncDecl{
					BaseNode:   m.BaseNode,
					Name:       m.Name,
					Params:     m.Params,
					ReturnType: m.ReturnType,
					Throws:     m.Throws,
					Body:       transformedBody,
				}
			}
		}
	}

	return result
}

// applyRulesToBlock applies AST transformation rules to a block statement.
func applyRulesToBlock(block *BlockStmt) *BlockStmt {
	if block == nil {
		return nil
	}

	tc := NewTypeContext()
	SetCurrentTypeContext(tc)
	defer SetCurrentTypeContext(nil)

	return applyRulesToBlockWithTC(block, tc)
}

// applyRulesToBlockWithTC applies AST transformation rules to a block using an existing TypeContext.
func applyRulesToBlockWithTC(block *BlockStmt, tc *TypeContext) *BlockStmt {
	if block == nil {
		return nil
	}

	transformedList := make([]Stmt, len(block.List))
	for i, stmt := range block.List {
		transformed := ApplyRulesWithTypes(stmt, DefaultRules, tc)
		if s, ok := transformed.(Stmt); ok {
			transformedList[i] = s
		} else {
			transformedList[i] = stmt
		}
	}

	return &BlockStmt{List: transformedList}
}

// ========================================
// Helper functions for high-level generation
// ========================================

// generateMethodSignature generates a method signature from a FullFuncDecl.
func generateMethodSignature(fn *FullFuncDecl) string {
	if fn == nil || fn.Name == nil {
		return ""
	}

	name := Capitalize(fn.Name.Name)

	var params []string
	for _, p := range fn.Params {
		paramName := p.InternalName
		if paramName == "" {
			paramName = p.ExternalName
		}
		paramName = avoidGoKeywords(paramName)
		paramType := extractTypeString(p.Type)
		params = append(params, fmt.Sprintf("%s %s", paramName, paramType))
	}

	var returnType string
	if fn.ReturnType != nil {
		typeName := extractTypeString(fn.ReturnType)
		// Handle tuple return types including nested ones
		if isTupleTypeString(typeName) {
			paramTypes := flattenTupleType(typeName)
			if len(paramTypes) > 0 {
				// Map each flattened type
				for i, pt := range paramTypes {
					paramTypes[i] = mapSwiftTypeString(pt)
				}
				returnType = " (" + strings.Join(paramTypes, ", ") + ")"
			}
		} else if typeName != "" {
			returnType = " " + typeName
		}
	}

	return fmt.Sprintf("%s(%s)%s", name, strings.Join(params, ", "), returnType)
}

// generateFuncDeclMethodSignature generates a method signature from a FuncDecl (simpler type).
func generateFuncDeclMethodSignature(fn *FuncDecl) string {
	if fn == nil || fn.Name == nil {
		return ""
	}

	name := Capitalize(fn.Name.Name)

	var params []string
	for _, p := range fn.Params {
		paramName := avoidGoKeywords(p.Name)
		paramType := p.Type
		if paramType == "" {
			paramType = "interface{}"
		}
		params = append(params, fmt.Sprintf("%s %s", paramName, paramType))
	}

	var returnType string
	if fn.ReturnType != "" {
		typeName := fn.ReturnType
		// Handle tuple return types including nested ones
		if isTupleTypeString(typeName) {
			paramTypes := flattenTupleType(typeName)
			if len(paramTypes) > 0 {
				// Map each flattened type
				for i, pt := range paramTypes {
					paramTypes[i] = mapSwiftTypeString(pt)
				}
				returnType = " (" + strings.Join(paramTypes, ", ") + ")"
			}
		} else {
			returnType = " " + mapSwiftTypeString(typeName)
		}
	}

	return fmt.Sprintf("%s(%s)%s", name, strings.Join(params, ", "), returnType)
}

// isTupleTypeString checks if a type string looks like a tuple (starts with '(' and ends with ')')
func isTupleTypeString(s string) bool {
	return strings.HasPrefix(strings.TrimSpace(s), "(") && strings.HasSuffix(strings.TrimSpace(s), ")")
}

// isHomogeneousTuple checks if all elements in a tuple have the same type.
// Returns the common type if homogeneous, empty string otherwise.
func isHomogeneousTuple(parts []string) string {
	if len(parts) == 0 {
		return ""
	}
	firstType := mapSwiftTypeString(parts[0])
	for _, part := range parts[1:] {
		if mapSwiftTypeString(part) != firstType {
			return ""
		}
	}
	return firstType
}

// tupleToGoType converts a Swift tuple type to an appropriate Go type.
// For homogeneous tuples like (Int, Int), returns [2]int.
// For heterogeneous tuples, returns struct { V0 Type1; V1 Type2 }.
func tupleToGoType(propType string) string {
	parts := flattenTupleType(propType)
	if commonType := isHomogeneousTuple(parts); commonType != "" {
		// Homogeneous tuple -> array
		return fmt.Sprintf("[%d]%s", len(parts), commonType)
	}
	// Heterogeneous tuple -> anonymous struct
	var buf strings.Builder
	buf.WriteString("struct {\n")
	for i, part := range parts {
		buf.WriteString(fmt.Sprintf("\t\tV%d %s\n", i, mapSwiftTypeString(part)))
	}
	buf.WriteString("\t}")
	return buf.String()
}

// flattenTupleType flattens a possibly nested tuple type string into a slice of parameter types.
// e.g., "((A, B), C)" -> ["A", "B", "C"]
func flattenTupleType(s string) []string {
	s = strings.TrimSpace(s)
	// Remove outer parens if present
	if strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")") {
		s = s[1 : len(s)-1]
	}

	var result []string
	var current strings.Builder
	depth := 0

	for _, r := range s {
		switch r {
		case '(':
			depth++
			current.WriteRune(r)
		case ')':
			depth--
			current.WriteRune(r)
		case ',':
			if depth == 0 {
				part := strings.TrimSpace(current.String())
				if part != "" {
					// Recursively flatten if the part itself looks like a tuple
					if isTupleTypeString(part) {
						result = append(result, flattenTupleType(part)...)
					} else {
						result = append(result, part)
					}
				}
				current.Reset()
			} else {
				current.WriteRune(r)
			}
		default:
			current.WriteRune(r)
		}
	}

	// Add the last part
	part := strings.TrimSpace(current.String())
	if part != "" {
		if isTupleTypeString(part) {
			result = append(result, flattenTupleType(part)...)
		} else {
			result = append(result, part)
		}
	}

	return result
}

// mapSwiftTypeString maps a Swift type string to a Go type string.
// Handles optionals (?), arrays ([]), and basic types.
func mapSwiftTypeString(s string) string {
	s = strings.TrimSpace(s)

	// Handle Optional: Type? -> *Type (avoid **Type for already-pointer types)
	if strings.HasSuffix(s, "?") {
		base := s[:len(s)-1]
		mappedBase := mapSwiftTypeString(base)
		// If base type already maps to a pointer (e.g., MLXArray -> *mlx.Array),
		// don't add another pointer level. The type is already nilable.
		if isNilableGoType(mappedBase) {
			return mappedBase
		}
		return "*" + mappedBase
	}

	// Handle Array: [Type] -> []Type
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		inner := s[1 : len(s)-1]
		// Check for Dictionary: [Key: Value]
		if strings.Contains(inner, ":") {
			parts := strings.SplitN(inner, ":", 2)
			if len(parts) == 2 {
				key := mapSwiftTypeString(parts[0])
				val := mapSwiftTypeString(parts[1])
				return "map[" + key + "]" + val
			}
		}
		return "[]" + mapSwiftTypeString(inner)
	}

	// Handle generics: Type<Args>
	if idx := strings.Index(s, "<"); idx != -1 && strings.HasSuffix(s, ">") {
		// Not fully implemented for string parsing yet, fallback
	}

	return SwiftTypeToGoType(s)
}

// extractTypeString converts a Swift type expression to a Go type string.
// Handles TypeExpr, Identifier, array types, optional types, etc.
func extractTypeString(expr Expr) string {
	if expr == nil {
		return "interface{}"
	}

	switch t := expr.(type) {
	case *TypeExpr:
		if t.Dict {
			return "map[string]interface{}"
		}
		if t.Array {
			elemType := extractTypeString(t.ValType)
			return "[]" + elemType
		}
		if t.Optional {
			baseType := extractTypeString(&TypeExpr{Name: t.Name, Generics: t.Generics})
			return "*" + baseType
		}
		// Handle Complex<Float> -> complex64, Complex<Double> -> complex128
		if t.Name == "Complex" && len(t.Generics) == 1 {
			if id, ok := t.Generics[0].(*Identifier); ok {
				switch id.Name {
				case "Float":
					return "complex64"
				case "Double":
					return "complex128"
				}
			}
			return "complex64" // default
		}
		// Use the canonical type mapping
		return SwiftTypeToGoType(t.Name)
	case *OptionalType:
		// Handle optional types: Type? -> *Type (avoid **Type for already-pointer types)
		baseType := extractTypeString(t.Type)
		if isNilableGoType(baseType) {
			return baseType
		}
		return "*" + baseType
	case *Identifier:
		return SwiftTypeToGoType(t.Name)
	case *SliceType:
		elemType := extractTypeString(t.Elem)
		return "[]" + elemType
	case *FuncType:
		// Check if this is a Swift tuple type (no results)
		if len(t.Results) == 0 {
			var params []string
			for _, p := range t.Params {
				params = append(params, extractTypeString(p))
			}
			return "(" + strings.Join(params, ", ") + ")"
		}

		// Function type - generate func signature
		var params []string
		for _, p := range t.Params {
			params = append(params, extractTypeString(p))
		}
		returnType := ""
		if len(t.Results) > 0 {
			returnType = " " + extractTypeString(t.Results[0])
		}
		return fmt.Sprintf("func(%s)%s", strings.Join(params, ", "), returnType)
	default:
		return "interface{}"
	}
}

// avoidGoKeywords ensures parameter names don't conflict with Go keywords.
func avoidGoKeywords(name string) string {
	keywords := map[string]bool{
		"type": true, "func": true, "var": true, "const": true,
		"package": true, "import": true, "interface": true,
		"struct": true, "map": true, "chan": true, "range": true,
		"return": true, "break": true, "continue": true,
		"default": true, "case": true, "switch": true,
	}
	if keywords[name] {
		return name + "_"
	}
	return name
}

// Capitalize capitalizes the first letter of a string.
func Capitalize(s string) string {
	if len(s) == 0 {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// Uncapitalize lowercases the first letter of a string (for unexported Go identifiers).
func Uncapitalize(s string) string {
	if len(s) == 0 {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

// toSnakeCase converts a camelCase or PascalCase string to snake_case.
// Examples: layerNormEps -> layer_norm_eps, hiddenSize -> hidden_size
func toSnakeCase(s string) string {
	if len(s) == 0 {
		return s
	}
	var result strings.Builder
	for i, r := range s {
		if i > 0 && r >= 'A' && r <= 'Z' {
			result.WriteRune('_')
		}
		result.WriteRune(r)
	}
	return strings.ToLower(result.String())
}

// GenerateStruct generates a Go struct from a Swift struct declaration.
// Handles nested structs, properties, and protocol conformances.
//
// Example:
//
//	public struct BaseConfiguration: Codable, Sendable {
//	  public struct Quantization: Codable, Sendable, Equatable {
//	    public let groupSize: Int
//	    public let bits: Int
//	  }
//	  public var quantization: Quantization?
//	}
//
// Generates:
//
//	type BaseConfiguration struct {
//	  Quantization *Quantization
//	}
//
//	type Quantization struct {
//	  GroupSize int `json:"groupSize"`
//	  Bits      int `json:"bits"`
//	}
func GenerateStruct(s *StructDecl) string {
	if s == nil || s.Name == nil {
		return ""
	}

	var buf strings.Builder

	// Doc comment
	if s.Doc != "" {
		for _, line := range strings.Split(s.Doc, "\n") {
			line = strings.TrimSpace(line)
			if line != "" {
				buf.WriteString("// ")
				buf.WriteString(line)
				buf.WriteString("\n")
			}
		}
	}

	// Struct declaration
	buf.WriteString("type ")
	buf.WriteString(s.Name.Name)
	buf.WriteString(" struct {\n")

	// Generate nested structs first (they need to be declared before the parent)
	var nestedStructs []*StructDecl

	// Properties and nested types
	for _, member := range s.Members {
		switch m := member.(type) {
		case *StructDecl:
			// Collect nested structs for later generation
			nestedStructs = append(nestedStructs, m)
			// Don't add to parent struct fields
		case *PropertyDecl:
			if m.Access == AccessPrivate {
				// Skip private properties (like _mode)
				continue
			}
			propName := Capitalize(m.Name.Name)
			propType := "interface{}"
			if m.Type != nil {
				propType = extractTypeString(m.Type)
			}

			// Skip Swift-only types (Decoder, KeyedDecodingContainer, etc.)
			if isSwiftOnlyType(propType) {
				continue
			}

			// Add JSON tag with snake_case name
			jsonTag := toSnakeCase(m.Name.Name)

			buf.WriteString("\t")
			buf.WriteString(propName)
			buf.WriteString(" ")

			// Handle tuple types by converting to array (homogeneous) or struct (heterogeneous)
			if isTupleTypeString(propType) {
				buf.WriteString(tupleToGoType(propType))
			} else {
				buf.WriteString(propType)
			}

			buf.WriteString(" `json:\"")
			buf.WriteString(jsonTag)
			buf.WriteString("\"`")
			buf.WriteString("\n")
		case *VarDecl:
			// Handle VarDecl as regular property (Parser returns VarDecl for struct members)
			propName := Capitalize(m.Name.Name)
			propType := "interface{}"
			if m.Type != nil {
				propType = extractTypeString(m.Type)
			}

			// Skip Swift-only types (Decoder, KeyedDecodingContainer, etc.)
			if isSwiftOnlyType(propType) {
				continue
			}

			// Add JSON tag with snake_case name
			jsonTag := toSnakeCase(m.Name.Name)

			buf.WriteString("\t")
			buf.WriteString(propName)
			buf.WriteString(" ")

			// Handle tuple types by converting to array (homogeneous) or struct (heterogeneous)
			if isTupleTypeString(propType) {
				buf.WriteString(tupleToGoType(propType))
			} else {
				buf.WriteString(propType)
			}
			buf.WriteString(" `json:\"")
			buf.WriteString(jsonTag)
			buf.WriteString("\"`")
			buf.WriteString("\n")
		}
	}

	buf.WriteString("}")

	// Generate nested structs after the parent
	if len(nestedStructs) > 0 {
		buf.WriteString("\n\n")
		for i, nested := range nestedStructs {
			if i > 0 {
				buf.WriteString("\n\n")
			}
			// Prepend parent name to nested struct name for Go
			nestedCopy := *nested
			nestedCopy.Name = &Identifier{Name: s.Name.Name + nested.Name.Name}
			buf.WriteString(GenerateStruct(&nestedCopy))
		}
	}

	return buf.String()
}

// GenerateActor generates a Go struct from a Swift actor.
// Swift actors provide thread-safe access to mutable state.
// In Go, we translate actors to structs with a sync.Mutex field
// and a Perform method for synchronized access.
//
// Example:
//
//	Swift: public actor ModelContainer {
//	         let model: Model
//	         let tokenizer: Tokenizer
//	       }
//	Go:    type ModelContainer struct {
//	         mu        sync.Mutex
//	         Model     Model     `json:"model"`
//	         Tokenizer Tokenizer `json:"tokenizer"`
//	       }
//	       func (c *ModelContainer) Perform(fn func()) {
//	         c.mu.Lock()
//	         defer c.mu.Unlock()
//	         fn()
//	       }
func GenerateActor(a *ActorDecl) string {
	if a == nil || a.Name == nil {
		return ""
	}

	var buf strings.Builder

	// Doc comment
	if a.Doc != "" {
		for _, line := range strings.Split(a.Doc, "\n") {
			line = strings.TrimSpace(line)
			if line != "" {
				buf.WriteString("// ")
				buf.WriteString(line)
				buf.WriteString("\n")
			}
		}
	}

	// Struct declaration
	buf.WriteString("type ")
	buf.WriteString(a.Name.Name)
	buf.WriteString(" struct {\n")

	// Add mutex field for thread safety
	buf.WriteString("\tmu sync.Mutex\n")

	// Properties
	for _, member := range a.Members {
		switch m := member.(type) {
		case *PropertyDecl:
			if m.Access == AccessPrivate {
				continue // Skip private properties
			}
			propName := Capitalize(m.Name.Name)
			propType := "interface{}"
			if m.Type != nil {
				propType = extractTypeString(m.Type)
			}

			jsonTag := Uncapitalize(m.Name.Name)

			buf.WriteString("\t")
			buf.WriteString(propName)
			buf.WriteString(" ")
			buf.WriteString(propType)
			buf.WriteString(" `json:\"")
			buf.WriteString(jsonTag)
			buf.WriteString("\"`")
			buf.WriteString("\n")
		case *VarDecl:
			propName := Capitalize(m.Name.Name)
			propType := "interface{}"
			if m.Type != nil {
				propType = extractTypeString(m.Type)
			}

			jsonTag := Uncapitalize(m.Name.Name)

			buf.WriteString("\t")
			buf.WriteString(propName)
			buf.WriteString(" ")
			buf.WriteString(propType)
			buf.WriteString(" `json:\"")
			buf.WriteString(jsonTag)
			buf.WriteString("\"`")
			buf.WriteString("\n")
		}
	}

	buf.WriteString("}\n\n")

	// Generate Perform method for synchronized access (like Swift actor's perform)
	buf.WriteString("// Perform executes fn with exclusive access to the ")
	buf.WriteString(a.Name.Name)
	buf.WriteString(".\n")
	buf.WriteString("// This replaces Swift actor's automatic isolation.\n")
	buf.WriteString("func (c *")
	buf.WriteString(a.Name.Name)
	buf.WriteString(") Perform(fn func()) {\n")
	buf.WriteString("\tc.mu.Lock()\n")
	buf.WriteString("\tdefer c.mu.Unlock()\n")
	buf.WriteString("\tfn()\n")
	buf.WriteString("}")

	return buf.String()
}

// GenerateTopLevelFuncWithBody generates a Go top-level function with optional body translation.
// If translateBody is true and fn.Body exists, translates the Swift body to Go.
// Otherwise, generates a stub with panic("not implemented").
//
// Example with translation:
//
//	Swift: func loadQuantization(_ config: Config) -> Quantization {
//	         let bits = config.bits ?? 4
//	         return Quantization(bits: bits)
//	       }
//	Go:    func LoadQuantization(config Config) Quantization {
//	         bits := config.Bits
//	         if bits == 0 { bits = 4 }
//	         return Quantization{Bits: bits}
//	       }
func GenerateTopLevelFuncWithBody(fn *FuncDecl, translateBody bool) string {
	if fn == nil || fn.Name == nil {
		return ""
	}

	var buf strings.Builder

	name := Capitalize(fn.Name.Name)

	// Function comment
	buf.WriteString("// ")
	buf.WriteString(name)
	if translateBody && fn.Body != nil {
		buf.WriteString(" is translated from Swift.\n")
	} else {
		buf.WriteString(" is generated from Swift top-level function.\n")
	}

	// Function signature
	buf.WriteString("func ")
	buf.WriteString(name)
	buf.WriteString("(")

	// Parameters - FuncDecl uses []FuncParam
	var params []string
	for _, p := range fn.Params {
		paramName := avoidGoKeywords(p.Name)
		paramType := mapType(p.Type) // Map Swift types to Go types
		if paramType == "" {
			paramType = "interface{}"
		}
		params = append(params, fmt.Sprintf("%s %s", paramName, paramType))
	}
	buf.WriteString(strings.Join(params, ", "))
	buf.WriteString(")")

	// Return type
	// Return type
	if fn.ReturnType != "" {
		retTypes := flattenFunctionReturnTypes(fn.ReturnType)
		if fn.Throws {
			retTypes = append(retTypes, "error")
		}

		if len(retTypes) > 1 {
			buf.WriteString(" (")
			buf.WriteString(strings.Join(retTypes, ", "))
			buf.WriteString(")")
		} else if len(retTypes) == 1 {
			buf.WriteString(" ")
			buf.WriteString(retTypes[0])
		}
	} else if fn.Throws {
		buf.WriteString(" error")
	}

	// Function body
	buf.WriteString(" {\n")

	if translateBody && fn.Body != nil && len(fn.Body.List) > 0 {
		// Create TypeContext and populate with parameter types
		tc := NewTypeContext()
		for _, p := range fn.Params {
			// Map Swift type to Go type before checking
			goType := mapType(p.Type)
			if isScalarGoType(goType) {
				tc.SetVar(p.Name, TypeScalar)
			} else if isArrayGoType(goType) {
				tc.SetVar(p.Name, TypeArray)
			} else if isArraySliceGoType(goType) {
				tc.SetVar(p.Name, TypeArraySlice)
			} else if isPrimitiveSliceGoType(goType) {
				tc.SetVar(p.Name, TypePrimitiveSlice)
				// Extract and set element type (e.g., "[]int" -> "int")
				if strings.HasPrefix(goType, "[]") {
					tc.SetElementType(p.Name, goType[2:])
				}
			}
		}

		// Apply transformation rules to the body statements with type context
		transformedStmts := make([]Stmt, 0, len(fn.Body.List))
		for _, stmt := range fn.Body.List {
			if len(DefaultRules) > 0 {
				transformed := ApplyRulesWithTypes(stmt, DefaultRules, tc)
				if transformed != nil {
					// If a rule returns a BlockStmt, flatten it into the parent statement list
					if block, ok := transformed.(*BlockStmt); ok {
						transformedStmts = append(transformedStmts, block.List...)
					} else {
						transformedStmts = append(transformedStmts, transformed.(Stmt))
					}
				} else {
					transformedStmts = append(transformedStmts, stmt)
				}
			} else {
				transformedStmts = append(transformedStmts, stmt)
			}
		}

		// Translate the body using Generator
		// Set TypeContext for the generator to use during code generation
		SetCurrentTypeContext(tc)
		g := &Generator{}
		translatedBody := g.Generate(transformedStmts)
		SetCurrentTypeContext(nil)

		// Indent the translated body
		lines := strings.Split(translatedBody, "\n")
		for _, line := range lines {
			if strings.TrimSpace(line) != "" {
				buf.WriteString("\t")
				buf.WriteString(line)
				buf.WriteString("\n")
			}
		}
	} else {
		// Generate stub
		buf.WriteString("\t// TODO: implement\n")
		buf.WriteString("\tpanic(\"not implemented\")\n")
	}

	buf.WriteString("}")

	return buf.String()
}
