package ast

func GetSwiftClosureRules() []Rule {
	return []Rule{
		SwiftMapRule(),
		SwiftFilterRule(),
		ClosureImplicitReturnRule(),       // Add explicit return to single-expression closures
		ClosureMultiStatementReturnRule(), // Infer return type for multi-statement closures
		SliceReturnArrayLitRule(),         // Transform ArrayLit to TypedArrayLit in slice-returning functions
		TrailingClosureRule(),             // Generic trailing closure handler
	}
}

// SwiftMapRule transforms array.map { ... } to MapSlice(array, func(...) { ... })
func SwiftMapRule() Rule {
	return Rule{
		Name: "Swift .map to MapSlice",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok {
				return false
			}
			return sel.Sel.Name == "map"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)

			// Transform array.map(...) to MapSlice(array, ...)
			return &CallExpr{
				Fun:  ParseFuncExpr("MapSlice"),
				Args: append([]CallArg{{Value: sel.X}}, call.Args...),
			}
		},
	}
}

// SwiftFilterRule transforms array.filter { ... } to FilterSlice(array, func(...) { ... })
// Handles $0 transformation and type inference.
func SwiftFilterRule() Rule {
	return Rule{
		Name: "Swift .filter to FilterSlice",
		Match: func(n Node) bool {
			// Match CallExpr where Fun is SelectorExpr with .filter
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok {
				return false
			}
			if sel.Sel.Name != "filter" && sel.Sel.Name != "Filter" {
				return false
			}
			// Must have a closure argument
			if len(call.Args) == 0 {
				return false
			}
			_, isClosureExpr := call.Args[0].Value.(*ClosureExpr)
			_, isFuncLit := call.Args[0].Value.(*FuncLit)
			return isClosureExpr || isFuncLit
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)
			sliceExpr := sel.X

			// Get the closure body
			var closureBody Expr
			if closure, ok := call.Args[0].Value.(*ClosureExpr); ok {
				if len(closure.Body.List) > 0 {
					if exprStmt, ok := closure.Body.List[0].(*ExprStmt); ok {
						closureBody = exprStmt.X
					}
				}
			} else if funcLit, ok := call.Args[0].Value.(*FuncLit); ok {
				if len(funcLit.Body.List) > 0 {
					if exprStmt, ok := funcLit.Body.List[0].(*ExprStmt); ok {
						closureBody = exprStmt.X
					}
				}
			}

			// If no body, return simple call (fallback)
			if closureBody == nil {
				return &CallExpr{
					Fun:  ParseFuncExpr("FilterSlice"),
					Args: append([]CallArg{{Value: sliceExpr}}, call.Args...),
				}
			}

			// Replace $0 with x in the closure body
			transformedBody := replaceClosureParam(closureBody, "$0", "x")

			// Infer element type of the collection
			elemType := inferGoElementType(sliceExpr)

			// Create the Go func literal: func(x T) bool
			funcLit := &TypedFuncLit{
				Params:     []FuncParam{{Name: "x", Type: elemType}},
				ReturnType: "bool",
				Body: &BlockStmt{
					List: []Stmt{
						&ReturnStmt{Results: []Expr{transformedBody.(Expr)}},
					},
				},
			}

			return &CallExpr{
				Fun: ParseFuncExpr("FilterSlice"),
				Args: []CallArg{
					{Value: sliceExpr},
					{Value: funcLit},
				},
			}
		},
	}
}

// inferReturnType attempts to infer the return type of an expression.
// Returns empty string if unable to infer.
func inferReturnType(expr Expr) string {
	switch e := expr.(type) {
	case *BinaryExpr:
		// For binary operations on integers, return int
		// For + - * / %, if both operands look like ints, return int
		switch e.Op {
		case "+", "-", "*", "/", "%":
			// Simple heuristic: if it's not obviously floating point, assume int
			return "int"
		case "==", "!=", "<", ">", "<=", ">=":
			return "bool"
		}
	case *BasicLit:
		// Infer from literal kind
		switch e.Kind {
		case "INT":
			return "int"
		case "FLOAT":
			return "float64"
		case "STRING":
			return "string"
		case "BOOL":
			return "bool"
		}
	case *CallExpr:
		// Can't easily infer from arbitrary calls, leave empty
		return ""
	case *Identifier:
		// Can't infer without type context
		return ""
	}
	return ""
}

// ClosureImplicitReturnRule adds explicit return statements to single-expression closures.
// Swift: { (a: Int, b: Int) in a + b } -> Go: func(a int, b int) int { return a + b }
// Swift closures with single expressions have implicit returns, Go requires explicit return.
func ClosureImplicitReturnRule() Rule {
	return Rule{
		Name: "Closure Implicit Return",
		Match: func(n Node) bool {
			closure, ok := n.(*ClosureExpr)
			if !ok || closure.Body == nil || len(closure.Body.List) != 1 {
				return false
			}
			// Check if the single statement is an expression statement (not already a return)
			exprStmt, isExprStmt := closure.Body.List[0].(*ExprStmt)
			if !isExprStmt {
				return false
			}
			// Don't transform if it's already a return statement
			_, isReturn := closure.Body.List[0].(*ReturnStmt)
			if isReturn {
				return false
			}
			// Don't transform if the expression is a void-returning call
			// (e.g., mlx.WithDefaultDeviceType, fmt.Printf)
			if call, ok := exprStmt.X.(*CallExpr); ok {
				if isVoidReturningCallExpr(call) {
					return false
				}
			}
			return true
		},
		Apply: func(n Node) Node {
			closure := n.(*ClosureExpr)
			exprStmt := closure.Body.List[0].(*ExprStmt)

			// Transform single expression into a return statement
			returnStmt := &ReturnStmt{
				Results: []Expr{exprStmt.X},
			}

			closure.Body.List[0] = returnStmt

			// Infer return type from the expression if not already set
			if closure.ReturnType == "" {
				// Try to infer return type from the expression
				returnType := inferReturnType(exprStmt.X)
				closure.ReturnType = returnType
			}

			return closure
		},
	}
}

// isVoidReturningCallExpr checks if the call is to a known void-returning function
func isVoidReturningCallExpr(call *CallExpr) bool {
	voidFuncs := map[string]bool{
		"mlx.WithDefaultDeviceType": true,
		"mlx.WithDefaultDevice":     true,
		"mlx.SetDefaultDevice":      true,
		"mlx.SetDefaultDeviceType":  true,
		"fmt.Printf":                true,
		"fmt.Println":               true,
	}
	name := getCallFuncName(call)
	return voidFuncs[name]
}

// getCallFuncName extracts the function name from a CallExpr
func getCallFuncName(call *CallExpr) string {
	if id, ok := call.Fun.(*Identifier); ok {
		return id.Name
	}
	if sel, ok := call.Fun.(*SelectorExpr); ok {
		if x, ok := sel.X.(*Identifier); ok {
			return x.Name + "." + sel.Sel.Name
		}
	}
	return ""
}

// ClosureMultiStatementReturnRule infers return types for multi-statement closures
// by looking at return statements.
func ClosureMultiStatementReturnRule() Rule {
	return Rule{
		Name: "Closure Multi-Statement Return Type Inference",
		Match: func(n Node) bool {
			closure, ok := n.(*ClosureExpr)
			if !ok || closure.Body == nil {
				return false
			}
			// Only apply if ReturnType is missing
			return closure.ReturnType == ""
		},
		Apply: func(n Node) Node {
			closure := n.(*ClosureExpr)

			// Scan for return statements in the body
			var returnType string
			for _, stmt := range closure.Body.List {
				if ret, ok := stmt.(*ReturnStmt); ok {
					if len(ret.Results) > 0 {
						// Infer type from returned expression
						t := inferReturnType(ret.Results[0])
						if t != "" {
							if returnType == "" {
								returnType = t
							} else if returnType != t {
								// Conflicting return types, fallback to generic or mixed?
								// For now, keep first found or mismatch means unknown.
								// In Go, mixed returns are errors, but here we just fail inference.
								return n
							}
						}
					}
				}
			}

			if returnType != "" {
				closure.ReturnType = returnType
			}

			return closure
		},
	}
}

// SliceReturnArrayLitRule transforms ArrayLit in return statements to TypedArrayLit
// when the enclosing function/closure returns a slice type.
// This prevents generateReturnStmt from unwrapping array literals as tuples.
//
// Example:
//
//	Swift: func fn(_ x: [MLXArray]) -> [MLXArray] { [x[0].square()] }
//	Wrong: func(x []*mlx.Array) []*mlx.Array { return x[0].MustSquare() }
//	Right: func(x []*mlx.Array) []*mlx.Array { return []*mlx.Array{x[0].MustSquare()} }
func SliceReturnArrayLitRule() Rule {
	return Rule{
		Name: "Slice Return Array Literal",
		Match: func(n Node) bool {
			// Match ClosureExpr, TypedFuncLit, or FuncDecl with slice return type
			switch node := n.(type) {
			case *ClosureExpr:
				return isSliceReturnType(node.ReturnType)
			case *TypedFuncLit:
				return isSliceReturnType(node.ReturnType)
			case *FuncDecl:
				return isSliceReturnType(node.ReturnType)
			}
			return false
		},
		Apply: func(n Node) Node {
			var body *BlockStmt
			var returnType string

			switch node := n.(type) {
			case *ClosureExpr:
				body = node.Body
				returnType = node.ReturnType
			case *TypedFuncLit:
				body = node.Body
				returnType = node.ReturnType
			case *FuncDecl:
				body = node.Body
				returnType = node.ReturnType
			}

			if body == nil {
				return n
			}

			// Extract element type from slice return type
			elemType := extractSliceElementType(returnType)
			if elemType == "" {
				return n
			}

			// Walk the body and transform ArrayLit in return statements
			transformReturnArrayLits(body, elemType)

			return n
		},
	}
}

// isSliceReturnType checks if the return type is a slice type like "[]*mlx.Array" or "[MLXArray]"
func isSliceReturnType(returnType string) bool {
	if returnType == "" {
		return false
	}
	// Check for Go slice syntax: []*Type or []Type
	if len(returnType) >= 2 && returnType[0] == '[' && returnType[1] == ']' {
		return true
	}
	// Check for Swift array syntax: [Type]
	if len(returnType) >= 2 && returnType[0] == '[' && returnType[len(returnType)-1] == ']' {
		return true
	}
	return false
}

// extractSliceElementType extracts the element type from a slice type
// e.g., "[]*mlx.Array" -> "*mlx.Array", "[MLXArray]" -> "*mlx.Array"
func extractSliceElementType(returnType string) string {
	if returnType == "" {
		return ""
	}
	// Go slice syntax: []*mlx.Array -> *mlx.Array
	if len(returnType) >= 2 && returnType[0] == '[' && returnType[1] == ']' {
		return returnType[2:]
	}
	// Swift array syntax: [MLXArray] -> *mlx.Array
	if len(returnType) >= 2 && returnType[0] == '[' && returnType[len(returnType)-1] == ']' {
		inner := returnType[1 : len(returnType)-1]
		// Map Swift types to Go
		switch inner {
		case "MLXArray":
			return "*mlx.Array"
		case "Int":
			return "int"
		case "Float":
			return "float32"
		case "Double":
			return "float64"
		case "String":
			return "string"
		case "Bool":
			return "bool"
		default:
			// For unknown types, try to use as-is with pointer prefix if it looks like a class
			if len(inner) > 0 && inner[0] >= 'A' && inner[0] <= 'Z' {
				return "*" + inner
			}
			return inner
		}
	}
	return ""
}

// transformReturnArrayLits walks a block and transforms ArrayLit in return statements to TypedArrayLit.
// Also handles Swift implicit returns (single expression statements).
func transformReturnArrayLits(body *BlockStmt, elemType string) {
	for i, stmt := range body.List {
		switch s := stmt.(type) {
		case *ReturnStmt:
			for j, result := range s.Results {
				if arrLit, ok := result.(*ArrayLit); ok {
					// Transform ArrayLit to TypedArrayLit
					s.Results[j] = &TypedArrayLit{
						Type:     elemType,
						Elements: arrLit.Elements,
					}
				}
			}
		case *ExprStmt:
			// Handle Swift implicit return (single expression that will become a return)
			// This is needed because the generator converts ExprStmt to ReturnStmt later
			if arrLit, ok := s.X.(*ArrayLit); ok {
				// Transform to explicit return with TypedArrayLit
				body.List[i] = &ReturnStmt{
					Results: []Expr{&TypedArrayLit{
						Type:     elemType,
						Elements: arrLit.Elements,
					}},
				}
			}
		case *IfStmt:
			// Recurse into if body and else
			if s.Body != nil {
				transformReturnArrayLits(s.Body, elemType)
			}
			if s.Else != nil {
				if elseBlock, ok := s.Else.(*BlockStmt); ok {
					transformReturnArrayLits(elseBlock, elemType)
				}
			}
		case *ForStmt:
			if s.Body != nil {
				transformReturnArrayLits(s.Body, elemType)
			}
		case *BlockStmt:
			transformReturnArrayLits(s, elemType)
		}
	}
}

// TrailingClosureRule ensures trailing closures are properly formatted as function arguments.
// (This might be handled by parser, but good to ensure).
// Swift: foo { ... } -> Go: foo(func() { ... })
// Actually, the parser handles this. This rule is more about type inference correction if needed.
func TrailingClosureRule() Rule {
	return Rule{
		Name: "Trailing Closure Fixup",
		Match: func(n Node) bool {
			// Placeholder for specific closure fixes
			return false
		},
		Apply: func(n Node) Node {
			return n
		},
	}
}
