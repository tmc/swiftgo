package ast

// GlobalFunctionRule transforms global function calls to mlx.Must* functions
func GlobalFunctionRule() Rule {
	globalFuncMap := map[string]string{
		"square":    "mlx.Square",
		"sqrt":      "mlx.Sqrt",
		"mean":      "mlx.Mean",
		"maximum":   "mlx.Maximum",
		"minimum":   "mlx.Minimum",
		"pow":       "mlx.Power",
		"rsqrt":     "mlx.Rsqrt",
		"matmul":    "mlx.Matmul",
		"sign":      "mlx.Sign",
		"abs":       "mlx.Abs",
		"exp":       "mlx.Exp",
		"log":       "mlx.Log",
		"log1p":     "mlx.Log1p",
		"log2":      "mlx.Log2",
		"log10":     "mlx.Log10",
		"sin":       "mlx.Sin",
		"cos":       "mlx.Cos",
		"tan":       "mlx.Tan",
		"acos":      "mlx.Arccos",
		"asin":      "mlx.Arcsin",
		"atan":      "mlx.Arctan",
		"acosh":     "mlx.Arccosh",
		"asinh":     "mlx.Arcsinh",
		"atanh":     "mlx.Arctanh",
		"ceil":      "mlx.Ceil",
		"floor":     "mlx.Floor",
		"cosh":      "mlx.Cosh",
		"sinh":      "mlx.Sinh",
		"tanh":      "mlx.Tanh",
		"erf":       "mlx.Erf",
		"erfinv":    "mlx.Erfinv",
		"sigmoid":   "mlx.Sigmoid",
		"transpose": "mlx.Transpose",
		"flatten":   "mlx.Flatten",
	}

	return Rule{
		Name: "Global Function Calls",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			id, ok := call.Fun.(*Identifier)
			if !ok {
				return false
			}
			_, found := globalFuncMap[id.Name]
			return found
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			id := call.Fun.(*Identifier)
			goFuncName := globalFuncMap[id.Name]

			// Add keepdims=false for mean if single arg
			if id.Name == "mean" && len(call.Args) == 1 {
				call.Args = append(call.Args, CallArg{Value: &Identifier{Name: "false"}})
			}

			return &CallExpr{
				Fun:  ParseFuncExpr(goFuncName),
				Args: call.Args,
			}
		},
	}
}

// ModuleItemsPropertiesRule handles .count and .isEmpty for ModuleItems/Children
func ModuleItemsPropertiesRule() Rule {
	return Rule{
		Name: "ModuleItems properties",
		Match: func(n Node) bool {
			sel, ok := n.(*SelectorExpr)
			if !ok {
				return false
			}
			if sel.Sel.Name != "count" && sel.Sel.Name != "isEmpty" {
				return false
			}

			// Check if X is a call to Children/Items/Modules or variable of that type
			// This is a heuristic.
			if call, ok := sel.X.(*CallExpr); ok {
				// Check function name
				if id, ok := call.Fun.(*Identifier); ok {
					return id.Name == "Children" || id.Name == "Items" || id.Name == "Modules" || id.Name == "nn.Children"
				}
				if sel, ok := call.Fun.(*SelectorExpr); ok {
					return sel.Sel.Name == "Children" || sel.Sel.Name == "Items"
				}
			}
			return false
		},
		Apply: func(n Node) Node {
			sel := n.(*SelectorExpr)
			if sel.Sel.Name == "count" {
				return &CallExpr{Fun: &Identifier{Name: "len"}, Args: []CallArg{{Value: sel.X}}}
			}
			if sel.Sel.Name == "isEmpty" {
				return &BinaryExpr{
					Left:  &CallExpr{Fun: &Identifier{Name: "len"}, Args: []CallArg{{Value: sel.X}}},
					Op:    "==",
					Right: &BasicLit{Kind: "INT", Value: "0"},
				}
			}
			return n
		},
	}
}
