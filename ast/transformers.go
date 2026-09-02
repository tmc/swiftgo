package ast

import (
	"regexp"
)

// swiftInterpolationRegex matches Swift string interpolation \(...)
// Note: This simple regex can't handle nested parens. Use extractSwiftInterpolations for complex cases.
var swiftInterpolationRegex = regexp.MustCompile(`\\\\?\([^)]*\)`)

// extractSwiftInterpolations finds all Swift string interpolations \(...) in a string,
// properly handling nested parentheses.
// Returns a slice of [start, end) indices for each interpolation.
func extractSwiftInterpolations(s string) [][2]int {
	var interpolations [][2]int
	i := 0
	for i < len(s) {
		// Look for \(
		if i < len(s)-1 && s[i] == '\\' && s[i+1] == '(' {
			start := i
			// Find matching closing paren
			depth := 0
			j := i + 1 // Start after \(
			for j < len(s) {
				if s[j] == '(' {
					depth++
				} else if s[j] == ')' {
					depth--
					if depth == 0 {
						// Found the matching )
						interpolations = append(interpolations, [2]int{start, j + 1})
						i = j + 1
						break
					}
				}
				j++
			}
			if depth != 0 {
				// Unmatched - skip this one
				i = start + 2
			}
		} else {
			i++
		}
	}
	return interpolations
}

// ReplaceSwiftInterpolations replaces Swift string interpolations with a custom function.
// The function receives the content between \( and ) and returns the replacement.
// This properly handles nested parentheses like \(expr.formatted()).
func ReplaceSwiftInterpolations(s string, replacer func(content string) string) string {
	interpolations := extractSwiftInterpolations(s)
	if len(interpolations) == 0 {
		return s
	}

	// Build result by replacing from right to left to preserve indices
	result := s
	for i := len(interpolations) - 1; i >= 0; i-- {
		interp := interpolations[i]
		start, end := interp[0], interp[1]
		// Extract content between \( and )
		content := s[start+2 : end-1] // Skip \( and )
		replacement := replacer(content)
		result = result[:start] + replacement + result[end:]
	}
	return result
}

func init() {
	RegisterRules([]Rule{
		MapMLXArrayIndexOperationRuleClean(), // Transform indexes.map { $0.mlxArrayIndexOperation } -> indexes (Before SliceMapRule)
		DTypeIdentifierRule(),                // Fix undefined DTypes like Int64 -> mlx.Int64
		GenericTypeAnnotationRule(),          // Fix generic types parsed as binary exprs
		VariableTypeRule(),
		MLXArrayTypeRule(),            // Before other rules - transforms [MLXArray] to []*mlx.Array in type positions
		ArrayTypeLiteralRule(),        // Before other rules - transforms [Float]() to []float32{}
		CumulativeFunctionsRule(),     // Before FunctionRenamingRule - handles cummax/cummin/cumsum/cumprod
		SplitSectionsRule(),           // Before FunctionRenamingRule - handles split(indices:...) -> MustSplitSections
		ExpandDimensionsRule(),        // Before FunctionRenamingRule - handles expandedDimensions
		StandaloneReductionAxisRule(), // Before FunctionRenamingRule - handles axis:/axes: arguments
		TensordotRule(),               // Before FunctionRenamingRule - handles tensordot axes: tuple
		SpecialFunctionsRule(),        // Before FunctionRenamingRule - handles round/variance/softmax with special params
		ConvolutionFunctionsRule(),    // Before FunctionRenamingRule - handles conv1d/conv2d/convolve with defaults
		FFTFunctionsRule(),            // Before FunctionRenamingRule - handles fft/ifft with defaults
		SwiftTypeCastRule(),           // Before FunctionRenamingRule - handles Float(x), Int(x) type casts
		AsArrayRule(),                 // Before SwiftMetatypeRule - transforms .asArray(Int32.self) to mlx.ToSlice[int32]()
		ItemMetatypeRule(),            // Before SwiftMetatypeRule - transforms .item(Float.self) to mlx.ItemAs[float32](...)
		SwiftMetatypeRule(),           // Before FunctionRenamingRule - handles Int8.self, Float16.self -> mlx.Int8, mlx.Float16
		FullFunctionRule(),            // Before FunctionRenamingRule - handles full(shape, values: x) -> mlx.Full
		FunctionRenamingRule(),
		StandaloneMathFunctionRule(),     // After FunctionRenamingRule - handles abs(a) -> mlx.Abs(a) for simple identifiers
		RangeTypeConversionRule(),        // Before MLXArrayRangeRule - handles (0 ..< 20).asInt32
		SwiftArrayRangeRule(),            // Handles Array(0 ..< 12) -> makeIntSlice(0, 12)
		RangeMapRule(),                   // Handles (0 ..< N).map { f($0) } -> mapArrayRange(0, N, func(i int) { f(i) })
		SliceMapRule(),                   // Handles slice.map { $0 + 1 } -> mapArraySlice(slice, func(x *mlx.Array) { x + 1 })
		ArrayLiteralTypeConversionRule(), // Before AsTypeRule - handles [0, 1, 2].asInt32
		StrideSequenceRule(),             // Before MLXArrayConstructorRule - transforms stride(from:to:by:) to StrideSequence()
		MLXArrayRangeRule(),              // Before MLXArrayConstructorRule - transforms MLXArray(0 ..< 9) to mlx.Arange(0, 9)
		MLXArrayConstructorRule(),
		RangeHelperRule(),       // Handles RangeFrom/RangeTo to mlx.From/mlx.To
		StrideFunctionRule(),    // Handles Swift stride(from, to, by) -> strideSequenceInt(from, to, by)
		ArrayLiteralCountRule(), // Handles array.count on known slice variables
		ArrayLiteralIndexRule(), // Handles array[i] on known slice variables
		StrideHelperRule(),      // Handles stride(...) to mlx.Stride(...)
		// Note: Stream() constructor is not available in Go - tests using it will be skipped
		// Note: ItemMetatypeRule moved earlier (before SwiftMetatypeRule)
		AsTypeRule(),          // Before PropertyAccessRule - handles .asType() and .asInt32 etc
		ReductionAxisRule(),   // Before PropertyAccessRule - handles method axis: and axes: arguments
		SortedKeysRule(),      // Before PropertyAccessRule - handles map.keys.sorted() -> slices.Sorted(maps.Keys(map))
		DateAPIRule(),         // Before PropertyAccessRule - handles Date.timeIntervalSinceReferenceDate
		DateSubtractionRule(), // Before PropertyAccessRule - handles date - start for durations
		PropertyAccessRule(),
		MLXLinalgRule(),             // Before ArgumentNormalizationRule - needs to see stream: label
		DTypeIdentifierRule(),       // Transform remaining DType identifiers (after SwiftTypeCastRule)
		MLXArrayIndexImplicitRule(), // Transform .ellipsis, .newAxis
		MLXArrayStrideAxisRule(),    // Transform a[stride: S, axis: A] to a.MustStrideAxis(S, A)
		IOHelperRule(),              // Transform loadArrays(data: d) -> loadArraysData(d)
		CheckCastRule(),             // Fix check() helper arguments (Must run after implicit rules to wrap transformed elements)
	})
	// Register MLX rules BEFORE ArgumentNormalizationRule - they need to see labels like "key:"
	RegisterRules(GetMLXRules())
	// Register NN rules for module-related transformations
	RegisterRules(GetNNRules())

	// Register NestedItem rules for module parameter construction (.value, .array, .dictionary)
	RegisterRules([]Rule{
		NestedDictionaryConstructorRule(), // Transform NestedDictionary<T>([...]) to mlx.Dict
		NestedDictionaryUnflattenedRule(), // Transform .unflattened() calls
		NestedItemValueRule(),             // Transform .value(x) to mlx.NewParameterValue(x)
		NestedItemArrayRule(),             // Transform .array([...]) to mlx.NestedArray(...)
		NestedItemDictionaryRule(),        // Transform .dictionary([...]) to mlx.Dict(...)
		UpdateParametersDictToMapRule(),   // Transform mlx.Dict to mlx.Parameters for nn.UpdateParameters
	})

	// Register new Swift rules
	RegisterRules(GetSwiftRules()) // Core Swift rules (Date API, enum, optional binding, etc.)
	RegisterRules(GetSwiftErrorRules())
	RegisterRules(GetSwiftCollectionRules())
	RegisterRules(GetSwiftAsyncRules())
	RegisterRules(GetSwiftUnsafeRules())
	RegisterRules(GetSwiftClosureRules())

	// Must come AFTER GetSwiftClosureRules to strip returns added by ClosureImplicitReturnRule
	RegisterRules([]Rule{
		WithDefaultDeviceVoidClosureRule(), // Strip spurious returns from WithDefaultDeviceType closures
	})

	RegisterRules([]Rule{
		XCTAssertThrowsErrorRule(),
		XCTUnwrapRule(), // Before other assertion rules - transforms XCTUnwrap(x) to XCTUnwrap(t, x)
		ArgumentNormalizationRule(),
		AssertEqualRule(),
		AssertEqualWithTolRule(),
		AssertionRule(),
		AssertNotEqualRule(),
		AssertTrueRule(),
		AssertFalseRule(),
		XCTFailRule(),
		XCTAssertNilRule(),
		XCTAssertNotNilRule(),
		XCTAssertGreaterThanRule(),
		XCTAssertLessThanRule(),
	})

	// Register Optimizer rules
	RegisterRules(GetOptimizerRules())

	RegisterRules([]Rule{
		IndexSetRule(),           // Before BinaryOperatorRule - transforms a[i] = value to a = a.MustIndexSet(value, i)
		CompoundAssignmentRule(), // Transform a += b to a = mlx.Add(a, b) etc
		BinaryOperatorRule(),     // Now smart: only transforms when operands look like MLX arrays
		ComparisonOperatorRule(),
		ForLoopRule(),
		TupleSwitchRule(),          // Transform tuple switch to if-else chains
		ModuleItemComparisonRule(), // AFTER TupleSwitchRule - transform v == nn.ItemDictionary to v.IsDict()
		ModuleItemParameterRule(),  // AFTER TupleSwitchRule - transform v == mlx.NewParameterValue(...) to v.Is*()
		TupleMemberAccessRule(),    // Transform .0, .1 tuple access to [0], [1] indexing
		MLXActivationsRule(),
		LockRule(),
		ScalarTypeLiteralsRule(),
		SwiftTypePropertiesRule(), // Before DtypeLiteralRule - handles Float.infinity, Float.nan
		DtypeLiteralRule(),
		DeviceStaticPropertyRule(),
		MLXDeviceNamespaceRule(),   // Transform MLX.Device.setDefault(.cpu) -> mlx.SetDefaultDevice(mlx.CPUDevice)
		StreamImplicitMemberRule(), // Transform stream: .cpu -> ptrTo(mlx.CPUStream())
		CollectionCountRule(),
		StringInterpolationRule(),
		StringDescribingRule(),          // BEFORE SwiftTypeOfRule - detects String(describing: type(of: m))
		SwiftTypeOfRule(),               // Transform type(of: x) to fmt.Sprintf("%T", x)
		DictSubscriptToSliceIndexRule(), // Transform dict["key"] IndexExpr to SliceIndexExpr BEFORE gen.go
		MapIndexRule(),                  // Transform x.MustIndex("key") to x["key"] for maps (fallback)
		StringContainsRule(),            // Transform x.contains("y") to strings.Contains(x, "y")
		// MLXSliceRule(), // TODO: Implement robust slicing
		MustItemBoolAssertionRule(), // Must be last - wraps MustItem() in boolean context with .(bool)
		FlatteningRule(),            // Flatten nested calls to error-returning functions
	})
}
