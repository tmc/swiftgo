package ast

// OptimizerConstructorRule transforms Swift optimizer constructors to Go
// with proper argument handling for each optimizer type.
//
// Swift signatures:
//
//	SGD(learningRate: Float, momentum: Float = 0, weightDecay: Float = 0, dampening: Float = 0, nesterov: Bool = false)
//	Adam(learningRate: Float, betas: (Float, Float) = (0.9, 0.999), eps: Float = 1e-8)
//	AdamW(learningRate: Float, betas: (Float, Float) = (0.9, 0.999), eps: Float = 1e-8, weightDecay: Float = 0.01)
//
// Go signatures:
//
//	NewSGD(learningRate, momentum, weightDecay, dampening float32, nesterov bool)
//	NewAdam(learningRate float32, betas struct{First, Second float32}, eps float32)
//	NewAdamW(learningRate float32, betas struct{First, Second float32}, eps, weightDecay float32)
func OptimizerConstructorRule() Rule {
	optimizers := map[string]bool{
		"SGD": true, "Adam": true, "AdamW": true, "AdaGrad": true,
		"AdaDelta": true, "Adamax": true, "RMSprop": true, "Lion": true,
		"Adafactor": true,
	}

	return Rule{
		Name: "optimizer constructor",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			if id, ok := call.Fun.(*Identifier); ok {
				return optimizers[id.Name]
			}
			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			id := call.Fun.(*Identifier)
			optName := id.Name

			// Parse named arguments from Swift call
			argMap := make(map[string]Expr)
			for _, arg := range call.Args {
				if arg.Label != "" {
					argMap[arg.Label] = arg.Value
				}
			}

			// Extract learning rate (always first arg or learningRate: label)
			var lrArg Expr = &BasicLit{Kind: "FLOAT", Value: "0.01"}
			if lr, ok := argMap["learningRate"]; ok {
				lrArg = lr
			} else if len(call.Args) > 0 && call.Args[0].Label == "" {
				lrArg = call.Args[0].Value
			}

			// Build optimizer.NewXXX call
			newCall := &CallExpr{
				Fun: &SelectorExpr{
					X:   &Identifier{Name: "optimizer"},
					Sel: &Identifier{Name: "New" + optName},
				},
				Args: []CallArg{{Value: lrArg}},
			}

			// Helper to get float arg with default
			getFloat := func(name, defaultVal string) Expr {
				if v, ok := argMap[name]; ok {
					return v
				}
				return &BasicLit{Kind: "FLOAT", Value: defaultVal}
			}

			// Helper to get bool arg with default
			getBool := func(name string, defaultVal bool) Expr {
				if v, ok := argMap[name]; ok {
					return v
				}
				if defaultVal {
					return &Identifier{Name: "true"}
				}
				return &Identifier{Name: "false"}
			}

			// Add optimizer-specific arguments matching Go constructor signatures
			switch optName {
			case "SGD":
				// NewSGD(learningRate) - just learning rate
				// Other options (momentum, etc.) would be set via struct fields after creation
				// For now, we just support the basic constructor
			case "Adam":
				// NewAdam(lr, betas struct{First,Second float32}, eps float32)
				newCall.Args = append(newCall.Args,
					CallArg{Value: &Identifier{Name: "struct{ First, Second float32 }{0.9, 0.999}"}},
					CallArg{Value: getFloat("eps", "1e-8")},
				)
			case "AdamW":
				// NewAdamW(lr, betas struct{First,Second float32}, eps, weightDecay float32)
				newCall.Args = append(newCall.Args,
					CallArg{Value: &Identifier{Name: "struct{ First, Second float32 }{0.9, 0.999}"}},
					CallArg{Value: getFloat("eps", "1e-8")},
					CallArg{Value: getFloat("weightDecay", "0.01")},
				)
			case "Adamax":
				// NewAdamax(lr, betas struct{First,Second float32}, eps float32)
				newCall.Args = append(newCall.Args,
					CallArg{Value: &Identifier{Name: "struct{ First, Second float32 }{0.9, 0.999}"}},
					CallArg{Value: getFloat("eps", "1e-8")},
				)
			case "Lion":
				// NewLion(lr, betas struct{First,Second float32}, weightDecay float32)
				newCall.Args = append(newCall.Args,
					CallArg{Value: &Identifier{Name: "struct{ First, Second float32 }{0.9, 0.99}"}},
					CallArg{Value: getFloat("weightDecay", "0")},
				)
			case "AdaGrad":
				// NewAdaGrad(lr, eps float32)
				newCall.Args = append(newCall.Args,
					CallArg{Value: getFloat("eps", "1e-8")},
				)
			case "AdaDelta":
				// NewAdaDelta(lr, rho, eps float32)
				newCall.Args = append(newCall.Args,
					CallArg{Value: getFloat("rho", "0.9")},
					CallArg{Value: getFloat("eps", "1e-6")},
				)
			case "RMSprop":
				// NewRMSprop(lr, alpha, eps float32)
				newCall.Args = append(newCall.Args,
					CallArg{Value: getFloat("alpha", "0.99")},
					CallArg{Value: getFloat("eps", "1e-8")},
				)
			case "Adafactor":
				// NewAdafactor(lr, eps struct{First,Second}, clipThreshold, decayRate, beta1, weightDecay float32, scaleParameter, relativeStep, warmupInit bool)
				newCall.Args = append(newCall.Args,
					CallArg{Value: &Identifier{Name: "struct{ First, Second float32 }{1e-30, 1e-3}"}},
					CallArg{Value: getFloat("clipThreshold", "1.0")},
					CallArg{Value: getFloat("decayRate", "-0.8")},
					CallArg{Value: getFloat("beta1", "0")},
					CallArg{Value: getFloat("weightDecay", "0")},
					CallArg{Value: getBool("scaleParameter", true)},
					CallArg{Value: getBool("relativeStep", true)},
					CallArg{Value: getBool("warmupInit", false)},
				)
			}

			return newCall
		},
	}
}

// OptimizerApplyRule transforms Swift .apply(gradients:, modelParameters:) to Go optimizer.MustApply(opt, grads, params)
// Swift: optimizer.apply(gradients: grads, modelParameters: model) -> ModuleParameters
// Go: optimizer.MustApply(optimizer, grads, params) -> nn.ModuleParameters
// Note: Swift returns updated parameters, Go's MustApply does the same
func OptimizerApplyRule() Rule {
	return Rule{
		Name: "optimizer apply",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok {
				return false
			}
			return sel.Sel.Name == "apply"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)

			// Transform: optimizer.apply(grads, params)
			// To:        optimizer.MustApply(optimizer, grads, params)

			// Get the optimizer expression (what .apply was called on)
			optimizer := sel.X

			// Build new call: optimizer.MustApply(optimizer, grads, params)
			newArgs := make([]CallArg, 0, len(call.Args)+1)
			newArgs = append(newArgs, CallArg{Value: optimizer})
			newArgs = append(newArgs, call.Args...)

			return &CallExpr{
				Fun:  ParseFuncExpr("optimizer.MustApply"),
				Args: newArgs,
			}
		},
	}
}
