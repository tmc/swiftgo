package ast

import "strings"

// AssertEqualRule adds 't' parameter to assertEqual calls
func AssertEqualRule() Rule {
	return Rule{
		Name: "assertEqual helper calls",
		Match: func(n Node) bool {
			s, ok := n.(*ExprStmt)
			if !ok {
				return false
			}
			call, ok := s.X.(*CallExpr)
			if !ok {
				return false
			}
			// Check if 't' is already the first argument
			if len(call.Args) > 0 {
				if id, ok := call.Args[0].Value.(*Identifier); ok && id.Name == "t" {
					return false
				}
			}
			return matchesFuncName(call.Fun, "assertEqual")
		},
		Apply: func(n Node) Node {
			stmt := n.(*ExprStmt)
			call := stmt.X.(*CallExpr)
			// Prepend 't' as first argument
			tArg := CallArg{Value: &Identifier{Name: "t"}}
			call.Args = append([]CallArg{tArg}, call.Args...)
			return stmt
		},
	}
}

// XCTAssertThrowsErrorRule translates XCTAssertThrowsError(expr, handler)
func XCTAssertThrowsErrorRule() Rule {
	return Rule{
		Name: "XCTAssertThrowsError",
		Match: func(n Node) bool {
			s, ok := n.(*ExprStmt)
			if !ok {
				return false
			}
			call, ok := s.X.(*CallExpr)
			if !ok {
				return false
			}
			return matchesFuncName(call.Fun, "XCTAssertThrowsError")
		},
		Apply: func(n Node) Node {
			stmt := n.(*ExprStmt)
			call := stmt.X.(*CallExpr)
			// Transform XCTAssertThrowsError(expr, handler) to XCTAssertThrowsError(t, func() error { return expr }, handler)

			// Check if 't' is already the first argument
			// Check if 't' is already the first argument
			var expr, handler Expr
			if len(call.Args) >= 3 {
				if id, ok := call.Args[0].Value.(*Identifier); ok && id.Name == "t" {
					// Previously transformed or manually correct
					expr = call.Args[1].Value
					handler = call.Args[2].Value

					// Check if expr is already wrapped in func() error { ... }
					if funcLit, ok := expr.(*TypedFuncLit); ok && funcLit.ReturnType == "error" {
						// Already wrapped, nothing to do
						return n
					}
				}
			}
			if expr == nil && len(call.Args) >= 2 {
				expr = call.Args[0].Value
				handler = call.Args[1].Value
			}

			if expr != nil {
				// Wrap expr in func() error { return expr }
				// We need TypedFuncLit
				wrapper := &TypedFuncLit{
					Params:     nil,
					ReturnType: "error",
					Body: &BlockStmt{
						List: []Stmt{
							&ReturnStmt{Results: []Expr{expr}},
						},
					},
				}

				return &ExprStmt{
					X: &CallExpr{
						Fun: ParseFuncExpr("XCTAssertThrowsError"),
						Args: []CallArg{
							{Value: &Identifier{Name: "t"}},
							{Value: wrapper},
							{Value: handler},
						},
					},
				}
			}
			return n
		},
	}
}

// AssertEqualWithTolRule converts assertEqual(t, a, b, tol) to assertEqualWithTol(t, a, b, tol)
// This must run AFTER AssertEqualRule which adds the 't' parameter
func AssertEqualWithTolRule() Rule {
	return Rule{
		Name: "assertEqual with tolerance",
		Match: func(n Node) bool {
			s, ok := n.(*ExprStmt)
			if !ok {
				return false
			}
			call, ok := s.X.(*CallExpr)
			if !ok {
				return false
			}
			// Match assertEqual with 4 args (t, a, b, tol)
			return matchesFuncName(call.Fun, "assertEqual") && len(call.Args) == 4
		},
		Apply: func(n Node) Node {
			stmt := n.(*ExprStmt)
			call := stmt.X.(*CallExpr)
			// Change function name to assertEqualWithTol
			call.Fun = &Identifier{Name: "assertEqualWithTol"}
			return stmt
		},
	}
}

// AssertionRule translates XCTAssertEqual
func AssertionRule() Rule {
	return Rule{
		Name: "Assertions",
		Match: func(n Node) bool {
			s, ok := n.(*ExprStmt)
			if !ok {
				return false
			}
			call, ok := s.X.(*CallExpr)
			if !ok {
				return false
			}
			return matchesFuncName(call.Fun, "XCTAssertEqual")
		},
		Apply: func(n Node) Node {
			stmt := n.(*ExprStmt)
			call := stmt.X.(*CallExpr)
			if len(call.Args) >= 2 {
				lhs := call.Args[0].Value
				rhs := call.Args[1].Value

				// Check if there's an accuracy parameter (3rd arg with label "accuracy")
				var accuracy Expr
				if len(call.Args) >= 3 {
					for _, arg := range call.Args[2:] {
						if arg.Label == "accuracy" {
							accuracy = arg.Value
							break
						}
					}
				}

				if accuracy != nil {
					// Generate: assertEqualWithAccuracy(t, float64(lhs), float64(rhs), accuracy)
					return &ExprStmt{
						X: &CallExpr{
							Fun: ParseFuncExpr("assertEqualWithAccuracy"),
							Args: []CallArg{
								{Value: &Identifier{Name: "t"}},
								{Value: &CallExpr{
									Fun:  ParseFuncExpr("float64"),
									Args: []CallArg{{Value: lhs}},
								}},
								{Value: &CallExpr{
									Fun:  ParseFuncExpr("float64"),
									Args: []CallArg{{Value: rhs}},
								}},
								{Value: accuracy},
							},
						},
					}
				}

				// No accuracy - use assertEqual helper
				return &ExprStmt{
					X: &CallExpr{
						Fun: ParseFuncExpr("assertEqual"),
						Args: []CallArg{
							{Value: &Identifier{Name: "t"}},
							{Value: lhs},
							{Value: rhs},
						},
					},
				}
			}
			return n
		},
	}
}

// AssertNotEqualRule translates XCTAssertNotEqual
func AssertNotEqualRule() Rule {
	return Rule{
		Name: "AssertNotEqual",
		Match: func(n Node) bool {
			s, ok := n.(*ExprStmt)
			if !ok {
				return false
			}
			call, ok := s.X.(*CallExpr)
			if !ok {
				return false
			}
			// Check if 't' is already the first argument for assertNotEqual
			if matchesFuncName(call.Fun, "assertNotEqual") && len(call.Args) > 0 {
				if id, ok := call.Args[0].Value.(*Identifier); ok && id.Name == "t" {
					return false
				}
			}
			return matchesFuncName(call.Fun, "XCTAssertNotEqual") || matchesFuncName(call.Fun, "assertNotEqual")
		},
		Apply: func(n Node) Node {
			stmt := n.(*ExprStmt)
			call := stmt.X.(*CallExpr)
			// If it's already assertNotEqual but without 't', we still need to add 't'
			// The Match function matches both, Apply handles transforming arguments
			var lhs, rhs Expr

			if matchesFuncName(call.Fun, "assertNotEqual") && len(call.Args) == 2 {
				// assertNotEqual(a, b) -> assertNotEqual(t, a, b)
				lhs = call.Args[0].Value
				rhs = call.Args[1].Value
			} else if len(call.Args) >= 2 {
				// XCTAssertNotEqual(a, b) -> assertNotEqual(t, a, b)
				lhs = call.Args[0].Value
				rhs = call.Args[1].Value
			} else {
				return n
			}

			// Use assertNotEqual helper
			return &ExprStmt{
				X: &CallExpr{
					Fun: ParseFuncExpr("assertNotEqual"),
					Args: []CallArg{
						{Value: &Identifier{Name: "t"}},
						{Value: lhs},
						{Value: rhs},
					},
				},
			}
		},
	}
}

// AssertTrueRule translates XCTAssertTrue
func AssertTrueRule() Rule {
	return Rule{
		Name: "XCTAssertTrue",
		Match: func(n Node) bool {
			s, ok := n.(*ExprStmt)
			if !ok {
				return false
			}
			call, ok := s.X.(*CallExpr)
			if !ok {
				return false
			}
			return matchesFuncName(call.Fun, "XCTAssertTrue")
		},
		Apply: func(n Node) Node {
			stmt := n.(*ExprStmt)
			call := stmt.X.(*CallExpr)
			if len(call.Args) >= 1 {
				cond := call.Args[0].Value
				// Generate: if !(cond) { t.Errorf("expected true, got false") }
				negatedCond := &UnaryExpr{
					Op: "!",
					X:  &ParenExpr{X: cond},
				}
				bodyStmt := &ExprStmt{
					X: &CallExpr{
						Fun: ParseFuncExpr("t.Errorf"),
						Args: []CallArg{
							{Value: &BasicLit{Kind: "STRING", Value: "\"expected true, got false\""}},
						},
					},
				}
				return &IfStmt{
					Cond: negatedCond,
					Body: &BlockStmt{List: []Stmt{bodyStmt}},
				}
			}
			return n
		},
	}
}

// AssertFalseRule translates XCTAssertFalse
func AssertFalseRule() Rule {
	return Rule{
		Name: "XCTAssertFalse",
		Match: func(n Node) bool {
			s, ok := n.(*ExprStmt)
			if !ok {
				return false
			}
			call, ok := s.X.(*CallExpr)
			if !ok {
				return false
			}
			return matchesFuncName(call.Fun, "XCTAssertFalse")
		},
		Apply: func(n Node) Node {
			stmt := n.(*ExprStmt)
			call := stmt.X.(*CallExpr)
			if len(call.Args) >= 1 {
				cond := call.Args[0].Value
				// Generate: if (cond) { t.Errorf("expected false, got true") }
				bodyStmt := &ExprStmt{
					X: &CallExpr{
						Fun: ParseFuncExpr("t.Errorf"),
						Args: []CallArg{
							{Value: &BasicLit{Kind: "STRING", Value: "\"expected false, got true\""}},
						},
					},
				}
				return &IfStmt{
					Cond: cond,
					Body: &BlockStmt{List: []Stmt{bodyStmt}},
				}
			}
			return n
		},
	}
}

// XCTFailRule translates XCTFail to t.Fatal
func XCTFailRule() Rule {
	return Rule{
		Name: "XCTFail",
		Match: func(n Node) bool {
			s, ok := n.(*ExprStmt)
			if !ok {
				return false
			}
			call, ok := s.X.(*CallExpr)
			if !ok {
				return false
			}
			return matchesFuncName(call.Fun, "XCTFail")
		},
		Apply: func(n Node) Node {
			stmt := n.(*ExprStmt)
			call := stmt.X.(*CallExpr)
			// XCTFail("message") -> t.Fatal("message")
			var msg Expr = &BasicLit{Kind: "STRING", Value: "\"test failure\""}
			if len(call.Args) >= 1 {
				msg = call.Args[0].Value
			}
			return &ExprStmt{
				X: &CallExpr{
					Fun:  ParseFuncExpr("t.Fatal"),
					Args: []CallArg{{Value: msg}},
				},
			}
		},
	}
}

// XCTAssertNilRule translates XCTAssertNil to nil check
func XCTAssertNilRule() Rule {
	return Rule{
		Name: "XCTAssertNil",
		Match: func(n Node) bool {
			s, ok := n.(*ExprStmt)
			if !ok {
				return false
			}
			call, ok := s.X.(*CallExpr)
			if !ok {
				return false
			}
			return matchesFuncName(call.Fun, "XCTAssertNil")
		},
		Apply: func(n Node) Node {
			stmt := n.(*ExprStmt)
			call := stmt.X.(*CallExpr)
			if len(call.Args) >= 1 {
				val := call.Args[0].Value
				// Generate: if val != nil { t.Errorf("expected nil, got %v", val) }
				return &IfStmt{
					Cond: &BinaryExpr{
						Left:  val,
						Op:    "!=",
						Right: &Identifier{Name: "nil"},
					},
					Body: &BlockStmt{List: []Stmt{
						&ExprStmt{X: &CallExpr{
							Fun: ParseFuncExpr("t.Errorf"),
							Args: []CallArg{
								{Value: &BasicLit{Kind: "STRING", Value: "\"expected nil, got %v\""}},
								{Value: val},
							},
						}},
					}},
				}
			}
			return n
		},
	}
}

// XCTAssertNotNilRule translates XCTAssertNotNil to non-nil check
func XCTAssertNotNilRule() Rule {
	return Rule{
		Name: "XCTAssertNotNil",
		Match: func(n Node) bool {
			s, ok := n.(*ExprStmt)
			if !ok {
				return false
			}
			call, ok := s.X.(*CallExpr)
			if !ok {
				return false
			}
			return matchesFuncName(call.Fun, "XCTAssertNotNil")
		},
		Apply: func(n Node) Node {
			stmt := n.(*ExprStmt)
			call := stmt.X.(*CallExpr)
			if len(call.Args) >= 1 {
				val := call.Args[0].Value
				// Generate: if val == nil { t.Errorf("expected non-nil value") }
				return &IfStmt{
					Cond: &BinaryExpr{
						Left:  val,
						Op:    "==",
						Right: &Identifier{Name: "nil"},
					},
					Body: &BlockStmt{List: []Stmt{
						&ExprStmt{X: &CallExpr{
							Fun: ParseFuncExpr("t.Errorf"),
							Args: []CallArg{
								{Value: &BasicLit{Kind: "STRING", Value: "\"expected non-nil value\""}},
							},
						}},
					}},
				}
			}
			return n
		},
	}
}

// XCTAssertGreaterThanRule translates XCTAssertGreaterThan
func XCTAssertGreaterThanRule() Rule {
	return Rule{
		Name: "XCTAssertGreaterThan",
		Match: func(n Node) bool {
			s, ok := n.(*ExprStmt)
			if !ok {
				return false
			}
			call, ok := s.X.(*CallExpr)
			if !ok {
				return false
			}
			return matchesFuncName(call.Fun, "XCTAssertGreaterThan")
		},
		Apply: func(n Node) Node {
			stmt := n.(*ExprStmt)
			call := stmt.X.(*CallExpr)
			if len(call.Args) >= 2 {
				lhs := call.Args[0].Value
				rhs := call.Args[1].Value
				// Generate: if !(lhs > rhs) { t.Errorf("expected %v > %v", lhs, rhs) }
				return &IfStmt{
					Cond: &UnaryExpr{
						Op: "!",
						X: &ParenExpr{X: &BinaryExpr{
							Left:  lhs,
							Op:    ">",
							Right: rhs,
						}},
					},
					Body: &BlockStmt{List: []Stmt{
						&ExprStmt{X: &CallExpr{
							Fun: ParseFuncExpr("t.Errorf"),
							Args: []CallArg{
								{Value: &BasicLit{Kind: "STRING", Value: "\"expected %v > %v\""}},
								{Value: lhs},
								{Value: rhs},
							},
						}},
					}},
				}
			}
			return n
		},
	}
}

// XCTAssertLessThanRule translates XCTAssertLessThan
func XCTAssertLessThanRule() Rule {
	return Rule{
		Name: "XCTAssertLessThan",
		Match: func(n Node) bool {
			s, ok := n.(*ExprStmt)
			if !ok {
				return false
			}
			call, ok := s.X.(*CallExpr)
			if !ok {
				return false
			}
			return matchesFuncName(call.Fun, "XCTAssertLessThan")
		},
		Apply: func(n Node) Node {
			stmt := n.(*ExprStmt)
			call := stmt.X.(*CallExpr)
			if len(call.Args) >= 2 {
				lhs := call.Args[0].Value
				rhs := call.Args[1].Value
				// Generate: if !(lhs < rhs) { t.Errorf("expected %v < %v", lhs, rhs) }
				return &IfStmt{
					Cond: &UnaryExpr{
						Op: "!",
						X: &ParenExpr{X: &BinaryExpr{
							Left:  lhs,
							Op:    "<",
							Right: rhs,
						}},
					},
					Body: &BlockStmt{List: []Stmt{
						&ExprStmt{X: &CallExpr{
							Fun: ParseFuncExpr("t.Errorf"),
							Args: []CallArg{
								{Value: &BasicLit{Kind: "STRING", Value: "\"expected %v < %v\""}},
								{Value: lhs},
								{Value: rhs},
							},
						}},
					}},
				}
			}
			return n
		},
	}
}

// MustItemBoolAssertionRule adds .(bool) type assertion to MustItem() calls when used in boolean context.
// This rule must run AFTER all other transformations, since PropertyAccessRule transforms .item() to .MustItem()
// after other rules have already processed the surrounding context.
func MustItemBoolAssertionRule() Rule {
	return Rule{
		Name: "MustItem Bool Assertion",
		Match: func(n Node) bool {
			// Match IfStmt where the condition contains an item()/MustItem() call
			ifStmt, ok := n.(*IfStmt)
			if !ok {
				return false
			}
			return containsMustItemCall(ifStmt.Cond)
		},
		Apply: func(n Node) Node {
			ifStmt := n.(*IfStmt)
			ifStmt.Cond = wrapMustItemWithBoolAssertion(ifStmt.Cond)
			return ifStmt
		},
	}
}

// containsMustItemCall checks if an expression contains a call to item() or MustItem()
// We check for both since this rule may run before or after PropertyAccessRule transforms item -> MustItem
func containsMustItemCall(expr Expr) bool {
	if expr == nil {
		return false
	}
	switch e := expr.(type) {
	case *CallExpr:
		if sel, ok := e.Fun.(*SelectorExpr); ok {
			if sel.Sel != nil && (sel.Sel.Name == "MustItem" || sel.Sel.Name == "item") {
				return true
			}
		}
		// Check inside arguments
		for _, arg := range e.Args {
			if containsMustItemCall(arg.Value) {
				return true
			}
		}
		// Check function expression (for chained calls)
		return containsMustItemCall(e.Fun)
	case *UnaryExpr:
		return containsMustItemCall(e.X)
	case *ParenExpr:
		return containsMustItemCall(e.X)
	case *SelectorExpr:
		return containsMustItemCall(e.X)
	case *BinaryExpr:
		return containsMustItemCall(e.Left) || containsMustItemCall(e.Right)
	}
	return false
}

// wrapMustItemWithBoolAssertion wraps item()/MustItem() calls with .(bool) type assertion
// We check for both since this rule may run before or after PropertyAccessRule transforms item -> MustItem
func wrapMustItemWithBoolAssertion(expr Expr) Expr {
	if expr == nil {
		return nil
	}
	switch e := expr.(type) {
	case *CallExpr:
		if sel, ok := e.Fun.(*SelectorExpr); ok {
			if sel.Sel != nil && (sel.Sel.Name == "MustItem" || sel.Sel.Name == "item") {
				// Found item()/MustItem() - wrap it with type assertion
				return &TypeAssertExpr{X: e, Type: &Identifier{Name: "bool"}}
			}
		}
		// Recurse into arguments
		for i, arg := range e.Args {
			e.Args[i].Value = wrapMustItemWithBoolAssertion(arg.Value)
		}
		// Recurse into function expression
		e.Fun = wrapMustItemWithBoolAssertion(e.Fun)
		return e
	case *UnaryExpr:
		e.X = wrapMustItemWithBoolAssertion(e.X)
		return e
	case *ParenExpr:
		e.X = wrapMustItemWithBoolAssertion(e.X)
		return e
	case *SelectorExpr:
		e.X = wrapMustItemWithBoolAssertion(e.X)
		return e
	case *BinaryExpr:
		e.Left = wrapMustItemWithBoolAssertion(e.Left)
		e.Right = wrapMustItemWithBoolAssertion(e.Right)
		return e
	}
	return expr
}

// XCTUnwrapRule transforms XCTUnwrap(x) to XCTUnwrap(t, x).
func XCTUnwrapRule() Rule {
	return Rule{
		Name: "XCTUnwrap Helper",
		Match: func(n Node) bool {
			switch stmt := n.(type) {
			case *ExprStmt:
				return containsXCTUnwrapExpr(stmt.X)
			case *DeclStmt:
				if varDecl, ok := stmt.Decl.(*VarDecl); ok {
					return containsXCTUnwrapExpr(varDecl.Value)
				}
			}
			return false
		},
		Apply: func(n Node) Node {
			switch stmt := n.(type) {
			case *ExprStmt:
				stmt.X = transformXCTUnwrapExpr(stmt.X)
				return stmt
			case *DeclStmt:
				if varDecl, ok := stmt.Decl.(*VarDecl); ok {
					varDecl.Value = transformXCTUnwrapExpr(varDecl.Value)
				}
				return stmt
			}
			return n
		},
	}
}

func containsXCTUnwrapExpr(expr Expr) bool {
	if expr == nil {
		return false
	}
	switch e := expr.(type) {
	case *CallExpr:
		if id, ok := e.Fun.(*Identifier); ok && id.Name == "XCTUnwrap" {
			return true
		}
		for _, arg := range e.Args {
			if containsXCTUnwrapExpr(arg.Value) {
				return true
			}
		}
		return containsXCTUnwrapExpr(e.Fun)
	case *UnaryExpr:
		return containsXCTUnwrapExpr(e.X)
	case *ParenExpr:
		return containsXCTUnwrapExpr(e.X)
	case *SelectorExpr:
		return containsXCTUnwrapExpr(e.X)
	case *BinaryExpr:
		return containsXCTUnwrapExpr(e.Left) || containsXCTUnwrapExpr(e.Right)
	case *IndexExpr:
		if containsXCTUnwrapExpr(e.X) {
			return true
		}
		for _, idx := range e.Indices {
			if containsXCTUnwrapExpr(idx) {
				return true
			}
		}
	case *SliceIndexExpr:
		return containsXCTUnwrapExpr(e.X) || containsXCTUnwrapExpr(e.Index)
	case *TryExpr:
		return containsXCTUnwrapExpr(e.X)
	}
	return false
}

func transformXCTUnwrapExpr(expr Expr) Expr {
	if expr == nil {
		return nil
	}
	switch e := expr.(type) {
	case *CallExpr:
		if id, ok := e.Fun.(*Identifier); ok && id.Name == "XCTUnwrap" {
			// Check if 't' is already the first argument
			if len(e.Args) > 0 {
				if id, ok := e.Args[0].Value.(*Identifier); ok && id.Name == "t" {
					return e
				}
			}
			newArgs := make([]CallArg, 0, len(e.Args)+1)
			newArgs = append(newArgs, CallArg{Value: &Identifier{Name: "t"}})
			for _, arg := range e.Args {
				newArgs = append(newArgs, CallArg{Label: arg.Label, Value: transformXCTUnwrapExpr(arg.Value)})
			}
			e.Args = newArgs
			return e
		}
		for i, arg := range e.Args {
			e.Args[i].Value = transformXCTUnwrapExpr(arg.Value)
		}
		e.Fun = transformXCTUnwrapExpr(e.Fun)
		return e
	case *UnaryExpr:
		e.X = transformXCTUnwrapExpr(e.X)
		return e
	case *ParenExpr:
		e.X = transformXCTUnwrapExpr(e.X)
		return e
	case *SelectorExpr:
		e.X = transformXCTUnwrapExpr(e.X)
		return e
	case *BinaryExpr:
		e.Left = transformXCTUnwrapExpr(e.Left)
		e.Right = transformXCTUnwrapExpr(e.Right)
		return e
	case *IndexExpr:
		e.X = transformXCTUnwrapExpr(e.X)
		for i, idx := range e.Indices {
			e.Indices[i] = transformXCTUnwrapExpr(idx)
		}
		return e
	case *SliceIndexExpr:
		e.X = transformXCTUnwrapExpr(e.X)
		e.Index = transformXCTUnwrapExpr(e.Index)
		return e
	case *TryExpr:
		e.X = transformXCTUnwrapExpr(e.X)
		return e
	}
	return expr
}

// CompileTestStateRule transforms Swift CompileTestState() to Go NewCompileTestState().
// Swift: let state = CompileTestState()
// Swift: let state = CompileTestState(3.0)
// Go: state := NewCompileTestState()
// Go: state := NewCompileTestState(3.0)
func CompileTestStateRule() Rule {
	return Rule{
		Name: "CompileTestState Constructor",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			if id, ok := call.Fun.(*Identifier); ok {
				return id.Name == "CompileTestState"
			}
			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			// Transform CompileTestState(...) to NewCompileTestState(...)
			return &CallExpr{
				Fun:  &Identifier{Name: "NewCompileTestState"},
				Args: call.Args,
			}
		},
	}
}

// TemporaryPathRule transforms Swift temporaryPath.appending(path: "file") to Go temporaryPath(t, "file").
// Swift: let url = temporaryPath.appending(path: "fn.mlxfn")
// Go: url := temporaryPath(t, "fn.mlxfn")
func TemporaryPathRule() Rule {
	return Rule{
		Name: "temporaryPath Helper",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok {
				return false
			}
			if id, ok := sel.X.(*Identifier); ok {
				return id.Name == "temporaryPath" && (sel.Sel.Name == "appending" || sel.Sel.Name == "Appending")
			}
			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			// Get the filename argument (may be labeled "path:" or unlabeled)
			var filename Expr
			for _, arg := range call.Args {
				if arg.Label == "path" || arg.Label == "" {
					filename = arg.Value
					break
				}
			}
			if filename == nil && len(call.Args) > 0 {
				filename = call.Args[0].Value
			}
			// Transform to temporaryPath(t, filename)
			return &CallExpr{
				Fun: &Identifier{Name: "temporaryPath"},
				Args: []CallArg{
					{Value: &Identifier{Name: "t"}},
					{Value: filename},
				},
			}
		},
	}
}

// CheckTestHelperRule transforms Swift check(result, shape, sum) to Go check(t, result, shape, sum).
// Swift: check(a[.ellipsis], [3, 4, 5], 1770)
// Go: check(t, a.MustIndex(mlx.Ellipsis), []int{3, 4, 5}, 1770)
func CheckTestHelperRule() Rule {
	return Rule{
		Name: "check Test Helper",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			if id, ok := call.Fun.(*Identifier); ok {
				if id.Name != "check" || len(call.Args) < 2 {
					return false
				}
				// Don't match if t is already the first argument (prevents re-application)
				if len(call.Args) > 0 {
					if firstArg, ok := call.Args[0].Value.(*Identifier); ok && firstArg.Name == "t" {
						return false
					}
				}
				return true
			}
			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			// Prepend t as first argument
			newArgs := make([]CallArg, 0, len(call.Args)+1)
			newArgs = append(newArgs, CallArg{Value: &Identifier{Name: "t"}})
			newArgs = append(newArgs, call.Args...)
			return &CallExpr{
				Fun:  call.Fun,
				Args: newArgs,
			}
		},
	}
}

// CompileFunctionRule transforms Swift compile(f) to mlxcompile.MustCompileForwardFunc(f, false).
// Swift: let compiled = compile(f)
// Go: compiled := mlxcompile.MustCompileForwardFunc(f, false)
//
// MustCompileForwardFunc returns a ForwardFunc that is directly callable,
// matching Swift's pattern where compile() returns a callable closure.
// Note: The state parameter handling (compile(inputs:outputs:)) requires more complex transformation
func CompileFunctionRule() Rule {
	return Rule{
		Name: "compile Function",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			if id, ok := call.Fun.(*Identifier); ok {
				return id.Name == "compile"
			}
			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			// Simple case: compile(f) -> mlxcompile.MustCompileForwardFunc(f, false) or mlx.CompileUnaryFunc(f, false)
			// This returns a ForwardFunc/UnaryFunc which is callable, matching Swift's behavior
			if len(call.Args) == 1 {
				fnArg := call.Args[0].Value
				// Check if f is a ForwardFunc-like function (takes slice as parameter)
				// or a UnaryFunc (takes single element)
				if isForwardFuncSignature(fnArg) {
					// ForwardFunc pattern: func([]*Array) []*Array
					return &CallExpr{
						Fun: ParseFuncExpr("mlx.CompileForwardFunc"),
						Args: []CallArg{
							{Value: fnArg},
							{Value: &Identifier{Name: "false"}}, // shapeless = false
						},
					}
				}
				// UnaryFunc pattern: func(*Array) *Array
				return &CallExpr{
					Fun: ParseFuncExpr("mlx.CompileUnaryFunc"),
					Args: []CallArg{
						{Value: fnArg},
						{Value: &Identifier{Name: "false"}}, // shapeless = false
					},
				}
			}
			// Multi-argument compile with state:
			// Swift: compile(inputs: [state], fn) -> mlx.CompileWithState(fn, []mlx.Updatable{state}, []mlx.Updatable{state}, false)
			// Swift: compile(inputs: [state], outputs: [state], fn) -> mlx.CompileWithState(fn, []mlx.Updatable{inputs...}, []mlx.Updatable{outputs...}, false)
			var inputsArg, outputsArg, fnArg Expr
			for _, arg := range call.Args {
				switch arg.Label {
				case "inputs":
					inputsArg = arg.Value
				case "outputs":
					outputsArg = arg.Value
				default:
					// Unlabeled argument is the function
					fnArg = arg.Value
				}
			}
			// If we found inputs and function, translate
			if inputsArg != nil && fnArg != nil {
				// Convert inputs array to []mlx.Updatable{...}
				inputsUpdatable := convertToUpdatableSlice(inputsArg)
				// If no outputs specified, use inputs as outputs (read-only pattern)
				outputsUpdatable := inputsUpdatable
				if outputsArg != nil {
					outputsUpdatable = convertToUpdatableSlice(outputsArg)
				}
				return &CallExpr{
					Fun: ParseFuncExpr("mustCompileWithState"),
					Args: []CallArg{
						{Value: fnArg},
						{Value: inputsUpdatable},
						{Value: outputsUpdatable},
						{Value: &Identifier{Name: "false"}},
					},
				}
			}
			return call
		},
	}
}

// convertToUpdatableSlice converts a Swift array expression to []mlx.Updatable{...}
// Swift: [state] -> Go: []mlx.Updatable{state}
// Swift: [model, optimizer] -> Go: []mlx.Updatable{model, optimizer}
func convertToUpdatableSlice(expr Expr) Expr {
	// If it's an array literal, extract elements
	if arr, ok := expr.(*ArrayLit); ok {
		return &CompositeLit{
			Type: &SliceType{Elem: &SelectorExpr{X: &Identifier{Name: "mlx"}, Sel: &Identifier{Name: "Updatable"}}},
			Elts: arr.Elements,
		}
	}
	// If it's already processed or something else, wrap it
	return &CompositeLit{
		Type: &SliceType{Elem: &SelectorExpr{X: &Identifier{Name: "mlx"}, Sel: &Identifier{Name: "Updatable"}}},
		Elts: []Expr{expr},
	}
}

// isForwardFuncSignature checks if an expression represents a ForwardFunc-like function
// (takes array/slice as first parameter) vs a UnaryFunc (takes single element).
// Returns true if it's a ForwardFunc pattern.
func isForwardFuncSignature(expr Expr) bool {
	// Helper to check if a type string indicates an array/slice type
	isArrayType := func(typeStr string) bool {
		return strings.HasPrefix(typeStr, "[") || strings.Contains(typeStr, "[]")
	}

	switch v := expr.(type) {
	case *ClosureExpr:
		// ClosureExpr has []FuncParam with Type field
		if len(v.Params) > 0 && v.Params[0].Type != "" {
			return isArrayType(v.Params[0].Type)
		}
		// No type info, assume not ForwardFunc (unary is safer default for closures)
		return false
	case *FuncLit:
		// FuncLit has []*Identifier - no type info available
		// Assume not ForwardFunc (unary is safer default)
		return false
	case *TypedFuncLit:
		// TypedFuncLit has []FuncParam with Type field
		if len(v.Params) > 0 && v.Params[0].Type != "" {
			return isArrayType(v.Params[0].Type)
		}
		return false
	case *Identifier:
		// For identifiers, check TypeContext for tracked function info
		if tc := GetCurrentTypeContext(); tc != nil {
			// If it's TypeSliceReturningFunc, it's already a ForwardFunc pattern
			if tc.GetVar(v.Name) == TypeSliceReturningFunc {
				return true
			}
			// Check if we tracked the first param type for this function
			firstParamType := tc.GetClosureFirstParamType(v.Name)
			if firstParamType != "" {
				return isArrayType(firstParamType)
			}
		}
		// Can't determine, default to true (use MustCompileForwardFunc) for safety
		// This is important because most named functions (like gelu) are passed
		// by reference and we can't introspect their signature
		return true
	default:
		// Unknown expression type, default to ForwardFunc for safety
		return true
	}
}

// GradFunctionRule transforms Swift grad(fn) to mlx.GradFunc(fn).
// Swift: let gradFn = grad(fn)
// Swift: let dfdx = gradFn(x)
// Go: gradFn := mlx.GradFunc(fn)
// Go: dfdx := gradFn(x)
//
// GradFunc takes a unary function (MLXArray) -> MLXArray and returns
// a function that computes the gradient.
func GradFunctionRule() Rule {
	return Rule{
		Name: "grad Function",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			if id, ok := call.Fun.(*Identifier); ok {
				return id.Name == "grad"
			}
			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			// grad(fn) -> mlx.GradFunc(fn)
			if len(call.Args) == 1 {
				return &CallExpr{
					Fun: ParseFuncExpr("mlx.GradFunc"),
					Args: []CallArg{
						{Value: call.Args[0].Value},
					},
				}
			}
			return call
		},
	}
}
