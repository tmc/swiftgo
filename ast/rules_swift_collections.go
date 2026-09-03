package ast

// isZeroLiteral checks if an expression is a literal 0 or 0.0
func isZeroLiteral(e Expr) bool {
	if lit, ok := e.(*BasicLit); ok {
		return lit.Value == "0" || lit.Value == "0.0"
	}
	return false
}

func GetSwiftCollectionRules() []Rule {
	return []Rule{
		ArrayAppendRule(),     // Transform array.append(x) to array = append(array, x)
		ArrayRemoveAllRule(),  // Transform array.removeAll() to array = []T{}
		ReduceToForLoopRule(), // Transform let x = arr.reduce(0, +) to for loop (must be early)
		ReduceInReturnRule(),  // Transform return arr.reduce(0, +) to temp var + for loop + return (must be after ReduceToForLoopRule)
		DropFirstRule(),
		DropLastRule(),
		ArrayLastRule(),
		ArrayConcatenationRule(),
		ReduceRule(),
		ArrayConstructorRule(),
		// Note: StrideSequenceRule is registered in transformers.go (before MLXArrayConstructorRule)
		// so it's not included here to avoid duplicate registration
	}
}

// ReduceInReturnRule transforms reduce in return statements to for loops
// Swift: return arr.reduce(0, +) -> Go: sum := 0; for _, v := range arr { sum += v }; return sum
// Must run AFTER ReduceToForLoopRule to avoid conflicts
func ReduceInReturnRule() Rule {
	// Map operator identifiers to Go operators
	operatorMap := map[string]string{
		"+": "+=",
		"-": "-=",
		"*": "*=",
		"/": "/=",
	}

	return Rule{
		Name: "Reduce in Return to For Loop",
		Match: func(n Node) bool {
			// Match ReturnStmt with single result that's a reduce call
			ret, ok := n.(*ReturnStmt)
			if !ok || len(ret.Results) != 1 {
				return false
			}
			call, ok := ret.Results[0].(*CallExpr)
			if !ok {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok || sel.Sel == nil || sel.Sel.Name != "reduce" {
				return false
			}
			// Check if we have the pattern: .reduce(init, op) where op is a simple operator
			if len(call.Args) != 2 {
				return false
			}
			// Check if second argument is an operator (could be UnaryExpr or Identifier)
			arg := call.Args[1].Value

			// Handle UnaryExpr (like +, -, *, /)
			if unary, ok := arg.(*UnaryExpr); ok {
				_, isOp := operatorMap[unary.Op]
				return isOp
			}

			// Handle Identifier (for named operators)
			if opId, ok := arg.(*Identifier); ok {
				_, isOp := operatorMap[opId.Name]
				return isOp
			}

			return false
		},
		Apply: func(n Node) Node {
			ret := n.(*ReturnStmt)
			call := ret.Results[0].(*CallExpr)
			sel := call.Fun.(*SelectorExpr)
			arrayExpr := sel.X
			initialValue := call.Args[0].Value

			// Extract the operator
			arg := call.Args[1].Value
			var op string
			if unary, ok := arg.(*UnaryExpr); ok {
				op = unary.Op
			} else if opId, ok := arg.(*Identifier); ok {
				op = opId.Name
			}
			compoundOp := operatorMap[op]

			// Try to get the element type from the array to cast the initial value
			var typedInitialValue Expr = initialValue
			if arrayId, ok := arrayExpr.(*Identifier); ok {
				if tc := GetCurrentTypeContext(); tc != nil {
					elemType := tc.GetElementType(arrayId.Name)
					if elemType != "" && isZeroLiteral(initialValue) {
						// Cast 0 to the proper type: float32(0), int(0), etc.
						typedInitialValue = &CallExpr{
							Fun:  &Identifier{Name: elemType},
							Args: []CallArg{{Value: initialValue}},
						}
					}
				}
			}

			// Generate: sum := initialValue (or sum := float32(initialValue))
			tempVarName := &Identifier{Name: "sum"}
			varDecl := &VarDecl{
				Name:  tempVarName,
				Value: typedInitialValue,
				Tok:   "let", // Use "let" to generate := form instead of var
			}

			// Wrap VarDecl in DeclStmt to make it a statement
			varStmt := &DeclStmt{Decl: varDecl}

			// Generate: for _, v := range arrayExpr { sum op= v }
			// Use the __TUPLE__ encoding for multiple loop variables
			forLoop := &ForStmt{
				Init: &Identifier{Name: "___TUPLE__v"},
				In:   arrayExpr,
				Body: &BlockStmt{
					List: []Stmt{
						&ExprStmt{
							X: &BinaryExpr{
								Left:  tempVarName,
								Op:    compoundOp,
								Right: &Identifier{Name: "v"},
							},
						},
					},
				},
			}

			// Generate: return sum
			returnStmt := &ReturnStmt{
				Results: []Expr{tempVarName},
			}

			// Return a block containing all three statements
			return &BlockStmt{
				List: []Stmt{varStmt, forLoop, returnStmt},
			}
		},
	}
}

// ReduceToForLoopRule transforms Swift reduce with operators to Go for loops
// Swift: let sum = losses.reduce(0, +) -> Go: sum := 0; for _, v := range losses { sum += v }
// Only handles simple binary operators (+, -, *, /)
func ReduceToForLoopRule() Rule {
	// Map operator identifiers to Go operators
	operatorMap := map[string]string{
		"+": "+=",
		"-": "-=",
		"*": "*=",
		"/": "/=",
	}

	return Rule{
		Name: "Reduce to For Loop",
		Match: func(n Node) bool {
			// Match DeclStmt containing VarDecl with reduce call
			declStmt, ok := n.(*DeclStmt)
			if !ok {
				return false
			}
			vd, ok := declStmt.Decl.(*VarDecl)
			if !ok || vd.Value == nil {
				return false
			}
			call, ok := vd.Value.(*CallExpr)
			if !ok {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok || sel.Sel == nil {
				return false
			}
			if sel.Sel.Name != "reduce" {
				return false
			}
			// Check if we have the pattern: .reduce(init, op) where op is a simple operator
			if len(call.Args) != 2 {
				return false
			}
			// Check if second argument is an operator (could be UnaryExpr or Identifier)
			arg := call.Args[1].Value

			// Handle UnaryExpr (like +, -, *, /)
			if unary, ok := arg.(*UnaryExpr); ok {
				_, isOp := operatorMap[unary.Op]
				return isOp
			}

			// Handle Identifier (for named operators)
			if opId, ok := arg.(*Identifier); ok {
				_, isOp := operatorMap[opId.Name]
				return isOp
			}

			return false
		},
		Apply: func(n Node) Node {
			declStmt := n.(*DeclStmt)
			vd := declStmt.Decl.(*VarDecl)
			call := vd.Value.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)
			arrayExpr := sel.X
			initialValue := call.Args[0].Value

			// Extract the operator
			arg := call.Args[1].Value
			var op string
			if unary, ok := arg.(*UnaryExpr); ok {
				op = unary.Op
			} else if opId, ok := arg.(*Identifier); ok {
				op = opId.Name
			}
			compoundOp := operatorMap[op]

			// Try to get the element type from the array to cast the initial value
			var typedInitialValue Expr = initialValue
			if arrayId, ok := arrayExpr.(*Identifier); ok {
				if tc := GetCurrentTypeContext(); tc != nil {
					elemType := tc.GetElementType(arrayId.Name)
					if elemType != "" && isZeroLiteral(initialValue) {
						// Cast 0 to the proper type: float32(0), int(0), etc.
						typedInitialValue = &CallExpr{
							Fun:  &Identifier{Name: elemType},
							Args: []CallArg{{Value: initialValue}},
						}
					}
				}
			}

			// Generate: varName := initialValue (or varName := float32(initialValue))
			varDecl := &VarDecl{
				Name:  vd.Name,
				Value: typedInitialValue,
				Type:  vd.Type,
				Tok:   "let", // Use "let" to generate := form instead of var
			}

			// Wrap VarDecl in DeclStmt to make it a statement
			varStmt := &DeclStmt{Decl: varDecl}

			// Generate: for _, v := range arrayExpr { varName op= v }
			// Use the __TUPLE__ encoding for multiple loop variables
			forLoop := &ForStmt{
				Init: &Identifier{Name: "___TUPLE__v"},
				In:   arrayExpr,
				Body: &BlockStmt{
					List: []Stmt{
						&ExprStmt{
							X: &BinaryExpr{
								Left:  vd.Name,
								Op:    compoundOp,
								Right: &Identifier{Name: "v"},
							},
						},
					},
				},
			}

			// Return a block containing both statements
			return &BlockStmt{
				List: []Stmt{varStmt, forLoop},
			}
		},
	}
}

// ArrayAppendRule transforms Swift array.append(x) to Go's append builtin
// Swift: array.append(x) -> Go: array = append(array, x)
// Note: This needs to be converted to an assignment statement, not just an expression
func ArrayAppendRule() Rule {
	return Rule{
		Name: "Array .append() to append()",
		Match: func(n Node) bool {
			// Match ExprStmt containing a call to .append()
			exprStmt, ok := n.(*ExprStmt)
			if !ok {
				return false
			}
			call, ok := exprStmt.X.(*CallExpr)
			if !ok {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok {
				return false
			}
			return sel.Sel != nil && (sel.Sel.Name == "append" || sel.Sel.Name == "Append")
		},
		Apply: func(n Node) Node {
			exprStmt := n.(*ExprStmt)
			call := exprStmt.X.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)
			arrayExpr := sel.X

			// Transform to assignment: array = append(array, value)
			assignExpr := &BinaryExpr{
				Op:   "=",
				Left: arrayExpr,
				Right: &CallExpr{
					Fun:  &Identifier{Name: "append"},
					Args: append([]CallArg{{Value: arrayExpr}}, call.Args...),
				},
			}
			// Wrap in ExprStmt to maintain statement type
			return &ExprStmt{X: assignExpr}
		},
	}
}

// ArrayRemoveAllRule transforms Swift array.removeAll() to Go slice reset
// Swift: array.removeAll() -> Go: array = []T{} (where T is the element type)
func ArrayRemoveAllRule() Rule {
	return Rule{
		Name: "Array .removeAll() to slice reset",
		Match: func(n Node) bool {
			exprStmt, ok := n.(*ExprStmt)
			if !ok {
				return false
			}
			call, ok := exprStmt.X.(*CallExpr)
			if !ok {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok {
				return false
			}
			return sel.Sel != nil && sel.Sel.Name == "removeAll"
		},
		Apply: func(n Node) Node {
			exprStmt := n.(*ExprStmt)
			call := exprStmt.X.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)
			arrayExpr := sel.X

			// Transform to assignment: array = []T{}
			// Try to preserve the element type from the type context
			var rightSide Expr = &ArrayLit{Elements: []Expr{}}
			if arrayId, ok := arrayExpr.(*Identifier); ok {
				if tc := GetCurrentTypeContext(); tc != nil {
					elemType := tc.GetElementType(arrayId.Name)
					if elemType != "" {
						// Create a typed array literal: []float32{}, []int{}, etc.
						rightSide = &TypedArrayLit{
							Type:     elemType,
							Elements: []Expr{},
						}
					}
				}
			}

			assignExpr := &BinaryExpr{
				Op:    "=",
				Left:  arrayExpr,
				Right: rightSide,
			}
			// Wrap in ExprStmt to maintain statement type
			return &ExprStmt{X: assignExpr}
		},
	}
}

// ArrayConstructorRule transforms Array(seq) to seq.
// Swift: Array(stride(...)) -> Go: strideSequence(...)
func ArrayConstructorRule() Rule {
	return Rule{
		Name: "Array constructor removal",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			id, ok := call.Fun.(*Identifier)
			return ok && id.Name == "Array" && len(call.Args) == 1
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			return call.Args[0].Value
		},
	}
}

// ArrayConcatenationRule transforms arr1 + arr2 to append(arr1, arr2...)
func ArrayConcatenationRule() Rule {
	return Rule{
		Name: "Array Concatenation",
		Match: func(n Node) bool {
			bin, ok := n.(*BinaryExpr)
			if !ok || bin.Op != "+" {
				return false
			}
			// Heuristic: assume array concatenation if both operands are array literals or identifiers that could be arrays.
			// More robust type checking would be needed for a perfect solution.
			_, okLeftArr := bin.Left.(*ArrayLit)
			_, okRightArr := bin.Right.(*ArrayLit)
			_, okLeftIdent := bin.Left.(*Identifier)
			_, okRightIdent := bin.Right.(*Identifier)

			// Match if at least one is an array literal and the other could be an array.
			return (okLeftArr || okRightArr) && (okLeftIdent || okRightIdent || okLeftArr || okRightArr)
		},
		Apply: func(n Node) Node {
			bin := n.(*BinaryExpr)
			// Transform arr1 + arr2 to append(arr1, arr2...)
			return &CallExpr{
				Fun: &Identifier{Name: "append"},
				Args: []CallArg{
					{Value: bin.Left},
					{Value: bin.Right, Variadic: true},
				},
			}
		},
	}
}

// ArrayLastRule transforms array.last! to array[len(array)-1]
func ArrayLastRule() Rule {
	return Rule{
		Name: "array.last!",
		Match: func(n Node) bool {
			// Match UnaryExpr where Op is "!" and X is SelectorExpr for ".last"
			unary, ok := n.(*UnaryExpr)
			if !ok || unary.Op != "!" {
				return false
			}
			sel, ok := unary.X.(*SelectorExpr)
			if !ok {
				return false
			}
			return sel.Sel.Name == "last" || sel.Sel.Name == "Last"
		},
		Apply: func(n Node) Node {
			unary := n.(*UnaryExpr)
			sel := unary.X.(*SelectorExpr)
			array := sel.X // The array expression

			// Build Go equivalent: array[len(array)-1]
			lenCall := &CallExpr{
				Fun:  &Identifier{Name: "len"},
				Args: []CallArg{{Value: array}},
			}
			minusOne := &BinaryExpr{
				Left:  lenCall,
				Op:    "-",
				Right: &BasicLit{Kind: "INT", Value: "1"},
			}

			return &IndexExpr{
				X:       array,
				Indices: []Expr{minusOne},
			}
		},
	}
}

// DropLastRule transforms x.dropLast(n) to dropLast(x, n)
func DropLastRule() Rule {
	return Rule{
		Name: "dropLast",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok {
				return false
			}
			return sel.Sel.Name == "dropLast" || sel.Sel.Name == "DropLast"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)

			var count Expr = &BasicLit{Kind: "INT", Value: "1"}
			if len(call.Args) > 0 {
				count = call.Args[0].Value
			}

			return &CallExpr{
				Fun: &Identifier{Name: "dropLast"},
				Args: []CallArg{
					{Value: sel.X},
					{Value: count},
				},
			}
		},
	}
}

// DropFirstRule transforms x.dropFirst(n) to dropFirst(x, n)
func DropFirstRule() Rule {
	return Rule{
		Name: "dropFirst",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok {
				return false
			}
			return sel.Sel.Name == "dropFirst" || sel.Sel.Name == "DropFirst"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)

			var count Expr = &BasicLit{Kind: "INT", Value: "1"}
			if len(call.Args) > 0 {
				count = call.Args[0].Value
			}

			return &CallExpr{
				Fun: &Identifier{Name: "dropFirst"},
				Args: []CallArg{
					{Value: sel.X},
					{Value: count},
				},
			}
		},
	}
}

// StrideSequenceRule transforms stride(from:to:by:) to strideSequence(from, to, by)
// or strideSequenceFloat32 for Float types
// Swift: stride(from: 0, to: 10, by: 1) -> Go: strideSequence(0, 10, 1)
// Swift: stride(from: Float(0.5), to: Float(1.5), by: Float(0.1)) -> Go: strideSequenceFloat32(0.5, 1.5, 0.1)
func StrideSequenceRule() Rule {
	return Rule{
		Name: "stride(from:to:by:)",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			id, ok := call.Fun.(*Identifier)
			if !ok {
				return false
			}
			return id.Name == "stride" && hasLabel(call.Args, "from")
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			// Extract arguments
			var from, to, by Expr
			for _, arg := range call.Args {
				switch arg.Label {
				case "from":
					from = arg.Value
				case "to":
					to = arg.Value
				case "by":
					by = arg.Value
				}
			}

			// Check if arguments are wrapped in float type casts (float32, float64, etc.)
			// Note: SwiftTypeCastRule runs before this, so Float(x) is already converted to float32(x)
			// If found, unwrap them and use strideSequenceFloat32
			isFloat := false
			if fromCall, ok := from.(*CallExpr); ok {
				if fromId, ok := fromCall.Fun.(*Identifier); ok {
					if fromId.Name == "float32" || fromId.Name == "float64" || fromId.Name == "Float" {
						isFloat = true
						// Unwrap float32(...) to get the inner value
						if len(fromCall.Args) > 0 {
							from = fromCall.Args[0].Value
						}
					}
				}
			}
			if toCall, ok := to.(*CallExpr); ok {
				if toId, ok := toCall.Fun.(*Identifier); ok {
					if toId.Name == "float32" || toId.Name == "float64" || toId.Name == "Float" {
						// Unwrap float32(...) to get the inner value
						if len(toCall.Args) > 0 {
							to = toCall.Args[0].Value
						}
					}
				}
			}
			if byCall, ok := by.(*CallExpr); ok {
				if byId, ok := byCall.Fun.(*Identifier); ok {
					if byId.Name == "float32" || byId.Name == "float64" || byId.Name == "Float" {
						// Unwrap float32(...) to get the inner value
						if len(byCall.Args) > 0 {
							by = byCall.Args[0].Value
						}
					}
				}
			}

			funcName := "strideSequence"
			if isFloat {
				funcName = "strideSequenceFloat32"
			}

			return &CallExpr{
				Fun: &Identifier{Name: funcName},
				Args: []CallArg{
					{Value: from},
					{Value: to},
					{Value: by},
				},
			}
		},
	}
}

// ensureFloat64Expr converts an expression to a float64 cast expression.
func ensureFloat64Expr(e Expr) Expr {
	// Create a cast to float64: float64(expr)
	return &CallExpr{
		Fun:  &Identifier{Name: "float64"},
		Args: []CallArg{{Value: e}},
	}
}

func hasLabel(args []CallArg, label string) bool {
	for _, arg := range args {
		if arg.Label == label {
			return true
		}
	}
	return false
}

// ReduceRule transforms x.reduce(init, op) to reduce(x, init, op)
// Handles $0/$1 transformation and type inference for closures.
func ReduceRule() Rule {
	return Rule{
		Name: "reduce",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok {
				return false
			}
			if sel.Sel.Name != "reduce" && sel.Sel.Name != "Reduce" {
				return false
			}
			return len(call.Args) >= 2
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)
			collectionExpr := sel.X
			initExpr := call.Args[0].Value
			opExpr := call.Args[1].Value

			// Check if op is a closure that needs transformation
			var closureBody Expr
			isClosure := false

			if closure, ok := opExpr.(*ClosureExpr); ok {
				isClosure = true
				if len(closure.Body.List) > 0 {
					if exprStmt, ok := closure.Body.List[0].(*ExprStmt); ok {
						closureBody = exprStmt.X
					}
				}
			} else if funcLit, ok := opExpr.(*FuncLit); ok {
				isClosure = true
				if len(funcLit.Body.List) > 0 {
					if exprStmt, ok := funcLit.Body.List[0].(*ExprStmt); ok {
						closureBody = exprStmt.X
					}
				}
			}

			// If it's a closure and we have body, transform parameters
			if isClosure && closureBody != nil {
				// Replace $0 with acc and $1 with val
				transformedBody := replaceClosureParam(closureBody, "$0", "acc")
				transformedBody = replaceClosureParam(transformedBody, "$1", "val")

				// Infer types
				elemType := inferGoElementType(collectionExpr)
				accType := inferGoType(initExpr)
				if accType == "int" && elemType == "float32" {
					// promotion - handled by Go types?
				}

				// Create typed function literal: func(acc U, val T) U
				funcLit := &TypedFuncLit{
					Params: []FuncParam{
						{Name: "acc", Type: accType},
						{Name: "val", Type: elemType},
					},
					ReturnType: accType, // Accumulator type defines return type
					Body: &BlockStmt{
						List: []Stmt{
							&ReturnStmt{Results: []Expr{transformedBody.(Expr)}},
						},
					},
				}
				opExpr = funcLit
			}

			return &CallExpr{
				Fun: &Identifier{Name: "reduce"},
				Args: []CallArg{
					{Value: collectionExpr},
					call.Args[0],    // initial value
					{Value: opExpr}, // transformed operator/closure
				},
			}
		},
	}
}
