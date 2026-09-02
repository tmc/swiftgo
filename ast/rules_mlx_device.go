package ast

import "strings"

// DeviceConstructorRule transforms Device(.gpu, index: 3) to mlx.NewDevice(mlx.GPU, 3)
func DeviceConstructorRule() Rule {
	return Rule{
		Name: "Device constructor",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			return name == "Device"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)

			// Extract device type from first arg (e.g., .gpu, .cpu)
			// and index from second arg if present
			var deviceType string
			var indexExpr Expr

			for _, arg := range call.Args {
				if arg.Label == "" && deviceType == "" {
					// First unlabeled arg is the device type
					if id, ok := arg.Value.(*Identifier); ok {
						deviceType = mapDeviceType(id.Name)
					} else if sel, ok := arg.Value.(*SelectorExpr); ok && sel.X == nil {
						// Handle .gpu/.cpu shorthand enum syntax
						deviceType = mapDeviceType(sel.Sel.Name)
					}
				} else if arg.Label == "index" {
					indexExpr = arg.Value
				}
			}

			// Build mlx.NewDevice call
			args := []CallArg{{Value: &Identifier{Name: deviceType}}}
			if indexExpr != nil {
				args = append(args, CallArg{Value: indexExpr})
			}

			return &CallExpr{
				Fun:  ParseFuncExpr("mlx.NewDevice"),
				Args: args,
			}
		},
	}
}

// DeviceWithDefaultRule transforms Device.withDefaultDevice(.cpu) { } to mlx.WithDefaultDeviceType(mlx.CPU, func() { })
func DeviceWithDefaultRule() Rule {
	return Rule{
		Name: "Device.withDefaultDevice",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			return name == "Device.withDefaultDevice"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)

			// Get device type from first arg
			var deviceType string
			var closure Expr

			for i, arg := range call.Args {
				if i == 0 {
					// First arg is device type
					if id, ok := arg.Value.(*Identifier); ok {
						deviceType = mapDeviceType(id.Name)
					} else if sel, ok := arg.Value.(*SelectorExpr); ok && sel.X == nil {
						// Handle .gpu/.cpu shorthand enum syntax
						deviceType = mapDeviceType(sel.Sel.Name)
					}
				} else if arg.Label == "" {
					// Trailing closure
					closure = arg.Value
				}
			}

			args := []CallArg{
				{Value: &Identifier{Name: deviceType}},
			}
			if closure != nil {
				args = append(args, CallArg{Value: closure})
			}

			return &CallExpr{
				Fun:  ParseFuncExpr("mlx.WithDefaultDeviceType"),
				Args: args,
			}
		},
	}
}

// DeviceStaticPropertyRule transforms Device.gpu, Device.cpu to mlx.GPUDevice, mlx.CPUDevice
func DeviceStaticPropertyRule() Rule {
	return Rule{
		Name: "Device static properties",
		Match: func(n Node) bool {
			sel, ok := n.(*SelectorExpr)
			if !ok {
				return false
			}
			if id, ok := sel.X.(*Identifier); ok {
				if id.Name == "Device" {
					return sel.Sel.Name == "gpu" || sel.Sel.Name == "cpu"
				}
			}
			return false
		},
		Apply: func(n Node) Node {
			sel := n.(*SelectorExpr)

			var deviceName string
			switch sel.Sel.Name {
			case "gpu":
				deviceName = "mlx.GPUDevice"
			case "cpu":
				deviceName = "mlx.CPUDevice"
			}

			return ParseFuncExpr(deviceName)
		},
	}
}

// DeviceDefaultDeviceRule transforms Device.defaultDevice() to mlx.DefaultDevice()
func DeviceDefaultDeviceRule() Rule {
	return Rule{
		Name: "Device.defaultDevice()",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			return name == "Device.defaultDevice"
		},
		Apply: func(n Node) Node {
			return &CallExpr{
				Fun:  ParseFuncExpr("mlx.DefaultDevice"),
				Args: nil,
			}
		},
	}
}

// MLXDeviceNamespaceRule transforms MLX.Device.* patterns to mlx.*
// Swift: MLX.Device.defaultDevice() -> Go: mlx.DefaultDevice()
// Swift: MLX.Device.setDefault(device: x) -> Go: mlx.SetDefaultDevice(x)
func MLXDeviceNamespaceRule() Rule {
	return Rule{
		Name: "MLX.Device namespace",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			// Check for MLX.Device.func pattern
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok {
				return false
			}
			// sel.X should be MLX.Device (another SelectorExpr)
			innerSel, ok := sel.X.(*SelectorExpr)
			if !ok {
				return false
			}
			// innerSel should be MLX.Device or mlx.Device
			if id, ok := innerSel.X.(*Identifier); ok {
				return (id.Name == "MLX" || id.Name == "mlx") && innerSel.Sel.Name == "Device"
			}
			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)
			funcName := sel.Sel.Name

			// Map Swift MLX.Device methods to Go equivalents
			var goFuncName string
			switch funcName {
			case "defaultDevice":
				goFuncName = "DefaultDevice"
			case "setDefault":
				goFuncName = "SetDefaultDevice"
				// Special case: setDefault(device: .cpu) needs .cpu converted to CPUDevice
				// Convert device type enum (.cpu, .gpu) to Device constant (CPUDevice, GPUDevice)
				for i, arg := range call.Args {
					if arg.Label == "device" || (arg.Label == "" && i == 0) {
						if sel, ok := arg.Value.(*SelectorExpr); ok {
							// Check for implicit member expression (.cpu, .gpu) - X is nil
							if sel.X == nil {
								switch sel.Sel.Name {
								case "cpu":
									call.Args[i].Value = ParseFuncExpr("mlx.CPUDevice")
								case "gpu":
									call.Args[i].Value = ParseFuncExpr("mlx.GPUDevice")
								}
							} else if id, ok := sel.X.(*Identifier); ok && id.Name == "mlx" {
								// Check for qualified identifier (mlx.CPU, mlx.GPU)
								switch sel.Sel.Name {
								case "CPU":
									call.Args[i].Value = ParseFuncExpr("mlx.CPUDevice")
								case "GPU":
									call.Args[i].Value = ParseFuncExpr("mlx.GPUDevice")
								}
							}
						}
					}
				}
			default:
				// For unknown methods, capitalize first letter
				if len(funcName) > 0 {
					goFuncName = strings.ToUpper(funcName[:1]) + funcName[1:]
				} else {
					goFuncName = funcName
				}
			}

			return &CallExpr{
				Fun:  ParseFuncExpr("mlx." + goFuncName),
				Args: call.Args,
			}
		},
	}
}

// mapDeviceType maps Swift device enum values to Go constants
func mapDeviceType(swiftType string) string {
	// Handle both .gpu/.cpu (Swift enum) and gpu/cpu (identifier)
	t := strings.TrimPrefix(swiftType, ".")
	switch t {
	case "gpu":
		return "mlx.GPU"
	case "cpu":
		return "mlx.CPU"
	default:
		return "mlx." + strings.ToUpper(t)
	}
}

// StreamConstructorRule transforms Stream(device) to mlx.NewStream(device)
// Swift: Stream(.cpu) or Stream(.gpu) -> Go: mlx.NewStream(mlx.CPU) or mlx.NewStream(mlx.GPU)
func StreamConstructorRule() Rule {
	return Rule{
		Name: "Stream constructor",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			return name == "Stream"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)

			// Extract device type from first arg (e.g., .gpu, .cpu)
			var deviceType string

			for _, arg := range call.Args {
				if arg.Label == "" && deviceType == "" {
					// First unlabeled arg is the device type
					if id, ok := arg.Value.(*Identifier); ok {
						deviceType = mapDeviceType(id.Name)
					} else if sel, ok := arg.Value.(*SelectorExpr); ok && sel.X == nil {
						// Handle .gpu/.cpu shorthand enum syntax
						deviceType = mapDeviceType(sel.Sel.Name)
					}
				}
			}

			// Build mlx.NewStream call
			args := []CallArg{{Value: &Identifier{Name: deviceType}}}

			return &CallExpr{
				Fun:  ParseFuncExpr("mlx.NewStream"),
				Args: args,
			}
		},
	}
}

// WithDefaultDeviceVoidClosureRule removes spurious return statements from closures
// passed to WithDefaultDeviceType. Swift closures have implicit returns for single
// expressions, but WithDefaultDeviceType callbacks are void-returning.
//
// Transforms:
//
//	mlx.WithDefaultDeviceType(mlx.CPU, func() {
//	    return mlx.WithDefaultDeviceType(mlx.GPU, func() { ... })
//	})
//
// To:
//
//	mlx.WithDefaultDeviceType(mlx.CPU, func() {
//	    mlx.WithDefaultDeviceType(mlx.GPU, func() { ... })
//	})
func WithDefaultDeviceVoidClosureRule() Rule {
	return Rule{
		Name: "WithDefaultDeviceType void closure",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncNameFromCall(call)
			if name != "mlx.WithDefaultDeviceType" {
				return false
			}
			// Only match if there's actually a spurious return to strip
			if len(call.Args) > 1 {
				if closure, ok := call.Args[1].Value.(*ClosureExpr); ok && closure.Body != nil {
					if hasSpuriousReturn(closure.Body) {
						return true
					}
				}
				if funcLit, ok := call.Args[1].Value.(*FuncLit); ok && funcLit.Body != nil {
					if hasSpuriousReturn(funcLit.Body) {
						return true
					}
				}
			}
			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)

			// Create a copy to signal change
			newCall := &CallExpr{
				Fun:  call.Fun,
				Args: make([]CallArg, len(call.Args)),
			}
			copy(newCall.Args, call.Args)

			// Strip spurious returns from the closure
			if closure, ok := newCall.Args[1].Value.(*ClosureExpr); ok && closure.Body != nil {
				stripSpuriousReturns(closure.Body)
			}
			if funcLit, ok := newCall.Args[1].Value.(*FuncLit); ok && funcLit.Body != nil {
				stripSpuriousReturns(funcLit.Body)
			}

			return newCall
		},
	}
}

// hasSpuriousReturn checks if the block has a return statement that returns a void call
func hasSpuriousReturn(body *BlockStmt) bool {
	for _, stmt := range body.List {
		if ret, ok := stmt.(*ReturnStmt); ok {
			if len(ret.Results) == 1 {
				if call, ok := ret.Results[0].(*CallExpr); ok {
					name := getFuncNameFromCall(call)
					if isVoidReturningCall(name) {
						return true
					}
				}
			}
		}
	}
	return false
}

// stripSpuriousReturns removes return statements where the returned expression
// is a void-returning function call (like WithDefaultDeviceType).
func stripSpuriousReturns(body *BlockStmt) {
	for i, stmt := range body.List {
		if ret, ok := stmt.(*ReturnStmt); ok {
			// Check if this returns a void-returning call
			if len(ret.Results) == 1 {
				if call, ok := ret.Results[0].(*CallExpr); ok {
					name := getFuncNameFromCall(call)
					if isVoidReturningCall(name) {
						// Convert return to expression statement
						body.List[i] = &ExprStmt{X: call}
					}
				}
			}
		}
	}
}

// isVoidReturningCall returns true if the function is known to return void
func isVoidReturningCall(name string) bool {
	voidFuncs := map[string]bool{
		"mlx.WithDefaultDeviceType": true,
		"mlx.WithDefaultDevice":     true,
		"mlx.SetDefaultDevice":      true,
		"mlx.SetDefaultDeviceType":  true,
		"fmt.Printf":                true,
		"fmt.Println":               true,
	}
	return voidFuncs[name]
}
