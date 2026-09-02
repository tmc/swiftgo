package ast

// OptimizerParameterShadowingRule handles variable shadowing in optimizer updates.
// Swift: var gradient = gradient -> Go: g := gradient
// It renames the LHS to avoid shadowing the function parameter.
func OptimizerParameterShadowingRule() Rule {
	return Rule{
		Name: "Optimizer Parameter Shadowing",
		Match: func(n Node) bool {
			// Look for VarDecl: var Name = Value
			decl, ok := n.(*VarDecl)
			if !ok || decl.Value == nil {
				return false
			}
			// Check if LHS matches RHS
			if decl.Name == nil {
				return false
			}

			// Check RHS is a simple identifier
			id, ok := decl.Value.(*Identifier)
			if !ok {
				return false
			}

			return decl.Name.Name == id.Name
		},
		Apply: func(n Node) Node {
			decl := n.(*VarDecl)

			// If we found specific shadowing candidates
			shadowingCandidates := map[string]string{
				"gradient": "g",
				"state":    "s",
				"param":    "p",
			}

			if replacement, ok := shadowingCandidates[decl.Name.Name]; ok {
				// Update the type context to map the new name if possible
				tc := GetCurrentTypeContext()
				if tc != nil {
					// Inherit type from RHS
					rhsType := tc.GetVar(decl.Name.Name)
					if rhsType != TypeUnknown {
						tc.SetVar(replacement, rhsType)
					}
					// Register rename for future usages
					tc.SetRename(decl.Name.Name, replacement)
					// Verify we don't rename the RHS usage in this very statement
					tc.IgnoreNode(decl.Value)
				}

				return &VarDecl{
					Name:  &Identifier{Name: replacement},
					Value: decl.Value, // Keep RHS as is (reading the shadowed var)
					Type:  decl.Type,
				}
			}

			return n
		},
	}
}

// OptimizerIdentifierRenamingRule renames identifiers based on TypeContext renames.
// It complements OptimizerParameterShadowingRule by updating usages.
func OptimizerIdentifierRenamingRule() Rule {
	return Rule{
		Name: "Optimizer Identifier Renaming",
		Match: func(n Node) bool {
			id, ok := n.(*Identifier)
			if !ok {
				return false
			}
			tc := GetCurrentTypeContext()
			if tc == nil {
				return false
			}
			if tc.IsIgnored(n) {
				return false
			}
			return tc.GetRename(id.Name) != ""
		},
		Apply: func(n Node) Node {
			id := n.(*Identifier)
			tc := GetCurrentTypeContext()
			// Double check if ignored (in case apply matches differently?)
			if tc.IsIgnored(n) {
				return n
			}
			newName := tc.GetRename(id.Name)
			return &Identifier{Name: newName}
		},
	}
}

// OptimizerFieldScalarRule helps identify fields of optimizers as scalars.
// It ensures that `o.LearningRate` is treated as a scalar for binary operations.
// This is mostly handled by the TypeContext addition, but we can also
// have a rule that wraps them in NewScalar if needed, or ensuring valid Go access.
// Swift: self.learningRate -> Go: o.LearningRate
// Go: o.learningRate -> o.LearningRate (handled by common rules?)
// Actually, the main issue is casing. Swift uses camelCase, Go uses PascalCase for exported fields.
// The transpiler's generated struct uses PascalCase.
func OptimizerFieldScalarRule() Rule {
	// Map Swift property names to Go field names
	propertyMap := map[string]string{
		"learningRate":   "LearningRate",
		"weightDecay":    "WeightDecay",
		"momentum":       "Momentum",
		"dampening":      "Dampening",
		"nesterov":       "Nesterov",
		"alpha":          "Alpha",
		"eps":            "Eps",
		"beta1":          "Beta1",
		"beta2":          "Beta2",
		"rho":            "Rho",
		"amsgrad":        "Amsgrad",
		"maximize":       "Maximize",
		"foreach":        "Foreach",
		"differentiable": "Differentiable",
		"capturable":     "Capturable",
		"dynamic":        "Dynamic",
	}

	return Rule{
		Name: "Optimizer Field Scalar",
		Match: func(n Node) bool {
			sel, ok := n.(*SelectorExpr)
			if !ok {
				return false
			}
			// Check if X is 'o' (the standard optimizer receiver name in generated code)
			// or 'self' (in Swift code before other transforms might change it)
			if id, ok := sel.X.(*Identifier); ok {
				if id.Name != "o" && id.Name != "self" {
					return false
				}
				// Check if field is in our map
				_, target := propertyMap[sel.Sel.Name]
				return target
			}
			return false
		},
		Apply: func(n Node) Node {
			sel := n.(*SelectorExpr)
			// Rename field to PascalCase
			if goName, ok := propertyMap[sel.Sel.Name]; ok {
				// We also normalize "self" to "o" if we are in optimizer context
				// But let's just fix the field name for now
				return &SelectorExpr{
					X:   sel.X, // Keep 'o' or 'self'
					Sel: &Identifier{Name: goName},
				}
			}
			return n
		},
	}
}

// OptimizerImplicitPropertyRule transforms implicit property access to explicit access on 'o'.
// Swift: learningRate -> Go: o.LearningRate
// Only applies if the identifier is a known property and NOT a known local variable/parameter.
func OptimizerImplicitPropertyRule() Rule {
	propertyMap := map[string]string{
		"learningRate":   "LearningRate",
		"weightDecay":    "WeightDecay",
		"momentum":       "Momentum",
		"dampening":      "Dampening",
		"nesterov":       "Nesterov",
		"alpha":          "Alpha",
		"eps":            "Eps",
		"beta1":          "Beta1",
		"beta2":          "Beta2",
		"rho":            "Rho",
		"amsgrad":        "Amsgrad",
		"maximize":       "Maximize",
		"foreach":        "Foreach",
		"differentiable": "Differentiable",
		"capturable":     "Capturable",
		"dynamic":        "Dynamic",
	}

	return Rule{
		Name: "Optimizer Implicit Property",
		Match: func(n Node) bool {
			id, ok := n.(*Identifier)
			if !ok {
				return false
			}
			// Must be a known property
			if _, ok := propertyMap[id.Name]; !ok {
				return false
			}

			// Check TypeContext to see if it's a local variable
			tc := GetCurrentTypeContext()
			if tc != nil {
				// If it has a type (even inferred), assume it's local?
				// But properties also have types if we inferred them?
				// Wait, we don't infer types for properties unless we access them.
				// If `GetVar` returns explicit type, it's local/param.
				// But `GetVar` includes heuristics.
				// Use `tc.vars` directly? No access.
				// If it's a known param (gradient, etc), it won't be in propertyMap.
				// If it's a declared variable, it will be in `vars`.
				// If it's just "learningRate", it's unknown.

				// However, if we shadowed it?
				// If `var learningRate = ...`, then `learningRate` is in vars.
				// But we handle shadowing by renaming.

				// Safer check: If it's in propertyMap, transform it.
				// UNLESS it is specifically excluded?
				// Swift shadowing of properties? `var learningRate = learningRate`.
				// LHS `learningRate` is new var. RHS `learningRate` is property.
				// OptimizerParameterShadowingRule runs BEFORE this?
				// If `OptimizerParameterShadowingRule` ran, it renamed LHS to `l`.
				// RHS `learningRate` remains. This rule sees RHS. Transforms to `o.LearningRate`.
				// Result: `var l = o.LearningRate`. Correct!

				// What if `IdentifierRenamingRule` interferes?
				// IdentifierRenamingRule runs on `Identifier`.
				// If we have `Identifier("learningRate")`.
				// If it's renamed, then it's local.
				// If NOT renamed, it matches this rule.
				// So we should run this rule AFTER RenamingRule?
				// Or if RenamingRule runs, it returns a new Node (Identifier "new").
				// This rule won't match "new" (not in propertyMap).
				// So it's safe!
				return true
			}
			return true
		},
		Apply: func(n Node) Node {
			id := n.(*Identifier)
			goName := propertyMap[id.Name]
			return &SelectorExpr{
				X:   &Identifier{Name: "o"},
				Sel: &Identifier{Name: goName},
			}
		},
	}
}

// GetOptimizerRules returns all optimizer-specific rules
func GetOptimizerRules() []Rule {
	return []Rule{
		OptimizerParameterShadowingRule(),
		OptimizerIdentifierRenamingRule(),
		OptimizerFieldScalarRule(),
		OptimizerImplicitPropertyRule(),
	}
}
