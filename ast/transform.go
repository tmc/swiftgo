package ast

import (
	"fmt"
	"reflect"
	"strings"
)

type Transformer struct {
	// Pre-order traversal - called before children are visited
	Visit func(Node) Node
	// Post-order traversal - called after children are visited
	PostVisit func(Node) Node
	// Depth tracking for infinite recursion prevention
	depth int
}

// maxTransformDepth prevents infinite recursion in transformation
const maxTransformDepth = 500

func (t *Transformer) Walk(node Node) Node {
	t.depth++
	defer func() { t.depth-- }()
	if t.depth > maxTransformDepth {
		// Return node as-is to prevent stack overflow
		return node
	}
	if node == nil {
		return nil
	}

	// Check for typed nil
	if reflect.ValueOf(node).Kind() == reflect.Ptr && reflect.ValueOf(node).IsNil() {
		return nil
	}

	// Remember the original type before transformation
	origType := reflect.TypeOf(node)

	if t.Visit != nil {
		node = t.Visit(node)
	}
	if node == nil || (reflect.ValueOf(node).Kind() == reflect.Ptr && reflect.ValueOf(node).IsNil()) {
		return nil
	}

	// If the node type changed (e.g., BinaryExpr -> CallExpr), recursively walk the NEW node
	// to ensure its children are also transformed
	if reflect.TypeOf(node) != origType {
		return t.Walk(node)
	}

	switch n := node.(type) {
	case *BlockStmt:
		for i, s := range n.List {
			res := t.Walk(s)
			if res != nil {
				n.List[i] = res.(Stmt)
			} else {
				fmt.Printf("Warning: Walk returned nil for statement index %d in block.\n", i)
			}
		}
	case *DeclStmt:
		if n.Decl != nil {
			if res := t.Walk(n.Decl); res != nil {
				n.Decl = res.(Decl)
			}
		}
	case *ClassDecl:
		for i, m := range n.Members {
			if res := t.Walk(m); res != nil {
				n.Members[i] = res.(Decl)
			}
		}
	case *ImportDecl:
		// No children
	case *OptionalType:
		if n.Type != nil {
			if res := t.Walk(n.Type); res != nil {
				n.Type = res.(Expr)
			}
		}
	case *SliceType:
		if n.Elem != nil {
			if res := t.Walk(n.Elem); res != nil {
				n.Elem = res.(Expr)
			}
		}
	case *FuncType:
		for i, param := range n.Params {
			if res := t.Walk(param); res != nil {
				n.Params[i] = res.(Expr)
			}
		}
		for i, ret := range n.Results {
			if res := t.Walk(ret); res != nil {
				n.Results[i] = res.(Expr)
			}
		}
	case *ExprStmt:
		if n.X != nil {
			if res := t.Walk(n.X); res != nil {
				// If a rule transforms an expression into a statement (e.g., Task{} -> go func(){}()),
				// return the statement to replace the ExprStmt
				if stmt, ok := res.(Stmt); ok {
					if _, isExpr := res.(Expr); !isExpr {
						return stmt
					}
				}
				n.X = res.(Expr)
			}
		}
	case *IfStmt:
		if res := t.Walk(n.Cond); res != nil {
			n.Cond = res.(Expr)
		}
		if res := t.Walk(n.Body); res != nil {
			n.Body = res.(*BlockStmt)
		}
		if n.Else != nil {
			if res := t.Walk(n.Else); res != nil {
				n.Else = res.(Stmt)
			}
		}
	case *IfLetExpr:
		for _, binding := range n.Bindings {
			if binding.Value != nil {
				if res := t.Walk(binding.Value); res != nil {
					binding.Value = res.(Expr)
				}
			}
		}
		for i, cond := range n.Conditions {
			if res := t.Walk(cond); res != nil {
				n.Conditions[i] = res.(Expr)
			}
		}
	case *GuardStmt:
		if res := t.Walk(n.Cond); res != nil {
			n.Cond = res.(Expr)
		}
		if res := t.Walk(n.Body); res != nil {
			n.Body = res.(*BlockStmt)
		}
	case *SwitchStmt:
		if res := t.Walk(n.Tag); res != nil {
			n.Tag = res.(Expr)
		}
		for _, cc := range n.Body {
			for i, e := range cc.List {
				if res := t.Walk(e); res != nil {
					cc.List[i] = res.(Expr)
				}
			}
			for i, s := range cc.Body {
				if res := t.Walk(s); res != nil {
					cc.Body[i] = res.(Stmt)
				}
			}
		}
	case *DeferStmt:
		if res := t.Walk(n.Body); res != nil {
			n.Body = res.(*BlockStmt)
		}
	case *GoStmt:
		if res := t.Walk(n.Call); res != nil {
			n.Call = res.(*CallExpr)
		}
	case *ForStmt:
		if res := t.Walk(n.Init); res != nil {
			n.Init = res.(Expr)
		}
		if res := t.Walk(n.In); res != nil {
			n.In = res.(Expr)
		}
		if res := t.Walk(n.Body); res != nil {
			n.Body = res.(*BlockStmt)
		}
	case *ReturnStmt:
		for i, e := range n.Results {
			if res := t.Walk(e); res != nil {
				n.Results[i] = res.(Expr)
			}
		}
	case *FuncDecl:
		if res := t.Walk(n.Body); res != nil {
			n.Body = res.(*BlockStmt)
		}
	case *VarDecl:
		if n.Type != nil {
			if res := t.Walk(n.Type); res != nil {
				n.Type = res.(Expr)
			}
		}
		if n.Value != nil {
			if res := t.Walk(n.Value); res != nil {
				// Check if result is an expression or statement
				// Some rules (like TaskToGoroutineRule) convert expressions to statements
				if expr, ok := res.(Expr); ok {
					n.Value = expr
				}
				// If it's a statement, leave Value as-is (the statement will be handled elsewhere)
			}
		}
	case *TupleVarDecl:
		if n.Value != nil {
			if res := t.Walk(n.Value); res != nil {
				n.Value = res.(Expr)
			}
		}
	case *BinaryExpr:
		if res := t.Walk(n.Left); res != nil {
			n.Left = res.(Expr)
		}
		if res := t.Walk(n.Right); res != nil {
			n.Right = res.(Expr)
		}
	case *UnaryExpr:
		if res := t.Walk(n.X); res != nil {
			n.X = res.(Expr)
		}
	case *TypeAssertExpr:
		if res := t.Walk(n.X); res != nil {
			n.X = res.(Expr)
		}
	case *TypeCastExpr:
		if res := t.Walk(n.X); res != nil {
			n.X = res.(Expr)
		}
	case *ParenExpr:
		if res := t.Walk(n.X); res != nil {
			n.X = res.(Expr)
		}
	case *SelectorExpr:
		if res := t.Walk(n.X); res != nil {
			n.X = res.(Expr)
		}
	case *IndexExpr:
		if res := t.Walk(n.X); res != nil {
			n.X = res.(Expr)
		}
		for i, index := range n.Indices {
			if res := t.Walk(index); res != nil {
				n.Indices[i] = res.(Expr)
			}
		}
	case *SliceIndexExpr:
		// Walk SliceIndexExpr children to ensure inner expressions are transformed
		if res := t.Walk(n.X); res != nil {
			n.X = res.(Expr)
		}
		if res := t.Walk(n.Index); res != nil {
			n.Index = res.(Expr)
		}
	case *LabeledIndexExpr:
		if res := t.Walk(n.X); res != nil {
			n.X = res.(Expr)
		}
		if res := t.Walk(n.Value); res != nil {
			n.Value = res.(Expr)
		}
	case *MultiLabeledIndexExpr:
		if res := t.Walk(n.X); res != nil {
			n.X = res.(Expr)
		}
		for i, arg := range n.Args {
			if res := t.Walk(arg.Value); res != nil {
				n.Args[i].Value = res.(Expr)
			}
		}
	case *GenericInstExpr:
		if res := t.Walk(n.X); res != nil {
			n.X = res.(Expr)
		}
		for i, arg := range n.TypeArgs {
			if res := t.Walk(arg); res != nil {
				n.TypeArgs[i] = res.(Expr)
			}
		}
	case *CallExpr:
		if res := t.Walk(n.Fun); res != nil {
			n.Fun = res.(Expr)
		}
		for i, arg := range n.Args {
			if res := t.Walk(arg.Value); res != nil {
				n.Args[i].Value = res.(Expr)
			}
		}
	case *ClosureExpr:
		// Register closure parameters in TypeContext before walking body
		// This enables rules to correctly handle slice indexing vs MLX array indexing
		if tc := GetCurrentTypeContext(); tc != nil {
			for _, param := range n.Params {
				if param.Type != "" {
					goType := mapType(param.Type)
					registerParamType(tc, param.Name, goType)
				}
			}
		}
		if res := t.Walk(n.Body); res != nil {
			n.Body = res.(*BlockStmt)
		}
	case *FuncLit:
		if res := t.Walk(n.Body); res != nil {
			n.Body = res.(*BlockStmt)
		}
	case *TypedFuncLit:
		// Register typed function parameters in TypeContext before walking body
		if tc := GetCurrentTypeContext(); tc != nil {
			for _, param := range n.Params {
				if param.Type != "" {
					goType := mapType(param.Type)
					registerParamType(tc, param.Name, goType)
				}
			}
		}
		if res := t.Walk(n.Body); res != nil {
			n.Body = res.(*BlockStmt)
		}
	case *ArrayLit:
		for i, el := range n.Elements {
			if res := t.Walk(el); res != nil {
				n.Elements[i] = res.(Expr)
			}
		}
	case *TypedArrayLit:
		// Walk elements of typed array literals to ensure transformations are applied
		for i, el := range n.Elements {
			if res := t.Walk(el); res != nil {
				n.Elements[i] = res.(Expr)
			}
		}
	case *DictLit:
		for i, k := range n.Keys {
			if res := t.Walk(k); res != nil {
				n.Keys[i] = res.(Expr)
			}
			if res := t.Walk(n.Values[i]); res != nil {
				n.Values[i] = res.(Expr)
			}
		}
	case *MapType:
		if n.Key != nil {
			if res := t.Walk(n.Key); res != nil {
				n.Key = res.(Expr)
			}
		}
		if n.Value != nil {
			if res := t.Walk(n.Value); res != nil {
				n.Value = res.(Expr)
			}
		}
	case *TryCatchStmt:
		if n.Body != nil {
			if res := t.Walk(n.Body); res != nil {
				n.Body = res.(*BlockStmt)
			}
		}
		if n.CatchBody != nil {
			if res := t.Walk(n.CatchBody); res != nil {
				n.CatchBody = res.(*BlockStmt)
			}
		}
	case *TryExpr:
		if n.X != nil {
			if res := t.Walk(n.X); res != nil {
				n.X = res.(Expr)
			}
		}
	}

	// Call PostVisit after children have been walked
	if t.PostVisit != nil {
		node = t.PostVisit(node)
	}

	return node
}

// registerParamType registers a parameter with its type in the TypeContext.
// This is used to track closure/function parameter types for correct code generation.
func registerParamType(tc *TypeContext, name, goType string) {
	if tc == nil || name == "" {
		return
	}
	if isScalarGoType(goType) {
		tc.SetVar(name, TypeScalar)
	} else if isArrayGoType(goType) {
		tc.SetVar(name, TypeArray)
	} else if isArraySliceGoType(goType) {
		tc.SetVar(name, TypeArraySlice)
	} else if isPrimitiveSliceGoType(goType) {
		tc.SetVar(name, TypePrimitiveSlice)
		// Extract and set element type (e.g., "[]int" -> "int")
		if strings.HasPrefix(goType, "[]") {
			tc.SetElementType(name, goType[2:])
		}
	}
}
