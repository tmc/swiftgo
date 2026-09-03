package ast

import (
	"fmt"
	"os"
	"strings"
)

// CompoundAssignmentRule transforms compound assignments like a += b to a = mlx.Add(a, b)
// Swift: a += b  ->  Go: a = mlx.Add(a, b)
// Swift: a -= 1  ->  Go: a = mlx.SubtractScalar(a, 1)
// Swift: a[idx] += 1 -> Go: a = a.MustIndexSet(mlx.AddScalar(a.MustIndex(idx), 1), idx)
func CompoundAssignmentRule() Rule {
	// Map compound operators to binary operators
	compoundToOp := map[string]string{
		"+=": "+",
		"-=": "-",
		"*=": "*",
		"/=": "/",
	}

	// Map operators to MLX functions for array + array
	opToFunc := map[string]string{
		"+": "mlx.Add",
		"-": "mlx.Subtract",
		"*": "mlx.Multiply",
		"/": "mlx.Divide",
	}

	// Map operators to scalar functions for array + scalar
	opToScalarFunc := map[string]string{
		"+": "mlx.AddScalar",
		"-": "mlx.SubtractScalar",
		"*": "mlx.MultiplyScalar",
		"/": "mlx.DivideScalar",
	}

	isScalarLit := func(e Expr) bool {
		if lit, ok := e.(*BasicLit); ok {
			return lit.Kind == "INT" || lit.Kind == "FLOAT"
		}
		return false
	}

	// Helper to check if expression is likely an MLX array
	isLikelyMLXArray := func(e Expr) bool {
		// Check if it's a call to an MLX function
		if call, ok := e.(*CallExpr); ok {
			if sel, ok := call.Fun.(*SelectorExpr); ok {
				if id, ok := sel.X.(*Identifier); ok && id.Name == "mlx" {
					return true
				}
			}
			// Check for methods like .MustAdd, .Shape, etc.
			if sel, ok := call.Fun.(*SelectorExpr); ok {
				methodName := sel.Sel.Name
				if strings.HasPrefix(methodName, "Must") || methodName == "Shape" || methodName == "Dtype" {
					return true
				}
			}
		}
		// Check for selector like array.Shape (accessing MLX array properties)
		if sel, ok := e.(*SelectorExpr); ok {
			methodName := sel.Sel.Name
			if methodName == "Shape" || methodName == "Dtype" || methodName == "Ndim" {
				return true
			}
		}
		// Check type context
		if tc := GetCurrentTypeContext(); tc != nil {
			if id, ok := e.(*Identifier); ok {
				varType := tc.GetVar(id.Name)
				if varType == TypeArray {
					return true
				}
			}
		}
		return false
	}

	return Rule{
		Name: "Compound Assignment",
		Match: func(n Node) bool {
			bin, ok := n.(*BinaryExpr)
			if !ok {
				return false
			}
			_, isCompound := compoundToOp[bin.Op]
			// Only match if left side is likely an MLX array or an index expression
			_, isIndexExpr := bin.Left.(*IndexExpr)
			return isCompound && (isLikelyMLXArray(bin.Left) || isIndexExpr)
		},
		Apply: func(n Node) Node {
			bin := n.(*BinaryExpr)
			baseOp := compoundToOp[bin.Op]

			// Determine functions to use based on configuration
			ops := opToFunc
			scalarOps := opToScalarFunc
			fmt.Fprintf(os.Stderr, "DEBUG: UseSafeOps = %v\n", UseSafeOps)
			if UseSafeOps {
				// In safe mode, we use the base array functions (Add, Subtract) for everything
				// and wrap scalars in NewScalar, because AddScalar panics on error.
				ops = map[string]string{
					"+": "mlx.Add",
					"-": "mlx.Subtract",
					"*": "mlx.Multiply",
					"/": "mlx.Divide",
				}
				// We map scalar ops to the same functions, forcing NewScalar wrapping below
				scalarOps = ops
			}

			// Special case: a[idx] += b -> a = a.MustIndexSet(op(a.MustIndex(idx), b), idx)
			if idx, ok := bin.Left.(*IndexExpr); ok {
				var opCall *CallExpr
				// Build the operation: a.MustIndex(idx) op b
				indexCall := &CallExpr{
					Fun: &SelectorExpr{
						X:   idx.X,
						Sel: &Identifier{Name: "MustIndex"},
					},
					Args: make([]CallArg, len(idx.Indices)),
				}
				for i, index := range idx.Indices {
					indexCall.Args[i] = CallArg{Value: index}
				}

				if isScalarLit(bin.Right) {
					// Check if we need to wrap scalar for safe mode
					if UseSafeOps {
						opCall = &CallExpr{
							Fun: ParseFuncExpr(scalarOps[baseOp]),
							Args: []CallArg{
								{Value: indexCall},
								// Wrap scalar in NewScalar
								{Value: &CallExpr{
									Fun:  ParseFuncExpr("mlx.NewScalar"),
									Args: []CallArg{{Value: bin.Right}},
								}},
							},
						}
					} else {
						opCall = &CallExpr{
							Fun:  ParseFuncExpr(scalarOps[baseOp]),
							Args: []CallArg{{Value: indexCall}, {Value: bin.Right}},
						}
					}
				} else {
					opCall = &CallExpr{
						Fun:  ParseFuncExpr(ops[baseOp]),
						Args: []CallArg{{Value: indexCall}, {Value: bin.Right}},
					}
				}

				// Build a = a.MustIndexSet(opCall, indices...)
				indexSetArgs := []CallArg{{Value: opCall}}
				for _, index := range idx.Indices {
					indexSetArgs = append(indexSetArgs, CallArg{Value: index})
				}

				return &BinaryExpr{
					Op:   "=",
					Left: idx.X,
					Right: &CallExpr{
						Fun: &SelectorExpr{
							X:   idx.X,
							Sel: &Identifier{Name: "MustIndexSet"},
						},
						Args: indexSetArgs,
					},
				}
			}

			// Check if right side is a scalar literal
			if isScalarLit(bin.Right) {
				// a += 1 -> a = mlx.AddScalar(a, 1) or a = mlx.Add(a, mlx.NewScalar(1))
				var rightArg Expr = bin.Right
				if UseSafeOps {
					// Wrap scalar
					rightArg = &CallExpr{
						Fun:  ParseFuncExpr("mlx.NewScalar"),
						Args: []CallArg{{Value: bin.Right}},
					}
				}

				return &BinaryExpr{
					Op:   "=",
					Left: bin.Left,
					Right: &CallExpr{
						Fun: ParseFuncExpr(scalarOps[baseOp]),
						Args: []CallArg{
							{Value: bin.Left},
							{Value: rightArg},
						},
					},
				}
			}

			// a += b -> a = mlx.Add(a, b)
			return &BinaryExpr{
				Op:   "=",
				Left: bin.Left,
				Right: &CallExpr{
					Fun: ParseFuncExpr(ops[baseOp]),
					Args: []CallArg{
						{Value: bin.Left},
						{Value: bin.Right},
					},
				},
			}
		},
	}
}

// BinaryOperatorRule transforms Swift binary operators to MLX function calls
// Only transforms when operands look like MLX arrays (not both scalar literals)
func BinaryOperatorRule() Rule {
	// Map of operators to MLX functions (array op array)
	opMap := map[string]string{
		"+":  "mlx.Add",
		"-":  "mlx.Subtract",
		"*":  "mlx.Multiply",
		"/":  "mlx.Divide",
		"%":  "mlx.Remainder",
		"**": "mlx.Power",
	}

	// Map of operators to scalar functions (array op scalar)
	scalarOpMap := map[string]string{
		"+": "mlx.AddScalar",
		"-": "mlx.SubtractScalar",
		"*": "mlx.MultiplyScalar",
		"/": "mlx.DivideScalar",
	}

	// Check if expression is an MLX array using type inference
	var isArrayType func(e Expr) bool
	isArrayType = func(e Expr) bool {
		tc := GetCurrentTypeContext()
		if tc != nil {
			t := tc.InferType(e)
			if t == TypeArray {
				return true
			}
			// If type is known to be scalar, it's not an array
			if t == TypeScalar {
				return false
			}
			// For TypeUnknown, fall through to heuristics below
		}
		// Fallback heuristics: assume call expressions and method results are arrays
		switch v := e.(type) {
		case *CallExpr:
			// Type casts like float32(x) or Float(x) are NOT arrays
			if id, ok := v.Fun.(*Identifier); ok {
				scalarTypes := map[string]bool{
					// Go types
					"float32": true, "float64": true,
					"int": true, "int32": true, "int64": true,
					"uint8": true, "uint32": true, "uint64": true,
					// Swift types (before transformation)
					"Float": true, "Double": true,
					"Int": true, "Int32": true, "Int64": true,
					"UInt8": true, "UInt32": true,
				}
				if scalarTypes[id.Name] {
					return false
				}
			}
			// Method calls like a.Dim() return scalars, not arrays
			if sel, ok := v.Fun.(*SelectorExpr); ok {
				scalarMethods := map[string]bool{
					"Dim":          true, // returns int
					"Ndim":         true, // returns int
					"Size":         true, // returns int
					"Count":        true, // returns int
					"Itemsize":     true, // returns int
					"itemSize":     true, // Swift version
					"Nbytes":       true, // returns int
					"nbytes":       true, // Swift version
					"PhysicalSize": true, // returns int
					"physicalSize": true, // Swift version
					"Strides":      true, // returns []int, not array
				}
				if scalarMethods[sel.Sel.Name] {
					return false
				}
			}
			return true
		case *SelectorExpr:
			return true
		case *IndexExpr:
			return true
		case *ParenExpr:
			// Recursively check the inner expression
			return isArrayType(v.X)
		case *BinaryExpr:
			// If either operand is an array, the result is probably an array
			return isArrayType(v.Left) || isArrayType(v.Right)
		case *Identifier:
			// Conservative: only return true if we KNOW it's an array from TypeContext
			// Unknown variables should NOT be assumed to be arrays
			if tc != nil {
				t := tc.GetVar(v.Name)
				return t == TypeArray
			}
			// Without TypeContext, we can't know - return false to be safe
			return false
		default:
			return false
		}
	}

	// Check if expression is definitely a scalar
	isScalarType := func(e Expr) bool {
		tc := GetCurrentTypeContext()
		if tc != nil {
			t := tc.InferType(e)
			if t == TypeScalar {
				return true
			}
			// For TypeUnknown, fall through to heuristics
			if t != TypeUnknown {
				return false
			}
		}
		// Fallback: literals are definitely scalars
		if lit, ok := e.(*BasicLit); ok {
			return lit.Kind == "INT" || lit.Kind == "FLOAT"
		}

		// Check for method calls that return scalars
		if call, ok := e.(*CallExpr); ok {
			// Type casts like float32(0.5) or Float(0.5) are scalars
			if id, ok := call.Fun.(*Identifier); ok {
				scalarTypes := map[string]bool{
					// Go types
					"float32": true, "float64": true,
					"int": true, "int32": true, "int64": true,
					"uint8": true, "uint32": true, "uint64": true,
					// Swift types (before transformation)
					"Float": true, "Double": true,
					"Int": true, "Int32": true, "Int64": true,
					"UInt8": true, "UInt32": true,
				}
				if scalarTypes[id.Name] {
					return true
				}
			}
			// Method calls like a.Itemsize() return scalars
			if sel, ok := call.Fun.(*SelectorExpr); ok {
				scalarMethods := map[string]bool{
					"Dim": true, "Ndim": true,
					"Size": true, "Count": true,
					"Itemsize": true, "itemSize": true,
					"Nbytes": true, "nbytes": true,
					"PhysicalSize": true, "physicalSize": true,
				}
				if scalarMethods[sel.Sel.Name] {
					return true
				}
			}
		}

		// Check for property access that returns scalars (before transformation)
		if sel, ok := e.(*SelectorExpr); ok {
			scalarProps := map[string]bool{
				"itemSize": true, "nbytes": true, "physicalSize": true,
				"ndim": true, "size": true, "count": true,
				// Optimizer fields - treated as scalars for binary ops
				"learningRate": true, "momentum": true, "weightDecay": true,
				"dampening": true, "alpha": true, "eps": true,
				"beta1": true, "beta2": true, "rho": true,
			}
			if scalarProps[sel.Sel.Name] {
				return true
			}
			// Check for common scalar field names (int fields like SaveEvery, iteration, etc.)
			// These are heuristics for struct field access
			fieldName := sel.Sel.Name
			// Check if field name suggests it's a count/size/iteration
			if strings.Contains(strings.ToLower(fieldName), "count") ||
				strings.Contains(strings.ToLower(fieldName), "size") ||
				strings.Contains(strings.ToLower(fieldName), "every") ||
				strings.Contains(strings.ToLower(fieldName), "iteration") ||
				strings.Contains(strings.ToLower(fieldName), "step") {
				return true
			}
		}

		// Check for identifiers with names suggesting scalar values
		if id, ok := e.(*Identifier); ok {
			name := strings.ToLower(id.Name)
			// Common scalar variable names
			scalarNames := []string{"iteration", "step", "count", "size", "index", "idx", "epoch", "batch"}
			for _, scalarName := range scalarNames {
				if strings.Contains(name, scalarName) {
					return true
				}
			}
		}

		return false
	}

	// Check if identifier looks like a loop counter (single letter like i, j, k)
	isLoopCounter := func(e Expr) bool {
		if id, ok := e.(*Identifier); ok {
			name := id.Name
			// Common loop counter names - NOT x, y, a, b which could be arrays
			return name == "i" || name == "j" || name == "k" || name == "idx" || name == "count"
		}
		return false
	}

	return Rule{
		Name: "Binary Operators",
		Match: func(n Node) bool {
			bin, ok := n.(*BinaryExpr)
			if !ok || opMap[bin.Op] == "" {
				return false
			}

			leftIsArray := isArrayType(bin.Left)
			rightIsArray := isArrayType(bin.Right)
			leftIsScalar := isScalarType(bin.Left)
			rightIsScalar := isScalarType(bin.Right)

			// If both are scalar literals or scalar variables, don't transform
			if leftIsScalar && rightIsScalar {
				return false
			}

			// Skip loop counter arithmetic
			if (isLoopCounter(bin.Left) && rightIsScalar) || (isLoopCounter(bin.Right) && leftIsScalar) {
				return false
			}

			// Transform if at least one side is definitely an array
			return leftIsArray || rightIsArray
		},
		Apply: func(n Node) Node {
			bin := n.(*BinaryExpr)
			leftIsScalar := isScalarType(bin.Left)
			rightIsScalar := isScalarType(bin.Right)

			// Setup maps dynamically based on UseSafeOps flag
			ops := opMap
			scalarOps := scalarOpMap
			if UseSafeOps {
				ops = map[string]string{
					"+":  "mlx.Add",
					"-":  "mlx.Subtract",
					"*":  "mlx.Multiply",
					"/":  "mlx.Divide",
					"%":  "mlx.Remainder",
					"**": "mlx.Power",
				}
				// For safe ops, we use array equivalents and wrapper logic below
				scalarOps = ops
			}

			// Helper to wrap scalar in NewScalar()
			wrapScalar := func(e Expr) Expr {
				return &CallExpr{
					Fun:  ParseFuncExpr("mlx.NewScalar"),
					Args: []CallArg{{Value: e}},
				}
			}

			// Helper to wrap expression in TryExpr if SafeOps is enabled
			wrapSafe := func(e Expr) Expr {
				if UseSafeOps {
					return &TryExpr{X: e}
				}
				return e
			}

			// Use scalar functions when operand is a scalar (literal or variable)
			if rightIsScalar && !leftIsScalar {
				if funcName, ok := scalarOps[bin.Op]; ok {
					// In SafeOps mode, scalarOpMap maps to Add/etc, so we MUST wrap scalar
					argRight := bin.Right
					if UseSafeOps {
						argRight = wrapScalar(bin.Right)
					}

					// Transform: a + 1 -> mlx.AddScalar(a, 1) or mlx.Add(a, mlx.NewScalar(1))
					return wrapSafe(&CallExpr{
						Fun: ParseFuncExpr(funcName),
						Args: []CallArg{
							{Value: bin.Left},
							{Value: argRight},
						},
					})
				}
				// For ops without scalar variant (like **), wrap in NewScalar
				if funcName, ok := ops[bin.Op]; ok {
					// Transform: a ** b -> mlx.Power(a, mlx.NewScalar(b))
					return wrapSafe(&CallExpr{
						Fun: ParseFuncExpr(funcName),
						Args: []CallArg{
							{Value: bin.Left},
							{Value: wrapScalar(bin.Right)},
						},
					})
				}
			} else if leftIsScalar && !rightIsScalar {
				// Scalar on left: wrap it
				if funcName, ok := ops[bin.Op]; ok {
					// Transform: 0.5 - b -> mlx.Subtract(mlx.NewScalar(0.5), b)
					return wrapSafe(&CallExpr{
						Fun: ParseFuncExpr(funcName),
						Args: []CallArg{
							{Value: wrapScalar(bin.Left)},
							{Value: bin.Right},
						},
					})
				}
			} else {
				// Both are arrays (or unknown - assume arrays)
				if funcName, ok := ops[bin.Op]; ok {
					// Transform: a + b -> mlx.Add(a, b)
					return wrapSafe(&CallExpr{
						Fun: ParseFuncExpr(funcName),
						Args: []CallArg{
							{Value: bin.Left},
							{Value: bin.Right},
						},
					})
				}
			}
			return n
		},
	}
}

// ComparisonOperatorRule transforms Swift comparison operators to MLX function calls
// Uses type inference to wrap scalar values in mlx.NewScalar()
func ComparisonOperatorRule() Rule {
	// Map of operators to MLX functions
	opMap := map[string]string{
		".<":  "mlx.Less",
		".<=": "mlx.LessEqual",
		".>":  "mlx.Greater",
		".>=": "mlx.GreaterEqual",
		".==": "mlx.Equal",
		".!=": "mlx.NotEqual",
	}

	// Check if expression is definitely a scalar using type inference
	isScalarType := func(e Expr) bool {
		tc := GetCurrentTypeContext()
		if tc != nil {
			t := tc.InferType(e)
			return t == TypeScalar
		}
		// Fallback: only literals are definitely scalars
		if lit, ok := e.(*BasicLit); ok {
			return lit.Kind == "INT" || lit.Kind == "FLOAT"
		}
		return false
	}

	// Wrap a scalar expression in mlx.NewScalar()
	wrapScalar := func(e Expr) Expr {
		return &CallExpr{
			Fun:  ParseFuncExpr("mlx.NewScalar"),
			Args: []CallArg{{Value: e}},
		}
	}

	return Rule{
		Name: "Comparison Operators",
		Match: func(n Node) bool {
			bin, ok := n.(*BinaryExpr)
			return ok && opMap[bin.Op] != ""
		},
		Apply: func(n Node) Node {
			bin := n.(*BinaryExpr)
			if funcName, ok := opMap[bin.Op]; ok {
				left := bin.Left
				right := bin.Right

				// Wrap scalar operands in mlx.NewScalar()
				if isScalarType(left) {
					left = wrapScalar(left)
				}
				if isScalarType(right) {
					right = wrapScalar(right)
				}

				// Transform: a .< b -> mlx.Less(a, b)
				return &CallExpr{
					Fun: ParseFuncExpr(funcName),
					Args: []CallArg{
						{Value: left},
						{Value: right},
					},
				}
			}
			return n
		},
	}
}
