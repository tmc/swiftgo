package ast

import (
	"strings"
)

// transformNNConstructor transforms Swift nn layer constructors to Go equivalents
// e.g., Linear(256, 256) -> nn.MustNewLinear(256, 256, true, nil)
func transformNNConstructor(e Expr) Expr {
	call, ok := e.(*CallExpr)
	if !ok {
		return e
	}

	funcName := ""
	if id, ok := call.Fun.(*Identifier); ok {
		funcName = id.Name
	}

	switch funcName {
	case "Linear":
		// Linear(inputDims, outputDims) -> nn.MustNewLinear(inputDims, outputDims, true, nil)
		args := make([]CallArg, 0, len(call.Args)+2)
		args = append(args, call.Args...)
		args = append(args, CallArg{Value: &Identifier{Name: "true"}}) // bias
		args = append(args, CallArg{Value: &Identifier{Name: "nil"}})  // opts
		return &CallExpr{
			Fun:  ParseFuncExpr("nn.MustNewLinear"),
			Args: args,
		}
	case "QuantizedLinear":
		// QuantizedLinear(inputDims, outputDims) -> nn.MustNewQuantizedLinear(inputDims, outputDims, nil)
		args := make([]CallArg, 0, len(call.Args)+1)
		args = append(args, call.Args...)
		args = append(args, CallArg{Value: &Identifier{Name: "nil"}}) // opts
		return &CallExpr{
			Fun:  ParseFuncExpr("nn.MustNewQuantizedLinear"),
			Args: args,
		}
	case "Embedding":
		// Embedding(numEmbeddings, dims) -> nn.MustNewEmbedding(numEmbeddings, dims, nil)
		args := make([]CallArg, 0, len(call.Args)+1)
		args = append(args, call.Args...)
		args = append(args, CallArg{Value: &Identifier{Name: "nil"}})
		return &CallExpr{
			Fun:  ParseFuncExpr("nn.MustNewEmbedding"),
			Args: args,
		}
	case "Sigmoid":
		// Sigmoid() -> &nn.Sigmoid{}
		return &UnaryExpr{
			Op: "&",
			X:  &CallExpr{Fun: ParseFuncExpr("nn.Sigmoid"), Args: nil},
		}
	case "ReLU":
		return &UnaryExpr{
			Op: "&",
			X:  &CallExpr{Fun: ParseFuncExpr("nn.ReLU"), Args: nil},
		}
	case "GELU":
		return &UnaryExpr{
			Op: "&",
			X:  &CallExpr{Fun: ParseFuncExpr("nn.GELU"), Args: nil},
		}
	case "SiLU":
		return &UnaryExpr{
			Op: "&",
			X:  &CallExpr{Fun: ParseFuncExpr("nn.SiLU"), Args: nil},
		}
	case "Tanh":
		return &UnaryExpr{
			Op: "&",
			X:  &CallExpr{Fun: ParseFuncExpr("nn.Tanh"), Args: nil},
		}
	case "LayerNorm":
		// LayerNorm(dims) -> nn.MustNewLayerNorm(dims, nil)
		args := make([]CallArg, 0, len(call.Args)+1)
		args = append(args, call.Args...)
		args = append(args, CallArg{Value: &Identifier{Name: "nil"}})
		return &CallExpr{
			Fun:  ParseFuncExpr("nn.MustNewLayerNorm"),
			Args: args,
		}
	case "RMSNorm":
		args := make([]CallArg, 0, len(call.Args)+1)
		args = append(args, call.Args...)
		args = append(args, CallArg{Value: &Identifier{Name: "nil"}})
		return &CallExpr{
			Fun:  ParseFuncExpr("nn.MustNewRMSNorm"),
			Args: args,
		}
	case "Dropout":
		// Dropout(p) -> nn.NewDropout(p)
		return &CallExpr{
			Fun:  ParseFuncExpr("nn.NewDropout"),
			Args: call.Args,
		}
	case "Conv1d", "Conv2d":
		// Conv1d/2d(inChannels, outChannels, kernelSize) -> nn.MustNewConv1d/2d(..., nil)
		args := make([]CallArg, 0, len(call.Args)+1)
		args = append(args, call.Args...)
		args = append(args, CallArg{Value: &Identifier{Name: "nil"}})
		return &CallExpr{
			Fun:  ParseFuncExpr("nn.MustNew" + funcName),
			Args: args,
		}
	}

	return e
}

// transformSelfToM transforms self.x references to m.X in init bodies
// Also handles the pattern "self.x = x" where x is an init param with default nil,
// replacing x with nil in the RHS.
func transformSelfToM(stmt Stmt) Stmt {
	// First, handle the special case of "self.x = x" assignments where x should be nil
	// Assignments are represented as ExprStmt containing BinaryExpr with Op="="
	if exprStmt, ok := stmt.(*ExprStmt); ok {
		if assign, ok := exprStmt.X.(*BinaryExpr); ok && assign.Op == "=" {
			if sel, ok := assign.Left.(*SelectorExpr); ok {
				if selfId, ok := sel.X.(*Identifier); ok && selfId.Name == "self" {
					fieldName := sel.Sel.Name
					// Check if RHS is a bare identifier matching the field name
					if rhsId, ok := assign.Right.(*Identifier); ok && rhsId.Name == fieldName {
						// This is "self.x = x" pattern - replace x with nil
						capitalizedField := fieldName
						if len(capitalizedField) > 0 {
							capitalizedField = strings.ToUpper(capitalizedField[:1]) + capitalizedField[1:]
						}
						return &ExprStmt{X: &BinaryExpr{
							Left: &SelectorExpr{
								X:   &Identifier{Name: "m"},
								Sel: &Identifier{Name: capitalizedField},
							},
							Op:    "=",
							Right: &Identifier{Name: "nil"},
						}}
					}
				}
			}
		}
	}

	// Standard transformation: self.x -> m.X
	t := &Transformer{
		Visit: func(n Node) Node {
			if sel, ok := n.(*SelectorExpr); ok {
				if id, ok := sel.X.(*Identifier); ok && id.Name == "self" {
					// Capitalize the field name
					fieldName := sel.Sel.Name
					if len(fieldName) > 0 {
						fieldName = strings.ToUpper(fieldName[:1]) + fieldName[1:]
					}
					return &SelectorExpr{
						X:   &Identifier{Name: "m"},
						Sel: &Identifier{Name: fieldName},
					}
				}
			}
			return n
		},
	}
	result := t.Walk(stmt)
	if result == nil {
		return stmt
	}
	return result.(Stmt)
}

// transformImplicitSelfToM transforms implicit self references (bare property names) to m.PropertyName.
// This handles Swift's implicit self where "weight" in a method body actually means "self.weight".
// propertyNames is a list of class property names that should be transformed.
func transformImplicitSelfToM(stmt Stmt, propertyNames []string) Stmt {
	// Build a map of property names for quick lookup
	propertyMap := make(map[string]bool)
	for _, name := range propertyNames {
		propertyMap[name] = true
	}

	t := &Transformer{
		Visit: func(n Node) Node {
			// Only transform identifiers that match property names
			// But skip if they're already part of a selector expression (handled by transformSelfToM)
			if id, ok := n.(*Identifier); ok {
				if propertyMap[id.Name] {
					// Capitalize the property name for Go
					propName := id.Name
					if len(propName) > 0 {
						propName = strings.ToUpper(propName[:1]) + propName[1:]
					}
					return &SelectorExpr{
						X:   &Identifier{Name: "m"},
						Sel: &Identifier{Name: propName},
					}
				}
			}
			return n
		},
	}
	result := t.Walk(stmt)
	if result == nil {
		return stmt
	}
	return result.(Stmt)
}

func addImplicitReturn(b *BlockStmt) *BlockStmt {
	if b == nil || len(b.List) == 0 {
		return b
	}
	newBlock := &BlockStmt{BaseNode: b.BaseNode, List: make([]Stmt, len(b.List))}
	copy(newBlock.List, b.List)

	lastIdx := len(newBlock.List) - 1
	last := newBlock.List[lastIdx]

	if es, ok := last.(*ExprStmt); ok {
		// Convert ExprStmt to ReturnStmt
		newBlock.List[lastIdx] = &ReturnStmt{BaseNode: es.BaseNode, Results: []Expr{es.X}}
	}
	// If it's already ReturnStmt, do nothing.

	return newBlock
}

// inferGoType infers the Go type from an expression value
func inferGoType(e Expr) string {
	switch v := e.(type) {
	case *BasicLit:
		switch v.Kind {
		case "INT":
			return "int"
		case "FLOAT":
			return "float64"
		case "STRING":
			return "string"
		case "BOOL":
			return "bool"
		}
	case *ArrayLit:
		if len(v.Elements) > 0 {
			elemType := inferGoType(v.Elements[0])
			return "[]" + elemType
		}
		return "[]interface{}"
	case *CallExpr:
		// Get function name as string (handles both Identifier and SelectorExpr)
		funcName := ""
		if id, ok := v.Fun.(*Identifier); ok {
			funcName = id.Name
		} else if sel, ok := v.Fun.(*SelectorExpr); ok {
			if x, ok := sel.X.(*Identifier); ok {
				funcName = x.Name + "." + sel.Sel.Name
			}
		}

		switch funcName {
		case "MLXArray", "mlx.NewArray":
			return "*mlx.Array"
		// nn layer types
		case "Linear", "nn.NewLinear", "nn.MustNewLinear":
			return "*nn.Linear"
		case "QuantizedLinear", "nn.NewQuantizedLinear":
			return "*nn.QuantizedLinear"
		case "Sigmoid", "nn.NewSigmoid":
			return "*nn.Sigmoid"
		case "ReLU", "nn.NewReLU":
			return "*nn.ReLU"
		case "Tanh", "nn.NewTanh":
			return "*nn.Tanh"
		case "GELU", "nn.NewGELU":
			return "*nn.GELU"
		case "SiLU", "nn.NewSiLU":
			return "*nn.SiLU"
		case "Softmax", "nn.NewSoftmax":
			return "*nn.Softmax"
		case "Embedding", "nn.NewEmbedding":
			return "*nn.Embedding"
		case "LayerNorm", "nn.NewLayerNorm":
			return "*nn.LayerNorm"
		case "RMSNorm", "nn.NewRMSNorm":
			return "*nn.RMSNorm"
		case "Conv1d", "nn.NewConv1d":
			return "*nn.Conv1d"
		case "Conv2d", "nn.NewConv2d":
			return "*nn.Conv2d"
		case "Dropout", "nn.NewDropout":
			return "*nn.Dropout"
		}
		// Check if it looks like a custom class constructor (starts with uppercase)
		if len(funcName) > 0 && funcName[0] >= 'A' && funcName[0] <= 'Z' {
			// If it starts with "New", strip it for the type name
			// e.g., NewC() -> *C, NewFoo() -> *Foo
			if strings.HasPrefix(funcName, "New") && len(funcName) > 3 {
				return "*" + funcName[3:]
			}
			return "*" + funcName
		}
	case *Identifier:
		// Could be a reference to another class instance
		if len(v.Name) > 0 && v.Name[0] >= 'A' && v.Name[0] <= 'Z' {
			return "*" + v.Name
		}
	case *TernaryExpr:
		return inferGoType(v.Then)
	case *OptionalChainingExpr:
		// Try to infer from X and Sel
		// If X is an array (TypeArray), and Sel is "first", return "KVCache" (interface)?
		// We don't have enough context here easily.
		// Fallback to previous logic or "interface{}"
		return "interface{}"
	case *IfExpr:
		// Infer from Then block
		if v.Then != nil && len(v.Then.List) > 0 {
			last := v.Then.List[len(v.Then.List)-1]
			if es, ok := last.(*ExprStmt); ok {
				return inferGoType(es.X)
			}
			if rs, ok := last.(*ReturnStmt); ok {
				if len(rs.Results) > 0 {
					return inferGoType(rs.Results[0])
				}
			}
		}
		return "interface{}"
	}
	return "interface{}"
}

// MLX type constants for array element type inference
var (
	// mlxDtypeConstants are Dtype constants: mlx.Float32, mlx.Int64, etc.
	mlxDtypeConstants = map[string]bool{
		"Float32": true, "Float16": true, "Bfloat16": true, "Float64": true,
		"Int8": true, "Int16": true, "Int32": true, "Int64": true,
		"Uint8": true, "Uint16": true, "Uint32": true, "Uint64": true,
		"Bool": true, "Complex64": true,
	}

	// mlxDeviceTypeConstants are DeviceType constants: mlx.CPU, mlx.GPU
	mlxDeviceTypeConstants = map[string]bool{
		"CPU": true, "GPU": true,
	}

	// mlxDeviceConstants are Device instances: mlx.CPUDevice, mlx.GPUDevice
	mlxDeviceConstants = map[string]bool{
		"CPUDevice": true, "GPUDevice": true,
	}

	// mlxAccessModeConstants are access mode constants
	mlxAccessModeConstants = map[string]bool{
		"AccessCopy": true, "AccessNoCopyIfContiguous": true,
	}

	// mlxCompileModeConstants are compile mode constants
	mlxCompileModeConstants = map[string]bool{
		"CompileModeDisabled": true, "CompileModeNoSimplify": true,
		"CompileModeNoFuse": true, "CompileModeEnabled": true,
	}

	// mlxIndexConstants are index-related constants: mlx.Ellipsis, mlx.NewAxis
	mlxIndexConstants = map[string]bool{
		"Ellipsis": true, "NewAxis": true, "Range": true,
	}

	// mlxIndexFunctions are functions that return index types
	mlxIndexFunctions = map[string]bool{
		"mlx.Stride": true, "stride": true,
		"mlx.R": true, "mlx.RS": true,
		"mlx.From": true, "mlx.To": true,
		"mlx.Rev": true, "mlx.RevS": true,
		"mlx.FullRange": true,
	}

	// mlxNestedValueFunctions are functions that return nested/interface values
	mlxNestedValueFunctions = map[string]bool{
		"mlx.Dict": true, "mlx.NestedArray": true, "mlx.Value": true,
		"mlx.NewParameterValue": true,
	}
)

// inferMLXSelectorType determines the Go type for an mlx.* selector expression.
// Returns the type string if recognized, or empty string if not an MLX type.
func inferMLXSelectorType(sel *SelectorExpr) string {
	x, ok := sel.X.(*Identifier)
	if !ok || x.Name != "mlx" {
		return ""
	}
	name := sel.Sel.Name

	// Check each MLX type category
	if mlxDtypeConstants[name] {
		return "mlx.Dtype"
	}
	if mlxDeviceTypeConstants[name] {
		return "mlx.DeviceType"
	}
	if mlxDeviceConstants[name] {
		return "*mlx.Device"
	}
	if mlxAccessModeConstants[name] {
		return "mlx.AccessMode"
	}
	if mlxCompileModeConstants[name] {
		return "mlx.CompileMode"
	}
	if mlxIndexConstants[name] {
		return "any" // Index types use any for mixed slicing
	}

	return ""
}

// inferArrayElementType determines the Go type for array literals.
//
// Type Inference Algorithm:
//  1. Empty array: return "int" (default)
//  2. First pass: scan all elements to detect arrays, indices, scalars
//  3. If mixed arrays with indices/scalars: return "any"
//  4. If all MLX arrays: return "*mlx.Array"
//  5. If contains indices: return "any"
//  6. Second pass on first element: detect specific types
//     - CallExpr: check for nested value constructors -> "interface{}"
//     - Identifier: check for bool literals -> "bool"
//     - BasicLit: infer from literal kind -> "string", "float32", "int"
//     - SelectorExpr: check for MLX types -> "mlx.Dtype", "*mlx.Device", etc.
//     - ArrayLit: recursively infer nested type -> "[]<inner>"
//  7. Default: return "int"
//
// Examples:
//   - [1, 2, 3] -> "int"
//   - [1.0, 2.0] -> "float32"
//   - ["a", "b"] -> "string"
//   - [mlx.Float32, mlx.Int32] -> "mlx.Dtype"
//   - [mlx.CPU, mlx.GPU] -> "mlx.DeviceType"
//   - [mlx.CPUDevice, mlx.GPUDevice] -> "*mlx.Device"
//   - [[1,2], [3,4]] -> "[]int"
//   - [a, b] where a,b are MLX arrays -> "*mlx.Array"
func inferArrayElementType(elements []Expr) string {
	if len(elements) == 0 {
		return "int"
	}

	// First pass: categorize elements
	hasArray := false
	hasIndex := false
	hasScalar := false

	for _, elem := range elements {
		// Check for MLX Array expressions
		if isMLXArrayExpr(elem) {
			hasArray = true
			continue
		}

		// Check for identifier referencing an MLX array
		if id, ok := elem.(*Identifier); ok {
			if tc := GetCurrentTypeContext(); tc != nil {
				if tc.GetVar(id.Name) == TypeArray {
					hasArray = true
					continue
				}
			}
		}

		// Check for MLX selector expressions (Dtype, Device, etc.)
		if sel, ok := elem.(*SelectorExpr); ok {
			if mlxType := inferMLXSelectorType(sel); mlxType != "" {
				if mlxType == "any" {
					hasIndex = true
				} else {
					// Found a typed MLX constant - return immediately
					return mlxType
				}
				continue
			}
		}

		// Check for index function calls
		if call, ok := elem.(*CallExpr); ok {
			funcName := getFuncName(call.Fun)
			if mlxIndexFunctions[funcName] {
				hasIndex = true
				continue
			}
		}

		// Check for CompositeLit (e.g. mlx.Range{...})
		if comp, ok := elem.(*CompositeLit); ok {
			if sel, ok := comp.Type.(*SelectorExpr); ok {
				// Check if it's an MLX type
				if x, ok := sel.X.(*Identifier); ok && x.Name == "mlx" {
					if sel.Sel.Name == "Range" {
						hasIndex = true
						continue
					}
				}
			}
		}

		// Check for scalar literals
		if _, ok := elem.(*BasicLit); ok {
			hasScalar = true
		}
	}

	// Determine type based on categories
	if hasArray && (hasIndex || hasScalar) {
		return "any"
	}
	if hasIndex {
		return "any"
	}
	if hasArray {
		return "*mlx.Array"
	}

	// Second pass: examine first element for specific types
	first := elements[0]

	// Check for nested value constructor calls
	if call, ok := first.(*CallExpr); ok {
		funcName := getFuncName(call.Fun)
		if mlxNestedValueFunctions[funcName] {
			return "interface{}"
		}
		// complex() constructor -> complex64
		if funcName == "complex" {
			return "complex64"
		}
	}

	// Check for boolean identifiers (true, false)
	if id, ok := first.(*Identifier); ok {
		if id.Name == "true" || id.Name == "false" {
			return "bool"
		}
	}

	// Check for basic literals
	if lit, ok := first.(*BasicLit); ok {
		if lit.Kind == "STRING" {
			return "string"
		}
		if lit.Kind == "FLOAT" || strings.Contains(lit.Value, ".") || strings.Contains(lit.Value, "e") {
			return "float32"
		}
		return "int"
	}

	// Check for MLX selector types (backup for first element check)
	if sel, ok := first.(*SelectorExpr); ok {
		if mlxType := inferMLXSelectorType(sel); mlxType != "" {
			return mlxType
		}
	}

	// Check for CompositeLit (e.g. mlx.Range{...})
	if comp, ok := first.(*CompositeLit); ok {
		if sel, ok := comp.Type.(*SelectorExpr); ok {
			if x, ok := sel.X.(*Identifier); ok && x.Name == "mlx" {
				if sel.Sel.Name == "Range" {
					return "any"
				}
			}
		}
	}

	// Check for nested arrays [[1,2], [3,4]]
	if nested, ok := first.(*ArrayLit); ok {
		innerType := inferArrayElementType(nested.Elements)
		return "[]" + innerType
	}

	return "int"
}

// isMLXArrayExpr checks if an expression is clearly an MLX array
func isMLXArrayExpr(expr Expr) bool {
	switch e := expr.(type) {
	case *CallExpr:
		// Check if it's a function that returns *mlx.Array
		funcName := getFuncName(e.Fun)
		arrayReturningFuncs := map[string]bool{
			// mlx constructors
			"mlx.NewArray": true, "mlx.NewArrayFromScalar": true, "mlx.NewScalar": true,
			"mlx.Zeros": true, "mlx.Ones": true,
			"mlx.Full": true, "mlx.Arange": true, "mlx.Linspace": true,
			// random functions
			"random.MustNormal": true, "random.MustUniform": true,
			"random.Normal": true, "random.Uniform": true,
			"random.MustRandint": true, "random.Randint": true,
			// operations that return arrays
			"mlx.Add": true, "mlx.Subtract": true, "mlx.Multiply": true,
			"mlx.Divide": true, "mlx.Sqrt": true, "mlx.Exp": true,
			"reduce": true, // Test helper
		}
		if arrayReturningFuncs[funcName] {
			return true
		}
		// Check for method calls that return arrays (e.g., a.MustAstype(...))
		if sel, ok := e.Fun.(*SelectorExpr); ok {
			arrayReturningMethods := map[string]bool{
				"MustAstype": true, "MustReshape": true, "MustTranspose": true,
				"MustSqueeze": true, "MustExpandDims": true, "MustFlatten": true,
				"MustSquare": true, "MustAbs": true, "MustSqrt": true, "MustExp": true,
				"MustLog": true, "MustSin": true, "MustCos": true, "MustSum": true,
				"MustMean": true, "MustMax": true, "MustMin": true,
			}
			if arrayReturningMethods[sel.Sel.Name] {
				return true
			}
		}
	}
	return false
}

func flattenFunctionReturnTypes(t string) []string {
	t = strings.TrimSpace(t)
	if strings.HasSuffix(t, "?") {
		// Optional type.
		// If base is tuple, effectively hard to map to multiple return values nicely + optionality.
		// Return "interface{}" for simplicity for now, or "*Struct" if we had one.
		// Checking if base is tuple:
		base := t[:len(t)-1]
		if strings.HasPrefix(strings.TrimSpace(base), "(") {
			return []string{"interface{}"}
		}
		// Single optional type
		mapped := mapType(base)
		if strings.HasPrefix(mapped, "*") {
			return []string{mapped}
		}
		return []string{"*" + mapped}
	}

	if strings.HasPrefix(t, "(") && strings.HasSuffix(t, ")") {
		inner := t[1 : len(t)-1]
		parts := splitTypeString(inner)
		var flatten []string
		for _, p := range parts {
			// flatten nested tuples
			flatten = append(flatten, flattenFunctionReturnTypes(p)...)
		}
		return flatten
	}

	return []string{mapType(t)}
}

func splitTypeString(s string) []string {
	var parts []string
	level := 0
	start := 0
	for i, r := range s {
		if r == '(' || r == '[' || r == '<' {
			level++
		} else if r == ')' || r == ']' || r == '>' {
			level--
		} else if r == ',' && level == 0 {
			parts = append(parts, strings.TrimSpace(s[start:i]))
			start = i + 1
		}
	}
	if start < len(s) {
		parts = append(parts, strings.TrimSpace(s[start:]))
	}
	return parts
}

func mapType(t string) string {
	return mapTypeInternal(t)
}

func mapTypeInternal(t string) string {
	t = strings.TrimSpace(t)
	// Handle Optional: Type? -> *Type
	if strings.HasSuffix(t, "?") {
		base := t[:len(t)-1]
		mappedBase := mapType(base)
		if len(mappedBase) > 0 && mappedBase[0] == '*' {
			return mappedBase // Already a pointer
		}
		return "*" + mappedBase
	}
	// Handle Array:
	if strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]") {
		inner := t[1 : len(t)-1]
		// Check for Dictionary: [Key: Value]
		if strings.Contains(inner, ":") {
			parts := strings.Split(inner, ":")
			if len(parts) == 2 {
				key := mapType(strings.TrimSpace(parts[0]))
				val := mapType(strings.TrimSpace(parts[1]))
				return "map[" + key + "]" + val
			}
		}
		return "[]" + mapType(inner)
	}
	// Handle Go-style slice syntax (if already transformed or parsed as []T)
	if strings.HasPrefix(t, "[]") {
		inner := t[2:]
		return "[]" + mapType(inner)
	}

	switch t {
	case "Any":
		return "any"
	case "Int":
		return "int"
	case "Int32":
		return "int32"
	case "Int16":
		return "int16"
	case "Int8":
		return "int8"
	case "Int64":
		return "int64"
	case "UInt32":
		return "uint32"
	case "UInt16":
		return "uint16"
	case "UInt8":
		return "uint8"
	case "UInt64":
		return "uint64"
	case "String":
		return "string"
	case "Float":
		return "float32"
	case "Double":
		return "float64"
	case "Float32":
		return "float32"
	case "Float64":
		return "float64"
	case "Bool":
		return "bool"
	case "DType", "Dtype":
		return "mlx.Dtype"
	case "MLXArrayIndex", "MLXArrayIndexOperation":
		return "any"
	case "MLXArray":
		return "*mlx.Array"
	// nn layer types - map to *nn.Type for struct field types
	case "Linear":
		return "*nn.Linear"
	case "QuantizedLinear":
		return "*nn.QuantizedLinear"
	case "Sigmoid":
		return "*nn.Sigmoid"
	case "ReLU":
		return "*nn.ReLU"
	case "Tanh":
		return "*nn.Tanh"
	case "GELU":
		return "*nn.GELU"
	case "SiLU":
		return "*nn.SiLU"
	case "Softmax":
		return "*nn.Softmax"
	case "Embedding":
		return "*nn.Embedding"
	case "LayerNorm":
		return "*nn.LayerNorm"
	case "RMSNorm":
		return "*nn.RMSNorm"
	case "Conv1d":
		return "*nn.Conv1d"
	case "Conv2d":
		return "*nn.Conv2d"
	case "Dropout":
		return "*nn.Dropout"
	// Swift array types
	case "[Int]":
		return "[]int"
	case "[Int32]":
		return "[]int32"
	case "[Int64]":
		return "[]int64"
	case "[Float]", "[Double]":
		return "[]float32"
	case "[Float32]":
		return "[]float32"
	case "[Float64]":
		return "[]float64"
	case "[String]":
		return "[]string"
	case "[Bool]":
		return "[]bool"
	case "[MLXArray]":
		return "[]*mlx.Array"
	case "[MLXArrayIndex]":
		return "[]any"
	default:
		return t
	}
}

// isTypelikeDictLit checks if a DictLit looks like a type expression (e.g., [String: String])
// rather than an actual dictionary literal (e.g., ["key": "value"])
func isTypelikeDictLit(d *DictLit) bool {
	if len(d.Keys) != 1 || len(d.Values) != 1 {
		return false
	}
	// Both key and value should be identifiers that look like type names
	keyId, keyIsId := d.Keys[0].(*Identifier)
	valId, valIsId := d.Values[0].(*Identifier)
	if !keyIsId || !valIsId {
		return false
	}
	// Type names typically start with uppercase
	return isTypeName(keyId.Name) && isTypeName(valId.Name)
}

// isTypeName checks if a name looks like a Swift type name
func isTypeName(name string) bool {
	if len(name) == 0 {
		return false
	}
	// Swift type names: String, Int, Float, Bool, MLXArray, etc.
	typeNames := map[string]bool{
		"String": true, "Int": true, "Float": true, "Double": true, "Bool": true,
		"MLXArray": true, "Array": true, "Dictionary": true, "Any": true,
	}
	return typeNames[name] || (name[0] >= 'A' && name[0] <= 'Z')
}

// inferDictValueType infers the Go type for dictionary literal values
func inferDictValueType(value Expr) string {
	switch v := value.(type) {
	case *BasicLit:
		switch v.Kind {
		case "INT":
			return "int"
		case "FLOAT":
			return "float64"
		case "BOOL":
			return "bool"
		case "STRING":
			return "string"
		}
	case *DictLit:
		// Nested dictionary - use interface{} for heterogeneous dicts
		return "interface{}"
	case *CallExpr:
		// Check if it's a call that returns *mlx.Array
		funcName := getFuncName(v.Fun)
		arrayFuncs := map[string]bool{
			"mlx.Ones": true, "mlx.Zeros": true,
			"mlx.NewArray": true, "mlx.Arange": true, "mlx.Full": true,
			"mlx.NewScalar": true, "mlx.Linspace": true,
			"random.MustNormal": true, "random.MustUniform": true,
		}
		if arrayFuncs[funcName] {
			return "*mlx.Array"
		}
		// Check for NestedDictionary/ModuleParameters construction functions
		nestedFuncs := map[string]bool{
			"mlx.Dict": true, "mlx.NewParameterValue": true, "mlx.NestedArray": true,
			"nn.ItemDictionary": true, "nn.ItemValue": true, "nn.ItemArray": true,
		}
		if nestedFuncs[funcName] {
			return "interface{}"
		}
		// Check method calls like .MustReshape(), .MustAstype()
		if sel, ok := v.Fun.(*SelectorExpr); ok {
			// If calling method on mlx package or array method, likely returns array
			if x, ok := sel.X.(*Identifier); ok && x.Name == "mlx" {
				return "*mlx.Array"
			}
			// MLX method calls typically return arrays
			arrayMethods := map[string]bool{
				"MustReshape": true, "MustAstype": true, "MustFlatten": true,
				"MustSqueeze": true, "MustExpandDims": true,
			}
			if arrayMethods[sel.Sel.Name] {
				return "*mlx.Array"
			}
		}
	case *SelectorExpr:
		// Check for enum constants like nn.ItemDictionary
		if v.X != nil {
			if id, ok := v.X.(*Identifier); ok && id.Name == "nn" {
				return "interface{}"
			}
		}
	case *Identifier:
		// Check if this identifier refers to an MLX array in the type context
		if tc := GetCurrentTypeContext(); tc != nil {
			varType := tc.GetVar(v.Name)
			if varType == TypeArray {
				return "*mlx.Array"
			}
		}
	case *ArrayLit:
		// Array of values - check first element's type
		if len(v.Elements) > 0 {
			elemType := inferDictValueType(v.Elements[0])
			return "[]" + elemType
		}
		return "[]interface{}"
	}
	return "string"
}

// isVarUsedInBlock checks if a variable name is referenced within a block
func isVarUsedInBlock(name string, block *BlockStmt) bool {
	if block == nil {
		return false
	}
	for _, stmt := range block.List {
		if isVarUsedInStmt(name, stmt) {
			return true
		}
	}
	return false
}

func isVarUsedInStmt(name string, stmt Stmt) bool {
	if stmt == nil {
		return false
	}
	switch s := stmt.(type) {
	case *ExprStmt:
		return isVarUsedInExpr(name, s.X)
	case *DeclStmt:
		if vd, ok := s.Decl.(*VarDecl); ok {
			return isVarUsedInExpr(name, vd.Value)
		}
	case *ReturnStmt:
		for _, e := range s.Results {
			if isVarUsedInExpr(name, e) {
				return true
			}
		}
	case *IfStmt:
		if isVarUsedInExpr(name, s.Cond) || isVarUsedInBlock(name, s.Body) {
			return true
		}
	case *ForStmt:
		return isVarUsedInBlock(name, s.Body)
	case *BlockStmt:
		return isVarUsedInBlock(name, s)
	}
	return false
}

// isSliceReturningExpr checks if an expression is a call to a method that returns
// a slice type (like Shape(), Strides(), MustImportedFunctionApply) rather than an MLX array.
// Used to decide between bracket notation (shape[0]) vs .Index() call (array.Index(0)).
func isSliceReturningExpr(expr Expr) bool {
	// Methods that return slices, not MLX arrays
	sliceReturningMethods := map[string]bool{
		"Shape":        true,
		"Strides":      true,
		"Layers":       true,
		"layers":       true,
		"makeIntSlice": true, // Test helper that returns []int
		// ImportedFunction apply methods return []*mlx.Array
		"MustImportedFunctionApply": true,
		"ImportedFunctionApply":     true,
		// Fixed-size array fields in nn types (e.g., [2]int, [3]int)
		"Stride":      true,
		"Padding":     true,
		"Dilation":    true,
		"KernelSize":  true,
		"OutputSize":  true,
		"ScaleFactor": true,
		"HiddenSize":  true,
		"HiddenShape": true,
	}

	// Variable names that are map types (use bracket notation)
	mapTypeVarNames := map[string]bool{
		"modules": true, // nn.ReflectChildren returns map[string]Module
		"collect": true, // Visit pattern collection variable
		"dict":    true, // Common dictionary variable
		"v":       true, // Common short dictionary variable
		"map":     true, // Literal map variable
	}

	switch e := expr.(type) {
	case *CallExpr:
		// Check if it's a method call like x.Shape() or mlx.ImportedFunctionApply(...)
		if sel, ok := e.Fun.(*SelectorExpr); ok {
			return sliceReturningMethods[sel.Sel.Name]
		}
		// Check if it's a call to a function that returns []*mlx.Array
		// (like importFunction result: f2(args), or local closure: f(args))
		if id, ok := e.Fun.(*Identifier); ok {
			if sliceReturningMethods[id.Name] {
				return true
			}
			// Check TypeContext for slice-returning function variables
			tc := GetCurrentTypeContext()
			if tc != nil {
				varType := tc.GetVar(id.Name)
				// Both TypeSliceReturningFunc (local closures, ForwardFunc) and
				// TypeImportedFunction return []*mlx.Array
				if varType == TypeSliceReturningFunc || varType == TypeImportedFunction {
					return true
				}
			}
		}
	case *SelectorExpr:
		// Property access like x.shape (before transformation to Shape())
		// After transformation, .shape becomes .Shape() which is a CallExpr
		return sliceReturningMethods[e.Sel.Name]
	case *Identifier:
		// Check for known map type variable names
		if mapTypeVarNames[e.Name] || strings.HasSuffix(e.Name, "Modules") {
			return true
		}
		// Check TypeContext for variables of slice types
		// TypeArraySlice: []*mlx.Array from split/valueAndGrad
		// TypePrimitiveSlice: []int, []float32, etc. (tracked in gen.go)
		tc := GetCurrentTypeContext()
		if tc != nil {
			varType := tc.GetVar(e.Name)
			if varType == TypeArraySlice || varType == TypePrimitiveSlice {
				return true
			}
		}
	case *ArrayLit, *TypedArrayLit, *CompositeLit:
		// Array literals and composite literals are slices - use bracket notation
		return true
	}
	return false
}

func isVarUsedInExpr(name string, expr Expr) bool {
	if expr == nil {
		return false
	}
	switch e := expr.(type) {
	case *Identifier:
		return e.Name == name
	case *BinaryExpr:
		return isVarUsedInExpr(name, e.Left) || isVarUsedInExpr(name, e.Right)
	case *UnaryExpr:
		return isVarUsedInExpr(name, e.X)
	case *TypeAssertExpr:
		return isVarUsedInExpr(name, e.X)
	case *CallExpr:
		if isVarUsedInExpr(name, e.Fun) {
			return true
		}
		for _, arg := range e.Args {
			if isVarUsedInExpr(name, arg.Value) {
				return true
			}
		}
	case *SelectorExpr:
		return isVarUsedInExpr(name, e.X)
	case *IndexExpr:
		if isVarUsedInExpr(name, e.X) {
			return true
		}
		for _, idx := range e.Indices {
			if isVarUsedInExpr(name, idx) {
				return true
			}
		}
	case *LabeledIndexExpr:
		return isVarUsedInExpr(name, e.X) || isVarUsedInExpr(name, e.Value)
	case *ParenExpr:
		return isVarUsedInExpr(name, e.X)
	case *ArrayLit:
		for _, el := range e.Elements {
			if isVarUsedInExpr(name, el) {
				return true
			}
		}
	case *TypedArrayLit:
		for _, el := range e.Elements {
			if isVarUsedInExpr(name, el) {
				return true
			}
		}
	case *FixedArrayLit:
		for _, el := range e.Elements {
			if isVarUsedInExpr(name, el) {
				return true
			}
		}
	}
	return false
}

// isKnownMethod returns true if the name is a known method that should not be capitalized
func isKnownMethod(name string) bool {
	knownMethods := map[string]bool{
		// Array methods
		"shape": true, "strides": true, "dtype": true, "ndim": true, "size": true,
		// Common methods
		"forward": true, "backward": true, "apply": true, "update": true,
		"parameters": true, "children": true, "modules": true,
		// Test helpers
		"description": true, "string": true,
	}
	return knownMethods[name]
}

// multiLabeledMethodName determines the Go method name for a multi-labeled subscript
// based on the labels used. Common patterns:
// [stride: N, axis: M] -> MustStrideAxis
// [from: K, stride: N, axis: M] -> MustSlice or similar
func multiLabeledMethodName(args []CallArg) string {
	if len(args) == 0 {
		return "MustIndex"
	}

	// Check for stride/axis pattern
	hasStride := false
	hasAxis := false
	hasFrom := false
	for _, arg := range args {
		switch arg.Label {
		case "stride":
			hasStride = true
		case "axis":
			hasAxis = true
		case "from":
			hasFrom = true
		}
	}

	if hasFrom && hasStride && hasAxis {
		return "MustStrideAxisFrom"
	}
	if hasStride && hasAxis {
		return "MustStrideAxis"
	}
	if hasStride {
		return "MustStride"
	}

	// Default - just use the first label capitalized
	return "Must" + strings.Title(args[0].Label)
}

// isStrideAxisSubscript checks if args match [stride: X, axis: Y] pattern
func isStrideAxisSubscript(args []CallArg) bool {
	if len(args) != 2 {
		return false
	}
	hasStride := false
	hasAxis := false
	for _, arg := range args {
		if arg.Label == "stride" {
			hasStride = true
		}
		if arg.Label == "axis" {
			hasAxis = true
		}
	}
	return hasStride && hasAxis
}

// extractStrideAxis extracts stride and axis values from [stride: X, axis: Y]
func extractStrideAxis(args []CallArg) (stride, axis Expr) {
	for _, arg := range args {
		if arg.Label == "stride" {
			stride = arg.Value
		}
		if arg.Label == "axis" {
			axis = arg.Value
		}
	}
	return
}

// isFromStrideAxisSubscript checks if args match [from: X, stride: Y, axis: Z] pattern
func isFromStrideAxisSubscript(args []CallArg) bool {
	if len(args) != 3 {
		return false
	}
	hasFrom := false
	hasStride := false
	hasAxis := false
	for _, arg := range args {
		if arg.Label == "from" {
			hasFrom = true
		}
		if arg.Label == "stride" {
			hasStride = true
		}
		if arg.Label == "axis" {
			hasAxis = true
		}
	}
	return hasFrom && hasStride && hasAxis
}

// extractFromStrideAxis extracts from, stride, and axis values
func extractFromStrideAxis(args []CallArg) (from, stride, axis Expr) {
	for _, arg := range args {
		if arg.Label == "from" {
			from = arg.Value
		}
		if arg.Label == "stride" {
			stride = arg.Value
		}
		if arg.Label == "axis" {
			axis = arg.Value
		}
	}
	return
}

// isIndexAxisSubscript checks if args match [index, axis: Y] pattern
// where the first arg has no label (positional) and second has "axis" label
func isIndexAxisSubscript(args []CallArg) bool {
	if len(args) != 2 {
		return false
	}
	// First arg must be unlabeled (positional index)
	if args[0].Label != "" {
		return false
	}
	// Second arg must be "axis"
	return args[1].Label == "axis"
}

// extractIndexAxis extracts index and axis values from [index, axis: Y]
func extractIndexAxis(args []CallArg) (index, axis Expr) {
	if len(args) >= 1 && args[0].Label == "" {
		index = args[0].Value
	}
	for _, arg := range args {
		if arg.Label == "axis" {
			axis = arg.Value
		}
	}
	return
}

// isComplexInitializer returns true if a field initializer contains Swift-specific
// patterns that don't translate cleanly to Go (closures, type calls, shorthand enums, etc.)
func isComplexInitializer(expr Expr) bool {
	if expr == nil {
		return false
	}
	switch e := expr.(type) {
	case *ClosureExpr, *FuncLit, *TypedFuncLit:
		// Closures are complex - skip
		return true
	case *CallExpr:
		// Check if this looks like a type initializer call that won't translate
		// e.g., [Chat.Message]() or SomeType()
		if arr, ok := e.Fun.(*ArrayLit); ok {
			// [Type]() pattern - complex
			_ = arr
			return true
		}
		if sl, ok := e.Fun.(*SliceType); ok {
			// []Type{...}() pattern - complex
			_ = sl
			return true
		}
		// Check for closures in arguments
		for _, arg := range e.Args {
			if isComplexInitializer(arg.Value) {
				return true
			}
		}
	case *SelectorExpr:
		// Check for shorthand enum patterns like .System(x)
		if e.X == nil {
			return true // .Something pattern without receiver
		}
	}
	return false
}

// hasComplexInitBody returns true if an init method body contains patterns
// that don't translate cleanly to Go
func hasComplexInitBody(body *BlockStmt) bool {
	if body == nil || len(body.List) == 0 {
		return false
	}
	for _, stmt := range body.List {
		if stmtIsComplex(stmt) {
			return true
		}
	}
	return false
}

// stmtIsComplex checks if a statement contains complex Swift patterns
func stmtIsComplex(stmt Stmt) bool {
	if stmt == nil {
		return false
	}
	switch s := stmt.(type) {
	case *ExprStmt:
		return exprIsComplex(s.X)
	case *DeclStmt:
		if vd, ok := s.Decl.(*VarDecl); ok {
			return isComplexInitializer(vd.Value)
		}
	case *IfStmt:
		// If statements in init are usually complex
		return true
	case *ForStmt:
		return true
	case *SwitchStmt:
		return true
	}
	return false
}

// exprIsComplex checks if an expression contains complex Swift patterns
func exprIsComplex(expr Expr) bool {
	if expr == nil {
		return false
	}
	switch e := expr.(type) {
	case *ClosureExpr, *FuncLit, *TypedFuncLit:
		return true
	case *CallExpr:
		// Check for shorthand enum in function call like .append(.System(x))
		if sel, ok := e.Fun.(*SelectorExpr); ok {
			if sel.X == nil {
				return true // .Method() pattern
			}
		}
		for _, arg := range e.Args {
			if exprIsComplex(arg.Value) {
				return true
			}
		}
	case *SelectorExpr:
		if e.X == nil {
			return true // .Something shorthand enum
		}
	case *BinaryExpr:
		return exprIsComplex(e.Left) || exprIsComplex(e.Right)
	}
	return false
}

// isScalarGoType returns true if the Go type string represents a scalar type
func isScalarGoType(t string) bool {
	scalarTypes := map[string]bool{
		"int": true, "int8": true, "int16": true, "int32": true, "int64": true,
		"uint": true, "uint8": true, "uint16": true, "uint32": true, "uint64": true,
		"float32": true, "float64": true,
		"bool": true, "byte": true, "rune": true,
	}
	return scalarTypes[t]
}

// isArrayGoType returns true if the Go type string represents an MLX array type
func isArrayGoType(t string) bool {
	return t == "*mlx.Array" || t == "mlx.Array"
}

// isArraySliceGoType returns true if the Go type string represents a slice of MLX arrays
func isArraySliceGoType(t string) bool {
	return t == "[]*mlx.Array" || t == "[]mlx.Array"
}

// isPrimitiveSliceGoType returns true if the Go type string represents a primitive slice
func isPrimitiveSliceGoType(t string) bool {
	primitiveSlices := map[string]bool{
		"[]int": true, "[]int8": true, "[]int16": true, "[]int32": true, "[]int64": true,
		"[]uint": true, "[]uint8": true, "[]uint16": true, "[]uint32": true, "[]uint64": true,
		"[]float32": true, "[]float64": true,
		"[]bool": true, "[]byte": true, "[]rune": true,
		"[]string": true,
	}
	return primitiveSlices[t]
}
