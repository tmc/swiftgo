package ast

// NNModulePropertyAccessRule handles property access for nn.ModuleItem and nn.ModuleItems.
func NNModulePropertyAccessRule() Rule {
	return Rule{
		Name: "NN Module Property Access",
		Match: func(n Node) bool {
			sel, ok := n.(*SelectorExpr)
			if !ok {
				return false
			}
			// Check if the receiver (X) is likely a ModuleItem or ModuleItems
			return isModuleItemType(sel.X) || isModuleItemsType(sel.X)
		},
		Apply: func(n Node) Node {
			sel := n.(*SelectorExpr)
			origName := sel.Sel.Name
			receiver := sel.X

			// Handle ModuleItems properties: count, isEmpty
			if isModuleItemsType(receiver) {
				if origName == "count" {
					return &CallExpr{Fun: ParseFuncExpr("len"), Args: []CallArg{{Value: receiver}}}
				}
				if origName == "isEmpty" {
					return &BinaryExpr{
						Left:  &CallExpr{Fun: ParseFuncExpr("len"), Args: []CallArg{{Value: receiver}}},
						Op:    "==",
						Right: &BasicLit{Kind: "INT", Value: "0"},
					}
				}
			}

			// Handle ModuleItem properties: unwrap
			if isModuleItemType(receiver) {
				if origName == "unwrap" {
					return &CallExpr{
						Fun:  &SelectorExpr{X: receiver, Sel: &Identifier{Name: "UnwrapModule"}},
						Args: nil,
					}
				}
			}

			return n // No match or no specific transformation needed
		},
	}
}

// isModuleItemType checks if an expression is likely of type nn.ModuleItem.
func isModuleItemType(expr Expr) bool {
	// If it's a field access on ModuleItems (e.g., items["key"]), it's a ModuleItem
	if idx, ok := expr.(*IndexExpr); ok {
		// If the receiver of the index expression is ModuleItems, then the result is ModuleItem
		return isModuleItemsType(idx.X)
	}
	return false
}

// isModuleItemsType checks if an expression is likely of type nn.ModuleItems.
func isModuleItemsType(expr Expr) bool {
	// Heuristic: If the expression is a CallExpr to nn.Children or nn.Items, it's ModuleItems.
	if call, ok := expr.(*CallExpr); ok {
		funcName := getFuncName(call.Fun)
		return funcName == "nn.Children" || funcName == "nn.Items" ||
               funcName == "Children" || funcName == "Items"
	}
	return false
}

// UpsampleModeImplicitMemberRule transforms Swift Upsample.Mode implicit members.
// Swift: .nearest -> Go: nn.Upsample_Nearest
// Swift: .linear() -> Go: nn.Upsample_Linear
func UpsampleModeImplicitMemberRule() Rule {
	modeMap := map[string]string{
		"nearest": "Upsample_Nearest",
		"Nearest": "Upsample_Nearest",
		"linear":  "Upsample_Linear",
		"Linear":  "Upsample_Linear",
	}
	return Rule{
		Name: "Upsample Mode Implicit Member",
		Match: func(n Node) bool {
			// Match implicit member like .nearest
			if sel, ok := n.(*SelectorExpr); ok && sel.X == nil {
				_, hasMapping := modeMap[sel.Sel.Name]
				return hasMapping
			}
			// Match call to implicit member like .linear()
			if call, ok := n.(*CallExpr); ok {
				if sel, ok := call.Fun.(*SelectorExpr); ok && sel.X == nil {
					_, hasMapping := modeMap[sel.Sel.Name]
					return hasMapping
				}
			}
			return false
		},
		Apply: func(n Node) Node {
			var name string
			// Handle both .nearest and .linear()
			if sel, ok := n.(*SelectorExpr); ok {
				name = sel.Sel.Name
			} else if call, ok := n.(*CallExpr); ok {
				if sel, ok := call.Fun.(*SelectorExpr); ok {
					name = sel.Sel.Name
				}
			}
			goConst := modeMap[name]
			return &SelectorExpr{
				X:   &Identifier{Name: "nn"},
				Sel: &Identifier{Name: goConst},
			}
		},
	}
}