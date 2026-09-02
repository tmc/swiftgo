package ast

func GetSwiftErrorRules() []Rule {
	return []Rule{
		ThrowsWrapperRule(), // Handle malformed throws(func(){...}) from parser failures
		WithErrorRule(),
	}
}

// ThrowsWrapperRule handles malformed `throws(func() {...})` patterns.
// These occur when the parser fails to properly parse Swift function modifiers.
// Swift: func foo() throws { body }
// Malformed Go: throws(func() { body })
// Fixed Go: func() { body }() (immediately invoked, or just extract body as statements)
func ThrowsWrapperRule() Rule {
	return Rule{
		Name: "throws wrapper cleanup",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			// Match throws(func() {...}) or throws(func() T {...})
			id, ok := call.Fun.(*Identifier)
			if !ok || id.Name != "throws" {
				return false
			}
			// Check if the single argument is a function literal
			if len(call.Args) != 1 {
				return false
			}
			_, isClosureExpr := call.Args[0].Value.(*ClosureExpr)
			_, isFuncLit := call.Args[0].Value.(*FuncLit)
			_, isTypedFuncLit := call.Args[0].Value.(*TypedFuncLit)
			return isClosureExpr || isFuncLit || isTypedFuncLit
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			arg := call.Args[0].Value

			// Extract the function body and return as an immediately invoked function
			// This makes the code syntactically valid (can be executed)
			switch v := arg.(type) {
			case *ClosureExpr:
				if v.Body == nil {
					return n
				}
				// Convert to immediately invoked function
				return &CallExpr{
					Fun:  &FuncLit{Body: v.Body},
					Args: []CallArg{},
				}
			case *FuncLit:
				if v.Body == nil {
					return n
				}
				return &CallExpr{
					Fun:  v,
					Args: []CallArg{},
				}
			case *TypedFuncLit:
				if v.Body == nil {
					return n
				}
				// Convert typed func to invoked func literal (ignore return type for now)
				return &CallExpr{
					Fun:  &FuncLit{Body: v.Body},
					Args: []CallArg{},
				}
			}
			return n
		},
	}
}

// WithErrorRule transforms withError(func(error) { ... }) to use *BoxedError type.
// Swift: withError { error in ... }
// Go (generated): withError(func(error interface{}) { ... }) -> withError(func(error *BoxedError) { ... })
func WithErrorRule() Rule {
	return Rule{
		Name: "withError closure type",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			// match withError(...)
			return matchesFuncName(call.Fun, "withError")
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			// Look for closure argument
			for i, arg := range call.Args {
				if closure, ok := arg.Value.(*ClosureExpr); ok {
					// Convert to TypedFuncLit
					var params []FuncParam
					for _, p := range closure.Params {
						params = append(params, FuncParam{Name: p.Name, Type: "interface{}"})
					}
					if len(params) > 0 {
						params[0].Type = "*BoxedError"
					}
					call.Args[i].Value = &TypedFuncLit{
						Params: params,
						Body:   closure.Body,
					}
				} else if funcLit, ok := arg.Value.(*FuncLit); ok {
					// Convert to TypedFuncLit
					var params []FuncParam
					for _, p := range funcLit.Params {
						params = append(params, FuncParam{Name: p.Name, Type: "interface{}"})
					}
					if len(params) > 0 {
						params[0].Type = "*BoxedError"
					}
					call.Args[i].Value = &TypedFuncLit{
						Params: params,
						Body:   funcLit.Body,
					}
				}
			}
			return call
		},
	}
}
