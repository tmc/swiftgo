package ast

func GetSwiftUnsafeRules() []Rule {
	return []Rule{
		WithUnsafeBytesRule(),
		UnsafePointerTypeRule(),
		UnsafeRawPointerTypeRule(),
	}
}

// WithUnsafeBytesRule transforms x.withUnsafeBytes { ptr in ... }
// to Go: func() { ptr := unsafe.Pointer(&x[0]); ... }()
// Note: This is a best-effort translation.
func WithUnsafeBytesRule() Rule {
	return Rule{
		Name: "withUnsafeBytes",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok {
				return false
			}
			return sel.Sel.Name == "withUnsafeBytes" || sel.Sel.Name == "withUnsafeMutableBytes"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)
			receiver := sel.X

			// Extract closure
			var closure *ClosureExpr
			if len(call.Args) > 0 {
				if c, ok := call.Args[0].Value.(*ClosureExpr); ok {
					closure = c
				}
			}

			if closure == nil {
				return n
			}

			// Create new body for the IIFE
			// ptr := unsafe.Pointer(&receiver[0])
			// ... original body ...

			// For simplicity, we'll just pass receiver as argument to the closure
			// and let the user fix the unsafe pointer details if needed,
			// OR we transform the closure to take the receiver type.
			// But the instruction says "unsafe.Pointer / unsafe.Slice patterns".

			// Let's transform to:
			// func(ptr unsafe.Pointer) { ... }(unsafe.Pointer(&receiver[0]))
			// This requires importing "unsafe".

			// 1. Transform closure to FuncLit taking unsafe.Pointer
			var params []FuncParam
			if len(closure.Params) > 0 {
				params = []FuncParam{{Name: closure.Params[0].Name, Type: "unsafe.Pointer"}}
			} else {
				params = []FuncParam{{Name: "ptr", Type: "unsafe.Pointer"}}
			}

			funcLit := &TypedFuncLit{
				Params: params,
				Body:   closure.Body,
			}

			// 2. Create argument: unsafe.Pointer(&receiver[0])
			// We assume receiver is a slice-like thing.
			// &receiver[0]
			addrOf := &UnaryExpr{
				Op: "&",
				X: &SliceIndexExpr{
					X:     receiver,
					Index: &BasicLit{Kind: "INT", Value: "0"},
				},
			}

			arg := &CallExpr{
				Fun: &SelectorExpr{
					X:   &Identifier{Name: "unsafe"},
					Sel: &Identifier{Name: "Pointer"},
				},
				Args: []CallArg{{Value: addrOf}},
			}

			return &CallExpr{
				Fun:  funcLit,
				Args: []CallArg{{Value: arg}},
			}
		},
	}
}

// UnsafePointerTypeRule maps UnsafePointer<T> to unsafe.Pointer
func UnsafePointerTypeRule() Rule {
	return Rule{
		Name: "UnsafePointer Type",
		Match: func(n Node) bool {
			// Match UnsafePointer<T> (GenericInstExpr or identifier)
			id, ok := n.(*Identifier)
			return ok && (id.Name == "UnsafePointer" || id.Name == "UnsafeMutablePointer")
		},
		Apply: func(n Node) Node {
			return &SelectorExpr{
				X:   &Identifier{Name: "unsafe"},
				Sel: &Identifier{Name: "Pointer"},
			}
		},
	}
}

// UnsafeRawPointerTypeRule maps UnsafeRawPointer to unsafe.Pointer
func UnsafeRawPointerTypeRule() Rule {
	return Rule{
		Name: "UnsafeRawPointer Type",
		Match: func(n Node) bool {
			id, ok := n.(*Identifier)
			return ok && (id.Name == "UnsafeRawPointer" || id.Name == "UnsafeMutableRawPointer")
		},
		Apply: func(n Node) Node {
			return &SelectorExpr{
				X:   &Identifier{Name: "unsafe"},
				Sel: &Identifier{Name: "Pointer"},
			}
		},
	}
}
