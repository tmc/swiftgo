package ast

import (
	"testing"
)

// TestInferArrayElementType_BasicTypes tests basic Go type inference
func TestInferArrayElementType_BasicTypes(t *testing.T) {
	tests := []struct {
		name     string
		elements []Expr
		want     string
	}{
		{
			name:     "empty array defaults to int",
			elements: []Expr{},
			want:     "int",
		},
		{
			name: "integer literals",
			elements: []Expr{
				&BasicLit{Kind: "INT", Value: "1"},
				&BasicLit{Kind: "INT", Value: "2"},
				&BasicLit{Kind: "INT", Value: "3"},
			},
			want: "int",
		},
		{
			name: "float literals with decimal",
			elements: []Expr{
				&BasicLit{Kind: "FLOAT", Value: "1.0"},
				&BasicLit{Kind: "FLOAT", Value: "2.5"},
			},
			want: "float32",
		},
		{
			name: "float literals with exponent",
			elements: []Expr{
				&BasicLit{Kind: "INT", Value: "1e5"},
			},
			want: "float32",
		},
		{
			name: "string literals",
			elements: []Expr{
				&BasicLit{Kind: "STRING", Value: `"hello"`},
				&BasicLit{Kind: "STRING", Value: `"world"`},
			},
			want: "string",
		},
		{
			name: "boolean true",
			elements: []Expr{
				&Identifier{Name: "true"},
				&Identifier{Name: "false"},
			},
			want: "bool",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := inferArrayElementType(tt.elements)
			if got != tt.want {
				t.Errorf("inferArrayElementType() = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestInferArrayElementType_MLXDtype tests Dtype constant detection
func TestInferArrayElementType_MLXDtype(t *testing.T) {
	dtypes := []string{
		"Float32", "Float16", "Bfloat16", "Float64",
		"Int8", "Int16", "Int32", "Int64",
		"Uint8", "Uint16", "Uint32", "Uint64",
		"Bool", "Complex64",
	}

	for _, dtype := range dtypes {
		t.Run("single_"+dtype, func(t *testing.T) {
			elements := []Expr{
				&SelectorExpr{
					X:   &Identifier{Name: "mlx"},
					Sel: &Identifier{Name: dtype},
				},
			}
			got := inferArrayElementType(elements)
			if got != "mlx.Dtype" {
				t.Errorf("inferArrayElementType([mlx.%s]) = %q, want %q", dtype, got, "mlx.Dtype")
			}
		})
	}

	t.Run("multiple dtypes", func(t *testing.T) {
		elements := []Expr{
			&SelectorExpr{X: &Identifier{Name: "mlx"}, Sel: &Identifier{Name: "Float32"}},
			&SelectorExpr{X: &Identifier{Name: "mlx"}, Sel: &Identifier{Name: "Float16"}},
		}
		got := inferArrayElementType(elements)
		if got != "mlx.Dtype" {
			t.Errorf("inferArrayElementType([mlx.Float32, mlx.Float16]) = %q, want %q", got, "mlx.Dtype")
		}
	})
}

// TestInferArrayElementType_MLXDevice tests Device type detection
func TestInferArrayElementType_MLXDevice(t *testing.T) {
	tests := []struct {
		name     string
		elements []Expr
		want     string
	}{
		{
			name: "CPU device type",
			elements: []Expr{
				&SelectorExpr{X: &Identifier{Name: "mlx"}, Sel: &Identifier{Name: "CPU"}},
			},
			want: "mlx.DeviceType",
		},
		{
			name: "GPU device type",
			elements: []Expr{
				&SelectorExpr{X: &Identifier{Name: "mlx"}, Sel: &Identifier{Name: "GPU"}},
			},
			want: "mlx.DeviceType",
		},
		{
			name: "mixed device types",
			elements: []Expr{
				&SelectorExpr{X: &Identifier{Name: "mlx"}, Sel: &Identifier{Name: "CPU"}},
				&SelectorExpr{X: &Identifier{Name: "mlx"}, Sel: &Identifier{Name: "GPU"}},
			},
			want: "mlx.DeviceType",
		},
		{
			name: "CPUDevice instance",
			elements: []Expr{
				&SelectorExpr{X: &Identifier{Name: "mlx"}, Sel: &Identifier{Name: "CPUDevice"}},
			},
			want: "*mlx.Device",
		},
		{
			name: "GPUDevice instance",
			elements: []Expr{
				&SelectorExpr{X: &Identifier{Name: "mlx"}, Sel: &Identifier{Name: "GPUDevice"}},
			},
			want: "*mlx.Device",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := inferArrayElementType(tt.elements)
			if got != tt.want {
				t.Errorf("inferArrayElementType() = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestInferArrayElementType_MLXCompileMode tests CompileMode detection
func TestInferArrayElementType_MLXCompileMode(t *testing.T) {
	modes := []string{
		"CompileModeDisabled", "CompileModeNoSimplify",
		"CompileModeNoFuse", "CompileModeEnabled",
	}

	for _, mode := range modes {
		t.Run(mode, func(t *testing.T) {
			elements := []Expr{
				&SelectorExpr{
					X:   &Identifier{Name: "mlx"},
					Sel: &Identifier{Name: mode},
				},
			}
			got := inferArrayElementType(elements)
			if got != "mlx.CompileMode" {
				t.Errorf("inferArrayElementType([mlx.%s]) = %q, want %q", mode, got, "mlx.CompileMode")
			}
		})
	}
}

// TestInferArrayElementType_MLXAccessMode tests AccessMode detection
func TestInferArrayElementType_MLXAccessMode(t *testing.T) {
	modes := []string{"AccessCopy", "AccessNoCopyIfContiguous"}

	for _, mode := range modes {
		t.Run(mode, func(t *testing.T) {
			elements := []Expr{
				&SelectorExpr{
					X:   &Identifier{Name: "mlx"},
					Sel: &Identifier{Name: mode},
				},
			}
			got := inferArrayElementType(elements)
			if got != "mlx.AccessMode" {
				t.Errorf("inferArrayElementType([mlx.%s]) = %q, want %q", mode, got, "mlx.AccessMode")
			}
		})
	}
}

// TestInferArrayElementType_IndexTypes tests index type detection
func TestInferArrayElementType_IndexTypes(t *testing.T) {
	tests := []struct {
		name     string
		elements []Expr
		want     string
	}{
		{
			name: "Ellipsis constant",
			elements: []Expr{
				&SelectorExpr{X: &Identifier{Name: "mlx"}, Sel: &Identifier{Name: "Ellipsis"}},
			},
			want: "any",
		},
		{
			name: "NewAxis constant",
			elements: []Expr{
				&SelectorExpr{X: &Identifier{Name: "mlx"}, Sel: &Identifier{Name: "NewAxis"}},
			},
			want: "any",
		},
		{
			name: "mlx.Stride call",
			elements: []Expr{
				&CallExpr{Fun: &SelectorExpr{X: &Identifier{Name: "mlx"}, Sel: &Identifier{Name: "Stride"}}},
			},
			want: "any",
		},
		{
			name: "mlx.R call",
			elements: []Expr{
				&CallExpr{Fun: &SelectorExpr{X: &Identifier{Name: "mlx"}, Sel: &Identifier{Name: "R"}}},
			},
			want: "any",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := inferArrayElementType(tt.elements)
			if got != tt.want {
				t.Errorf("inferArrayElementType() = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestInferArrayElementType_NestedArrays tests nested array detection
func TestInferArrayElementType_NestedArrays(t *testing.T) {
	tests := []struct {
		name     string
		elements []Expr
		want     string
	}{
		{
			name: "nested int arrays",
			elements: []Expr{
				&ArrayLit{Elements: []Expr{
					&BasicLit{Kind: "INT", Value: "1"},
					&BasicLit{Kind: "INT", Value: "2"},
				}},
				&ArrayLit{Elements: []Expr{
					&BasicLit{Kind: "INT", Value: "3"},
					&BasicLit{Kind: "INT", Value: "4"},
				}},
			},
			want: "[]int",
		},
		{
			name: "nested float arrays",
			elements: []Expr{
				&ArrayLit{Elements: []Expr{
					&BasicLit{Kind: "FLOAT", Value: "1.0"},
				}},
			},
			want: "[]float32",
		},
		{
			name: "deeply nested arrays",
			elements: []Expr{
				&ArrayLit{Elements: []Expr{
					&ArrayLit{Elements: []Expr{
						&BasicLit{Kind: "INT", Value: "1"},
					}},
				}},
			},
			want: "[][]int",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := inferArrayElementType(tt.elements)
			if got != tt.want {
				t.Errorf("inferArrayElementType() = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestInferArrayElementType_NestedValueFunctions tests nested value function detection
func TestInferArrayElementType_NestedValueFunctions(t *testing.T) {
	funcs := []string{"mlx.Dict", "mlx.NestedArray", "mlx.Value", "mlx.NewParameterValue"}

	for _, fn := range funcs {
		t.Run(fn, func(t *testing.T) {
			elements := []Expr{
				&CallExpr{Fun: ParseFuncExpr(fn)},
			}
			got := inferArrayElementType(elements)
			if got != "interface{}" {
				t.Errorf("inferArrayElementType([%s()]) = %q, want %q", fn, got, "interface{}")
			}
		})
	}
}

// TestInferMLXSelectorType tests the helper function directly
func TestInferMLXSelectorType(t *testing.T) {
	tests := []struct {
		name string
		sel  *SelectorExpr
		want string
	}{
		{
			name: "Float32 is Dtype",
			sel:  &SelectorExpr{X: &Identifier{Name: "mlx"}, Sel: &Identifier{Name: "Float32"}},
			want: "mlx.Dtype",
		},
		{
			name: "CPU is DeviceType",
			sel:  &SelectorExpr{X: &Identifier{Name: "mlx"}, Sel: &Identifier{Name: "CPU"}},
			want: "mlx.DeviceType",
		},
		{
			name: "CPUDevice is *Device",
			sel:  &SelectorExpr{X: &Identifier{Name: "mlx"}, Sel: &Identifier{Name: "CPUDevice"}},
			want: "*mlx.Device",
		},
		{
			name: "CompileModeEnabled is CompileMode",
			sel:  &SelectorExpr{X: &Identifier{Name: "mlx"}, Sel: &Identifier{Name: "CompileModeEnabled"}},
			want: "mlx.CompileMode",
		},
		{
			name: "AccessCopy is AccessMode",
			sel:  &SelectorExpr{X: &Identifier{Name: "mlx"}, Sel: &Identifier{Name: "AccessCopy"}},
			want: "mlx.AccessMode",
		},
		{
			name: "Ellipsis is any (index)",
			sel:  &SelectorExpr{X: &Identifier{Name: "mlx"}, Sel: &Identifier{Name: "Ellipsis"}},
			want: "any",
		},
		{
			name: "unknown mlx selector returns empty",
			sel:  &SelectorExpr{X: &Identifier{Name: "mlx"}, Sel: &Identifier{Name: "Unknown"}},
			want: "",
		},
		{
			name: "non-mlx selector returns empty",
			sel:  &SelectorExpr{X: &Identifier{Name: "other"}, Sel: &Identifier{Name: "Float32"}},
			want: "",
		},
		{
			name: "nil X returns empty",
			sel:  &SelectorExpr{X: nil, Sel: &Identifier{Name: "Float32"}},
			want: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := inferMLXSelectorType(tt.sel)
			if got != tt.want {
				t.Errorf("inferMLXSelectorType() = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestInferArrayElementType_EdgeCases tests edge cases and mixed types
func TestInferArrayElementType_EdgeCases(t *testing.T) {
	tests := []struct {
		name     string
		elements []Expr
		want     string
	}{
		{
			name:     "nil element in array",
			elements: []Expr{nil},
			want:     "int", // nil element falls through to default
		},
		{
			name: "unknown identifier",
			elements: []Expr{
				&Identifier{Name: "someVar"},
			},
			want: "int", // unknown identifier falls through
		},
		{
			name: "non-mlx selector",
			elements: []Expr{
				&SelectorExpr{X: &Identifier{Name: "other"}, Sel: &Identifier{Name: "Value"}},
			},
			want: "int", // non-mlx selector falls through
		},
		{
			name: "call expression non-nested function",
			elements: []Expr{
				&CallExpr{Fun: &Identifier{Name: "someFunc"}},
			},
			want: "int", // unknown call falls through
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := inferArrayElementType(tt.elements)
			if got != tt.want {
				t.Errorf("inferArrayElementType() = %q, want %q", got, tt.want)
			}
		})
	}
}
