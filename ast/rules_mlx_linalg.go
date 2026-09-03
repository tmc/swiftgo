package ast

// MLXLinalgRule transforms MLXLinalg.* calls to linalg.Must* calls
// e.g., MLXLinalg.norm(a) -> linalg.MustNormL2(a, nil, false, nil)
// e.g., MLXLinalg.qr(a) -> linalg.MustQr(a, nil)
func MLXLinalgRule() Rule {
	return Rule{
		Name: "MLXLinalg to linalg",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			return len(name) > 9 && name[:9] == "MLXLinalg"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			name := getFuncNameFromCall(call)
			method := name[10:] // Strip "MLXLinalg."

			// Map Swift method names to Go function names
			methodMap := map[string]string{
				"norm": "NormL2",
				"qr":   "Qr",
				"svd":  "Svd",
			}

			goFunc, ok := methodMap[method]
			if !ok {
				// Unknown method, capitalize first letter
				goFunc = capitalize(method)
			}

			// Build arguments based on function
			var args []CallArg
			switch method {
			case "norm":
				// Extract named arguments
				var arrayArg Expr
				var ordArg Expr
				var axisArg Expr
				var keepdimsArg Expr = &Identifier{Name: "false"}
				var streamArg Expr = &Identifier{Name: "nil"}

				for i, arg := range call.Args {
					switch arg.Label {
					case "ord":
						ordArg = arg.Value
					case "axis":
						// Single axis: wrap in []int{axis}
						axisArg = &ArrayLit{Elements: []Expr{arg.Value}}
					case "axes":
						axisArg = arg.Value
					case "keepdims", "keepDims":
						keepdimsArg = arg.Value
					case "stream":
						streamArg = transformStreamArg(arg.Value)
					case "":
						// Positional argument - first one is the array
						if i == 0 {
							arrayArg = arg.Value
						}
					default:
						// First unlabeled argument is the array
						if arrayArg == nil {
							arrayArg = arg.Value
						}
					}
				}

				if axisArg == nil {
					axisArg = &Identifier{Name: "nil"}
				}

				// Determine which norm function to use based on ord
				if ordArg != nil {
					// Check if ord is a string-like value (.fro, .nuc)
					if sel, ok := ordArg.(*SelectorExpr); ok {
						// .fro, .nuc, .infinity, -.infinity
						switch sel.Sel.Name {
						case "fro", "nuc":
							// MustNormMatrix(a, ord string, axis, keepdims, stream)
							goFunc = "NormMatrix"
							args = []CallArg{
								{Value: arrayArg},
								{Value: &BasicLit{Kind: "STRING", Value: "\"" + sel.Sel.Name + "\""}},
								{Value: axisArg},
								{Value: keepdimsArg},
								{Value: streamArg},
							}
						case "infinity":
							// MustNorm with math.Inf(1) or math.Inf(-1)
							goFunc = "Norm"
							infArg := &CallExpr{
								Fun:  ParseFuncExpr("math.Inf"),
								Args: []CallArg{{Value: &BasicLit{Kind: "INT", Value: "1"}}},
							}
							args = []CallArg{
								{Value: arrayArg},
								{Value: infArg},
								{Value: axisArg},
								{Value: keepdimsArg},
								{Value: streamArg},
							}
						default:
							// Other selector - treat as numeric
							goFunc = "Norm"
							args = []CallArg{
								{Value: arrayArg},
								{Value: ordArg},
								{Value: axisArg},
								{Value: keepdimsArg},
								{Value: streamArg},
							}
						}
					} else if unary, ok := ordArg.(*UnaryExpr); ok && unary.Op == "-" {
						// Handle -.infinity (negative infinity)
						if sel, ok := unary.X.(*SelectorExpr); ok && sel.Sel.Name == "infinity" {
							goFunc = "Norm"
							infArg := &CallExpr{
								Fun:  ParseFuncExpr("math.Inf"),
								Args: []CallArg{{Value: &BasicLit{Kind: "INT", Value: "-1"}}},
							}
							args = []CallArg{
								{Value: arrayArg},
								{Value: infArg},
								{Value: axisArg},
								{Value: keepdimsArg},
								{Value: streamArg},
							}
						} else {
							// Negative numeric ord like -1
							goFunc = "Norm"
							args = []CallArg{
								{Value: arrayArg},
								{Value: ordArg},
								{Value: axisArg},
								{Value: keepdimsArg},
								{Value: streamArg},
							}
						}
					} else {
						// Numeric ord (1, 2, -1, etc.)
						goFunc = "Norm"
						args = []CallArg{
							{Value: arrayArg},
							{Value: ordArg},
							{Value: axisArg},
							{Value: keepdimsArg},
							{Value: streamArg},
						}
					}
				} else {
					// No ord - use NormL2
					// MustNormL2(a, axis, keepdims, stream)
					args = []CallArg{
						{Value: arrayArg},
						{Value: axisArg},
						{Value: keepdimsArg},
						{Value: streamArg},
					}
				}
			case "qr":
				// linalg.MustQr(a, stream)
				// QR requires CPU - use CPUStream() as default
				var streamArg Expr = makeCPUStreamCall()
				for _, arg := range call.Args {
					if arg.Label == "stream" {
						// Transform .cpu/.gpu to ptrTo(mlx.CPUStream())/ptrTo(mlx.GPUStream())
						streamArg = transformStreamArg(arg.Value)
						break
					}
				}
				if len(call.Args) > 0 {
					args = append(args, call.Args[0]) // array
				}
				args = append(args, CallArg{Value: streamArg}) // stream
			case "svd":
				// linalg.MustSvd(a, compute_uv, stream)
				// SVD requires CPU - use CPUStream() as default
				var streamArg Expr = makeCPUStreamCall()
				for _, arg := range call.Args {
					if arg.Label == "stream" {
						streamArg = transformStreamArg(arg.Value)
						break
					}
				}
				if len(call.Args) > 0 {
					args = append(args, call.Args[0]) // array
				}
				args = append(args,
					CallArg{Value: &Identifier{Name: "true"}}, // compute_uv
					CallArg{Value: streamArg},                 // stream
				)
			default:
				// Pass through original args plus nil stream
				args = call.Args
				args = append(args, CallArg{Value: &Identifier{Name: "nil"}})
			}

			return &CallExpr{
				Fun:  ParseFuncExpr("linalg.Must" + goFunc),
				Args: args,
			}
		},
	}
}

// transformStreamArg transforms a stream argument from Swift to Go.
// .cpu -> ptrTo(mlx.CPUStream())
// .gpu -> nil (default)
// mlx.CPU -> ptrTo(mlx.CPUStream()) (after DtypeLiteralRule transformation)
// other -> as-is
func transformStreamArg(e Expr) Expr {
	// Check for implicit member expressions like .cpu (before DtypeLiteralRule)
	if sel, ok := e.(*SelectorExpr); ok && sel.X == nil {
		switch sel.Sel.Name {
		case "cpu":
			return makeCPUStreamCall()
		case "gpu":
			// GPU is the default, use nil
			return &Identifier{Name: "nil"}
		}
	}

	// Check for mlx.CPU (after DtypeLiteralRule transformation)
	if sel, ok := e.(*SelectorExpr); ok && sel.X != nil {
		if id, ok := sel.X.(*Identifier); ok && id.Name == "mlx" {
			switch sel.Sel.Name {
			case "CPU":
				return makeCPUStreamCall()
			case "GPU":
				// GPU is the default, use nil
				return &Identifier{Name: "nil"}
			}
		}
	}

	return e
}

// makeCPUStreamCall returns mlx.CPUStream()
// Note: CPUStream() already returns *Stream, so no ptrTo needed
func makeCPUStreamCall() Expr {
	return &CallExpr{
		Fun:  ParseFuncExpr("mlx.CPUStream"),
		Args: nil,
	}
}
