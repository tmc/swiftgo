package ast

func GetSwiftAsyncRules() []Rule {
	return []Rule{
		TaskToGoroutineRule(),
		AwaitRule(),
	}
}

// TaskToGoroutineRule transforms Swift Task { } to Go goroutines.
// Swift: Task { ... } -> Go: go func() { ... }()
func TaskToGoroutineRule() Rule {
	return Rule{
		Name: "Task to goroutine",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			id, ok := call.Fun.(*Identifier)
			if !ok {
				return false
			}
			if id.Name != "Task" {
				return false
			}
			if len(call.Args) != 1 {
				return false
			}
			_, ok = call.Args[0].Value.(*ClosureExpr)
			return ok
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			closure := call.Args[0].Value.(*ClosureExpr)

			return &GoStmt{
				Call: &CallExpr{
					Fun: &FuncLit{
						Params: nil,
						Body:   closure.Body,
					},
					Args: nil,
				},
			}
		},
	}
}

// AwaitRule removes the await keyword, assuming synchronous execution in Go
// or that the function being called handles synchronization.
// Swift: await foo() -> Go: foo()
func AwaitRule() Rule {
	return Rule{
		Name: "Await removal",
		Match: func(n Node) bool {
			unary, ok := n.(*UnaryExpr)
			return ok && unary.Op == "await"
		},
		Apply: func(n Node) Node {
			unary := n.(*UnaryExpr)
			return unary.X
		},
	}
}
