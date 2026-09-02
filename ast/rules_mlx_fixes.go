package ast

import (
	"strings"
)

// DTypeIdentifierRule transforms bare DType identifiers to mlx.Dtype constants.
// e.g. Int64 -> mlx.Int64 when used as a value.
func DTypeIdentifierRule() Rule {
	// Identifiers to map (Type names / Enum cases in Caps)
	// Do NOT include lowercase Go primitives here (float64, int, bool)
	identMap := map[string]string{
		"Int64":   "mlx.Int64",
		"Int32":   "mlx.Int32",
		"Float32": "mlx.Float32",
		"Float64": "mlx.Float64",
		"Bool":    "mlx.Bool",
	}

	// Selector properties to map (DType.int64, .int64)
	// These match implicit selector names (lowercase)
	propMap := map[string]string{
		"int64":   "mlx.Int64",
		"Int64":   "mlx.Int64",
		"int32":   "mlx.Int32",
		"Int32":   "mlx.Int32",
		"float32": "mlx.Float32",
		"Float32": "mlx.Float32",
		"float64": "mlx.Float64",
		"Float64": "mlx.Float64",
		"bool":    "mlx.Bool",
		"Bool":    "mlx.Bool",
	}

	return Rule{
		Name: "DType Identifier Fix",
		Match: func(n Node) bool {
			// Match Identifiers
			if id, ok := n.(*Identifier); ok {
				if _, found := identMap[id.Name]; found {
					return true
				}
			}
			// Match Selectors ending in known types (e.g. DType.Int64 or .int64)
			if sel, ok := n.(*SelectorExpr); ok {
				if _, found := propMap[sel.Sel.Name]; found {
					// Check if X is DType/Dtype/mlx OR nil (implicit member ref .int64)
					if sel.X == nil {
						return true
					}
					if id, ok := sel.X.(*Identifier); ok {
						if id.Name == "DType" || id.Name == "Dtype" || id.Name == "mlx" {
							// Don't replace if it's already mxl.Int32 in correct case
							if id.Name == "mlx" && strings.HasPrefix(sel.Sel.Name, "Int") {
								return false
							}
							return true
						}
					}
				}
			}
			return false
		},
		Apply: func(n Node) Node {
			if id, ok := n.(*Identifier); ok {
				if replacement, ok := identMap[id.Name]; ok {
					return &Identifier{Name: replacement}
				}
			}
			if sel, ok := n.(*SelectorExpr); ok {
				if replacement, ok := propMap[sel.Sel.Name]; ok {
					// Replace DOrder.Int64 or .int64 with mlx.Int64
					return &Identifier{Name: replacement}
				}
			}
			return n
		},
	}
}

// CheckCastRule transforms arguments of check() to []any.
// check(val, shape, sum) -> check(val, shape, sum) [No Change]
// check(indexes, sum) -> check([]any{...}, sum) [Write Tests]
// Only applies to 2-argument check() calls (Write tests), skipping 3-argument calls (Read tests)
func CheckCastRule() Rule {
	return Rule{
		Name: "check() argument caster",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			if id, ok := call.Fun.(*Identifier); ok && id.Name == "check" {
				return len(call.Args) == 2 // Only match check(indexes, sum)
			}
			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)

			// Transform args that are ArrayLit or TypedArrayLit to []any
			newArgs := make([]CallArg, len(call.Args))
			copy(newArgs, call.Args)

			for i, arg := range call.Args {
				val := arg.Value
				// Handle TypedArrayLit (already typed, e.g. []int)
				if lit, ok := val.(*TypedArrayLit); ok {
					newArgs[i].Value = &TypedArrayLit{
						Type:     "any",
						Elements: lit.Elements,
					}
				} else if lit, ok := val.(*ArrayLit); ok {
					// Handle ArrayLit (untyped literal) -> Force to []any via TypedArrayLit
					newArgs[i].Value = &TypedArrayLit{
						Type:     "any",
						Elements: lit.Elements,
					}
				}
			}

			return &CallExpr{
				Fun:  call.Fun,
				Args: newArgs,
			}
		},
	}
}

// MLXArrayIndexImplicitRule transforms implicit MLXArrayIndex members (.ellipsis, .newAxis) to mlx constants.
// .ellipsis -> mlx.Ellipsis
// .newAxis -> mlx.NewAxis
func MLXArrayIndexImplicitRule() Rule {
	return Rule{
		Name: "MLXArrayIndex Implicit Member",
		Match: func(n Node) bool {
			sel, ok := n.(*SelectorExpr)
			if !ok || sel.X != nil {
				return false
			}
			// Match .ellipsis, .Ellipsis, .newAxis, .NewAxis
			name := sel.Sel.Name
			return name == "ellipsis" || name == "Ellipsis" || name == "newAxis" || name == "NewAxis"
		},
		Apply: func(n Node) Node {
			sel := n.(*SelectorExpr)
			name := sel.Sel.Name

			var replacement string
			switch name {
			case "ellipsis", "Ellipsis":
				replacement = "mlx.Ellipsis"
			case "newAxis", "NewAxis":
				replacement = "mlx.NewAxis"
			}

			if replacement != "" {
				return &Identifier{Name: replacement}
			}
			return n
		},
	}
}

// Clean version of MapMLXArrayIndexOperationRule
func MapMLXArrayIndexOperationRuleClean() Rule {
	return Rule{
		Name: "Map MLXArrayIndexOperation Removal",
		Match: func(n Node) bool {
			// Match CallExpr: x.map(...)
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}

			// Check for .map() or .Map()
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok {
				return false
			}
			if sel.Sel.Name != "map" && sel.Sel.Name != "Map" {
				return false
			}

			// Check args has closure
			if len(call.Args) != 1 {
				return false
			}

			// Check closure body
			var body *BlockStmt
			if closure, ok := call.Args[0].Value.(*ClosureExpr); ok {
				body = closure.Body
			} else {
				return false
			}

			if body == nil || len(body.List) != 1 {
				return false
			}

			// Check if body is: return $0.mlxArrayIndexOperation
			// or implicit return expression
			var retExpr Expr
			if ret, ok := body.List[0].(*ReturnStmt); ok && len(ret.Results) == 1 {
				retExpr = ret.Results[0]
			} else if expr, ok := body.List[0].(*ExprStmt); ok {
				retExpr = expr.X
			}

			if retExpr == nil {
				return false
			}

			// Check expression: $0.mlxArrayIndexOperation
			selExpr, ok := retExpr.(*SelectorExpr)
			if !ok {
				return false
			}
			// Check LHS matches $0
			if id, ok := selExpr.X.(*Identifier); !ok {
				return false
			} else if id.Name != "$0" {
				return false
			}

			// Check RHS is mlxArrayIndexOperation
			return selExpr.Sel.Name == "mlxArrayIndexOperation" || selExpr.Sel.Name == "MlxArrayIndexOperation"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)
			// Return receiver: indexes
			return sel.X
		},
	}
}

// MLXArrayStrideAxisRule transforms multi-labeled subscripts to method calls.
// a[stride: S, axis: A] -> a.MustStrideAxis(S, A)
// a[from: F, stride: S, axis: A] -> a.MustStrideAxisFrom(F, S, A)
func MLXArrayStrideAxisRule() Rule {
	return Rule{
		Name: "MLXArray Stride/Axis Subscription",
		Match: func(n Node) bool {
			// Match MultiLabeledIndexExpr
			mli, ok := n.(*MultiLabeledIndexExpr)
			if !ok {
				return false
			}

			// Check for "stride" and "axis" labels
			hasStride := false
			hasAxis := false
			for _, arg := range mli.Args {
				if arg.Label == "stride" {
					hasStride = true
				} else if arg.Label == "axis" {
					hasAxis = true
				}
			}

			return hasStride && hasAxis
		},
		Apply: func(n Node) Node {
			mli := n.(*MultiLabeledIndexExpr)

			var strideArg, axisArg, fromArg Expr
			hasFrom := false

			for _, arg := range mli.Args {
				switch arg.Label {
				case "stride":
					strideArg = arg.Value
				case "axis":
					axisArg = arg.Value
				case "from":
					fromArg = arg.Value
					hasFrom = true
				}
			}

			// Construct call
			// Function name
			funcName := "MustStrideAxis"
			callArgs := []CallArg{
				{Value: strideArg},
				{Value: axisArg},
			}

			if hasFrom {
				funcName = "MustStrideAxisFrom"
				// MustStrideAxisFrom(from, stride, axis)
				callArgs = []CallArg{
					{Value: fromArg},
					{Value: strideArg},
					{Value: axisArg},
				}
			}

			return &CallExpr{
				Fun: &SelectorExpr{
					X:   mli.X,
					Sel: &Identifier{Name: funcName},
				},
				Args: callArgs,
			}
		},
	}
}

// IOHelperRule rewrites IO helper calls to match the Go test helpers.
// loadArrays(data: data) -> loadArraysData(data)
// loadArraysAndMetadata(data: data) -> loadArraysAndMetadataData(data)
func IOHelperRule() Rule {
	return Rule{
		Name: "IO Helper Rewrite",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			id, ok := call.Fun.(*Identifier)
			if !ok {
				return false
			}
			return id.Name == "loadArrays" || id.Name == "loadArraysAndMetadata"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			id := call.Fun.(*Identifier)

			// Rewrite function names
			if id.Name == "loadArrays" {
				// Check if args identify distinct overload
				// Swift: loadArrays(data: data) -> Go: loadArraysData(data)
				// Swift: loadArrays(url: path) -> Go: loadArrays(path) (no change)
				if len(call.Args) == 1 && call.Args[0].Label == "data" {
					return &CallExpr{
						Fun: &Identifier{Name: "loadArraysData"},
						Args: []CallArg{
							{Value: call.Args[0].Value}, // Strip label
						},
					}
				}
			} else if id.Name == "loadArraysAndMetadata" {
				if len(call.Args) == 1 && call.Args[0].Label == "data" {
					return &CallExpr{
						Fun: &Identifier{Name: "loadArraysAndMetadataData"},
						Args: []CallArg{
							{Value: call.Args[0].Value}, // Strip label
						},
					}
				}
			}

			return n
		},
	}
}
