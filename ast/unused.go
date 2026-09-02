package ast

import "strings"

// isNNModuleType checks if a type string represents an nn.Module type
func isNNModuleType(typ string) bool {
	nnModuleTypes := map[string]bool{
		"*nn.Linear":          true,
		"*nn.QuantizedLinear": true,
		"*nn.Embedding":       true,
		"*nn.Conv1d":          true,
		"*nn.Conv2d":          true,
		"*nn.LayerNorm":       true,
		"*nn.RMSNorm":         true,
		"*nn.BatchNorm":       true,
		"*nn.GroupNorm":       true,
		"*nn.Dropout":         true,
		"*nn.Sigmoid":         true,
		"*nn.ReLU":            true,
		"*nn.GELU":            true,
		"*nn.SiLU":            true,
		"*nn.Tanh":            true,
		"*nn.Softmax":         true,
	}
	return nnModuleTypes[typ]
}

func isFloatLit(e Expr) bool {
	if lit, ok := e.(*BasicLit); ok {
		return strings.Contains(lit.Value, ".") || strings.Contains(lit.Value, "e")
	}
	return false
}

// RegisterRule adds a rule to the default registry.
func RegisterRule(rule Rule) {
	DefaultRules = append(DefaultRules, rule)
}

// And combines multiple matchers.
func And(matches ...RuleMatch) RuleMatch {
	return func(n Node) bool {
		for _, m := range matches {
			if !m(n) {
				return false
			}
		}
		return true
	}
}

// StreamOrDeviceDefaultRule transforms StreamOrDevice.default to mlx.DefaultStream()
func StreamOrDeviceDefaultRule() Rule {
	return Rule{
		Name: "StreamOrDevice.default",
		Match: func(n Node) bool {
			sel, ok := n.(*SelectorExpr)
			if !ok {
				return false
			}
			if sel.Sel.Name != "default" && sel.Sel.Name != "Default" {
				return false
			}
			if base, ok := sel.X.(*Identifier); ok {
				return base.Name == "StreamOrDevice"
			}
			return false
		},
		Apply: func(n Node) Node {
			return &CallExpr{
				Fun:  ParseFuncExpr("mlx.DefaultStream"),
				Args: nil,
			}
		},
	}
}

// StringContainsRule transforms x.contains("y") to strings.Contains(x, "y")
// Also handles x.description.contains("y") by using x.String()
func StringContainsRule() Rule {
	return Rule{
		Name: "String.contains",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok {
				return false
			}
			return sel.Sel.Name == "contains" || sel.Sel.Name == "Contains"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)

			// Get the string being searched
			searchIn := sel.X

			// If it's x.description.contains, transform to x.String()
			if innerSel, ok := searchIn.(*SelectorExpr); ok {
				if innerSel.Sel.Name == "description" {
					// x.description -> x.String()
					searchIn = &CallExpr{
						Fun: &SelectorExpr{
							X:   innerSel.X,
							Sel: &Identifier{Name: "String"},
						},
						Args: nil,
					}
				}
			}

			// Get the search string
			var searchFor Expr
			if len(call.Args) > 0 {
				searchFor = call.Args[0].Value
			}

			// Build strings.Contains(searchIn, searchFor)
			return &CallExpr{
				Fun: ParseFuncExpr("strings.Contains"),
				Args: []CallArg{
					{Value: searchIn},
					{Value: searchFor},
				},
			}
		},
	}
}

// MultiArrayIndexingRule transforms a.MustIndex(arr1, arr2) to mlx.Gather for element-wise indexing
// Swift's a[i1, i2] does NumPy-style advanced indexing (element-wise), while Go's MustIndex does outer product.
// This rule detects common array index variable names and transforms to Gather.
func MultiArrayIndexingRule() Rule {
	// Common variable names used for array indices
	arrayIndexNames := map[string]bool{
		"i1": true, "i2": true, "i3": true,
		"rows": true, "cols": true,
		"indices": true, "idx": true,
	}

	return Rule{
		Name: "Multi-array indexing (element-wise)",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			// Check for x.MustIndex(arg1, arg2) pattern with exactly 2 args
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok || sel.Sel.Name != "MustIndex" {
				return false
			}
			if len(call.Args) != 2 {
				return false
			}
			// Check if both args are identifiers with array-like names
			for _, arg := range call.Args {
				id, ok := arg.Value.(*Identifier)
				if !ok {
					return false
				}
				if !arrayIndexNames[id.Name] {
					return false
				}
			}
			return true
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)
			arrayExpr := sel.X

			// Get the index variable names
			idx1 := call.Args[0].Value.(*Identifier)
			idx2 := call.Args[1].Value.(*Identifier)

			// Build: mlx.Reshape(mlx.Gather(a, []*mlx.Array{idx1, idx2}, []int{0, 1}, []int{1, 1}), idx1.Shape()...)
			gatherCall := &CallExpr{
				Fun: ParseFuncExpr("mlx.Gather"),
				Args: []CallArg{
					{Value: arrayExpr},
					{Value: &TypedArrayLit{
						Type:     "*mlx.Array",
						Elements: []Expr{idx1, idx2},
					}},
					{Value: &TypedArrayLit{
						Type:     "int",
						Elements: []Expr{&BasicLit{Kind: "INT", Value: "0"}, &BasicLit{Kind: "INT", Value: "1"}},
					}},
					{Value: &TypedArrayLit{
						Type:     "int",
						Elements: []Expr{&BasicLit{Kind: "INT", Value: "1"}, &BasicLit{Kind: "INT", Value: "1"}},
					}},
				},
			}

			reshapeCall := &CallExpr{
				Fun: ParseFuncExpr("mlx.Reshape"),
				Args: []CallArg{
					{Value: gatherCall},
					{Value: &CallExpr{
						Fun: &SelectorExpr{
							X:   idx1,
							Sel: &Identifier{Name: "Shape"},
						},
						Args: nil,
					}, Variadic: true},
				},
			}

			return reshapeCall
		},
	}
}

// ArrayLiteralRule - Handled in gen.go
func ArrayLiteralRule() Rule {
	return Rule{Name: "noop", Match: func(n Node) bool { return false }, Apply: func(n Node) Node { return n }}
}
