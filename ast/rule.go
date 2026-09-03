package ast

import "strings"

// RuleMatch returns true if the rule applies to the node.
type RuleMatch func(Node) bool

// RuleApply applies the rule to the node and returns the new node.
// It can return the original node if no change is needed.
type RuleApply func(Node) Node

type Rule struct {
	Name  string
	Match RuleMatch
	Apply RuleApply
}

// ApplyRules applies a list of rules to a node using a Transformer.
// It applies rules in pre-order traversal.
func ApplyRules(node Node, rules []Rule) Node {
	return ApplyRulesWithTypes(node, rules, nil)
}

// ApplyRulesWithTypes applies rules with type context for smarter transformations.
// If typeCtx is nil, a new one is created.
func ApplyRulesWithTypes(node Node, rules []Rule, typeCtx *TypeContext) Node {
	if typeCtx == nil {
		typeCtx = NewTypeContext()
	}

	// Set the global type context for rules to use
	SetCurrentTypeContext(typeCtx)
	defer SetCurrentTypeContext(nil)

	// Apply rules repeatedly until no changes
	for i := 0; i < 50; i++ {
		changed := false

		transformer := &Transformer{
			Visit: func(n Node) Node {
				// Track function parameters BEFORE children are walked (pre-order)
				// This ensures slice parameters are known when transforming the function body
				if fd, ok := n.(*FuncDecl); ok {
					for _, param := range fd.Params {
						if param.Type == "[]*mlx.Array" {
							typeCtx.SetVar(param.Name, TypeArraySlice)
						} else if param.Type == "*mlx.Array" || param.Type == "MLXArray" {
							typeCtx.SetVar(param.Name, TypeArray)
						}
					}
					// Track closure param count and first param type for local function declarations
					if fd.Name != nil && fd.Name.Name != "" {
						typeCtx.SetClosureParamCount(fd.Name.Name, len(fd.Params))
						if len(fd.Params) > 0 {
							typeCtx.SetClosureFirstParamType(fd.Name.Name, fd.Params[0].Type)
						}
					}
				}
				// Also track TypedFuncLit parameters (anonymous functions with typed params)
				if tfl, ok := n.(*TypedFuncLit); ok {
					for _, param := range tfl.Params {
						if param.Type == "[]*mlx.Array" {
							typeCtx.SetVar(param.Name, TypeArraySlice)
						} else if param.Type == "*mlx.Array" || param.Type == "MLXArray" {
							typeCtx.SetVar(param.Name, TypeArray)
						}
					}
				}
				// Also track ClosureExpr parameters
				if ce, ok := n.(*ClosureExpr); ok {
					for _, param := range ce.Params {
						goType := mapType(param.Type)
						if goType == "[]*mlx.Array" {
							typeCtx.SetVar(param.Name, TypeArraySlice)
						} else if goType == "*mlx.Array" {
							typeCtx.SetVar(param.Name, TypeArray)
						}
					}
				}
				// Apply rules (pre-order: before children are walked)
				for _, r := range rules {
					if r.Match(n) {
						newNode := r.Apply(n)
						if newNode != n {
							n = newNode
							changed = true
						}
					}
				}
				return n
			},
			PostVisit: func(n Node) Node {
				// Track variable declarations AFTER children are transformed (post-order)
				// This ensures we see transformed expressions like kernel.Apply()
				// instead of the original kernel() call syntax
				if vd, ok := n.(*VarDecl); ok {
					typeCtx.ProcessVarDecl(vd)
				}
				// Track tuple variable declarations (e.g., let (value, grad) = vg([x]))
				if tvd, ok := n.(*TupleVarDecl); ok {
					typeCtx.ProcessTupleVarDecl(tvd)
				}
				// Track local function declarations (func f(...) -> []*mlx.Array { ... })
				if fd, ok := n.(*FuncDecl); ok {
					if fd.Name != nil && fd.Name.Name != "" {
						// Check if return type indicates slice-returning function
						if strings.Contains(fd.ReturnType, "[]*mlx.Array") || strings.Contains(fd.ReturnType, "[]*Array") ||
							strings.Contains(fd.ReturnType, "[MLXArray]") {
							typeCtx.SetVar(fd.Name.Name, TypeSliceReturningFunc)
						}
					}
				}
				return n
			},
		}
		node = transformer.Walk(node)
		if !changed {
			break
		}
	}
	return node
}

// currentTypeContext holds the type context for the current transformation
var currentTypeContext *TypeContext

// SetCurrentTypeContext sets the global type context
func SetCurrentTypeContext(tc *TypeContext) {
	currentTypeContext = tc
}

// GetCurrentTypeContext returns the current type context
func GetCurrentTypeContext() *TypeContext {
	return currentTypeContext
}
