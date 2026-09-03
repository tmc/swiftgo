package ast

import "strings"

//go:generate go run golang.org/x/tools/cmd/stringer@latest -type=TypeInfo

// TypeInfo represents inferred type information for expressions
type TypeInfo int

const (
	TypeUnknown        TypeInfo = iota
	TypeScalar                  // float64, int, etc.
	TypeArray                   // *mlx.Array
	TypeArraySlice              // []*mlx.Array - result of split operations
	TypeArrayData               // mlx.ArrayData - result of AsData()
	TypePrimitiveSlice          // []int32, []float32, etc. - Go slice of primitives
	TypeBool
	TypeString
	TypeSliceReturningFunc // func(...) []*mlx.Array - directly callable functions (ForwardFunc, local closures)
	TypeImportedFunction   // mlxc.Closure - result of importFunction, needs MustImportedFunctionApply to call
	TypeValueAndGradFunc   // func([]*Array) ([]*Array, []*Array) - valueAndGrad result
	TypeNestedDictionary   // *mlx.NestedDictionary[T]
	TypeParameters         // mlx.Parameters (which is map[string]*mlx.ParameterItem)
	TypeModuleItem         // nn.ModuleItem
	TypeModuleItems        // map[string]nn.ModuleItem
	TypeNNLayer            // nn module layer (Linear, Upsample, etc.) - callable with Forward
	TypeOptimizerInstance  // *optimizer.SGD, etc. - has scalar fields
)

// TypeContext tracks variable types during translation
type TypeContext struct {
	vars                  map[string]TypeInfo
	closureParamCounts    map[string]int       // Tracks parameter counts for closure variables
	closureFirstParamType map[string]string    // Tracks first param type for closure variables (for compile detection)
	elementTypes          map[string]string    // Tracks element types for primitive slices (e.g., "float32", "int")
	renames               map[string]string    // Tracks variable renames (e.g. gradient -> g)
	ignoredNodes          map[interface{}]bool // Nodes to skip processing/renaming
}

// NewTypeContext creates a new type tracking context
func NewTypeContext() *TypeContext {
	return &TypeContext{
		vars:                  make(map[string]TypeInfo),
		closureParamCounts:    make(map[string]int),
		closureFirstParamType: make(map[string]string),
		elementTypes:          make(map[string]string),
		renames:               make(map[string]string),
		ignoredNodes:          make(map[interface{}]bool),
	}
}

// SetClosureParamCount records the number of parameters for a closure variable
func (tc *TypeContext) SetClosureParamCount(name string, count int) {
	tc.closureParamCounts[name] = count
}

// GetClosureParamCount returns the parameter count for a closure variable, or 0 if unknown
func (tc *TypeContext) GetClosureParamCount(name string) int {
	if count, ok := tc.closureParamCounts[name]; ok {
		return count
	}
	return 0
}

// SetClosureFirstParamType records the first parameter type for a closure variable
// This is used for compile detection to distinguish ForwardFunc vs UnaryFunc
func (tc *TypeContext) SetClosureFirstParamType(name string, paramType string) {
	tc.closureFirstParamType[name] = paramType
}

// GetClosureFirstParamType returns the first parameter type for a closure variable
func (tc *TypeContext) GetClosureFirstParamType(name string) string {
	if t, ok := tc.closureFirstParamType[name]; ok {
		return t
	}
	return ""
}

// SetVar sets the inferred type for a variable
func (tc *TypeContext) SetVar(name string, t TypeInfo) {
	tc.vars[name] = t
}

// GetVar returns the inferred type for a variable.
// It first checks explicitly set types, then falls back to name-based heuristics.
func (tc *TypeContext) GetVar(name string) TypeInfo {
	if t, ok := tc.vars[name]; ok {
		return t
	}
	// Fall back to name-based heuristics
	return tc.inferVarNameType(name)
}

// SetElementType records the element type for a primitive slice variable
func (tc *TypeContext) SetElementType(name string, elemType string) {
	tc.elementTypes[name] = elemType
}

// GetElementType returns the element type for a primitive slice variable
func (tc *TypeContext) GetElementType(name string) string {
	if t, ok := tc.elementTypes[name]; ok {
		return t
	}
	return ""
}

// SetRename registers a variable rename mapping
func (tc *TypeContext) SetRename(oldName, newName string) {
	tc.renames[oldName] = newName
}

// GetRename returns the new name for a variable if it has been renamed
func (tc *TypeContext) GetRename(name string) string {
	if newName, ok := tc.renames[name]; ok {
		return newName
	}
	return ""
}

// IgnoreNode marks a node to be ignored by certain rules (e.g. renaming)
func (tc *TypeContext) IgnoreNode(n interface{}) {
	tc.ignoredNodes[n] = true
}

// IsIgnored checks if a node should be ignored
func (tc *TypeContext) IsIgnored(n interface{}) bool {
	return tc.ignoredNodes[n]
}

// inferVarNameType applies heuristics based on variable naming patterns.
// This is separate from InferType to avoid recursion.
func (tc *TypeContext) inferVarNameType(name string) TypeInfo {
	// Common scalar variable patterns
	scalars := map[string]bool{
		"i": true, "j": true, "k": true, "idx": true, "count": true,
		"n": true, "m": true, "len": true, "size": true,
	}
	if scalars[name] {
		return TypeScalar
	}
	// Common array slice patterns - function parameters with plural names
	// that typically hold []*mlx.Array (result of split, or array-of-arrays)
	arraySlices := map[string]bool{
		"arrays":     true, // func f(arrays: [MLXArray]) -> [MLXArray]
		"splits":     true, // result of split operations
		"parts":      true, // partitions
		"chunks":     true, // array chunks
		"inputs":     true, // input arrays
		"outputs":    true, // output arrays
		"gradients":  true, // gradient arrays
		"parameters": true, // model parameters as array
	}
	if arraySlices[name] {
		return TypeArraySlice
	}
	// Module item types
	moduleItems := map[string]bool{
		"child": true, "item": true, "val": true,
	}
	if moduleItems[name] {
		return TypeModuleItem
	}
	// Note: TypePrimitiveSlice is tracked dynamically in gen.go when we see
	// VarDecl with ArrayLit/TypedArrayLit values, not by name heuristics
	return TypeUnknown
}

// InferType attempts to infer the type of an expression
func (tc *TypeContext) InferType(e Expr) TypeInfo {
	switch v := e.(type) {
	case *BasicLit:
		switch v.Kind {
		case "INT", "FLOAT":
			return TypeScalar
		case "STRING":
			return TypeString
		}
	case *ArrayLit, *TypedArrayLit:
		// Array literals are primitive slices ([]int, []float32, etc.)
		return TypePrimitiveSlice
	case *Identifier:
		// Use GetVar which checks explicit types and falls back to heuristics
		return tc.GetVar(v.Name)
	case *CallExpr:
		// Infer from function name
		name := getFuncName(v.Fun)
		// Functions that return ImportedFunction (needs MustImportedFunctionApply to call)
		importedFuncs := []string{
			"importFunction",          // Swift form
			"mlx.NewImportedFunction", // Go form after transformation
		}
		for _, f := range importedFuncs {
			if name == f {
				return TypeImportedFunction
			}
		}
		// Functions that return ForwardFunc or callable (directly callable, returns []*Array)
		sliceReturningFuncs := []string{
			"mlx.CompileForwardFunc", // Compiles and returns ForwardFunc (directly callable)
			"compile",                // Swift compile() returns callable
		}
		for _, f := range sliceReturningFuncs {
			if name == f {
				return TypeSliceReturningFunc
			}
		}
		// Functions that return valueAndGrad func (callable that returns two []*mlx.Array)
		valueAndGradFuncs := []string{
			"valueAndGrad",         // Swift form
			"mlx.ValueAndGradFunc", // Go form after transformation
		}
		for _, f := range valueAndGradFuncs {
			if name == f {
				return TypeValueAndGradFunc
			}
		}

		// MLX NestedDictionary and Parameters constructors
		if indexExpr, ok := v.Fun.(*IndexExpr); ok {
			if id, ok := indexExpr.X.(*Identifier); ok {
				if id.Name == "mlx.NewNestedDictionary" {
					// We need to extract the generic type argument from the IndexExpr.Indices
					// For now, just return the base type, and rely on rule to extract type.
					return TypeNestedDictionary
				}
			}
		}
		// Special handling for NewParameterDict, as it is a specific constructor in mlx.parameters.go
		if name == "mlx.NewParameterDict" {
			return TypeParameters
		}

		// Functions that return nn.ModuleItems
		if name == "nn.Children" || name == "nn.Items" {
			return TypeModuleItems
		}

		// NN layer constructors - variables holding these need .Forward() calls
		nnLayerConstructors := []string{
			"nn.NewUpsample", "nn.NewLinear", "nn.MustNewLinear",
			"nn.NewConv1d", "nn.NewConv2d", "nn.NewConv3d",
			"nn.NewEmbedding", "nn.MustNewEmbedding",
			"nn.NewDropout", "nn.MustNewDropout",
			"nn.NewDropout2d", "nn.MustNewDropout2d",
			"nn.NewDropout3d", "nn.MustNewDropout3d",
			"nn.NewLayerNorm", "nn.MustNewLayerNorm",
			"nn.NewRMSNorm", "nn.MustNewRMSNorm",
			"nn.NewBatchNorm", "nn.MustNewBatchNorm",
			"nn.NewGroupNorm", "nn.MustNewGroupNorm",
			"nn.NewInstanceNorm",
			"nn.NewRoPE",
			"nn.NewSinusoidalPositionalEncoding",
			"nn.NewMaxPool1d", "nn.NewMaxPool2d",
			"nn.NewAvgPool1d", "nn.NewAvgPool2d",
			"nn.NewPReLU", "nn.MustNewPReLU",
			// Activation modules
			"nn.NewSigmoid", "nn.NewTanh", "nn.NewReLU", "nn.NewReLU6",
			"nn.NewSoftmax", "nn.NewSoftplus", "nn.NewSoftsign",
			"nn.NewCELU", "nn.NewSiLU", "nn.NewGELU", "nn.NewMish",
			"nn.NewLeakyReLU", "nn.NewELU", "nn.NewGLU", "nn.NewHardSwish",
			"nn.NewStep", "nn.NewSELU", "nn.NewLogSigmoid", "nn.NewLogSoftmax",
		}
		for _, c := range nnLayerConstructors {
			if name == c {
				return TypeNNLayer
			}
		}

		// MLX array-producing functions (both Swift and Go forms)
		arrayFuncs := []string{
			"mlx.Zeros", "mlx.Ones", "mlx.Zeros", "mlx.Ones",
			"mlx.NewArray", "mlx.NewArrayFromScalar", "mlx.Add", "mlx.Subtract",
			"mlx.Multiply", "mlx.Divide",
			"mlx.Arange", "mlx.Arange", "mlx.Linspace", "mlx.Full",
			"mlx.NewScalar",
			// Math functions (return arrays) - both Swift and Go forms
			"cos", "sin", "tan", "exp", "log", "log2", "log10", "sqrt", "abs",
			"ceil", "floor", "round", "sigmoid", "tanh", "relu",
			"mlx.Cos", "mlx.Sin", "mlx.Tan",
			"mlx.Exp", "mlx.Log", "mlx.Log2", "mlx.Log10",
			"mlx.Sqrt", "mlx.Rsqrt", "mlx.Abs",
			"mlx.Ceil", "mlx.Floor", "mlx.Round",
			"mlx.Sigmoid", "mlx.Tanh", "mlx.Relu",
			// Comparison functions (return boolean arrays)
			"mlx.Less", "mlx.LessEqual", "mlx.Greater", "mlx.GreaterEqual",
			"mlx.Equal", "mlx.NotEqual",
			// Concatenation functions
			"mlx.MustConcatenate", "mlx.MustConcatenateAxis", "mlx.MustStack",
			// Convolution functions
			"mlx.Conv1d", "mlx.Conv2d", "mlx.Conv3d",
			// Scalar arithmetic functions
			"mlx.AddScalar", "mlx.SubtractScalar", "mlx.MultiplyScalar", "mlx.DivideScalar",
			"MLXArray", // Swift constructor - treated as array before transformation
			// Random functions (both Swift and Go forms)
			"random.Normal", "random.Uniform", "random.Randint",
			"random.MustNormal", "random.MustUniform", "random.MustRandint",
			"random.MustBernoulli", "random.MustTruncatedNormal", "random.MustGumbel",
			"MLXRandom.normal", "MLXRandom.uniform", "MLXRandom.randint",
			"random.MustKey", "MLXRandom.key", "random.MustSplit",
			"random.MustCategorical", "random.MustCategoricalNumSamples",
			"normal", "uniform", // Standalone forms
			"zeros", "ones",
		}
		for _, f := range arrayFuncs {
			if name == f {
				return TypeArray
			}
		}
		// Check if calling a variable that holds a slice-returning function
		// e.g., testState([]*mlx.Array{...}) where testState is a closure returning []*mlx.Array
		if id, ok := v.Fun.(*Identifier); ok {
			varType := tc.GetVar(id.Name)
			if varType == TypeSliceReturningFunc || varType == TypeImportedFunction {
				// Calling a slice-returning function returns []*mlx.Array
				return TypeArraySlice
			}
		}
		// Method calls that return arrays
		if sel, ok := v.Fun.(*SelectorExpr); ok {
			method := sel.Sel.Name
			arrayMethods := []string{
				"MustReal", "MustImag", "MustMean", "MustSum", "MustProd",
				"MustAll", "MustAny", "Astype", "MustAstype", "MustMin", "MustMax",
				"MustReshape", "MustFlatten", "MustSqueeze", "MustSqueezed",
				"MustTranspose", "MustTransposed", "MustExpandDims",
				"Reshaped", "Flattened", "T",
				"MustIndex", "MustAdd", "MustSubtract", "MustMultiply", "MustDivide",
				"MustAsImaginary", "MustRealPart", "MustImaginaryPart",
			}
			for _, m := range arrayMethods {
				if method == m {
					return TypeArray
				}
			}
			// Methods that return []*mlx.Array (slice of arrays)
			sliceMethods := []string{
				"MustSplit", "Split", "MustSplitSections", "SplitSections",
				"split",             // Swift form
				"Apply",             // fast.Kernel.Apply returns []*mlx.Array
				"ApplyWithTemplate", // fast.Kernel.ApplyWithTemplate returns []*mlx.Array
			}
			for _, m := range sliceMethods {
				if method == m {
					return TypeArraySlice
				}
			}
			// Methods that return mlx.ArrayData
			if method == "AsData" || method == "asData" {
				return TypeArrayData
			}
		}
	case *SelectorExpr:
		// Check if accessing field of an optimizer
		if tc.InferType(v.X) == TypeOptimizerInstance {
			// Check against known scalar fields
			scalarFields := map[string]bool{
				"LearningRate": true, "learningRate": true,
				"Momentum": true, "momentum": true,
				"WeightDecay": true, "weightDecay": true,
				"Dampening": true, "dampening": true,
				"Alpha": true, "alpha": true,
				"Eps": true, "eps": true,
				"Beta1": true, "beta1": true,
				"Beta2": true, "beta2": true,
				"Rho": true, "rho": true,
				"Nesterov": true, "nesterov": true,
				"Amsgrad": true, "amsgrad": true,
				"Maximize": true, "maximize": true,
				"Foreach": true, "foreach": true,
				"Differentiable": true, "differentiable": true,
				"Capturable": true, "capturable": true,
				"Dynamic": true, "dynamic": true,
			}
			if scalarFields[v.Sel.Name] {
				return TypeScalar
			}
		}
	case *BinaryExpr:
		// If either operand is an array, result is array
		leftType := tc.InferType(v.Left)
		rightType := tc.InferType(v.Right)
		if leftType == TypeArray || rightType == TypeArray {
			return TypeArray
		}
		if leftType == TypeScalar && rightType == TypeScalar {
			return TypeScalar
		}
	case *ParenExpr:
		// Unwrap parentheses and infer type of inner expression
		return tc.InferType(v.X)
	case *TryExpr:
		// Unwrap try expression and infer type of inner expression
		return tc.InferType(v.X)
	case *TypedFuncLit:
		// Function literals that return []*mlx.Array or []*Array are slice-returning functions
		if strings.Contains(v.ReturnType, "[]*mlx.Array") || strings.Contains(v.ReturnType, "[]*Array") {
			return TypeSliceReturningFunc
		}
	}
	return TypeUnknown
}

// InferVarDeclType infers the type from a variable declaration
func (tc *TypeContext) InferVarDeclType(d *VarDecl) TypeInfo {
	if d.Value != nil {
		return tc.InferType(d.Value)
	}
	return TypeUnknown
}

// ProcessVarDecl records the type of a variable declaration
func (tc *TypeContext) ProcessVarDecl(d *VarDecl) {
	if d.Name != nil {
		tc.SetVar(d.Name.Name, tc.InferVarDeclType(d))

		// Track element types for primitive slices
		if d.Value != nil {
			if typedArr, ok := d.Value.(*TypedArrayLit); ok {
				tc.SetElementType(d.Name.Name, typedArr.Type)
			}
		}

		// Track closure parameter counts for closure variables
		if d.Value != nil {
			switch v := d.Value.(type) {
			case *ClosureExpr:
				tc.SetClosureParamCount(d.Name.Name, len(v.Params))
			case *FuncLit:
				tc.SetClosureParamCount(d.Name.Name, len(v.Params))
			case *TypedFuncLit:
				tc.SetClosureParamCount(d.Name.Name, len(v.Params))
			}
		}
	}
}

// ProcessTupleVarDecl records types for tuple variable declarations.
// For example, `let (value, grad) = vg([x])` where vg is TypeValueAndGradFunc
// sets both value and grad to TypeArraySlice.
func (tc *TypeContext) ProcessTupleVarDecl(d *TupleVarDecl) {
	if d.Value == nil || len(d.Names) == 0 {
		return
	}
	// Infer type from the value expression
	valueType := tc.InferType(d.Value)

	// Handle valueAndGrad function results - both elements are TypeArraySlice
	if valueType == TypeValueAndGradFunc {
		// This is a call to a valueAndGrad function, so the value itself is the func
		// We need to check if Value is a CallExpr where Fun is a TypeValueAndGradFunc variable
		for _, name := range d.Names {
			if name != nil && name.Name != "_" {
				tc.SetVar(name.Name, TypeArraySlice)
			}
		}
		return
	}

	// Check if it's a call to a variable of type TypeValueAndGradFunc
	if call, ok := d.Value.(*CallExpr); ok {
		if id, ok := call.Fun.(*Identifier); ok {
			if tc.GetVar(id.Name) == TypeValueAndGradFunc {
				// Both elements of the tuple are []*mlx.Array
				for _, name := range d.Names {
					if name != nil && name.Name != "_" {
						tc.SetVar(name.Name, TypeArraySlice)
					}
				}
				return
			}
		}
	}
}
