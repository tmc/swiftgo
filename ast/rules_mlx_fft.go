package ast

import "fmt"

// FFTFunctionsRule handles FFT functions with default parameters
// Transforms fft(a) -> fft.MustFFT(a, a.Dim(-1), -1, nil)
// Transforms fft2(a) -> fft.MustFFT2(a, []int{a.Dim(-2), a.Dim(-1)}, []int{-2, -1}, nil)
// Transforms irfft(a) -> fft.MustIRFFT(a, 2*(a.Dim(-1)-1), -1, nil)
func FFTFunctionsRule() Rule {
	// 1D FFT functions use (n int, axis int) signature
	fft1D := map[string]string{
		"fft":  "fft.MustFFT",
		"ifft": "fft.MustIFFT",
		"rfft": "fft.MustRFFT",
	}
	// 1D inverse real FFT - special n default: 2 * (input_size - 1)
	fft1DInverseReal := map[string]string{
		"irfft": "fft.MustIRFFT",
	}
	// 2D FFT functions use axes [-2, -1] by default
	fft2D := map[string]string{
		"fft2":  "fft.MustFFT2",
		"ifft2": "fft.MustIFFT2",
		"rfft2": "fft.MustRFFT2",
	}
	// 2D inverse real FFT - special n default for last axis
	fft2DInverseReal := map[string]string{
		"irfft2": "fft.MustIRFFT2",
	}
	// ND FFT functions use all axes by default
	fftND := map[string]string{
		"fftn":  "fft.MustFFTN",
		"ifftn": "fft.MustIFFTN",
		"rfftn": "fft.MustRFFTN",
	}
	// ND inverse real FFT - special n default for last axis
	fftNDInverseReal := map[string]string{
		"irfftn": "fft.MustIRFFTN",
	}

	return Rule{
		Name: "FFT Functions",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			name := getFuncName(call.Fun)
			_, is1D := fft1D[name]
			_, is1DIR := fft1DInverseReal[name]
			_, is2D := fft2D[name]
			_, is2DIR := fft2DInverseReal[name]
			_, isND := fftND[name]
			_, isNDIR := fftNDInverseReal[name]
			return is1D || is1DIR || is2D || is2DIR || isND || isNDIR
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			name := getFuncName(call.Fun)

			// Get the input array
			var input Expr
			if len(call.Args) > 0 {
				input = call.Args[0].Value
			}
			if input == nil {
				return n
			}

			// Check for explicit n:/s: and axis:/axes: arguments
			var nExpr Expr
			var sExpr Expr
			var axisExpr Expr
			var axesExpr Expr
			for _, arg := range call.Args {
				if arg.Label == "n" {
					nExpr = arg.Value
				} else if arg.Label == "s" {
					sExpr = arg.Value
				} else if arg.Label == "axis" {
					axisExpr = arg.Value
				} else if arg.Label == "axes" {
					axesExpr = arg.Value
				}
			}

			// Handle 1D FFT functions: fft(a) -> fft.MustFFT(a, a.Dim(-1), -1, nil)
			if funcName, ok := fft1D[name]; ok {
				if axisExpr == nil {
					axisExpr = &UnaryExpr{Op: "-", X: &BasicLit{Kind: "INT", Value: "1"}}
				}
				// If n was not provided, use a.Dim(axis)
				if nExpr == nil {
					nExpr = &CallExpr{
						Fun: &SelectorExpr{
							X:   input,
							Sel: &Identifier{Name: "Dim"},
						},
						Args: []CallArg{
							{Value: axisExpr},
						},
					}
				}
				return &CallExpr{
					Fun: ParseFuncExpr(funcName),
					Args: []CallArg{
						{Value: input},
						{Value: wrapInt32(nExpr)},
						{Value: wrapInt32(axisExpr)},
						{Value: &Identifier{Name: "nil"}},
					},
				}
			}

			// Handle 1D inverse real FFT: irfft(a) -> fft.MustIRFFT(a, 2*(a.Dim(-1)-1), -1, nil)
			if funcName, ok := fft1DInverseReal[name]; ok {
				if axisExpr == nil {
					axisExpr = &UnaryExpr{Op: "-", X: &BasicLit{Kind: "INT", Value: "1"}}
				}
				// For irfft, default n = 2 * (input_dim - 1)
				if nExpr == nil {
					// 2 * (a.Dim(axis) - 1)
					nExpr = &BinaryExpr{
						Left: &BasicLit{Kind: "INT", Value: "2"},
						Op:   "*",
						Right: &ParenExpr{
							X: &BinaryExpr{
								Left: &CallExpr{
									Fun: &SelectorExpr{
										X:   input,
										Sel: &Identifier{Name: "Dim"},
									},
									Args: []CallArg{
										{Value: axisExpr},
									},
								},
								Op:    "-",
								Right: &BasicLit{Kind: "INT", Value: "1"},
							},
						},
					}
				}
				return &CallExpr{
					Fun: ParseFuncExpr(funcName),
					Args: []CallArg{
						{Value: input},
						{Value: wrapInt32(nExpr)},
						{Value: wrapInt32(axisExpr)},
						{Value: &Identifier{Name: "nil"}},
					},
				}
			}

			// Handle 2D FFT functions: fft2(a) -> fft.MustFFT2(a, []int{a.Dim(-2), a.Dim(-1)}, []int{-2, -1}, nil)
			if funcName, ok := fft2D[name]; ok {
				// Default axes: [-2, -1]
				if axesExpr == nil {
					axesExpr = &TypedArrayLit{
						Type: "int",
						Elements: []Expr{
							&UnaryExpr{Op: "-", X: &BasicLit{Kind: "INT", Value: "2"}},
							&UnaryExpr{Op: "-", X: &BasicLit{Kind: "INT", Value: "1"}},
						},
					}
				}
				// Default n: [a.Dim(-2), a.Dim(-1)]
				nSlice := sExpr
				if nSlice == nil {
					nSlice = &TypedArrayLit{
						Type: "int",
						Elements: []Expr{
							&CallExpr{
								Fun:  &SelectorExpr{X: input, Sel: &Identifier{Name: "Dim"}},
								Args: []CallArg{{Value: &UnaryExpr{Op: "-", X: &BasicLit{Kind: "INT", Value: "2"}}}},
							},
							&CallExpr{
								Fun:  &SelectorExpr{X: input, Sel: &Identifier{Name: "Dim"}},
								Args: []CallArg{{Value: &UnaryExpr{Op: "-", X: &BasicLit{Kind: "INT", Value: "1"}}}},
							},
						},
					}
				}
				return &CallExpr{
					Fun: ParseFuncExpr(funcName),
					Args: []CallArg{
						{Value: input},
						{Value: nSlice},
						{Value: axesExpr},
						{Value: &Identifier{Name: "nil"}},
					},
				}
			}

			// Handle 2D inverse real FFT: irfft2(a) -> fft.MustIRFFT2(a, []int{a.Dim(-2), 2*(a.Dim(-1)-1)}, []int{-2, -1}, nil)
			if funcName, ok := fft2DInverseReal[name]; ok {
				// Default axes: [-2, -1]
				if axesExpr == nil {
					axesExpr = &TypedArrayLit{
						Type: "int",
						Elements: []Expr{
							&UnaryExpr{Op: "-", X: &BasicLit{Kind: "INT", Value: "2"}},
							&UnaryExpr{Op: "-", X: &BasicLit{Kind: "INT", Value: "1"}},
						},
					}
				}
				// Default n: [a.Dim(-2), 2*(a.Dim(-1)-1)]
				nSlice := sExpr
				if nSlice == nil {
					nSlice = &TypedArrayLit{
						Type: "int",
						Elements: []Expr{
							&CallExpr{
								Fun:  &SelectorExpr{X: input, Sel: &Identifier{Name: "Dim"}},
								Args: []CallArg{{Value: &UnaryExpr{Op: "-", X: &BasicLit{Kind: "INT", Value: "2"}}}},
							},
							&BinaryExpr{
								Left: &BasicLit{Kind: "INT", Value: "2"},
								Op:   "*",
								Right: &ParenExpr{
									X: &BinaryExpr{
										Left: &CallExpr{
											Fun:  &SelectorExpr{X: input, Sel: &Identifier{Name: "Dim"}},
											Args: []CallArg{{Value: &UnaryExpr{Op: "-", X: &BasicLit{Kind: "INT", Value: "1"}}}},
										},
										Op:    "-",
										Right: &BasicLit{Kind: "INT", Value: "1"},
									},
								},
							},
						},
					}
				}
				return &CallExpr{
					Fun: ParseFuncExpr(funcName),
					Args: []CallArg{
						{Value: input},
						{Value: nSlice},
						{Value: axesExpr},
						{Value: &Identifier{Name: "nil"}},
					},
				}
			}

			// Handle ND FFT functions: fftn(a) -> fft.MustFFTN(a, dims_for_all_axes, all_axes, nil)
			if funcName, ok := fftND[name]; ok {
				nSlice := sExpr

				// If s is provided but axes is not, axes should be the rightmost len(s) axes
				// e.g., s: [3, 4] -> axes: [-2, -1]
				if axesExpr == nil && sExpr != nil {
					// Try to get the length of s from the array literal
					var sLen int
					if arr, ok := sExpr.(*ArrayLit); ok {
						sLen = len(arr.Elements)
					} else if arr, ok := sExpr.(*TypedArrayLit); ok {
						sLen = len(arr.Elements)
					}
					if sLen > 0 {
						axesElts := make([]Expr, sLen)
						for i := 0; i < sLen; i++ {
							axesElts[i] = &UnaryExpr{Op: "-", X: &BasicLit{Kind: "INT", Value: fmt.Sprintf("%d", sLen-i)}}
						}
						axesExpr = &TypedArrayLit{Type: "int", Elements: axesElts}
					}
				}

				// If axes is provided but s is not, compute n from axes
				// e.g., axes: [0, 2] -> n: [a.Dim(0), a.Dim(2)]
				if nSlice == nil && axesExpr != nil {
					var axesLit []Expr
					if arr, ok := axesExpr.(*ArrayLit); ok {
						axesLit = arr.Elements
					} else if arr, ok := axesExpr.(*TypedArrayLit); ok {
						axesLit = arr.Elements
					}
					if len(axesLit) > 0 {
						nElts := make([]Expr, len(axesLit))
						for i, axisEl := range axesLit {
							nElts[i] = &CallExpr{
								Fun:  &SelectorExpr{X: input, Sel: &Identifier{Name: "Dim"}},
								Args: []CallArg{{Value: axisEl}},
							}
						}
						nSlice = &TypedArrayLit{Type: "int", Elements: nElts}
					}
				}

				// Default axes for when neither s nor axes is provided
				if axesExpr == nil {
					axesExpr = &TypedArrayLit{
						Type: "int",
						Elements: []Expr{
							&BasicLit{Kind: "INT", Value: "0"},
							&BasicLit{Kind: "INT", Value: "1"},
							&BasicLit{Kind: "INT", Value: "2"},
						},
					}
				}

				// Default n when not provided
				if nSlice == nil {
					nSlice = &TypedArrayLit{
						Type: "int",
						Elements: []Expr{
							&CallExpr{
								Fun:  &SelectorExpr{X: input, Sel: &Identifier{Name: "Dim"}},
								Args: []CallArg{{Value: &BasicLit{Kind: "INT", Value: "0"}}},
							},
							&CallExpr{
								Fun:  &SelectorExpr{X: input, Sel: &Identifier{Name: "Dim"}},
								Args: []CallArg{{Value: &BasicLit{Kind: "INT", Value: "1"}}},
							},
							&CallExpr{
								Fun:  &SelectorExpr{X: input, Sel: &Identifier{Name: "Dim"}},
								Args: []CallArg{{Value: &BasicLit{Kind: "INT", Value: "2"}}},
							},
						},
					}
				}
				return &CallExpr{
					Fun: ParseFuncExpr(funcName),
					Args: []CallArg{
						{Value: input},
						{Value: nSlice},
						{Value: axesExpr},
						{Value: &Identifier{Name: "nil"}},
					},
				}
			}

			// Handle ND inverse real FFT
			if funcName, ok := fftNDInverseReal[name]; ok {
				nSlice := sExpr

				// If s is provided but axes is not, axes should be the rightmost len(s) axes
				if axesExpr == nil && sExpr != nil {
					var sLen int
					if arr, ok := sExpr.(*ArrayLit); ok {
						sLen = len(arr.Elements)
					} else if arr, ok := sExpr.(*TypedArrayLit); ok {
						sLen = len(arr.Elements)
					}
					if sLen > 0 {
						axesElts := make([]Expr, sLen)
						for i := 0; i < sLen; i++ {
							axesElts[i] = &UnaryExpr{Op: "-", X: &BasicLit{Kind: "INT", Value: fmt.Sprintf("%d", sLen-i)}}
						}
						axesExpr = &TypedArrayLit{Type: "int", Elements: axesElts}
					}
				}

				// If axes is provided but s is not, compute n from axes (with last axis having irfft formula)
				if nSlice == nil && axesExpr != nil {
					var axesLit []Expr
					if arr, ok := axesExpr.(*ArrayLit); ok {
						axesLit = arr.Elements
					} else if arr, ok := axesExpr.(*TypedArrayLit); ok {
						axesLit = arr.Elements
					}
					if len(axesLit) > 0 {
						nElts := make([]Expr, len(axesLit))
						for i, axisEl := range axesLit {
							if i < len(axesLit)-1 {
								// Non-last axes: n = a.Dim(axis)
								nElts[i] = &CallExpr{
									Fun:  &SelectorExpr{X: input, Sel: &Identifier{Name: "Dim"}},
									Args: []CallArg{{Value: axisEl}},
								}
							} else {
								// Last axis for irfft: n = 2 * (a.Dim(axis) - 1)
								nElts[i] = &BinaryExpr{
									Left: &BasicLit{Kind: "INT", Value: "2"},
									Op:   "*",
									Right: &ParenExpr{
										X: &BinaryExpr{
											Left: &CallExpr{
												Fun:  &SelectorExpr{X: input, Sel: &Identifier{Name: "Dim"}},
												Args: []CallArg{{Value: axisEl}},
											},
											Op:    "-",
											Right: &BasicLit{Kind: "INT", Value: "1"},
										},
									},
								}
							}
						}
						nSlice = &TypedArrayLit{Type: "int", Elements: nElts}
					}
				}

				if axesExpr == nil {
					axesExpr = &TypedArrayLit{
						Type: "int",
						Elements: []Expr{
							&BasicLit{Kind: "INT", Value: "0"},
							&BasicLit{Kind: "INT", Value: "1"},
							&BasicLit{Kind: "INT", Value: "2"},
						},
					}
				}

				if nSlice == nil {
					nSlice = &TypedArrayLit{
						Type: "int",
						Elements: []Expr{
							&CallExpr{
								Fun:  &SelectorExpr{X: input, Sel: &Identifier{Name: "Dim"}},
								Args: []CallArg{{Value: &BasicLit{Kind: "INT", Value: "0"}}},
							},
							&CallExpr{
								Fun:  &SelectorExpr{X: input, Sel: &Identifier{Name: "Dim"}},
								Args: []CallArg{{Value: &BasicLit{Kind: "INT", Value: "1"}}},
							},
							&BinaryExpr{
								Left: &BasicLit{Kind: "INT", Value: "2"},
								Op:   "*",
								Right: &ParenExpr{
									X: &BinaryExpr{
										Left: &CallExpr{
											Fun:  &SelectorExpr{X: input, Sel: &Identifier{Name: "Dim"}},
											Args: []CallArg{{Value: &BasicLit{Kind: "INT", Value: "2"}}},
										},
										Op:    "-",
										Right: &BasicLit{Kind: "INT", Value: "1"},
									},
								},
							},
						},
					}
				}
				return &CallExpr{
					Fun: ParseFuncExpr(funcName),
					Args: []CallArg{
						{Value: input},
						{Value: nSlice},
						{Value: axesExpr},
						{Value: &Identifier{Name: "nil"}},
					},
				}
			}

			return n
		},
	}
}

// SpecialFunctionsRule handles functions that need special parameter handling
// Transforms round(a) or a.round() -> mlx.Round(a, 0)
// Transforms variance(a) or a.variance() -> mlx.Var(a, false, 0)
// Transforms a.variance(axis: -1) -> a.MustVarAxis(-1, false, 0)
// Transforms a.variance(axes: [0, 1]) -> a.MustVarAxes([]int{0, 1}, false, 0)
// Transforms softMax(a) or a.softMax() -> mlx.Softmax(a, false)
// Transforms a.softMax(axis: -1) -> a.MustSoftmaxAxis(-1, false)
// Transforms a.softMax(axes: [0, 1]) -> a.MustSoftmaxAxes([]int{0, 1}, false)
func SpecialFunctionsRule() Rule {
	return Rule{
		Name: "Special Functions",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			// Match method calls: a.round(), a.variance(), a.softMax(), a.allClose()
			if sel, ok := call.Fun.(*SelectorExpr); ok {
				name := sel.Sel.Name
				return name == "round" || name == "variance" || name == "softMax" || name == "softmax" || name == "allClose"
			}
			// Match standalone calls: round(a), variance(a), softMax(a), allClose(a, b)
			name := getFuncName(call.Fun)
			return name == "round" || name == "variance" || name == "softMax" || name == "softmax" || name == "allClose"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)

			// Check for axis:/axes: arguments
			var axis Expr
			var axes Expr
			for _, arg := range call.Args {
				if arg.Label == "axis" {
					axis = arg.Value
				} else if arg.Label == "axes" {
					axes = arg.Value
				}
			}

			// Handle method calls: a.round() -> a.MustRound(decimals)
			if sel, ok := call.Fun.(*SelectorExpr); ok {
				name := sel.Sel.Name
				switch name {
				case "round":
					// MustRound(decimals int32) - default decimals=0
					return &CallExpr{
						Fun: &SelectorExpr{
							X:   sel.X,
							Sel: &Identifier{Name: "MustRound"},
						},
						Args: []CallArg{
							{Value: &BasicLit{Kind: "INT", Value: "0"}},
						},
					}
				case "variance":
					// Check for axis/axes
					if axis != nil {
						// a.variance(axis: -1) -> a.MustVarAxis(-1, false, 0)
						return &CallExpr{
							Fun: &SelectorExpr{
								X:   sel.X,
								Sel: &Identifier{Name: "MustVarAxis"},
							},
							Args: []CallArg{
								{Value: axis},
								{Value: &Identifier{Name: "false"}},
								{Value: &BasicLit{Kind: "INT", Value: "0"}},
							},
						}
					} else if axes != nil {
						// a.variance(axes: [0, 1]) -> a.MustVarAxes([]int{0, 1}, false, 0)
						// Convert array literal to Go slice
						if arr, ok := axes.(*ArrayLit); ok {
							axes = &TypedArrayLit{Type: "int", Elements: arr.Elements}
						}
						return &CallExpr{
							Fun: &SelectorExpr{
								X:   sel.X,
								Sel: &Identifier{Name: "MustVarAxes"},
							},
							Args: []CallArg{
								{Value: axes},
								{Value: &Identifier{Name: "false"}},
								{Value: &BasicLit{Kind: "INT", Value: "0"}},
							},
						}
					}
					// MustVar(keepdims bool, ddof int32) - defaults: keepdims=false, ddof=0
					return &CallExpr{
						Fun: &SelectorExpr{
							X:   sel.X,
							Sel: &Identifier{Name: "MustVar"},
						},
						Args: []CallArg{
							{Value: &Identifier{Name: "false"}},
							{Value: &BasicLit{Kind: "INT", Value: "0"}},
						},
					}
				case "softMax", "softmax":
					// Check for axis/axes
					if axis != nil {
						// a.softMax(axis: -1) -> a.MustSoftmaxAxis(-1, false)
						return &CallExpr{
							Fun: &SelectorExpr{
								X:   sel.X,
								Sel: &Identifier{Name: "MustSoftmaxAxis"},
							},
							Args: []CallArg{
								{Value: axis},
								{Value: &Identifier{Name: "false"}},
							},
						}
					} else if axes != nil {
						// a.softMax(axes: [0, 1]) -> a.MustSoftmaxAxes([]int{0, 1}, false)
						if arr, ok := axes.(*ArrayLit); ok {
							axes = &TypedArrayLit{Type: "int", Elements: arr.Elements}
						}
						return &CallExpr{
							Fun: &SelectorExpr{
								X:   sel.X,
								Sel: &Identifier{Name: "MustSoftmaxAxes"},
							},
							Args: []CallArg{
								{Value: axes},
								{Value: &Identifier{Name: "false"}},
							},
						}
					}
					// MustSoftmax(precise bool) - default precise=false
					return &CallExpr{
						Fun: &SelectorExpr{
							X:   sel.X,
							Sel: &Identifier{Name: "MustSoftmax"},
						},
						Args: []CallArg{
							{Value: &Identifier{Name: "false"}},
						},
					}
				}
			}

			// Handle standalone calls: round(a) -> mlx.Round(a, decimals)
			name := getFuncName(call.Fun)
			var arrayArg Expr
			if len(call.Args) > 0 {
				arrayArg = call.Args[0].Value
			}
			if arrayArg == nil {
				return n
			}

			switch name {
			case "round":
				return &CallExpr{
					Fun: ParseFuncExpr("mlx.Round"),
					Args: []CallArg{
						{Value: arrayArg},
						{Value: &BasicLit{Kind: "INT", Value: "0"}},
						{Value: &Identifier{Name: "nil"}}, // stream
					},
				}
			case "variance":
				if axis != nil {
					return &CallExpr{
						Fun: ParseFuncExpr("mlx.VarAxis"),
						Args: []CallArg{
							{Value: arrayArg},
							{Value: axis},
							{Value: &Identifier{Name: "false"}},
							{Value: &BasicLit{Kind: "INT", Value: "0"}},
							{Value: &Identifier{Name: "nil"}}, // stream
						},
					}
				} else if axes != nil {
					if arr, ok := axes.(*ArrayLit); ok {
						axes = &TypedArrayLit{Type: "int", Elements: arr.Elements}
					}
					return &CallExpr{
						Fun: ParseFuncExpr("mlx.VarAxes"),
						Args: []CallArg{
							{Value: arrayArg},
							{Value: axes},
							{Value: &Identifier{Name: "false"}},
							{Value: &BasicLit{Kind: "INT", Value: "0"}},
							{Value: &Identifier{Name: "nil"}}, // stream
						},
					}
				}
				return &CallExpr{
					Fun: ParseFuncExpr("mlx.Var"),
					Args: []CallArg{
						{Value: arrayArg},
						{Value: &Identifier{Name: "false"}},
						{Value: &BasicLit{Kind: "INT", Value: "0"}},
						{Value: &Identifier{Name: "nil"}}, // stream
					},
				}
			case "softMax", "softmax":
				if axis != nil {
					return &CallExpr{
						Fun: ParseFuncExpr("mlx.SoftmaxAxis"),
						Args: []CallArg{
							{Value: arrayArg},
							{Value: axis},
							{Value: &Identifier{Name: "false"}},
							{Value: &Identifier{Name: "nil"}}, // stream
						},
					}
				} else if axes != nil {
					if arr, ok := axes.(*ArrayLit); ok {
						axes = &TypedArrayLit{Type: "int", Elements: arr.Elements}
					}
					return &CallExpr{
						Fun: ParseFuncExpr("mlx.SoftmaxAxes"),
						Args: []CallArg{
							{Value: arrayArg},
							{Value: axes},
							{Value: &Identifier{Name: "false"}},
							{Value: &Identifier{Name: "nil"}}, // stream
						},
					}
				}
				return &CallExpr{
					Fun: ParseFuncExpr("mlx.Softmax"),
					Args: []CallArg{
						{Value: arrayArg},
						{Value: &Identifier{Name: "false"}},
						{Value: &Identifier{Name: "nil"}}, // stream
					},
				}
			case "allClose":
				// allClose(a, b) -> a.MustAllClose(b, 1e-5, 1e-8, false)
				var secondArg Expr
				if len(call.Args) > 1 {
					secondArg = call.Args[1].Value
				}
				if secondArg == nil {
					return n
				}
				return &CallExpr{
					Fun: &SelectorExpr{
						X:   arrayArg,
						Sel: &Identifier{Name: "MustAllClose"},
					},
					Args: []CallArg{
						{Value: secondArg},
						{Value: &BasicLit{Kind: "FLOAT", Value: "1e-5"}},
						{Value: &BasicLit{Kind: "FLOAT", Value: "1e-8"}},
						{Value: &Identifier{Name: "false"}},
					},
				}
			}

			return n
		},
	}
}

// wrapInt32 wraps an expression in int32(...) for FFT functions that take int32 parameters.
// Untyped int constants (literals, negative literals) are left as-is.
func wrapInt32(expr Expr) Expr {
	if u, ok := expr.(*UnaryExpr); ok && u.Op == "-" {
		if _, ok := u.X.(*BasicLit); ok {
			return expr
		}
	}
	if _, ok := expr.(*BasicLit); ok {
		return expr
	}
	return &CallExpr{
		Fun:  &Identifier{Name: "int32"},
		Args: []CallArg{{Value: expr}},
	}
}
