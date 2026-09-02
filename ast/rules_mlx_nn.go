package ast

import "strings"

// GetNNRules returns nn-specific transformation rules.
// These handle neural network layer constructors, module traversal, etc.
func GetNNRules() []Rule {
	return []Rule{
		// Implicit member unwrapping (must be early)
		ImplicitMemberInitRule(), // Transform .init(x) to x (unwrap IntOrPair etc.)

		// Implicit member enum translations (must be early)
		UpsampleModeImplicitMemberRule(), // Transform .nearest, .linear() to nn.UpsampleMode*

		// Layer constructors
		NNLinearRule(),
		NNQuantizedLinearRule(),
		NNEmbeddingRule(),
		NNConv1dRule(),
		NNConv2dRule(),
		NNDropoutRule(),
		NNDropout2dRule(),
		NNDropout3dRule(),
		NNLayerNormRule(),
		NNRMSNormRule(),
		NNBatchNormRule(),
		NNGroupNormRule(),
		NNInstanceNormRule(),
		NNRoPERule(),
		NNSinusoidalPositionalEncodingRule(),
		NNMaxPool1dRule(),
		NNMaxPool2dRule(),
		NNAvgPool1dRule(),
		NNAvgPool2dRule(),
		NNUpsampleRule(),
		NNCrossEntropyRule(),

		// Layer callables and activation modules
		NNLayerCallableRule(),     // Transform Layer(args)(input) to nn.NewLayer(args).Forward(input)
		NNLayerVariableCallRule(), // Transform layerVar(input) to layerVar.Forward(input)
		ActivationModuleRule(),    // Transform Sigmoid() to nn.NewSigmoid(), etc.

		// Module parameters and updates
		DotValueEnumRule(),           // Transform .value(x) to x (unwrap NestedItem value)
		DotArrayEnumRule(),           // Transform .array([...]) to [...] (unwrap NestedItem array)
		ModuleParametersRule(),       // Transform ModuleParameters(values: [...]) to nn.P(...)
		ModuleChildrenLiteralRule(),  // Transform ModuleChildren(values: [...]) to nn.ModuleChildren{...}
		QuantizeRule(),               // Transform quantize(model: m) to nn.Quantize(m)
		ToQuantizedDefaultModeRule(), // Add default mlx.QuantizationModeAffine when ToQuantized has 2 args
		DescribeExtraRule(),          // Transform m.describeExtra(n) to nn.DescribeExtra(m, n)

		// Module reflection/traversal
		ModuleReflectRule(),             // Transform m.children() to nn.ReflectChildren(m)
		ModuleVisitRule(),               // Transform m.visit(closure) to nn.Visit(m, closure)
		ModuleFilterAllRule(),           // Transform Module.filterAll to nn.FilterAll
		ModuleFilterMapRule(),           // Transform m.filterMap(filter: f) to nn.FilterMap(m, f, nn.MapIdentity)
		ModuleUpdateRule(),              // Transform m.update(modules: u) to nn.UpdateModulesFromDict(m, u)
		ModuleMapIndexRule(),            // Transform modules.MustIndex("key") to modules["key"]
		NNModulePropertyAccessRule(),    // Add the new rule for nn.ModuleItem/ModuleItems properties
		Shape3Rule(),                    // Transform x.Shape3 to nn.Shape3(x)
		NNTypeAssertionRule(),           // Transform TypeAssertExpr types (Linear -> nn.Linear)
		NNTypeRewriteRule(),             // Transform bare identifiers (Linear -> nn.Linear)
		// Note: ModuleItemComparisonRule and ModuleItemParameterRule are registered in
		// transformers.go AFTER TupleSwitchRule so they can transform the generated comparisons
	}
}

// NNTypeAssertionRule transforms type assertions for nn types:
// x.(*Linear) -> x.(*nn.Linear)
func NNTypeAssertionRule() Rule {
	return Rule{
		Name: "NN Type Assertion",
		Match: func(n Node) bool {
			// Match TypeAssertExpr
			ta, ok := n.(*TypeAssertExpr)
			if !ok {
				return false
			}
			// Check if Type is a pointer to Identifier
			// *Linear -> UnaryExpr(*, Identifier(Linear))
			unary, ok := ta.Type.(*UnaryExpr)
			if !ok || unary.Op != "*" {
				return false
			}
			id, ok := unary.X.(*Identifier)
			if !ok {
				return false
			}
			// Check against known types
			return isNNType(id.Name)
		},
		Apply: func(n Node) Node {
			ta := n.(*TypeAssertExpr)
			unary := ta.Type.(*UnaryExpr)
			id := unary.X.(*Identifier)

			// Transform *Linear to *nn.Linear
			return &TypeAssertExpr{
				X: ta.X,
				Type: &UnaryExpr{
					Op: "*",
					X: &SelectorExpr{
						X:   &Identifier{Name: "nn"},
						Sel: id,
					},
				},
			}
		},
	}
}

// NNTypeRewriteRule transforms bare identifiers for nn types:
// Linear -> nn.Linear
// This handles variable types and other references not caught by specific rules.
func NNTypeRewriteRule() Rule {
	return Rule{
		Name: "NN Type Rewrite",
		Match: func(n Node) bool {
			id, ok := n.(*Identifier)
			if !ok {
				return false
			}
			// Only match if it's a known NN type
			return isNNType(id.Name)
		},
		Apply: func(n Node) Node {
			id := n.(*Identifier)
			return &SelectorExpr{
				X:   &Identifier{Name: "nn"},
				Sel: id,
			}
		},
	}
}

func isNNType(name string) bool {
	types := map[string]bool{
		"Linear":                       true,
		"Conv1d":                       true,
		"Conv2d":                       true,
		"Conv3d":                       true,
		"Embedding":                    true,
		"LayerNorm":                    true,
		"RMSNorm":                      true,
		"GroupNorm":                    true,
		"BatchNorm":                    true,
		"InstanceNorm":                 true,
		"RoPE":                         true,
		"SinusoidalPositionalEncoding": true,
		"Dropout":                      true,
		"Dropout2d":                    true,
		"Dropout3d":                    true,
		"AvgPool1d":                    true,
		"AvgPool2d":                    true,
		"MaxPool1d":                    true,
		"MaxPool2d":                    true,
		"PReLU":                        true,
		"QuantizedLinear":              true,
		"QuantizedEmbedding":           true,
	}
	return types[name]
}

// ModuleFilterAllRule transforms Module.filterAll to FilterAll (local helper)
// Note: Uses local FilterAll helper which has func(string, interface{}) bool signature
// that matches test module FilterMap methods. The nn.FilterAll has a different signature.
func ModuleFilterAllRule() Rule {
	return Rule{
		Name: "Module.filterAll to FilterAll",
		Match: func(n Node) bool {
			sel, ok := n.(*SelectorExpr)
			if !ok {
				return false
			}
			if id, ok := sel.X.(*Identifier); ok {
				return id.Name == "Module" && sel.Sel != nil && sel.Sel.Name == "filterAll"
			}
			return false
		},
		Apply: func(n Node) Node {
			// Use local FilterAll helper (no nn. prefix)
			return &Identifier{Name: "FilterAll"}
		},
	}
}

// ModuleFilterMapRule transforms m.filterMap(filter: f) to m.FilterMap(f)
func ModuleFilterMapRule() Rule {
	return Rule{
		Name: "Module.filterMap call",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok {
				return false
			}
			return sel.Sel != nil && sel.Sel.Name == "filterMap"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)

			// Extract filter argument
			var filter Expr
			for _, arg := range call.Args {
				if arg.Label == "filter" {
					filter = arg.Value
					break
				}
			}
			if filter == nil && len(call.Args) > 0 {
				filter = call.Args[0].Value
			}

			return &CallExpr{
				Fun: &SelectorExpr{
					X:   sel.X,
					Sel: &Identifier{Name: "FilterMap"},
				},
				Args: []CallArg{{Value: filter}},
			}
		},
	}
}

// ModuleUpdateRule transforms:
// - m.update(modules: u) -> nn.UpdateModulesFromDict(m, u)
// - m.update(parameters: p) -> nn.UpdateParameters(m, p)
func ModuleUpdateRule() Rule {
	return Rule{
		Name: "Module.update",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok {
				return false
			}
			if sel.Sel == nil || sel.Sel.Name != "update" {
				return false
			}
			// Match "modules:" or "parameters:"
			for _, arg := range call.Args {
				if arg.Label == "modules" || arg.Label == "parameters" {
					return true
				}
			}
			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)

			var updateArg Expr
			isModules := false
			isParameters := false
			hasVerifyAll := false

			for _, arg := range call.Args {
				if arg.Label == "modules" {
					updateArg = arg.Value
					isModules = true
				} else if arg.Label == "parameters" {
					updateArg = arg.Value
					isParameters = true
				}
				if arg.Label == "verify" {
					if sel, ok := arg.Value.(*SelectorExpr); ok && sel.Sel != nil && sel.Sel.Name == "all" {
						hasVerifyAll = true
					}
				}
			}

			if isParameters {
				// m.update(parameters: p) -> nn.UpdateParameters(m, p)
				// Ignoring verify mode for now as UpdateParameters doesn't support it yet
				return &CallExpr{
					Fun: ParseFuncExpr("nn.UpdateParameters"),
					Args: []CallArg{
						{Value: sel.X},
						{Value: updateArg},
					},
				}
			}

			if isModules {
				if hasVerifyAll {
					return &CallExpr{
						Fun: ParseFuncExpr("nn.VerifyUpdateModules"),
						Args: []CallArg{
							{Value: sel.X},
							{Value: updateArg},
						},
					}
				}
				return &CallExpr{
					Fun: ParseFuncExpr("nn.UpdateModulesFromDict"),
					Args: []CallArg{
						{Value: sel.X},
						{Value: updateArg},
					},
				}
			}

			return n
		},
	}
}



// ModuleMapIndexRule transforms modules.MustIndex("key") to modules["key"]
// This handles Go map bracket notation for module maps returned by nn.ReflectChildren, etc.
// Swift: modules["child"]  ->  gen.go creates modules.MustIndex("child")  ->  this rule creates modules["child"]
func ModuleMapIndexRule() Rule {
	return Rule{
		Name: "map[string]Module index to bracket notation",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok || len(call.Args) != 1 {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok || sel.Sel == nil || sel.Sel.Name != "MustIndex" {
				return false
			}
			// Check if the argument is a string literal (map key)
			arg := call.Args[0].Value
			if lit, ok := arg.(*BasicLit); ok && lit.Kind == "STRING" {
				// Check if receiver is named "modules" or similar map pattern
				if id, ok := sel.X.(*Identifier); ok {
					return id.Name == "modules" || strings.HasSuffix(id.Name, "Modules")
				}
			}
			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)
			// Convert modules.MustIndex("key") to modules["key"]
			return &SliceIndexExpr{
				X:     sel.X,
				Index: call.Args[0].Value,
			}
		},
	}
}

// nnModulePropertyAccessRule transforms properties of nn.ModuleItem and nn.ModuleItems
// Swift: child.value -> child.Unwrap()
// Swift: items.count -> items.Count()
func nnModulePropertyAccessRule() Rule {
	return Rule{
		Name: "nn.ModuleItem/ModuleItems property access",
		Match: func(n Node) bool {
			sel, ok := n.(*SelectorExpr)
			if !ok {
				return false
			}
			// Match properties like .value, .module, .parameters, .count
			switch sel.Sel.Name {
			case "value", "module", "parameters", "count":
				// Check if the receiver is likely a ModuleItem or ModuleItems
				tc := GetCurrentTypeContext()
				if tc == nil {
					return false
				}
				if id, ok := sel.X.(*Identifier); ok {
					t := tc.GetVar(id.Name)
					return t == TypeModuleItem || t == TypeModuleItems
				}
				if call, ok := sel.X.(*CallExpr); ok {
					// Check return type of call
					return tc.InferType(call) == TypeModuleItem || tc.InferType(call) == TypeModuleItems
				}
			}
			return false
		},
		Apply: func(n Node) Node {
			sel := n.(*SelectorExpr)
			propertyName := sel.Sel.Name
			receiver := sel.X

			// Map Swift property names to Go methods or fields
			switch propertyName {
			case "value":
				// child.value -> child.Unwrap()
				return &CallExpr{
					Fun: &SelectorExpr{
						X:   receiver,
						Sel: &Identifier{Name: "Unwrap"},
					},
					Args: nil,
				}
			case "module":
				// child.module -> child.Module()
				return &CallExpr{
					Fun: &SelectorExpr{
						X:   receiver,
						Sel: &Identifier{Name: "Module"},
					},
					Args: nil,
				}
			case "parameters":
				// child.parameters -> child.Parameters()
				return &CallExpr{
					Fun: &SelectorExpr{
						X:   receiver,
						Sel: &Identifier{Name: "Parameters"},
					},
					Args: nil,
				}
			case "count":
				// items.count -> items.Count()
				return &CallExpr{
					Fun: &SelectorExpr{
						X:   receiver,
						Sel: &Identifier{Name: "Count"},
					},
					Args: nil,
				}
			}
			return n
		},
	}
}

// NNLinearRule transforms Linear(inputDims, outputDims) to nn.NewLinear(inputDims, outputDims, true, nil)
func NNLinearRule() Rule {
	return Rule{
		Name: "nn.Linear constructor",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			return name == "Linear" && len(call.Args) >= 2
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			// Check if there's a bias: false argument
			hasBias := true
			for _, arg := range call.Args {
				if arg.Label == "bias" {
					if id, ok := arg.Value.(*Identifier); ok && id.Name == "false" {
						hasBias = false
					}
				}
			}
			biasArg := &Identifier{Name: "true"}
			if !hasBias {
				biasArg = &Identifier{Name: "false"}
			}
			return &CallExpr{
				Fun: ParseFuncExpr("nn.MustNewLinear"),
				Args: []CallArg{
					call.Args[0], // inputDims
					call.Args[1], // outputDims
					{Value: biasArg},
					{Value: &Identifier{Name: "nil"}}, // seed
				},
			}
		},
	}
}

// NNQuantizedLinearRule transforms QuantizedLinear(inputDims, outputDims) to nn.NewQuantizedLinearFromDims(inputDims, outputDims)
func NNQuantizedLinearRule() Rule {
	return Rule{
		Name: "nn.QuantizedLinear constructor",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			return name == "QuantizedLinear" && len(call.Args) >= 2
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			// QuantizedLinear(256, 256) -> nn.NewQuantizedLinearFromDims(256, 256)
			return &CallExpr{
				Fun: ParseFuncExpr("nn.NewQuantizedLinearFromDims"),
				Args: []CallArg{
					call.Args[0], // inputDims
					call.Args[1], // outputDims
				},
			}
		},
	}
}

// NNEmbeddingRule transforms Embedding(embeddingCount: n, dimensions: d) to nn.MustNewEmbedding(n, d, nil)
func NNEmbeddingRule() Rule {
	return Rule{
		Name: "nn.Embedding constructor",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			return name == "Embedding" && len(call.Args) >= 2
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			return &CallExpr{
				Fun: ParseFuncExpr("nn.MustNewEmbedding"),
				Args: []CallArg{
					call.Args[0],                      // embeddingCount
					call.Args[1],                      // dimensions
					{Value: &Identifier{Name: "nil"}}, // seed
				},
			}
		},
	}
}

// NNConv1dRule transforms Conv1d(inputChannels: n, outputChannels: m, kernelSize: k) to nn.NewConv1d(n, m, k, 1, 0, 1, 1, true)
func NNConv1dRule() Rule {
	return Rule{
		Name: "nn.Conv1d constructor",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			return name == "Conv1d" && len(call.Args) >= 3
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			// Get the required args - Swift uses named params: inputChannels, outputChannels, kernelSize
			inputChannels := call.Args[0].Value
			outputChannels := call.Args[1].Value
			kernelSize := call.Args[2].Value

			// Default values - use Expr type to allow overriding
			var stride Expr = &BasicLit{Kind: "INT", Value: "1"}
			var padding Expr = &BasicLit{Kind: "INT", Value: "0"}
			var dilation Expr = &BasicLit{Kind: "INT", Value: "1"}
			var groups Expr = &BasicLit{Kind: "INT", Value: "1"}
			var bias Expr = &Identifier{Name: "true"}

			// Check for optional parameters
			for _, arg := range call.Args[3:] {
				switch arg.Label {
				case "stride":
					stride = arg.Value
				case "padding":
					padding = arg.Value
				case "dilation":
					dilation = arg.Value
				case "groups":
					groups = arg.Value
				case "bias":
					if id, ok := arg.Value.(*Identifier); ok && id.Name == "false" {
						bias = &Identifier{Name: "false"}
					}
				}
			}

			return &CallExpr{
				Fun: ParseFuncExpr("nn.MustNewConv1dFull"),
				Args: []CallArg{
					{Value: inputChannels},
					{Value: outputChannels},
					{Value: kernelSize},
					{Value: stride},
					{Value: padding},
					{Value: dilation},
					{Value: groups},
					{Value: bias},
				},
			}
		},
	}
}

// NNConv2dRule transforms Conv2d(inputChannels: n, outputChannels: m, kernelSize: k) to nn.MustNewConv2dFull(...)
func NNConv2dRule() Rule {
	return Rule{
		Name: "nn.Conv2d constructor",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			return name == "Conv2d" && len(call.Args) >= 3
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			inputChannels := call.Args[0].Value
			outputChannels := call.Args[1].Value
			kernelSize := toIntArray2(call.Args[2].Value)

			// Default values - use Expr type to allow overriding
			var stride Expr = toIntArray2(&BasicLit{Kind: "INT", Value: "1"})
			var padding Expr = toIntArray2(&BasicLit{Kind: "INT", Value: "0"})
			var dilation Expr = toIntArray2(&BasicLit{Kind: "INT", Value: "1"})
			var groups Expr = &BasicLit{Kind: "INT", Value: "1"}
			var bias Expr = &Identifier{Name: "true"}

			for _, arg := range call.Args[3:] {
				switch arg.Label {
				case "stride":
					stride = toIntArray2(arg.Value)
				case "padding":
					padding = toIntArray2(arg.Value)
				case "dilation":
					dilation = toIntArray2(arg.Value)
				case "groups":
					groups = arg.Value
				case "bias":
					if id, ok := arg.Value.(*Identifier); ok && id.Name == "false" {
						bias = &Identifier{Name: "false"}
					}
				}
			}

			return &CallExpr{
				Fun: ParseFuncExpr("nn.MustNewConv2dFull"),
				Args: []CallArg{
					{Value: inputChannels},
					{Value: outputChannels},
					{Value: kernelSize},
					{Value: stride},
					{Value: padding},
					{Value: dilation},
					{Value: groups},
					{Value: bias},
				},
			}
		},
	}
}

func toIntArray2(e Expr) Expr {
	if _, ok := e.(*FixedArrayLit); ok {
		return e
	}
	if _, ok := e.(*ArrayLit); ok {
		return e // assume it's already an array literal [x, y]
	}
	// Wrap scalar in [2]int{e, e}
	return &FixedArrayLit{
		Size:     2,
		Type:     "int",
		Elements: []Expr{e, e},
	}
}

// NNDropoutRule transforms Dropout(p: 0.5) to nn.NewDropout(0.5)
func NNDropoutRule() Rule {
	return Rule{
		Name: "nn.Dropout constructor",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			return name == "Dropout"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			var p Expr = &BasicLit{Kind: "FLOAT", Value: "0.5"}
			if len(call.Args) > 0 {
				p = call.Args[0].Value
			}
			return &CallExpr{
				Fun:  ParseFuncExpr("nn.MustNewDropout"),
				Args: []CallArg{{Value: p}},
			}
		},
	}
}

// NNDropout2dRule transforms Dropout2d(p: 0.5) to nn.MustNewDropout2d(0.5)
func NNDropout2dRule() Rule {
	return Rule{
		Name: "nn.Dropout2d constructor",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			return name == "Dropout2d"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			var p Expr = &BasicLit{Kind: "FLOAT", Value: "0.5"}
			if len(call.Args) > 0 {
				p = call.Args[0].Value
			}
			return &CallExpr{
				Fun:  ParseFuncExpr("nn.MustNewDropout2d"),
				Args: []CallArg{{Value: p}},
			}
		},
	}
}

// NNDropout3dRule transforms Dropout3d(p: 0.5) to nn.MustNewDropout3d(0.5)
func NNDropout3dRule() Rule {
	return Rule{
		Name: "nn.Dropout3d constructor",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			return name == "Dropout3d"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			var p Expr = &BasicLit{Kind: "FLOAT", Value: "0.5"}
			if len(call.Args) > 0 {
				p = call.Args[0].Value
			}
			return &CallExpr{
				Fun:  ParseFuncExpr("nn.MustNewDropout3d"),
				Args: []CallArg{{Value: p}},
			}
		},
	}
}

// NNLayerNormRule transforms LayerNorm(dimensions: d) to nn.NewLayerNorm(d, eps, affine)
func NNLayerNormRule() Rule {
	return Rule{
		Name: "nn.LayerNorm constructor",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			return name == "LayerNorm" && len(call.Args) >= 1
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			dimensions := call.Args[0].Value
			var eps Expr = &BasicLit{Kind: "FLOAT", Value: "1e-5"}
			var affine Expr = &Identifier{Name: "true"}

			for _, arg := range call.Args[1:] {
				switch arg.Label {
				case "eps":
					eps = arg.Value
				case "affine":
					if id, ok := arg.Value.(*Identifier); ok && id.Name == "false" {
						affine = &Identifier{Name: "false"}
					}
				}
			}

			return &CallExpr{
				Fun: ParseFuncExpr("nn.MustNewLayerNorm"),
				Args: []CallArg{
					{Value: dimensions},
					{Value: eps},
					{Value: affine},
				},
			}
		},
	}
}

// NNRMSNormRule transforms RMSNorm(dimensions: d) to nn.NewRMSNorm(d, eps)
func NNRMSNormRule() Rule {
	return Rule{
		Name: "nn.RMSNorm constructor",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			return name == "RMSNorm" && len(call.Args) >= 1
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			dimensions := call.Args[0].Value
			var eps Expr = &BasicLit{Kind: "FLOAT", Value: "1e-5"}

			for _, arg := range call.Args[1:] {
				if arg.Label == "eps" {
					eps = arg.Value
				}
			}

			return &CallExpr{
				Fun: ParseFuncExpr("nn.MustNewRMSNorm"),
				Args: []CallArg{
					{Value: dimensions},
					{Value: eps},
				},
			}
		},
	}
}

// NNBatchNormRule transforms BatchNorm(featureCount: n) to nn.NewBatchNorm(...)
func NNBatchNormRule() Rule {
	return Rule{
		Name: "nn.BatchNorm constructor",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			return name == "BatchNorm" && len(call.Args) >= 1
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			featureCount := call.Args[0].Value
			var eps Expr = &BasicLit{Kind: "FLOAT", Value: "1e-5"}
			var momentum Expr = &BasicLit{Kind: "FLOAT", Value: "0.1"}
			var affine Expr = &Identifier{Name: "true"}
			var trackRunningStats Expr = &Identifier{Name: "true"}

			for _, arg := range call.Args[1:] {
				switch arg.Label {
				case "eps":
					eps = arg.Value
				case "momentum":
					momentum = arg.Value
				case "affine":
					if id, ok := arg.Value.(*Identifier); ok && id.Name == "false" {
						affine = &Identifier{Name: "false"}
					}
				case "trackRunningStats":
					if id, ok := arg.Value.(*Identifier); ok && id.Name == "false" {
						trackRunningStats = &Identifier{Name: "false"}
					}
				}
			}

			return &CallExpr{
				Fun: ParseFuncExpr("nn.MustNewBatchNorm"),
				Args: []CallArg{
					{Value: featureCount},
					{Value: eps},
					{Value: momentum},
					{Value: affine},
					{Value: trackRunningStats},
				},
			}
		},
	}
}

// NNGroupNormRule transforms GroupNorm(groupCount: g, dimensions: d) to nn.NewGroupNorm(g, d, eps, affine, pytorch)
func NNGroupNormRule() Rule {
	return Rule{
		Name: "nn.GroupNorm constructor",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			return name == "GroupNorm" && len(call.Args) >= 2
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			groupCount := call.Args[0].Value
			dimensions := call.Args[1].Value
			var eps Expr = &BasicLit{Kind: "FLOAT", Value: "1e-5"}
			var affine Expr = &Identifier{Name: "true"}
			var pytorch Expr = &Identifier{Name: "false"}

			for _, arg := range call.Args[2:] {
				switch arg.Label {
				case "eps":
					eps = arg.Value
				case "affine":
					if id, ok := arg.Value.(*Identifier); ok && id.Name == "false" {
						affine = &Identifier{Name: "false"}
					}
				case "pytorchCompatible":
					if id, ok := arg.Value.(*Identifier); ok && id.Name == "true" {
						pytorch = &Identifier{Name: "true"}
					}
				}
			}

			return &CallExpr{
				Fun: ParseFuncExpr("nn.MustNewGroupNorm"),
				Args: []CallArg{
					{Value: groupCount},
					{Value: dimensions},
					{Value: eps},
					{Value: affine},
					{Value: pytorch},
				},
			}
		},
	}
}

// NNInstanceNormRule transforms InstanceNorm(dimensions: d) to nn.NewInstanceNorm(d, eps, affine)
func NNInstanceNormRule() Rule {
	return Rule{
		Name: "nn.InstanceNorm constructor",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			return name == "InstanceNorm" && len(call.Args) >= 1
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			dimensions := call.Args[0].Value
			var eps Expr = &BasicLit{Kind: "FLOAT", Value: "1e-5"}
			var affine Expr = &Identifier{Name: "false"}

			for _, arg := range call.Args[1:] {
				switch arg.Label {
				case "eps":
					eps = arg.Value
				case "affine":
					if id, ok := arg.Value.(*Identifier); ok && id.Name == "true" {
						affine = &Identifier{Name: "true"}
					}
				}
			}

			return &CallExpr{
				Fun: ParseFuncExpr("nn.NewInstanceNorm"),
				Args: []CallArg{
					{Value: dimensions},
					{Value: eps},
					{Value: affine},
				},
			}
		},
	}
}

// NNRoPERule transforms RoPE(dimensions: d) to nn.NewRoPE(d, traditional, base, scale)
func NNRoPERule() Rule {
	return Rule{
		Name: "nn.RoPE constructor",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			return name == "RoPE" && len(call.Args) >= 1
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			dimensions := call.Args[0].Value
			var traditional Expr = &Identifier{Name: "false"}
			var base Expr = &BasicLit{Kind: "FLOAT", Value: "10000.0"}
			var scale Expr = &BasicLit{Kind: "FLOAT", Value: "1.0"}

			for _, arg := range call.Args[1:] {
				switch arg.Label {
				case "traditional":
					if id, ok := arg.Value.(*Identifier); ok && id.Name == "true" {
						traditional = &Identifier{Name: "true"}
					}
				case "base":
					base = arg.Value
				case "scale":
					scale = arg.Value
				}
			}

			return &CallExpr{
				Fun: ParseFuncExpr("nn.NewRoPE"),
				Args: []CallArg{
					{Value: dimensions},
					{Value: traditional},
					{Value: base},
					{Value: scale},
				},
			}
		},
	}
}

// NNSinusoidalPositionalEncodingRule transforms SinusoidalPositionalEncoding(dimensions: d)
func NNSinusoidalPositionalEncodingRule() Rule {
	return Rule{
		Name: "nn.SinusoidalPositionalEncoding constructor",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			return name == "SinusoidalPositionalEncoding" && len(call.Args) >= 1
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			dimensions := call.Args[0].Value
			var minFreq Expr = &BasicLit{Kind: "FLOAT", Value: "0.0001"}
			var maxFreq Expr = &BasicLit{Kind: "FLOAT", Value: "1.0"}
			var fullTurns Expr = &Identifier{Name: "false"}

			var scale Expr = &Identifier{Name: "nil"}

			for _, arg := range call.Args[1:] {
				switch arg.Label {
				case "minFreq", "minimumFrequency":
					minFreq = arg.Value
				case "maxFreq", "maximumFrequency":
					maxFreq = arg.Value
				case "fullTurns":
					if id, ok := arg.Value.(*Identifier); ok && id.Name == "true" {
						fullTurns = &Identifier{Name: "true"}
					}
				case "scale":
					scale = arg.Value
				}
			}

			return &CallExpr{
				Fun: ParseFuncExpr("nn.NewSinusoidalPositionalEncoding"),
				Args: []CallArg{
					{Value: dimensions},
					{Value: minFreq},
					{Value: maxFreq},
					{Value: scale},
					{Value: &Identifier{Name: "false"}},
					{Value: fullTurns},
				},
			}
		},
	}
}

// DescribeExtraRule transforms m.describeExtra(indent) to m.DescribeExtra(indent)
// Swift: quantized.describeExtra(0) -> Go: quantized.DescribeExtra(0)
// QuantizedLinear, QuantizedEmbedding, Bilinear implement DescribeExtraer interface
func DescribeExtraRule() Rule {
	return Rule{
		Name: "describeExtra to DescribeExtra",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok {
				return false
			}
			return sel.Sel.Name == "describeExtra"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)

			// Transform m.describeExtra(indent) -> m.DescribeExtra(indent)
			return &CallExpr{
				Fun: &SelectorExpr{
					X:   sel.X,
					Sel: &Identifier{Name: "DescribeExtra"},
				},
				Args: call.Args,
			}
		},
	}
}

// ToQuantizedDefaultModeRule adds the default mlx.QuantizationModeAffine when ToQuantized has only 2 args.
// Swift: m.toQuantized(groupSize: 64, bits: 4) -> Go: m.ToQuantized(64, 4, mlx.QuantizationModeAffine)
func ToQuantizedDefaultModeRule() Rule {
	return Rule{
		Name: "ToQuantized default mode",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok {
				return false
			}
			// Match m.toQuantized(x, y) or m.ToQuantized(x, y) with exactly 2 args
			name := sel.Sel.Name
			return (name == "toQuantized" || name == "ToQuantized") && len(call.Args) == 2
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)
			// Add default mode: mlx.QuantizationModeAffine
			// Also ensure the method name is capitalized
			return &CallExpr{
				Fun: &SelectorExpr{
					X:   sel.X,
					Sel: &Identifier{Name: "ToQuantized"},
				},
				Args: []CallArg{
					call.Args[0],
					call.Args[1],
					{Value: &SelectorExpr{
						X:   &Identifier{Name: "mlx"},
						Sel: &Identifier{Name: "QuantizationModeAffine"},
					}},
				},
			}
		},
	}
}

// NNMaxPool1dRule transforms MaxPool1d(kernelSize: k, stride: s) to nn.NewMaxPool1d(k, s)
func NNMaxPool1dRule() Rule {
	return Rule{
		Name: "nn.MaxPool1d constructor",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			return name == "MaxPool1d" && len(call.Args) >= 2
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)

			var kernelSize Expr
			var stride Expr

			for _, arg := range call.Args {
				switch arg.Label {
				case "kernelSize":
					kernelSize = arg.Value
				case "stride":
					stride = arg.Value
				case "":
					// Positional args
					if kernelSize == nil {
						kernelSize = arg.Value
					} else if stride == nil {
						stride = arg.Value
					}
				}
			}

			return &CallExpr{
				Fun: ParseFuncExpr("nn.NewMaxPool1d"),
				Args: []CallArg{
					{Value: kernelSize},
					{Value: stride},
				},
			}
		},
	}
}

// NNMaxPool2dRule transforms MaxPool2d(kernelSize: k, stride: s) to nn.NewMaxPool2d([2]int{k, k}, [2]int{s, s})
func NNMaxPool2dRule() Rule {
	return Rule{
		Name: "nn.MaxPool2d constructor",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			return name == "MaxPool2d" && len(call.Args) >= 2
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)

			var kernelSize Expr
			var stride Expr

			for _, arg := range call.Args {
				switch arg.Label {
				case "kernelSize":
					kernelSize = arg.Value
				case "stride":
					stride = arg.Value
				case "":
					// Positional args
					if kernelSize == nil {
						kernelSize = arg.Value
					} else if stride == nil {
						stride = arg.Value
					}
				}
			}

			// For MaxPool2d, we need to convert scalar to [2]int{k, k}
			// The Swift API takes a scalar that applies to both dimensions
			kernelSizeArray := &FixedArrayLit{
				Size:     2,
				Type:     "int",
				Elements: []Expr{kernelSize, kernelSize},
			}
			strideArray := &FixedArrayLit{
				Size:     2,
				Type:     "int",
				Elements: []Expr{stride, stride},
			}

			return &CallExpr{
				Fun: ParseFuncExpr("nn.NewMaxPool2d"),
				Args: []CallArg{
					{Value: kernelSizeArray},
					{Value: strideArray},
				},
			}
		},
	}
}

// NNAvgPool1dRule transforms AvgPool1d(kernelSize: k, stride: s) to nn.NewAvgPool1d(k, s)
func NNAvgPool1dRule() Rule {
	return Rule{
		Name: "nn.AvgPool1d constructor",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			return name == "AvgPool1d" && len(call.Args) >= 2
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)

			var kernelSize Expr
			var stride Expr

			for _, arg := range call.Args {
				switch arg.Label {
				case "kernelSize":
					kernelSize = arg.Value
				case "stride":
					stride = arg.Value
				case "":
					// Positional args
					if kernelSize == nil {
						kernelSize = arg.Value
					} else if stride == nil {
						stride = arg.Value
					}
				}
			}

			return &CallExpr{
				Fun: ParseFuncExpr("nn.NewAvgPool1d"),
				Args: []CallArg{
					{Value: kernelSize},
					{Value: stride},
				},
			}
		},
	}
}

// NNAvgPool2dRule transforms AvgPool2d(kernelSize: k, stride: s) to nn.NewAvgPool2d([2]int{k, k}, [2]int{s, s})
func NNAvgPool2dRule() Rule {
	return Rule{
		Name: "nn.AvgPool2d constructor",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			return name == "AvgPool2d" && len(call.Args) >= 2
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)

			var kernelSize Expr
			var stride Expr

			for _, arg := range call.Args {
				switch arg.Label {
				case "kernelSize":
					kernelSize = arg.Value
				case "stride":
					stride = arg.Value
				case "":
					// Positional args
					if kernelSize == nil {
						kernelSize = arg.Value
					} else if stride == nil {
						stride = arg.Value
					}
				}
			}

			// For AvgPool2d, we need to convert scalar to [2]int{k, k}
			// The Swift API takes a scalar that applies to both dimensions
			kernelSizeArray := &FixedArrayLit{
				Size:     2,
				Type:     "int",
				Elements: []Expr{kernelSize, kernelSize},
			}
			strideArray := &FixedArrayLit{
				Size:     2,
				Type:     "int",
				Elements: []Expr{stride, stride},
			}

			return &CallExpr{
				Fun: ParseFuncExpr("nn.NewAvgPool2d"),
				Args: []CallArg{
					{Value: kernelSizeArray},
					{Value: strideArray},
				},
			}
		},
	}
}

// NNUpsampleRule transforms Upsample(scaleFactor: x, mode: m) to nn.NewUpsample(x, m)
func NNUpsampleRule() Rule {
	return Rule{
		Name: "nn.Upsample constructor",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			return name == "Upsample" && len(call.Args) >= 2
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			var scaleFactor, mode Expr

			for _, arg := range call.Args {
				switch arg.Label {
				case "scaleFactor", "":
					if scaleFactor == nil {
						scaleFactor = arg.Value
					} else if mode == nil {
						mode = arg.Value
					}
				case "mode":
					mode = arg.Value
				}
			}

			return &CallExpr{
				Fun: ParseFuncExpr("nn.NewUpsample"),
				Args: []CallArg{
					{Value: scaleFactor},
					{Value: mode},
				},
			}
		},
	}
}

// NNCrossEntropyRule translates Swift crossEntropy(logits:targets:weights:axis:labelSmoothing:reduction:)
// to Go nn.CrossEntropy(logits, targets, weights, axis, labelSmoothing, reduction)
func NNCrossEntropyRule() Rule {
	reductionMap := map[string]string{
		"none": "nn.ReductionNone",
		"mean": "nn.ReductionMean",
		"sum":  "nn.ReductionSum",
	}

	return Rule{
		Name: "nn.CrossEntropy function",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			return getFuncNameFromCall(call) == "crossEntropy"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)

			// Extract arguments by label
			var logits, targets, weights Expr
			var axis Expr = &UnaryExpr{Op: "-", X: &BasicLit{Kind: "INT", Value: "1"}} // default -1
			var labelSmoothing Expr = &BasicLit{Kind: "FLOAT", Value: "0"}             // default 0
			var reduction Expr = &Identifier{Name: "nn.ReductionNone"}                 // default

			for _, arg := range call.Args {
				switch arg.Label {
				case "logits":
					logits = arg.Value
				case "targets":
					targets = arg.Value
				case "weights":
					weights = arg.Value
				case "axis":
					axis = arg.Value
				case "labelSmoothing":
					labelSmoothing = arg.Value
				case "reduction":
					// Handle .none, .mean, .sum implicit member expressions
					if sel, ok := arg.Value.(*SelectorExpr); ok {
						if sel.Sel != nil {
							if goReduction, exists := reductionMap[sel.Sel.Name]; exists {
								reduction = &Identifier{Name: goReduction}
							}
						}
					}
				case "":
					// Positional args: first is logits, second is targets
					if logits == nil {
						logits = arg.Value
					} else if targets == nil {
						targets = arg.Value
					}
				}
			}

			if weights == nil {
				weights = &Identifier{Name: "nil"}
			}

			// Wrap in mustNN() for error handling
			return &CallExpr{
				Fun: &Identifier{Name: "mustNN"},
				Args: []CallArg{
					{Value: &CallExpr{
						Fun: ParseFuncExpr("nn.CrossEntropy"),
						Args: []CallArg{
							{Value: logits},
							{Value: targets},
							{Value: weights},
							{Value: axis},
							{Value: labelSmoothing},
							{Value: reduction},
						},
					}},
				},
			}
		},
	}
}

// NNLayerVariableCallRule transforms calls to nn layer variables to Forward calls.
// Swift: let up = Upsample(...); up(input) -> Go: up := nn.NewUpsample(...); up.Forward(input)
// This requires type tracking - the variable must be of TypeNNLayer.
func NNLayerVariableCallRule() Rule {
	return Rule{
		Name: "nn layer variable call to Forward",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			// Check if Fun is a simple identifier (variable name)
			id, ok := call.Fun.(*Identifier)
			if !ok {
				return false
			}
			// Check if the variable is of TypeNNLayer
			tc := GetCurrentTypeContext()
			if tc == nil {
				return false
			}
			return tc.GetVar(id.Name) == TypeNNLayer
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			id := call.Fun.(*Identifier)
			// Transform layerVar(args) to layerVar.Forward(args)
			return &CallExpr{
				Fun: &SelectorExpr{
					X:   id,
					Sel: &Identifier{Name: "Forward"},
				},
				Args: call.Args,
			}
		},
	}
}

// NNLayerCallableRule transforms Swift nn layer callable pattern to Go Forward call.
// Swift: Embedding(10, 8)(a) -> Go: nn.MustNewEmbedding(10, 8, nil).Forward(a)
// Swift: Linear(16, 5)(a) -> Go: nn.MustNewLinear(16, 5, true, nil).Forward(a)
func NNLayerCallableRule() Rule {
	// Map Swift layer names to Go constructor info
	type layerInfo struct {
		constructor   string
		forwardMethod string
	}
	layers := map[string]layerInfo{
		"Embedding":                    {"nn.MustNewEmbedding", "Forward"},
		"Linear":                       {"nn.MustNewLinear", "Forward"},
		"Conv1d":                       {"nn.MustNewConv1dFull", "Forward"},
		"Conv2d":                       {"nn.MustNewConv2dFull", "Forward"},
		"Conv3d":                       {"nn.NewConv3d", "Forward"},
		"Dropout":                      {"nn.MustNewDropout", "Forward"},
		"Dropout2d":                    {"nn.MustNewDropout2d", "Forward"},
		"Dropout3d":                    {"nn.MustNewDropout3d", "Forward"},
		"LayerNorm":                    {"nn.MustNewLayerNorm", "Forward"},
		"RMSNorm":                      {"nn.MustNewRMSNorm", "Forward"},
		"GroupNorm":                    {"nn.MustNewGroupNorm", "Forward"},
		"BatchNorm":                    {"nn.MustNewBatchNorm", "Forward"},
		"InstanceNorm":                 {"nn.NewInstanceNorm", "Forward"},
		"RoPE":                         {"nn.NewRoPE", "Forward"},
		"SinusoidalPositionalEncoding": {"nn.NewSinusoidalPositionalEncoding", "Forward"},
		"PReLU":                        {"nn.MustNewPReLU", "Forward"},
	}

	return Rule{
		Name: "nn layer callable pattern",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			// Check if Fun is also a CallExpr (the constructor call)
			innerCall, ok := call.Fun.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(innerCall)
			name = strings.TrimPrefix(name, "nn.")
			_, exists := layers[name]
			return exists
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			innerCall := call.Fun.(*CallExpr)
			name := getFuncNameFromCall(innerCall)
			name = strings.TrimPrefix(name, "nn.")
			info := layers[name]

			constructorArgs := buildNNConstructorArgs(name, innerCall.Args)

			// Handle RoPE Forward(x, offset)
			forwardArgs := call.Args
			if name == "RoPE" && len(forwardArgs) == 1 {
				forwardArgs = append(forwardArgs, CallArg{Value: &BasicLit{Kind: "INT", Value: "0"}})
			}

			return &CallExpr{
				Fun: &SelectorExpr{
					X: &CallExpr{
						Fun:  ParseFuncExpr(info.constructor),
						Args: constructorArgs,
					},
					Sel: &Identifier{Name: info.forwardMethod},
				},
				Args: forwardArgs,
			}
		},
	}
}

// buildNNConstructorArgs builds Go constructor args from Swift args
func buildNNConstructorArgs(layerName string, args []CallArg) []CallArg {
	switch layerName {
	case "Embedding":
		var embeddingCount, dimensions Expr
		for _, arg := range args {
			switch arg.Label {
			case "embeddingCount", "":
				if embeddingCount == nil {
					embeddingCount = arg.Value
				} else if dimensions == nil {
					dimensions = arg.Value
				}
			case "dimensions":
				dimensions = arg.Value
			}
		}
		return []CallArg{
			{Value: embeddingCount},
			{Value: dimensions},
			{Value: &Identifier{Name: "nil"}},
		}

	case "Linear":
		var inputDims, outputDims Expr
		for i, arg := range args {
			if arg.Label == "" {
				if i == 0 {
					inputDims = arg.Value
				} else if i == 1 {
					outputDims = arg.Value
				}
			}
		}
		return []CallArg{
			{Value: inputDims},
			{Value: outputDims},
			{Value: &Identifier{Name: "true"}},
			{Value: &Identifier{Name: "nil"}},
		}

	case "Conv1d":
		var inputChannels, outputChannels, kernelSize Expr
		for _, arg := range args {
			switch arg.Label {
			case "inputChannels":
				inputChannels = arg.Value
			case "outputChannels":
				outputChannels = arg.Value
			case "kernelSize":
				kernelSize = arg.Value
			}
		}
		return []CallArg{
			{Value: inputChannels},
			{Value: outputChannels},
			{Value: kernelSize},
			{Value: &BasicLit{Kind: "INT", Value: "1"}},
			{Value: &BasicLit{Kind: "INT", Value: "0"}},
			{Value: &BasicLit{Kind: "INT", Value: "1"}},
			{Value: &BasicLit{Kind: "INT", Value: "1"}},
			{Value: &Identifier{Name: "true"}},
		}

	case "Conv2d":
		var inputChannels, outputChannels, kernelSize Expr
		for _, arg := range args {
			switch arg.Label {
			case "inputChannels":
				inputChannels = arg.Value
			case "outputChannels":
				outputChannels = arg.Value
			case "kernelSize":
				kernelSize = arg.Value
			}
		}
		return []CallArg{
			{Value: inputChannels},
			{Value: outputChannels},
			{Value: toIntArray2(kernelSize)},
			{Value: toIntArray2(&BasicLit{Kind: "INT", Value: "1"})}, // stride
			{Value: toIntArray2(&BasicLit{Kind: "INT", Value: "0"})}, // padding
			{Value: toIntArray2(&BasicLit{Kind: "INT", Value: "1"})}, // dilation
			{Value: &BasicLit{Kind: "INT", Value: "1"}},              // groups
			{Value: &Identifier{Name: "true"}},                       // bias
		}

	case "Dropout":
		p := &BasicLit{Kind: "FLOAT", Value: "0.5"}
		for _, arg := range args {
			if arg.Label == "p" || arg.Label == "" {
				if lit, ok := arg.Value.(*BasicLit); ok {
					p = lit
				}
				break
			}
		}
		return []CallArg{{Value: p}}

	case "Dropout2d", "Dropout3d":
		p := &BasicLit{Kind: "FLOAT", Value: "0.5"}
		for _, arg := range args {
			if arg.Label == "p" || arg.Label == "" {
				if lit, ok := arg.Value.(*BasicLit); ok {
					p = lit
				}
				break
			}
		}
		return []CallArg{{Value: p}}

	case "LayerNorm":
		var dimensions Expr
		for _, arg := range args {
			if arg.Label == "dimensions" || arg.Label == "" {
				dimensions = arg.Value
				break
			}
		}
		return []CallArg{
			{Value: dimensions},
			{Value: &BasicLit{Kind: "FLOAT", Value: "1e-5"}},
			{Value: &Identifier{Name: "true"}},
		}

	case "RMSNorm":
		var dimensions Expr
		for _, arg := range args {
			if arg.Label == "dimensions" || arg.Label == "" {
				dimensions = arg.Value
				break
			}
		}
		return []CallArg{
			{Value: dimensions},
			{Value: &BasicLit{Kind: "FLOAT", Value: "1e-5"}},
		}

	case "GroupNorm":
		var groupCount, dimensions Expr
		for _, arg := range args {
			switch arg.Label {
			case "groupCount":
				groupCount = arg.Value
			case "dimensions":
				dimensions = arg.Value
			}
		}
		return []CallArg{
			{Value: groupCount},
			{Value: dimensions},
			{Value: &BasicLit{Kind: "FLOAT", Value: "1e-5"}},
			{Value: &Identifier{Name: "true"}},
			{Value: &Identifier{Name: "false"}},
		}

	case "BatchNorm":
		var featureCount Expr
		for _, arg := range args {
			if arg.Label == "featureCount" || arg.Label == "" {
				featureCount = arg.Value
				break
			}
		}
		return []CallArg{
			{Value: featureCount},
			{Value: &BasicLit{Kind: "FLOAT", Value: "1e-5"}},
			{Value: &BasicLit{Kind: "FLOAT", Value: "0.1"}},
			{Value: &Identifier{Name: "true"}},
			{Value: &Identifier{Name: "true"}},
		}

	case "InstanceNorm":
		var dimensions Expr
		for _, arg := range args {
			if arg.Label == "dimensions" || arg.Label == "" {
				dimensions = arg.Value
				break
			}
		}
		return []CallArg{
			{Value: dimensions},
			{Value: &BasicLit{Kind: "FLOAT", Value: "1e-5"}},
			{Value: &Identifier{Name: "false"}},
		}

	case "RoPE":
		var dimensions Expr
		for _, arg := range args {
			if arg.Label == "dimensions" || arg.Label == "" {
				dimensions = arg.Value
				break
			}
		}
		return []CallArg{
			{Value: dimensions},
			{Value: &Identifier{Name: "false"}},
			{Value: &BasicLit{Kind: "FLOAT", Value: "10000.0"}},
			{Value: &BasicLit{Kind: "FLOAT", Value: "1.0"}},
		}

	case "SinusoidalPositionalEncoding":
		var dimensions Expr
		var minFreq Expr = &BasicLit{Kind: "FLOAT", Value: "0.0001"}
		var maxFreq Expr = &BasicLit{Kind: "FLOAT", Value: "1.0"}
		var scale Expr = &Identifier{Name: "nil"} // *float32 defaults to nil
		var fullTurns Expr = &Identifier{Name: "false"}
		for _, arg := range args {
			switch arg.Label {
			case "dimensions", "":
				if dimensions == nil {
					dimensions = arg.Value
				}
			case "minFreq", "minFrequency":
				minFreq = arg.Value
			case "maxFreq", "maxFrequency":
				maxFreq = arg.Value
			case "scale":
				scale = arg.Value
			case "fullTurns":
				fullTurns = arg.Value
			}
		}
		return []CallArg{
			{Value: dimensions},
			{Value: minFreq},
			{Value: maxFreq},
			{Value: scale},
			{Value: &Identifier{Name: "false"}}, // cosineFirst
			{Value: fullTurns},
		}

	case "PReLU":
		return []CallArg{
			{Value: &BasicLit{Kind: "INT", Value: "1"}},
			{Value: &BasicLit{Kind: "FLOAT", Value: "0.25"}},
		}

	default:
		return args
	}
}

// ModuleChildrenLiteralRule transforms ModuleChildren(values: [...]) to nn.ModuleChildren{...}
// Swift: ModuleChildren(values: ["b": .value(b)]) -> Go: nn.ModuleChildren{"b": b}
func ModuleChildrenLiteralRule() Rule {
	return Rule{
		Name: "ModuleChildren constructor to map literal",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			return name == "ModuleChildren"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)

			// Extract the map from the argument
			if len(call.Args) == 0 {
				// Empty: ModuleChildren() -> nn.ModuleChildren{}
				return &DictLit{Keys: nil, Values: nil}
			}

			arg := call.Args[0].Value

			// If the argument is a DictLit, transform its values
			if dict, ok := arg.(*DictLit); ok {
				newValues := make([]Expr, len(dict.Values))
				for i, v := range dict.Values {
					newValues[i] = unwrapNestedValue(v)
				}
				// Return a DictLit that will be rendered with the correct type
				return &DictLit{
					Keys:   dict.Keys,
					Values: newValues,
				}
			}

			// If the argument is a CompositeLit (Go map literal), transform it
			if lit, ok := arg.(*CompositeLit); ok {
				// Pass through - the generator will handle it
				return lit
			}

			// Fallback: return empty map
			return &DictLit{Keys: nil, Values: nil}
		},
	}
}

// unwrapNestedValue extracts the value from mlx.NewParameterValue(x) or mlx.Value(x)
func unwrapNestedValue(e Expr) Expr {
	// Check for mlx.NewParameterValue(x) or mlx.Value(x) calls
	if call, ok := e.(*CallExpr); ok && len(call.Args) == 1 {
		if id, ok := call.Fun.(*Identifier); ok {
			if id.Name == "NewParameterValue" {
				return call.Args[0].Value
			}
		}
		if sel, ok := call.Fun.(*SelectorExpr); ok {
			if pkg, ok := sel.X.(*Identifier); ok && pkg.Name == "mlx" {
				if sel.Sel.Name == "NewParameterValue" || sel.Sel.Name == "Value" {
					return call.Args[0].Value
				}
			}
		}
	}
	// Check for nn.ItemNone -> nil
	if id, ok := e.(*Identifier); ok && id.Name == "nn.ItemNone" {
		return &Identifier{Name: "nil"}
	}
	if sel, ok := e.(*SelectorExpr); ok {
		if pkg, ok := sel.X.(*Identifier); ok && pkg.Name == "nn" && sel.Sel.Name == "ItemNone" {
			return &Identifier{Name: "nil"}
		}
	}
	return e
}

// UnwrapRemovalRule removes unnecessary .Unwrap() calls from type assertions.
// Go interfaces support direct type assertion, so .Unwrap() is not needed.
// Swift: child.unwrap() as? Linear -> Go: child.(*Linear) (not child.Unwrap().(*Linear))
func UnwrapRemovalRule() Rule {
	return Rule{
		Name: "Remove .Unwrap() from type assertions",
		Match: func(n Node) bool {
			// Match x.Unwrap().(*Type) pattern
			typeAssert, ok := n.(*TypeAssertExpr)
			if !ok {
				return false
			}
			// Check if X is a call to .Unwrap()
			call, ok := typeAssert.X.(*CallExpr)
			if !ok || len(call.Args) != 0 {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok {
				return false
			}
			return sel.Sel != nil && sel.Sel.Name == "Unwrap"
		},
		Apply: func(n Node) Node {
			typeAssert := n.(*TypeAssertExpr)
			call := typeAssert.X.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)

			// Transform x.Unwrap().(*Type) to x.(*Type)
			return &TypeAssertExpr{
				X:    sel.X, // Skip the .Unwrap() call
				Type: typeAssert.Type,
			}
		},
	}
}

// ModuleItemComparisonRule transforms v == nn.ItemDictionary to v.IsDict() etc.
// This handles comparisons for both ModuleItem (from nn.Items()) and *ParameterItem (from m.Parameters()).
// Swift: case ("d", .dictionary) -> Go: v.IsDict()
// Swift: case ("a", .array) -> Go: v.IsArray()
// Swift: case ("p", .value) -> Go: v.IsValue()
func ModuleItemComparisonRule() Rule {
	// Map nn.Item* and nn.ModuleValue* constants to helper method calls
	// Both nn.ModuleItem and *mlx.ParameterItem have these methods
	itemMap := map[string]string{
		// ItemKind constants (used by NestedItem)
		"nn.ItemDictionary": "IsDict",
		"nn.ItemArray":      "IsArray",
		"nn.ItemValue":      "IsValue",
		// ModuleValue constants (used by ModuleItem from Items())
		"nn.ModuleValueParameters": "IsParameters",
		"nn.ModuleValueModule":     "IsModule",
		"nn.ModuleValueOther":      "IsOther",
		"nn.ModuleValueNone":       "IsValue", // !IsValue for none check
	}

	return Rule{
		Name: "ModuleItem comparison to helper method",
		Match: func(n Node) bool {
			bin, ok := n.(*BinaryExpr)
			if !ok || bin.Op != "==" {
				return false
			}
			// Check if right side is nn.Item* or nn.ModuleValue*
			if id, ok := bin.Right.(*Identifier); ok {
				_, hasMapping := itemMap[id.Name]
				return hasMapping
			}
			if sel, ok := bin.Right.(*SelectorExpr); ok {
				if pkg, ok := sel.X.(*Identifier); ok && pkg.Name == "nn" {
					fullName := "nn." + sel.Sel.Name
					_, hasMapping := itemMap[fullName]
					return hasMapping
				}
			}
			return false
		},
		Apply: func(n Node) Node {
			bin := n.(*BinaryExpr)
			var methodName string

			// Get the method name from the right side
			if id, ok := bin.Right.(*Identifier); ok {
				methodName = itemMap[id.Name]
			} else if sel, ok := bin.Right.(*SelectorExpr); ok {
				if pkg, ok := sel.X.(*Identifier); ok && pkg.Name == "nn" {
					fullName := "nn." + sel.Sel.Name
					methodName = itemMap[fullName]
				}
			}

			// Transform v == nn.ItemDictionary to v.IsDict()
			return &CallExpr{
				Fun: &SelectorExpr{
					X:   bin.Left,
					Sel: &Identifier{Name: methodName},
				},
				Args: nil,
			}
		},
	}
}

// ModuleItemParameterRule transforms v == mlx.NewParameterValue(...) to v.Is*().
// This handles Swift's .value(.parameters), .value(.module), .value(.other) patterns.
// Swift: case ("p", .value(.parameters)) -> Go: v.IsParameters()
// Swift: case ("m", .value(.module)) -> Go: v.IsModule()
// Swift: case ("o", .value(.other)) -> Go: v.IsOther()
func ModuleItemParameterRule() Rule {
	return Rule{
		Name: "ModuleItem parameter value comparison",
		Match: func(n Node) bool {
			bin, ok := n.(*BinaryExpr)
			if !ok || bin.Op != "==" {
				return false
			}
			// Check if right side is mlx.NewParameterValue(...)
			call, ok := bin.Right.(*CallExpr)
			if !ok {
				return false
			}
			// Match mlx.NewParameterValue or just NewParameterValue
			if id, ok := call.Fun.(*Identifier); ok {
				return id.Name == "NewParameterValue"
			}
			if sel, ok := call.Fun.(*SelectorExpr); ok {
				if pkg, ok := sel.X.(*Identifier); ok && pkg.Name == "mlx" {
					return sel.Sel.Name == "NewParameterValue"
				}
			}
			return false
		},
		Apply: func(n Node) Node {
			bin := n.(*BinaryExpr)
			call := bin.Right.(*CallExpr)

			// Determine the method based on the argument
			methodName := "IsParameters" // default
			if len(call.Args) > 0 {
				arg := call.Args[0].Value
				// Check for .Parameters(), .Module, .Other patterns
				if callArg, ok := arg.(*CallExpr); ok {
					if sel, ok := callArg.Fun.(*SelectorExpr); ok {
						switch sel.Sel.Name {
						case "Parameters":
							methodName = "IsParameters"
						case "Module":
							methodName = "IsModule"
						case "Other":
							methodName = "IsOther"
						}
					}
				} else if sel, ok := arg.(*SelectorExpr); ok {
					switch sel.Sel.Name {
					case "Parameters":
						methodName = "IsParameters"
					case "Module":
						methodName = "IsModule"
					case "Other":
						methodName = "IsOther"
					}
				}
			}

			// Transform v == mlx.NewParameterValue(...) to v.IsParameters() etc
			return &CallExpr{
				Fun: &SelectorExpr{
					X:   bin.Left,
					Sel: &Identifier{Name: methodName},
				},
				Args: nil,
			}
		},
	}
}

// ImplicitMemberInitRule transforms .init(x) calls to just x.
// This handles Swift's implicit member expressions used for type conversion,
// e.g., .init(stride) where .init is shorthand for IntOrPair.init(stride).
// In Go, we don't need this wrapper - the value can be used directly.
func ImplicitMemberInitRule() Rule {
	return Rule{
		Name: "Implicit Member Init Unwrap",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok || len(call.Args) != 1 {
				return false
			}
			// Check if Fun is a SelectorExpr with X=nil (implicit member) and Sel="init"
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok || sel.X != nil || sel.Sel == nil {
				return false
			}
			return sel.Sel.Name == "init" || sel.Sel.Name == "Init"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			// Return just the argument, unwrapping .init(x) to x
			return call.Args[0].Value
		},
	}
}

// Shape3Rule transforms x.Shape3 (or x.shape3) to nn.Shape3(x)
// Swift: let (a, b, c) = w.shape3
func Shape3Rule() Rule {
	return Rule{
		Name: "Shape3 Property",
		Match: func(n Node) bool {
			sel, ok := n.(*SelectorExpr)
			if !ok {
				return false
			}
			if sel.Sel.Name != "Shape3" && sel.Sel.Name != "shape3" {
				return false
			}
			// Avoid infinite recursion: don't match nn.Shape3
			if id, ok := sel.X.(*Identifier); ok && id.Name == "nn" {
				return false
			}
			return true
		},
		Apply: func(n Node) Node {
			sel := n.(*SelectorExpr)
			// Transform to nn.Shape3(x)
			return &CallExpr{
				Fun: ParseFuncExpr("nn.Shape3"),
				Args: []CallArg{
					{Value: sel.X},
				},
			}
		},
	}
}
