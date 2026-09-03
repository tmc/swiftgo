package ast

import "fmt"

func MLXRandomSeedRule() Rule {
	return RewriteCall("MLXRandom.seed", func(call *CallExpr) Node {
		// _ = random.Seed(arg)
		args := make([]Expr, len(call.Args))
		for i, a := range call.Args {
			args[i] = a.Value
		}
		return Assign("_", Call("random.Seed", args...))
	})
}

func MLXRandomNormalRule() Rule {
	return Rule{
		Name: "random.Normal default parameters",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			// Match random.Normal with 0 or 1 arguments (need to add defaults)
			// Also match after FunctionRenamingRule has renamed it to random.MustNormal
			return (name == "random.Normal" || name == "MLXRandom.normal" || name == "random.MustNormal") && len(call.Args) <= 1
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			// Extract shape and key from args
			var shape Expr = &Identifier{Name: "nil"} // Default scalar
			var key Expr = &Identifier{Name: "nil"}

			if len(call.Args) == 1 {
				arg := call.Args[0]
				if arg.Label == "key" {
					key = arg.Value
				} else {
					// Unlabeled arg is shape
					shape = arg.Value
				}
			}

			// random.Normal(key: key) -> random.MustNormal(nil, mlx.Float32, 0, 1, key, nil)
			call.Fun = ParseFuncExpr("random.MustNormal")
			call.Args = []CallArg{
				{Value: shape},
				{Value: ParseFuncExpr("mlx.Float32")},         // dtype
				{Value: &BasicLit{Kind: "FLOAT", Value: "0"}}, // loc
				{Value: &BasicLit{Kind: "FLOAT", Value: "1"}}, // scale
				{Value: key},
				{Value: &Identifier{Name: "nil"}}, // stream (nil uses default)
			}
			return call
		},
	}
}

// MLXRandomUniformRangeRule transforms MLXRandom.uniform(0.0 ..< 1.0, shape) to
// random.Uniform(mlx.NewScalar(0.0), mlx.NewScalar(1.0), shape, dtype, nil, nil)
// This handles the Swift range operator form.
// Also handles: MLXRandom.uniform(0 ..< 10, key: key) where shape is nil
func MLXRandomUniformRangeRule() Rule {
	return Rule{
		Name: "MLXRandom.uniform with range operator",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			// Match before and after FunctionRenamingRule transforms the name
			// Also match bare "uniform" which appears in Swift source
			if name != "MLXRandom.uniform" && name != "random.Uniform" && name != "random.MustUniform" && name != "uniform" {
				return false
			}
			// Check if first argument is a range expression (BinaryExpr with ..<)
			if len(call.Args) >= 1 {
				if bin, ok := call.Args[0].Value.(*BinaryExpr); ok {
					return bin.Op == "..<" || bin.Op == "..."
				}
			}
			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			// Extract range
			rangeExpr := call.Args[0].Value.(*BinaryExpr)
			low := rangeExpr.Left
			high := rangeExpr.Right

			// Extract optional shape and key from labeled args
			var shape Expr = &Identifier{Name: "nil"}
			var key Expr = &Identifier{Name: "nil"}

			for i := 1; i < len(call.Args); i++ {
				arg := call.Args[i]
				if arg.Label == "key" {
					key = arg.Value
				} else if arg.Label == "" {
					// Unlabeled arg after range is shape
					// Convert array literal to []int{}
					if arr, ok := arg.Value.(*ArrayLit); ok {
						shape = &TypedArrayLit{Type: "int", Elements: arr.Elements}
					} else {
						shape = arg.Value
					}
				}
			}

			// Wrap scalars in mlx.NewScalar()
			wrapScalar := func(e Expr) Expr {
				if lit, ok := e.(*BasicLit); ok && (lit.Kind == "INT" || lit.Kind == "FLOAT") {
					return Call("mlx.NewScalar", e)
				}
				return e
			}

			// random.MustUniform(low, high, shape, dtype, key, stream)
			return &CallExpr{
				Fun: ParseFuncExpr("random.MustUniform"),
				Args: []CallArg{
					{Value: wrapScalar(low)},              // low
					{Value: wrapScalar(high)},             // high
					{Value: shape},                        // shape (nil for scalar)
					{Value: ParseFuncExpr("mlx.Float32")}, // dtype
					{Value: key},                          // key
					{Value: &Identifier{Name: "nil"}},     // stream
				},
			}
		},
	}
}

// MLXRandomUniformRule transforms MLXRandom.uniform(low: x, high: y, shape) to
// random.MustUniform(mlx.NewScalar(x), mlx.NewScalar(y), shape, dtype, nil, nil)
// Also handles: uniform(low: [array], high: [array], key: key) -> wrap arrays in mlx.NewArray
func MLXRandomUniformRule() Rule {
	// Helper to wrap values appropriately
	wrapBound := func(e Expr) Expr {
		// Check if it's a numeric literal -> NewScalar
		if lit, ok := e.(*BasicLit); ok && (lit.Kind == "INT" || lit.Kind == "FLOAT") {
			return Call("mlx.NewScalar", e)
		}
		// Check if it's a typed array literal ([]int{...} or []float32{...}) -> mlx.NewArray
		if _, ok := e.(*TypedArrayLit); ok {
			return Call("mlx.NewArray", e)
		}
		// Check if it's an untyped array literal ([...]) -> mlx.NewArray with type
		if arr, ok := e.(*ArrayLit); ok {
			// Determine element type based on first element
			elemType := "int" // default
			if len(arr.Elements) > 0 {
				if lit, ok := arr.Elements[0].(*BasicLit); ok && lit.Kind == "FLOAT" {
					elemType = "float32"
				}
			}
			typedArr := &TypedArrayLit{Type: elemType, Elements: arr.Elements}
			return Call("mlx.NewArray", typedArr)
		}
		return e
	}

	return Rule{
		Name: "MLXRandom.uniform with low/high",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			// Match MLXRandom.uniform or random.Uniform/MustUniform
			// Also match bare "uniform" which appears in Swift source
			// Can have 2-4 args with labeled low:, high:, key:, shape:
			if name != "MLXRandom.uniform" && name != "random.Uniform" && name != "random.MustUniform" && name != "uniform" {
				return false
			}
			// Skip if already fully transformed (6 args from range rule)
			if len(call.Args) == 6 {
				return false
			}
			// Must have at least low: and high: labels OR 2-4 positional args
			if len(call.Args) >= 2 && len(call.Args) <= 4 {
				hasLow := call.Args[0].Label == "low" || call.Args[0].Label == ""
				hasHigh := call.Args[1].Label == "high" || call.Args[1].Label == ""
				return hasLow && hasHigh
			}
			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)

			// Extract arguments by label or position
			var low, high Expr
			var shape Expr = &Identifier{Name: "nil"}
			var key Expr = &Identifier{Name: "nil"}

			for i, arg := range call.Args {
				switch arg.Label {
				case "low":
					low = arg.Value
				case "high":
					high = arg.Value
				case "key":
					key = arg.Value
				case "shape":
					if arr, ok := arg.Value.(*ArrayLit); ok {
						shape = &TypedArrayLit{Type: "int", Elements: arr.Elements}
					} else {
						shape = arg.Value
					}
				case "":
					// Positional args: 0=low, 1=high, 2=shape
					switch i {
					case 0:
						low = arg.Value
					case 1:
						high = arg.Value
					case 2:
						if arr, ok := arg.Value.(*ArrayLit); ok {
							shape = &TypedArrayLit{Type: "int", Elements: arr.Elements}
						} else {
							shape = arg.Value
						}
					}
				}
			}

			// If shape is nil and bounds are arrays, we need to derive shape from bounds
			// For now, generate a call to get shape from the low array
			wrappedLow := wrapBound(low)
			wrappedHigh := wrapBound(high)

			// If shape is nil and low is an array, use low.Shape() as shape
			finalShape := shape
			if isNilIdent(shape) {
				// Check if low is an array literal being wrapped in mlx.NewArray
				if _, ok := low.(*ArrayLit); ok {
					// Low is an array literal - use its length as shape
					arr := low.(*ArrayLit)
					lenExpr := &BasicLit{Kind: "INT", Value: fmt.Sprintf("%d", len(arr.Elements))}
					finalShape = &TypedArrayLit{Type: "int", Elements: []Expr{lenExpr}}
				} else if _, ok := low.(*TypedArrayLit); ok {
					// Low is a typed array literal - use its length
					arr := low.(*TypedArrayLit)
					lenExpr := &BasicLit{Kind: "INT", Value: fmt.Sprintf("%d", len(arr.Elements))}
					finalShape = &TypedArrayLit{Type: "int", Elements: []Expr{lenExpr}}
				}
			}

			return &CallExpr{
				Fun: ParseFuncExpr("random.MustUniform"),
				Args: []CallArg{
					{Value: wrappedLow},                   // low wrapped appropriately
					{Value: wrappedHigh},                  // high wrapped appropriately
					{Value: finalShape},                   // shape (derived from bounds if needed)
					{Value: ParseFuncExpr("mlx.Float32")}, // dtype
					{Value: key},                          // key
					{Value: &Identifier{Name: "nil"}},     // stream
				},
			}
		},
	}
}

// MLXRandomBernoulliRule transforms MLXRandom.bernoulli calls to appropriate helper functions.
// Swift patterns:
// - bernoulli(key: key) -> random.MustBernoulliWithKey(key)
// - bernoulli([4], key: key) -> random.MustBernoulliShapeWithKey([]int{4}, key)
// - bernoulli(0.8, [4], key: key) -> random.MustBernoulliPWithKey(0.8, []int{4}, key)
// - bernoulli(MLXArray(...), key: key) -> random.MustBernoulliArrayWithKey(arr, key)
func MLXRandomBernoulliRule() Rule {
	return Rule{
		Name: "MLXRandom.bernoulli signature fix",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			return name == "MLXRandom.bernoulli" || name == "random.Bernoulli" || name == "random.MustBernoulli"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)

			// Extract key from arguments
			var key Expr = &Identifier{Name: "nil"}
			var shape Expr
			var p Expr
			var pIsArray bool

			for _, arg := range call.Args {
				switch arg.Label {
				case "key":
					key = arg.Value
				case "":
					// Unlabeled argument - could be shape, p (float), or p (array)
					if arr, ok := arg.Value.(*ArrayLit); ok {
						// It's an array literal - this is shape
						shape = &TypedArrayLit{Type: "int", Elements: arr.Elements}
					} else if lit, ok := arg.Value.(*BasicLit); ok && (lit.Kind == "FLOAT" || lit.Kind == "INT") {
						// It's a numeric literal - this is probability
						p = arg.Value
					} else if innerCall, ok := arg.Value.(*CallExpr); ok {
						// Could be MLXArray(...) or a call
						callName := getFuncNameFromCall(innerCall)
						if callName == "MLXArray" || callName == "mlx.NewArray" {
							p = arg.Value
							pIsArray = true
						}
					} else if typed, ok := arg.Value.(*TypedArrayLit); ok {
						// Already typed array literal - this is shape
						shape = typed
					} else {
						// Could be an identifier referencing an array - treat as p array
						p = arg.Value
						pIsArray = true
					}
				}
			}

			// Determine which helper to use based on what arguments we have
			if p == nil && shape == nil {
				// bernoulli(key: key) -> MustBernoulliWithKey(key)
				return &CallExpr{
					Fun: ParseFuncExpr("random.MustBernoulliWithKey"),
					Args: []CallArg{
						{Value: key},
					},
				}
			} else if p == nil && shape != nil {
				// bernoulli([4], key: key) -> MustBernoulliShapeWithKey(shape, key)
				return &CallExpr{
					Fun: ParseFuncExpr("random.MustBernoulliShapeWithKey"),
					Args: []CallArg{
						{Value: shape},
						{Value: key},
					},
				}
			} else if pIsArray {
				// bernoulli(MLXArray(...), key: key) -> MustBernoulliArrayWithKey(p, key)
				return &CallExpr{
					Fun: ParseFuncExpr("random.MustBernoulliArrayWithKey"),
					Args: []CallArg{
						{Value: p},
						{Value: key},
					},
				}
			} else {
				// bernoulli(0.8, [4], key: key) -> MustBernoulliPWithKey(p, shape, key)
				if shape == nil {
					shape = &Identifier{Name: "nil"}
				}
				return &CallExpr{
					Fun: ParseFuncExpr("random.MustBernoulliPWithKey"),
					Args: []CallArg{
						{Value: p},
						{Value: shape},
						{Value: key},
					},
				}
			}
		},
	}
}

// MLXRandomRandintRule transforms MLXRandom.randInt calls to MustRandint.
// Swift patterns:
// - randInt(0 ..< 100, key: key) -> MustRandint(0, 100, nil, Int32, key, nil) [range operator]
// - randInt(low: [0, 10], high: [10, 100], key: key) -> MustRandint(low, high, nil, Int32, key, nil)
// - randInt(low: [0, 10], high: [10, 100], type: Int8.self, key: key) -> MustRandint(low, high, nil, Int8, key, nil)
func MLXRandomRandintRule() Rule {
	return Rule{
		Name: "MLXRandom.randInt signature fix",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			if name != "MLXRandom.randInt" && name != "random.Randint" && name != "random.MustRandint" {
				return false
			}
			// Guard against fixpoint re-matching: if already transformed
			// (all args unlabeled, 4+ args), skip to prevent key loss.
			if (name == "random.MustRandint" || name == "random.MustRandintWithKey") && len(call.Args) >= 4 {
				allUnlabeled := true
				for _, arg := range call.Args {
					if arg.Label != "" {
						allUnlabeled = false
						break
					}
				}
				if allUnlabeled {
					return false
				}
			}
			return true
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)

			var low, high, shape, key Expr
			var dtype Expr = ParseFuncExpr("mlx.Int32") // default

			// Helper to wrap scalar as mlx.NewScalar
			wrapScalar := func(v Expr) Expr {
				if lit, ok := v.(*BasicLit); ok && (lit.Kind == "INT" || lit.Kind == "FLOAT") {
					return &CallExpr{
						Fun: ParseFuncExpr("mlx.NewScalar"),
						Args: []CallArg{{Value: &CallExpr{
							Fun:  ParseFuncExpr("int32"),
							Args: []CallArg{{Value: v}},
						}}},
					}
				}
				return v
			}

			// Helper to wrap value as mlx array if needed
			wrapAsArray := func(v Expr) Expr {
				if arr, ok := v.(*ArrayLit); ok {
					return &CallExpr{
						Fun: ParseFuncExpr("mlx.NewArray"),
						Args: []CallArg{
							{Value: &TypedArrayLit{Type: "int32", Elements: arr.Elements}},
						},
					}
				} else if typed, ok := v.(*TypedArrayLit); ok {
					return &CallExpr{
						Fun:  ParseFuncExpr("mlx.NewArray"),
						Args: []CallArg{{Value: typed}},
					}
				} else if lit, ok := v.(*BasicLit); ok && lit.Kind == "INT" {
					// Scalar int literal: wrap in mlx.NewScalar
					return wrapScalar(v)
				}
				return v
			}

			for _, arg := range call.Args {
				switch arg.Label {
				case "low":
					low = wrapAsArray(arg.Value)
				case "high":
					high = wrapAsArray(arg.Value)
				case "key":
					key = arg.Value
				case "type":
					// type: Int8.self -> mlx.Int8
					dtype = arg.Value
				case "":
					// Check for range expression (0 ..< 100)
					if bin, ok := arg.Value.(*BinaryExpr); ok && (bin.Op == "..<" || bin.Op == "...") {
						low = wrapScalar(bin.Left)
						high = wrapScalar(bin.Right)
						continue
					}
					// Handle unlabeled args in order: low, high, shape
					// Shape is typically an array literal like [2, 8, 8, 4]
					if _, isArr := arg.Value.(*ArrayLit); isArr {
						if low != nil && high != nil {
							// This is the shape parameter
							shape = &TypedArrayLit{Type: "int", Elements: arg.Value.(*ArrayLit).Elements}
						} else if low == nil {
							low = wrapAsArray(arg.Value)
						} else if high == nil {
							high = wrapAsArray(arg.Value)
						}
					} else if low == nil {
						low = wrapAsArray(arg.Value)
					} else if high == nil {
						high = wrapAsArray(arg.Value)
					}
				}
			}

			if key == nil {
				// In Swift, random functions without key: use the global state.
				// The global state may differ between Go test runs, so prefer
				// using a 'key' variable if one exists in scope.
				tc := GetCurrentTypeContext()
				if tc != nil && tc.GetVar("key") != TypeUnknown {
					key = &Identifier{Name: "key"}
				} else {
					key = &Identifier{Name: "nil"}
				}
			}

			// Check if low/high are arrays (not scalars) and shape is nil
			// In this case, use MustRandintWithKey which infers shape from arrays
			isArrayArg := func(e Expr) bool {
				if call, ok := e.(*CallExpr); ok {
					name := getFuncNameFromCall(call)
					return name == "mlx.NewArray"
				}
				return false
			}

			if shape == nil && (isArrayArg(low) || isArrayArg(high)) {
				// Use MustRandintWithKey which infers shape from low/high arrays
				return &CallExpr{
					Fun: ParseFuncExpr("random.MustRandintWithKey"),
					Args: []CallArg{
						{Value: low},
						{Value: high},
						{Value: key},
						{Value: dtype},
					},
				}
			}

			if shape == nil {
				shape = &Identifier{Name: "nil"}
			}

			// Use random.MustRandint(low, high, shape, dtype, key, stream)
			return &CallExpr{
				Fun: ParseFuncExpr("random.MustRandint"),
				Args: []CallArg{
					{Value: low},
					{Value: high},
					{Value: shape},
					{Value: dtype},
					{Value: key},
					{Value: &Identifier{Name: "nil"}}, // stream
				},
			}
		},
	}
}

// MLXRandomCategoricalRule transforms MLXRandom.categorical calls to appropriate functions.
// Swift patterns:
// - categorical(logits, key: key) -> MustCategorical(logits, -1, key, nil)
// - categorical(logits, count: 2, key: key) -> MustCategoricalNumSamples(logits, -1, 2, key, nil)
func MLXRandomCategoricalRule() Rule {
	return Rule{
		Name: "MLXRandom.categorical signature fix",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			// Skip if already transformed (has 4+ unlabeled args from our output)
			if (name == "random.MustCategorical" || name == "random.MustCategoricalNumSamples") && len(call.Args) >= 4 {
				allUnlabeled := true
				for _, arg := range call.Args {
					if arg.Label != "" {
						allUnlabeled = false
						break
					}
				}
				if allUnlabeled {
					return false
				}
			}
			return name == "MLXRandom.categorical" || name == "random.Categorical" || name == "random.MustCategorical"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)

			var logits, key Expr
			var count Expr
			var axis Expr = &UnaryExpr{Op: "-", X: &BasicLit{Kind: "INT", Value: "1"}} // default axis = -1

			for _, arg := range call.Args {
				switch arg.Label {
				case "key":
					key = arg.Value
				case "count":
					count = arg.Value
				case "axis":
					axis = arg.Value
				case "":
					// First unlabeled arg is logits
					if logits == nil {
						logits = arg.Value
					} else if count == nil {
						// Second unlabeled might be count
						count = arg.Value
					}
				}
			}

			if key == nil {
				key = &Identifier{Name: "nil"}
			}

			stream := &Identifier{Name: "nil"}

			if count != nil {
				// categorical(logits, count: 2, key: key) -> MustCategoricalNumSamples
				return &CallExpr{
					Fun: ParseFuncExpr("random.MustCategoricalNumSamples"),
					Args: []CallArg{
						{Value: logits},
						{Value: axis},
						{Value: count},
						{Value: key},
						{Value: stream},
					},
				}
			}

			// categorical(logits, key: key) -> MustCategorical
			return &CallExpr{
				Fun: ParseFuncExpr("random.MustCategorical"),
				Args: []CallArg{
					{Value: logits},
					{Value: axis},
					{Value: key},
					{Value: stream},
				},
			}
		},
	}
}

// MLXRandomGumbelRule transforms MLXRandom.gumbel calls to MustGumbelWithKey.
// Swift pattern: gumbel(key: key) -> MustGumbelWithKey(key, Float32)
func MLXRandomGumbelRule() Rule {
	return Rule{
		Name: "MLXRandom.gumbel signature fix",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			// Match gumbel calls with only key argument
			if name != "MLXRandom.gumbel" && name != "random.Gumbel" && name != "random.MustGumbel" {
				return false
			}
			// Check if it only has key argument (need default shape)
			for _, arg := range call.Args {
				if arg.Label == "" && arg.Label != "key" {
					return false // Has shape arg, let normal rule handle
				}
			}
			return true
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)

			var key Expr = &Identifier{Name: "nil"}

			for _, arg := range call.Args {
				if arg.Label == "key" {
					key = arg.Value
				}
			}

			return &CallExpr{
				Fun: ParseFuncExpr("random.MustGumbelWithKey"),
				Args: []CallArg{
					{Value: key},
					{Value: ParseFuncExpr("mlx.Float32")},
				},
			}
		},
	}
}

// MLXRandomTruncatedNormalRangeRule transforms MLXRandom.truncatedNormal calls with range operator.
// Swift pattern: truncatedNormal(0 ..< 10, key: key) -> MustTruncatedNormal(0, 10, nil, Float32, key, nil)
// Also handles: truncatedNormal(0 ..< 0.5, [3], key: key) with shape
func MLXRandomTruncatedNormalRangeRule() Rule {
	return Rule{
		Name: "MLXRandom.truncatedNormal with range operator",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			if name != "MLXRandom.truncatedNormal" && name != "random.TruncatedNormal" && name != "random.MustTruncatedNormal" {
				return false
			}
			// Check if first argument is a range expression (BinaryExpr with ..<)
			if len(call.Args) >= 1 {
				if bin, ok := call.Args[0].Value.(*BinaryExpr); ok {
					return bin.Op == "..<" || bin.Op == "..."
				}
			}
			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)

			// Extract range
			rangeExpr := call.Args[0].Value.(*BinaryExpr)
			low := rangeExpr.Left
			high := rangeExpr.Right

			var shape Expr = &Identifier{Name: "nil"}
			var key Expr = &Identifier{Name: "nil"}

			// Extract optional shape and key from remaining args
			for i := 1; i < len(call.Args); i++ {
				arg := call.Args[i]
				if arg.Label == "key" {
					key = arg.Value
				} else if arg.Label == "" {
					// Unlabeled arg after range is shape
					if arr, ok := arg.Value.(*ArrayLit); ok {
						shape = &TypedArrayLit{Type: "int", Elements: arr.Elements}
					} else {
						shape = arg.Value
					}
				}
			}

			// Wrap scalars in mlx.NewScalar()
			wrapScalar := func(e Expr) Expr {
				if lit, ok := e.(*BasicLit); ok && (lit.Kind == "INT" || lit.Kind == "FLOAT") {
					return Call("mlx.NewScalar", e)
				}
				return e
			}

			return &CallExpr{
				Fun: ParseFuncExpr("random.MustTruncatedNormal"),
				Args: []CallArg{
					{Value: wrapScalar(low)},
					{Value: wrapScalar(high)},
					{Value: shape},
					{Value: ParseFuncExpr("mlx.Float32")},
					{Value: key},
					{Value: &Identifier{Name: "nil"}}, // stream
				},
			}
		},
	}
}

// MLXRandomTruncatedNormalRule transforms MLXRandom.truncatedNormal calls with low:/high: args.
// Swift pattern: truncatedNormal(low: arr1, high: arr2, key: key) -> MustTruncatedNormal(arr1, arr2, shape, Float32, key, nil)
// Shape is inferred from the low array length when not explicitly provided.
func MLXRandomTruncatedNormalRule() Rule {
	// Helper to wrap values appropriately (same as UniformRule)
	wrapBound := func(e Expr) Expr {
		// Check if it's a numeric literal -> NewScalar
		if lit, ok := e.(*BasicLit); ok && (lit.Kind == "INT" || lit.Kind == "FLOAT") {
			return Call("mlx.NewScalar", e)
		}
		// Check if it's a typed array literal ([]int{...} or []float32{...}) -> mlx.NewArray
		if _, ok := e.(*TypedArrayLit); ok {
			return Call("mlx.NewArray", e)
		}
		// Check if it's an untyped array literal ([...]) -> mlx.NewArray with type
		if arr, ok := e.(*ArrayLit); ok {
			// Determine element type based on first element
			elemType := "int" // default
			if len(arr.Elements) > 0 {
				if lit, ok := arr.Elements[0].(*BasicLit); ok && lit.Kind == "FLOAT" {
					elemType = "float32"
				}
			}
			typedArr := &TypedArrayLit{Type: elemType, Elements: arr.Elements}
			return Call("mlx.NewArray", typedArr)
		}
		return e
	}

	return Rule{
		Name: "MLXRandom.truncatedNormal signature fix",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			if name != "MLXRandom.truncatedNormal" && name != "random.TruncatedNormal" && name != "random.MustTruncatedNormal" {
				return false
			}
			// Check if it has low:/high: args (not range operator)
			for _, arg := range call.Args {
				if arg.Label == "low" || arg.Label == "high" {
					return true
				}
			}
			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)

			var low, high, key Expr

			for _, arg := range call.Args {
				switch arg.Label {
				case "low":
					low = arg.Value
				case "high":
					high = arg.Value
				case "key":
					key = arg.Value
				}
			}

			if key == nil {
				key = &Identifier{Name: "nil"}
			}

			// Wrap bounds with mlx.NewScalar or mlx.NewArray as appropriate
			wrappedLow := wrapBound(low)
			wrappedHigh := wrapBound(high)

			// Infer shape from array bounds if not explicitly provided
			var shape Expr = &Identifier{Name: "nil"}
			if arr, ok := low.(*ArrayLit); ok {
				// Low is an array literal - use its length as shape
				lenExpr := &BasicLit{Kind: "INT", Value: fmt.Sprintf("%d", len(arr.Elements))}
				shape = &TypedArrayLit{Type: "int", Elements: []Expr{lenExpr}}
			} else if arr, ok := low.(*TypedArrayLit); ok {
				// Low is a typed array literal - use its length
				lenExpr := &BasicLit{Kind: "INT", Value: fmt.Sprintf("%d", len(arr.Elements))}
				shape = &TypedArrayLit{Type: "int", Elements: []Expr{lenExpr}}
			} else if call, ok := low.(*CallExpr); ok {
				// Low is a call expression like MLXArray(converting: [...]) or mlx.NewArray([...])
				// Try to extract array length from the first argument
				if len(call.Args) > 0 {
					if arr, ok := call.Args[0].Value.(*ArrayLit); ok {
						lenExpr := &BasicLit{Kind: "INT", Value: fmt.Sprintf("%d", len(arr.Elements))}
						shape = &TypedArrayLit{Type: "int", Elements: []Expr{lenExpr}}
					} else if arr, ok := call.Args[0].Value.(*TypedArrayLit); ok {
						lenExpr := &BasicLit{Kind: "INT", Value: fmt.Sprintf("%d", len(arr.Elements))}
						shape = &TypedArrayLit{Type: "int", Elements: []Expr{lenExpr}}
					}
				}
			}

			return &CallExpr{
				Fun: ParseFuncExpr("random.MustTruncatedNormal"),
				Args: []CallArg{
					{Value: wrappedLow},
					{Value: wrappedHigh},
					{Value: shape},
					{Value: ParseFuncExpr("mlx.Float32")},
					{Value: key},
					{Value: &Identifier{Name: "nil"}}, // stream
				},
			}
		},
	}
}

// MLXRandomSplitIntoRule transforms MLXRandom.split(key: key, into: n) to random.MustSplitNum(key, n, nil)
// Also handles split(key: key) -> random.MustSplit(key, nil)
func MLXRandomSplitIntoRule() Rule {
	return Rule{
		Name: "MLXRandom.split wrapper",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			// Also match mlx.Split since FunctionRenamingRule may have already transformed it
			// But skip if already transformed to random.MustSplit with 2 unlabeled args (key, stream)
			if name == "random.MustSplit" && len(call.Args) == 2 && call.Args[0].Label == "" && call.Args[1].Label == "" {
				return false
			}
			return name == "MLXRandom.split" || name == "random.Split" || name == "random.MustSplit" || name == "split" || name == "mlx.Split"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)

			var key Expr
			var into Expr

			for _, arg := range call.Args {
				switch arg.Label {
				case "key":
					key = arg.Value
				case "into":
					into = arg.Value
				case "":
					// First unlabeled is key
					if key == nil {
						key = arg.Value
					} else if into == nil {
						// If there's a second positional arg, it might be 'into'
						// But Swift API is usually split(key: key, into: 4)
						into = arg.Value
					}
				}
			}

			if into != nil {
				// split(key: key, into: n) -> random.MustSplitNum(key, n, nil).MustSplit(n)
				// Note: random.MustSplitNum returns *mlx.Array (stacked keys).
				// Swift returns [MLXArray]. Go MustSplitNum returns *mlx.Array.
				// To get []*mlx.Array, we need to call MustSplit on the result.
				return &CallExpr{
					Fun: &SelectorExpr{
						X: &CallExpr{
							Fun: ParseFuncExpr("random.MustSplitNum"),
							Args: []CallArg{
								{Value: key},
								{Value: into},
								{Value: &Identifier{Name: "nil"}}, // stream
							},
						},
						Sel: &Identifier{Name: "MustSplit"},
					},
					Args: []CallArg{{Value: into}},
				}
			}

			// split(key: key) -> random.MustSplit(key, nil)
			return &CallExpr{
				Fun: ParseFuncExpr("random.MustSplit"),
				Args: []CallArg{
					{Value: key},
					{Value: &Identifier{Name: "nil"}}, // stream
				},
			}
		},
	}
}

// MLXRandomStateRule transforms MLXRandom.RandomState(seed: n) to random.NewRandomState(n)
func MLXRandomStateRule() Rule {
	return Rule{
		Name: "MLXRandom.RandomState constructor",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			return name == "MLXRandom.RandomState" || name == "RandomState"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)

			var seed Expr
			for _, arg := range call.Args {
				switch arg.Label {
				case "seed", "":
					seed = arg.Value
				}
			}

			if seed == nil {
				seed = &BasicLit{Kind: "INT", Value: "0"}
			}

			return &CallExpr{
				Fun:  ParseFuncExpr("random.NewRandomState"),
				Args: []CallArg{{Value: seed}},
			}
		},
	}
}
