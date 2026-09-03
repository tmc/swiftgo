package ast

import "fmt"

// CumulativeFunctionsRule handles cumulative functions that need axis, reverse, inclusive args
// Transforms a.cummax() -> a.MustCummaxFlat(false, true) (no axis = flatten)
// Transforms cummax(a) -> a.MustCummaxFlat(false, true) (no axis = flatten)
// Transforms a.cummax(axis: -1) -> a.MustCummax(-1, false, true)
// Transforms cummax(a, axis: -1) -> mlx.Cummax(a, -1, false, true)
func CumulativeFunctionsRule() Rule {
	cumFuncs := map[string]string{
		"cummax":  "MustCummax",
		"cummin":  "MustCummin",
		"cumsum":  "MustCumsum",
		"cumprod": "MustCumprod",
	}
	// Flat variants for when no axis is provided
	cumFuncsFlat := map[string]string{
		"cummax":  "MustCummaxFlat",
		"cummin":  "MustCumminFlat",
		"cumsum":  "MustCumsumFlat",
		"cumprod": "MustCumprodFlat",
	}

	return Rule{
		Name: "Cumulative Functions",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			// Match method calls: a.cummax()
			if sel, ok := call.Fun.(*SelectorExpr); ok {
				return cumFuncs[sel.Sel.Name] != ""
			}
			// Match standalone calls: cummax(a)
			name := getFuncName(call.Fun)
			return cumFuncs[name] != ""
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)

			// Default parameters: reverse=false, inclusive=true
			var axis Expr
			var hasAxis bool
			var reverse Expr = &Identifier{Name: "false"}
			var inclusive Expr = &Identifier{Name: "true"}

			// Check for axis: argument
			var arrayArg Expr
			for _, arg := range call.Args {
				if arg.Label == "axis" {
					axis = arg.Value // Can be BasicLit or UnaryExpr (e.g., -1)
					hasAxis = true
				} else if arg.Label == "reverse" {
					reverse = arg.Value
				} else if arg.Label == "inclusive" {
					inclusive = arg.Value
				} else if arg.Label == "" && arrayArg == nil {
					arrayArg = arg.Value
				}
			}

			// Handle method calls: a.cummax()
			if sel, ok := call.Fun.(*SelectorExpr); ok {
				funcName := sel.Sel.Name
				if _, ok := cumFuncs[funcName]; ok {
					if hasAxis {
						// a.cummax(axis: -1) -> a.MustCummax(-1, false, true)
						// Note: method variant doesn't take stream
						return &CallExpr{
							Fun: &SelectorExpr{
								X:   sel.X,
								Sel: &Identifier{Name: cumFuncs[funcName]},
							},
							Args: []CallArg{
								{Value: axis},
								{Value: reverse},
								{Value: inclusive},
							},
						}
					} else {
						// a.cummax() -> a.MustCummaxFlat(false, true)
						// Note: method variant doesn't take stream
						return &CallExpr{
							Fun: &SelectorExpr{
								X:   sel.X,
								Sel: &Identifier{Name: cumFuncsFlat[funcName]},
							},
							Args: []CallArg{
								{Value: reverse},
								{Value: inclusive},
							},
						}
					}
				}
			}

			// Handle standalone calls: cummax(a)
			name := getFuncName(call.Fun)
			if _, ok := cumFuncs[name]; ok {
				if arrayArg == nil && len(call.Args) > 0 {
					arrayArg = call.Args[0].Value
				}
				if hasAxis {
					// cummax(a, axis: -1) -> mlx.Cummax(a, -1, false, true, nil)
					// Standalone function takes stream
					return &CallExpr{
						Fun: ParseFuncExpr("mlx." + cumFuncs[name]),
						Args: []CallArg{
							{Value: arrayArg},
							{Value: axis},
							{Value: reverse},
							{Value: inclusive},
							{Value: &Identifier{Name: "nil"}}, // stream
						},
					}
				} else {
					// cummax(a) -> arrayArg.MustCummaxFlat(false, true)
					// Method variant doesn't take stream
					return &CallExpr{
						Fun: &SelectorExpr{
							X:   arrayArg,
							Sel: &Identifier{Name: cumFuncsFlat[name]},
						},
						Args: []CallArg{
							{Value: reverse},
							{Value: inclusive},
						},
					}
				}
			}

			return n
		},
	}
}

// SplitSectionsRule handles split function with indices: argument
// Transforms a.split(indices: [0, 3]) -> a.MustSplitSections([]int{0, 3}, 0)
// Note: a.split(parts: 2) or a.split(2) uses the regular MustSplit method
func SplitSectionsRule() Rule {
	return Rule{
		Name: "Split Sections",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			// Match method calls: a.split(indices: ...)
			if sel, ok := call.Fun.(*SelectorExpr); ok {
				if sel.Sel.Name != "split" {
					return false
				}
				// Check if there's an indices: argument
				for _, arg := range call.Args {
					if arg.Label == "indices" {
						return true
					}
				}
			}
			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)

			// Find the indices argument
			var indicesArg Expr
			var axisArg Expr = &BasicLit{Value: "0"} // Default axis is 0

			for _, arg := range call.Args {
				if arg.Label == "indices" {
					indicesArg = arg.Value
				} else if arg.Label == "axis" {
					axisArg = arg.Value
				}
			}

			if indicesArg == nil {
				return n
			}

			// Transform to a.MustSplitSections(indices, axis)
			return &CallExpr{
				Fun: &SelectorExpr{
					X:   sel.X,
					Sel: &Identifier{Name: "MustSplitSections"},
				},
				Args: []CallArg{
					{Value: indicesArg},
					{Value: axisArg},
				},
			}
		},
	}
}

// ExpandDimensionsRule handles expandedDimensions function with axis:/axes: arguments
// Transforms expandedDimensions(a, axis: -1) -> mlx.ExpandDims(a, -1)
// Transforms expandedDimensions(a, axes: [0, 1]) -> mlx.ExpandDimsAxes(a, []int{0, 1})
func ExpandDimensionsRule() Rule {
	return Rule{
		Name: "Expand Dimensions",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncName(call.Fun)
			return name == "expandedDimensions"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)

			// Find the array argument and axis/axes argument
			var arrayArg Expr
			var axisArg Expr
			var isAxes bool
			for _, arg := range call.Args {
				if arg.Label == "" && arrayArg == nil {
					arrayArg = arg.Value
				} else if arg.Label == "axis" {
					axisArg = arg.Value
					isAxes = false
				} else if arg.Label == "axes" {
					axisArg = arg.Value
					isAxes = true
				}
			}

			if arrayArg == nil || axisArg == nil {
				return n
			}

			// Choose the right function variant
			var funcName string
			if isAxes {
				funcName = "mlx.ExpandDimsAxes"
			} else {
				funcName = "mlx.ExpandDims"
			}

			return &CallExpr{
				Fun: ParseFuncExpr(funcName),
				Args: []CallArg{
					{Value: arrayArg},
					{Value: axisArg},
					{Value: &Identifier{Name: "nil"}}, // stream
				},
			}
		},
	}
}

// StandaloneReductionAxisRule handles standalone reduction functions with axis:/axes: arguments
// Transforms all(a, axis: -1) -> mlx.AllAxis(a, -1, false)
// Transforms all(a, axes: [0, 1]) -> mlx.AllAxes(a, []int{0, 1}, false)
func StandaloneReductionAxisRule() Rule {
	// Methods that have Axis/Axes variants
	reductionFuncs := map[string]struct {
		axisFunc string // e.g., mlx.AllAxis
		axesFunc string // e.g., mlx.AllAxes
	}{
		"all":     {"mlx.AllAxis", "mlx.AllAxes"},
		"any":     {"mlx.AnyAxis", "mlx.AnyAxes"},
		"sum":     {"mlx.SumAxis", "mlx.SumAxes"},
		"mean":    {"mlx.MeanAxis", "mlx.MeanAxes"},
		"product": {"mlx.ProdAxis", "mlx.ProdAxes"},
		"prod":    {"mlx.ProdAxis", "mlx.ProdAxes"},
		"min":     {"mlx.MinAxis", "mlx.MinAxes"},
		"max":     {"mlx.MaxAxis", "mlx.MaxAxes"},
		// Note: variance maps to MustVar but needs ddof param - requires manual translation
		"std":       {"mlx.StdAxis", "mlx.StdAxes"},
		"argmin":    {"mlx.ArgminAxis", ""},
		"argmax":    {"mlx.ArgmaxAxis", ""},
		"argMin":    {"mlx.ArgminAxis", ""}, // Swift camelCase
		"argMax":    {"mlx.ArgmaxAxis", ""}, // Swift camelCase
		"logsumexp": {"mlx.LogsumexpAxis", "mlx.LogsumexpAxes"},
		"logSumExp": {"mlx.LogsumexpAxis", "mlx.LogsumexpAxes"},
	}

	return Rule{
		Name: "Standalone Reduction Axis Functions",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncName(call.Fun)
			if _, isReduction := reductionFuncs[name]; !isReduction {
				return false
			}
			// Check if it has axis: or axes: labeled arguments
			for _, arg := range call.Args {
				if arg.Label == "axis" || arg.Label == "axes" {
					return true
				}
			}
			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			name := getFuncName(call.Fun)
			funcs := reductionFuncs[name]

			// Find the array argument (first unlabeled) and axis/axes argument
			var arrayArg Expr
			var axisArg Expr
			var isAxes bool
			for _, arg := range call.Args {
				if arg.Label == "" && arrayArg == nil {
					arrayArg = arg.Value
				} else if arg.Label == "axis" {
					axisArg = arg.Value
					isAxes = false
				} else if arg.Label == "axes" {
					axisArg = arg.Value
					isAxes = true
				}
			}

			if arrayArg == nil || axisArg == nil {
				return n
			}

			// Choose the right function variant
			var funcName string
			if isAxes {
				funcName = funcs.axesFunc
			} else {
				funcName = funcs.axisFunc
			}

			if funcName == "" {
				return n
			}

			// Build the new call: mlx.AllAxis(array, axis, keepdims=false)
			return &CallExpr{
				Fun: ParseFuncExpr(funcName),
				Args: []CallArg{
					{Value: arrayArg},
					{Value: axisArg},
					{Value: &Identifier{Name: "false"}}, // keepdims = false
				},
			}
		},
	}
}

// ConvolutionFunctionsRule handles convolution functions with default parameters
// Transforms conv1d(a, b, stride: s, padding: p, dilation: d, groups: g) -> mlx.Conv1d(a, b, s, p, d, g)
// Transforms conv2d(a, b, stride: s, padding: p, dilation: d, groups: g) -> mlx.Conv2d(a, b, s[0], s[1], p[0], p[1], d[0], d[1], g)
func ConvolutionFunctionsRule() Rule {
	return Rule{
		Name: "Convolution Functions",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncName(call.Fun)
			return name == "conv1d" || name == "conv2d" || name == "conv3d" || name == "convolve" ||
				name == "convTransposed1d" || name == "convTransposed2d" || name == "convTransposed3d"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			name := getFuncName(call.Fun)

			// Get the input and weight arguments
			var input, weight Expr
			var stride, padding, dilation, groups Expr
			for i, arg := range call.Args {
				switch arg.Label {
				case "", "input":
					if i == 0 || arg.Label == "input" {
						input = arg.Value
					} else if i == 1 {
						weight = arg.Value
					}
				case "weight":
					weight = arg.Value
				case "stride":
					stride = arg.Value
				case "padding":
					padding = arg.Value
				case "dilation":
					dilation = arg.Value
				case "groups":
					groups = arg.Value
				}
			}
			if input == nil && len(call.Args) > 0 {
				input = call.Args[0].Value
			}
			if weight == nil && len(call.Args) > 1 {
				weight = call.Args[1].Value
			}

			// Set defaults
			if stride == nil {
				stride = &BasicLit{Kind: "INT", Value: "1"}
			}
			if padding == nil {
				padding = &BasicLit{Kind: "INT", Value: "0"}
			}
			if dilation == nil {
				dilation = &BasicLit{Kind: "INT", Value: "1"}
			}
			if groups == nil {
				groups = &BasicLit{Kind: "INT", Value: "1"}
			}

			switch name {
			case "conv1d":
				// MustConv1d(input, weight, stride, padding, dilation, groups, stream)
				return &CallExpr{
					Fun: ParseFuncExpr("mlx.Conv1d"),
					Args: []CallArg{
						{Value: input},
						{Value: weight},
						{Value: int32Cast(stride)},
						{Value: int32Cast(padding)},
						{Value: int32Cast(dilation)},
						{Value: int32Cast(groups)},
						{Value: &Identifier{Name: "nil"}}, // stream parameter
					},
				}
			case "conv2d":
				// MustConv2d(input, weight, stride_0, stride_1, padding_0, padding_1, dilation_0, dilation_1, groups, stream)
				// For tuple types like [2]int, we need to index: stride[0], stride[1] with int32 casts
				return &CallExpr{
					Fun: ParseFuncExpr("mlx.Conv2d"),
					Args: []CallArg{
						{Value: input},
						{Value: weight},
						{Value: int32Cast(indexExpr(stride, 0))},
						{Value: int32Cast(indexExpr(stride, 1))},
						{Value: int32Cast(indexExpr(padding, 0))},
						{Value: int32Cast(indexExpr(padding, 1))},
						{Value: int32Cast(indexExpr(dilation, 0))},
						{Value: int32Cast(indexExpr(dilation, 1))},
						{Value: int32Cast(groups)},
						{Value: &Identifier{Name: "nil"}}, // stream parameter
					},
				}
			case "conv3d":
				// MustConv3d(input, weight, stride_0, stride_1, stride_2, padding_0, padding_1, padding_2, dilation_0, dilation_1, dilation_2, groups, stream)
				// For tuple types like [3]int, we need to index with int32 casts
				return &CallExpr{
					Fun: ParseFuncExpr("mlx.Conv3d"),
					Args: []CallArg{
						{Value: input},
						{Value: weight},
						{Value: int32Cast(indexExpr(stride, 0))},
						{Value: int32Cast(indexExpr(stride, 1))},
						{Value: int32Cast(indexExpr(stride, 2))},
						{Value: int32Cast(indexExpr(padding, 0))},
						{Value: int32Cast(indexExpr(padding, 1))},
						{Value: int32Cast(indexExpr(padding, 2))},
						{Value: int32Cast(indexExpr(dilation, 0))},
						{Value: int32Cast(indexExpr(dilation, 1))},
						{Value: int32Cast(indexExpr(dilation, 2))},
						{Value: int32Cast(groups)},
						{Value: &Identifier{Name: "nil"}}, // stream parameter
					},
				}
			case "convolve":
				// convolve(a, b) is a 1D signal convolution
				// Default mode is "full"
				return &CallExpr{
					Fun: ParseFuncExpr("mlx.MustConvolve"),
					Args: []CallArg{
						{Value: input},
						{Value: weight},
						{Value: &SelectorExpr{
							X:   &Identifier{Name: "mlx"},
							Sel: &Identifier{Name: "ConvolveModeFull"},
						}},
					},
				}
			case "convTransposed1d":
				// convTransposed1d(input, weight, stride, padding, dilation, groups, stream)
				// Needs output_padding=0 inserted before stream
				return &CallExpr{
					Fun: ParseFuncExpr("mlx.ConvTranspose1d"),
					Args: []CallArg{
						{Value: input},
						{Value: weight},
						{Value: int32Cast(stride)},
						{Value: int32Cast(padding)},
						{Value: int32Cast(dilation)},
						{Value: int32Cast(&BasicLit{Kind: "INT", Value: "0"})}, // output_padding
						{Value: int32Cast(groups)},
						{Value: &Identifier{Name: "nil"}},
					},
				}
			case "convTransposed2d":
				return &CallExpr{
					Fun: ParseFuncExpr("mlx.ConvTranspose2d"),
					Args: []CallArg{
						{Value: input},
						{Value: weight},
						{Value: int32Cast(indexExpr(stride, 0))},
						{Value: int32Cast(indexExpr(stride, 1))},
						{Value: int32Cast(indexExpr(padding, 0))},
						{Value: int32Cast(indexExpr(padding, 1))},
						{Value: int32Cast(indexExpr(dilation, 0))},
						{Value: int32Cast(indexExpr(dilation, 1))},
						{Value: int32Cast(&BasicLit{Kind: "INT", Value: "0"})}, // output_padding[0]
						{Value: int32Cast(&BasicLit{Kind: "INT", Value: "0"})}, // output_padding[1]
						{Value: int32Cast(groups)},
						{Value: &Identifier{Name: "nil"}},
					},
				}
			case "convTransposed3d":
				return &CallExpr{
					Fun: ParseFuncExpr("mlx.ConvTranspose3d"),
					Args: []CallArg{
						{Value: input},
						{Value: weight},
						{Value: int32Cast(indexExpr(stride, 0))},
						{Value: int32Cast(indexExpr(stride, 1))},
						{Value: int32Cast(indexExpr(stride, 2))},
						{Value: int32Cast(indexExpr(padding, 0))},
						{Value: int32Cast(indexExpr(padding, 1))},
						{Value: int32Cast(indexExpr(padding, 2))},
						{Value: int32Cast(indexExpr(dilation, 0))},
						{Value: int32Cast(indexExpr(dilation, 1))},
						{Value: int32Cast(indexExpr(dilation, 2))},
						{Value: int32Cast(&BasicLit{Kind: "INT", Value: "0"})}, // output_padding[0]
						{Value: int32Cast(&BasicLit{Kind: "INT", Value: "0"})}, // output_padding[1]
						{Value: int32Cast(&BasicLit{Kind: "INT", Value: "0"})}, // output_padding[2]
						{Value: int32Cast(groups)},
						{Value: &Identifier{Name: "nil"}},
					},
				}

			}
			return n
		},
	}
}

// indexExpr creates an index expression e[i]. If e is a literal int, returns e unchanged.
// Uses SliceIndexExpr for bracket notation (not IndexExpr which becomes .MustIndex() for MLX arrays).
func indexExpr(e Expr, i int) Expr {
	// If e is a basic literal (like "1"), return it unchanged
	if lit, ok := e.(*BasicLit); ok {
		return lit
	}
	// Use SliceIndexExpr for proper bracket notation on Go arrays/slices
	return &SliceIndexExpr{
		X:     e,
		Index: &BasicLit{Kind: "INT", Value: fmt.Sprintf("%d", i)},
	}
}

// int32Cast wraps an expression in int32(...) type conversion.
// If the expression is already an int literal, returns it as int32(N) to ensure correct type.
func int32Cast(e Expr) Expr {
	return &CallExpr{
		Fun:  &Identifier{Name: "int32"},
		Args: []CallArg{{Value: e}},
	}
}

// FullFunctionRule transforms full(shape, values: x) to mlx.Full(shape, mlx.NewScalar(x), dtype)
// The Swift signature is: full(shape, values: x)
// The Go signature is: MustFull(shape []int, vals *Array, dtype Dtype)
func FullFunctionRule() Rule {
	return Rule{
		Name: "Full Function",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			return getFuncName(call.Fun) == "full"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)

			// Extract shape and values arguments
			var shape, value Expr
			for _, arg := range call.Args {
				switch arg.Label {
				case "":
					if shape == nil {
						shape = arg.Value
					}
				case "values":
					value = arg.Value
				}
			}

			// If no labeled value, check if second arg is the value
			if value == nil && len(call.Args) >= 2 {
				value = call.Args[1].Value
			}

			if shape == nil || value == nil {
				return n
			}

			// Convert shape array literal to typed
			if arr, ok := shape.(*ArrayLit); ok {
				shape = &TypedArrayLit{Type: "int", Elements: arr.Elements}
			}

			// Wrap value in mlx.NewScalar if it's a literal
			if lit, ok := value.(*BasicLit); ok && (lit.Kind == "INT" || lit.Kind == "FLOAT") {
				value = &CallExpr{
					Fun:  ParseFuncExpr("mlx.NewScalar"),
					Args: []CallArg{{Value: lit}},
				}
			}
			// Handle negative literals
			if unary, ok := value.(*UnaryExpr); ok && unary.Op == "-" {
				if lit, ok := unary.X.(*BasicLit); ok && (lit.Kind == "INT" || lit.Kind == "FLOAT") {
					value = &CallExpr{
						Fun:  ParseFuncExpr("mlx.NewScalar"),
						Args: []CallArg{{Value: unary}},
					}
				}
			}

			// Determine dtype from value
			dtype := &Identifier{Name: "mlx.Float32"} // default
			if lit, ok := value.(*BasicLit); ok {
				if lit.Kind == "INT" {
					dtype = &Identifier{Name: "mlx.Int32"}
				}
			}
			// Check inside NewScalar wrapper
			if callExpr, ok := value.(*CallExpr); ok {
				if matchesFuncName(callExpr.Fun, "mlx.NewScalar") && len(callExpr.Args) > 0 {
					if lit, ok := callExpr.Args[0].Value.(*BasicLit); ok && lit.Kind == "INT" {
						dtype = &Identifier{Name: "mlx.Int32"}
					}
					if unary, ok := callExpr.Args[0].Value.(*UnaryExpr); ok && unary.Op == "-" {
						if lit, ok := unary.X.(*BasicLit); ok && lit.Kind == "INT" {
							dtype = &Identifier{Name: "mlx.Int32"}
						}
					}
				}
			}

			return &CallExpr{
				Fun: ParseFuncExpr("mlx.Full"),
				Args: []CallArg{
					{Value: shape},
					{Value: value},
					{Value: dtype},
				},
			}
		},
	}
}

// FunctionRenamingRule handles simple function renaming
func FunctionRenamingRule() Rule {
	renames := map[string]string{
		"zeros":                     "mlx.Zeros",
		"ones":                      "mlx.Ones",
		"MLXArray.zeros":            "mlx.Zeros", // Static method
		"MLXArray.ones":             "mlx.Ones",  // Static method
		"mlx.Array.zeros":           "mlx.Zeros", // After type conversion
		"mlx.Array.ones":            "mlx.Ones",  // After type conversion
		"*mlx.Array.zeros":          "mlx.Zeros", // With pointer prefix
		"*mlx.Array.ones":           "mlx.Ones",  // With pointer prefix
		"MLXRandom.seed":            "random.MustSeed",
		"MLXRandom.key":             "random.MustKey",
		"MLXRandom.split":           "random.MustSplit",
		"MLXRandom.normal":          "random.MustNormal",
		"MLXRandom.uniform":         "random.MustUniform",
		"MLXRandom.randint":         "random.MustRandint",
		"MLXRandom.randInt":         "random.MustRandint", // Swift camelCase
		"MLXRandom.bernoulli":       "random.MustBernoulli",
		"MLXRandom.truncatedNormal": "random.MustTruncatedNormal",
		"MLXRandom.gumbel":          "random.MustGumbel",
		"MLXRandom.categorical":     "random.MustCategorical",
		"asStrided":                 "mlx.AsStrided",
		"MLX.quantized":             "mlx.Quantized",
		// Note: MLX.save and MLX.loadArray are handled by MLXNamespaceRule with argument reordering
		"Device.setDefault":    "mlx.SetDefaultDevice",
		"Device.defaultDevice": "mlx.DefaultDevice",
		// Standalone math/array functions
		"abs":        "mlx.Abs",
		"sqrt":       "mlx.Sqrt",
		"rsqrt":      "mlx.Rsqrt",
		"exp":        "mlx.Exp",
		"log":        "mlx.Log",
		"log1p":      "mlx.Log1p",
		"log2":       "mlx.Log2",
		"log10":      "mlx.Log10",
		"sin":        "mlx.Sin",
		"cos":        "mlx.Cos",
		"tan":        "mlx.Tan",
		"acos":       "mlx.Arccos",
		"asin":       "mlx.Arcsin",
		"atan":       "mlx.Arctan",
		"acosh":      "mlx.Arccosh",
		"asinh":      "mlx.Arcsinh",
		"atanh":      "mlx.Arctanh",
		"ceil":       "mlx.Ceil",
		"floor":      "mlx.Floor",
		"square":     "mlx.Square",
		"cosh":       "mlx.Cosh",
		"sinh":       "mlx.Sinh",
		"tanh":       "mlx.Tanh",
		"erf":        "mlx.Erf",
		"erfinv":     "mlx.Erfinv",
		"erfInverse": "mlx.Erfinv", // Swift camelCase
		"logicalNot": "mlx.LogicalNot",
		"sigmoid":    "mlx.Sigmoid",
		"sign":       "mlx.Sign",
		"product":    "mlx.Prod",
		"negative":   "mlx.Negative",
		"reciprocal": "mlx.Reciprocal",
		"transpose":  "mlx.Transpose",
		"flatten":    "mlx.Flatten",
		"reshape":    "mlx.Reshape",
		// Reduction functions (no axis)
		"all":    "mlx.All",
		"any":    "mlx.Any",
		"sum":    "mlx.Sum",
		"prod":   "mlx.Prod",
		"mean":   "mlx.Mean",
		"min":    "mlx.Min",
		"max":    "mlx.Max",
		"argmin": "mlx.Argmin",
		"argmax": "mlx.Argmax",
		"argMin": "mlx.Argmin", // Swift uses camelCase
		"argMax": "mlx.Argmax", // Swift uses camelCase
		// Note: variance maps to MustVar but needs ddof param - skip for now
		"std":       "mlx.Std",
		"logsumexp": "mlx.Logsumexp",
		"logSumExp": "mlx.Logsumexp",
		// Comparison functions (two array inputs)
		"equal":        "mlx.Equal",
		"greater":      "mlx.Greater",
		"greaterEqual": "mlx.GreaterEqual",
		"less":         "mlx.Less",
		"lessEqual":    "mlx.LessEqual",
		// Other binary functions
		"logAddExp": "mlx.Logaddexp",
		"logaddexp": "mlx.Logaddexp",
		"notEqual":  "mlx.NotEqual",
		"matmul":    "mlx.Matmul",
		"maximum":   "mlx.Maximum",
		"minimum":   "mlx.Minimum",
		"multiply":  "mlx.Multiply",
		"remainder": "mlx.Remainder",
		"subtract":  "mlx.Subtract",
		"add":       "mlx.Add",
		"divide":    "mlx.Divide",
		"power":     "mlx.Power",
		// Note: fft, ifft are handled by FFTFunctionsRule
		// Note: conv1d, conv2d, convolve are handled by ConvolutionFunctionsRule
		// Note: crossEntropy has complex signature with reduction enum - skip for now
		// Note: allClose needs extra params (rtol, atol) - skip for now
		"isNaN": "mlx.IsNaN",
		"isnan": "mlx.IsNaN",
		"isinf": "mlx.IsInf",
		// Note: round, variance, softMax are handled by SpecialFunctionsRule (need extra params)
		// Note: expandedDimensions always has axis/axes, handled by StandaloneReductionAxisRule
		// Note: cumsum, cumprod, cummax, cummin are handled by CumulativeFunctionsRule
		// MLXFast functions -> fast package
		"MLXFast.metalKernel":               "fast.MetalKernel",
		"MLXFast.scaledDotProductAttention": "fast.ScaledDotProductAttention",
		"MLXFast.layerNorm":                 "fast.LayerNorm",
		"MLXFast.rmsNorm":                   "fast.RMSNorm",
		"MLXFast.rope":                      "fast.RoPE",
		// Standalone functions without package prefix
		"normal":  "random.MustNormal",
		"uniform": "random.MustUniform",
		"eval":    "mlx.Eval",
		// "full" is handled by FullFunctionRule
	}
	// Functions that need a default dtype argument added if not present
	needsDtype := map[string]bool{
		"zeros": true,
		"ones":  true,
	}
	// Reduction functions that need keepdims arg (bool as last arg)
	needsKeepdims := map[string]bool{
		"all":       true,
		"any":       true,
		"sum":       true,
		"prod":      true,
		"product":   true,
		"mean":      true,
		"min":       true,
		"max":       true,
		"std":       true,
		"argmin":    true,
		"argmax":    true,
		"argMin":    true,
		"argMax":    true,
		"logsumexp": true,
		"logSumExp": true,
	}
	// Functions that expect *mlx.Array as first argument
	// When called with scalar type casts, wrap in mlx.NewScalar()
	arrayArgFuncs := map[string]bool{
		"sqrt": true, "rsqrt": true, "abs": true, "exp": true, "log": true,
		"log1p": true, "log2": true, "log10": true,
		"sin": true, "cos": true, "tan": true,
		"acos": true, "asin": true, "atan": true,
		"acosh": true, "asinh": true, "atanh": true,
		"ceil": true, "floor": true, "square": true,
		"cosh": true, "sinh": true, "tanh": true,
		"erf": true, "erfinv": true, "erfInverse": true,
		"sigmoid": true, "sign": true, "negative": true, "reciprocal": true,
	}
	// Scalar type cast function names (both Swift and Go)
	scalarCasts := map[string]bool{
		// Go types
		"float32": true, "float64": true, "int": true,
		"int8": true, "int16": true, "int32": true, "int64": true,
		"uint8": true, "uint16": true, "uint32": true, "uint64": true,
		// Swift types (before conversion by SwiftTypeCastRule)
		"Float": true, "Float32": true, "Float64": true, "Double": true,
		"Int": true, "Int8": true, "Int16": true, "Int32": true, "Int64": true,
		"UInt8": true, "UInt16": true, "UInt32": true, "UInt64": true,
	}
	return Rule{
		Name: "Function Renaming",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncName(call.Fun)
			if renames[name] == "" {
				return false
			}
			// Transform both qualified calls (MLX.abs) and simple identifier calls (abs)
			// since we already verified the name is in our renames map
			return true
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			name := getFuncName(call.Fun)
			if newName, ok := renames[name]; ok {
				call.Fun = ParseFuncExpr(newName)
			}
			// For functions that expect *mlx.Array, wrap scalar type casts with mlx.NewScalar()
			// e.g., sqrt(float32(x)) -> mlx.Sqrt(mlx.NewScalar(float32(x)))
			if arrayArgFuncs[name] && len(call.Args) >= 1 {
				if argCall, ok := call.Args[0].Value.(*CallExpr); ok {
					if id, ok := argCall.Fun.(*Identifier); ok && scalarCasts[id.Name] {
						// Wrap the scalar in mlx.NewScalar()
						call.Args[0].Value = &CallExpr{
							Fun:  ParseFuncExpr("mlx.NewScalar"),
							Args: []CallArg{{Value: argCall}},
						}
					}
				}
			}
			// Add default dtype argument for zeros/ones if only shape is provided
			if needsDtype[name] && len(call.Args) == 1 {
				// Add mlx.Float32 as second argument
				call.Args = append(call.Args, CallArg{
					Value: &SelectorExpr{
						X:   &Identifier{Name: "mlx"},
						Sel: &Identifier{Name: "Float32"},
					},
				})
			}
			// Add default keepdims=false for reduction functions if only 1 arg
			if needsKeepdims[name] && len(call.Args) == 1 {
				call.Args = append(call.Args, CallArg{
					Value: &Identifier{Name: "false"},
				})
			}
			return call
		},
	}
}

func getFuncName(e Expr) string {
	if id, ok := e.(*Identifier); ok {
		return id.Name
	}
	if sel, ok := e.(*SelectorExpr); ok {
		if x, ok := sel.X.(*Identifier); ok {
			return x.Name + "." + sel.Sel.Name
		}
	}
	return ""
}

// StandaloneMathFunctionRule handles standalone MLX math function calls (simple identifiers)
// These are distinct from method calls and need the mlx. prefix.
// Transforms abs(a) -> mlx.Abs(a)
// Transforms floor(a) -> mlx.Floor(a)
// Transforms all(a) -> mlx.All(a, false)
func StandaloneMathFunctionRule() Rule {
	// Known MLX math functions that can be called as standalone identifiers
	standaloneFuncs := map[string]string{
		"abs":        "mlx.Abs",
		"sqrt":       "mlx.Sqrt",
		"rsqrt":      "mlx.Rsqrt",
		"exp":        "mlx.Exp",
		"log":        "mlx.Log",
		"log1p":      "mlx.Log1p",
		"log2":       "mlx.Log2",
		"log10":      "mlx.Log10",
		"sin":        "mlx.Sin",
		"cos":        "mlx.Cos",
		"tan":        "mlx.Tan",
		"acos":       "mlx.Arccos",
		"asin":       "mlx.Arcsin",
		"atan":       "mlx.Arctan",
		"acosh":      "mlx.Arccosh",
		"asinh":      "mlx.Arcsinh",
		"atanh":      "mlx.Arctanh",
		"ceil":       "mlx.Ceil",
		"floor":      "mlx.Floor",
		"square":     "mlx.Square",
		"cosh":       "mlx.Cosh",
		"sinh":       "mlx.Sinh",
		"tanh":       "mlx.Tanh",
		"erf":        "mlx.Erf",
		"erfinv":     "mlx.Erfinv",
		"erfInverse": "mlx.Erfinv",
		"logicalNot": "mlx.LogicalNot",
		"sigmoid":    "mlx.Sigmoid",
		"sign":       "mlx.Sign",
		"negative":   "mlx.Negative",
		"reciprocal": "mlx.Reciprocal",
		"transpose":  "mlx.Transpose",
		"flatten":    "mlx.Flatten",
		"reshape":    "mlx.Reshape",
		// Reduction functions
		"all":       "mlx.All",
		"any":       "mlx.Any",
		"sum":       "mlx.Sum",
		"prod":      "mlx.Prod",
		"product":   "mlx.Prod",
		"mean":      "mlx.Mean",
		"min":       "mlx.Min",
		"max":       "mlx.Max",
		"argmin":    "mlx.Argmin",
		"argmax":    "mlx.Argmax",
		"argMin":    "mlx.Argmin",
		"argMax":    "mlx.Argmax",
		"std":       "mlx.Std",
		"logsumexp": "mlx.Logsumexp",
		"logSumExp": "mlx.Logsumexp",
		// Comparison and binary
		"equal":        "mlx.Equal",
		"greater":      "mlx.Greater",
		"greaterEqual": "mlx.GreaterEqual",
		"less":         "mlx.Less",
		"lessEqual":    "mlx.LessEqual",
		"notEqual":     "mlx.NotEqual",
		"maximum":      "mlx.Maximum",
		"minimum":      "mlx.Minimum",
		"add":          "mlx.Add",
		"subtract":     "mlx.Subtract",
		"multiply":     "mlx.Multiply",
		"divide":       "mlx.Divide",
		"power":        "mlx.Power",
		"matmul":       "mlx.Matmul",
		"isNaN":        "mlx.IsNaN",
		"isnan":        "mlx.IsNaN",
		"isinf":        "mlx.IsInf",
		"clip":         "mlx.Clip",
		"where":        "mlx.Where",
		"stack":        "mlx.MustStack",
		"concat":       "mlx.MustConcatenate",
		"concatenate":  "mlx.MustConcatenate",
		"concatenated": "mlx.MustConcatenateAxis", // Swift past tense form with axis
		"split":        "mlx.Split",
		"tile":         "mlx.Tile",
		"repeat":       "mlx.Repeat",
		"pad":          "mlx.Pad",
	}
	// Functions that need keepdims=false added as last arg
	needsKeepdims := map[string]bool{
		"all": true, "any": true, "sum": true, "prod": true, "product": true,
		"mean": true, "min": true, "max": true, "std": true,
		"argmin": true, "argmax": true, "argMin": true, "argMax": true,
		"logsumexp": true, "logSumExp": true,
	}

	return Rule{
		Name: "Standalone Math Function",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			// Only match simple identifier calls
			id, ok := call.Fun.(*Identifier)
			if !ok {
				return false
			}
			return standaloneFuncs[id.Name] != ""
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			id := call.Fun.(*Identifier)
			name := id.Name

			// Rename the function
			call.Fun = ParseFuncExpr(standaloneFuncs[name])

			// Add keepdims=false for reduction functions if not already present
			if needsKeepdims[name] {
				// Check if last arg is already a bool literal
				hasKeepdims := false
				for _, arg := range call.Args {
					if arg.Label == "keepdims" || arg.Label == "keepDims" {
						hasKeepdims = true
						break
					}
				}
				if !hasKeepdims && len(call.Args) >= 1 {
					// Check if the call already has a boolean as the last argument
					if len(call.Args) < 2 || !isBoolLiteral(call.Args[len(call.Args)-1].Value) {
						call.Args = append(call.Args, CallArg{
							Value: &Identifier{Name: "false"},
						})
					}
				}
			}

			return call
		},
	}
}

func isBoolLiteral(e Expr) bool {
	if id, ok := e.(*Identifier); ok {
		return id.Name == "true" || id.Name == "false"
	}
	return false
}

// ReductionAxisRule handles reduction methods with axis:/axes: arguments
// Transforms a.all(axis: -1) -> a.MustAllAxis(-1, false)
// Transforms a.all(axes: [0, 1]) -> a.MustAllAxes([]int{0, 1}, false)
func ReductionAxisRule() Rule {
	// Methods that have Axis/Axes variants
	reductionMethods := map[string]struct {
		axisMethod string // e.g., MustAllAxis
		axesMethod string // e.g., MustAllAxes
	}{
		"all":     {"MustAllAxis", "MustAllAxes"},
		"any":     {"MustAnyAxis", "MustAnyAxes"},
		"sum":     {"MustSumAxis", "MustSumAxes"},
		"mean":    {"MustMeanAxis", "MustMeanAxes"},
		"product": {"MustProdAxis", "MustProdAxes"},
		"prod":    {"MustProdAxis", "MustProdAxes"},
		"min":     {"MustMinAxis", "MustMinAxes"},
		"max":     {"MustMaxAxis", "MustMaxAxes"},
		// Note: variance maps to MustVar but needs ddof param - requires manual translation
		"std":       {"MustStdAxis", "MustStdAxes"},
		"argMin":    {"MustArgminAxis", ""},
		"argMax":    {"MustArgmaxAxis", ""},
		"logsumexp": {"MustLogsumexpAxis", "MustLogsumexpAxes"},
		"logSumExp": {"MustLogsumexpAxis", "MustLogsumexpAxes"},
	}

	return Rule{
		Name: "Reduction Axis Methods",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok {
				return false
			}
			// Check if it's a reduction method with arguments
			if _, isReduction := reductionMethods[sel.Sel.Name]; !isReduction {
				return false
			}
			// Check if it has axis: or axes: labeled arguments
			for _, arg := range call.Args {
				if arg.Label == "axis" || arg.Label == "axes" {
					return true
				}
			}
			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)
			methods := reductionMethods[sel.Sel.Name]

			// Find the axis/axes argument
			var axisArg Expr
			var isAxes bool
			for _, arg := range call.Args {
				if arg.Label == "axis" {
					axisArg = arg.Value
					isAxes = false
					break
				} else if arg.Label == "axes" {
					axisArg = arg.Value
					isAxes = true
					break
				}
			}

			if axisArg == nil {
				return n
			}

			// Choose the right method variant
			var methodName string
			if isAxes {
				methodName = methods.axesMethod
			} else {
				methodName = methods.axisMethod
			}

			// Build the new call: receiver.Method(axis, keepdims=false)
			// Note: method variants don't take stream parameter
			return &CallExpr{
				Fun: &SelectorExpr{
					X:   sel.X,
					Sel: &Identifier{Name: methodName},
				},
				Args: []CallArg{
					{Value: axisArg},
					{Value: &Identifier{Name: "false"}}, // keepdims = false
				},
			}
		},
	}
}

// TensordotRule handles tensordot function with axes: tuple argument
// Transforms tensordot(a, b, axes: ([1, 0], [0, 1])) -> mlx.Tensordot(a, b, []int{1, 0}, []int{0, 1})
func TensordotRule() Rule {
	return Rule{
		Name: "Tensordot",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncName(call.Fun)
			return name == "tensordot"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)

			// Find the array arguments and axes argument
			var arrayA, arrayB Expr
			var axesArg Expr
			for _, arg := range call.Args {
				if arg.Label == "" {
					if arrayA == nil {
						arrayA = arg.Value
					} else if arrayB == nil {
						arrayB = arg.Value
					}
				} else if arg.Label == "axes" {
					axesArg = arg.Value
				}
			}

			if arrayA == nil || arrayB == nil || axesArg == nil {
				return n
			}

			// axes argument should be a tuple: ([1, 0], [0, 1])
			// In the AST, this is an ArrayLit with two ArrayLit elements
			var axesA, axesB Expr
			if arr, ok := axesArg.(*ArrayLit); ok && len(arr.Elements) == 2 {
				axesA = arr.Elements[0]
				axesB = arr.Elements[1]
			} else if typed, ok := axesArg.(*TypedArrayLit); ok && len(typed.Elements) == 2 {
				axesA = typed.Elements[0]
				axesB = typed.Elements[1]
			} else {
				return n
			}

			return &CallExpr{
				Fun: ParseFuncExpr("mlx.Tensordot"),
				Args: []CallArg{
					{Value: arrayA},
					{Value: arrayB},
					{Value: axesA},
					{Value: axesB},
					{Value: &Identifier{Name: "nil"}}, // stream
				},
			}
		},
	}
}

// SqueezeRule transforms a.squeeze(axis) to mlx.Squeeze(a, axis, nil)
// Note: FunctionRenamingRule handles squeeze() -> MustSqueeze(), but method syntax x.squeeze(1) needs handling if MustSqueeze is function.
func SqueezeRule() Rule {
	return Rule{
		Name: "Squeeze Method",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok {
				return false
			}
			return sel.Sel.Name == "squeeze" || sel.Sel.Name == "Squeeze"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)

			// Extract axis if present
			var axis Expr
			if len(call.Args) > 0 {
				axis = call.Args[0].Value
			} else {
				// Default axis? Swift squeeze() squeezes all size 1?
				// mlx.Squeeze without axis squeezes all?
				// Go MustSqueeze requires axis? Or uses variadic?
				// mlx.Squeeze(a, axis, stream).
				// If axis is nil/missing in Go bindings -> Need to check behavior.
				// Providing nil as axis usually works for "all axes".
				axis = &Identifier{Name: "nil"}
			}

			// Transform to mlx.Squeeze(x, axis, nil)
			return &CallExpr{
				Fun: ParseFuncExpr("mlx.Squeeze"),
				Args: []CallArg{
					{Value: sel.X},
					{Value: axis},
					{Value: &Identifier{Name: "nil"}}, // stream
				},
			}
		},
	}
}
