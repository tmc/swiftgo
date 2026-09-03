package ast

import (
	"strings"
)

// SwiftTypeToGoType converts Swift types to Go types for function parameters and generics.
// This is the canonical type mapping function for all code generators.
func SwiftTypeToGoType(swiftType string) string {
	swiftType = strings.TrimSpace(swiftType)

	// Strip Swift attributes like @Sendable, @escaping, @MainActor, etc.
	// Only strip known attributes without consuming closure types
	knownAttrs := []string{"@Sendable", "@escaping", "@MainActor", "@autoclosure", "@noescape", "@convention(thin)", "@convention(block)"}
	changed := true
	for changed {
		changed = false
		for _, attr := range knownAttrs {
			if strings.HasPrefix(swiftType, attr) {
				swiftType = strings.TrimSpace(strings.TrimPrefix(swiftType, attr))
				changed = true
				break
			}
		}
		// Also strip generic @AttrName that's followed by a space and more type info
		if strings.HasPrefix(swiftType, "@") {
			if idx := strings.Index(swiftType, " "); idx > 0 {
				attrPart := swiftType[:idx]
				// Don't strip if it looks like it has parentheses (could be a closure type after)
				if !strings.Contains(attrPart, "(") {
					swiftType = strings.TrimSpace(swiftType[idx:])
					changed = true
				}
			}
		}
	}

	// Handle "any Protocol" -> Protocol (Go interface)
	if strings.HasPrefix(swiftType, "any") {
		inner := strings.TrimPrefix(swiftType, "any")
		return SwiftTypeToGoType(strings.TrimSpace(inner))
	}

	// Handle inout prefix
	if strings.HasPrefix(swiftType, "inout") {
		inner := strings.TrimPrefix(swiftType, "inout")
		return "*" + SwiftTypeToGoType(strings.TrimSpace(inner))
	}

	// Handle optional types: Type? -> *Type (but avoid **Type for already-pointer types)
	if strings.HasSuffix(swiftType, "?") {
		baseType := strings.TrimSuffix(swiftType, "?")
		mappedBase := SwiftTypeToGoType(baseType)
		// If base type is already a pointer (like *mlx.Array), don't add another *
		if strings.HasPrefix(mappedBase, "*") || strings.HasPrefix(mappedBase, "[]") || strings.HasPrefix(mappedBase, "map[") {
			return mappedBase
		}
		return "*" + mappedBase
	}

	// Handle dictionary types: [K:V] -> map[GoType(K)]GoType(V)
	if strings.HasPrefix(swiftType, "[") && strings.HasSuffix(swiftType, "]") && strings.Contains(swiftType, ":") {
		inner := strings.TrimSuffix(strings.TrimPrefix(swiftType, "["), "]")
		if idx := strings.Index(inner, ":"); idx >= 0 {
			keyType := strings.TrimSpace(inner[:idx])
			valueType := strings.TrimSpace(inner[idx+1:])
			return "map[" + SwiftTypeToGoType(keyType) + "]" + SwiftTypeToGoType(valueType)
		}
	}

	// Handle array types recursively: [T] -> []GoType(T)
	if strings.HasPrefix(swiftType, "[") && strings.HasSuffix(swiftType, "]") {
		elemType := strings.TrimSuffix(strings.TrimPrefix(swiftType, "["), "]")
		return "[]" + SwiftTypeToGoType(elemType)
	}

	// Handle closure/function types: (A, B) -> C -> func(A, B) C
	if strings.Contains(swiftType, "->") {
		return parseClosureType(swiftType)
	}

	// Handle tuple types: (A, B) -> interface{}
	// Go doesn't support tuple types as parameter types, only as multiple return values.
	// Since we can't distinguish between parameter and return contexts here, convert to interface{}.
	if strings.HasPrefix(swiftType, "(") && strings.HasSuffix(swiftType, ")") {
		return "interface{}"
	}

	switch swiftType {
	case "Int":
		return "int"
	case "Float":
		return "float32"
	case "Double":
		return "float64"
	case "String":
		return "string"
	case "Bool":
		return "bool"
	case "MLXArray":
		return "*mlx.Array"
	case "Module":
		return "nn.Module"
	default:
		// Detect and fix hallucinated concatenated types (e.g. Float32Float32 -> Float32).
		// The swiftgo AST translator sometimes produces doubled identifiers.
		if len(swiftType) > 3 && len(swiftType)%2 == 0 {
			half := len(swiftType) / 2
			if swiftType[:half] == swiftType[half:] {
				return SwiftTypeToGoType(swiftType[:half])
			}
		}

		// Handle Set<T> -> map[T]struct{}
		if strings.HasPrefix(swiftType, "Set<") && strings.HasSuffix(swiftType, ">") {
			innerSwiftType := strings.TrimSuffix(strings.TrimPrefix(swiftType, "Set<"), ">")
			goInnerType := SwiftTypeToGoType(innerSwiftType)
			return "map[" + goInnerType + "]struct{}"
		}

		// Handle UnsafeMutablePointer<T>
		if strings.HasPrefix(swiftType, "UnsafeMutablePointer<") && strings.HasSuffix(swiftType, ">") {
			innerSwiftType := strings.TrimSuffix(strings.TrimPrefix(swiftType, "UnsafeMutablePointer<"), ">")
			goInnerType := SwiftTypeToGoType(innerSwiftType)
			return "*" + goInnerType
		}

		// Handle Swift async streams -> Go channel
		if strings.HasPrefix(swiftType, "AsyncThrowingStream<") || strings.HasPrefix(swiftType, "AsyncStream<") {
			return "<-chan interface{}"
		}

		// Handle nested Swift types: Type.SubType -> TypeSubType
		if strings.Contains(swiftType, ".") {
			parts := strings.Split(swiftType, ".")
			return strings.Join(parts, "")
		}

		return swiftType
	}
}

// parseClosureType converts Swift closure types to Go function types.
// Swift: (A, B) -> C       ->  Go: func(A, B) C
// Swift: (A) -> Void       ->  Go: func(A)
// Swift: () -> C           ->  Go: func() C
// Swift: (A) throws -> C   ->  Go: func(A) (C, error)
func parseClosureType(swiftType string) string {
	// Find the arrow position (need to handle nested parens)
	arrowIdx := findArrowIndex(swiftType)
	if arrowIdx < 0 {
		return "interface{}"
	}

	paramPart := strings.TrimSpace(swiftType[:arrowIdx])
	returnPart := strings.TrimSpace(swiftType[arrowIdx+2:])

	// Check for "throws" keyword before the arrow
	throws := false
	if strings.HasSuffix(paramPart, " throws") {
		throws = true
		paramPart = strings.TrimSuffix(paramPart, " throws")
		paramPart = strings.TrimSpace(paramPart)
	} else if strings.HasSuffix(paramPart, ")throws") {
		throws = true
		paramPart = strings.TrimSuffix(paramPart, "throws")
		paramPart = strings.TrimSpace(paramPart)
	}

	// Parse parameter types
	var goParams string
	if strings.HasPrefix(paramPart, "(") && strings.HasSuffix(paramPart, ")") {
		// Extract inner content
		inner := strings.TrimPrefix(paramPart, "(")
		inner = strings.TrimSuffix(inner, ")")
		inner = strings.TrimSpace(inner)

		if inner == "" {
			goParams = "()"
		} else {
			// Split by comma respecting nested parens
			params := splitRespectingParens(inner, ',')
			var convertedParams []string
			for _, p := range params {
				p = strings.TrimSpace(p)
				convertedParams = append(convertedParams, SwiftTypeToGoType(p))
			}
			goParams = "(" + strings.Join(convertedParams, ", ") + ")"
		}
	} else {
		// Single param without parens
		goParams = "(" + SwiftTypeToGoType(paramPart) + ")"
	}

	// Parse return type
	var goReturn string
	returnPart = strings.TrimSpace(returnPart)
	if returnPart == "" || returnPart == "Void" || returnPart == "()" {
		if throws {
			goReturn = " error"
		} else {
			goReturn = ""
		}
	} else {
		retType := SwiftTypeToGoType(returnPart)
		if throws {
			goReturn = " (" + retType + ", error)"
		} else {
			goReturn = " " + retType
		}
	}

	return "func" + goParams + goReturn
}

// findArrowIndex finds the index of "->" in a string, respecting nested parentheses.
func findArrowIndex(s string) int {
	depth := 0
	for i := 0; i < len(s)-1; i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
		case '-':
			if depth == 0 && i+1 < len(s) && s[i+1] == '>' {
				return i
			}
		}
	}
	return -1
}

// splitRespectingParens splits a string by delimiter, respecting nested parentheses.
func splitRespectingParens(s string, delim rune) []string {
	var result []string
	var current strings.Builder
	depth := 0

	for _, ch := range s {
		switch ch {
		case '(':
			depth++
			current.WriteRune(ch)
		case ')':
			depth--
			current.WriteRune(ch)
		case delim:
			if depth == 0 {
				result = append(result, current.String())
				current.Reset()
			} else {
				current.WriteRune(ch)
			}
		default:
			current.WriteRune(ch)
		}
	}
	if current.Len() > 0 {
		result = append(result, current.String())
	}
	return result
}

// NestedDictionaryConstructorRule transforms NestedDictionary<String, T>() to mlx.NewNestedDictionary[T]()
func NestedDictionaryConstructorRule() Rule {
	return Rule{
		Name: "NestedDictionary constructor",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			if typeCall, ok := call.Fun.(*TypeExpr); ok {
				return strings.HasPrefix(typeCall.Name, "NestedDictionary")
			}
			if id, ok := call.Fun.(*Identifier); ok {
				return strings.HasPrefix(id.Name, "NestedDictionary<")
			}
			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			valueType := "int"
			if typeCall, ok := call.Fun.(*TypeExpr); ok {
				if len(typeCall.Generics) >= 2 {
					if genType, ok := typeCall.Generics[1].(*TypeExpr); ok {
						valueType = SwiftTypeToGoType(genType.Name)
					} else if genID, ok := typeCall.Generics[1].(*Identifier); ok {
						valueType = SwiftTypeToGoType(genID.Name)
					}
				}
			} else if id, ok := call.Fun.(*Identifier); ok {
				typeName := id.Name
				if idx := strings.Index(typeName, ", "); idx >= 0 {
					endIdx := strings.LastIndex(typeName, ">")
					if endIdx > idx {
						swiftType := strings.TrimSpace(typeName[idx+2 : endIdx])
						valueType = SwiftTypeToGoType(swiftType)
					}
				}
			}
			// Special case: Module type uses nn.NewModuleDictionary() for correct type handling
			if valueType == "nn.Module" {
				return &CallExpr{
					Fun:  &Identifier{Name: "nn.NewModuleDictionary"},
					Args: nil,
				}
			}
			return &CallExpr{
				Fun: &GenericInstExpr{
					X:        &Identifier{Name: "mlx.NewNestedDictionary"},
					TypeArgs: []Expr{&Identifier{Name: valueType}},
				},
				Args: nil,
			}
		},
	}
}

// NestedDictionaryUnflattenedRule transforms NestedDictionary<String, T>.unflattened(f) to mlx.UnflattenedDict[T](f)
func NestedDictionaryUnflattenedRule() Rule {
	return Rule{
		Name: "NestedDictionary.unflattened",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok || sel.Sel == nil || sel.Sel.Name != "unflattened" {
				return false
			}
			if id, ok := sel.X.(*Identifier); ok {
				return strings.HasPrefix(id.Name, "NestedDictionary<") || strings.HasPrefix(id.Name, "NestedItem<")
			}
			if typeExpr, ok := sel.X.(*TypeExpr); ok {
				return strings.HasPrefix(typeExpr.Name, "NestedDictionary") || strings.HasPrefix(typeExpr.Name, "NestedItem")
			}
			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)
			valueType := "int"
			if id, ok := sel.X.(*Identifier); ok {
				typeName := id.Name
				if idx := strings.Index(typeName, ", "); idx >= 0 {
					endIdx := strings.LastIndex(typeName, ">")
					if endIdx > idx {
						swiftType := strings.TrimSpace(typeName[idx+2 : endIdx])
						valueType = SwiftTypeToGoType(swiftType)
					}
				}
			} else if typeExpr, ok := sel.X.(*TypeExpr); ok {
				if len(typeExpr.Generics) >= 2 {
					if genType, ok := typeExpr.Generics[1].(*TypeExpr); ok {
						valueType = SwiftTypeToGoType(genType.Name)
					} else if genID, ok := typeExpr.Generics[1].(*Identifier); ok {
						valueType = SwiftTypeToGoType(genID.Name)
					}
				}
			}
			var arg Expr
			if len(call.Args) > 0 {
				arg = call.Args[0].Value
			}
			return &CallExpr{
				Fun: &GenericInstExpr{
					X:        &Identifier{Name: "mlx.UnflattenedDict"},
					TypeArgs: []Expr{&Identifier{Name: valueType}},
				},
				Args: []CallArg{{Value: arg}},
			}
		},
	}
}

// NestedItemValueRule transforms .value(x) to mlx.NewParameterValue(x) for arrays
// or mlx.Value(x) for modules.
// Also handles .value(.parameters), .value(.module), .value(.other) -> ModuleValue enum constants
func NestedItemValueRule() Rule {
	// ModuleValue enum mapping for inner implicit members
	moduleValueMap := map[string]string{
		"parameters": "nn.ModuleValueParameters",
		"module":     "nn.ModuleValueModule",
		"other":      "nn.ModuleValueOther",
		"none":       "nn.ModuleValueNone",
	}

	return Rule{
		Name: "NestedItem .value",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok || sel.Sel == nil || sel.Sel.Name != "value" {
				return false
			}
			return sel.X == nil || isNestedEnumReceiver(sel.X)
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			if len(call.Args) == 0 {
				return n
			}
			arg := call.Args[0].Value

			// Check if the argument is a ModuleValue enum case like .parameters, .module, .other
			if sel, ok := arg.(*SelectorExpr); ok && sel.X == nil && sel.Sel != nil {
				if goConst, exists := moduleValueMap[sel.Sel.Name]; exists {
					return ParseFuncExpr(goConst)
				}
			}
			// Also check if it's been capitalized already (e.g., .Parameters())
			if innerCall, ok := arg.(*CallExpr); ok {
				if sel, ok := innerCall.Fun.(*SelectorExpr); ok && sel.X == nil && sel.Sel != nil {
					lcName := strings.ToLower(sel.Sel.Name)
					if goConst, exists := moduleValueMap[lcName]; exists {
						return ParseFuncExpr(goConst)
					}
				}
			}

			// Check if argument is a module constructor - use nn.WrapModule for correct type handling
			if isModuleConstructor(arg) {
				return &CallExpr{
					Fun:  &Identifier{Name: "nn.WrapModule"},
					Args: []CallArg{{Value: arg}},
				}
			}

			// If the argument is a basic literal (int, float, string) or array literal, use mlx.Value
			// This avoids using NewParameterValue (which expects *Array) for scalar values
			isLiteral := false
			if _, ok := arg.(*BasicLit); ok {
				isLiteral = true
			} else if _, ok := arg.(*TypedArrayLit); ok {
				isLiteral = true
			} else if _, ok := arg.(*ArrayLit); ok {
				isLiteral = true
			}
			
			if isLiteral {
				return &CallExpr{
					Fun:  &Identifier{Name: "mlx.Value"},
					Args: []CallArg{{Value: arg}},
				}
			}

			return &CallExpr{
				Fun:  &Identifier{Name: "mlx.NewParameterValue"},
				Args: []CallArg{{Value: arg}},
			}
		},
	}
}

// isModuleConstructor checks if the node is a call to a module constructor.
func isModuleConstructor(n Node) bool {
	call, ok := n.(*CallExpr)
	if !ok {
		return false
	}
	name := getFuncName(call.Fun)
	if name == "" {
		return false
	}
	// Check for nn.MustNew* or nn.New* patterns
	if strings.HasPrefix(name, "nn.MustNew") || strings.HasPrefix(name, "nn.New") {
		return true
	}
	// Check for MustNew* patterns (without package prefix)
	if strings.HasPrefix(name, "MustNew") {
		return true
	}
	// Check for known Swift module type constructors
	moduleTypes := []string{
		"Linear", "QuantizedLinear", "Conv1d", "Conv2d", "Conv3d",
		"Embedding", "LayerNorm", "RMSNorm", "BatchNorm", "GroupNorm",
		"Dropout", "LSTM", "GRU", "RNN", "MultiHeadAttention",
		"Sequential", "Transformer", "RoPE", "SinusoidalPositionalEncoding",
	}
	for _, mt := range moduleTypes {
		if name == mt || strings.HasSuffix(name, "."+mt) {
			return true
		}
	}
	// Check for test module constructors (New* pattern for local types)
	if strings.HasPrefix(name, "New") && len(name) > 3 {
		// NewLeaf, NewInteriorSingle, etc.
		return true
	}
	return false
}

// NestedItemArrayRule transforms .array([...]) to mlx.NestedArray(...)
// Also transforms inner .value(...) calls to appropriate mlx wrapper functions.
func NestedItemArrayRule() Rule {
	return Rule{
		Name: "NestedItem .array",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok || sel.Sel == nil || sel.Sel.Name != "array" {
				return false
			}
			return sel.X == nil || isNestedEnumReceiver(sel.X)
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			if len(call.Args) == 0 {
				return n
			}

			// Transform the array argument - may contain .value(...) calls that need wrapping
			newArgs := make([]CallArg, len(call.Args))
			for i, arg := range call.Args {
				newArgs[i] = CallArg{
					Label:   arg.Label,
					Value:   transformNestedArrayElements(arg.Value),
					Comment: arg.Comment,
				}
			}

			return &CallExpr{
				Fun:  &Identifier{Name: "mlx.NestedArray"},
				Args: newArgs,
			}
		},
	}
}

// transformNestedArrayElements transforms array literal elements containing .value(...) calls.
// This handles Swift patterns like: .array([.value(Linear(5,5)), .value(Linear(5,5))])
func transformNestedArrayElements(e Expr) Expr {
	if e == nil {
		return nil
	}

	switch v := e.(type) {
	case *ArrayLit:
		// Transform each element in the array
		newElements := make([]Expr, len(v.Elements))
		for i, elem := range v.Elements {
			newElements[i] = transformNestedArrayElement(elem)
		}
		// Return as TypedArrayLit with correct type for NestedArray
		return &TypedArrayLit{
			Type:     "*mlx.NestedItem[interface{}]",
			Elements: newElements,
		}
	case *TypedArrayLit:
		// Transform each element
		newElements := make([]Expr, len(v.Elements))
		for i, elem := range v.Elements {
			newElements[i] = transformNestedArrayElement(elem)
		}
		return &TypedArrayLit{
			Type:     "*mlx.NestedItem[interface{}]",
			Elements: newElements,
		}
	default:
		// Non-array argument, return as-is
		return e
	}
}

// transformNestedArrayElement transforms a single array element.
// Handles .value(...) -> nn.WrapModule(...) or mlx.Value(...) for modules
func transformNestedArrayElement(e Expr) Expr {
	if e == nil {
		return nil
	}

	// Check for .value(...) pattern (implicit member call)
	if call, ok := e.(*CallExpr); ok {
		if sel, ok := call.Fun.(*SelectorExpr); ok && sel.X == nil && sel.Sel != nil {
			switch sel.Sel.Name {
			case "value", "Value":
				// Transform .value(x) to nn.WrapModule(x) for module constructors
				if len(call.Args) > 0 {
					arg := call.Args[0].Value
					if isModuleConstructor(arg) {
						return &CallExpr{
							Fun:  &Identifier{Name: "nn.WrapModule"},
							Args: []CallArg{{Value: arg}},
						}
					}
					// For other values, use mlx.Value
					return &CallExpr{
						Fun:  &Identifier{Name: "mlx.Value"},
						Args: []CallArg{{Value: arg}},
					}
				}
			case "array":
				// Nested .array([...])
				if len(call.Args) > 0 {
					return &CallExpr{
						Fun:  &Identifier{Name: "mlx.NestedArray"},
						Args: []CallArg{{Value: transformNestedArrayElements(call.Args[0].Value)}},
					}
				}
			case "dictionary":
				// Nested .dictionary([...])
				return &CallExpr{
					Fun:  &Identifier{Name: "mlx.Dict"},
					Args: call.Args,
				}
			}
		}
	}

	// Return as-is if not a special pattern
	return e
}

// NestedItemDictionaryRule transforms .dictionary([...]) to mlx.Dict[interface{}](...)
func NestedItemDictionaryRule() Rule {
	return Rule{
		Name: "NestedItem .dictionary",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok || sel.Sel == nil || sel.Sel.Name != "dictionary" {
				return false
			}
			return sel.X == nil || isNestedEnumReceiver(sel.X)
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			// Assuming the argument to dictionary is a DictLit (Swift dictionary literal)
			// or an empty call.
			if len(call.Args) == 0 {
				// Handle empty dictionary: mlx.Dict[interface{}](map[string]*mlx.NestedItem[interface{}]{})
				return &CallExpr{
					Fun:  &GenericInstExpr{X: &Identifier{Name: "mlx.Dict"}, TypeArgs: []Expr{&Identifier{Name: "interface{}"}}},
					Args: []CallArg{{Value: &CompositeLit{
						Type: &MapType{Key: &Identifier{Name: "string"}, Value: &Identifier{Name: "*mlx.NestedItem[interface{}]"}},
						Elts: nil,
					}}},
				}
			}

			// Expecting a single argument which is the dictionary literal
			if len(call.Args) != 1 {
				return n // Unexpected number of arguments
			}

			argValue := call.Args[0].Value
			dictLit, ok := argValue.(*DictLit)
			if !ok {
				// If it's not a DictLit, it might be a variable or other expression
				// We can try to wrap the argument as is, assuming it resolves to a map.
				// This is a fallback and might not always be correct.
				return &CallExpr{
					Fun:  &GenericInstExpr{X: &Identifier{Name: "mlx.Dict"}, TypeArgs: []Expr{&Identifier{Name: "interface{}"}}},
					Args: []CallArg{{Value: wrapMapElementsInNestedItem(argValue, "interface{}")}},
				}
			}

			// Transform each value in the dictionary literal
			newMapElements := make([]Expr, len(dictLit.Keys))
			for i := range dictLit.Keys {
				key := dictLit.Keys[i]
				value := dictLit.Values[i]
				wrappedValue := wrapExprInNestedItem(value, "interface{}") // Pass T as interface{} for now
				newMapElements[i] = &BinaryExpr{Left: key, Op: ":", Right: wrappedValue}
			}

			return &CallExpr{
				Fun:  &GenericInstExpr{X: &Identifier{Name: "mlx.Dict"}, TypeArgs: []Expr{&Identifier{Name: "interface{}"}}},
				Args: []CallArg{{Value: &CompositeLit{
					Type: &MapType{Key: &Identifier{Name: "string"}, Value: &Identifier{Name: "*mlx.NestedItem[interface{}]"}},
					Elts: newMapElements,
				}}},
			}
		},
	}
}

// wrapExprInNestedItem wraps an expression in mlx.Value, mlx.NestedArray, or mlx.Dict
// based on its type. It takes the generic type T as a string.
func wrapExprInNestedItem(expr Expr, genericType string) Expr {
	if expr == nil {
		return &CallExpr{
			Fun:  &GenericInstExpr{X: &Identifier{Name: "mlx.None"}, TypeArgs: []Expr{&Identifier{Name: genericType}}},
			Args: nil,
		}
	}
	switch v := expr.(type) {
	case *DictLit:
		// Recursively call mlx.Dict with wrapped elements
		newMapElements := make([]Expr, len(v.Keys))
		for i := range v.Keys {
			key := v.Keys[i]
			value := v.Values[i]
			wrappedValue := wrapExprInNestedItem(value, genericType)
			newMapElements[i] = &BinaryExpr{Left: key, Op: ":", Right: wrappedValue}
		}
		return &CallExpr{
			Fun:  &GenericInstExpr{X: &Identifier{Name: "mlx.Dict"}, TypeArgs: []Expr{&Identifier{Name: genericType}}},
			Args: []CallArg{{Value: &CompositeLit{
				Type: &MapType{Key: &Identifier{Name: "string"}, Value: &Identifier{Name: "*mlx.NestedItem[" + genericType + "]"}},
				Elts: newMapElements,
			}}},
		}
	case *ArrayLit:
		// Recursively call mlx.NestedArray with wrapped elements
		newArrayElements := make([]Expr, len(v.Elements))
		for i, elem := range v.Elements {
			newArrayElements[i] = wrapExprInNestedItem(elem, genericType)
		}
		return &CallExpr{
			Fun:  &GenericInstExpr{X: &Identifier{Name: "mlx.NestedArray"}, TypeArgs: []Expr{&Identifier{Name: genericType}}},
			Args: []CallArg{{Value: &ArrayLit{Elements: newArrayElements}}}, // ArrayLit directly holds elements for NestedArray
		}
	case *CallExpr:
		// If it's already an mlx.Value, mlx.NestedArray, or mlx.Dict, mlx.None return as is
		// Handle generic form: mlx.Value[T]
		if gen, isGen := v.Fun.(*GenericInstExpr); isGen {
			if id, isId := gen.X.(*Identifier); isId {
				if gen.TypeArgs != nil && len(gen.TypeArgs) > 0 {
					if typeId, isTypeId := gen.TypeArgs[0].(*Identifier); isTypeId && typeId.Name == genericType {
						if id.Name == "mlx.Value" || id.Name == "mlx.NestedArray" || id.Name == "mlx.Dict" || id.Name == "mlx.None" {
							return v
						}
					}
				}
			}
		}
		// Handle non-generic form: mlx.Value(...) (produced by earlier rules)
		// We check if it's a call to mlx.Value, mlx.NestedArray, etc.
		funcName := getFuncName(v.Fun)
		if funcName == "mlx.Value" || funcName == "mlx.NestedArray" || funcName == "mlx.Dict" || funcName == "mlx.None" || funcName == "mlx.NewParameterValue" {
			return v
		}

		// Check for .value, .array, .dictionary calls (implicit member calls)
		// We transform these manually here to ensure they are handled correctly even if
		// the visitor doesn't re-visit them (e.g. if they are inside a reconstructed node).
		if sel, ok := v.Fun.(*SelectorExpr); ok && (sel.X == nil || isNestedEnumReceiver(sel.X)) {
			name := sel.Sel.Name
			if name == "value" || name == "Value" {
				// .value(x) -> nn.WrapModule(x) for module constructors, else mlx.Value(x)
				if len(v.Args) == 1 {
					arg := v.Args[0].Value
					// Check for module constructor
					if isModuleConstructor(arg) {
						return &CallExpr{
							Fun:  &Identifier{Name: "nn.WrapModule"},
							Args: []CallArg{{Value: arg}},
						}
					}
					// For literals, use mlx.Value
					isLiteral := false
					if _, ok := arg.(*BasicLit); ok {
						isLiteral = true
					} else if _, ok := arg.(*TypedArrayLit); ok {
						isLiteral = true
					} else if _, ok := arg.(*ArrayLit); ok {
						isLiteral = true
					}
					funcName := "mlx.NewParameterValue"
					if isLiteral {
						funcName = "mlx.Value"
					}
					return &CallExpr{
						Fun:  &Identifier{Name: funcName},
						Args: v.Args,
					}
				}
			} else if name == "array" {
				// .array([...]) -> mlx.NestedArray(...) with transformed elements
				if len(v.Args) == 1 {
					return &CallExpr{
						Fun:  &Identifier{Name: "mlx.NestedArray"},
						Args: []CallArg{{Value: transformNestedArrayElements(v.Args[0].Value)}},
					}
				}
				return &CallExpr{
					Fun:  &Identifier{Name: "mlx.NestedArray"},
					Args: v.Args,
				}
			} else if name == "dictionary" {
				// .dictionary([...]) -> mlx.Dict(...)
				// Note: We should ideally recurse into dictionary args to wrap them too?
				// But NestedItemDictionaryRule handles wrapping for the top-level dict.
				// If we have nested .dictionary, we need to ensure its children are wrapped.
				// But here we are transforming .dictionary call itself to mlx.Dict.
				// mlx.Dict arguments (DictLit) will be visited by Walk?
				// If we return a new node, Walk continues.
				return &CallExpr{
					Fun:  &Identifier{Name: "mlx.Dict"},
					Args: v.Args,
				}
			}
		}
		
		// If not a special mlx call, wrap it in mlx.Value
		return &CallExpr{
			Fun:  &GenericInstExpr{X: &Identifier{Name: "mlx.Value"}, TypeArgs: []Expr{&Identifier{Name: genericType}}},
			Args: []CallArg{{Value: expr}},
		}
	default:
		// Wrap in mlx.Value
		return &CallExpr{
			Fun:  &GenericInstExpr{X: &Identifier{Name: "mlx.Value"}, TypeArgs: []Expr{&Identifier{Name: genericType}}},
			Args: []CallArg{{Value: expr}},
		}
	}
}

// wrapMapElementsInNestedItem attempts to wrap elements of a map expression in NestedItem.
// This is a fallback for when the map is not a literal (e.g., a variable).
// It assumes the map is map[string]interface{} and wraps each value.
func wrapMapElementsInNestedItem(expr Expr, genericType string) Expr {
	// This is a complex case and might require more advanced type analysis.
	// For now, let's assume it's a map variable and create a new map where values are wrapped.
	// This would involve generating something like:
	// map[string]*mlx.NestedItem[interface{}]{
	//     k: wrapExprInNestedItem(v, "interface{}") for k, v in original_map
	// }
	// This is not easily expressible directly in AST for arbitrary map expressions.
	// Returning the original expression for now, will likely result in a runtime error
	// but prevents a build error here.
	return expr
}

// isNestedEnumReceiver checks if an expression represents an enum receiver (implicit or explicit).
func isNestedEnumReceiver(e Expr) bool {
	if e == nil {
		return true
	}
	if id, ok := e.(*Identifier); ok && id.Name == "" {
		return true
	}
	return false
}

// SwiftClosureParamRule transforms Swift closures with implicit $0/$1 params to Go closures with named params.
// Swift: { $0 + 1 } -> Go: func(x int) int { return x + 1 }
func SwiftClosureParamRule() Rule {
	return Rule{
		Name: "Swift closure $0 params",
		Match: func(n Node) bool {
			// Match ClosureExpr or FuncLit with no params but containing $0
			switch c := n.(type) {
			case *ClosureExpr:
				if len(c.Params) == 0 && containsClosureParam(c.Body) {
					return true
				}
			case *FuncLit:
				if len(c.Params) == 0 && containsClosureParam(c.Body) {
					return true
				}
			}
			return false
		},
		Apply: func(n Node) Node {
			// Find highest $N used and create named params
			maxParam := -1
			findMaxParam(n, &maxParam)

			// Create named params: x, y, z for $0, $1, $2
			// Using interface{} type since we don't know the actual type
			paramNames := []string{"x", "y", "z", "w"}
			var params []FuncParam
			for i := 0; i <= maxParam && i < len(paramNames); i++ {
				params = append(params, FuncParam{Name: paramNames[i], Type: "interface{}"})
			}

			switch c := n.(type) {
			case *ClosureExpr:
				// Replace $0 -> x, $1 -> y, etc. in body
				newBody := replaceAllClosureParams(c.Body, paramNames)
				// Wrap single expression in return statement if needed
				newBody = wrapExprInReturn(newBody)
				return &TypedFuncLit{
					Params:     params,
					ReturnType: "interface{}",
					Body:       newBody,
				}
			case *FuncLit:
				newBody := replaceAllClosureParams(c.Body, paramNames)
				newBody = wrapExprInReturn(newBody)
				return &TypedFuncLit{
					Params:     params,
					ReturnType: "interface{}",
					Body:       newBody,
				}
			}
			return n
		},
	}
}

// containsClosureParam checks if a node contains $0, $1, etc.
func containsClosureParam(n Node) bool {
	if n == nil {
		return false
	}
	switch v := n.(type) {
	case *Identifier:
		return len(v.Name) >= 2 && v.Name[0] == '$' && v.Name[1] >= '0' && v.Name[1] <= '9'
	case *BlockStmt:
		for _, stmt := range v.List {
			if containsClosureParam(stmt) {
				return true
			}
		}
	case *ExprStmt:
		return containsClosureParam(v.X)
	case *ReturnStmt:
		for _, r := range v.Results {
			if containsClosureParam(r) {
				return true
			}
		}
	case *BinaryExpr:
		return containsClosureParam(v.Left) || containsClosureParam(v.Right)
	case *UnaryExpr:
		return containsClosureParam(v.X)
	case *CallExpr:
		if containsClosureParam(v.Fun) {
			return true
		}
		for _, arg := range v.Args {
			if containsClosureParam(arg.Value) {
				return true
			}
		}
	case *ParenExpr:
		return containsClosureParam(v.X)
	case *SelectorExpr:
		return containsClosureParam(v.X)
	case *IndexExpr:
		if containsClosureParam(v.X) {
			return true
		}
		for _, idx := range v.Indices {
			if containsClosureParam(idx) {
				return true
			}
		}
	case *ArrayLit:
		for _, elem := range v.Elements {
			if containsClosureParam(elem) {
				return true
			}
		}
	}
	return false
}

// findMaxParam finds the highest $N used in the node
func findMaxParam(n Node, maxParam *int) {
	if n == nil {
		return
	}
	switch v := n.(type) {
	case *Identifier:
		if len(v.Name) >= 2 && v.Name[0] == '$' && v.Name[1] >= '0' && v.Name[1] <= '9' {
			num := int(v.Name[1] - '0')
			if num > *maxParam {
				*maxParam = num
			}
		}
	case *BlockStmt:
		for _, stmt := range v.List {
			findMaxParam(stmt, maxParam)
		}
	case *ExprStmt:
		findMaxParam(v.X, maxParam)
	case *ReturnStmt:
		for _, r := range v.Results {
			findMaxParam(r, maxParam)
		}
	case *BinaryExpr:
		findMaxParam(v.Left, maxParam)
		findMaxParam(v.Right, maxParam)
	case *UnaryExpr:
		findMaxParam(v.X, maxParam)
	case *CallExpr:
		findMaxParam(v.Fun, maxParam)
		for _, arg := range v.Args {
			findMaxParam(arg.Value, maxParam)
		}
	case *ParenExpr:
		findMaxParam(v.X, maxParam)
	case *SelectorExpr:
		findMaxParam(v.X, maxParam)
	case *IndexExpr:
		findMaxParam(v.X, maxParam)
		for _, idx := range v.Indices {
			findMaxParam(idx, maxParam)
		}
	case *ArrayLit:
		for _, elem := range v.Elements {
			findMaxParam(elem, maxParam)
		}
	case *ClosureExpr:
		findMaxParam(v.Body, maxParam)
	case *FuncLit:
		findMaxParam(v.Body, maxParam)
	}
}

// replaceAllClosureParams replaces $0 -> x, $1 -> y, etc.
func replaceAllClosureParams(body *BlockStmt, paramNames []string) *BlockStmt {
	newList := make([]Stmt, len(body.List))
	for i, stmt := range body.List {
		newList[i] = replaceClosureParamsInStmt(stmt, paramNames)
	}
	return &BlockStmt{List: newList}
}

func replaceClosureParamsInStmt(stmt Stmt, paramNames []string) Stmt {
	switch s := stmt.(type) {
	case *ExprStmt:
		return &ExprStmt{X: replaceClosureParamsInExpr(s.X, paramNames)}
	case *ReturnStmt:
		newResults := make([]Expr, len(s.Results))
		for i, r := range s.Results {
			newResults[i] = replaceClosureParamsInExpr(r, paramNames)
		}
		return &ReturnStmt{Results: newResults}
	default:
		return stmt
	}
}

func replaceClosureParamsInExpr(e Expr, paramNames []string) Expr {
	if e == nil {
		return nil
	}
	switch v := e.(type) {
	case *Identifier:
		if len(v.Name) >= 2 && v.Name[0] == '$' && v.Name[1] >= '0' && v.Name[1] <= '9' {
			idx := int(v.Name[1] - '0')
			if idx < len(paramNames) {
				return &Identifier{Name: paramNames[idx]}
			}
		}
		return v
	case *BinaryExpr:
		return &BinaryExpr{
			Left:  replaceClosureParamsInExpr(v.Left, paramNames),
			Op:    v.Op,
			Right: replaceClosureParamsInExpr(v.Right, paramNames),
		}
	case *UnaryExpr:
		return &UnaryExpr{
			Op: v.Op,
			X:  replaceClosureParamsInExpr(v.X, paramNames),
		}
	case *ParenExpr:
		return &ParenExpr{
			X: replaceClosureParamsInExpr(v.X, paramNames),
		}
	case *CallExpr:
		newArgs := make([]CallArg, len(v.Args))
		for i, arg := range v.Args {
			newArgs[i] = CallArg{
				Label: arg.Label,
				Value: replaceClosureParamsInExpr(arg.Value, paramNames),
			}
		}
		return &CallExpr{
			Fun:  replaceClosureParamsInExpr(v.Fun, paramNames),
			Args: newArgs,
		}
	case *SelectorExpr:
		if v.X != nil {
			return &SelectorExpr{
				X:   replaceClosureParamsInExpr(v.X, paramNames),
				Sel: v.Sel,
			}
		}
		return v
	case *IndexExpr:
		newIndices := make([]Expr, len(v.Indices))
		for i, idx := range v.Indices {
			newIndices[i] = replaceClosureParamsInExpr(idx, paramNames)
		}
		return &IndexExpr{
			X:       replaceClosureParamsInExpr(v.X, paramNames),
			Indices: newIndices,
		}
	case *ArrayLit:
		newElems := make([]Expr, len(v.Elements))
		for i, elem := range v.Elements {
			newElems[i] = replaceClosureParamsInExpr(elem, paramNames)
		}
		return &ArrayLit{Elements: newElems}
	default:
		return e
	}
}

// wrapExprInReturn wraps a single expression statement in a return statement
func wrapExprInReturn(body *BlockStmt) *BlockStmt {
	if len(body.List) == 1 {
		if exprStmt, ok := body.List[0].(*ExprStmt); ok {
			return &BlockStmt{
				List: []Stmt{
					&ReturnStmt{Results: []Expr{exprStmt.X}},
				},
			}
		}
	}
	return body
}

// NestedDictionaryPropertiesRule transforms .count property access to .Count() method call
// NOTE: This rule ONLY handles .count, NOT .flattened. The .flattened method with arguments
// like a.flattened(start: 1) is handled by PropertyAccessRule which preserves arguments.
func NestedDictionaryPropertiesRule() Rule {
	return Rule{
		Name: "NestedDictionary properties",
		Match: func(n Node) bool {
			// Match SelectorExpr (property access) for .count only
			if sel, ok := n.(*SelectorExpr); ok {
				return sel.Sel.Name == "count"
			}
			return false
		},
		Apply: func(n Node) Node {
			if sel, ok := n.(*SelectorExpr); ok {
				if sel.Sel.Name == "count" {
					return &CallExpr{
						Fun:  &SelectorExpr{X: sel.X, Sel: &Identifier{Name: "Count"}},
						Args: nil,
					}
				}
			}
			return n
		},
	}
}

// NestedItemCompactMapValuesRule transforms .compactMapValues(f) to .CompactMapValues(f)
func NestedItemCompactMapValuesRule() Rule {
	return Rule{
		Name: "NestedItem.compactMapValues",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok { return false }
			sel, ok := call.Fun.(*SelectorExpr)
			return ok && sel.Sel.Name == "compactMapValues"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)
			
			// Rename to CompactMapValues
			return &CallExpr{
				Fun: &SelectorExpr{X: sel.X, Sel: &Identifier{Name: "CompactMapValues"}},
				Args: call.Args,
			}
		},
	}
}

// SelfDefaultValuesRule transforms Self.defaultValues to defaultValues
func SelfDefaultValuesRule() Rule {
	return Rule{
		Name: "Self.defaultValues",
		Match: func(n Node) bool {
			sel, ok := n.(*SelectorExpr)
			if !ok { return false }
			if sel.Sel.Name != "defaultValues" && sel.Sel.Name != "DefaultValues" { return false }
			if id, ok := sel.X.(*Identifier); ok && id.Name == "Self" { return true }
			return false
		},
		Apply: func(n Node) Node {
			return &Identifier{Name: "defaultValues"}
		},
	}
}

// UpdateParametersDictToMapRule transforms mlx.Dict[interface{}](map[string]interface{}{...})
// to mlx.Parameters{...} when used as argument to nn.UpdateParameters or invalid parameter label.
// Swift: linear.update(parameters: ["weight": .value(x)])
// Incorrectly generates: nn.UpdateParameters(linear, mlx.Dict[interface{}](map[string]interface{}{...}))
// Should be: nn.UpdateParameters(linear, mlx.Parameters{...})
func UpdateParametersDictToMapRule() Rule {
	return Rule{
		Name: "UpdateParameters Dict to Parameters",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok || len(call.Args) < 2 {
				return false
			}

			// Check if this is nn.UpdateParameters or UpdateParameters
			funcName := getFuncNameFromCall(call)
			// Also check for ParseFuncExpr("nn.UpdateParameters")
			isUpdateParams := false
			if funcName == "nn.UpdateParameters" || funcName == "UpdateParameters" {
				isUpdateParams = true
			} else if sel, ok := call.Fun.(*SelectorExpr); ok {
				if pkg, ok := sel.X.(*Identifier); ok && pkg.Name == "nn" && sel.Sel.Name == "UpdateParameters" {
					isUpdateParams = true
				}
			}

			if isUpdateParams {
				// Check if second argument is mlx.Dict[interface{}](...) OR a map literal
				// Swift: update(parameters: ["key": value]) -> Go: UpdateParameters(..., map[string]interface{}{...})
				// We want to transform that map to mlx.Parameters
				arg := call.Args[1].Value
				if isMlxDictCall(arg) {
					return true
				}
				// Also check for raw CompositeLit (map)
				if _, ok := arg.(*CompositeLit); ok {
					return true
				}
				// Also check for simple map type conversion
				if callExpr, ok := arg.(*CallExpr); ok {
					// map[string]T(...)
					if _, ok := callExpr.Fun.(*MapType); ok {
						return true
					}
				}
			}
			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			arg := call.Args[1].Value

			// Handle mlx.Dict call
			if dictCall, ok := arg.(*CallExpr); ok && isMlxDictCall(arg) {
				if len(dictCall.Args) > 0 {
					mapArg := dictCall.Args[0].Value
					newMap := transformValuesToParameterItems(mapArg)
					if newMap != nil {
						call.Args[1].Value = newMap
					}
				}
				return call
			}

			// Handle raw map literal or conversion
			newMap := transformValuesToParameterItems(arg)
			if newMap != nil {
				call.Args[1].Value = newMap
			}

			return call
		},
	}
}

// isMlxDictCall checks if an expression is a call to mlx.Dict or mlx.NewNestedDictionary
func isMlxDictCall(n Expr) bool {
	call, ok := n.(*CallExpr)
	if !ok {
		return false
	}
	
	funcName := getFuncNameFromCall(call)
	if funcName == "mlx.Dict" || funcName == "mlx.NewNestedDictionary" {
		return true
	}
	
	if gen, ok := call.Fun.(*GenericInstExpr); ok {
		if id, ok := gen.X.(*Identifier); ok {
			return id.Name == "mlx.Dict" || id.Name == "mlx.NewNestedDictionary"
		}
		if sel, ok := gen.X.(*SelectorExpr); ok {
			// Handle mlx.Dict
			if pkg, ok := sel.X.(*Identifier); ok && pkg.Name == "mlx" {
				return sel.Sel.Name == "Dict" || sel.Sel.Name == "NewNestedDictionary"
			}
		}
	}
	return false
}

// transformValuesToParameterItems recurses through a map literal and transforms values
// to be compatible with mlx.Parameters (map[string]*mlx.ParameterItem)
func transformValuesToParameterItems(n Expr) Expr {
	// Unwrap type conversion if present: mlx.Dict(map[...]...)
	// Or map[string]interface{}(...)
	if call, ok := n.(*CallExpr); ok && len(call.Args) > 0 {
		return transformValuesToParameterItems(call.Args[0].Value)
	}

	compLit, ok := n.(*CompositeLit)
	if !ok {
		return nil // Return nil if we can't transform
	}

	// Create new elements matching mlx.Parameters structure
	newElts := make([]Expr, len(compLit.Elts))
	for i, elt := range compLit.Elts {
		kv, ok := elt.(*BinaryExpr)
		if !ok || kv.Op != ":" {
			newElts[i] = elt
			continue
		}
		
		key := kv.Left
		val := kv.Right

		// Transform the value
		if isMlxDictCall(val) {
			// Nested dictionary -> recursively transform to mlx.NewParameterDict(mlx.Parameters{...})
			// First, get the inner map
			if call, ok := val.(*CallExpr); ok && len(call.Args) > 0 {
				innerMap := transformValuesToParameterItems(call.Args[0].Value)
				// Wrap in mlx.NewParameterDict
				val = &CallExpr{
					Fun: &Identifier{Name: "mlx.NewParameterDict"},
					Args: []CallArg{{Value: innerMap}},
				}
			}
		} else if _, ok := val.(*CompositeLit); ok {
             // Nested map literal
             innerMap := transformValuesToParameterItems(val)
             val = &CallExpr{
				Fun: &Identifier{Name: "mlx.NewParameterDict"},
				Args: []CallArg{{Value: innerMap}},
			}
        } else {
			// Leaf value -> ensure it's wrapped in mlx.NewParameterValue if it's an array
			// OR if it's already NewParameterValue/Value, ensure type compatibility
			val = transformLeafParameter(val)
		}

		newElts[i] = &BinaryExpr{
			Left:  key,
			Op:    ":",
			Right: val,
		}
	}

	return &CompositeLit{
		Type: &SelectorExpr{
			X:   &Identifier{Name: "mlx"},
			Sel: &Identifier{Name: "Parameters"},
		},
		Elts: newElts,
	}
}

// transformLeafParameter handles value transformation for leaf nodes
func transformLeafParameter(n Expr) Expr {
	if call, ok := n.(*CallExpr); ok {
		name := getFuncNameFromCall(call)
		if name == "mlx.Value" || name == "mlx.NewParameterValue" {
			// Already correct wrapper, but might need arguments checked
			return &CallExpr{
				Fun: &Identifier{Name: "mlx.NewParameterValue"}, // Enforce NewParameterValue
				Args: call.Args,
			}
		}
		// If it's a NestedItem wrapper, unwrap it if possible or convert
		if name == "mlx.NestedItem" {
			// TODO: Handle if needed
		}
	}
	// Default: if it's a raw value, wrap it
	return &CallExpr{
		Fun: &Identifier{Name: "mlx.NewParameterValue"},
		Args: []CallArg{{Value: n}},
	}
}
