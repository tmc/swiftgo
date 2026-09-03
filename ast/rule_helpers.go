package ast

import "strings"

// --- Match Helpers ---

// MatchCall returns a matcher for function calls.
// funcName can be "ident" or "pkg.func".
// argCount can be -1 to ignore argument count.
func MatchCall(funcName string, argCount int) RuleMatch {
	return func(n Node) bool {
		call, ok := n.(*CallExpr)
		if !ok {
			return false
		}
		if argCount >= 0 && len(call.Args) != argCount {
			return false
		}
		return matchesFuncName(call.Fun, funcName)
	}
}

// ArgIsArrayLit checks if the argument at index is an ArrayLit.
func ArgIsArrayLit(index int) RuleMatch {
	return func(n Node) bool {
		call, ok := n.(*CallExpr)
		if !ok || index >= len(call.Args) {
			return false
		}
		_, ok = call.Args[index].Value.(*ArrayLit)
		return ok
	}
}

func matchesFuncName(expr Expr, name string) bool {
	// Handle Identifier "zeros"
	if id, ok := expr.(*Identifier); ok {
		return id.Name == name
	}
	// Handle Selector "MLXRandom.seed"
	if sel, ok := expr.(*SelectorExpr); ok {
		parts := strings.Split(name, ".")
		if len(parts) == 2 {
			// Check X is parts[0], Sel is parts[1]
			if id, ok := sel.X.(*Identifier); ok && id.Name == parts[0] {
				return sel.Sel.Name == parts[1]
			}
		}
	}
	return false
}

// RewriteCall creates a rule that matches a function call and rewrites it.
func RewriteCall(name string, rewriter func(*CallExpr) Node) Rule {
	return Rule{
		Name:  name,
		Match: MatchCall(name, -1),
		Apply: func(n Node) Node {
			return rewriter(n.(*CallExpr))
		},
	}
}

// --- Construction Helpers ---

// Ident creates an Identifier.
func Ident(name string) *Identifier {
	return &Identifier{Name: name}
}

// Selector creates a SelectorExpr.
func Selector(base string, sel string) *SelectorExpr {
	return &SelectorExpr{
		X:   Ident(base),
		Sel: Ident(sel),
	}
}

// ParseFuncExpr creates an Expr from a string like "fmt.Println" or "print".
func ParseFuncExpr(name string) Expr {
	if strings.Contains(name, ".") {
		parts := strings.Split(name, ".")
		if len(parts) == 2 {
			return Selector(parts[0], parts[1])
		}
	}
	return Ident(name)
}

// Call creates a CallExpr.
func Call(funcName string, args ...Expr) *CallExpr {
	callArgs := make([]CallArg, len(args))
	for i, arg := range args {
		callArgs[i] = CallArg{Value: arg}
	}
	return &CallExpr{
		Fun:  ParseFuncExpr(funcName),
		Args: callArgs,
	}
}

// Assign creates a binary assignment expression.
func Assign(lhs string, rhs Expr) *BinaryExpr {
	return &BinaryExpr{
		Left:  Ident(lhs),
		Op:    "=",
		Right: rhs,
	}
}
