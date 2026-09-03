package ast

import (
	"fmt"
)

// FlatteningRule lifts nested calls to error-returning functions into temporary variables.
// This ensures that generated Go code handles errors correctly without nesting multiple-value returns.
//
// Example:
//
//	a = mlx.Add(mlx.Multiply(b, c), d)
//
// Becomes:
//
//	tmp_1 = mlx.Multiply(b, c)
//	a = mlx.Add(tmp_1, d)
//
// The gen.go generator handles the error checking for the extracted VarDecls.
func FlatteningRule() Rule {
	// List of functions known to return (value, error)
	// Kept in sync with gen.go
	errorReturningFuncs := map[string]bool{
		"random.Normal":       true,
		"random.Uniform":      true,
		"random.Randint":      true,
		"mlx.Add":             true,
		"mlx.Subtract":        true,
		"mlx.Multiply":        true,
		"mlx.Divide":          true,
		"mlx.Remainder":       true,
		"mlx.Power":           true,
		"mlx.Equal":           true,
		"mlx.NotEqual":        true,
		"mlx.Less":            true,
		"mlx.LessEqual":       true,
		"mlx.Greater":         true,
		"mlx.GreaterEqual":    true,
		"mlx.Load":            true,
		"mlx.Inner":           true,
		"mlx.Matmul":          true,
		"mlx.Outer":           true,
		"mlx.Transpose":       true,
		"mlx.Reshape":         true,
		"mlx.ArgSort":         true,
		"mlx.Sort":            true,
		"mlx.SimpleBroadcast": true,
		"mlx.BroadcastTo":     true,
	}

	return Rule{
		Name: "Flattening Rule",
		Match: func(n Node) bool {
			_, ok := n.(*BlockStmt)
			return ok
		},
		Apply: func(n Node) Node {
			block := n.(*BlockStmt)
			if !UseSafeOps {
				return block
			}

			var newStmts []Stmt
			anyChanged := false
			tmpCounter := 0

			for _, stmt := range block.List {
				extractor := &callExtractor{
					errorFuncs: errorReturningFuncs,
					counter:    &tmpCounter,
					preStmts:   []Stmt{},
				}

				// Determine if we should process this statement
				// We process DeclStmt (let x = ...) and ExprStmt (assignment or call)
				var newStmt Stmt
				changed := false

				switch s := stmt.(type) {
				case *DeclStmt:
					if vd, ok := s.Decl.(*VarDecl); ok {
						// Process value expression
						// Don't flatten the top-level call itself if it's already being assigned
						// But DO flatten its arguments
						newVal, c := extractor.processExpr(vd.Value, true)
						if c {
							vd.Value = newVal
							changed = true
						}
						newStmt = s
					} else {
						newStmt = s
					}
				case *ExprStmt:
					// Assignments logic: a = b
					// BinaryExpr assign `a = b` is treated as ExprStmt wrapping BinaryExpr
					if bin, ok := s.X.(*BinaryExpr); ok && bin.Op == "=" {
						// Process RHS
						newRight, c := extractor.processExpr(bin.Right, false)
						if c {
							bin.Right = newRight
							changed = true
						}
						newStmt = s
					} else {
						// Function call or other expression
						// If it's a top level call `f()`, we process its args
						newX, c := extractor.processExpr(s.X, true)
						if c {
							s.X = newX
							changed = true
						}
						newStmt = s
					}
				case *ReturnStmt:
					// Process return values
					for i, res := range s.Results {
						newRes, c := extractor.processExpr(res, false)
						if c {
							s.Results[i] = newRes
							changed = true
						}
					}
					newStmt = s
				default:
					newStmt = s
				}

				if changed {
					anyChanged = true
				}

				// Append extracted statements (if any) then the (possibly modified) original statement
				newStmts = append(newStmts, extractor.preStmts...)
				newStmts = append(newStmts, newStmt)
			}

			if anyChanged {
				block.List = newStmts
			}
			return block
		},
	}
}

type callExtractor struct {
	errorFuncs map[string]bool
	counter    *int
	preStmts   []Stmt
}

// processExpr recursively visits expressions and extracts Error Returning Calls (ERC)
// isTopLevel indicates if the current expression is the top-level expression of the statement.
// If it is top-level (e.g. `let x = TopLevelCall(...)`), we do NOT extract TopLevelCall itself,
// because gen.go handles `let x, err = TopLevelCall(...)`.
// But we MUST extract arguments of TopLevelCall if they are ERCs.
func (e *callExtractor) processExpr(expr Expr, isTopLevel bool) (Expr, bool) {
	if expr == nil {
		return nil, false
	}

	switch n := expr.(type) {
	case *CallExpr:
		// First process arguments recursively (they are NEVER top-level)
		argsChanged := false
		for i, arg := range n.Args {
			newVal, c := e.processExpr(arg.Value, false)
			if c {
				n.Args[i].Value = newVal
				argsChanged = true
			}
		}

		// Also process function part (e.g. method call chain)
		// `obj.method()` -> `method` is selector.
		// `getFn()(args)` -> `getFn()` calls.
		newFun, funChanged := e.processExpr(n.Fun, false)
		if funChanged {
			n.Fun = newFun
		}

		// Now check if THIS call needs extraction
		if !isTopLevel {
			// Check if it's an error returning function
			funcName := getFuncName(n.Fun)
			if e.errorFuncs[funcName] {
				// It IS a nested error returning call. Extract it!
				*e.counter++
				tmpName := fmt.Sprintf("tmp_%d", *e.counter)

				// Create VarDecl for temp: `let tmp_N = call(...)`
				// Wrap in TryExpr so gen.go generates error check
				varDecl := &VarDecl{
					Name:  &Identifier{Name: tmpName},
					Value: &TryExpr{X: n},
				}
				e.preStmts = append(e.preStmts, &DeclStmt{Decl: varDecl})

				// Return the identifier as replacement
				return &Identifier{Name: tmpName}, true
			}
		}
		return n, argsChanged || funChanged

	case *BinaryExpr:
		left, lChanged := e.processExpr(n.Left, false)
		right, rChanged := e.processExpr(n.Right, false)
		if lChanged {
			n.Left = left
		}
		if rChanged {
			n.Right = right
		}
		return n, lChanged || rChanged

	case *ParenExpr:
		newX, c := e.processExpr(n.X, false) // parens inside are not top level in terms of "safe to assign"
		// Actually if we have `let x = (Call())`, gen.go might not handle `(Call())` as assignment with error.
		// But gen.go handles `TryExpr` which usually wraps calls.
		// For safety, treat contents of parens as NOT top level to force extraction if it's an ERC.
		if c {
			n.X = newX
		}
		return n, c

	// Handle other recursive cases
	case *UnaryExpr:
		newX, c := e.processExpr(n.X, false)
		if c {
			n.X = newX
		}
		return n, c

	case *SelectorExpr:
		newX, c := e.processExpr(n.X, false)
		if c {
			n.X = newX
		}
		return n, c

	case *TryExpr:
		// If we are processing a TryExpr, its content IS the call.
		// If isTopLevel is true, we preserve it.
		// If nested `Call(Try(Call))`, we process inner.
		newX, c := e.processExpr(n.X, isTopLevel)
		if c {
			n.X = newX
		}
		return n, c

	case *ArrayLit:
		anyChanged := false
		for i, el := range n.Elements {
			newEl, c := e.processExpr(el, false)
			if c {
				n.Elements[i] = newEl
				anyChanged = true
			}
		}
		return n, anyChanged

	default:
		return n, false
	}
}
