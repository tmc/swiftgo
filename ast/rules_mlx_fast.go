package ast

// FastSDPARule transforms MLXFast.scaledDotProductAttention to fast.SDPA
// Swift: MLXFast.scaledDotProductAttention(queries: q, keys: k, values: v, scale: scale, mask: nil, memoryEfficientThreshold: 2)
// Go: fast.SDPA(q, k, v, &fast.SDPAOptions{Scale: scale})
func FastSDPARule() Rule {
	return Rule{
		Name: "fast SDPA",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncName(call.Fun)
			return name == "MLXFast.scaledDotProductAttention" ||
				name == "fast.ScaledDotProductAttention"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)

			// Extract arguments by label
			var queries, keys, values Expr
			for _, arg := range call.Args {
				switch arg.Label {
				case "queries":
					queries = arg.Value
				case "keys":
					keys = arg.Value
				case "values":
					values = arg.Value
					// Note: scale, mask, memoryEfficientThreshold ignored
					// SDPA auto-calculates scale from head dimension
				}
			}

			// Use nil opts - SDPA auto-calculates scale from head dimension
			optsArg := &Identifier{Name: "nil"}

			return &CallExpr{
				Fun: ParseFuncExpr("fast.SDPA"),
				Args: []CallArg{
					{Value: queries},
					{Value: keys},
					{Value: values},
					{Value: optsArg},
				},
			}
		},
	}
}

// FastMetalKernelRule transforms MLXFast.metalKernel to fast.MetalKernel
// Swift: let kernel = MLXFast.metalKernel(name: "x", inputNames: ["a"], outputNames: ["out"], source: "...")
// Go: kernel := fast.MetalKernel("x", []string{"a"}, []string{"out"}, `...`)
// Note: This transforms the kernel creation; the kernel call is handled by FastMetalKernelCallRule
func FastMetalKernelRule() Rule {
	return Rule{
		Name: "fast MetalKernel creation",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncName(call.Fun)
			// Match both original Swift and already-renamed Go forms
			return name == "MLXFast.metalKernel" || name == "fast.MetalKernel"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)

			// Extract arguments by label (Swift style) or positional (Go style from FunctionRenamingRule)
			var name, source Expr
			var inputNames, outputNames []Expr

			// Check for labeled args (Swift style)
			hasLabels := false
			for _, arg := range call.Args {
				if arg.Label != "" {
					hasLabels = true
					break
				}
			}

			if hasLabels {
				// Swift style: labeled arguments
				for _, arg := range call.Args {
					switch arg.Label {
					case "name":
						name = arg.Value
					case "source":
						source = arg.Value
					case "inputNames":
						if arr, ok := arg.Value.(*ArrayLit); ok {
							inputNames = arr.Elements
						} else if arr, ok := arg.Value.(*TypedArrayLit); ok {
							inputNames = arr.Elements
						}
					case "outputNames":
						if arr, ok := arg.Value.(*ArrayLit); ok {
							outputNames = arr.Elements
						} else if arr, ok := arg.Value.(*TypedArrayLit); ok {
							outputNames = arr.Elements
						}
					}
				}
			} else if len(call.Args) >= 4 {
				// Go style from FunctionRenamingRule: positional args (name, inputNames, outputNames, source)
				name = call.Args[0].Value
				if arr, ok := call.Args[1].Value.(*ArrayLit); ok {
					inputNames = arr.Elements
				} else if arr, ok := call.Args[1].Value.(*TypedArrayLit); ok {
					inputNames = arr.Elements
				}
				if arr, ok := call.Args[2].Value.(*ArrayLit); ok {
					outputNames = arr.Elements
				} else if arr, ok := call.Args[2].Value.(*TypedArrayLit); ok {
					outputNames = arr.Elements
				}
				source = call.Args[3].Value
			} else if len(call.Args) == 4 {
				// Already in correct Go form
				return n
			}

			if name == nil || source == nil {
				return n
			}

			// Build []string{...} for inputNames
			inputNamesArr := &ArrayLit{Elements: inputNames}
			outputNamesArr := &ArrayLit{Elements: outputNames}

			// Build: fast.MetalKernel(name, []string{inputNames...}, []string{outputNames...}, source)
			return &CallExpr{
				Fun: ParseFuncExpr("fast.MetalKernel"),
				Args: []CallArg{
					{Value: name},
					{Value: inputNamesArr},
					{Value: outputNamesArr},
					{Value: source},
				},
			}
		},
	}
}

// FastMetalKernelCallRule transforms kernel invocation to kernel.Apply(...)
// Swift: kernel([a], grid: (4,1,1), threadGroup: (2,1,1), outputShapes: [[2,2]], outputDTypes: [.float32])
// Go: kernel.Apply([]*mlx.Array{a}, [3]int{4,1,1}, [3]int{2,1,1}, [][]int{{2,2}}, []mlx.Dtype{mlx.Float32})
func FastMetalKernelCallRule() Rule {
	// Helper to convert input elements to proper *mlx.Array expressions
	// Handles: MLXArray([...]) -> mlx.NewArray([...]T{...})
	//          7.3 -> mlx.NewScalar(7.3)
	//          [1,2,3] -> mlx.NewArray([]int{...})
	convertInputElement := func(e Expr) Expr {
		// Handle MLXArray(...) calls - transform them inline
		if call, ok := e.(*CallExpr); ok {
			if matchesFuncName(call.Fun, "MLXArray") && len(call.Args) >= 1 {
				// Get the argument to MLXArray
				arg := call.Args[0].Value
				// If it's an array literal, convert to typed array and wrap in NewArray
				if arr, ok := arg.(*ArrayLit); ok {
					// Determine element type
					elemType := "int"
					for _, elem := range arr.Elements {
						if lit, ok := elem.(*BasicLit); ok && lit.Kind == "FLOAT" {
							elemType = "float32"
							break
						}
					}
					typedArr := &TypedArrayLit{Type: elemType, Elements: arr.Elements}
					return &CallExpr{
						Fun:  ParseFuncExpr("mlx.NewArray"),
						Args: []CallArg{{Value: typedArr}},
					}
				}
				// If it's already a typed array
				if _, ok := arg.(*TypedArrayLit); ok {
					return &CallExpr{
						Fun:  ParseFuncExpr("mlx.NewArray"),
						Args: []CallArg{{Value: arg}},
					}
				}
			}
		}
		// Handle bare numeric literals -> mlx.NewScalar
		if lit, ok := e.(*BasicLit); ok && (lit.Kind == "INT" || lit.Kind == "FLOAT") {
			return &CallExpr{
				Fun:  ParseFuncExpr("mlx.NewScalar"),
				Args: []CallArg{{Value: lit}},
			}
		}
		// Handle negative literals
		if unary, ok := e.(*UnaryExpr); ok && unary.Op == "-" {
			if lit, ok := unary.X.(*BasicLit); ok && (lit.Kind == "INT" || lit.Kind == "FLOAT") {
				return &CallExpr{
					Fun:  ParseFuncExpr("mlx.NewScalar"),
					Args: []CallArg{{Value: unary}},
				}
			}
		}
		// Handle bare array literals -> mlx.NewArray
		if arr, ok := e.(*ArrayLit); ok {
			elemType := "int"
			for _, elem := range arr.Elements {
				if lit, ok := elem.(*BasicLit); ok && lit.Kind == "FLOAT" {
					elemType = "float32"
					break
				}
			}
			typedArr := &TypedArrayLit{Type: elemType, Elements: arr.Elements}
			return &CallExpr{
				Fun:  ParseFuncExpr("mlx.NewArray"),
				Args: []CallArg{{Value: typedArr}},
			}
		}
		// Return as-is (identifiers, already-transformed expressions)
		return e
	}

	return Rule{
		Name: "fast MetalKernel call",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			// Match calls where function is an identifier (kernel variable) and has grid:/threadGroup: labels
			if _, ok := call.Fun.(*Identifier); !ok {
				return false
			}
			for _, arg := range call.Args {
				if arg.Label == "grid" || arg.Label == "threadGroup" {
					return true
				}
			}
			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			kernelVar := call.Fun

			// Extract arguments
			var inputs []Expr
			var grid, threadGroup Expr
			var outputShapes, outputDTypes []Expr
			var templateArgs []Expr // Array of tuples like ("name", value)

			for _, arg := range call.Args {
				switch arg.Label {
				case "":
					// First unlabeled arg is the inputs array
					if arr, ok := arg.Value.(*ArrayLit); ok {
						inputs = arr.Elements
					} else if arr, ok := arg.Value.(*TypedArrayLit); ok {
						inputs = arr.Elements
					}
				case "grid":
					grid = arg.Value
				case "threadGroup":
					threadGroup = arg.Value
				case "outputShapes":
					if arr, ok := arg.Value.(*ArrayLit); ok {
						outputShapes = arr.Elements
					} else if arr, ok := arg.Value.(*TypedArrayLit); ok {
						outputShapes = arr.Elements
					}
				case "outputDTypes":
					if arr, ok := arg.Value.(*ArrayLit); ok {
						outputDTypes = arr.Elements
					} else if arr, ok := arg.Value.(*TypedArrayLit); ok {
						outputDTypes = arr.Elements
					}
				case "template":
					// template: [("e", true), ("f", 3), ("T", DType.float16)]
					if arr, ok := arg.Value.(*ArrayLit); ok {
						templateArgs = arr.Elements
					} else if arr, ok := arg.Value.(*TypedArrayLit); ok {
						templateArgs = arr.Elements
					}
				}
			}

			// Build []*mlx.Array{inputs...} - convert each input element
			convertedInputs := make([]Expr, len(inputs))
			for i, input := range inputs {
				convertedInputs[i] = convertInputElement(input)
			}
			inputsArr := &CompositeLit{
				Type: ParseFuncExpr("[]*mlx.Array"),
				Elts: convertedInputs,
			}

			// Build [3]int{x,y,z} for grid
			gridArr := &CompositeLit{
				Type: ParseFuncExpr("[3]int"),
				Elts: nil,
			}
			if grid != nil {
				gridArgs := extractTupleArgs(grid)
				for _, arg := range gridArgs {
					gridArr.Elts = append(gridArr.Elts, arg.Value)
				}
			}
			// Pad to 3 elements if needed
			for len(gridArr.Elts) < 3 {
				gridArr.Elts = append(gridArr.Elts, &BasicLit{Kind: "INT", Value: "1"})
			}

			// Build [3]int{x,y,z} for threadGroup
			threadGroupArr := &CompositeLit{
				Type: ParseFuncExpr("[3]int"),
				Elts: nil,
			}
			if threadGroup != nil {
				tgArgs := extractTupleArgs(threadGroup)
				for _, arg := range tgArgs {
					threadGroupArr.Elts = append(threadGroupArr.Elts, arg.Value)
				}
			}
			// Pad to 3 elements if needed
			for len(threadGroupArr.Elts) < 3 {
				threadGroupArr.Elts = append(threadGroupArr.Elts, &BasicLit{Kind: "INT", Value: "1"})
			}

			// Build [][]int{shapes...}
			outputShapesArr := &CompositeLit{
				Type: ParseFuncExpr("[][]int"),
				Elts: outputShapes,
			}

			// Build []mlx.Dtype{dtypes...} - convert Swift dtype literals to Go
			convertedDTypes := make([]Expr, len(outputDTypes))
			for i, dtype := range outputDTypes {
				convertedDTypes[i] = convertDtypeExpr(dtype)
			}
			outputDTypesArr := &CompositeLit{
				Type: ParseFuncExpr("[]mlx.Dtype"),
				Elts: convertedDTypes,
			}

			// If there are template args, use ApplyWithTemplate
			if len(templateArgs) > 0 {
				// Build []fast.TemplateArg{...}
				// Convert each tuple ("name", value) to appropriate fast.TemplateXxx() call
				// Swift tuples (a, b) are parsed as ArrayLit{Elements: [a, b]}
				convertedTemplateArgs := make([]Expr, len(templateArgs))
				for i, targ := range templateArgs {
					// Each targ is an ArrayLit with 2 elements: ("name", value)
					// Parser converts Swift tuples (a, b) to ArrayLit
					var nameExpr, valueExpr Expr

					if arr, ok := targ.(*ArrayLit); ok && len(arr.Elements) >= 2 {
						nameExpr = arr.Elements[0]
						valueExpr = arr.Elements[1]
					} else {
						// Fallback - keep original
						convertedTemplateArgs[i] = targ
						continue
					}

					// Get the name string from the literal
					var name string
					if lit, ok := nameExpr.(*BasicLit); ok && lit.Kind == "STRING" {
						name = lit.Value // includes quotes
					}

					// Determine the type and create the appropriate helper call
					var helperCall *CallExpr
					switch v := valueExpr.(type) {
					case *BasicLit:
						if v.Kind == "INT" {
							helperCall = &CallExpr{
								Fun:  ParseFuncExpr("fast.Int"),
								Args: []CallArg{{Value: &BasicLit{Kind: "STRING", Value: name}}, {Value: v}},
							}
						} else if v.Kind == "FLOAT" {
							// Floats are passed as int (will be converted)
							helperCall = &CallExpr{
								Fun:  ParseFuncExpr("fast.Int"),
								Args: []CallArg{{Value: &BasicLit{Kind: "STRING", Value: name}}, {Value: v}},
							}
						}
					case *Identifier:
						if v.Name == "true" || v.Name == "false" {
							helperCall = &CallExpr{
								Fun:  ParseFuncExpr("fast.Bool"),
								Args: []CallArg{{Value: &BasicLit{Kind: "STRING", Value: name}}, {Value: v}},
							}
						}
					case *SelectorExpr:
						// DType.float16 or .float16
						dtype := convertDtypeExpr(v)
						helperCall = &CallExpr{
							Fun:  ParseFuncExpr("fast.Dtype"),
							Args: []CallArg{{Value: &BasicLit{Kind: "STRING", Value: name}}, {Value: dtype}},
						}
					}

					if helperCall != nil {
						convertedTemplateArgs[i] = helperCall
					} else {
						// Fallback - shouldn't happen
						convertedTemplateArgs[i] = targ
					}
				}

				// Build variadic args for ApplyWithTemplate with nice formatting
				args := []CallArg{
					{Value: inputsArr, Newline: true, Comment: "inputs"},
					{Value: gridArr, Newline: true, Comment: "grid"},
					{Value: threadGroupArr, Newline: true, Comment: "threadGroup"},
					{Value: outputShapesArr, Newline: true, Comment: "outputShapes"},
					{Value: outputDTypesArr, Newline: true, Comment: "outputDtypes"},
				}
				for _, targ := range convertedTemplateArgs {
					args = append(args, CallArg{Value: targ, Newline: true})
				}

				return &CallExpr{
					Fun: &SelectorExpr{
						X:   kernelVar,
						Sel: &Identifier{Name: "ApplyWithTemplate"},
					},
					Args: args,
				}
			}

			// Build: kernel.Apply(inputs, grid, threadGroup, outputShapes, outputDtypes)
			return &CallExpr{
				Fun: &SelectorExpr{
					X:   kernelVar,
					Sel: &Identifier{Name: "Apply"},
				},
				Args: []CallArg{
					{Value: inputsArr, Newline: true, Comment: "inputs"},
					{Value: gridArr, Newline: true, Comment: "grid"},
					{Value: threadGroupArr, Newline: true, Comment: "threadGroup"},
					{Value: outputShapesArr, Newline: true, Comment: "outputShapes"},
					{Value: outputDTypesArr, Newline: true, Comment: "outputDtypes"},
				},
			}
		},
	}
}

// convertDtypeExpr converts Swift dtype expressions to Go mlx.Dtype constants
// Examples: .float32 -> mlx.Float32, DType.int32 -> mlx.Int32
func convertDtypeExpr(expr Expr) Expr {
	if sel, ok := expr.(*SelectorExpr); ok {
		name := sel.Sel.Name
		// Handle both .float32 (implicit member) and DType.float32 (explicit)
		// Convert Swift-style lowercase to Go-style mixed case
		dtypeMap := map[string]string{
			"float32":  "Float32",
			"float16":  "Float16",
			"bfloat16": "Bfloat16",
			"int32":    "Int32",
			"int64":    "Int64",
			"int8":     "Int8",
			"int16":    "Int16",
			"uint8":    "Uint8",
			"uint16":   "Uint16",
			"uint32":   "Uint32",
			"uint64":   "Uint64",
			"bool":     "Bool",
			// Also handle already-capitalized forms
			"Float32":  "Float32",
			"Float16":  "Float16",
			"Bfloat16": "Bfloat16",
			"Int32":    "Int32",
			"Int64":    "Int64",
			"Int8":     "Int8",
			"Int16":    "Int16",
			"Uint8":    "Uint8",
			"Uint16":   "Uint16",
			"Uint32":   "Uint32",
			"Uint64":   "Uint64",
			"Bool":     "Bool",
		}
		if goName, ok := dtypeMap[name]; ok {
			return &SelectorExpr{
				X:   &Identifier{Name: "mlx"},
				Sel: &Identifier{Name: goName},
			}
		}
	}
	// Return as-is if already in correct form or unknown
	return expr
}

// extractTupleArgs extracts elements from a tuple/array literal as CallArgs
func extractTupleArgs(expr Expr) []CallArg {
	var elements []Expr
	if arr, ok := expr.(*ArrayLit); ok {
		elements = arr.Elements
	} else if arr, ok := expr.(*TypedArrayLit); ok {
		elements = arr.Elements
	} else if paren, ok := expr.(*ParenExpr); ok {
		// Single element in parens
		elements = []Expr{paren.X}
	}

	args := make([]CallArg, len(elements))
	for i, el := range elements {
		args[i] = CallArg{Value: el}
	}
	return args
}
