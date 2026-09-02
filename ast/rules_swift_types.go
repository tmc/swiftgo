package ast

import (
	"strings"
)

// SwiftTypeCastRule handles Swift type constructor casts: Float(x), Int(x), Double(x)
// Transforms Float(0.5) -> float32(0.5)
// Transforms Int(x) -> int(x)
// Note: These are Swift type casts used as constructors
func SwiftTypeCastRule() Rule {
	// Map Swift type constructors to Go types
	typeCasts := map[string]string{
		"Float":   "float32",
		"Float32": "float32",
		"Float64": "float64",
		"Double":  "float64",
		"Int":     "int",
		"Int8":    "int8",
		"Int16":   "int16",
		"Int32":   "int32",
		"Int64":   "int64",
		"UInt8":   "uint8",
		"UInt16":  "uint16",
		"UInt32":  "uint32",
		"UInt64":  "uint64",
		"Bool":    "bool",
	}

	return Rule{
		Name: "Swift Type Cast",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok || len(call.Args) != 1 {
				return false
			}
			// Check if function is a simple identifier matching a type cast
			id, ok := call.Fun.(*Identifier)
			if !ok {
				return false
			}
			// Note: Float16/BFloat16 are intentionally NOT matched here
			// They will become unsupported patterns and tests will be skipped
			// because F16/BF16 types aren't in NewScalar's generic constraint
			_, isCast := typeCasts[id.Name]
			return isCast
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			id := call.Fun.(*Identifier)
			goType := typeCasts[id.Name]

			// Transform Float(x) -> float32(x)
			return &CallExpr{
				Fun:  &Identifier{Name: goType},
				Args: call.Args,
			}
		},
	}
}

// SwiftMetatypeRule handles Swift metatype expressions: Type.self
// Transforms Int8.self -> mlx.Int8 (as a dtype)
// Transforms Float16.self -> mlx.Float16 (as a dtype)
// These appear in function arguments like: type: Int8.self
func SwiftMetatypeRule() Rule {
	// Map Swift types to mlx dtype constants
	dtypeMap := map[string]string{
		"Float":    "mlx.Float32",
		"Float32":  "mlx.Float32",
		"Float64":  "mlx.Float64",
		"Float16":  "mlx.Float16",
		"BFloat16": "mlx.Bfloat16",
		"Double":   "mlx.Float64",
		"Int":      "mlx.Int64", // Swift Int is 64-bit on macOS
		"Int8":     "mlx.Int8",
		"Int16":    "mlx.Int16",
		"Int32":    "mlx.Int32",
		"Int64":    "mlx.Int64",
		"UInt8":    "mlx.Uint8",
		"UInt16":   "mlx.Uint16",
		"UInt32":   "mlx.Uint32",
		"UInt64":   "mlx.Uint64",
		"Bool":     "mlx.Bool",
	}

	return Rule{
		Name: "Swift Metatype",
		Match: func(n Node) bool {
			sel, ok := n.(*SelectorExpr)
			if !ok || sel.X == nil || sel.Sel == nil {
				return false
			}
			// Check for Type.self pattern
			if sel.Sel.Name != "self" {
				return false
			}
			// Check if X is a known type
			id, ok := sel.X.(*Identifier)
			if !ok {
				return false
			}
			_, known := dtypeMap[id.Name]
			return known
		},
		Apply: func(n Node) Node {
			sel := n.(*SelectorExpr)
			id := sel.X.(*Identifier)
			dtype := dtypeMap[id.Name]
			return ParseFuncExpr(dtype)
		},
	}
}

// SwiftTypePropertiesRule handles Swift type properties like Float.infinity, Float.nan
// Transforms Float.infinity -> math.Inf(1)
// Transforms -Float.infinity -> math.Inf(-1)
// Transforms Float.nan -> math.NaN()
func SwiftTypePropertiesRule() Rule {
	return Rule{
		Name: "Swift Type Properties",
		Match: func(n Node) bool {
			sel, ok := n.(*SelectorExpr)
			if !ok || sel.X == nil {
				return false
			}
			// Check for Float.infinity, Float.nan, Double.infinity, etc.
			if id, ok := sel.X.(*Identifier); ok {
				if id.Name == "Float" || id.Name == "Double" || id.Name == "Float32" || id.Name == "Float64" {
					return sel.Sel.Name == "infinity" || sel.Sel.Name == "nan"
				}
			}
			return false
		},
		Apply: func(n Node) Node {
			sel := n.(*SelectorExpr)
			switch sel.Sel.Name {
			case "infinity":
				return &CallExpr{
					Fun: &SelectorExpr{
						X:   &Identifier{Name: "math"},
						Sel: &Identifier{Name: "Inf"},
					},
					Args: []CallArg{{Value: &BasicLit{Kind: "INT", Value: "1"}}},
				}
			case "nan":
				return &CallExpr{
					Fun: &SelectorExpr{
						X:   &Identifier{Name: "math"},
						Sel: &Identifier{Name: "NaN"},
					},
					Args: []CallArg{},
				}
			}
			return n
		},
	}
}

// DtypeLiteralRule handles .int32 -> mlx.Int32 and DType.float32 -> mlx.Float32
func DtypeLiteralRule() Rule {
	// Special enum member mappings that don't follow simple capitalization
	specialMappings := map[string]string{
		"noCopy":            "AccessNoCopyIfContiguous",
		"noCopyIfContiguous": "AccessNoCopyIfContiguous",
		"copy":              "AccessCopy",
		"cpu":               "CPU",
		"gpu":               "GPU",
	}
	// Known dtype and enum member names that should be transformed
	knownDtypes := map[string]bool{
		// Dtypes
		"int8": true, "int16": true, "int32": true, "int64": true,
		"uint8": true, "uint16": true, "uint32": true, "uint64": true,
		"float16": true, "float32": true, "float64": true,
		"bfloat16": true, "bool": true, "complex64": true,
		// Device/stream types
		"cpu": true, "gpu": true,
		// Access modes
		"noCopy": true, "noCopyIfContiguous": true, "copy": true,
	}
	return Rule{
		Name: "Dtype Literals",
		Match: func(n Node) bool {
			sel, ok := n.(*SelectorExpr)
			if !ok {
				return false
			}
			// Match implicit member: .float32 (only known names)
			if sel.X == nil {
				return knownDtypes[sel.Sel.Name]
			}
			// Match explicit DType: DType.float32
			if id, ok := sel.X.(*Identifier); ok && id.Name == "DType" {
				return true
			}
			return false
		},
		Apply: func(n Node) Node {
			sel := n.(*SelectorExpr)
			name := sel.Sel.Name

			// Check for special mappings first
			if mapped, ok := specialMappings[name]; ok {
				return &SelectorExpr{
					X:   &Identifier{Name: "mlx"},
					Sel: &Identifier{Name: mapped},
				}
			}

			// Default: capitalize first letter
			title := capitalize(name)
			if name == "bool" {
				title = "Bool"
			}

			return &SelectorExpr{
				X:   &Identifier{Name: "mlx"},
				Sel: &Identifier{Name: title},
			}
		},
	}
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// ScalarTypeLiteralsRule handles 100.int32 -> int32(100)
func ScalarTypeLiteralsRule() Rule {
	return Rule{
		Name: "Scalar Type Literals",
		Match: func(n Node) bool {
			sel, ok := n.(*SelectorExpr)
			if !ok || sel.X == nil {
				return false
			}
			// Check if X is numeric literal
			if lit, ok := sel.X.(*BasicLit); ok {
				return lit.Kind == "INT" || lit.Kind == "FLOAT"
			}
			return false
		},
		Apply: func(n Node) Node {
			sel := n.(*SelectorExpr)
			return &CallExpr{
				Fun:  sel.Sel,
				Args: []CallArg{{Value: sel.X}},
			}
		},
	}
}

// GenericTypeAnnotationRule attempts to fix generic type annotations that were parsed as binary expressions.
// e.g. NestedItem<String, Int> parsed as NestedItem < String ...
func GenericTypeAnnotationRule() Rule {
	return Rule{
		Name: "Generic Type Annotation Fix",
		Match: func(n Node) bool {
			vd, ok := n.(*VarDecl)
			if !ok || vd.Type == nil {
				return false
			}
			// Check if Type is a BinaryExpr (indicates failed generic parse)
			_, isBin := vd.Type.(*BinaryExpr)
			return isBin
		},
		Apply: func(n Node) Node {
			vd := n.(*VarDecl)
			if te := convertBinaryToTypeExpr(vd.Type); te != nil {
				vd.Type = te
			}
			return vd
		},
	}
}

func convertBinaryToTypeExpr(e Expr) *TypeExpr {
	// Extract all identifiers from the expression
	ids := extractIdentifiers(e)
	if len(ids) == 0 {
		return nil
	}

	name := ids[0]
	// Only fix known generic types to avoid false positives
	switch name {
	case "NestedItem", "NestedDictionary":
		// handled below
	case "Complex":
		// Complex<Float> -> complex64
		return &TypeExpr{Name: "complex64"}
	default:
		return nil
	}

	var generics []Expr
	// ids: ["NestedItem", "String", "Int"]
	if len(ids) >= 3 {
		generics = append(generics, &Identifier{Name: ids[1]})
		generics = append(generics, &Identifier{Name: ids[2]})
	} else if len(ids) == 2 {
		generics = append(generics, &Identifier{Name: ids[1]})
	}

	return &TypeExpr{
		Name:     name,
		Generics: generics,
	}
}

func extractIdentifiers(e Expr) []string {
	var ids []string
	var visit func(Expr)
	visit = func(e Expr) {
		if e == nil {
			return
		}
		switch v := e.(type) {
		case *Identifier:
			ids = append(ids, v.Name)
		case *BinaryExpr:
			visit(v.Left)
			visit(v.Right)
		case *UnaryExpr:
			visit(v.X)
		}
	}
	visit(e)
	return ids
}

// ArrayTypeLiteralRule handles Swift array type constructors: [Float](), [Int]()
// Transforms [Float]() -> []float32{}
// Transforms [Int]() -> []int{}
func ArrayTypeLiteralRule() Rule {
	typeMap := map[string]string{
		"Float":   "float32",
		"Float32": "float32",
		"Float64": "float64",
		"Double":  "float64",
		"Int":     "int",
		"Int8":    "int8",
		"Int16":   "int16",
		"Int32":   "int32",
		"Int64":   "int64",
		"UInt8":   "uint8",
		"UInt16":  "uint16",
		"UInt32":  "uint32",
		"UInt64":  "uint64",
		"Bool":    "bool",
	}

	return Rule{
		Name: "Array Type Literal",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok || len(call.Args) != 0 {
				return false
			}
			// Check if function is [Type] (ArrayLit with single element)
			arr, ok := call.Fun.(*ArrayLit)
			if !ok || len(arr.Elements) != 1 {
				return false
			}
			// Check if element is a known type
			id, ok := arr.Elements[0].(*Identifier)
			if !ok {
				return false
			}
			_, known := typeMap[id.Name]
			return known
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			arr := call.Fun.(*ArrayLit)
			id := arr.Elements[0].(*Identifier)
			goType := typeMap[id.Name]

			// Transform [Float]() -> []float32{}
			return &TypedArrayLit{
				Type:     goType,
				Elements: []Expr{},
			}
		},
	}
}
