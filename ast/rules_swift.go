package ast

import (
	"strings"
	"unicode"
)

func GetSwiftRules() []Rule {
	return []Rule{
		TupleMemberAccessRule(),
		TupleSwitchRule(),
		OptionalBindingRule(),       // Handle optional binding: if let x = y, condition
		GuardLetRule(),              // Handle guard let x = y else { return }
		DateAPIRule(),               // Handle Date.timeIntervalSinceReferenceDate
		DateSubtractionRule(),       // Handle date - start for duration calculations
		EnumMemberAccessRule(),      // Handle .Stop, .Continue -> ProgressDispositionStop (plain members)
		EnumMemberConstructorRule(), // Handle .EnumCase(...) -> NewEnumCase(...) (members with args)
		ForInEnumeratedRule(),       // Handle for (i, r) in a.enumerated() -> C-style for loop (must run before ForLoopRule)
		ForLoopRule(),
		LockRule(),
		StrideFunctionRule(),    // Handle stride(from:to:by:) -> strideSequenceInt()
		ArrayLiteralIndexRule(), // Handle array[i] on literals -> [i] bracket notation
		ArrayLiteralCountRule(), // Handle .Count() on array literals -> len()
		CollectionIndexRule(),   // Handle .MustIndex(i) on collection variables -> [i]
		CollectionCountRule(),
		StreamImplicitMemberRule(),
		RangeTypeConversionRule(),
		SwiftArrayRangeRule(),
		RangeMapRule(),
		SliceMapRule(),
		ArrayLiteralTypeConversionRule(),
		PrintToFmtPrintfRule(), // Handle print() with interpolation -> fmt.Printf()
		StringInterpolationRule(),
		SwiftSetLiteralRule(),
		SwiftDictionaryRule(),
		ModuleParametersInitRule(),
		NestedItemKindRule(),
		BoolRandomRule(),
		SortedKeysRule(),
		SwiftTypeOfRule(),
		StringDescribingRule(),
		MapIndexRule(),
		ForceUnwrapRule(), // Add ForceUnwrapRule
	}
}

// DateAPIRule transforms Swift Date API to Go time package
// Swift: Date.timeIntervalSinceReferenceDate -> Go: time.Now()
func DateAPIRule() Rule {
	return Rule{
		Name: "Date API",
		Match: func(n Node) bool {
			sel, ok := n.(*SelectorExpr)
			if !ok {
				return false
			}
			// Check for Date.timeIntervalSinceReferenceDate
			if id, ok := sel.X.(*Identifier); ok {
				return id.Name == "Date" && sel.Sel.Name == "timeIntervalSinceReferenceDate"
			}
			return false
		},
		Apply: func(n Node) Node {
			// Transform Date.timeIntervalSinceReferenceDate -> time.Now()
			return &CallExpr{
				Fun: &SelectorExpr{
					X:   &Identifier{Name: "time"},
					Sel: &Identifier{Name: "Now"},
				},
				Args: []CallArg{},
			}
		},
	}
}

// DateSubtractionRule transforms Swift date subtraction to Go duration calculation
// Swift: end - start (where both are Date intervals) -> Go: end.Sub(start).Seconds()
// This rule needs type context to know if operands are time values
func DateSubtractionRule() Rule {
	return Rule{
		Name: "Date Subtraction",
		Match: func(n Node) bool {
			bin, ok := n.(*BinaryExpr)
			if !ok || bin.Op != "-" {
				return false
			}
			// Check if both operands are identifiers that could be time values
			// This is a heuristic - we check if the variable names suggest time values
			leftId, leftOk := bin.Left.(*Identifier)
			rightId, rightOk := bin.Right.(*Identifier)
			if !leftOk || !rightOk {
				return false
			}
			// Heuristic: common time variable names
			timeNames := map[string]bool{
				"start": true, "end": true, "now": true,
				"elapsed": true, "duration": true,
				"startTime": true, "endTime": true,
			}
			return timeNames[leftId.Name] || timeNames[rightId.Name]
		},
		Apply: func(n Node) Node {
			bin := n.(*BinaryExpr)
			// Transform end - start -> end.Sub(start).Seconds()
			return &CallExpr{
				Fun: &SelectorExpr{
					X: &CallExpr{
						Fun: &SelectorExpr{
							X:   bin.Left,
							Sel: &Identifier{Name: "Sub"},
						},
						Args: []CallArg{{Value: bin.Right}},
					},
					Sel: &Identifier{Name: "Seconds"},
				},
				Args: []CallArg{},
			}
		},
	}
}

// EnumMemberAccessRule transforms Swift implicit enum member access to Go enum constants
// Swift: .stop -> Go: ProgressDispositionStop
// Swift: .more -> Go: ProgressDispositionMore
// This handles plain enum members without function calls (for members with args, see EnumMemberConstructorRule)
func EnumMemberAccessRule() Rule {
	// Names handled by DtypeLiteralRule - skip them here
	dtypeNames := map[string]bool{
		"int8": true, "int16": true, "int32": true, "int64": true,
		"uint8": true, "uint16": true, "uint32": true, "uint64": true,
		"float16": true, "float32": true, "float64": true,
		"bfloat16": true, "bool": true, "complex64": true,
		"cpu": true, "gpu": true,
		"noCopy": true, "noCopyIfContiguous": true, "copy": true,
	}
	return Rule{
		Name: "Enum Member Access",
		Match: func(n Node) bool {
			sel, ok := n.(*SelectorExpr)
			if !ok || sel.X != nil {
				return false
			}
			// Skip names that should be handled by DtypeLiteralRule
			if dtypeNames[sel.Sel.Name] {
				return false
			}
			// Selector with nil X means implicit member access (leading dot)
			// Swift enum cases can be lowercase (.stop, .more) or uppercase
			if len(sel.Sel.Name) > 0 {
				firstChar := sel.Sel.Name[0]
				return (firstChar >= 'a' && firstChar <= 'z') || (firstChar >= 'A' && firstChar <= 'Z')
			}
			return false
		},
		Apply: func(n Node) Node {
			sel := n.(*SelectorExpr)
			memberName := sel.Sel.Name

			// Capitalize member name for Go constant
			capitalizedMember := strings.ToUpper(memberName[:1]) + memberName[1:]

			// Transform .stop -> ProgressDispositionStop
			// We need type context to know the enum type (ProgressDisposition).
			// For now, use a heuristic: common enum types + member name
			// This is a placeholder - ideally we'd track the expected type from context.

			// Common patterns:
			// .stop, .more, .continue -> ProgressDisposition
			// .train, .validation, .save -> Progress
			var typeName string
			switch strings.ToLower(memberName) {
			case "stop", "more", "continue":
				typeName = "ProgressDisposition"
			case "train", "validation", "save":
				typeName = "Progress"
			default:
				// Fallback: use member name as type name
				typeName = capitalizedMember
			}

			// Generate: TypeName + MemberName
			constantName := typeName + capitalizedMember
			return &Identifier{Name: constantName}
		},
	}
}

// EnumMemberConstructorRule transforms Swift enum member access with arguments
// Swift: .Train(iteration: 100, loss: 0.5) -> Go: NewProgressTrain(100, 0.5)
// Note: This requires type context to determine the enum type name.
// For now, we use heuristics based on the member name.
func EnumMemberConstructorRule() Rule {
	return Rule{
		Name: "Enum Member Constructor",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			// Check for implicit member pattern: .MemberName(args)
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok || sel.X != nil {
				return false
			}
			// Selector with nil X means implicit member access (leading dot)
			// Member name should start with uppercase (Swift enum case)
			if len(sel.Sel.Name) > 0 {
				firstChar := sel.Sel.Name[0]
				return firstChar >= 'A' && firstChar <= 'Z'
			}
			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)
			memberName := sel.Sel.Name

			// Transform .Train(...) -> NewProgressTrain(...)
			// Note: We need type context to know the enum type (Progress).
			// For now, we just use "New" + memberName as a heuristic.
			// A complete implementation would track the expected type from context.
			constructorName := "New" + memberName

			return &CallExpr{
				Fun:  &Identifier{Name: constructorName},
				Args: call.Args,
			}
		},
	}
}

// OptionalBindingRule transforms Swift optional binding to Go nil checks
// Swift: if let x = y { ... } -> Go: if x := y; x != nil { ... }
// Swift: if let x = y, condition -> Go: if x := y; x != nil && condition { ... }
// Note: This rule is handled by the parser producing IfLetStmt nodes.
// This rule can be used for post-processing if needed.
func OptionalBindingRule() Rule {
	return Rule{
		Name: "Optional Binding",
		Match: func(n Node) bool {
			// IfLetStmt nodes are already created by the parser
			// This rule is a placeholder for any additional transformations
			_, ok := n.(*IfLetStmt)
			return ok
		},
		Apply: func(n Node) Node {
			// The IfLetStmt is already properly structured
			// Code generation will handle converting it to Go's if with nil check
			return n
		},
	}
}

// GuardLetRule transforms Swift guard-let statements
// Swift: guard let x = y else { return } -> Go: x := y; if x == nil { return }
// Note: This rule is handled by the parser producing GuardStmt nodes.
// Code generation will handle converting it to the appropriate Go pattern.
func GuardLetRule() Rule {
	return Rule{
		Name: "Guard Let",
		Match: func(n Node) bool {
			// GuardStmt nodes are already created by the parser
			// This rule is a placeholder for any additional transformations
			_, ok := n.(*GuardStmt)
			return ok
		},
		Apply: func(n Node) Node {
			// The GuardStmt is already properly structured
			// Code generation will handle converting it to Go's pattern
			return n
		},
	}
}

// ForceUnwrapRule transforms Swift's force unwrap operator `!` to Go's pointer dereference `*`.
// Swift: x! -> Go: *x
// IMPORTANT: Does NOT match logical NOT: !(expr) - only postfix force unwrap
func ForceUnwrapRule() Rule {
	return Rule{
		Name: "Force Unwrap",
		Match: func(n Node) bool {
			unary, ok := n.(*UnaryExpr)
			if !ok || unary.Op != "!" {
				return false
			}
			// Don't match logical NOT: !(expr) where X is ParenExpr
			// Force unwrap is postfix: x!, x.y!, f()! - never has ParenExpr as operand
			// Logical NOT is prefix: !x, !(expr) - often has ParenExpr
			_, isParenExpr := unary.X.(*ParenExpr)
			return !isParenExpr
		},
		Apply: func(n Node) Node {
			unary := n.(*UnaryExpr)
			return &UnaryExpr{
				Op: "*",
				X:  unary.X,
			}
		},
	}
}

// inferGoElementType attempts to infer the Go element type of a collection expression
func inferGoElementType(expr Expr) string {
	// Check TypeContext for known element types
	if id, ok := expr.(*Identifier); ok {
		if tc := GetCurrentTypeContext(); tc != nil {
			if elemType := tc.GetElementType(id.Name); elemType != "" {
				return elemType
			}
		}
	}

	// Simple heuristic based on variable names
	if id, ok := expr.(*Identifier); ok {
		name := id.Name
		if strings.Contains(name, "Float") || name == "f" {
			return "float32"
		}
		if strings.Contains(name, "Int") || name == "i" {
			return "int"
		}
		if name == "indexes" || name == "indices" {
			return "any"
		}
	}
	// Default to *mlx.Array as most things are arrays
	return "*mlx.Array"
}

// TupleMemberAccessRule transforms Swift tuple member access (.0, .1, etc.) to Go slice indexing [0], [1], etc.
// Swift: x.shape.0 -> Go: x.Shape()[0]
// Swift: tuple.1 -> Go: tuple[1]
// Uses SliceIndexExpr to ensure bracket notation (not .MustIndex() for MLX arrays)
func TupleMemberAccessRule() Rule {
	return Rule{
		Name: "Tuple Member Access",
		Match: func(n Node) bool {
			sel, ok := n.(*SelectorExpr)
			if !ok || sel.Sel == nil {
				return false
			}
			// Check if the selector is a numeric string (0, 1, 2, etc.)
			name := sel.Sel.Name
			if len(name) == 0 {
				return false
			}
			for _, c := range name {
				if !unicode.IsDigit(c) {
					return false
				}
			}
			return true
		},
		Apply: func(n Node) Node {
			sel := n.(*SelectorExpr)
			// Transform x.0 to x[0] using SliceIndexExpr (not IndexExpr which becomes MustIndex)
			return &SliceIndexExpr{
				X:     sel.X,
				Index: &BasicLit{Kind: "INT", Value: sel.Sel.Name},
			}
		},
	}
}

// TupleSwitchRule transforms Swift tuple switch statements to Go if-else chains.
// Swift: switch (k, v) { case ("a", .value): ... case ("b", .dict): ... default: ... }
// Go: if k == "a" && v == nn.ItemValue { ... } else if k == "b" && v == nn.ItemDictionary { ... } else { ... }
func TupleSwitchRule() Rule {
	return Rule{
		Name: "Tuple Switch to If-Else",
		Match: func(n Node) bool {
			sw, ok := n.(*SwitchStmt)
			if !ok {
				return false
			}
			// Check if Tag is an array literal (tuple)
			if _, ok := sw.Tag.(*ArrayLit); ok {
				return true
			}
			// Also check for ParenExpr with comma-separated values
			if paren, ok := sw.Tag.(*ParenExpr); ok {
				if _, ok := paren.X.(*ArrayLit); ok {
					return true
				}
			}
			return false
		},
		Apply: func(n Node) Node {
			sw := n.(*SwitchStmt)

			// Extract tuple elements from Tag
			var tagElements []Expr
			if arr, ok := sw.Tag.(*ArrayLit); ok {
				tagElements = arr.Elements
			} else if paren, ok := sw.Tag.(*ParenExpr); ok {
				if arr, ok := paren.X.(*ArrayLit); ok {
					tagElements = arr.Elements
				}
			}
			if len(tagElements) == 0 {
				return n
			}

			// Build if-else chain from cases
			var result Stmt
			var lastIf *IfStmt

			for _, cc := range sw.Body {
				if cc.List == nil {
					// Default case - becomes the final else
					if lastIf != nil {
						lastIf.Else = &BlockStmt{List: cc.Body}
					} else {
						// Only default case - just return the body
						return &BlockStmt{List: cc.Body}
					}
					continue
				}

				// Build condition for this case
				// Each case pattern should be an array matching the tuple elements
				var casePattern []Expr
				if len(cc.List) == 1 {
					if arr, ok := cc.List[0].(*ArrayLit); ok {
						casePattern = arr.Elements
					}
				}

				if len(casePattern) != len(tagElements) {
					// Pattern doesn't match tuple length, skip
					continue
				}

				// Build condition: tagElements[0] == casePattern[0] && tagElements[1] == casePattern[1] ...
				var cond Expr
				for i := range tagElements {
					eq := &BinaryExpr{
						Left:  tagElements[i],
						Op:    "==",
						Right: casePattern[i],
					}
					if cond == nil {
						cond = eq
					} else {
						cond = &BinaryExpr{
							Left:  cond,
							Op:    "&&",
							Right: eq,
						}
					}
				}

				ifStmt := &IfStmt{
					Cond: cond,
					Body: &BlockStmt{List: cc.Body},
				}

				if result == nil {
					result = ifStmt
					lastIf = ifStmt
				} else {
					lastIf.Else = ifStmt
					lastIf = ifStmt
				}
			}

			if result == nil {
				return n
			}
			return result
		},
	}
}

// ForInEnumeratedRule transforms Swift's for (i, element) in collection.enumerated() to Go C-style for loop
// Swift: for (i, r) in a.enumerated() { ... }
// Go: for i := 0; i < a.Dim(0); i++ { r := a.MustIndex(i); ... }
func ForInEnumeratedRule() Rule {
	return Rule{
		Name: "For-in Enumerated",
		Match: func(n Node) bool {
			forStmt, ok := n.(*ForStmt)
			if !ok {
				return false
			}
			// Check if In is a call to .enumerated()
			call, ok := forStmt.In.(*CallExpr)
			if !ok {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok {
				return false
			}
			return sel.Sel != nil && sel.Sel.Name == "enumerated"
		},
		Apply: func(n Node) Node {
			forStmt := n.(*ForStmt)
			call := forStmt.In.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)
			arrayExpr := sel.X

			// Parse the tuple pattern (i, r) from Init
			// Init will be something like: TupleExpr or special encoding
			var indexVar, elementVar string

			// Check if Init has __TUPLE__ encoding
			if id, ok := forStmt.Init.(*Identifier); ok && strings.Contains(id.Name, "__TUPLE__") {
				parts := strings.Split(id.Name, "__TUPLE__")
				if len(parts) == 2 {
					indexVar = parts[0]
					elementVar = parts[1]
				}
			}

			// Fallback: try to parse tuple expression
			if indexVar == "" || elementVar == "" {
				// Default variable names
				indexVar = "i"
				elementVar = "item"
			}

			// Create C-style for loop structure
			// We'll use a special marker that the generator recognizes
			// Since generator checks for BasicLit in In, we'll use a different approach:
			// Transform to: for i := 0; i < arrayExpr.Dim(0); i++ { elementVar := arrayExpr.MustIndex(i); ... }

			// Create the loop condition expression: arrayExpr.Dim(0)
			dimCall := &CallExpr{
				Fun: &SelectorExpr{
					X:   arrayExpr,
					Sel: &Identifier{Name: "Dim"},
				},
				Args: []CallArg{{Value: &BasicLit{Kind: "INT", Value: "0"}}},
			}

			// Create element assignment: elementVar := arrayExpr.MustIndex(i)
			indexCall := &CallExpr{
				Fun: &SelectorExpr{
					X:   arrayExpr,
					Sel: &Identifier{Name: "MustIndex"},
				},
				Args: []CallArg{{Value: &Identifier{Name: indexVar}}},
			}

			elementDecl := &VarDecl{
				Tok:   "let", // Use := form
				Name:  &Identifier{Name: elementVar},
				Value: indexCall,
			}

			// Prepend element assignment to body
			newBodyList := append([]Stmt{&DeclStmt{Decl: elementDecl}}, forStmt.Body.List...)

			// Create new ForStmt - generator will recognize this as C-style loop
			// because In is a method call that looks like a size/count
			return &ForStmt{
				Init: &Identifier{Name: indexVar},
				In:   dimCall,
				Body: &BlockStmt{List: newBodyList},
			}
		},
	}
}

// ForLoopRule handles ranges and array iteration
func ForLoopRule() Rule {
	return Rule{
		Name: "For Loop Range",
		Match: func(n Node) bool {
			_, ok := n.(*ForStmt)
			return ok
		},
		Apply: func(n Node) Node {
			f := n.(*ForStmt)

			// Unwrap single-element array wrapper from preprocessor
			// Preprocessor wraps enumerated() collections: for i__TUPLE__r in [a]
			// We need to unwrap [a] to get a
			if arrLit, ok := f.In.(*ArrayLit); ok && len(arrLit.Elements) == 1 {
				f.In = arrLit.Elements[0]
			}

			// Skip if In is already a method call that returns a count/size
			// This prevents re-transformation after ForInEnumeratedRule
			if call, ok := f.In.(*CallExpr); ok {
				if sel, ok := call.Fun.(*SelectorExpr); ok {
					methodName := sel.Sel.Name
					if methodName == "Dim" || methodName == "Count" || methodName == "Len" {
						return f
					}
				}
				// Also skip if it's a makeIntSlice call (output of previous transformation)
				if id, ok := call.Fun.(*Identifier); ok {
					if id.Name == "makeIntSlice" || id.Name == "makeFloatSlice" {
						return f
					}
				}
			}

			// 1. Transform 0..<N (BinaryExpr) to just N for Go 1.22 range over int
			if bin, ok := f.In.(*BinaryExpr); ok && bin.Op == "..<" {
				f.In = bin.Right
				return f
			}

			// 2. TypedArrayLit (e.g., []mlx.Dtype{...}) — Go range works directly
			if _, ok := f.In.(*TypedArrayLit); ok {
				return f
			}

			// 3. Skip transformation for integer literals (range over int in Go 1.22)
			// This handles "for _ in 10000" patterns correctly
			if _, ok := f.In.(*BasicLit); ok {
				return f
			}

			// 4. Transform iteration over *mlx.Array: for x in array { ... }
			// We need to check if f.In is an *mlx.Array.
			// Use inferGoElementType to check the type of f.In
			inputType := inferGoElementType(f.In)
			if inputType == "*mlx.Array" {
				// We need to transform this into a standard Go for loop:
				// for i := 0; i < array.Len(); i++ { x := array.Index(i); ... }
				// However, the current AST structure for ForStmt is designed for "for range",
				// and transforming it to a C-style for loop is complex in this AST.

				// A simpler approach for tests is typically sufficient:
				// Use the iterator helper if available, or just skip if complex.
				// But wait, Go 1.23 ranges over func. MLX arrays don't have iterators.

				// Let's implement a helper "toSlice" transformation?
				// for _, x := range array.Points() { ... } if we have that? NO.

				// Strategy: Transform `for x in arr` to `for i := 0; i < arr.Count(); i++ { x := arr.Index(i); ... }`
				// Since we can't easily change ForStmt struct to C-style loop here (it has Key, Value, In),
				// We will transform `In` to `makeIntSlice(0, arr.Count())` and then inside the body,
				// we prepend `x := arr.Index(key)` (assuming key is the loop var).

				// But ForStmt here is: for Key, Value := range In
				// Swift: for x in arr
				// Go AST: Key=x, Value=nil, In=arr

				// Transform to: for _i := range makeIntSlice(0, arr.Count()) { x := arr.Index(_i); ... }

				arrayExpr := f.In
				loopVar, ok := f.Init.(*Identifier)
				if !ok {
					// f.Init is not a simple identifier (e.g., UnaryExpr), skip transformation
					return f
				}
				// Check for enumerated() pattern: variable name contains __TUPLE__
				// e.g., "i__TUPLE__r" should become i (index) and r (element)
				var indexVarName string
				var elementVarName string
				var isEnumerated bool

				if strings.Contains(loopVar.Name, "__TUPLE__") {
					parts := strings.Split(loopVar.Name, "__TUPLE__")
					if len(parts) == 2 {
						indexVarName = parts[0]
						elementVarName = parts[1]
						isEnumerated = true
					}
				}

				if !isEnumerated {
					indexVarName = "_i"
				}

				// 1. Change loop source to makeIntSlice(0, arr.Count())
				countCall := &CallExpr{
					Fun: &SelectorExpr{X: arrayExpr, Sel: &Identifier{Name: "Count"}},
				}
				makeSliceCall := &CallExpr{
					Fun: &Identifier{Name: "makeIntSlice"},
					Args: []CallArg{
						{Value: &BasicLit{Kind: "INT", Value: "0"}},
						{Value: countCall},
					},
				}
				f.In = makeSliceCall

				// 2. Change loop variables: Key = _enumIdx (temp var for range)
				tempLoopVar := "_enumIdx"
				f.Init = &Identifier{Name: tempLoopVar}

				// 3. Prepend variable declarations to body
				var newDecls []Stmt

				if isEnumerated {
					// For enumerated: create two variables
					// i := _enumIdx
					indexDecl := &VarDecl{
						Tok:   "val_assign", // :=
						Name:  &Identifier{Name: indexVarName},
						Value: &Identifier{Name: tempLoopVar},
					}
					newDecls = append(newDecls, &DeclStmt{Decl: indexDecl})

					// r := arr[i] (using IndexExpr for proper bracket/method notation based on type)
					elementInit := &IndexExpr{
						X:       arrayExpr,
						Indices: []Expr{&Identifier{Name: indexVarName}},
					}
					elementDecl := &VarDecl{
						Tok:   "val_assign", // :=
						Name:  &Identifier{Name: elementVarName},
						Value: elementInit,
					}
					newDecls = append(newDecls, &DeclStmt{Decl: elementDecl})
				} else {
					// For non-enumerated: x := arr[_enumIdx] (using IndexExpr for proper notation)
					itemInit := &IndexExpr{
						X:       arrayExpr,
						Indices: []Expr{&Identifier{Name: tempLoopVar}},
					}
					decl := &VarDecl{
						Tok:   "val_assign", // :=
						Name:  loopVar,
						Value: itemInit,
					}
					newDecls = append(newDecls, &DeclStmt{Decl: decl})
				}

				// Prepend to body
				newBodyList := append(newDecls, f.Body.List...)
				f.Body.List = newBodyList

				return f
			}

			return f
		},
	}
}

// LockRule handles NSLock.withLock
func LockRule() Rule {
	return Rule{
		Name: "NSLock.withLock",
		Match: func(n Node) bool {
			s, ok := n.(*ExprStmt)
			if !ok {
				return false
			}
			call, ok := s.X.(*CallExpr)
			if !ok {
				return false
			}
			if len(call.Args) != 1 {
				return false
			}
			// check closure
			if _, ok := call.Args[0].Value.(*ClosureExpr); !ok {
				return false
			}
			// check name "withLock"
			sel, ok := call.Fun.(*SelectorExpr)
			return ok && sel.Sel.Name == "withLock"
		},
		Apply: func(n Node) Node {
			stmt := n.(*ExprStmt)
			call := stmt.X.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)
			lockObj := sel.X
			closure := call.Args[0].Value.(*ClosureExpr)

			// Create:
			// lockObj.Lock()
			// defer func() { lockObj.Unlock() }()
			// ... body ...

			lockCall := &ExprStmt{X: &CallExpr{
				Fun:  &SelectorExpr{X: lockObj, Sel: &Identifier{Name: "Lock"}},
				Args: []CallArg{},
			}}

			unlockCall := &DeferStmt{Body: &BlockStmt{List: []Stmt{
				&ExprStmt{X: &CallExpr{
					Fun:  &SelectorExpr{X: lockObj, Sel: &Identifier{Name: "Unlock"}},
					Args: []CallArg{},
				}},
			}}}

			var list []Stmt
			list = append(list, lockCall)
			list = append(list, unlockCall)
			list = append(list, closure.Body.List...)

			return &BlockStmt{List: list}
		},
	}
}

// CollectionCountRule transforms dict.count -> len(dict) for Go maps/slices
// Note: This rule does NOT apply to MLX arrays (which have .Count() method)
// It only applies to known collection variables like result, keys, etc.
func CollectionCountRule() Rule {
	// Variable names that are known to be maps/slices/strings (not MLX arrays)
	collectionVars := map[string]bool{
		"result":   true,
		"keys":     true,
		"values":   true,
		"items":    true,
		"list":     true,
		"dict":     true,
		"map":      true,
		"params":   true,
		"p":        true, // common variable for parameters
		"t":        true, // common variable for test modules
		"children": true,
		"unique":   true,
		"v":        true, // common variable name for dictionaries
		"v1":       true, // visitor variables
		"v2":       true,
		"modules":  true, // module reflection results
		"collect":  true, // visit pattern collection variable
		"dtypes":   true, // common array of dtypes
	}

	// Function names that return collections (for chained calls like nn.Items(m).Count())
	collectionFuncs := map[string]bool{
		"Items":               true,
		"ReflectChildren":     true,
		"Children":            true,
		"ReflectLeafModules":  true,
		"ReflectNamedModules": true,
		"Parameters":          true,
		"Modules":             true,
	}

	return Rule{
		Name: "Collection Count",
		Match: func(n Node) bool {
			// Match CallExpr where Fun is x.Count()
			if call, ok := n.(*CallExpr); ok {
				if sel, ok := call.Fun.(*SelectorExpr); ok {
					if sel.Sel.Name == "Count" && len(call.Args) == 0 {
						// Match if X is a known collection variable
						if id, ok := sel.X.(*Identifier); ok {
							return collectionVars[id.Name]
						}
						// Also match chained calls like nn.Items(m).Count() or m.Parameters().Count()
						if innerCall, ok := sel.X.(*CallExpr); ok {
							// Check if it's a qualified call like nn.Items(...)
							if innerSel, ok := innerCall.Fun.(*SelectorExpr); ok {
								return collectionFuncs[innerSel.Sel.Name]
							}
							// Check if it's a simple function call like Items(...)
							if innerID, ok := innerCall.Fun.(*Identifier); ok {
								return collectionFuncs[innerID.Name]
							}
						}
					}
				}
			}
			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)
			// Transform x.Count() -> len(x)
			return &CallExpr{
				Fun:  &Identifier{Name: "len"},
				Args: []CallArg{{Value: sel.X}},
			}
		},
	}
}

// CollectionIndexRule transforms x.MustIndex(i) -> x[i] for known collection variables.
// This complements ArrayLiteralIndexRule which handles literals.
// Note: This rule does NOT apply to MLX arrays (which need .MustIndex() method)
func CollectionIndexRule() Rule {
	// Same variable names as CollectionCountRule
	collectionVars := map[string]bool{
		"result":   true,
		"keys":     true,
		"values":   true,
		"items":    true,
		"list":     true,
		"dict":     true,
		"map":      true,
		"params":   true,
		"children": true,
		"unique":   true,
		"v":        true,
		"modules":  true,
		"collect":  true,
		"dtypes":   true,
	}

	return Rule{
		Name: "Collection Index",
		Match: func(n Node) bool {
			// Match CallExpr where Fun is x.MustIndex(i) or x.Index(i)
			call, ok := n.(*CallExpr)
			if !ok || len(call.Args) != 1 {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok {
				return false
			}
			if sel.Sel.Name != "MustIndex" && sel.Sel.Name != "Index" {
				return false
			}
			// Match if X is a known collection variable
			if id, ok := sel.X.(*Identifier); ok {
				return collectionVars[id.Name]
			}
			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)
			// Transform x.MustIndex(i) -> x[i]
			return &IndexExpr{
				X:       sel.X,
				Indices: []Expr{call.Args[0].Value},
			}
		},
	}
}

// NOTE: DeviceStaticPropertyRule is defined in mlx_rules.go

// StreamImplicitMemberRule transforms implicit stream enum members:
// .cpu -> mlx.CPU
// .gpu -> mlx.GPU
// This handles Swift's implicit member syntax for DeviceType
func StreamImplicitMemberRule() Rule {
	streamProps := map[string]string{
		"cpu": "mlx.CPU",
		"gpu": "mlx.GPU",
	}
	return Rule{
		Name: "Stream Implicit Member",
		Match: func(n Node) bool {
			sel, ok := n.(*SelectorExpr)
			if !ok {
				return false
			}
			// Match implicit member expression (X is nil)
			if sel.X != nil {
				return false
			}
			_, hasMapping := streamProps[sel.Sel.Name]
			return hasMapping
		},
		Apply: func(n Node) Node {
			sel := n.(*SelectorExpr)
			goName := streamProps[sel.Sel.Name]
			return ParseFuncExpr(goName)
		},
	}
}

// RangeTypeConversionRule handles range type conversions: (0 ..< 20).asInt32
// Transforms (0 ..< 20).asInt32 -> mlx.Arange(0, 20, 1, mlx.Int32)
func RangeTypeConversionRule() Rule {
	// Map of Swift type shorthands to mlx types
	typeShorthands := map[string]string{
		"asInt32":   "mlx.Int32",
		"asInt64":   "mlx.Int64",
		"asUInt8":   "mlx.Uint8",
		"asUInt32":  "mlx.Uint32",
		"asFloat32": "mlx.Float32",
		"asFloat64": "mlx.Float64",
	}

	return Rule{
		Name: "Range Type Conversion",
		Match: func(n Node) bool {
			// Match SelectorExpr where X is ParenExpr containing BinaryExpr with ..<
			sel, ok := n.(*SelectorExpr)
			if !ok {
				return false
			}
			if _, hasShorthand := typeShorthands[sel.Sel.Name]; !hasShorthand {
				return false
			}
			// Check if X is a paren with a range expression
			if paren, ok := sel.X.(*ParenExpr); ok {
				if bin, ok := paren.X.(*BinaryExpr); ok {
					return bin.Op == "..<" || bin.Op == "..."
				}
			}
			// Also check for direct range expression (no parens)
			if bin, ok := sel.X.(*BinaryExpr); ok {
				return bin.Op == "..<" || bin.Op == "..."
			}
			return false
		},
		Apply: func(n Node) Node {
			sel := n.(*SelectorExpr)
			mlxType := typeShorthands[sel.Sel.Name]

			// Extract the range expression
			var rangeExpr *BinaryExpr
			if paren, ok := sel.X.(*ParenExpr); ok {
				rangeExpr = paren.X.(*BinaryExpr)
			} else {
				rangeExpr = sel.X.(*BinaryExpr)
			}

			start := rangeExpr.Left
			end := rangeExpr.Right

			// Generate mlx.Arange(start, end, 1, dtype)
			return &CallExpr{
				Fun: ParseFuncExpr("mlx.Arange"),
				Args: []CallArg{
					{Value: start},
					{Value: end},
					{Value: &BasicLit{Kind: "INT", Value: "1"}},
					{Value: ParseFuncExpr(mlxType)},
				},
			}
		},
	}
}

// SwiftArrayRangeRule transforms Swift's Array(0 ..< N) to Go's makeIntSlice(0, N)
// Swift: Array(0 ..< 12) creates [0, 1, 2, ..., 11]
// Go: makeIntSlice(0, 12) is a helper function that does the same
func SwiftArrayRangeRule() Rule {
	return Rule{
		Name: "Swift Array Range Constructor",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			// Check for Array() constructor
			id, ok := call.Fun.(*Identifier)
			if !ok || id.Name != "Array" {
				return false
			}
			// Check if first argument is a range expression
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

			// Transform to makeIntSlice(start, end) helper call
			return &CallExpr{
				Fun: &Identifier{Name: "makeIntSlice"},
				Args: []CallArg{
					{Value: start},
					{Value: end},
				},
			}
		},
	}
}

// RangeMapRule transforms Swift's (0 ..< N).map { closure } to Go's mapArrayRange(0, N, func(i int) *mlx.Array { ... })
// Swift: (0 ..< 3).map { f(x[$0]) } -> Go: mapArrayRange(0, 3, func(i int) *mlx.Array { return f(x.MustIndex(i)) })
// This handles patterns like stacked((0 ..< 3).map { f(x[$0]) }, axis: 0)
func RangeMapRule() Rule {
	return Rule{
		Name: "Range Map",
		Match: func(n Node) bool {
			// Match CallExpr where Fun is SelectorExpr with .map on a range
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			// Check for .map() call
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok {
				return false
			}
			if sel.Sel.Name != "map" && sel.Sel.Name != "Map" {
				return false
			}
			// Check if X is a paren with a range expression
			if paren, ok := sel.X.(*ParenExpr); ok {
				if bin, ok := paren.X.(*BinaryExpr); ok {
					return bin.Op == "..<" || bin.Op == "..."
				}
			}
			// Also check for direct range expression (no parens)
			if bin, ok := sel.X.(*BinaryExpr); ok {
				return bin.Op == "..<" || bin.Op == "..."
			}
			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)

			// Extract the range expression
			var rangeExpr *BinaryExpr
			if paren, ok := sel.X.(*ParenExpr); ok {
				rangeExpr = paren.X.(*BinaryExpr)
			} else {
				rangeExpr = sel.X.(*BinaryExpr)
			}

			start := rangeExpr.Left
			end := rangeExpr.Right

			// Get the closure from the call arguments
			// Swift closures can be trailing or inside parens
			var closureBody Expr
			var closureParamName string // Named param like "i" in { i in ... }
			if len(call.Args) > 0 {
				// Closure is a regular argument
				if closure, ok := call.Args[0].Value.(*ClosureExpr); ok {
					// Check for named parameter
					if len(closure.Params) > 0 {
						closureParamName = closure.Params[0].Name
					}
					if len(closure.Body.List) > 0 {
						if exprStmt, ok := closure.Body.List[0].(*ExprStmt); ok {
							closureBody = exprStmt.X
						}
					}
				} else if funcLit, ok := call.Args[0].Value.(*FuncLit); ok {
					// Check for named parameter
					if len(funcLit.Params) > 0 && funcLit.Params[0] != nil {
						closureParamName = funcLit.Params[0].Name
					}
					if len(funcLit.Body.List) > 0 {
						if exprStmt, ok := funcLit.Body.List[0].(*ExprStmt); ok {
							closureBody = exprStmt.X
						}
					}
				} else {
					// The argument itself might be the body expression
					closureBody = call.Args[0].Value
				}
			}

			if closureBody == nil {
				// Can't transform without a closure body, return as-is
				return n
			}

			// Create the Go func literal with explicit int parameter
			// Replace closure param ($0 or named param) with i in the closure body
			var transformedBody Node
			if closureParamName != "" && closureParamName != "i" {
				// Named param like { j in ... } -> replace j with i
				transformedBody = replaceClosureParam(closureBody, closureParamName, "i")
			} else if closureParamName == "i" {
				// Already named i, no replacement needed
				transformedBody = closureBody
			} else {
				// Anonymous $0 param
				transformedBody = replaceClosureParam(closureBody, "$0", "i")
			}

			funcLit := &TypedFuncLit{
				Params:     []FuncParam{{Name: "i", Type: "int"}},
				ReturnType: "*mlx.Array",
				Body: &BlockStmt{
					List: []Stmt{
						&ReturnStmt{Results: []Expr{transformedBody.(Expr)}},
					},
				},
			}

			// Transform to mapArrayRange(start, end, func(i int) *mlx.Array { ... })
			return &CallExpr{
				Fun: &Identifier{Name: "mapArrayRange"},
				Args: []CallArg{
					{Value: start},
					{Value: end},
					{Value: funcLit},
				},
			}
		},
	}
}

// replaceClosureParam replaces Swift closure parameter ($0) with a named parameter
func replaceClosureParam(n Node, from, to string) Node {
	if n == nil {
		return nil
	}

	switch v := n.(type) {
	case *Identifier:
		if v.Name == from {
			return &Identifier{Name: to}
		}
		return v
	case *BasicLit:
		return v
	case *BinaryExpr:
		return &BinaryExpr{
			Left:  replaceClosureParam(v.Left, from, to).(Expr),
			Op:    v.Op,
			Right: replaceClosureParam(v.Right, from, to).(Expr),
		}
	case *UnaryExpr:
		return &UnaryExpr{
			Op: v.Op,
			X:  replaceClosureParam(v.X, from, to).(Expr),
		}
	case *ParenExpr:
		return &ParenExpr{
			X: replaceClosureParam(v.X, from, to).(Expr),
		}
	case *CallExpr:
		newArgs := make([]CallArg, len(v.Args))
		for i, arg := range v.Args {
			newArgs[i] = CallArg{
				Label: arg.Label,
				Value: replaceClosureParam(arg.Value, from, to).(Expr),
			}
		}
		return &CallExpr{
			Fun:  replaceClosureParam(v.Fun, from, to).(Expr),
			Args: newArgs,
		}
	case *SelectorExpr:
		if v.X != nil {
			return &SelectorExpr{
				X:   replaceClosureParam(v.X, from, to).(Expr),
				Sel: v.Sel,
			}
		}
		return v
	case *IndexExpr:
		newIndices := make([]Expr, len(v.Indices))
		for i, idx := range v.Indices {
			newIndices[i] = replaceClosureParam(idx, from, to).(Expr)
		}
		return &IndexExpr{
			X:       replaceClosureParam(v.X, from, to).(Expr),
			Indices: newIndices,
		}
	case *ArrayLit:
		newElems := make([]Expr, len(v.Elements))
		for i, elem := range v.Elements {
			newElems[i] = replaceClosureParam(elem, from, to).(Expr)
		}
		return &ArrayLit{Elements: newElems}
	case *BlockStmt:
		newList := make([]Stmt, len(v.List))
		for i, stmt := range v.List {
			newList[i] = replaceClosureParam(stmt, from, to).(Stmt)
		}
		return &BlockStmt{List: newList}
	case *ExprStmt:
		return &ExprStmt{X: replaceClosureParam(v.X, from, to).(Expr)}
	case *ReturnStmt:
		newResults := make([]Expr, len(v.Results))
		for i, r := range v.Results {
			newResults[i] = replaceClosureParam(r, from, to).(Expr)
		}
		return &ReturnStmt{Results: newResults}
	default:
		return n
	}
}

// SliceMapRule transforms Swift's slice.map { closure } to Go's MapSlice(slice, func(x *mlx.Array) *mlx.Array { ... })
// Swift: slice.map { $0 + 1 } -> Go: MapSlice(slice, func(x *mlx.Array) *mlx.Array { return mlx.Add(x, mlx.NewScalar(1)) })
// This handles patterns like n.flattenedValues().map { $0 + 1 }
// Note: Only handles simple closures with $0 parameter. Complex closures need manual translation.
func SliceMapRule() Rule {
	return Rule{
		Name: "Slice Map",
		Match: func(n Node) bool {
			// Match CallExpr where Fun is SelectorExpr with .map (NOT on a range)
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			// Check for .map() or .Map() call
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok {
				return false
			}
			if sel.Sel.Name != "map" && sel.Sel.Name != "Map" {
				return false
			}
			// Exclude ranges - those are handled by RangeMapRule
			if paren, ok := sel.X.(*ParenExpr); ok {
				if bin, ok := paren.X.(*BinaryExpr); ok {
					if bin.Op == "..<" || bin.Op == "..." {
						return false
					}
				}
			}
			if bin, ok := sel.X.(*BinaryExpr); ok {
				if bin.Op == "..<" || bin.Op == "..." {
					return false
				}
			}
			// Must have a closure argument
			if len(call.Args) == 0 {
				return false
			}
			// Check if the argument is a closure or func literal
			_, isClosureExpr := call.Args[0].Value.(*ClosureExpr)
			_, isFuncLit := call.Args[0].Value.(*FuncLit)
			return isClosureExpr || isFuncLit
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)

			// Extract the slice expression (the receiver)
			sliceExpr := sel.X

			// Get the closure body
			var closureBody Expr
			if closure, ok := call.Args[0].Value.(*ClosureExpr); ok {
				if len(closure.Body.List) > 0 {
					if exprStmt, ok := closure.Body.List[0].(*ExprStmt); ok {
						closureBody = exprStmt.X
					}
				}
			} else if funcLit, ok := call.Args[0].Value.(*FuncLit); ok {
				if len(funcLit.Body.List) > 0 {
					if exprStmt, ok := funcLit.Body.List[0].(*ExprStmt); ok {
						closureBody = exprStmt.X
					}
				}
			}

			if closureBody == nil {
				// Can't transform without a closure body, return as-is
				return n
			}

			// Replace $0 with x in the closure body
			transformedBody := replaceClosureParam(closureBody, "$0", "x")

			// Infer element type of the collection
			elemType := inferGoElementType(sliceExpr)

			// Infer return type from body
			returnType := inferReturnType(transformedBody.(Expr))
			if returnType == "" {
				returnType = elemType // Fallback to same type
			}

			// Create the Go func literal
			funcLit := &TypedFuncLit{
				Params:     []FuncParam{{Name: "x", Type: elemType}},
				ReturnType: returnType,
				Body: &BlockStmt{
					List: []Stmt{
						&ReturnStmt{Results: []Expr{transformedBody.(Expr)}},
					},
				},
			}

			// Transform to MapSlice(slice, func(x T) T { ... })
			return &CallExpr{
				Fun: &Identifier{Name: "MapSlice"},
				Args: []CallArg{
					{Value: sliceExpr},
					{Value: funcLit},
				},
			}
		},
	}
}

// ArrayLiteralTypeConversionRule handles array literal type conversions: [0, 1, 2].asInt32
// Transforms [0, 1, 2].asInt32 -> mlx.NewArray([]int32{0, 1, 2})
func ArrayLiteralTypeConversionRule() Rule {
	// Map of Swift type shorthands to Go types
	typeShorthands := map[string]string{
		"asInt32":   "int32",
		"asInt64":   "int64",
		"asUInt8":   "uint8",
		"asUInt32":  "uint32",
		"asFloat32": "float32",
		"asFloat64": "float64",
	}

	return Rule{
		Name: "Array Literal Type Conversion",
		Match: func(n Node) bool {
			sel, ok := n.(*SelectorExpr)
			if !ok {
				return false
			}
			if _, hasShorthand := typeShorthands[sel.Sel.Name]; !hasShorthand {
				return false
			}
			// Check if X is an array literal
			_, isArray := sel.X.(*ArrayLit)
			return isArray
		},
		Apply: func(n Node) Node {
			sel := n.(*SelectorExpr)
			goType := typeShorthands[sel.Sel.Name]
			arr := sel.X.(*ArrayLit)

			// Create typed array literal with explicit Go type
			typedArr := &TypedArrayLit{
				Type:     goType,
				Elements: arr.Elements,
			}

			// Wrap in mlx.NewArray
			return &CallExpr{
				Fun:  ParseFuncExpr("mlx.NewArray"),
				Args: []CallArg{{Value: typedArr}},
			}
		},
	}
}

// PrintToFmtPrintfRule converts Swift print() to Go fmt.Printf()
// Swift: print("URL: \(url)") -> Go: fmt.Printf("URL: %v\n", url)
func PrintToFmtPrintfRule() Rule {
	return Rule{
		Name: "Print to fmt.Printf",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok || len(call.Args) != 1 {
				return false
			}
			// Check if function is "print"
			if id, ok := call.Fun.(*Identifier); ok && id.Name == "print" {
				// Check if argument is a string literal
				if lit, ok := call.Args[0].Value.(*BasicLit); ok && lit.Kind == "STRING" {
					return true
				}
			}
			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			lit := call.Args[0].Value.(*BasicLit)

			// Extract interpolated variables and convert format string
			var vars []Expr
			formatStr := ReplaceSwiftInterpolations(lit.Value, func(content string) string {
				// Add the variable/expression to the args list
				vars = append(vars, &Identifier{Name: content})
				return "%v"
			})

			// Add newline at the end if not present
			if !strings.HasSuffix(formatStr, `\n"`) && !strings.HasSuffix(formatStr, "\n\"") {
				// Remove closing quote, add \n, add closing quote
				if strings.HasSuffix(formatStr, `"`) {
					formatStr = formatStr[:len(formatStr)-1] + `\n"`
				}
			}

			// Create fmt.Printf call
			args := []CallArg{{Value: &BasicLit{Kind: "STRING", Value: formatStr}}}
			for _, v := range vars {
				args = append(args, CallArg{Value: v})
			}

			return &CallExpr{
				Fun:  &SelectorExpr{X: &Identifier{Name: "fmt"}, Sel: &Identifier{Name: "Printf"}},
				Args: args,
			}
		},
	}
}

// StringInterpolationRule converts Swift string interpolation \(var) to Go format
// For simplicity, we replace \(var) with the literal text "<var>" to avoid compile errors
// Now properly handles nested parentheses like \(expr.formatted())
func StringInterpolationRule() Rule {
	return Rule{
		Name: "String Interpolation",
		Match: func(n Node) bool {
			lit, ok := n.(*BasicLit)
			if !ok || lit.Kind != "STRING" {
				return false
			}
			// Check if string contains Swift interpolation \(
			return strings.Contains(lit.Value, `\(`)
		},
		Apply: func(n Node) Node {
			lit := n.(*BasicLit)
			// Replace \(var) with <var> to make it valid Go
			// This preserves the intent while avoiding escape sequence errors
			// Use ReplaceSwiftInterpolations to properly handle nested parens
			newValue := ReplaceSwiftInterpolations(lit.Value, func(content string) string {
				return "<" + content + ">"
			})
			return &BasicLit{Kind: "STRING", Value: newValue}
		},
	}
}

// SwiftSetLiteralRule transforms Swift Set([...]) to Go mlx.NewSet(...)
// Swift: Set(["a", "b", "c"])
// Go: mlx.NewSet("a", "b", "c")
// Swift: Set(v.keys)
// Go: mlx.NewSet(slices.Collect(maps.Keys(v))...)
func SwiftSetLiteralRule() Rule {
	return Rule{
		Name: "Swift Set literal",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok || len(call.Args) != 1 {
				return false
			}
			if id, ok := call.Fun.(*Identifier); ok {
				return id.Name == "Set"
			}
			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			arg := call.Args[0].Value

			// Check if argument is an array literal
			if arr, ok := arg.(*ArrayLit); ok {
				// Set(["a", "b"]) -> mlx.NewSet("a", "b")
				args := make([]CallArg, len(arr.Elements))
				for i, elem := range arr.Elements {
					args[i] = CallArg{Value: elem}
				}
				return &CallExpr{
					Fun:  &SelectorExpr{X: &Identifier{Name: "mlx"}, Sel: &Identifier{Name: "NewSet"}},
					Args: args,
				}
			}

			// Check if argument is a TypedArrayLit
			if arr, ok := arg.(*TypedArrayLit); ok {
				args := make([]CallArg, len(arr.Elements))
				for i, elem := range arr.Elements {
					args[i] = CallArg{Value: elem}
				}
				return &CallExpr{
					Fun:  &SelectorExpr{X: &Identifier{Name: "mlx"}, Sel: &Identifier{Name: "NewSet"}},
					Args: args,
				}
			}

			// Check if argument is a selector like v.keys
			if sel, ok := arg.(*SelectorExpr); ok {
				if sel.Sel.Name == "keys" || sel.Sel.Name == "Keys" {
					// Check if receiver is likely NestedDictionary (heuristic)
					isNested := false
					if id, ok := sel.X.(*Identifier); ok {
						name := id.Name
						if name == "n" || name == "d1" || name == "d2" || name == "n2" || strings.HasPrefix(name, "nested") {
							isNested = true
						}
					}

					if isNested {
						// NestedDictionary.Keys() -> mlx.NewSet(n.Keys()...)
						return &CallExpr{
							Fun: &SelectorExpr{X: &Identifier{Name: "mlx"}, Sel: &Identifier{Name: "NewSet"}},
							Args: []CallArg{
								{
									Value: &CallExpr{
										Fun:  &SelectorExpr{X: sel.X, Sel: &Identifier{Name: "Keys"}},
										Args: nil,
									},
									Variadic: true,
								},
							},
						}
					}

					// Set(v.keys) -> mlx.NewSet(slices.Collect(maps.Keys(v))...)
					return &CallExpr{
						Fun: &SelectorExpr{X: &Identifier{Name: "mlx"}, Sel: &Identifier{Name: "NewSet"}},
						Args: []CallArg{
							{
								Value: &CallExpr{
									Fun: &SelectorExpr{X: &Identifier{Name: "slices"}, Sel: &Identifier{Name: "Collect"}},
									Args: []CallArg{{
										Value: &CallExpr{
											Fun:  &SelectorExpr{X: &Identifier{Name: "maps"}, Sel: &Identifier{Name: "Keys"}},
											Args: []CallArg{{Value: sel.X}},
										},
									}},
								},
								Variadic: true,
							},
						},
					}
				}
			}

			// Generic case: Set(expr) -> mlx.NewSet(expr...)
			return &CallExpr{
				Fun:  &SelectorExpr{X: &Identifier{Name: "mlx"}, Sel: &Identifier{Name: "NewSet"}},
				Args: []CallArg{{Value: arg, Variadic: true}},
			}
		},
	}
}

// SwiftDictionaryRule transforms Swift Dictionary(uniqueKeysWithValues: ...) to Go.
// If the argument is x.flattened() where x is a module reflection result (already a map),
// we just use x directly. Otherwise we use mapFromPairs.
// Swift: Dictionary(uniqueKeysWithValues: modules.flattened())
// Go: modules (when modules is from nn.Reflect*)
func SwiftDictionaryRule() Rule {
	return Rule{
		Name: "Swift Dictionary constructor",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			if id, ok := call.Fun.(*Identifier); ok {
				if id.Name == "Dictionary" {
					// Check for uniqueKeysWithValues: label
					for _, arg := range call.Args {
						if arg.Label == "uniqueKeysWithValues" {
							return true
						}
					}
				}
			}
			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			// Find the uniqueKeysWithValues argument
			for _, arg := range call.Args {
				if arg.Label == "uniqueKeysWithValues" {
					// Check if argument is x.flattened() - if so, just use x
					// since module reflection functions already return maps
					if flattenCall, ok := arg.Value.(*CallExpr); ok {
						if sel, ok := flattenCall.Fun.(*SelectorExpr); ok {
							if sel.Sel != nil && (sel.Sel.Name == "flattened" || sel.Sel.Name == "MustFlattened" || sel.Sel.Name == "Flattened") {
								// Just return the receiver (x from x.flattened())
								return sel.X
							}
						}
					}
					return &CallExpr{
						Fun:  &Identifier{Name: "mapFromPairs"},
						Args: []CallArg{{Value: arg.Value}},
					}
				}
			}
			return call
		},
	}
}

// ModuleParametersInitRule removes redundant .init() wrappers from parameter construction.
// Swift: .init(item: .dictionary([...])) - the .init() is just calling the ModuleParameters initializer
// Go: mlx.Dict(...) - we just need the inner dictionary, not a wrapper
// This handles the ModuleParameters constructor pattern used in module.update() tests.
func ModuleParametersInitRule() Rule {
	return Rule{
		Name: "ModuleParameters Init",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}

			// Safety check: Don't match if arguments look like Slice constructor
			// This must be checked before generic .init match
			for _, arg := range call.Args {
				if arg.Label == "start" || arg.Label == "end" || arg.Label == "stride" {
					return false
				}
			}

			// Match .init(...) - implicit member call (SelectorExpr with nil X)
			if sel, ok := call.Fun.(*SelectorExpr); ok && sel.X == nil && sel.Sel.Name == "init" {
				return true
			}
			funcName := getFuncName(call.Fun)
			return funcName == "mlx.Init" || funcName == "Init"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			var result Expr
			// If there's an "item:" labeled argument, use its value
			for _, arg := range call.Args {
				if arg.Label == "item" {
					result = arg.Value
					break
				}
			}
			if result == nil {
				// If there's exactly one argument, unwrap and return it directly
				if len(call.Args) == 1 {
					result = call.Args[0].Value
				} else {
					// Empty .init() or multiple args - return nil/empty map
					return &CallExpr{
						Fun:  ParseFuncExpr("mlx.Parameters"),
						Args: nil,
					}
				}
			}
			// After extracting the inner node, apply the NestedItemDictionary/Array/Value rules
			// since the inner node won't be re-visited at the top level
			if innerCall, ok := result.(*CallExpr); ok {
				if sel, ok := innerCall.Fun.(*SelectorExpr); ok && sel.X == nil && sel.Sel != nil {
					switch sel.Sel.Name {
					case "dictionary":
						if len(innerCall.Args) > 0 {
							return &CallExpr{
								Fun: &GenericInstExpr{
									X:        &Identifier{Name: "mlx.Dict"},
									TypeArgs: []Expr{&Identifier{Name: "interface{}"}},
								},
								Args: innerCall.Args,
							}
						}
					case "array":
						if len(innerCall.Args) > 0 {
							return &CallExpr{
								Fun:  &Identifier{Name: "mlx.NestedArray"},
								Args: innerCall.Args,
							}
						}
					case "value":
						if len(innerCall.Args) > 0 {
							return &CallExpr{
								Fun:  &Identifier{Name: "mlx.NewParameterValue"},
								Args: innerCall.Args,
							}
						}
					}
				}
			}
			return result
		},
	}
}

// NestedItemKindRule transforms Swift implicit NestedDictionary/ModuleItem enum cases to Go constants.
// Swift: .dictionary, .value, .array, .none -> Go: nn.ItemDictionary, nn.ItemValue, nn.ItemArray, nn.ItemNone
// These appear in pattern matching for module traversal tests.
func NestedItemKindRule() Rule {
	kindMap := map[string]string{
		"dictionary": "nn.ItemDictionary",
		"value":      "nn.ItemValue",
		"array":      "nn.ItemArray",
		"none":       "nn.ItemNone",
	}

	return Rule{
		Name: "Nested Item Kind",
		Match: func(n Node) bool {
			sel, ok := n.(*SelectorExpr)
			if !ok || sel.Sel == nil {
				return false
			}
			// Check for implicit member (no receiver, just .name)
			if sel.X != nil {
				return false
			}
			_, hasMapping := kindMap[sel.Sel.Name]
			return hasMapping
		},
		Apply: func(n Node) Node {
			sel := n.(*SelectorExpr)
			goName := kindMap[sel.Sel.Name]
			return ParseFuncExpr(goName)
		},
	}
}

// BoolRandomRule transforms Swift Bool.random() to Go rand.Intn(2) == 1.
// Swift: let b = Bool.random()
// Go: b := rand.Intn(2) == 1
func BoolRandomRule() Rule {
	return Rule{
		Name: "Bool.random",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok || len(call.Args) != 0 {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok {
				return false
			}
			if sel.Sel.Name != "random" && sel.Sel.Name != "Random" {
				return false
			}
			// Check if receiver is Bool
			id, ok := sel.X.(*Identifier)
			return ok && id.Name == "Bool"
		},
		Apply: func(n Node) Node {
			// rand.Intn(2) == 1
			return &BinaryExpr{
				Left: &CallExpr{
					Fun:  &SelectorExpr{X: &Identifier{Name: "rand"}, Sel: &Identifier{Name: "Intn"}},
					Args: []CallArg{{Value: &BasicLit{Kind: "INT", Value: "2"}}},
				},
				Op:    "==",
				Right: &BasicLit{Kind: "INT", Value: "1"},
			}
		},
	}
}

// SortedKeysRule transforms Swift's map.keys.sorted() to Go's slices.Sorted(maps.Keys(map)).
// Swift: loadedArrays.keys.sorted() -> Go: slices.Sorted(maps.Keys(loadedArrays))
// This is commonly used to compare map keys in a deterministic order.
func SortedKeysRule() Rule {
	return Rule{
		Name: "Sorted Keys",
		Match: func(n Node) bool {
			// Match CallExpr where Fun is SelectorExpr with .sorted() or .Sorted()
			call, ok := n.(*CallExpr)
			if !ok || len(call.Args) != 0 {
				return false
			}
			// Check for .sorted() call
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok || sel.Sel == nil {
				return false
			}
			if sel.Sel.Name != "sorted" && sel.Sel.Name != "Sorted" {
				return false
			}
			// Check if the receiver is .keys or .Keys
			keySel, ok := sel.X.(*SelectorExpr)
			if !ok || keySel.Sel == nil {
				return false
			}
			return keySel.Sel.Name == "keys" || keySel.Sel.Name == "Keys"
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)
			keySel := sel.X.(*SelectorExpr)
			mapExpr := keySel.X

			// Transform to slices.Sorted(maps.Keys(mapExpr))
			return &CallExpr{
				Fun: &SelectorExpr{
					X:   &Identifier{Name: "slices"},
					Sel: &Identifier{Name: "Sorted"},
				},
				Args: []CallArg{
					{
						Value: &CallExpr{
							Fun: &SelectorExpr{
								X:   &Identifier{Name: "maps"},
								Sel: &Identifier{Name: "Keys"},
							},
							Args: []CallArg{{Value: mapExpr}},
						},
					},
				},
			}
		},
	}
}

// SwiftTypeOfRule transforms Swift's type(of: x) to Go's fmt.Sprintf("%T", x)
// Swift: type(of: m) returns the dynamic type of m
// Go: fmt.Sprintf("%T", m) does the same
// Note: The parser may strip the "of:" label, so we match type(x) with any single arg
func SwiftTypeOfRule() Rule {
	return Rule{
		Name: "Swift type(of:) to Go fmt.Sprintf",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			// Check for type() function call - note: "type" is a Go keyword
			// but in Swift AST it comes through as an identifier
			id, ok := call.Fun.(*Identifier)
			if !ok || id.Name != "type" {
				return false
			}
			// Match type(x) with single argument (label may or may not be present)
			return len(call.Args) == 1
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			arg := call.Args[0].Value
			// Transform to fmt.Sprintf("%T", arg)
			return &CallExpr{
				Fun: &SelectorExpr{
					X:   &Identifier{Name: "fmt"},
					Sel: &Identifier{Name: "Sprintf"},
				},
				Args: []CallArg{
					{Value: &BasicLit{Kind: "STRING", Value: `"%T"`}},
					{Value: arg},
				},
			}
		},
	}
}

// StringDescribingRule transforms Swift's String(describing: x) to appropriate Go.
// Special case: String(describing: type(of: m)) -> getTypeName(m)
// General case: String(describing: x) -> fmt.Sprint(x)
func StringDescribingRule() Rule {
	return Rule{
		Name: "Swift String(describing:) to Go",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			// Check for String() function call
			id, ok := call.Fun.(*Identifier)
			if !ok || id.Name != "String" {
				return false
			}
			// Match String(describing: x) with single argument (may have label or not)
			return len(call.Args) == 1
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			arg := call.Args[0].Value

			// Special case: String(describing: type(of: m)) -> getTypeName(m)
			// Detect BEFORE SwiftTypeOfRule runs: type(of: m) is still a CallExpr with Fun="type"
			if innerCall, ok := arg.(*CallExpr); ok {
				if id, ok := innerCall.Fun.(*Identifier); ok && id.Name == "type" {
					// This is type(of: m) - extract m and use getTypeName
					if len(innerCall.Args) >= 1 {
						return &CallExpr{
							Fun:  &Identifier{Name: "getTypeName"},
							Args: []CallArg{{Value: innerCall.Args[0].Value}},
						}
					}
				}
			}

			// General case: transform to fmt.Sprint(arg)
			return &CallExpr{
				Fun: &SelectorExpr{
					X:   &Identifier{Name: "fmt"},
					Sel: &Identifier{Name: "Sprint"},
				},
				Args: []CallArg{
					{Value: arg},
				},
			}
		},
	}
}

// MapIndexRule transforms Swift dictionary subscripting to Go map indexing.
// Swift: dict["key"] -> Go: dict["key"] (not dict.MustIndex("key"))
// This is needed because the default subscript handling treats all subscripts as MustIndex.
func MapIndexRule() Rule {
	return Rule{
		Name: "Map Index",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			// Check for .MustIndex method call
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok || sel.Sel.Name != "MustIndex" {
				return false
			}
			// Check that it's called on a simple identifier (map variable)
			// and with a string literal argument - this suggests it's a map access
			if _, ok := sel.X.(*Identifier); !ok {
				return false
			}
			if len(call.Args) != 1 {
				return false
			}
			// Check if argument is a string literal
			if lit, ok := call.Args[0].Value.(*BasicLit); ok {
				return lit.Kind == "STRING"
			}
			return false
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)
			// Transform x.MustIndex("key") -> x["key"]
			// Use SliceIndexExpr to get bracket notation (not IndexExpr which becomes MustIndex)
			return &SliceIndexExpr{
				X:     sel.X,
				Index: call.Args[0].Value,
			}
		},
	}
}

// DictSubscriptToSliceIndexRule transforms dictionary subscript to SliceIndexExpr.
// Swift: dict["key"] -> AST: IndexExpr{X: dict, Indices: ["key"]}
// This rule runs before code generation to transform to SliceIndexExpr which generates
// bracket notation directly, instead of letting gen.go turn IndexExpr into .MustIndex().
func DictSubscriptToSliceIndexRule() Rule {
	return Rule{
		Name: "Dict Subscript to SliceIndex",
		Match: func(n Node) bool {
			idx, ok := n.(*IndexExpr)
			if !ok || len(idx.Indices) != 1 {
				return false
			}
			// Check if the index is a string literal (dictionary key)
			if lit, ok := idx.Indices[0].(*BasicLit); ok {
				return lit.Kind == "STRING"
			}
			return false
		},
		Apply: func(n Node) Node {
			idx := n.(*IndexExpr)
			// Transform IndexExpr to SliceIndexExpr for bracket notation
			return &SliceIndexExpr{
				X:     idx.X,
				Index: idx.Indices[0],
			}
		},
	}
}

// StrideFunctionRule transforms Swift's stride(from:to:by:) to Go's strideSequenceInt().
// Swift: stride(0, 10, 2) -> Go: strideSequenceInt(0, 10, 2)
// Note: The generator defines strideSequenceInt, strideSequenceFloat32 helpers.
func StrideFunctionRule() Rule {
	return Rule{
		Name: "Swift stride() to Go strideSequenceInt()",
		Match: func(n Node) bool {
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			// Check for stride() function call
			id, ok := call.Fun.(*Identifier)
			if !ok || id.Name != "stride" {
				return false
			}
			// Match stride(from, to, by) with three arguments
			return len(call.Args) == 3
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			// Transform to strideSequenceInt(from, to, by)
			return &CallExpr{
				Fun:  &Identifier{Name: "strideSequenceInt"},
				Args: call.Args,
			}
		},
	}
}

// ArrayLiteralCountRule transforms .Count() on array literals/composite literals to len().
// Swift: []int{1, 2, 3}.count -> Go: len([]int{1, 2, 3})
// This complements CollectionCountRule which only handles named variables.
func ArrayLiteralCountRule() Rule {
	return Rule{
		Name: "Array Literal Count to len()",
		Match: func(n Node) bool {
			// Match CallExpr where Fun is x.Count()
			call, ok := n.(*CallExpr)
			if !ok {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok || sel.Sel.Name != "Count" || len(call.Args) != 0 {
				return false
			}
			// Check if X is an ArrayLit, TypedArrayLit, or makeIntSlice call
			switch sel.X.(type) {
			case *ArrayLit, *TypedArrayLit:
				return true
			case *CallExpr:
				// Check for makeIntSlice() call
				if innerCall, ok := sel.X.(*CallExpr); ok {
					if id, ok := innerCall.Fun.(*Identifier); ok {
						return id.Name == "makeIntSlice" || id.Name == "makeFloatSlice"
					}
				}
				return false
			default:
				return false
			}
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)
			// Transform x.Count() -> len(x)
			return &CallExpr{
				Fun:  &Identifier{Name: "len"},
				Args: []CallArg{{Value: sel.X}},
			}
		},
	}
}

// ArrayLiteralIndexRule transforms .Index(i) on array literals to bracket notation [i].
// Swift: []int{1, 2, 3}[0] parsed as .Index(0) -> Go: []int{1, 2, 3}[0]
// This ensures array literal indexing uses bracket notation instead of .Index() method.
func ArrayLiteralIndexRule() Rule {
	return Rule{
		Name: "Array Literal Index to bracket notation",
		Match: func(n Node) bool {
			// Match CallExpr where Fun is x.Index(i)
			call, ok := n.(*CallExpr)
			if !ok || len(call.Args) != 1 {
				return false
			}
			sel, ok := call.Fun.(*SelectorExpr)
			if !ok || sel.Sel.Name != "Index" {
				return false
			}
			// Check if X is an ArrayLit, TypedArrayLit, or makeIntSlice call
			switch sel.X.(type) {
			case *ArrayLit, *TypedArrayLit:
				return true
			case *CallExpr:
				// Check for makeIntSlice() call
				if innerCall, ok := sel.X.(*CallExpr); ok {
					if id, ok := innerCall.Fun.(*Identifier); ok {
						return id.Name == "makeIntSlice" || id.Name == "makeFloatSlice"
					}
				}
				return false
			default:
				return false
			}
		},
		Apply: func(n Node) Node {
			call := n.(*CallExpr)
			sel := call.Fun.(*SelectorExpr)
			// Transform x.Index(i) -> x[i]
			return &IndexExpr{
				X:       sel.X,
				Indices: []Expr{call.Args[0].Value},
			}
		},
	}
}
