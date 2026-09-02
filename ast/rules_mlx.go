package ast

import (
	"fmt"
	"strconv"
	"strings"
)

// isNilIdent checks if an expression is a nil identifier
func isNilIdent(e Expr) bool {
	if id, ok := e.(*Identifier); ok {
		return id.Name == "nil"
	}
	return false
}

func GetMLXRules() []Rule {
	rules := []Rule{
		MLXArrayIndexOperationRule(),   // Transform .index(i) and .slice(s) enum usage (Must run first)
		MLXSliceInitRule(),             // Transform .init(start, end, stride) to mlx.Slice (Must run before ModuleParametersInitRule)
		ExpandEllipsisOperationsRule(), // Transform expandEllipsisOperations helper call
		// Note: CompoundAssignmentRule is registered in transformers.go
		MLXRandomSeedRule(),
		ZerosDefaultDtypeRule(),
		OnesDefaultDtypeRule(),
		MLXRandomNormalRule(),
		MLXRandomUniformRangeRule(), // Must come before MLXRandomUniformRule
		MLXRandomUniformRule(),
		MLXRandomBernoulliRule(),
		MLXRandomRandintRule(),
		MLXRandomCategoricalRule(),
		MLXRandomGumbelRule(),
		MLXRandomTruncatedNormalRangeRule(), // Must come before MLXRandomTruncatedNormalRule
		MLXRandomTruncatedNormalRule(),
		MLXRandomSplitIntoRule(),
		MLXRandomStateRule(),
		CallAsFunctionRule(),
		AtSubscriptRule(), // Transform x.at[idx] to x.At(idx) - must come before AtAddRule
		AtMustIndexRule(), // Transform x.At().MustIndex(idx) to x.At(idx)
		AtAddRule(),       // Transform x.At(idx).add(v) to x.At(idx).MustAdd(v)
		AsMLXArrayRule(),  // Transform x.asMLXArray(dtype) to mlx.NewArrayFromScalar
		AsStridedDefaultsRule(),
		SliceIndexRule(),                  // Convert slice indexing to bracket notation
		AssignmentInIndexRule(),           // Convert a[i=v] (parser error) to a[i]=v - Must come before IndexSetRule
		SliceReturningFuncCallIndexRule(), // Convert f2(args).MustIndex(N) to f2(args)[N] for importFunction results
		ArraySliceIdentifierIndexRule(),   // Convert x.MustIndex(N) to x[N] for array slice variables
		StrideSubscriptRule(),             // Convert a[stride: N, axis: M] to a.MustStrideAxis(N, M)
		// Note: AsArrayRule moved to transformers.go init() - before SwiftMetatypeRule
		// Note: ItemMetatypeRule moved to transformers.go init() - before SwiftMetatypeRule
		// AsTypeRule(),                      // Convert .asType(dtype) to .MustAstype(dtype)
		PhysicalSizeRule(),               // Convert .physicalSize to .PhysicalSize()
		InternalStridesRule(),            // Convert .internalStrides to .Strides()
		StreamWithNewDefaultStreamRule(), // Convert Stream.withNewDefaultStream { } to mlx.WithDefaultDeviceType
		// Note: MLXLinalgRule() is now registered in transformers.go before ArgumentNormalizationRule
		IsTypeCheckRule(), // Transform x is Type to type assertion
		// Device type support
		DeviceConstructorRule(),              // Transform Device(.gpu, index: 3) to mlx.NewDevice(mlx.GPU, 3)
		DeviceWithDefaultRule(),              // Transform Device.withDefaultDevice(.cpu) { } to mlx.WithDefaultDeviceType(mlx.CPU, func() { })
		DeviceStaticPropertyRule(),           // Transform Device.gpu, Device.cpu to mlx.GPUDevice, mlx.CPUDevice
		DeviceDefaultDeviceRule(),            // Transform Device.defaultDevice() to mlx.DefaultDevice()
		DataToByteSliceRule(),                // Transform Data([...]) to []byte{...}
		MLXDeviceNamespaceRule(),             // Transform MLX.Device.func(args) to mlx.Func(args) (must be before MLXNamespaceRule)
		MLXNamespaceRule(),                   // Transform MLX.func(args) to mlx.MustFunc(args)
		OptimizerConstructorRule(),           // Transform SGD(lr) to optimizer.NewSGD(lr, ...)
		OptimizerApplyRule(),                 // Transform .apply(grads, params) to .Update(params, grads)
		FastSDPARule(),                       // Transform MLXFast.scaledDotProductAttention to fast.SDPA
		FastMetalKernelRule(),                // Transform MLXFast.metalKernel to fast.MetalKernel builder
		FastMetalKernelCallRule(),            // Transform kernel(...) call to builder + MustCall
		DTypeAllCasesRule(),                  // Transform DType.allCases to []mlx.Dtype{...}
		NestedDictionaryConstructorRule(),    // Transform NestedDictionary<String, Int>() to mlx.NewNestedDictionary[int]()
		NestedDictionaryUnflattenedRule(),    // Transform NestedDictionary<String, Int>.unflattened(f) to mlx.UnflattenedDict[int](f)
		NestedItemValueRule(),                // Transform .value(x) to mlx.Value(x)
		NestedItemArrayRule(),                // Transform .array([...]) to mlx.NestedArray(...)
		NestedItemDictionaryRule(),           // Transform .dictionary([...]) to mlx.Dict(...)
		NestedDictionaryPropertiesRule(),     // Transform .flattened, .count
		NestedItemCompactMapValuesRule(),     // Transform .compactMapValues
		SwiftClosureParamRule(),              // Transform closures with $0/$1 to named params
		ImplicitStrideRule(),                 // Transform .stride(by: N) to mlx.Stride(N)
		ImplicitEllipsisRule(),               // Transform .ellipsis to mlx.Ellipsis
		ImplicitNewAxisRule(),                // Transform .newAxis to mlx.NewAxis
		QuantizationModeImplicitMemberRule(), // Transform .affine/.mxfp4 to mlx.QuantizationMode*
		ComplexConstructorRule(),             // Transform Complex(r, i) to complex(r, i)
		CompileTestStateRule(),               // Transform CompileTestState() to NewCompileTestState()
		TemporaryPathRule(),                  // Transform temporaryPath.appending() to temporaryPath(t, ...)
		CompileFunctionRule(),                // Transform compile(f) to mlx.Compile(f, false)
		GradFunctionRule(),                   // Transform grad(fn) to mlx.GradFunc(fn)
		CheckTestHelperRule(),                // Transform check(result, shape, sum) to check(t, result, shape, sum)
		SwiftSetLiteralRule(),                // Transform Set([...]) to makeStringSet(...)
		SwiftDictionaryRule(),                // Transform Dictionary(uniqueKeysWithValues: ...) to mapFromPairs(...)
		// Note: SortedKeysRule() is registered in transformers.go before PropertyAccessRule
		BoolRandomRule(),                 // Transform Bool.random() to rand.Intn(2) == 1
		NestedItemKindRule(),             // Transform .dictionary/.value/.array to nn.Item* constants
		ModuleParametersInitRule(),       // Remove redundant mlx.Init() wrappers from parameter construction
		ExportFunctionCallRule(),         // Transform exportFunction(to: url, f)(x, y) to mlx.ExportFunction(...)
		ImportFunctionRule(),             // Transform importFunction(from: url) to mlx.NewImportedFunction(url)
		ImportedFunctionCallRule(),       // Transform f2(args) to mlx.ImportedFunctionApply(f2, args) for imported functions
		ImportedFunctionSliceIndexRule(), // Convert MustImportedFunctionApply(...).MustIndex(N) to [N]
		ValueAndGradFuncRule(),           // Transform valueAndGrad(fn) to mlx.ValueAndGradFunc(fn)
		VmapRule(),                       // Transform vmap(f) to mlx.VmapSimple(f)
		OperatorAsFunctionRule(),         // Transform + to mlx.Add when passed as function arg
		SequentialBuilderRule(),          // Transform Sequential { layers... } to nn.NewSequential(layers...)
		SliceCountRule(),                 // Transform slice.Count() to len(slice)
		ExportFunctionsRule(),            // Fix closure signature for exportFunctions helper
		MemoryRule(),                     // Transform Memory.limit to mlx.GetMemoryLimit()
		MemoryAssignmentRule(),           // Transform Memory.limit = x to mlx.SetMemoryLimit(x)
		MustArangeCasterRule(),           // Force arguments of mlx.Arange to be float64
		MLXArrayAssignmentRule(),
		// MapMLXArrayIndexOperationRule(), // Moved to transformers.go to run before SliceMapRule
		MLXArrayIndexRule(),        // Transform x[i] to x.MustIndex(i) for MLX arrays
		ArrayDataFieldAccessRule(), // Transform ArrayData field access (strides->Strides, Shape()->Shape)
		ShapeSpreadRule(),          // Add ... spread to arrayData.Shape in variadic function calls
		// QuantizedHelperRule(),          // TODO: Transform quantized(w, ...) to mlx.Quantize(w, groupSize, bits, mode)
		ConcatenationArrayTypeRule(), // Transform array literals in concat/stack to []*mlx.Array
		SqueezeRule(),                // Transform .squeeze(axis) to mlx.Squeeze(a, axis, nil)

	}
	// Add nn-specific rules (layer constructors, module traversal, etc.)
	rules = append(rules, GetNNRules()...)
	return rules
}

// ConcatenationArrayTypeRule transforms array literals passed to concatenation/stack functions
// to use []*mlx.Array type and adds the stream parameter. Swift's concatenated([a, b], axis: -1) becomes
// mlx.MustConcatenateAxis([]*mlx.Array{a, b}, -1, nil)
func ConcatenationArrayTypeRule() Rule {
	concatFuncs := map[string]bool{
		"concatenated":            true,
		"concatenate":             true,
		"concat":                  true,
		"stack":                   true,
		"stacked":                 true,
		"mlx.MustConcatenate":     true,
		"mlx.MustConcatenateAxis": true,
		"mlx.MustStack":           true,
	}
	return Rule{
		Name: "Concatenation Array Type",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncName(call.Fun)
			return concatFuncs[name] && len(call.Args) > 0
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			// Check if first arg is an untyped ArrayLit
			if len(call.Args) > 0 {
				if arrLit, ok := call.Args[0].Value.(*ArrayLit); ok {
					// Convert to TypedArrayLit with *mlx.Array type
					call.Args[0].Value = &TypedArrayLit{
						Type:     "*mlx.Array",
						Elements: arrLit.Elements,
					}
				}
			}
			// Add nil stream parameter if not already present
			// Check if last arg looks like a stream (nil or *mlx.Stream)
			hasStream := false
			if len(call.Args) > 0 {
				lastArg := call.Args[len(call.Args)-1]
				if id, ok := lastArg.Value.(*Identifier); ok && id.Name == "nil" {
					hasStream = true
				}
			}
			if !hasStream {
				call.Args = append(call.Args, CallArg{
					Value: &Identifier{Name: "nil"},
				})
			}
			return call
		},
	}
}

func ZerosDefaultDtypeRule() Rule {
	return Rule{
		Name: "zeros default dtype",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok || len(call.Args) != 1 {
				return false
			}
			name := getFuncNameFromCall(call)
			// Match both before and after FunctionRenamingRule
			// Before: MLXArray.zeros, zeros
			// After: mlx.Zeros
			if name != "zeros" && name != "MLXArray.zeros" && name != "mlx.Zeros" {
				return false
			}
			// Check if arg is an array literal (shape)
			return ArgIsArrayLit(0)(n)
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			// Change zeros to mlx.Zeros
			call.Fun = ParseFuncExpr("mlx.Zeros")
			// Add mlx.Float32 arg as default dtype
			call.Args = append(call.Args, CallArg{Value: ParseFuncExpr("mlx.Float32")})
			return call
		},
	}
}

func OnesDefaultDtypeRule() Rule {
	return Rule{
		Name: "ones default dtype",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok || len(call.Args) != 1 {
				return false
			}
			name := getFuncNameFromCall(call)
			// Match both before and after FunctionRenamingRule
			// Before: MLXArray.ones, ones
			// After: mlx.Ones
			if name != "ones" && name != "MLXArray.ones" && name != "mlx.Ones" {
				return false
			}
			// Check if arg is an array literal (shape)
			return ArgIsArrayLit(0)(n)
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			// Change ones to mlx.Ones
			call.Fun = ParseFuncExpr("mlx.Ones")
			// Add mlx.Float32 arg as default dtype
			call.Args = append(call.Args, CallArg{Value: ParseFuncExpr("mlx.Float32")})
			return call
		},
	}
}

func getFuncNameFromCall(call *CallExpr) string {
	if id, ok := call.Fun.(*Identifier); ok {
		return id.Name
	}
	if sel, ok := call.Fun.(*SelectorExpr); ok {
		if x, ok := sel.X.(*Identifier); ok {
			return x.Name + "." + sel.Sel.Name
		}
	}
	return ""
}

// SliceIndexRule converts IndexExpr to SliceIndexExpr when the base is a slice type.
// This ensures that s[0] on a slice variable uses bracket notation instead of .MustIndex().
// Example: let s = a.split(parts: 2); s[0] -> s[0] (not s.MustIndex(0))
// Also handles: mlx.ImportedFunctionApply(f2, args)[0] -> [0] notation
// Also handles: f2(args)[0] where f2 is TypeImportedFunction -> [0] notation
func SliceIndexRule() Rule {
	// Functions that return []*mlx.Array (need bracket notation for indexing)
	sliceReturningFuncs := map[string]bool{
		"MustImportedFunctionApply": true,
		"ImportedFunctionApply":     true,
		"MustSplit":                 true,
		"Split":                     true,
	}

	return Rule{
		Name: "slice index notation",
		Match: func(n Node) bool {
			idx, ok := n.(*IndexExpr)
			if !ok || len(idx.Indices) != 1 {
				return false
			}
			// Check if X is a variable of type TypeArraySlice
			if id, ok := idx.X.(*Identifier); ok {
				tc := GetCurrentTypeContext()
				if tc != nil {
					t := tc.GetVar(id.Name)
					if t == TypeArraySlice {
						return true
					}
				}
			}
			// Check if X is a CallExpr to a slice-returning function
			if call, ok := idx.X.(*CallExpr); ok {
				// Check for mlx.ImportedFunctionApply(...) or similar
				if sel, ok := call.Fun.(*SelectorExpr); ok {
					if sliceReturningFuncs[sel.Sel.Name] {
						return true
					}
				}
				// Check for f2(args) where f2 is TypeImportedFunction or TypeSliceReturningFunc
				// ImportedFunction calls return []*mlx.Array, convert early so inner call gets transformed
				if id, ok := call.Fun.(*Identifier); ok {
					tc := GetCurrentTypeContext()
					if tc != nil {
						t := tc.GetVar(id.Name)
						if t == TypeImportedFunction || t == TypeSliceReturningFunc {
							return true
						}
					}
				}
			}
			return false
		},
		Apply: func(n Node) Node {
			idx := n.(*IndexExpr)
			return &SliceIndexExpr{
				X:     idx.X,
				Index: idx.Indices[0],
			}
		},
	}
}

// ExportFunctionCallRule transforms exportFunction(to: url, f)(x, y) to:
// closure := mlx.WrapForwardFunc(f); mlx.ExportFunction(url, closure, []*mlx.Array{x, y}, false)
// This transforms a curried call into a single call that returns an error.
func ExportFunctionCallRule() Rule {
	return Rule{
		Name: "export function call",
		Match: func(n Node) bool {
			// Match: exportFunction(to: url, shapeless: bool, f)(args...)
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			// Check if Fun is itself a call to exportFunction
			innerCall, ok := call.Fun.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncName(innerCall.Fun)
			return name == "exportFunction"
		},
		Apply: func(n Node) Node {
			outerCall := n.(*CallExpr)
			innerCall := outerCall.Fun.(*CallExpr)

			// Extract arguments from exportFunction(to: url, shapeless: bool, f)
			var urlArg, shapelessArg, funcArg Expr
			for _, arg := range innerCall.Args {
				switch arg.Label {
				case "to":
					urlArg = arg.Value
				case "shapeless":
					shapelessArg = arg.Value
				default:
					// Unlabeled args: could be url (first) or f (last)
					if urlArg == nil && arg.Label == "" {
						// Check if it looks like a URL (identifier or call)
						if _, ok := arg.Value.(*Identifier); ok {
							urlArg = arg.Value
						} else {
							funcArg = arg.Value
						}
					} else {
						funcArg = arg.Value
					}
				}
			}
			if shapelessArg == nil {
				shapelessArg = &Identifier{Name: "false"}
			}

			// Build the arguments array []*mlx.Array{x, y, ...}
			elts := make([]Expr, len(outerCall.Args))
			for i, arg := range outerCall.Args {
				elts[i] = arg.Value
			}
			argsArray := &CompositeLit{
				Type: ParseFuncExpr("[]*mlx.Array"),
				Elts: elts,
			}

			// Build: mlx.ExportFunction(url, mlx.WrapForwardFunc(f), args, shapeless)
			wrappedFunc := &CallExpr{
				Fun:  &SelectorExpr{X: &Identifier{Name: "mlx"}, Sel: &Identifier{Name: "WrapForwardFunc"}},
				Args: []CallArg{{Value: funcArg}},
			}

			return &CallExpr{
				Fun: &SelectorExpr{X: &Identifier{Name: "mlx"}, Sel: &Identifier{Name: "ExportFunction"}},
				Args: []CallArg{
					{Value: urlArg},
					{Value: wrappedFunc},
					{Value: argsArray},
					{Value: shapelessArg},
				},
			}
		},
	}
}

// ImportFunctionRule transforms importFunction(from: url) to mlx.NewImportedFunction(url)
func ImportFunctionRule() Rule {
	return Rule{
		Name: "import function",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncName(call.Fun)
			return name == "importFunction"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			// Extract the url argument (labeled "from:" in Swift)
			var urlArg Expr
			for _, arg := range call.Args {
				if arg.Label == "from" || arg.Label == "" {
					urlArg = arg.Value
					break
				}
			}
			if urlArg == nil && len(call.Args) > 0 {
				urlArg = call.Args[0].Value
			}
			return &CallExpr{
				Fun:  &SelectorExpr{X: &Identifier{Name: "mlx"}, Sel: &Identifier{Name: "NewImportedFunction"}},
				Args: []CallArg{{Value: urlArg}},
			}
		},
	}
}

// ImportedFunctionCallRule transforms f2(args) to mlx.ImportedFunctionApply(f2, []*mlx.Array{args...})
// when f2 is a variable holding an ImportedFunction (from importFunction/NewImportedFunction)
// Note: This does NOT apply to TypeSliceReturningFunc (compile results, local closures) which are directly callable.
func ImportedFunctionCallRule() Rule {
	return Rule{
		Name: "imported function call",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			// Check if the function is an identifier that's a TypeImportedFunction
			id, ok := call.Fun.(*Identifier)
			if !ok {
				return false
			}
			tc := GetCurrentTypeContext()
			if tc == nil {
				return false
			}
			return tc.GetVar(id.Name) == TypeImportedFunction
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			id := call.Fun.(*Identifier)
			// Build []*mlx.Array{args...}
			elts := make([]Expr, len(call.Args))
			for i, arg := range call.Args {
				elts[i] = arg.Value
			}
			argsArray := &CompositeLit{
				Type: ParseFuncExpr("[]*mlx.Array"),
				Elts: elts,
			}
			return &CallExpr{
				Fun: &SelectorExpr{X: &Identifier{Name: "mlx"}, Sel: &Identifier{Name: "MustImportedFunctionApply"}},
				Args: []CallArg{
					{Value: id},
					{Value: argsArray},
				},
			}
		},
	}
}

// ImportedFunctionSliceIndexRule converts MustImportedFunctionApply(...).MustIndex(N) to [...][N]
// This runs AFTER ImportedFunctionCallRule to catch the already-transformed pattern.
func ImportedFunctionSliceIndexRule() Rule {
	return Rule{
		Name: "imported function slice index",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok || sel.Sel.Name != "MustIndex" {
				return false
			}
			// Check if X is MustImportedFunctionApply
			if innerCall, ok := sel.X.(*CallExpr); ok {
				if innerSel, ok := innerCall.Fun.(*SelectorExpr); ok {
					return innerSel.Sel.Name == "MustImportedFunctionApply"
				}
			}
			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)
			return &SliceIndexExpr{
				X:     sel.X, // The MustImportedFunctionApply call
				Index: call.Args[0].Value,
			}
		},
	}
}

// ValueAndGradFuncRule transforms valueAndGrad(fn) to mlx.ValueAndGradFunc(fn)
// or valueAndGrad(model: m, fn) to nn.ValueAndGradClosure(m, fn)
func ValueAndGradFuncRule() Rule {
	return Rule{
		Name: "valueAndGrad function",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncName(call.Fun)
			return name == "valueAndGrad" || name == "mlx.valueAndGrad"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)

			// Check for 'model' argument
			var modelArg Expr
			var fnArg Expr

			for _, arg := range call.Args {
				if arg.Label == "model" {
					modelArg = arg.Value
				} else if arg.Label == "" {
					fnArg = arg.Value
				}
			}

			// Fallback if fnArg not found by label
			if fnArg == nil && len(call.Args) > 0 {
				// If model is first, fn might be last (trailing closure)
				if modelArg != nil {
					// Assuming last arg is closure if not labeled
					lastArg := call.Args[len(call.Args)-1]
					if lastArg.Label == "" && lastArg.Value != modelArg {
						fnArg = lastArg.Value
					}
				} else {
					fnArg = call.Args[0].Value
				}
			}

			if modelArg != nil {
				// Force types on closure params
				if closure, ok := fnArg.(*ClosureExpr); ok {
					if len(closure.Params) >= 2 {
						// Param 0: nn.Module
						closure.Params[0].Type = "nn.Module"
						// Param 1: []*mlx.Array
						closure.Params[1].Type = "[]*mlx.Array"
					}

					// Set return signature
					closure.ReturnType = "(*mlx.Array, error)"

					// Fix return statements to include nil error
					var fixClosureReturns func(Stmt)
					fixClosureReturns = func(s Stmt) {
						if s == nil {
							return
						}
						switch n := s.(type) {
						case *BlockStmt:
							for _, stmt := range n.List {
								fixClosureReturns(stmt)
							}
						case *ReturnStmt:
							if len(n.Results) == 1 {
								// return ce -> return ce, nil
								n.Results = append(n.Results, &Identifier{Name: "nil"})
							}
						case *IfStmt:
							fixClosureReturns(n.Body)
							fixClosureReturns(n.Else)
						}
					}
					fixClosureReturns(closure.Body)
				}

				return &CallExpr{
					Fun: ParseFuncExpr("nn.ValueAndGradClosure"),
					Args: []CallArg{
						{Value: modelArg},
						{Value: fnArg},
					},
				}
			}

			return &CallExpr{
				Fun:  &SelectorExpr{X: &Identifier{Name: "mlx"}, Sel: &Identifier{Name: "ValueAndGradFunc"}},
				Args: []CallArg{{Value: fnArg}},
			}
		},
	}
}

// VmapRule transforms vmap(f) to mlx.VmapSimple(f), mlx.VmapSimple2(f), or variants with axes.
// Swift: let vf = vmap(f) or vmap(f, inAxes: 1, outAxes: 0) or vmap(f, inAxes: [0, 1], outAxes: 0)
// Go: vf := mlx.VmapSimple(f) or mlx.VmapWithAxes(f, 1, 0) or mlx.VmapWithAxes2(f, 0, 1, 0)
func VmapRule() Rule {
	return Rule{
		Name: "vmap function",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncName(call.Fun)
			return name == "vmap"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)

			// Extract the function argument (first positional arg)
			var fnArg Expr
			var inAxes, outAxes Expr

			for _, arg := range call.Args {
				switch arg.Label {
				case "":
					if fnArg == nil {
						fnArg = arg.Value
					}
				case "inAxes":
					inAxes = arg.Value
				case "outAxes":
					outAxes = arg.Value
				}
			}

			if fnArg == nil && len(call.Args) > 0 {
				fnArg = call.Args[0].Value
			}

			// Detect number of parameters in the closure/function
			numParams := countFuncParams(fnArg)

			// Check if inAxes is an array literal (multiple axes)
			isArrayInAxes := false
			var inAxesElements []Expr
			if inAxes != nil {
				switch v := inAxes.(type) {
				case *ArrayLit:
					isArrayInAxes = true
					inAxesElements = v.Elements
				case *TypedArrayLit:
					isArrayInAxes = true
					inAxesElements = v.Elements
				case *FixedArrayLit:
					isArrayInAxes = true
					inAxesElements = v.Elements
				}
			}

			// If inAxes is an array, we need VmapWithAxes2 for two inputs
			if isArrayInAxes && len(inAxesElements) == 2 && numParams == 2 {
				outAxis := outAxes
				if outAxis == nil {
					outAxis = &BasicLit{Kind: "INT", Value: "0"}
				}
				return &CallExpr{
					Fun: &SelectorExpr{X: &Identifier{Name: "mlx"}, Sel: &Identifier{Name: "VmapWithAxes2"}},
					Args: []CallArg{
						{Value: fnArg},
						{Value: inAxesElements[0]},
						{Value: inAxesElements[1]},
						{Value: outAxis},
					},
				}
			}

			// If axes are specified (single values), use VmapWithAxes or VmapWithAxes2
			if inAxes != nil || outAxes != nil {
				// Default axis is 0
				if inAxes == nil {
					inAxes = &BasicLit{Kind: "INT", Value: "0"}
				}
				if outAxes == nil {
					outAxes = &BasicLit{Kind: "INT", Value: "0"}
				}

				if numParams == 2 {
					// Two-input function with axes
					return &CallExpr{
						Fun: &SelectorExpr{X: &Identifier{Name: "mlx"}, Sel: &Identifier{Name: "VmapWithAxes2"}},
						Args: []CallArg{
							{Value: fnArg},
							{Value: inAxes},
							{Value: inAxes}, // Same axis for both inputs
							{Value: outAxes},
						},
					}
				}

				return &CallExpr{
					Fun: &SelectorExpr{X: &Identifier{Name: "mlx"}, Sel: &Identifier{Name: "VmapWithAxes"}},
					Args: []CallArg{
						{Value: fnArg},
						{Value: inAxes},
						{Value: outAxes},
					},
				}
			}

			// Simple case without axes
			if numParams == 2 {
				return &CallExpr{
					Fun:  &SelectorExpr{X: &Identifier{Name: "mlx"}, Sel: &Identifier{Name: "VmapSimple2"}},
					Args: []CallArg{{Value: fnArg}},
				}
			}

			return &CallExpr{
				Fun:  &SelectorExpr{X: &Identifier{Name: "mlx"}, Sel: &Identifier{Name: "VmapSimple"}},
				Args: []CallArg{{Value: fnArg}},
			}
		},
	}
}

// countFuncParams counts the number of parameters in a closure/function expression.
// For variable references, it queries the TypeContext for tracked closure param counts.
// Returns 0 if the node is not a recognized function type and not tracked.
func countFuncParams(n Expr) int {
	switch v := n.(type) {
	case *ClosureExpr:
		return len(v.Params)
	case *FuncLit:
		return len(v.Params)
	case *TypedFuncLit:
		return len(v.Params)
	case *Identifier:
		// Check the TypeContext for tracked closure param counts
		if tc := GetCurrentTypeContext(); tc != nil {
			if count := tc.GetClosureParamCount(v.Name); count > 0 {
				return count
			}
		}
		return 0
	default:
		return 0
	}
}

// SliceReturningFuncCallIndexRule converts x.MustIndex(N) to x[N]
// when x is a call that returns []*mlx.Array.
// Matches:
// - f2(args).MustIndex(0) where f2 is TypeSliceReturningFunc
// - mlx.ImportedFunctionApply(...).MustIndex(0)
func SliceReturningFuncCallIndexRule() Rule {
	// Functions that return []*mlx.Array
	sliceReturningFuncs := map[string]bool{
		"mlx.ImportedFunctionApply": true,
		"MustImportedFunctionApply": true,
	}

	return Rule{
		Name: "slice returning func call index",
		Match: func(n Node) bool {
			// Match: x.MustIndex(N) where x is a CallExpr
			call, ok := n.(*CallExpr)
			if !ok || len(call.Args) != 1 {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok || sel.Sel.Name != "MustIndex" {
				return false
			}
			// Check if X is a call
			innerCall, ok := sel.X.(*CallExpr)
			if !ok {
				return false
			}
			// Check if it's a call to a known slice-returning function
			funcName := getFuncName(innerCall.Fun)
			if sliceReturningFuncs[funcName] {
				return true
			}
			// Check if it's a call to a variable of type TypeSliceReturningFunc
			if id, ok := innerCall.Fun.(*Identifier); ok {
				tc := GetCurrentTypeContext()
				if tc != nil {
					return tc.GetVar(id.Name) == TypeSliceReturningFunc
				}
			}
			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)
			innerCall := sel.X.(*CallExpr)
			// Convert x.MustIndex(N) to x[N]
			return &SliceIndexExpr{
				X:     innerCall,
				Index: call.Args[0].Value,
			}
		},
	}
}

// ArraySliceIdentifierIndexRule converts x.MustIndex(N) to x[N]
// when x is an identifier of type TypeArraySlice (e.g., result of valueAndGrad call)
func ArraySliceIdentifierIndexRule() Rule {
	return Rule{
		Name: "array slice identifier index",
		Match: func(n Node) bool {
			// Match: x.MustIndex(N) where x is an identifier
			call, ok := n.(*CallExpr)
			if !ok || len(call.Args) != 1 {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok || sel.Sel.Name != "MustIndex" {
				return false
			}
			// Check if X is an identifier with TypeArraySlice type
			id, ok := sel.X.(*Identifier)
			if !ok {
				return false
			}
			tc := GetCurrentTypeContext()
			if tc == nil {
				return false
			}
			return tc.GetVar(id.Name) == TypeArraySlice
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)
			// Convert x.MustIndex(N) to x[N]
			return &SliceIndexExpr{
				X:     sel.X,
				Index: call.Args[0].Value,
			}
		},
	}
}

// AsStridedDefaultsRule handles asStrided(a, shape) -> mlx.AsStrided(a, shape, nil, 0)
// Swift's asStrided has optional strides and offset parameters that default to nil and 0
func AsStridedDefaultsRule() Rule {
	// Helper to convert []int{...} to []int64{...}
	convertToInt64Slice := func(expr Expr) Expr {
		if arrLit, ok := expr.(*ArrayLit); ok {
			// Convert [1, 2] to []int64{1, 2}
			return &TypedArrayLit{
				Type:     "int64",
				Elements: arrLit.Elements,
			}
		}
		return expr
	}

	return Rule{
		Name: "asStrided default parameters",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			// Match asStrided or already-renamed MustAsStrided variants
			// But only if not already fully transformed (5 args)
			if name == "asStrided" && len(call.Args) >= 2 {
				return true
			}
			// Also match mlx.AsStrided if it needs defaults added (< 5 args).
			if name == "mlx.AsStrided" && len(call.Args) >= 2 && len(call.Args) < 5 {
				return true
			}
			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)

			// Get the array and shape arguments
			a := call.Args[0].Value
			shape := call.Args[1].Value

			// Check for strides: or offset: arguments
			var strides Expr = &Identifier{Name: "nil"}
			var offset Expr = &BasicLit{Kind: "INT", Value: "0"}

			for i := 2; i < len(call.Args); i++ {
				arg := call.Args[i]
				if arg.Label == "strides" {
					strides = convertToInt64Slice(arg.Value)
				} else if arg.Label == "offset" {
					offset = arg.Value
				}
			}

			// Rebuild the call with all parameters (including stream)
			return &CallExpr{
				Fun: ParseFuncExpr("mlx.AsStrided"),
				Args: []CallArg{
					{Value: a},
					{Value: shape},
					{Value: strides},
					{Value: offset},
					{Value: &Identifier{Name: "nil"}}, // stream
				},
			}
		},
	}
}

// AsArrayRule transforms Swift .asArray(Type.self) to Go mlx.ToSlice[type](array)
// Swift: z.asArray(Float.self) -> Go: mlx.ToSlice[float32](z)
// Swift: z.asArray(Int32.self) -> Go: mlx.ToSlice[int32](z)
func AsArrayRule() Rule {
	// Map Swift types to Go types for ToSlice generic parameter
	typeMap := map[string]string{
		"Float":   "float32",
		"Float32": "float32",
		"Float64": "float64",
		"Double":  "float64",
		"Int":     "int32", // Swift Int -> int32 since MLX uses 32-bit integers internally
		"Int8":    "int8",
		"Int16":   "int16",
		"Int32":   "int32",
		"Int64":   "int64",
		"UInt8":   "uint8",
		"UInt16":  "uint16",
		"UInt32":  "uint32",
		"UInt64":  "uint64",
		"Bool":    "bool",
		"Complex": "complex64",
	}

	return Rule{
		Name: "asArray to ToSlice",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok || len(call.Args) != 1 {
				return false
			}
			// Check for method call pattern: X.asArray(...)
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok || sel.Sel == nil || sel.Sel.Name != "asArray" {
				return false
			}
			// Check that argument is Type.self pattern
			arg := call.Args[0].Value
			metatype, ok := arg.(*SelectorExpr)
			if !ok || metatype.Sel == nil || metatype.Sel.Name != "self" {
				return false
			}
			// Check that X is a known type
			typeId, ok := metatype.X.(*Identifier)
			if !ok {
				return false
			}
			_, known := typeMap[typeId.Name]
			return known
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)
			array := sel.X // The array being converted

			// Get the type from Type.self
			metatype := call.Args[0].Value.(*SelectorExpr)
			typeId := metatype.X.(*Identifier)
			goType := typeMap[typeId.Name]

			// For float32/float64/int32 etc, insert MustAstype to ensure dtype matches
			// This handles cases like BFloat16 arrays being read as float32
			dtypeForType := map[string]string{
				"float32": "mlx.Float32",
				"float64": "mlx.Float64",
				"int32":   "mlx.Int32",
				"int64":   "mlx.Int64",
				"int8":    "mlx.Int8",
				"int16":   "mlx.Int16",
				"uint8":   "mlx.Uint8",
				"uint16":  "mlx.Uint16",
				"uint32":  "mlx.Uint32",
				"uint64":  "mlx.Uint64",
			}
			if dtypeConst, ok := dtypeForType[goType]; ok {
				array = &CallExpr{
					Fun: &SelectorExpr{
						X:   array,
						Sel: &Identifier{Name: "MustAstype"},
					},
					Args: []CallArg{{Value: &Identifier{Name: dtypeConst}}},
				}
			}

			// Build mlx.ToSlice[type](array)
			return &CallExpr{
				Fun: &GenericInstExpr{
					X: &SelectorExpr{
						X:   &Identifier{Name: "mlx"},
						Sel: &Identifier{Name: "MustToSlice"},
					},
					TypeArgs: []Expr{&Identifier{Name: goType}},
				},
				Args: []CallArg{{Value: array}},
			}
		},
	}
}

// CallAsFunctionRule transforms x.callAsFunction(input) to x.Forward(input)
// Swift's callAsFunction is the call operator, mapped to Forward in Go nn layers
func CallAsFunctionRule() Rule {
	return Rule{
		Name: "callAsFunction to Forward",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok {
				return false
			}
			return sel.Sel.Name == "callAsFunction"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)
			return &CallExpr{
				Fun: &SelectorExpr{
					X:   sel.X,
					Sel: &Identifier{Name: "Forward"},
				},
				Args: call.Args,
			}
		},
	}
}

// AtMustIndexRule transforms x.At().MustIndex(idx) to x.At(idx)
// This handles the intermediate step before method chaining
func AtMustIndexRule() Rule {
	return Rule{
		Name: "At().MustIndex() to At()",
		Match: func(n Node) bool {
			// Match: x.At().MustIndex(idx)
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok {
				return false
			}
			if sel.Sel.Name != "MustIndex" {
				return false
			}
			// Check if X is At() call with no args
			atCall, ok := sel.X.(*CallExpr)
			if !ok {
				return false
			}
			atSel, ok := atCall.Fun.(*SelectorExpr)
			if !ok {
				return false
			}
			return atSel.Sel.Name == "At" && len(atCall.Args) == 0
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)
			atCall := sel.X.(*CallExpr)
			atSel := atCall.Fun.(*SelectorExpr)

			// Transform x.At().MustIndex(idx) to x.At(idx)
			return &CallExpr{
				Fun: &SelectorExpr{
					X:   atSel.X,
					Sel: &Identifier{Name: "At"},
				},
				Args: call.Args, // idx from MustIndex becomes At's arg
			}
		},
	}
}

// AtAddRule transforms x.At(idx).add(v) to x.At(idx).MustAdd(v)
// Also handles x.at[idx].add(v) pattern directly (combined transformation)
// Swift uses lowercase .add(), Go uses .MustAdd()
func AtAddRule() Rule {
	return Rule{
		Name: "At().add() to At().MustAdd()",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok {
				return false
			}
			if sel.Sel.Name != "add" {
				return false
			}

			// Check if X is At() call (after AtSubscriptRule has run)
			if atCall, ok := sel.X.(*CallExpr); ok {
				if atSel, ok := atCall.Fun.(*SelectorExpr); ok {
					if atSel.Sel.Name == "At" {
						return true
					}
				}
			}

			// Also check if X is still x.at[idx] (IndexExpr with .at selector)
			// This handles the pattern before AtSubscriptRule transforms it
			if idx, ok := sel.X.(*IndexExpr); ok {
				if atSel, ok := idx.X.(*SelectorExpr); ok {
					if atSel.Sel.Name == "at" || atSel.Sel.Name == "At" {
						return true
					}
				}
			}

			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)

			var atExpr Expr

			// If X is already an At() call, just rename add to MustAdd
			if atCall, ok := sel.X.(*CallExpr); ok {
				atExpr = atCall
			} else if idx, ok := sel.X.(*IndexExpr); ok {
				// Transform x.at[idx] to x.At(idx) inline
				atSel := idx.X.(*SelectorExpr)
				atExpr = &CallExpr{
					Fun: &SelectorExpr{
						X:   atSel.X,
						Sel: &Identifier{Name: "At"},
					},
					Args: []CallArg{{Value: idx.Indices[0]}},
				}
			}

			// Rename add to MustAdd
			return &CallExpr{
				Fun: &SelectorExpr{
					X:   atExpr,
					Sel: &Identifier{Name: "MustAdd"},
				},
				Args: call.Args,
			}
		},
	}
}

// AtSubscriptRule transforms x.at[idx] or x.At[idx] into x.At(idx)
// Swift: a3.at[idx] -> Go: a3.At(idx)
// This handles the property subscript pattern before code generation converts it to .MustIndex()
func AtSubscriptRule() Rule {
	return Rule{
		Name: "At subscript to At call",
		Match: func(n Node) bool {
			// Match IndexExpr where X is SelectorExpr with selector "at" or "At"
			idx, ok := n.(*IndexExpr)
			if !ok || len(idx.Indices) != 1 {
				return false
			}
			sel, ok := idx.X.(*SelectorExpr)
			if !ok {
				return false
			}
			return sel.Sel.Name == "at" || sel.Sel.Name == "At"
		},
		Apply: func(n Node) Node {
			idx := n.(*IndexExpr)
			sel := idx.X.(*SelectorExpr)

			// Transform x.at[idx] to x.At(idx)
			return &CallExpr{
				Fun: &SelectorExpr{
					X:   sel.X,
					Sel: &Identifier{Name: "At"},
				},
				Args: []CallArg{{Value: idx.Indices[0]}},
			}
		},
	}
}

// AsMLXArrayRule transforms x.asMLXArray(dtype) to mlx.NewArrayFromScalar(x, dtype)
// Swift: i.asMLXArray(dtype: .int8) -> Go: mlx.NewArrayFromScalar(i, mlx.Int8)
// Swift: i.asMLXArray(dtype: nil) -> Go: mlx.NewArrayFromScalar(i, mlx.Int32) for int,
//
//	or mlx.NewArrayFromScalar(i, mlx.Float32) for float
func AsMLXArrayRule() Rule {
	return Rule{
		Name: "asMLXArray to NewArrayFromScalar",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok {
				return false
			}
			return sel.Sel.Name == "asMLXArray"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)
			base := sel.X // The scalar value

			// Get the dtype argument (may be labeled "dtype:" in Swift)
			var dtypeArg Expr
			if len(call.Args) > 0 {
				dtypeArg = call.Args[0].Value
			}

			// Check if dtype is nil
			isNilDtype := false
			if id, ok := dtypeArg.(*Identifier); ok && id.Name == "nil" {
				isNilDtype = true
			}

			if isNilDtype || dtypeArg == nil {
				// For nil dtype, we need to infer the default dtype based on variable type
				// Int -> Int32 (to match python mlx), Int64 -> Int64, Float -> Float32
				// Since we don't have perfect type inference, check if base is a type cast
				// or if the variable name hints at the type
				inferredDtype := "mlx.Int32" // Default for int

				// Check if base is a type cast like int64(10)
				if castCall, ok := base.(*CallExpr); ok {
					if castFunc, ok := castCall.Fun.(*Identifier); ok {
						switch castFunc.Name {
						case "int64", "Int64":
							inferredDtype = "mlx.Int64"
						case "float32", "Float":
							inferredDtype = "mlx.Float32"
						case "float64":
							inferredDtype = "mlx.Float32" // GPU doesn't support float64
						}
					}
				}

				// Check if base is a variable with type hints in the name
				if id, ok := base.(*Identifier); ok {
					name := id.Name
					// Variables ending in "64" likely int64
					if len(name) > 2 && name[len(name)-2:] == "64" {
						inferredDtype = "mlx.Int64"
					}
					// Variables starting with 'f' or containing "float" likely float
					if len(name) > 0 && (name[0] == 'f' || name[0] == 'F') {
						inferredDtype = "mlx.Float32"
					}
				}

				return &CallExpr{
					Fun: ParseFuncExpr("mlx.NewArrayFromScalar"),
					Args: []CallArg{
						{Value: base},
						{Value: ParseFuncExpr(inferredDtype)},
					},
				}
			}

			// Use NewArrayFromScalar with explicit dtype
			return &CallExpr{
				Fun: ParseFuncExpr("mlx.NewArrayFromScalar"),
				Args: []CallArg{
					{Value: base},
					{Value: dtypeArg},
				},
			}
		},
	}
}

// StreamWithNewDefaultStreamRule transforms Stream.withNewDefaultStream(device: .cpu) { } to mlx.WithDefaultDeviceType
// Swift: Stream.withNewDefaultStream(device: .cpu) { ... } -> Go: mlx.WithDefaultDeviceType(mlx.CPU, func() { ... })
// Swift: Stream.withNewDefaultStream(device: .gpu) { ... } -> Go: mlx.WithDefaultDeviceType(mlx.GPU, func() { ... })
func StreamWithNewDefaultStreamRule() Rule {
	return Rule{
		Name: "Stream.withNewDefaultStream to WithDefaultDeviceType",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			return name == "Stream.withNewDefaultStream"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)

			// Extract device and closure from args
			var deviceArg Expr = &SelectorExpr{
				X:   &Identifier{Name: "mlx"},
				Sel: &Identifier{Name: "GPU"}, // default to GPU
			}
			var closureBody *BlockStmt

			for _, arg := range call.Args {
				if arg.Label == "device" {
					// Transform .cpu/.gpu to mlx.CPU/mlx.GPU
					if sel, ok := arg.Value.(*SelectorExpr); ok && sel.X == nil {
						switch sel.Sel.Name {
						case "cpu":
							deviceArg = &SelectorExpr{
								X:   &Identifier{Name: "mlx"},
								Sel: &Identifier{Name: "CPU"},
							}
						case "gpu":
							deviceArg = &SelectorExpr{
								X:   &Identifier{Name: "mlx"},
								Sel: &Identifier{Name: "GPU"},
							}
						}
					}
				} else if arg.Label == "" {
					// Trailing closure
					if closure, ok := arg.Value.(*ClosureExpr); ok {
						closureBody = closure.Body
					}
				}
			}

			if closureBody == nil {
				// No closure found, return as-is
				return n
			}

			// Build: mlx.WithDefaultDeviceType(mlx.CPU, func() { ... })
			return &CallExpr{
				Fun: ParseFuncExpr("mlx.WithDefaultDeviceType"),
				Args: []CallArg{
					{Value: deviceArg},
					{Value: &FuncLit{
						Params: nil,
						Body:   closureBody,
					}},
				},
			}
		},
	}
}

// NOTE: AsTypeRule is defined in transformers.go (more comprehensive version)

// PhysicalSizeRule transforms x.physicalSize to x.PhysicalSize()
// Swift property: s.physicalSize -> Go method: s.PhysicalSize()
func PhysicalSizeRule() Rule {
	return Rule{
		Name: "physicalSize to PhysicalSize()",
		Match: func(n Node) bool {
			sel, ok := n.(*SelectorExpr)
			if !ok {
				return false
			}
			return sel.Sel.Name == "physicalSize"
		},
		Apply: func(n Node) Node {
			sel := n.(*SelectorExpr)
			return &CallExpr{
				Fun: &SelectorExpr{
					X:   sel.X,
					Sel: &Identifier{Name: "PhysicalSize"},
				},
				Args: nil,
			}
		},
	}
}

// InternalStridesRule transforms x.internalStrides to x.Strides()
// Swift property: s.internalStrides -> Go method: s.Strides()
func InternalStridesRule() Rule {
	return Rule{
		Name: "internalStrides to Strides()",
		Match: func(n Node) bool {
			sel, ok := n.(*SelectorExpr)
			if !ok {
				return false
			}
			return sel.Sel.Name == "internalStrides"
		},
		Apply: func(n Node) Node {
			sel := n.(*SelectorExpr)
			return &CallExpr{
				Fun: &SelectorExpr{
					X:   sel.X,
					Sel: &Identifier{Name: "Strides"},
				},
				Args: nil,
			}
		},
	}
}

// DotValueEnumRule transforms Swift .value(x) implicit member expressions to just x.
// In Swift's NestedItem, .value(x) wraps an array as a leaf item.
// In Go, we use mlx.NewParameterValue(x) when building params, but in dict literals
// the value is used directly.
//
// Swift: ["a": .value(a)] -> Go: nn.P("a", a)
func DotValueEnumRule() Rule {
	return Rule{
		Name: "NestedItem .value() unwrap",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			// Match .value(...) - implicit member access with call
			if sel, ok := call.Fun.(*SelectorExpr); ok {
				// Check for implicit member (X is nil) with name "value"
				if sel.X == nil && sel.Sel != nil && sel.Sel.Name == "value" {
					return len(call.Args) == 1
				}
			}
			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			// Return the unwrapped value
			return call.Args[0].Value
		},
	}
}

// DotArrayEnumRule transforms Swift .array([...]) implicit member expressions to array literals.
// In Swift's NestedItem, .array([...]) wraps an array of nested items.
// In Go, we convert this to a slice of arrays: []*mlx.Array{...}
//
// Swift: .array([.value(a), .value(b)]) -> Go: []*mlx.Array{a, b}
func DotArrayEnumRule() Rule {
	return Rule{
		Name: "NestedItem .array() unwrap",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			// Match .array(...) - implicit member access with call
			if sel, ok := call.Fun.(*SelectorExpr); ok {
				// Check for implicit member (X is nil) with name "array"
				if sel.X == nil && sel.Sel != nil && sel.Sel.Name == "array" {
					return len(call.Args) == 1
				}
			}
			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			// The argument should be an array literal
			if arr, ok := call.Args[0].Value.(*ArrayLit); ok {
				// Transform to []*mlx.Array{...}
				return &TypedArrayLit{
					Type:     "*mlx.Array",
					Elements: arr.Elements,
				}
			}
			// Return the value as-is if not an array literal
			return call.Args[0].Value
		},
	}
}

// ModuleParametersRule transforms Swift ModuleParameters(values: [...]) constructor calls
// to Go nn.P(...) calls.
//
// Swift: ModuleParameters(values: ["a": .value(a), "b": .value(b)])
// Go: nn.P("a", a, "b", b)
//
// The .value() calls are unwrapped by DotValueEnumRule first.
func ModuleParametersRule() Rule {
	return Rule{
		Name: "ModuleParameters constructor",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			return name == "ModuleParameters"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)

			// Look for values: argument which should be a DictLit
			var dictLit *DictLit
			for _, arg := range call.Args {
				if arg.Label == "values" || arg.Label == "" {
					if d, ok := arg.Value.(*DictLit); ok {
						dictLit = d
						break
					}
				}
			}

			if dictLit == nil || len(dictLit.Keys) == 0 {
				// Empty or invalid ModuleParameters - return empty nn.P()
				return &CallExpr{
					Fun:  ParseFuncExpr("nn.P"),
					Args: nil,
				}
			}

			// Build nn.P("key1", val1, "key2", val2, ...) arguments
			var args []CallArg
			for i := range dictLit.Keys {
				// Key should be a string literal
				args = append(args, CallArg{Value: dictLit.Keys[i]})
				// Value should already be unwrapped by DotValueEnumRule
				args = append(args, CallArg{Value: dictLit.Values[i]})
			}

			return &CallExpr{
				Fun:  ParseFuncExpr("nn.P"),
				Args: args,
			}
		},
	}
}

// QuantizeRule transforms Swift quantize(model: m) calls to Go nn.Quantize(m, nil)
// Go signature: nn.Quantize(model Module, opts *QuantizeOptions)
func QuantizeRule() Rule {
	return Rule{
		Name: "quantize to nn.Quantize",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			return name == "quantize"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)

			// Extract model argument
			var model Expr
			for _, arg := range call.Args {
				if arg.Label == "model" || arg.Label == "" {
					model = arg.Value
					break
				}
			}

			if model == nil && len(call.Args) > 0 {
				model = call.Args[0].Value
			}

			// Transform to nn.Quantize(model, nil)
			// Second arg is *QuantizeOptions, nil uses defaults
			return &CallExpr{
				Fun: ParseFuncExpr("nn.Quantize"),
				Args: []CallArg{
					{Value: model},
					{Value: &Identifier{Name: "nil"}},
				},
			}
		},
	}
}

// ModuleReflectRule transforms Swift module methods to Go nn.Reflect* functions.
// Swift: m.children() → Go: nn.ReflectChildren(m)
// Swift: m.leafModules() → Go: nn.ReflectLeafModules(m)
// Swift: m.namedModules() → Go: nn.ReflectNamedModules(m)
// Swift: m.items() → Go: nn.Items(m)
func ModuleReflectRule() Rule {
	methodMap := map[string]string{
		"children":     "nn.Children", // Use Children() which returns ModuleItems (nested structure)
		"Children":     "nn.Children", // Also match capitalized (after PropertyAccessRule)
		"leafModules":  "nn.ReflectLeafModules",
		"LeafModules":  "nn.ReflectLeafModules",
		"namedModules": "nn.ReflectNamedModules",
		"NamedModules": "nn.ReflectNamedModules",
		"items":        "nn.Items", // Transform m.items() to nn.Items(m)
		"Items":        "nn.Items", // Also match capitalized (after PropertyAccessRule)
	}

	return Rule{
		Name: "Module Reflect Methods",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok {
				return false
			}
			_, hasMapping := methodMap[sel.Sel.Name]
			return hasMapping && len(call.Args) == 0
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)
			funcName := methodMap[sel.Sel.Name]
			// Transform m.method() -> nn.ReflectMethod(m)
			return &CallExpr{
				Fun:  ParseFuncExpr(funcName),
				Args: []CallArg{{Value: sel.X}},
			}
		},
	}
}

// ModuleVisitRule transforms Swift m.visit { } to Go nn.Visit(m, func...).
// Swift: m.visit { key, m in ... }
// Go: nn.Visit(m, func(key string, m nn.Module) { ... })
func ModuleVisitRule() Rule {
	return Rule{
		Name: "Module Visit",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok {
				return false
			}
			// Match visit or Visit
			return (sel.Sel.Name == "visit" || sel.Sel.Name == "Visit") && len(call.Args) == 1
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)
			receiver := sel.X

			// Get the closure argument and convert to properly typed function
			closure := call.Args[0].Value

			// Handle ClosureExpr (Swift's { key, m in ... } syntax)
			if closureExpr, ok := closure.(*ClosureExpr); ok {
				// Create new parameters with Go types (key string, mod nn.Module)
				newParams := make([]FuncParam, len(closureExpr.Params))
				for i, param := range closureExpr.Params {
					if i == 0 {
						newParams[i] = FuncParam{Name: param.Name, Type: "string"}
					} else if i == 1 {
						newParams[i] = FuncParam{Name: param.Name, Type: "nn.Module"}
					} else {
						newParams[i] = FuncParam{Name: param.Name, Type: "interface{}"}
					}
				}
				closure = &TypedFuncLit{
					Params: newParams,
					Body:   closureExpr.Body,
				}
			} else if funcLit, ok := closure.(*FuncLit); ok {
				// Handle FuncLit similarly
				newParams := make([]FuncParam, len(funcLit.Params))
				for i, param := range funcLit.Params {
					if i == 0 {
						newParams[i] = FuncParam{Name: param.Name, Type: "string"}
					} else if i == 1 {
						newParams[i] = FuncParam{Name: param.Name, Type: "nn.Module"}
					} else {
						newParams[i] = FuncParam{Name: param.Name, Type: "interface{}"}
					}
				}
				closure = &TypedFuncLit{
					Params: newParams,
					Body:   funcLit.Body,
				}
			}

			// Transform m.visit(closure) -> nn.Visit(m, closure)
			return &CallExpr{
				Fun: ParseFuncExpr("nn.Visit"),
				Args: []CallArg{
					{Value: receiver},
					{Value: closure},
				},
			}
		},
	}
}

// IsTypeCheckRule transforms Swift "x is SomeType" to Go type assertion
// Swift: m.module.child is QuantizedLinear
// Go: func() bool { _, ok := m.Module.Child.(*nn.QuantizedLinear); return ok }()
//
// This creates an immediately-invoked function that performs the type assertion
// and returns the ok boolean, suitable for use in conditionals.
func IsTypeCheckRule() Rule {
	return Rule{
		Name: "is type check",
		Match: func(n Node) bool {
			bin, ok := n.(*BinaryExpr)
			if !ok {
				return false
			}
			return bin.Op == "is"
		},
		Apply: func(n Node) Node {
			bin := n.(*BinaryExpr)

			// Get the type name being checked
			typeName := ""
			if id, ok := bin.Right.(*Identifier); ok {
				typeName = id.Name
			}

			// Map Swift type names to Go type names
			goType := mapTypeForAssertion(typeName)

			// Create an immediately-invoked function that performs the type assertion:
			// func() bool { _, ok := expr.(*Type); return ok }()
			// This is a bit verbose but works correctly in all contexts
			return &CallExpr{
				Fun: &FuncLit{
					Params: nil,
					Body: &BlockStmt{
						List: []Stmt{
							// _, ok := expr.(*Type)
							&DeclStmt{
								Decl: &TupleVarDecl{
									Names: []*Identifier{
										{Name: "_"},
										{Name: "ok"},
									},
									Value: &TypeAssertExpr{
										X:    bin.Left,
										Type: ParseFuncExpr(goType),
									},
								},
							},
							// return ok
							&ReturnStmt{
								Results: []Expr{&Identifier{Name: "ok"}},
							},
						},
					},
				},
				Args: nil,
			}
		},
	}
}

// mapTypeForAssertion maps Swift type names to Go type strings for type assertions
func mapTypeForAssertion(swiftType string) string {
	switch swiftType {
	case "QuantizedLinear":
		return "*nn.QuantizedLinear"
	case "Linear":
		return "*nn.Linear"
	case "Embedding":
		return "*nn.Embedding"
	case "Conv1d":
		return "*nn.Conv1d"
	case "Conv2d":
		return "*nn.Conv2d"
	case "LayerNorm":
		return "*nn.LayerNorm"
	case "RMSNorm":
		return "*nn.RMSNorm"
	case "Sigmoid":
		return "*nn.Sigmoid"
	case "ReLU":
		return "*nn.ReLU"
	case "GELU":
		return "*nn.GELU"
	case "MLXArray":
		return "*mlx.Array"
	default:
		// For custom types, assume it's a pointer type
		return "*" + swiftType
	}
}

// StrideSubscriptRule transforms Swift stride subscript syntax:
// a[stride: N] -> a.MustStrideAxis(N, -1)
// a[stride: N, axis: M] -> a.MustStrideAxis(N, M)
// a[from: K, stride: N, axis: M] -> a.MustStrideAxisFrom(K, N, M)
func StrideSubscriptRule() Rule {
	return Rule{
		Name: "Stride Subscript",
		Match: func(n Node) bool {
			// Match LabeledIndexExpr with stride label
			if labeled, ok := n.(*LabeledIndexExpr); ok {
				return labeled.Label == "stride"
			}
			// Also match IndexExpr that might contain labeled args parsed differently
			if idx, ok := n.(*IndexExpr); ok {
				for _, index := range idx.Indices {
					if call, ok := index.(*CallExpr); ok {
						for _, arg := range call.Args {
							if arg.Label == "stride" {
								return true
							}
						}
					}
				}
			}
			return false
		},
		Apply: func(n Node) Node {
			// Handle LabeledIndexExpr: a[stride: N]
			if labeled, ok := n.(*LabeledIndexExpr); ok {
				// Build MustStrideAxis(stride, axis) call
				// Default axis is -1 (last dimension)
				return &CallExpr{
					Fun: &SelectorExpr{
						X:   labeled.X,
						Sel: &Identifier{Name: "MustStrideAxis"},
					},
					Args: []CallArg{
						{Value: labeled.Value},                       // stride value
						{Value: &BasicLit{Kind: "INT", Value: "-1"}}, // default axis
					},
				}
			}
			return n
		},
	}
}

// DataToByteSliceRule transforms Swift Data([...]) to Go []byte{...}
// Swift: let data = Data([1, 2, 3, 4])
// Go: data := []byte{1, 2, 3, 4}
func DataToByteSliceRule() Rule {
	return Rule{
		Name: "Data to byte slice",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			// Check if it's a call to Data(...)
			if id, ok := call.Fun.(*Identifier); ok {
				return id.Name == "Data"
			}
			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)

			// Data() with no args -> []byte{}
			if len(call.Args) == 0 {
				return &TypedArrayLit{
					Type:     "byte",
					Elements: nil,
				}
			}

			// Data([1, 2, 3, 4]) -> []byte{1, 2, 3, 4}
			if len(call.Args) == 1 {
				// Check if the argument is an array literal
				if arr, ok := call.Args[0].Value.(*ArrayLit); ok {
					return &TypedArrayLit{
						Type:     "byte",
						Elements: arr.Elements,
					}
				}
				// If it's a typed array literal, convert to byte
				if arr, ok := call.Args[0].Value.(*TypedArrayLit); ok {
					return &TypedArrayLit{
						Type:     "byte",
						Elements: arr.Elements,
					}
				}
			}
			return n
		},
	}
}

// MLXNamespaceRule transforms Swift MLX.func(args) to Go mlx.Func(args)
// Swift: MLX.add(a, b) -> Go: mlx.Add(a, b)
// Swift: MLX.ones([1, 2]) -> Go: mlx.Ones([]int{1, 2}, mlx.Float32)
// Swift: MLX.eval(m) -> Go: mlx.Eval(m)
func MLXNamespaceRule() Rule {
	return Rule{
		Name: "MLX namespace",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			// Check for MLX.func pattern
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok {
				return false
			}
			if id, ok := sel.X.(*Identifier); ok {
				return id.Name == "MLX"
			}
			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)
			funcName := sel.Sel.Name

			// Map Swift function names to Go equivalents
			goFuncName := funcName
			needsMust := true

			switch funcName {
			case "add":
				goFuncName = "Add"
				needsMust = false
			case "subtract":
				goFuncName = "Subtract"
				needsMust = false
			case "multiply":
				goFuncName = "Multiply"
				needsMust = false
			case "divide":
				goFuncName = "Divide"
				needsMust = false
			case "ones":
				goFuncName = "Ones"
				needsMust = false
				// Add default dtype if only shape is provided
				if len(call.Args) == 1 {
					call.Args = append(call.Args, CallArg{Value: ParseFuncExpr("mlx.Float32")})
				}
			case "zeros":
				goFuncName = "Zeros"
				needsMust = false
				// Add default dtype if only shape is provided
				if len(call.Args) == 1 {
					call.Args = append(call.Args, CallArg{Value: ParseFuncExpr("mlx.Float32")})
				}
			case "eval":
				goFuncName = "Eval"
				needsMust = false
			case "compile":
				goFuncName = "Compile"
				needsMust = false
			case "save":
				// MLX.save(array: x, url: y) → mlx.Save(y, x)
				// MLX.save(arrays: x, url: y) → mlx.SaveSafetensors(y, x, nil)
				// Check for arrays: vs array: label to determine which function
				hasArrays := false
				var arrayArg, urlArg Expr
				for _, arg := range call.Args {
					switch arg.Label {
					case "arrays":
						hasArrays = true
						arrayArg = arg.Value
					case "array":
						arrayArg = arg.Value
					case "url":
						urlArg = arg.Value
					}
				}
				if urlArg != nil && arrayArg != nil {
					if hasArrays {
						// SaveSafetensors(path, tensors, metadata)
						call.Fun = &SelectorExpr{
							X:   &Identifier{Name: "mlx"},
							Sel: &Identifier{Name: "SaveSafetensors"},
						}
						call.Args = []CallArg{
							{Value: urlArg},
							{Value: arrayArg},
							{Value: &Identifier{Name: "nil"}}, // metadata
						}
					} else {
						// Save(path, array)
						call.Fun = &SelectorExpr{
							X:   &Identifier{Name: "mlx"},
							Sel: &Identifier{Name: "Save"},
						}
						call.Args = []CallArg{
							{Value: urlArg},
							{Value: arrayArg},
						}
					}
					return call
				}
				goFuncName = "Save"
				needsMust = false
			case "loadArray":
				goFuncName = "Load" // Go function is Load, not LoadArray
				needsMust = false
			case "loadArrays":
				goFuncName = "LoadSafetensors" // Go function is LoadSafetensors
				needsMust = false
			default:
				// For unknown functions, capitalize and add Must prefix
				if len(funcName) > 0 {
					goFuncName = "Must" + strings.ToUpper(funcName[:1]) + funcName[1:]
				}
			}

			// Don't double-add Must
			if !needsMust && strings.HasPrefix(goFuncName, "Must") {
				goFuncName = goFuncName[4:] // Remove "Must" prefix
			}

			call.Fun = &SelectorExpr{
				X:   &Identifier{Name: "mlx"},
				Sel: &Identifier{Name: goFuncName},
			}
			return call
		},
	}
}

// DTypeAllCasesRule transforms DType.allCases to a literal slice of all DType values
func DTypeAllCasesRule() Rule {
	return Rule{
		Name: "DType.allCases to literal",
		Match: func(n Node) bool {
			sel, ok := n.(*SelectorExpr)
			if !ok {
				return false
			}
			if sel.Sel.Name != "allCases" && sel.Sel.Name != "AllCases" {
				return false
			}
			if id, ok := sel.X.(*Identifier); ok {
				return id.Name == "DType" || id.Name == "Dtype" || id.Name == "mlx"
			}
			return false
		},
		Apply: func(n Node) Node {
			// Return a TypedArrayLit with all DType values
			// []mlx.Dtype{mlx.Bool, mlx.Uint8, ..., mlx.Complex64}
			return &TypedArrayLit{
				Type: "mlx.Dtype",
				Elements: []Expr{
					ParseFuncExpr("mlx.Bool"),
					ParseFuncExpr("mlx.Uint8"),
					ParseFuncExpr("mlx.Uint16"),
					ParseFuncExpr("mlx.Uint32"),
					ParseFuncExpr("mlx.Uint64"),
					ParseFuncExpr("mlx.Int8"),
					ParseFuncExpr("mlx.Int16"),
					ParseFuncExpr("mlx.Int32"),
					ParseFuncExpr("mlx.Int64"),
					ParseFuncExpr("mlx.Float16"),
					ParseFuncExpr("mlx.Float32"),
					ParseFuncExpr("mlx.Float64"),
					ParseFuncExpr("mlx.Bfloat16"),
					ParseFuncExpr("mlx.Complex64"),
				},
			}
		},
	}
}

// ActivationModuleRule transforms Swift activation module constructors to Go nn.New* constructors.
// Swift has Sigmoid(), ReLU(), etc. as Module classes, while Go has nn.NewSigmoid(), nn.NewReLU(), etc.
func ActivationModuleRule() Rule {
	// Map Swift activation names to Go constructor names
	activationMap := map[string]string{
		"Sigmoid":    "nn.NewSigmoid",
		"LogSigmoid": "nn.NewLogSigmoid",
		"ReLU":       "nn.NewReLU",
		"Tanh":       "nn.NewTanh",
		"GELU":       "nn.NewGELU",
		"SiLU":       "nn.NewSiLU",
		"Mish":       "nn.NewMish",
	}

	return Rule{
		Name: "activation module constructor",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			_, found := activationMap[name]
			// Only match parameterless calls (activation module constructors take no args)
			return found && len(call.Args) == 0
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			name := getFuncNameFromCall(call)
			goName := activationMap[name]

			return &CallExpr{
				Fun:  ParseFuncExpr(goName),
				Args: nil,
			}
		},
	}
}

// ImplicitStrideRule transforms Swift .stride(by: N) to mlx.Stride(N).
// This is an implicit member expression used in array subscript indexing.
// Swift: a[.stride(by: 2)] -> Go: a.MustIndex(mlx.Stride(2))
// Swift: a[.stride(by: -1)] -> Go: a.MustIndex(mlx.Stride(-1))
func ImplicitStrideRule() Rule {
	return Rule{
		Name: "Implicit Stride",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok || len(call.Args) != 1 {
				return false
			}
			// Check for implicit member expression .stride
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok || sel.X != nil || sel.Sel.Name != "stride" {
				return false
			}
			// Check for "by:" label
			return call.Args[0].Label == "by"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			// Transform .stride(by: N) to mlx.Stride(N)
			return &CallExpr{
				Fun: ParseFuncExpr("mlx.Stride"),
				Args: []CallArg{
					{Value: call.Args[0].Value},
				},
			}
		},
	}
}

// ImplicitEllipsisRule transforms Swift .ellipsis to mlx.Ellipsis.
// This is an implicit member expression used in array subscript indexing.
// Swift: a[.ellipsis, 0] -> Go: a.MustIndex(mlx.Ellipsis, 0)
func ImplicitEllipsisRule() Rule {
	return Rule{
		Name: "Implicit Ellipsis",
		Match: func(n Node) bool {
			// Check for SelectorExpr with nil X and Sel.Name == "ellipsis"
			sel, ok := n.(*SelectorExpr)
			if !ok || sel.X != nil {
				return false
			}
			return sel.Sel.Name == "ellipsis"
		},
		Apply: func(n Node) Node {
			// Transform .ellipsis to mlx.Ellipsis
			return &SelectorExpr{
				X:   &Identifier{Name: "mlx"},
				Sel: &Identifier{Name: "Ellipsis"},
			}
		},
	}
}

// ImplicitNewAxisRule transforms Swift .newAxis to mlx.NewAxis.
// This is an implicit member expression used in array subscript indexing.
// Swift: a[.newAxis, 0] -> Go: a.MustIndex(mlx.NewAxis, 0)
func ImplicitNewAxisRule() Rule {
	return Rule{
		Name: "Implicit NewAxis",
		Match: func(n Node) bool {
			// Check for SelectorExpr with nil X and Sel.Name == "newAxis"
			sel, ok := n.(*SelectorExpr)
			if !ok || sel.X != nil {
				return false
			}
			return sel.Sel.Name == "newAxis"
		},
		Apply: func(n Node) Node {
			// Transform .newAxis to mlx.NewAxis
			return &SelectorExpr{
				X:   &Identifier{Name: "mlx"},
				Sel: &Identifier{Name: "NewAxis"},
			}
		},
	}
}

// QuantizationModeImplicitMemberRule transforms Swift quantization mode implicit members.
// Swift: .affine, .Affine -> Go: mlx.QuantizationModeAffine
// Swift: .mxfp4, .Mxfp4 -> Go: mlx.QuantizationModeMxfp4
func QuantizationModeImplicitMemberRule() Rule {
	modeMap := map[string]string{
		"affine": "QuantizationModeAffine",
		"Affine": "QuantizationModeAffine",
		"mxfp4":  "QuantizationModeMxfp4",
		"Mxfp4":  "QuantizationModeMxfp4",
	}
	return Rule{
		Name: "Quantization Mode Implicit Member",
		Match: func(n Node) bool {
			sel, ok := n.(*SelectorExpr)
			if !ok || sel.X != nil {
				return false
			}
			_, hasMapping := modeMap[sel.Sel.Name]
			return hasMapping
		},
		Apply: func(n Node) Node {
			sel := n.(*SelectorExpr)
			goConst := modeMap[sel.Sel.Name]
			return &SelectorExpr{
				X:   &Identifier{Name: "mlx"},
				Sel: &Identifier{Name: goConst},
			}
		},
	}
}

// ComplexConstructorRule transforms Swift Complex(real, imag) to Go complex(real, imag).
// Swift: Complex(3, 4) -> Go: complex(3, 4) or complex64(3+4i)
// Swift: [Complex<Float>] -> Go: []complex64
func ComplexConstructorRule() Rule {
	return Rule{
		Name: "Complex Constructor",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			if id, ok := call.Fun.(*Identifier); ok {
				return id.Name == "Complex" && len(call.Args) == 2
			}
			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			// Transform Complex(real, imag) to complex(real, imag)
			return &CallExpr{
				Fun: &Identifier{Name: "complex"},
				Args: []CallArg{
					{Value: call.Args[0].Value},
					{Value: call.Args[1].Value},
				},
			}
		},
	}
}

// MLXArrayRangeRule transforms MLXArray(0 ..< 9) to mlx.Arange(0, 9, 1, mlx.Int32)
// Also handles typed ranges: MLXArray(Int16(3) ... Int16(6)) -> mlx.Arange(3, 7, 1, mlx.Int16)
// This handles Swift range operator in array constructors to create sequences.
func MLXArrayRangeRule() Rule {
	// Map Swift type names to mlx dtype constants
	swiftTypeToMlxDtype := map[string]string{
		"Int":     "mlx.Int32",
		"Int8":    "mlx.Int8",
		"Int16":   "mlx.Int16",
		"Int32":   "mlx.Int32",
		"Int64":   "mlx.Int64",
		"UInt":    "mlx.Uint32",
		"UInt8":   "mlx.Uint8",
		"UInt16":  "mlx.Uint16",
		"UInt32":  "mlx.Uint32",
		"UInt64":  "mlx.Uint64",
		"Float":   "mlx.Float32",
		"Float32": "mlx.Float32",
		"Float16": "mlx.Float16",
		"Double":  "mlx.Float64",
	}

	// Helper to extract value and dtype from a potentially typed expression
	// Int16(3) -> (3, "mlx.Int16"), 3 -> (3, "")
	extractValueAndDtype := func(expr Expr) (Expr, string) {
		if call, ok := expr.(*CallExpr); ok {
			if id, ok := call.Fun.(*Identifier); ok {
				if dtype, found := swiftTypeToMlxDtype[id.Name]; found && len(call.Args) == 1 {
					// This is a type cast like Int16(3) - extract the inner value
					return call.Args[0].Value, dtype
				}
			}
		}
		return expr, ""
	}

	// Map type-specific labels to mlx dtype constants
	typeLabelToDtype := map[string]string{
		"int64":   "mlx.Int64",
		"uint64":  "mlx.Uint64",
		"float64": "mlx.Float64",
		"int32":   "mlx.Int32",
		"uint32":  "mlx.Uint32",
		"float32": "mlx.Float32",
		"int16":   "mlx.Int16",
		"uint16":  "mlx.Uint16",
		"int8":    "mlx.Int8",
		"uint8":   "mlx.Uint8",
	}

	return Rule{
		Name: "MLXArray Range Constructor",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			if !matchesFuncName(call.Fun, "MLXArray") {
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
			rangeExpr := call.Args[0].Value.(*BinaryExpr)
			start := rangeExpr.Left
			end := rangeExpr.Right
			isClosedRange := rangeExpr.Op == "..."

			// Check for type-specific label (int64:, uint64:, etc.)
			labelDtype := ""
			if dtype, hasLabel := typeLabelToDtype[call.Args[0].Label]; hasLabel {
				labelDtype = dtype
			}

			// Extract values and detect dtype from type casts
			startVal, startDtype := extractValueAndDtype(start)
			endVal, endDtype := extractValueAndDtype(end)

			// Use detected dtype: label dtype > start's type > end's type > default Int32
			dtype := "mlx.Int32"
			if labelDtype != "" {
				dtype = labelDtype
			} else if startDtype != "" {
				dtype = startDtype
			} else if endDtype != "" {
				dtype = endDtype
			}

			// For closed range (...), we need end+1 since Arange is half-open
			var endArg Expr
			if isClosedRange {
				// end + 1 for closed range
				endArg = &BinaryExpr{
					Left:  endVal,
					Op:    "+",
					Right: &BasicLit{Kind: "INT", Value: "1"},
				}
			} else {
				endArg = endVal
			}

			// MLXArray(0 ..< 9) -> mlx.Arange(0, 9, 1, mlx.Int32)
			// For ..< (half-open range), end is exclusive - Arange(start, stop) is half-open
			// For ... (closed range), we add 1 to end to make it inclusive
			arangeCall := &CallExpr{
				Fun: ParseFuncExpr("mlx.Arange"),
				Args: []CallArg{
					{Value: &CallExpr{Fun: ParseFuncExpr("float64"), Args: []CallArg{{Value: startVal}}}},
					{Value: &CallExpr{Fun: ParseFuncExpr("float64"), Args: []CallArg{{Value: endArg}}}},
					{Value: &BasicLit{Kind: "FLOAT", Value: "1.0"}}, // step
					{Value: &Identifier{Name: dtype}},               // dtype
				},
			}
			// If there's a second argument (shape), wrap with mlx.Reshape(...).
			// MLXArray(0 ..< 512, [8, 8, 8]) -> mlx.Reshape(mlx.Arange(0, 512, 1, mlx.Int32), 8, 8, 8)
			if len(call.Args) >= 2 {
				return &CallExpr{
					Fun:  ParseFuncExpr("mlx.Reshape"),
					Args: appendVariadicInts([]CallArg{{Value: arangeCall}}, call.Args[1].Value),
				}
			}
			return arangeCall
		},
	}
}

// hasStrideLabels checks if arguments contain stride-style labels (from, to, by)
func hasStrideLabels(args []CallArg) bool {
	hasFrom, hasTo, hasBy := false, false, false
	for _, arg := range args {
		switch arg.Label {
		case "from":
			hasFrom = true
		case "to":
			hasTo = true
		case "by":
			hasBy = true
		}
	}
	return hasFrom && hasTo && hasBy
}

func appendVariadicInts(args []CallArg, value Expr) []CallArg {
	switch v := value.(type) {
	case *ArrayLit:
		for _, elem := range v.Elements {
			args = append(args, CallArg{Value: elem})
		}
	case *TypedArrayLit:
		if v.Type == "int" {
			for _, elem := range v.Elements {
				args = append(args, CallArg{Value: elem})
			}
			return args
		}
		args = append(args, CallArg{Value: v, Variadic: true})
	default:
		args = append(args, CallArg{Value: value, Variadic: true})
	}
	return args
}

// MLXArrayConstructorRule translates MLXArray(x) to mlx.NewArray([]T{x})
// MLXArray([1,2,3], [2,3]) -> mlx.NewArray([]int{1,2,3}, 2, 3) with variadic shape
// MLXArray(converting: [...]) -> mlx.NewArray([]float32{...}) for float conversion
// MLXArray(mlx.Arange(...), [shape]) -> mlx.Reshape(mlx.Arange(...), shape...)
func MLXArrayConstructorRule() Rule {
	// Helper to check if array contains any float literals
	containsFloats := func(arr *ArrayLit) bool {
		for _, elem := range arr.Elements {
			if lit, ok := elem.(*BasicLit); ok && lit.Kind == "FLOAT" {
				return true
			}
			// Also check for negative floats (UnaryExpr with FLOAT)
			if unary, ok := elem.(*UnaryExpr); ok && unary.Op == "-" {
				if lit, ok := unary.X.(*BasicLit); ok && lit.Kind == "FLOAT" {
					return true
				}
			}
		}
		return false
	}

	// Helper to check if array contains boolean literals (true/false)
	containsBools := func(arr *ArrayLit) bool {
		for _, elem := range arr.Elements {
			if id, ok := elem.(*Identifier); ok {
				if id.Name == "true" || id.Name == "false" {
					return true
				}
			}
		}
		return false
	}

	// Helper to check if expression is a range conversion like (0 ..< 10).asInt32
	// or already transformed mlx.Arange call
	isRangeOrArrayCall := func(expr Expr) bool {
		// Check for (range).asInt32 pattern - original Swift before transformation
		if sel, ok := expr.(*SelectorExpr); ok {
			if sel.Sel.Name == "asInt32" || sel.Sel.Name == "asFloat32" {
				// Check if X is a paren expr containing a range
				if paren, ok := sel.X.(*ParenExpr); ok {
					if bin, ok := paren.X.(*BinaryExpr); ok {
						if bin.Op == "..<" || bin.Op == "..." {
							return true
						}
					}
				}
			}
		}

		// Check for already transformed mlx.Arange, mlx.Zeros, etc.
		call, ok := expr.(*CallExpr)
		if !ok {
			return false
		}
		if sel, ok := call.Fun.(*SelectorExpr); ok {
			if id, ok := sel.X.(*Identifier); ok && id.Name == "mlx" {
				arrayFuncs := map[string]bool{
					"MustArange": true, "Arange": true,
					"MustZeros": true, "Zeros": true,
					"MustOnes": true, "Ones": true,
					"MustFull": true, "Full": true,
				}
				return arrayFuncs[sel.Sel.Name]
			}
		}
		return false
	}

	// Helper to transform range.asInt32 to mlx.Arange call
	transformRangeToArange := func(expr Expr) Expr {
		sel, ok := expr.(*SelectorExpr)
		if !ok {
			return expr
		}

		// Determine dtype from suffix
		var dtype string
		switch sel.Sel.Name {
		case "asInt32":
			dtype = "mlx.Int32"
		case "asFloat32":
			dtype = "mlx.Float32"
		default:
			dtype = "mlx.Int32"
		}

		// Extract range from paren expr
		paren, ok := sel.X.(*ParenExpr)
		if !ok {
			return expr
		}
		bin, ok := paren.X.(*BinaryExpr)
		if !ok {
			return expr
		}

		// Build mlx.Arange(start, stop, 1, dtype)
		return &CallExpr{
			Fun: ParseFuncExpr("mlx.Arange"),
			Args: []CallArg{
				{Value: bin.Left},
				{Value: bin.Right},
				{Value: &BasicLit{Kind: "INT", Value: "1"}},
				{Value: &Identifier{Name: dtype}},
			},
		}
	}

	return Rule{
		Name: "MLXArray Constructor",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			return matchesFuncName(call.Fun, "MLXArray")
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)

			// Special case: MLXArray(real: X, imaginary: Y) -> mlx.NewArray([]complex64{complex(float32(X), float32(Y))})
			if len(call.Args) == 2 && call.Args[0].Label == "real" && call.Args[1].Label == "imaginary" {
				complexVal := &CallExpr{
					Fun: &Identifier{Name: "complex"},
					Args: []CallArg{
						{Value: &CallExpr{Fun: &Identifier{Name: "float32"}, Args: []CallArg{{Value: call.Args[0].Value}}}},
						{Value: &CallExpr{Fun: &Identifier{Name: "float32"}, Args: []CallArg{{Value: call.Args[1].Value}}}},
					},
				}
				return &CallExpr{
					Fun: ParseFuncExpr("mlx.NewArray"),
					Args: []CallArg{
						{Value: &TypedArrayLit{
							Type:     "complex64",
							Elements: []Expr{complexVal},
						}},
					},
				}
			}

			// Special case: MLXArray(Complex(X, Y)) or MLXArray(complex(X, Y))
			// -> mlx.NewArray([]complex64{complex(float32(X), float32(Y))})
			if len(call.Args) == 1 {
				if c, ok := call.Args[0].Value.(*CallExpr); ok {
					if id, ok := c.Fun.(*Identifier); ok && (id.Name == "complex" || id.Name == "Complex") && len(c.Args) == 2 {
						complexVal := &CallExpr{
							Fun: &Identifier{Name: "complex"},
							Args: []CallArg{
								{Value: &CallExpr{Fun: &Identifier{Name: "float32"}, Args: []CallArg{{Value: c.Args[0].Value}}}},
								{Value: &CallExpr{Fun: &Identifier{Name: "float32"}, Args: []CallArg{{Value: c.Args[1].Value}}}},
							},
						}
						return &CallExpr{
							Fun: ParseFuncExpr("mlx.NewArray"),
							Args: []CallArg{
								{Value: &TypedArrayLit{
									Type:     "complex64",
									Elements: []Expr{complexVal},
								}},
							},
						}
					}
				}
			}

			// Special case: MLXArray(d.data, d.shape) -> mlx.NewArrayFromData(d)
			if len(call.Args) >= 2 {
				sel1, ok1 := call.Args[0].Value.(*SelectorExpr)
				sel2, ok2 := call.Args[1].Value.(*SelectorExpr)
				if ok1 && ok2 {
					name1 := sel1.Sel.Name
					name2 := sel2.Sel.Name
					if (name1 == "data" || name1 == "Data") && (name2 == "shape" || name2 == "Shape") {
						// Simple check that X corresponds to same variable (roughly)
						// We assume for generated tests this pattern indicates ArrayData usage
						return &CallExpr{
							Fun:  ParseFuncExpr("mlx.NewArrayFromData"),
							Args: []CallArg{{Value: sel1.X}},
						}
					}
				}
			}

			// Special case: MLXArray([0,1,2].asInt32) or MLXArray([0,1,2].asInt32, [shape])
			// The argument is a SelectorExpr like [0,1,2].asInt32 where X is ArrayLit
			// Transform to mlx.NewArray([]int32{...}) or mlx.Reshape(mlx.NewArray([]int32{...}), shape...)
			if len(call.Args) >= 1 {
				if sel, ok := call.Args[0].Value.(*SelectorExpr); ok {
					// Check if it's [array].asInt32/asFloat32 etc
					typeShorthands := map[string]string{
						"asInt32":   "int32",
						"asInt64":   "int64",
						"asUInt8":   "uint8",
						"asUInt32":  "uint32",
						"asFloat32": "float32",
						"asFloat64": "float64",
					}
					if goType, hasShorthand := typeShorthands[sel.Sel.Name]; hasShorthand {
						if arr, isArray := sel.X.(*ArrayLit); isArray {
							// Create the typed array literal
							typedArr := &TypedArrayLit{
								Type:     goType,
								Elements: arr.Elements,
							}
							newArrayCall := &CallExpr{
								Fun:  ParseFuncExpr("mlx.NewArray"),
								Args: []CallArg{{Value: typedArr}},
							}

							// If there's a shape argument, apply mlx.Reshape.
							if len(call.Args) >= 2 {
								return &CallExpr{
									Fun:  ParseFuncExpr("mlx.Reshape"),
									Args: appendVariadicInts([]CallArg{{Value: newArrayCall}}, call.Args[1].Value),
								}
							}
							// No shape argument, just return mlx.NewArray
							return newArrayCall
						}
					}
				}
			}

			// Special case: MLXArray((0..<10).asInt32, [shape]) -> mlx.Reshape(mlx.Arange(...), shape...)
			// Handles both original Swift pattern and already-transformed calls
			if len(call.Args) >= 2 && isRangeOrArrayCall(call.Args[0].Value) {
				// Transform the range expression to arange call if needed
				arrayExpr := call.Args[0].Value
				if _, ok := arrayExpr.(*SelectorExpr); ok {
					// It's the original Swift pattern, transform it
					arrayExpr = transformRangeToArange(arrayExpr)
				}

				return &CallExpr{
					Fun:  ParseFuncExpr("mlx.Reshape"),
					Args: appendVariadicInts([]CallArg{{Value: arrayExpr}}, call.Args[1].Value),
				}
			}

			call.Fun = ParseFuncExpr("mlx.NewArray")

			// Check for "converting:" label which forces float32 type
			// Also check for type-specific labels like "int64:", "uint64:", "float64:" etc.
			useFloat := false
			dtypeArg := ""
			// Map type-specific labels to dtype names
			typeLabelMap := map[string]string{
				"int64":   "int64",
				"uint64":  "uint64",
				"float64": "float64",
				"int32":   "int32",
				"uint32":  "uint32",
				"float32": "float32",
				"int16":   "int16",
				"uint16":  "uint16",
				"int8":    "int8",
				"uint8":   "uint8",
			}
			for i := 0; i < len(call.Args); i++ {
				if call.Args[i].Label == "converting" {
					useFloat = true
					call.Args[i].Label = "" // Strip the label
				}
				if call.Args[i].Label == "dtype" {
					// Get dtype value
					if sel, ok := call.Args[i].Value.(*SelectorExpr); ok {
						// .int32 -> "int32"
						dtypeArg = sel.Sel.Name
					} else if id, ok := call.Args[i].Value.(*Identifier); ok {
						dtypeArg = id.Name
					}
					// Remove dtype arg from call
					call.Args = append(call.Args[:i], call.Args[i+1:]...)
					i-- // Adjust index after removal
				}
				// Handle type-specific labels: int64:, uint64:, float64:, etc.
				// Swift pattern: MLXArray(int64: 500) or MLXArray(int64: [1, 2, 3])
				if dtype, isTypeLabel := typeLabelMap[call.Args[i].Label]; isTypeLabel {
					dtypeArg = dtype
					call.Args[i].Label = "" // Strip the label
				}
			}

			// Handle scalar arguments: MLXArray(scalar) -> mlx.NewArrayFromScalar(scalar, dtype)
			// Creates a true scalar (shape []) instead of 1D array (shape [1])
			if len(call.Args) == 1 {
				arg := call.Args[0].Value

				// Special case: MLXArray(strideSequence(...)) or MLXArray(stride(from:to:by:)) should use mlx.NewArray
				if callExpr, ok := arg.(*CallExpr); ok {
					// Check for already-transformed strideSequence/strideSequenceFloat32
					if id, ok := callExpr.Fun.(*Identifier); ok && (id.Name == "strideSequence" || id.Name == "StrideSequence" || id.Name == "strideSequenceFloat32") {
						// Transform to mlx.NewArray(strideSequence(...) or strideSequenceFloat32(...))
						call.Fun = ParseFuncExpr("mlx.NewArray")
						// The original dtype argument (if any) is now the second argument of NewArray
						if dtypeArg != "" {
							call.Args = []CallArg{
								{Value: arg},
								{Value: ParseFuncExpr(dtypeArg)}, // Add dtype as second arg
							}
						} else {
							call.Args = []CallArg{
								{Value: arg},
							}
						}
						return call
					}
					// Also check for original stride(from:to:by:) pattern (pre-order, not yet transformed)
					if id, ok := callExpr.Fun.(*Identifier); ok && id.Name == "stride" && hasStrideLabels(callExpr.Args) {
						// Transform stride(from:to:by:) to strideSequence(from, to, by) inline
						var from, to, by Expr
						isFloat := false
						for _, strideArg := range callExpr.Args {
							val := strideArg.Value
							// Check for float casts and unwrap
							if castCall, ok := val.(*CallExpr); ok {
								if castId, ok := castCall.Fun.(*Identifier); ok {
									if castId.Name == "float32" || castId.Name == "float64" || castId.Name == "Float" {
										if strideArg.Label == "from" {
											isFloat = true
										}
										if len(castCall.Args) > 0 {
											val = castCall.Args[0].Value
										}
									}
								}
							}
							switch strideArg.Label {
							case "from":
								from = val
							case "to":
								to = val
							case "by":
								by = val
							}
						}
						funcName := "strideSequence"
						if isFloat {
							funcName = "strideSequenceFloat32"
						}
						strideCall := &CallExpr{
							Fun: &Identifier{Name: funcName},
							Args: []CallArg{
								{Value: from},
								{Value: to},
								{Value: by},
							},
						}
						call.Fun = ParseFuncExpr("mlx.NewArray")
						call.Args = []CallArg{{Value: strideCall}}
						return call
					}
				}

				// Check if it's a scalar expression (not an array literal)
				isArrayLit := false
				switch arg.(type) {
				case *ArrayLit, *TypedArrayLit:
					isArrayLit = true
				}

				if !isArrayLit {
					// For scalar values, use NewArrayFromScalar to create a true scalar (shape [])
					// not a 1D array with shape [1]
					// MLXArray(2) -> mlx.NewArrayFromScalar(2, mlx.Int32)
					// MLXArray(2.0) -> mlx.NewArrayFromScalar(2.0, mlx.Float32)
					if lit, ok := arg.(*BasicLit); ok {
						call.Fun = ParseFuncExpr("mlx.NewArrayFromScalar")
						// Determine dtype from literal type or explicit dtype arg
						var dtype string
						if dtypeArg != "" {
							// Map dtype name to mlx constant
							dtypeMap := map[string]string{
								"int32":   "mlx.Int32",
								"int64":   "mlx.Int64",
								"float32": "mlx.Float32",
								"float64": "mlx.Float64",
								"uint8":   "mlx.Uint8",
								"uint32":  "mlx.Uint32",
							}
							if d, ok := dtypeMap[dtypeArg]; ok {
								dtype = d
							} else {
								dtype = "mlx.Int32"
							}
						} else if lit.Kind == "FLOAT" {
							// Smart inference: check if fits in Float32
							val64, err := strconv.ParseFloat(lit.Value, 64)
							if err == nil {
								// Check for lossless conversion to float32
								// Note: strconv.ParseFloat handles infinity correctly
								val32 := float32(val64)
								if float64(val32) == val64 {
									dtype = "mlx.Float32"
								} else {
									dtype = "mlx.Float64"
								}
							} else {
								// Fallback to Float64 on parse error (unlikely)
								dtype = "mlx.Float64"
							}
						} else {
							dtype = "mlx.Int32"
						}
						call.Args = []CallArg{
							{Value: lit},
							{Value: &Identifier{Name: dtype}},
						}
						return call
					} else if unary, ok := arg.(*UnaryExpr); ok && unary.Op == "-" {
						// Handle negative literals like -2 or -3.14
						call.Fun = ParseFuncExpr("mlx.NewArrayFromScalar")
						var dtype string
						if dtypeArg != "" {
							dtypeMap := map[string]string{
								"int32":   "mlx.Int32",
								"int64":   "mlx.Int64",
								"float32": "mlx.Float32",
								"float64": "mlx.Float64",
								"uint8":   "mlx.Uint8",
								"uint32":  "mlx.Uint32",
							}
							if d, ok := dtypeMap[dtypeArg]; ok {
								dtype = d
							} else {
								dtype = "mlx.Int32"
							}
						} else if innerLit, ok := unary.X.(*BasicLit); ok && innerLit.Kind == "FLOAT" {
							dtype = "mlx.Float64"
						} else {
							dtype = "mlx.Int32"
						}
						call.Args = []CallArg{
							{Value: unary},
							{Value: &Identifier{Name: dtype}},
						}
						return call
					} else if id, ok := arg.(*Identifier); ok {
						// Check if identifier refers to a primitive slice variable using TypeContext
						if tc := GetCurrentTypeContext(); tc != nil {
							if tc.GetVar(id.Name) == TypePrimitiveSlice {
								// Use NewArray for slice variables
								call.Fun = ParseFuncExpr("mlx.NewArray")
								// Don't add dtype - NewArray infers from slice type
								return call
							}
						}
						// For other identifiers, use NewArrayFromScalar
						call.Fun = ParseFuncExpr("mlx.NewArrayFromScalar")
						call.Args = append(call.Args, CallArg{Value: &Identifier{Name: "mlx.Float64"}})
						return call
					} else {
						// For other scalar expressions (like -math.Inf(1)), use NewArrayFromScalar
						call.Fun = ParseFuncExpr("mlx.NewArrayFromScalar")
						// Add dtype argument (Float64 by default for infinity/nan)
						call.Args = append(call.Args, CallArg{Value: &Identifier{Name: "mlx.Float64"}})
						return call
					}
				}
			}

			// Determine array element type based on contents, "converting:" label, or type-specific label
			if len(call.Args) >= 1 {
				if arr, ok := call.Args[0].Value.(*ArrayLit); ok {
					// If explicit dtype from type label (int64:, uint64:, etc.), use that
					if dtypeArg != "" {
						call.Args[0].Value = &TypedArrayLit{
							Type:     dtypeArg,
							Elements: arr.Elements,
						}
					} else if useFloat || containsFloats(arr) {
						// If "converting:" was used OR array contains floats, use float32
						call.Args[0].Value = &TypedArrayLit{
							Type:     "float32",
							Elements: arr.Elements,
						}
					} else if containsBools(arr) {
						// For boolean arrays like [false, true, false, true], use bool
						call.Args[0].Value = &TypedArrayLit{
							Type:     "bool",
							Elements: arr.Elements,
						}
					} else {
						// For integer arrays, use int (Go will infer int type)
						call.Args[0].Value = &TypedArrayLit{
							Type:     "int",
							Elements: arr.Elements,
						}
					}
				}
			}

			// Handle shape argument: MLXArray([1,2,3], [2,3]) -> mlx.NewArray([]int{1,2,3}, 2, 3)
			// The second argument should be unpacked from array to variadic
			if len(call.Args) >= 2 {
				shapeArg := call.Args[1].Value
				if arr, ok := shapeArg.(*ArrayLit); ok {
					// Replace the shape array with variadic args
					newArgs := []CallArg{call.Args[0]} // keep data arg
					for _, elem := range arr.Elements {
						newArgs = append(newArgs, CallArg{Value: elem})
					}
					call.Args = newArgs
				}
			}
			return call
		},
	}
}

// ItemMetatypeRule transforms .item(Type.self) to mlx.ItemAs[goType](receiver)
// e.g., a.item(Float.self) -> mlx.ItemAs[float32](a)
func ItemMetatypeRule() Rule {
	// Map Swift metatypes to Go type parameters
	metatypeMap := map[string]string{
		"Float":   "float32",
		"Float32": "float32",
		"Float64": "float64",
		"Int":     "int32", // Swift Int maps to int32 for MLX
		"Int32":   "int32",
		"Int64":   "int64",
		"Bool":    "bool",
		"UInt8":   "uint8",
		"UInt32":  "uint32",
		"Complex": "complex64",
	}

	return Rule{
		Name: "Item Metatype",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok || len(call.Args) != 1 {
				return false
			}
			// Check if method is .item
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok || sel.Sel.Name != "item" {
				return false
			}
			// Check if arg is Type.self (SelectorExpr with Sel.Name == "self")
			argSel, ok := call.Args[0].Value.(*SelectorExpr)
			if !ok || argSel.Sel.Name != "self" {
				return false
			}
			// Check if the type is one we know
			typeId, ok := argSel.X.(*Identifier)
			if !ok {
				return false
			}
			_, known := metatypeMap[typeId.Name]
			return known
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)
			receiver := sel.X
			argSel := call.Args[0].Value.(*SelectorExpr)
			typeId := argSel.X.(*Identifier)
			goType := metatypeMap[typeId.Name]

			// Map Go type to mlx.Dtype constant for Astype call
			dtypeMap := map[string]string{
				"float32":   "mlx.Float32",
				"float64":   "mlx.Float64",
				"int32":     "mlx.Int32",
				"int64":     "mlx.Int64",
				"uint8":     "mlx.Uint8",
				"uint32":    "mlx.Uint32",
				"bool":      "mlx.Bool",
				"complex64": "mlx.Complex64",
			}

			// Wrap receiver in Astype to convert dtype before extracting value
			// This matches Swift's behavior where .item(Float.self) does type conversion
			astypeReceiver := &CallExpr{
				Fun: &SelectorExpr{
					X:   receiver,
					Sel: &Identifier{Name: "MustAstype"},
				},
				Args: []CallArg{
					{Value: &Identifier{Name: dtypeMap[goType]}},
				},
			}

			// complex64 uses a separate function since it's not in ItemAs type constraint
			if goType == "complex64" {
				return &CallExpr{
					Fun:  &Identifier{Name: "mlx.MustItemAsComplex64"},
					Args: []CallArg{{Value: astypeReceiver}},
				}
			}

			// Create mlx.MustItemAs[goType](receiver.MustAstype(mlx.Dtype))
			// Since Go generics use brackets, we'll create a special identifier
			// Format: mlx.MustItemAs[float32]
			// Use MustItemAs to avoid error handling in test assertions
			return &CallExpr{
				Fun: &Identifier{Name: "mlx.MustItemAs[" + goType + "]"},
				Args: []CallArg{
					{Value: astypeReceiver},
				},
			}
		},
	}
}

// MLXActivationsRule transforms Swift activation calls to Go function-based API
// Stateless: Sigmoid()(x) -> nn.Sigmoid (function, caller adds (x))
// Parameterized: LeakyReLU(0.01)(x) -> nn.LeakyReLU(0.01) (returns closure)
// Parameterized: Softmax(-1)(x) -> nn.Softmax(-1) (returns closure)
func MLXActivationsRule() Rule {
	// Stateless activations - become plain function references
	stateless := map[string]string{
		"ReLU":        "nn.ReLU",
		"SiLU":        "nn.SiLU",
		"Tanh":        "nn.Tanh",
		"Sigmoid":     "nn.Sigmoid",
		"GELU":        "nn.GELU",
		"Mish":        "nn.Mish",
		"SELU":        "nn.SELU",
		"ReLU6":       "nn.ReLU6",
		"HardSwish":   "nn.HardSwish",
		"LogSigmoid":  "nn.LogSigmoid",
		"Softplus":    "nn.Softplus",
		"SoftPlus":    "nn.Softplus", // Swift casing variant
		"Softsign":    "nn.Softsign",
		"SoftSign":    "nn.Softsign", // Swift casing variant
		"Identity":    "nn.Identity",
		"ReLUSquared": "nn.ReLUSquared",
	}
	// Parameterized activations - become function calls returning closures
	parameterized := map[string]string{
		"LeakyReLU":  "nn.LeakyReLU",
		"Softmax":    "nn.Softmax",
		"SoftMax":    "nn.Softmax", // Swift casing variant
		"LogSoftmax": "nn.LogSoftmax",
		"LogSoftMax": "nn.LogSoftmax", // Swift casing variant
		"CELU":       "nn.CELU",
		"GLU":        "nn.GLU",
		"Step":       "nn.Step",
	}
	// PReLU is special - it's a struct with trainable parameters
	// PReLU(count, value)(x) stays as struct: nn.NewPReLU(count, value).Forward(x)
	prelu := "PReLU"

	return Rule{
		Name: "NN Activations",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncName(call.Fun)
			return stateless[name] != "" || parameterized[name] != "" || name == prelu
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			name := getFuncName(call.Fun)

			// Handle PReLU specially - needs to stay as struct
			if name == prelu {
				// PReLU() -> nn.MustNewPReLU(1, 0.25)
				call.Fun = ParseFuncExpr("nn.MustNewPReLU")
				if len(call.Args) == 0 {
					call.Args = []CallArg{
						{Value: &BasicLit{Kind: "INT", Value: "1"}},
						{Value: &BasicLit{Kind: "FLOAT", Value: "0.25"}},
					}
				}
				return call
			}

			// Stateless activations: ReLU() -> nn.ReLU (just the function)
			if newName, ok := stateless[name]; ok {
				// Return just the function identifier - caller will add args
				return ParseFuncExpr(newName)
			}

			// Parameterized activations: need to add default args if missing
			if newName, ok := parameterized[name]; ok {
				call.Fun = ParseFuncExpr(newName)
				// Add default parameters if none provided
				if len(call.Args) == 0 {
					switch name {
					case "LeakyReLU":
						call.Args = append(call.Args, CallArg{Value: &BasicLit{Kind: "FLOAT", Value: "0.01"}})
					case "Softmax", "SoftMax", "LogSoftmax", "LogSoftMax", "GLU":
						call.Args = append(call.Args, CallArg{Value: &UnaryExpr{Op: "-", X: &BasicLit{Kind: "INT", Value: "1"}}})
					case "CELU":
						call.Args = append(call.Args, CallArg{Value: &BasicLit{Kind: "FLOAT", Value: "1.0"}})
					case "Step":
						call.Args = append(call.Args, CallArg{Value: &BasicLit{Kind: "FLOAT", Value: "0.0"}})
					}
				}
				return call
			}
			return n
		},
	}
}

// MLXArrayTypeRule transforms MLXArray type references to *mlx.Array
// This handles:
// - [MLXArray] -> []*mlx.Array (slice type)
// - MLXArray -> *mlx.Array (bare identifier in type contexts)
func MLXArrayTypeRule() Rule {
	return Rule{
		Name: "MLXArray Type",
		Match: func(n Node) bool {
			// Match SliceType with MLXArray element
			if slice, ok := n.(*SliceType); ok {
				if id, ok := slice.Elem.(*Identifier); ok {
					return id.Name == "MLXArray"
				}
			}
			// Match bare MLXArray identifiers in FuncType contexts
			// The walker will visit these during FuncType param/result iteration
			if id, ok := n.(*Identifier); ok {
				return id.Name == "MLXArray"
			}
			return false
		},
		Apply: func(n Node) Node {
			// Transform [MLXArray] to []*mlx.Array
			if _, ok := n.(*SliceType); ok {
				return &SliceType{
					Elem: &UnaryExpr{
						Op: "*",
						X:  ParseFuncExpr("mlx.Array"),
					},
				}
			}
			// Transform bare MLXArray to *mlx.Array
			return &UnaryExpr{
				Op: "*",
				X:  ParseFuncExpr("mlx.Array"),
			}
		},
	}
}

// VariableTypeRule maps Swift types to Go types in variable declarations
// Also wraps array literal values in mlx.NewArray() when type is MLXArray
// Handles both simple types (MLXArray) and slice types ([Int32])
func VariableTypeRule() Rule {
	return Rule{
		Name: "Variable Typing",
		Match: func(n Node) bool {
			_, ok := n.(*VarDecl)
			return ok
		},
		Apply: func(n Node) Node {
			d := n.(*VarDecl)
			if d.Type != nil {
				if id, ok := d.Type.(*Identifier); ok {
					// If type is MLXArray and value is an array literal, wrap in mlx.NewArray()
					if id.Name == "MLXArray" {
						if arr, ok := d.Value.(*ArrayLit); ok {
							d.Value = &CallExpr{
								Fun:  ParseFuncExpr("mlx.NewArray"),
								Args: []CallArg{{Value: arr}},
							}
						}
					}
					d.Type = &Identifier{Name: mapType(id.Name)}
					// Force var usage so type is emitted
					d.Tok = "var"
				} else if sliceType, ok := d.Type.(*SliceType); ok {
					// Handle slice types like [Int32] -> []int32
					if elemId, ok := sliceType.Elem.(*Identifier); ok {
						mappedElem := mapType(elemId.Name)
						sliceType.Elem = &Identifier{Name: mappedElem}
						// Convert ArrayLit value to TypedArrayLit so the literal has the correct type
						if arrLit, ok := d.Value.(*ArrayLit); ok {
							d.Value = &TypedArrayLit{
								Type:     mappedElem,
								Elements: arrLit.Elements,
							}
						}
						// Force var usage so type is emitted
						d.Tok = "var"
					}
				}
			}
			return d
		},
	}
}

// PropertyAccessRule converts .shape to .Shape() and method calls like .item() to .Item()
func PropertyAccessRule() Rule {
	props := map[string]string{
		"shape":   "Shape",
		"size":    "Size",
		"count":   "Count",
		"isEmpty": "IsEmpty", // Collection isEmpty property
		// Module methods
		"parameters":          "Parameters",
		"trainableParameters": "TrainableParameters",
		"children":            "Children",
		"layers":              "Layers",
		"modules":             "Modules",
		"ndim":                "Ndim",
		"nbytes":              "Nbytes",
		"itemSize":            "Itemsize",
		"dtype":               "Dtype",
		"dType":               "Dtype",    // Swift sometimes uses dType
		"item":                "MustItem", // Use MustItem for test code simplicity
		"at":                  "At",       // Array element access
		"all":                 "MustAll",  // Use MustAll and add keepdims arg
		"any":                 "MustAny",  // Use MustAny and add keepdims arg
		"mean":                "MustMean", // Add keepdims arg
		"sum":                 "MustSum",  // Add keepdims arg
		"astype":              "Astype",
		"asData":              "AsData",
		"deviceType":          "Type",
		"description":         "String",          // Swift description -> Go String()
		"realPart":            "MustReal",        // Complex number real part
		"imaginaryPart":       "MustImag",        // Complex number imaginary part
		"asImaginary":         "MustAsImaginary", // Convert to imaginary
		"product":             "MustProd",        // Product reduction
		"min":                 "MustMin",         // Min reduction
		"max":                 "MustMax",         // Max reduction
		"argMin":              "MustArgmin",      // Argmin
		"argMax":              "MustArgmax",      // Argmax
		// Note: variance maps to MustVar but needs ddof param - skip for now
		"std":         "MustStd",         // Standard deviation
		"abs":         "MustAbs",         // Absolute value
		"sqrt":        "MustSqrt",        // Square root
		"rsqrt":       "MustRsqrt",       // Reciprocal square root
		"exp":         "MustExp",         // Exponential
		"log":         "MustLog",         // Natural logarithm
		"log1p":       "MustLog1p",       // log(1 + x)
		"log2":        "MustLog2",        // Base-2 logarithm
		"log10":       "MustLog10",       // Base-10 logarithm
		"sin":         "MustSin",         // Sine
		"cos":         "MustCos",         // Cosine
		"tan":         "MustTan",         // Tangent
		"acos":        "MustArccos",      // Arc cosine
		"asin":        "MustArcsin",      // Arc sine
		"atan":        "MustArctan",      // Arc tangent
		"acosh":       "MustArccosh",     // Hyperbolic arc cosine
		"asinh":       "MustArcsinh",     // Hyperbolic arc sine
		"atanh":       "MustArctanh",     // Hyperbolic arc tangent
		"ceil":        "MustCeil",        // Ceiling
		"floor":       "MustFloor",       // Floor
		"square":      "MustSquare",      // Square
		"cosh":        "MustCosh",        // Hyperbolic cosine
		"sinh":        "MustSinh",        // Hyperbolic sine
		"tanh":        "MustTanh",        // Hyperbolic tangent
		"erf":         "MustErf",         // Error function
		"erfinv":      "MustErfinv",      // Inverse error function
		"erfInverse":  "MustErfinv",      // Swift camelCase
		"logicalNot":  "MustLogicalNot",  // Logical NOT
		"negative":    "MustNegative",    // Negation
		"reciprocal":  "MustReciprocal",  // Reciprocal
		"transpose":   "Transpose",       // Transpose
		"transposed":  "Transpose",       // Transposed (Swift property form)
		"T":           "Transpose",       // Transpose shorthand
		"flatten":     "MustFlattened",   // Flatten (uses variadic version)
		"flattened":   "MustFlattened",   // Flatten (Swift uses .flattened())
		"split":       "MustSplit",       // Split array
		"reshaped":    "Reshaped",        // Reshape
		"squeezed":    "MustSqueeze",     // Squeeze
		"logSumExp":   "MustLogsumexp",   // Log-sum-exp
		"logsumexp":   "MustLogsumexp",   // Log-sum-exp
		"sigmoid":     "MustSigmoid",     // Sigmoid activation
		"sign":        "MustSign",        // Sign function
		"matmul":      "MustMatmul",      // Matrix multiplication (method form)
		"floorDivide": "MustFloorDivide", // Floor division (method form)
		"swappedAxes": "MustSwappedAxes", // Swap axes
		"movedAxis":   "MustMovedAxis",   // Move axis
		"dim":         "Dim",             // Get dimension at index
		// Note: round, variance, softMax are handled by SpecialFunctionsRule (need extra params)
		// Note: expandedDimensions is handled by ExpandDimensionsRule
		// Note: cumsum, cumprod, cummax, cummin are handled by CumulativeFunctionsRule
	}
	// Methods that need a default boolean argument (keepdims)
	needsKeepdimsArg := map[string]bool{
		"all":       true,
		"any":       true,
		"mean":      true,
		"sum":       true,
		"product":   true,
		"min":       true,
		"max":       true,
		"std":       true,
		"argMin":    true,
		"argMax":    true,
		"logsumexp": true,
		"logSumExp": true,
	}
	// Methods that need args wrapped in []int{} (take slice not variadic)
	needsSliceArgs := map[string]bool{}
	// Methods that need scalar args wrapped in mlx.NewScalar()
	needsScalarWrap := map[string]bool{
		"floorDivide": true,
		"matmul":      true,
	}
	return Rule{
		Name: "Property Access",
		Match: func(n Node) bool {
			// Match CallExpr where Fun is a SelectorExpr with method name in props
			if call, ok := n.(*CallExpr); ok {
				if sel, ok := call.Fun.(*SelectorExpr); ok {
					return props[sel.Sel.Name] != ""
				}
			}
			// Also match plain SelectorExpr (property access without call)
			if sel, ok := n.(*SelectorExpr); ok {
				return props[sel.Sel.Name] != ""
			}
			return false
		},
		Apply: func(n Node) Node {
			// If it's already a CallExpr, just capitalize the method name
			if call, ok := n.(*CallExpr); ok {
				if sel, ok := call.Fun.(*SelectorExpr); ok {
					origName := sel.Sel.Name
					if method, ok := props[origName]; ok {
						sel.Sel.Name = method
					}
					if origName == "reshaped" && len(call.Args) == 1 {
						call.Args = appendVariadicInts(nil, call.Args[0].Value)
						return call
					}
					// Add default keepdims=false argument for all/any if no args
					if needsKeepdimsArg[origName] && len(call.Args) == 0 {
						call.Args = []CallArg{{Value: &Identifier{Name: "false"}}}
					}
					// Add default arg for AsData
					if origName == "asData" && len(call.Args) == 0 {
						call.Args = []CallArg{{Value: &SelectorExpr{
							X:   &Identifier{Name: "mlx"},
							Sel: &Identifier{Name: "AccessCopy"},
						}}}
					}

					// Wrap variadic args in []int{} for reshape-like methods
					if needsSliceArgs[origName] && len(call.Args) > 0 {
						// Only wrap if args are not already an array
						if _, isArray := call.Args[0].Value.(*ArrayLit); !isArray {
							// Collect all args into an array literal
							elements := make([]Expr, len(call.Args))
							for i, arg := range call.Args {
								elements[i] = arg.Value
							}
							call.Args = []CallArg{{Value: &ArrayLit{Elements: elements}}}
						}
					}
					// Wrap scalar args in mlx.NewScalar() for array methods
					if needsScalarWrap[origName] {
						for i, arg := range call.Args {
							if lit, ok := arg.Value.(*BasicLit); ok && (lit.Kind == "INT" || lit.Kind == "FLOAT") {
								call.Args[i].Value = &CallExpr{
									Fun:  ParseFuncExpr("mlx.NewScalar"),
									Args: []CallArg{{Value: lit}},
								}
							}
						}
					}
					// Handle flattened(start: N) -> MustFlattened(N)
					if (origName == "flattened" || origName == "flatten") && len(call.Args) > 0 {
						// Extract the start: argument value, strip the label
						newArgs := make([]CallArg, 0, len(call.Args))
						for _, arg := range call.Args {
							if arg.Label == "start" || arg.Label == "" {
								newArgs = append(newArgs, CallArg{Value: arg.Value})
							}
							// Skip end: argument as Go's MustFlattened uses -1 default
						}
						call.Args = newArgs
					}
				}
				return call
			}
			// If it's a plain SelectorExpr, convert to CallExpr
			if sel, ok := n.(*SelectorExpr); ok {
				if method, ok := props[sel.Sel.Name]; ok {
					// Special case: arrayData.shape -> arrayData.Shape (field access, not method call)
					// Verify if the receiver is likely a Data struct access
					if id, ok := sel.X.(*Identifier); ok && id.Name == "arrayData" && sel.Sel.Name == "shape" {
						return &SelectorExpr{
							X:   sel.X,
							Sel: &Identifier{Name: "Shape"},
						}
					}

					args := []CallArg{}
					// Add default keepdims=false for all/any
					if needsKeepdimsArg[sel.Sel.Name] {
						args = []CallArg{{Value: &Identifier{Name: "false"}}}
					}
					return &CallExpr{
						Fun: &SelectorExpr{
							X:   sel.X,
							Sel: &Identifier{Name: method},
						},
						Args: args,
					}
				}
			}
			return n
		},
	}
}

// ArgumentNormalizationRule strips labels
func ArgumentNormalizationRule() Rule {
	return Rule{
		Name: "Argument Normalization",
		Match: func(n Node) bool {
			_, ok := n.(*CallExpr)
			return ok
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			for i := range call.Args {
				call.Args[i].Label = ""
			}
			return call
		},
	}
}

// IndexSetRule transforms array index assignment to MustIndexSet call
// Swift: a[i, j] = value  ->  Go: a = a.MustIndexSet(value, i, j)
// For Go maps (string keys), uses direct assignment: collect[key] = value
func IndexSetRule() Rule {
	return Rule{
		Name: "Index Set",
		Match: func(n Node) bool {
			// Match BinaryExpr with Op="=" where Left is IndexExpr
			bin, ok := n.(*BinaryExpr)
			if !ok || bin.Op != "=" {
				return false
			}
			_, isIndex := bin.Left.(*IndexExpr)
			return isIndex
		},
		Apply: func(n Node) Node {
			bin := n.(*BinaryExpr)
			idx := bin.Left.(*IndexExpr)
			value := bin.Right

			// Check if this looks like a Go map assignment (string key index)
			// Maps use direct assignment: collect[key] = value
			if len(idx.Indices) == 1 && isStringIndex(idx.Indices[0]) {
				// Check if receiver is a known map variable
				if id, ok := idx.X.(*Identifier); ok {
					if isMapVariable(id.Name) {
						// Keep as direct map assignment: collect[key] = value
						return &BinaryExpr{
							Op: "=",
							Left: &SliceIndexExpr{
								X:     idx.X,
								Index: idx.Indices[0],
							},
							Right: value,
						}
					}
				}
			}

			// If value is an array literal, wrap in mlx.NewArray()
			if arr, ok := value.(*ArrayLit); ok {
				value = &CallExpr{
					Fun:  ParseFuncExpr("mlx.NewArray"),
					Args: []CallArg{{Value: arr}},
				}
			}

			// Build args: value, then all indices
			// Convert range expressions (0 ..< 1) to mlx.R(0, 1)
			args := []CallArg{{Value: value}}
			for _, index := range idx.Indices {
				// Check if index is a range expression
				if binExpr, ok := index.(*BinaryExpr); ok && (binExpr.Op == "..<" || binExpr.Op == "...") {
					// Convert to mlx.R(start, end) for Range struct
					rangeCall := &CallExpr{
						Fun: &SelectorExpr{
							X:   &Identifier{Name: "mlx"},
							Sel: &Identifier{Name: "R"},
						},
						Args: []CallArg{
							{Value: binExpr.Left},
							{Value: binExpr.Right},
						},
					}
					args = append(args, CallArg{Value: rangeCall})
				} else {
					args = append(args, CallArg{Value: index})
				}
			}

			// Create: a = a.MustIndexSet(value, i, j, ...)
			return &BinaryExpr{
				Op:   "=",
				Left: idx.X, // The array variable
				Right: &CallExpr{
					Fun: &SelectorExpr{
						X:   idx.X,
						Sel: &Identifier{Name: "MustIndexSet"},
					},
					Args: args,
				},
			}
		},
	}
}

// isStringIndex checks if an expression is a string (map key) rather than integer (array index)
func isStringIndex(expr Expr) bool {
	switch e := expr.(type) {
	case *BasicLit:
		return e.Kind == "STRING"
	case *Identifier:
		// Variable names that are typically string keys
		return e.Name == "key" || e.Name == "k" || e.Name == "name"
	}
	return false
}

// isMapVariable checks if a variable name is likely a Go map
func isMapVariable(name string) bool {
	mapVars := map[string]bool{
		"collect": true,
		"dict":    true,
		"map":     true,
		"result":  true,
	}
	return mapVars[name]
}

// AsTypeRule handles Swift type conversion methods: .asType(Type.self) and .asInt32, .asFloat32, etc.
// Transforms a.asType(Int32.self) -> a.MustAstype(mlx.Int32)
// Transforms a.asInt32 -> a.MustAstype(mlx.Int32)
func AsTypeRule() Rule {
	// Map of Swift type shorthands to mlx types
	typeShorthands := map[string]string{
		"asInt32":   "mlx.Int32",
		"asInt64":   "mlx.Int64",
		"asUInt8":   "mlx.Uint8",
		"asUInt32":  "mlx.Uint32",
		"asFloat32": "mlx.Float32",
		"asFloat64": "mlx.Float64",
		"asBool":    "mlx.Bool",
	}

	// Map of Swift metatypes to mlx types
	metatypeMap := map[string]string{
		"Int":     "mlx.Int32",
		"Int32":   "mlx.Int32",
		"Int64":   "mlx.Int64",
		"UInt8":   "mlx.Uint8",
		"UInt32":  "mlx.Uint32",
		"Float":   "mlx.Float32",
		"Float32": "mlx.Float32",
		"Float64": "mlx.Float64",
		"Bool":    "mlx.Bool",
	}

	return Rule{
		Name: "AsType Conversion",
		Match: func(n Node) bool {
			// Match CallExpr: a.asType(Int32.self)
			if call, ok := n.(*CallExpr); ok {
				if sel, ok := call.Fun.(*SelectorExpr); ok {
					return sel.Sel.Name == "asType"
				}
			}
			// Match SelectorExpr: a.asInt32
			if sel, ok := n.(*SelectorExpr); ok {
				_, hasShorthand := typeShorthands[sel.Sel.Name]
				return hasShorthand
			}
			return false
		},
		Apply: func(n Node) Node {
			// Handle .asType(Type.self) call
			if call, ok := n.(*CallExpr); ok {
				sel := call.Fun.(*SelectorExpr)
				receiver := sel.X

				// Get the type argument
				var mlxType string
				if len(call.Args) > 0 {
					// Check for Type.self pattern
					if argSel, ok := call.Args[0].Value.(*SelectorExpr); ok && argSel.Sel.Name == "self" {
						if typeId, ok := argSel.X.(*Identifier); ok {
							mlxType = metatypeMap[typeId.Name]
						}
					}
				}

				if mlxType != "" {
					return &CallExpr{
						Fun: &SelectorExpr{
							X:   receiver,
							Sel: &Identifier{Name: "MustAstype"},
						},
						Args: []CallArg{
							{Value: ParseFuncExpr(mlxType)},
						},
					}
				}

				// Handle .asType(dtype) where dtype is a variable or implicit member
				// e.g., a.asType(dtype) or a.asType(.bfloat16)
				if len(call.Args) > 0 {
					arg := call.Args[0].Value
					// Transform .asType(x) -> .MustAstype(x) even if x is not a metatype
					// This handles .asType(dtype) and .asType(.bfloat16)
					return &CallExpr{
						Fun: &SelectorExpr{
							X:   receiver,
							Sel: &Identifier{Name: "MustAstype"},
						},
						Args: []CallArg{
							{Value: arg},
						},
					}
				}
			}

			// Handle .asInt32, .asFloat32, etc. shorthand
			if sel, ok := n.(*SelectorExpr); ok {
				if mlxType, hasShorthand := typeShorthands[sel.Sel.Name]; hasShorthand {
					return &CallExpr{
						Fun: &SelectorExpr{
							X:   sel.X,
							Sel: &Identifier{Name: "MustAstype"},
						},
						Args: []CallArg{
							{Value: ParseFuncExpr(mlxType)},
						},
					}
				}
			}

			return n
		},
	}
}

// OperatorAsFunctionRule transforms Swift operators passed as function arguments to MLX Binary functions.
// Swift allows: array.reduce(initial, +) - passing + as a function reference
// This transforms UnaryExpr{Op: "+", X: nil} to mlx.AddBinary (a BinaryFunc that wraps MustAdd)
//
// We use Binary variants (AddBinary, etc.) because reduce expects func(a, b *Array) *Array,
// while MustAdd has signature func(a, b *Array, stream *Stream) *Array.
func OperatorAsFunctionRule() Rule {
	opToFunc := map[string]string{
		"+": "mlx.AddBinary",
		"-": "mlx.SubtractBinary",
		"*": "mlx.MultiplyBinary",
		"/": "mlx.DivideBinary",
	}

	return Rule{
		Name: "Operator as Function",
		Match: func(n Node) bool {
			unary, ok := n.(*UnaryExpr)
			if !ok {
				return false
			}
			// Match UnaryExpr with nil operand (operator passed as function reference)
			if unary.X != nil {
				return false
			}
			_, hasMapping := opToFunc[unary.Op]
			return hasMapping
		},
		Apply: func(n Node) Node {
			unary := n.(*UnaryExpr)
			funcName := opToFunc[unary.Op]
			return &Identifier{Name: funcName}
		},
	}
}

// ExportFunctionsRule fixes closure signature for exportFunctions helper
func ExportFunctionsRule() Rule {
	return Rule{
		Name: "exportFunctions closure type",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			return ok && matchesFuncName(call.Fun, "exportFunctions")
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			call.Fun = &Identifier{Name: "ExportFunctionsHelper"}
			// Last arg is closure
			if len(call.Args) > 0 {
				lastIdx := len(call.Args) - 1
				last := call.Args[lastIdx]

				if closure, ok := last.Value.(*ClosureExpr); ok {
					// Convert to TypedFuncLit with func(...interface{}) parameter
					var params []FuncParam
					for _, p := range closure.Params {
						params = append(params, FuncParam{Name: p.Name, Type: "interface{}"})
					}
					if len(params) > 0 {
						params[0].Type = "func(...interface{})"
					}

					last.Value = &TypedFuncLit{
						Params: params,
						Body:   closure.Body,
					}
					call.Args[lastIdx] = last
				}
			}
			return call
		},
	}
}

// MemoryRule transforms Memory.limit -> mlx.GetMemoryLimit()
func MemoryRule() Rule {
	return Rule{
		Name: "Memory properties",
		Match: func(n Node) bool {
			// Memory.limit
			sel, ok := n.(*SelectorExpr)
			if !ok {
				return false
			}
			id, ok := sel.X.(*Identifier)
			return ok && id.Name == "Memory"
		},
		Apply: func(n Node) Node {
			sel := n.(*SelectorExpr)
			name := sel.Sel.Name

			switch name {
			case "limit":
				return &CallExpr{Fun: ParseFuncExpr("mlx.GetMemoryLimit"), Args: nil}
			case "cacheLimit":
				return &CallExpr{Fun: ParseFuncExpr("mlx.MustGetCacheLimit"), Args: nil}
			case "wiredLimit":
				// Fallback to MustGetMemoryLimit if wired limit getter is missing
				return &CallExpr{Fun: ParseFuncExpr("mlx.GetMemoryLimit"), Args: nil}
			case "WithWiredLimit", "withWiredLimit":
				return &SelectorExpr{X: &Identifier{Name: "mlx"}, Sel: &Identifier{Name: "WithWiredLimit"}}
			case "WithCacheLimit", "withCacheLimit":
				return &SelectorExpr{X: &Identifier{Name: "mlx"}, Sel: &Identifier{Name: "WithCacheLimit"}}
			case "WithMemoryLimit", "withMemoryLimit":
				return &SelectorExpr{X: &Identifier{Name: "mlx"}, Sel: &Identifier{Name: "WithMemoryLimit"}}
			}
			return n
		},
	}
}

// MemoryAssignmentRule transforms Memory.limit = x -> mlx.SetMemoryLimit(x)
func MemoryAssignmentRule() Rule {
	return Rule{
		Name: "Memory assignment",
		Match: func(n Node) bool {
			bin, ok := n.(*BinaryExpr)
			if !ok || bin.Op != "=" {
				return false
			}
			sel, ok := bin.Left.(*SelectorExpr)
			if !ok {
				return false
			}
			id, ok := sel.X.(*Identifier)
			return ok && id.Name == "Memory"
		},
		Apply: func(n Node) Node {
			bin := n.(*BinaryExpr)
			sel := bin.Left.(*SelectorExpr)
			val := bin.Right
			switch sel.Sel.Name {
			case "limit":
				return &CallExpr{Fun: ParseFuncExpr("mlx.SetMemoryLimit"), Args: []CallArg{{Value: val}}}
			case "cacheLimit":
				return &CallExpr{Fun: ParseFuncExpr("mlx.SetCacheLimit"), Args: []CallArg{{Value: val}}}
			case "wiredLimit":
				return &CallExpr{Fun: ParseFuncExpr("mlx.SetWiredLimit"), Args: []CallArg{{Value: val}}}
			}
			return n
		},
	}
}

// SequentialBuilderRule transforms Swift Sequential result builder pattern to Go.
// Swift: Sequential { Tanh(); Linear(10, 20) }
// Go: nn.NewSequential(nn.NewTanh(), nn.MustNewLinear(10, 20, true, nil))
//
// Handles control flow (if/for) by wrapping in an IIFE:
//
//	func() *nn.Sequential {
//	   var layers []nn.UnaryLayer
//	   layers = append(layers, ...)
//	   if ... { layers = append(layers, ...) }
//	   return nn.NewSequential(layers...)
//	}()
func SequentialBuilderRule() Rule {
	return Rule{
		Name: "Sequential Builder",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			// Match Sequential(...) or nn.Sequential(...)
			if id, ok := call.Fun.(*Identifier); ok && id.Name == "Sequential" {
				// Check if the argument is a closure (trailing closure pattern)
				if len(call.Args) == 1 {
					if _, ok := call.Args[0].Value.(*ClosureExpr); ok {
						return true
					}
					if _, ok := call.Args[0].Value.(*FuncLit); ok {
						return true
					}
				}
				return false
			}
			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			var closureBody *BlockStmt

			if closure, ok := call.Args[0].Value.(*ClosureExpr); ok {
				closureBody = closure.Body
			} else if funcLit, ok := call.Args[0].Value.(*FuncLit); ok {
				closureBody = funcLit.Body
			}

			if closureBody == nil {
				return n
			}

			// Check for control flow
			hasControlFlow := false
			for _, stmt := range closureBody.List {
				switch stmt.(type) {
				case *IfStmt, *ForStmt, *SwitchStmt:
					hasControlFlow = true
				}
			}

			// If no control flow, flatten directly (cleaner code)
			if !hasControlFlow {
				// Extract layer expressions from the closure body
				var layerArgs []CallArg
				for _, stmt := range closureBody.List {
					if exprStmt, ok := stmt.(*ExprStmt); ok {
						expr := exprStmt.X
						// Wrap activation constructors in nn.Func(...)
						if isActivationConstructor(expr) {
							expr = &CallExpr{
								Fun:  ParseFuncExpr("nn.Func"),
								Args: []CallArg{{Value: expr}},
							}
						}
						layerArgs = append(layerArgs, CallArg{Value: expr})
					}
				}

				// Transform to nn.NewSequential(layers...)
				return &CallExpr{
					Fun:  ParseFuncExpr("nn.NewSequential"),
					Args: layerArgs,
				}
			}

			// Handle control flow with IIFE
			sliceName := "layers"
			layersDecl := &DeclStmt{
				Decl: &VarDecl{
					Tok:  "var",
					Name: &Identifier{Name: sliceName},
					Type: &SliceType{Elem: &Identifier{Name: "nn.UnaryLayer"}},
				},
			}

			// Helper to transform block to append statements
			var transformBlock func(*BlockStmt) *BlockStmt
			var transformStmt func(Stmt) Stmt

			transformBlock = func(b *BlockStmt) *BlockStmt {
				var newStmts []Stmt
				for _, stmt := range b.List {
					switch s := stmt.(type) {
					case *ExprStmt:
						// Convert expression to layers = append(layers, expr)
						// Check if expression is NOT nil (some result builders produce nil)
						if !isNilIdent(s.X) {
							expr := s.X
							// Wrap activation constructors in nn.Func(...)
							if isActivationConstructor(expr) {
								expr = &CallExpr{
									Fun:  ParseFuncExpr("nn.Func"),
									Args: []CallArg{{Value: expr}},
								}
							}

							appendCall := &CallExpr{
								Fun: &Identifier{Name: "append"},
								Args: []CallArg{
									{Value: &Identifier{Name: sliceName}},
									{Value: expr},
								},
							}
							newStmts = append(newStmts, &ExprStmt{
								X: &BinaryExpr{
									Op:    "=",
									Left:  &Identifier{Name: sliceName},
									Right: appendCall,
								},
							})
						}
					case *IfStmt, *ForStmt, *SwitchStmt:
						newStmts = append(newStmts, transformStmt(s))
					case *DeclStmt:
						// Keep declarations as is
						newStmts = append(newStmts, s)
					default:
						// Keep other statements
						newStmts = append(newStmts, s)
					}
				}
				return &BlockStmt{List: newStmts}
			}

			transformStmt = func(s Stmt) Stmt {
				switch s := s.(type) {
				case *IfStmt:
					newIf := *s
					newIf.Body = transformBlock(s.Body)
					if s.Else != nil {
						newIf.Else = transformStmt(s.Else)
					}
					return &newIf
				case *ForStmt:
					newFor := *s
					newFor.Body = transformBlock(s.Body)
					return &newFor
				case *BlockStmt:
					return transformBlock(s)
				default:
					return s
				}
			}

			transformedBody := transformBlock(closureBody)

			// Add declaration at the beginning
			transformedBody.List = append([]Stmt{layersDecl}, transformedBody.List...)

			// return nn.NewSequential(layers...)
			retStmt := &ReturnStmt{
				Results: []Expr{
					&CallExpr{
						Fun: ParseFuncExpr("nn.NewSequential"),
						Args: []CallArg{
							{Value: &Identifier{Name: sliceName}, Variadic: true},
						},
					},
				},
			}
			transformedBody.List = append(transformedBody.List, retStmt)

			// Wrap in IIFE
			return &CallExpr{
				Fun: &TypedFuncLit{
					Params:     nil,
					ReturnType: "*nn.Sequential",
					Body:       transformedBody,
				},
				Args: nil,
			}
		},
	}
}

func isActivationConstructor(n Node) bool {
	call, ok := n.(*CallExpr)
	if !ok {
		return false
	}
	name := getFuncNameFromCall(call)
	activations := map[string]bool{
		// Go names
		"nn.NewSigmoid":     true,
		"nn.NewLogSigmoid":  true,
		"nn.NewReLU":        true,
		"nn.NewReLU6":       true,
		"nn.NewReLUSquared": true,
		"nn.NewTanh":        true,
		"nn.NewGELU":        true,
		"nn.NewSiLU":        true,
		"nn.NewMish":        true,
		"nn.NewSELU":        true,
		"nn.NewHardSwish":   true,
		"nn.NewSoftplus":    true,
		"nn.NewSoftsign":    true,
		"nn.NewSoftmax":     true,
		"nn.NewLogSoftmax":  true,
		"nn.NewGLU":         true,
		"nn.NewCELU":        true,
		"nn.NewStep":        true,
		// Swift names
		"Sigmoid":     true,
		"LogSigmoid":  true,
		"ReLU":        true,
		"ReLU6":       true,
		"ReLUSquared": true,
		"Tanh":        true,
		"GELU":        true,
		"SiLU":        true,
		"Mish":        true,
		"SELU":        true,
		"HardSwish":   true,
		"Softplus":    true,
		"Softsign":    true,
		"Softmax":     true,
		"LogSoftmax":  true,
		"GLU":         true,
		"CELU":        true,
		"Step":        true,
		"LeakyReLU":   true,
		"Identity":    true,
	}
	return activations[name]
}

// SliceCountRule transforms x.Count() to len(x) for slices.
func SliceCountRule() Rule {
	return Rule{
		Name: "Slice Count",
		Match: func(n Node) bool {
			// Match x.Count()
			call, ok := n.(*CallExpr)
			if !ok || len(call.Args) > 0 {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok || sel.Sel.Name != "Count" {
				return false
			}
			// Check if X is a slice returning expression
			return isSliceReturningExpr(sel.X)
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)
			return &CallExpr{
				Fun:  &Identifier{Name: "len"},
				Args: []CallArg{{Value: sel.X}},
			}
		},
	}
}

// AssignmentInIndexRule handles a parser quirk where "a[i...] = v" is parsed as "a[i... = v]".
// It extracts the assignment from the index list and transforms the expression into a proper assignment.
func AssignmentInIndexRule() Rule {
	return Rule{
		Name: "Assignment in Index Fix",
		Match: func(n Node) bool {
			idx, ok := n.(*IndexExpr)
			if !ok {
				return false
			}
			// Check indices for assignment
			for _, expr := range idx.Indices {
				if bin, ok := expr.(*BinaryExpr); ok && bin.Op == "=" {
					return true
				}
			}
			return false
		},
		Apply: func(n Node) Node {
			idx := n.(*IndexExpr)
			var newIndices []Expr
			var assignment *BinaryExpr

			for _, expr := range idx.Indices {
				if bin, ok := expr.(*BinaryExpr); ok && bin.Op == "=" {
					if assignment != nil {
						// Multiple assignments? Should not happen in this bug scenario.
					}
					assignment = bin
					// The LHS of assignment is the index expression component
					newIndices = append(newIndices, bin.Left)
				} else {
					newIndices = append(newIndices, expr)
				}
			}

			if assignment == nil {
				return n
			}

			// Reconstruct corrected IndexExpr
			newIndexExpr := &IndexExpr{
				BaseNode: idx.BaseNode,
				X:        idx.X,
				Indices:  newIndices,
			}

			// Return BinaryExpr assignment
			// Left = newIndexExpr, Right = assignment.Right
			return &BinaryExpr{
				BaseNode: idx.BaseNode,
				Op:       "=",
				Left:     newIndexExpr,
				Right:    assignment.Right,
			}
		},
	}
}

// RangeHelperRule transforms RangeFrom/RangeTo to mlx.From/mlx.To
func RangeHelperRule() Rule {
	return Rule{
		Name: "Range Helper",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			return matchesFuncName(call.Fun, "RangeFrom") || matchesFuncName(call.Fun, "RangeTo")
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			name := getFuncName(call.Fun)
			if name == "RangeFrom" {
				call.Fun = &SelectorExpr{
					X:   &Identifier{Name: "mlx"},
					Sel: &Identifier{Name: "From"},
				}
			} else if name == "RangeTo" {
				call.Fun = &SelectorExpr{
					X:   &Identifier{Name: "mlx"},
					Sel: &Identifier{Name: "To"},
				}
			}
			return call
		},
	}
}

// StrideHelperRule renames stride(...) to mlx.Stride(...) for MLX stride expressions.
// IMPORTANT: Does NOT match Swift stdlib stride(from:to:by:) which has 3 arguments.
// Swift stdlib stride(from:to:by:) should be handled by StrideFunctionRule -> strideSequenceInt()
func StrideHelperRule() Rule {
	return Rule{
		Name: "Stride Helper",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			if !matchesFuncName(call.Fun, "stride") {
				return false
			}
			// Skip Swift stdlib stride(from:to:by:) which has 3 arguments
			// This will be handled by StrideFunctionRule in rules_swift.go
			if len(call.Args) == 3 {
				return false
			}
			return true
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			call.Fun = &SelectorExpr{
				X:   &Identifier{Name: "mlx"},
				Sel: &Identifier{Name: "Stride"},
			}
			return call
		},
	}
}

// MustArangeCasterRule forces arguments of mlx.Arange to be float64
func MustArangeCasterRule() Rule {
	return Rule{
		Name: "MustArange Caster",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			return matchesFuncName(call.Fun, "mlx.Arange")
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			// Ensure first 3 args are float64 casts or literals
			for i := 0; i < len(call.Args) && i < 3; i++ {
				arg := call.Args[i].Value
				// Skip if already a float literal
				if lit, ok := arg.(*BasicLit); ok && lit.Kind == "FLOAT" {
					continue
				}
				// Skip if already a float64 cast
				if c, ok := arg.(*CallExpr); ok && matchesFuncName(c.Fun, "float64") {
					continue
				}
				// Wrap in float64 cast
				call.Args[i].Value = &CallExpr{
					Fun:  ParseFuncExpr("float64"),
					Args: []CallArg{{Value: arg}},
				}
			}
			return call
		},
	}
}

// MapMLXArrayIndexOperationRule transforms indexes.map { $0.mlxArrayIndexOperation } to indexes.
// This removes redundant mapping when the source slice already contains valid Go index values (mapped to any).

// MapMLXArrayIndexOperationRule transforms indexes.map { $0.mlxArrayIndexOperation } to indexes.
// This removes redundant mapping when the source slice already contains valid Go index values (mapped to any).
func MapMLXArrayIndexOperationRule() Rule {
	return Rule{
		Name: "Map MLXArrayIndexOperation Removal",
		Match: func(n Node) bool {
			// Match CallExpr: x.map(...)
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}

			// Check for .map() or .Map()
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok {
				return false
			}
			if sel.Sel.Name != "map" && sel.Sel.Name != "Map" {
				return false
			}

			// Check args has closure
			if len(call.Args) != 1 {
				return false
			}

			// Check closure body
			var body *BlockStmt
			var paramName string = "$0"

			if closure, ok := call.Args[0].Value.(*ClosureExpr); ok {
				body = closure.Body
			} else {
				// We only care about ClosureExpr here (from Swift parser)
				// If it's already TypedFuncLit, SliceMapRule probably ran first (unexpected)
				return false
			}

			if body == nil {
				return false
			}
			if len(body.List) != 1 {
				return false
			}

			// Check if body is: return param.mlxArrayIndexOperation
			// or implicit return expression
			var retExpr Expr
			if ret, ok := body.List[0].(*ReturnStmt); ok && len(ret.Results) == 1 {
				retExpr = ret.Results[0]
			} else if expr, ok := body.List[0].(*ExprStmt); ok {
				retExpr = expr.X
			}

			if retExpr == nil {
				return false
			}

			// Check expression: param.mlxArrayIndexOperation
			selExpr, ok := retExpr.(*SelectorExpr)
			if !ok {
				return false
			}

			// Log for debugging
			if strings.Contains(strings.ToLower(selExpr.Sel.Name), "mlxarrayindex") {
			}

			// Check LHS matches paramName
			if id, ok := selExpr.X.(*Identifier); !ok {
				return false
			} else if id.Name != paramName {
				return false
			}

			// Check RHS is mlxArrayIndexOperation
			if selExpr.Sel.Name == "mlxArrayIndexOperation" || selExpr.Sel.Name == "MlxArrayIndexOperation" {
				return true
			}
			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)
			// Return receiver: indexes
			return sel.X
		},
	}
}

// convertRangeIndex converts range expressions in array indices to mlx.From/To/R calls.
// BinaryExpr{Op:"...", Left: X, Right: nil} → mlx.From(X)
// BinaryExpr{Op:"..<", Left: nil, Right: Y} → mlx.To(Y)
// UnaryExpr{Op:"..<", X: Y} → mlx.To(Y)
// BinaryExpr{Op:"..<", Left: X, Right: Y} → mlx.R(X, Y)
// BinaryExpr{Op:"...", Left: X, Right: Y} → mlx.R(X, Y+1)
func convertRangeIndex(e Expr) Expr {
	if bin, ok := e.(*BinaryExpr); ok && (bin.Op == "..<" || bin.Op == "...") {
		if bin.Right == nil {
			// Postfix range: X... → mlx.From(X)
			return &CallExpr{
				Fun: &SelectorExpr{
					X:   &Identifier{Name: "mlx"},
					Sel: &Identifier{Name: "From"},
				},
				Args: []CallArg{{Value: unwrapParen(bin.Left)}},
			}
		}
		if bin.Left == nil {
			// Prefix range: ..<Y → mlx.To(Y)
			return &CallExpr{
				Fun: &SelectorExpr{
					X:   &Identifier{Name: "mlx"},
					Sel: &Identifier{Name: "To"},
				},
				Args: []CallArg{{Value: unwrapParen(bin.Right)}},
			}
		}
		// Full range
		if bin.Op == "..." {
			// Closed range: X...Y → mlx.R(X, Y+1)
			return &CallExpr{
				Fun: &SelectorExpr{
					X:   &Identifier{Name: "mlx"},
					Sel: &Identifier{Name: "R"},
				},
				Args: []CallArg{
					{Value: unwrapParen(bin.Left)},
					{Value: &BinaryExpr{Op: "+", Left: unwrapParen(bin.Right), Right: &BasicLit{Kind: "INT", Value: "1"}}},
				},
			}
		}
		// Half-open range: X..<Y → mlx.R(X, Y)
		return &CallExpr{
			Fun: &SelectorExpr{
				X:   &Identifier{Name: "mlx"},
				Sel: &Identifier{Name: "R"},
			},
			Args: []CallArg{
				{Value: unwrapParen(bin.Left)},
				{Value: unwrapParen(bin.Right)},
			},
		}
	}
	if unary, ok := e.(*UnaryExpr); ok && unary.Op == "..<" {
		// Prefix range as UnaryExpr: ..<Y → mlx.To(Y)
		return &CallExpr{
			Fun: &SelectorExpr{
				X:   &Identifier{Name: "mlx"},
				Sel: &Identifier{Name: "To"},
			},
			Args: []CallArg{{Value: unwrapParen(unary.X)}},
		}
	}
	return e
}

// unwrapParen removes a ParenExpr wrapper if present.
func unwrapParen(e Expr) Expr {
	if p, ok := e.(*ParenExpr); ok {
		return p.X
	}
	return e
}

// MLXArrayIndexRule transforms x[i] to x.MustIndex(i) for MLX arrays.
// It skips cases where x is known to be a slice or map, or where index is a string literal.
func MLXArrayIndexRule() Rule {
	return Rule{
		Name: "MLX Array Indexing",
		Match: func(n Node) bool {
			// Handle IndexExpr, LabeledIndexExpr, MultiLabeledIndexExpr
			var x Expr
			var indices []Expr

			switch e := n.(type) {
			case *IndexExpr:
				x = e.X
				indices = e.Indices
			case *LabeledIndexExpr:
				x = e.X
				indices = []Expr{e.Value}
			case *MultiLabeledIndexExpr:
				// Skip if this is [positional, axis: value] pattern - handled by code generator
				if len(e.Args) == 2 && e.Args[0].Label == "" && e.Args[1].Label == "axis" {
					return false
				}
				x = e.X
				indices = make([]Expr, len(e.Args))
				for i, arg := range e.Args {
					indices[i] = arg.Value
				}
			default:
				return false
			}

			// Skip if string literal index (likely map/dict)
			if len(indices) == 1 {
				if lit, ok := indices[0].(*BasicLit); ok && lit.Kind == "STRING" {
					return false
				}
			}
			// Check type context if available
			if id, ok := x.(*Identifier); ok {
				// Skip known collection variable names (these are Go slices, not MLX arrays)
				collectionVars := map[string]bool{
					"result": true, "keys": true, "values": true, "items": true,
					"list": true, "dict": true, "map": true, "params": true,
					"children": true, "unique": true, "v": true, "modules": true,
					"collect": true, "dtypes": true,
				}
				if collectionVars[id.Name] {
					return false
				}

				tc := GetCurrentTypeContext()
				if tc != nil {
					t := tc.GetVar(id.Name)
					// If known slice, skip (handled by SliceIndexRule or brackets)
					if t == TypeArraySlice || t == TypePrimitiveSlice {
						return false
					}
				}
			}
			return true
		},
		Apply: func(n Node) Node {
			var x Expr
			var indices []Expr

			switch e := n.(type) {
			case *IndexExpr:
				x = e.X
				indices = e.Indices
			case *LabeledIndexExpr:
				x = e.X
				indices = []Expr{e.Value}
			case *MultiLabeledIndexExpr:
				x = e.X
				indices = make([]Expr, len(e.Args))
				for i, arg := range e.Args {
					indices[i] = arg.Value
				}
			}

			args := make([]CallArg, len(indices))
			for i, e := range indices {
				args[i] = CallArg{Value: convertRangeIndex(e)}
			}
			return &CallExpr{
				Fun: &SelectorExpr{
					X:   x,
					Sel: &Identifier{Name: "MustIndex"},
				},
				Args: args,
			}
		},
	}
}

// MLXArrayAssignmentRule transforms assignments to MLX arrays using subscript syntax.
// Swift: a[i] = v
// Go: a = a.MustIndexSet(v, i)
func MLXArrayAssignmentRule() Rule {
	return Rule{
		Name: "MLX Array Assignment",
		Match: func(n Node) bool {
			// Look for assignments: x = y
			b, ok := n.(*BinaryExpr)
			if !ok || b.Op != "=" {
				return false
			}

			// Case 1: LHS is IndexExpr
			if idx, ok := b.Left.(*IndexExpr); ok {
				// Check X is Identifier (basic check)
				if _, ok := idx.X.(*Identifier); ok {
					return true
				}
			}
			// Case 2: LHS is LabeledIndexExpr
			if _, ok := b.Left.(*LabeledIndexExpr); ok {
				return true
			}
			// Case 3: LHS is MultiLabeledIndexExpr
			if _, ok := b.Left.(*MultiLabeledIndexExpr); ok {
				return true
			}

			// Case 4: LHS is CallExpr to MustIndex (post-transformation of IndexExpr)
			// a.MustIndex(...) = v  -> matches
			if call, ok := b.Left.(*CallExpr); ok {
				if sel, ok := call.Fun.(*SelectorExpr); ok {
					if sel.Sel.Name == "MustIndex" {
						return true
					}
				}
			}

			return false
		},
		Apply: func(n Node) Node {
			assign := n.(*BinaryExpr)
			value := assign.Right
			var target Expr
			var indices []Expr

			// Extract target and indices
			if idx, ok := assign.Left.(*IndexExpr); ok {
				target = idx.X
				indices = idx.Indices
			} else if idx, ok := assign.Left.(*LabeledIndexExpr); ok {
				target = idx.X
				if idx.Label == "operations" {
					// Detect operations label -> Value is []MLXArrayIndex (slice)
					// We need to pass it as variadic argument to MustIndexSet
					// But our current logic iterates 'indices' slice and adds args.
					// If 'idx.Value' IS the slice expression (e.g. MapSlice or []any),
					// setting indices = []Expr{idx.Value} means we have 1 argument.
					// We need to mark this argument as Variadic in the CallArg.
					indices = []Expr{idx.Value}
				} else {
					indices = []Expr{idx.Value}
				}
			} else if idx, ok := assign.Left.(*MultiLabeledIndexExpr); ok {
				target = idx.X

				// Check if this is a strided update: [stride: s, axis: a] or [from: f, stride: s, axis: a]
				hasStride := false
				var strideExpr, axisExpr, fromExpr Expr
				fromExpr = &Identifier{Name: "nil"} // Default from = nil

				for _, arg := range idx.Args {
					switch arg.Label {
					case "stride":
						hasStride = true
						strideExpr = arg.Value
					case "axis":
						axisExpr = arg.Value
					case "from":
						fromExpr = arg.Value
					}
				}

				if hasStride && axisExpr != nil {
					// Use MustStrideSet(value, from, stride, axis)

					// Wrap value if needed (same logic as below)
					wrappedValue := value
					isLit := false
					switch value.(type) {
					case *ArrayLit, *TypedArrayLit, *FixedArrayLit:
						isLit = true
					}
					if isLit {
						wrappedValue = &CallExpr{
							Fun: &SelectorExpr{
								X:   &Identifier{Name: "mlx"},
								Sel: &Identifier{Name: "NewArray"},
							},
							Args: []CallArg{{Value: value}},
						}
					}

					return &BinaryExpr{
						Left: target,
						Op:   "=",
						Right: &CallExpr{
							Fun: &SelectorExpr{
								X:   target,
								Sel: &Identifier{Name: "MustStrideSet"},
							},
							Args: []CallArg{
								{Value: wrappedValue},
								{Value: fromExpr},
								{Value: strideExpr},
								{Value: axisExpr},
							},
						},
					}
				}

				// Fallback to plain indexing if not stride/axis
				indices = make([]Expr, len(idx.Args))
				for i, arg := range idx.Args {
					indices[i] = arg.Value
				}
			} else if call, ok := assign.Left.(*CallExpr); ok {
				// MustIndex call
				if sel, ok := call.Fun.(*SelectorExpr); ok {
					target = sel.X
					indices = make([]Expr, len(call.Args))
					for i, arg := range call.Args {
						indices[i] = arg.Value
					}
				}
			}

			if target == nil {
				return n // Should not happen given Match
			}

			// Wrap value if needed
			// If value is ArrayLit or Slice lit (composite), wrap in mlx.NewArray
			// Check if value type looks like []int or []float
			// This is heuristic.
			wrappedValue := value
			// Check if value is *ArrayLit or *TypedArrayLit
			isLit := false
			switch value.(type) {
			case *ArrayLit, *TypedArrayLit, *FixedArrayLit:
				isLit = true
			}

			if isLit {
				wrappedValue = &CallExpr{
					Fun: &SelectorExpr{
						X:   &Identifier{Name: "mlx"},
						Sel: &Identifier{Name: "NewArray"},
					},
					Args: []CallArg{{Value: value}},
				}
			}

			// Transform to: target = target.MustIndexSet(value, indices...)
			// Note: We update the original variable 'target'

			args := make([]CallArg, 0, len(indices)+1)
			args = append(args, CallArg{Value: wrappedValue}) // Value first

			// Append indices
			// Special handling for LabeledIndexExpr with "operations"
			isVariadic := false
			if idx, ok := assign.Left.(*LabeledIndexExpr); ok && idx.Label == "operations" {
				isVariadic = true
			}

			for i, index := range indices {
				arg := CallArg{Value: index}
				if isVariadic && i == 0 && len(indices) == 1 {
					arg.Variadic = true
				}
				args = append(args, arg)
			}

			call := &CallExpr{
				Fun: &SelectorExpr{
					X:   target,
					Sel: &Identifier{Name: "MustIndexSet"},
				},
				Args: args,
			}

			res := &BinaryExpr{
				Left:  target,
				Op:    "=",
				Right: call,
			}
			return res
		},
	}
}

// ArrayDataFieldAccessRule transforms ArrayData field/method access patterns.
// ArrayData has public fields (Shape, Strides, Dtype, Data, NoCopy) not methods.
// Swift: result.strides, result.dType, result.shape
// Go: result.Strides, result.Dtype, result.Shape
func ArrayDataFieldAccessRule() Rule {
	// Map Swift field names to Go field names
	fieldMap := map[string]string{
		"strides": "Strides",
		"shape":   "Shape",
		"dType":   "Dtype",
		"dtype":   "Dtype",
		"data":    "Data",
		"noCopy":  "NoCopy",
	}

	return Rule{
		Name: "ArrayData Field Access",
		Match: func(n Node) bool {
			// Match CallExpr: result.Shape() or result.Dtype() on ArrayData variable
			if call, ok := n.(*CallExpr); ok {
				if sel, ok := call.Fun.(*SelectorExpr); ok {
					methodName := sel.Sel.Name
					// Check if it's a method call that should be field access
					if methodName == "Shape" || methodName == "Dtype" || methodName == "Strides" {
						// Check if receiver is ArrayData type
						if id, ok := sel.X.(*Identifier); ok {
							if tc := GetCurrentTypeContext(); tc != nil {
								if tc.GetVar(id.Name) == TypeArrayData {
									return len(call.Args) == 0 // Only match no-arg calls
								}
							}
						}
					}
				}
			}
			// Match SelectorExpr: result.strides on ArrayData variable
			if sel, ok := n.(*SelectorExpr); ok {
				if _, needsFix := fieldMap[sel.Sel.Name]; needsFix {
					if id, ok := sel.X.(*Identifier); ok {
						if tc := GetCurrentTypeContext(); tc != nil {
							return tc.GetVar(id.Name) == TypeArrayData
						}
					}
				}
			}
			return false
		},
		Apply: func(n Node) Node {
			// Handle CallExpr (method call to field access)
			if call, ok := n.(*CallExpr); ok {
				sel := call.Fun.(*SelectorExpr)
				// Return just the SelectorExpr (field access) without the call
				return sel
			}
			// Handle SelectorExpr (field name capitalization)
			if sel, ok := n.(*SelectorExpr); ok {
				if newName, ok := fieldMap[sel.Sel.Name]; ok {
					sel.Sel.Name = newName
				}
				return sel
			}
			return n
		},
	}
}

// ShapeSpreadRule adds the spread operator (...) to arrayData.Shape when passed to variadic functions.
// Swift: MLXArray(arrayData.data, arrayData.shape, dtype: arrayData.dType)
// Go: mlx.NewArray(arrayData.Data, arrayData.Shape...) - needs spread for variadic shape
func ShapeSpreadRule() Rule {
	// Functions that have variadic shape parameters
	// Includes both Swift names (before transformation) and Go names (after transformation)
	variadicShapeFuncs := map[string]bool{
		// Swift names (pre-transformation)
		"MLXArray": true,
		// Go names (post-transformation)
		"NewArray":               true,
		"mlx.NewArray":           true,
		"NewArrayConverting":     true,
		"mlx.NewArrayConverting": true,
	}

	return Rule{
		Name: "Shape Spread",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			// Check if function is one with variadic shape
			funcName := getFuncNameFromCall(call)
			if !variadicShapeFuncs[funcName] {
				return false
			}
			// Check if any argument is a .Shape or .shape selector on an ArrayData variable
			for _, arg := range call.Args {
				if sel, ok := arg.Value.(*SelectorExpr); ok {
					// Match both Swift (shape) and Go (Shape) field names
					if sel.Sel.Name == "Shape" || sel.Sel.Name == "shape" {
						if id, ok := sel.X.(*Identifier); ok {
							if tc := GetCurrentTypeContext(); tc != nil {
								if tc.GetVar(id.Name) == TypeArrayData {
									return true
								}
							}
						}
					}
				}
			}
			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			// Find the .Shape/.shape argument and mark it as variadic
			for i := range call.Args {
				if sel, ok := call.Args[i].Value.(*SelectorExpr); ok {
					if sel.Sel.Name == "Shape" || sel.Sel.Name == "shape" {
						if id, ok := sel.X.(*Identifier); ok {
							if tc := GetCurrentTypeContext(); tc != nil {
								if tc.GetVar(id.Name) == TypeArrayData {
									call.Args[i].Variadic = true
								}
							}
						}
					}
				}
			}
			return call
		},
	}
}

// ExpandEllipsisOperationsRule transforms expandEllipsisOperations(shape, ops) to mlx.ExpandEllipsisOperations(shape, ops)
func ExpandEllipsisOperationsRule() Rule {
	return Rule{
		Name: "ExpandEllipsisOperations",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncName(call.Fun)
			return name == "expandEllipsisOperations"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			// Change to mlx.ExpandEllipsisOperations
			call.Fun = &SelectorExpr{
				X:   &Identifier{Name: "mlx"},
				Sel: &Identifier{Name: "ExpandEllipsisOperations"},
			}
			return call
		},
	}
}

// MLXArrayIndexOperationRule transforms .index(i) and .slice(s) enum cases to their arguments.
// This is used for MLXArrayIndexOperation enum in test helpers.
// Swift: .index(i) -> Go: i
// Swift: .slice(s) -> Go: s
func MLXArrayIndexOperationRule() Rule {
	return Rule{
		Name: "MLXArrayIndexOperation enum",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok || sel.X != nil {
				return false
			}
			return sel.Sel.Name == "index" || sel.Sel.Name == "slice"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			// Unwrap argument
			if len(call.Args) == 1 {
				arg := call.Args[0].Value
				// If argument is labeled (e.g. index: i), just take value
				return arg
			}
			return n
		},
	}
}

// MLXSliceInitRule transforms .init(start: s, end: e, stride: st) to mlx.Slice(s, e, st).
// Handles implicit Slice construction in array indexing operations.
func MLXSliceInitRule() Rule {
	return Rule{
		Name: "MLXSliceInit",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok || sel.X != nil {
				return false
			}
			if sel.Sel.Name != "init" {
				return false
			}

			// Check labels to confirm it's likely a Slice init
			hasStart, hasEnd, hasStride := false, false, false
			for _, arg := range call.Args {
				switch arg.Label {
				case "start":
					hasStart = true
				case "end":
					hasEnd = true
				case "stride":
					hasStride = true
				}
			}
			return hasStart || hasEnd || hasStride
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)

			// Default values
			// Start: 0
			// Stop: 0 (ignored if IsOpenEnd)
			// Step: 1
			// IsOpenEnd: true (default if end is missing)
			var start, stop, step Expr = &BasicLit{Kind: "INT", Value: "0"}, &BasicLit{Kind: "INT", Value: "0"}, &BasicLit{Kind: "INT", Value: "1"}
			isOpenEnd := true

			for _, arg := range call.Args {
				switch arg.Label {
				case "start":
					// If arg value is nil, keep default 0
					if !isNilIdent(arg.Value) {
						start = arg.Value
					}
				case "end":
					// If arg value is nil, keep default (IsOpenEnd=true)
					// If not nil, set stop and IsOpenEnd=false
					if !isNilIdent(arg.Value) {
						stop = arg.Value
						isOpenEnd = false
					}
				case "stride":
					// If arg value is nil, keep default 1
					if !isNilIdent(arg.Value) {
						step = arg.Value
					}
				}
			}

			// Construct mlx.Range{Start: start, Stop: stop, Step: step, IsOpenEnd: isOpenEnd}
			// We need to cast arguments to int because Range expects int fields, but args might be untyped or different types.
			// However, for struct literals, valid types are required.
			// Ideally we use mlx.RS, mlx.R helpers if simple enough, but they don't cover all cases (like IsOpenEnd=true with explicit params).
			// Let's use mlx.Range struct literal.

			// Helper to wrap in int() cast
			castToInt := func(e Expr) Expr {
				// If it's already an int literal, leaving it is fine (Go infers type for struct fields? No, strict)
				// BasicLit INT is untyped int, so it works.
				// If it's a variable (e.g. from generated code), it might need casting if it's int32.
				// For safety, wrap in int(...).
				return &CallExpr{
					Fun:  &Identifier{Name: "int"},
					Args: []CallArg{{Value: e}},
				}
			}

			return &CompositeLit{
				Type: &SelectorExpr{
					X:   &Identifier{Name: "mlx"},
					Sel: &Identifier{Name: "Range"},
				},
				Elts: []Expr{
					&BinaryExpr{Left: &Identifier{Name: "Start"}, Op: ":", Right: castToInt(start)},
					&BinaryExpr{Left: &Identifier{Name: "Stop"}, Op: ":", Right: castToInt(stop)},
					&BinaryExpr{Left: &Identifier{Name: "Step"}, Op: ":", Right: castToInt(step)},
					&BinaryExpr{Left: &Identifier{Name: "IsOpenEnd"}, Op: ":", Right: &Identifier{Name: fmt.Sprintf("%v", isOpenEnd)}},
				},
			}
		},
	}
}
