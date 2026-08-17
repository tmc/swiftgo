package swiftmangle

import "testing"

// Word substitution is the mechanism by which an identifier that repeats a word
// already written in the same symbol spells that word as a single letter
// instead of its characters. It is not an edge case: the CoreAI union has at
// least 11% of its symbols carrying one, and the three instruments pointed at
// that union disagree by 5x on the true figure, so no percentage beyond "at
// least 11%, three instruments disagree" is quoted anywhere here. The rate is
// not what these tests assert. The mechanism is.
//
// The index rule was derived from the compiler rather than taken from a
// specification, by compiling fixtures whose names share prefixes and reading
// nm; see [wordSubstitutionFixture] and TestWordSubstitutionAgainstCompiler.
// What that derivation established, one clause per measurement:
//
//   - The table spans the whole symbol. Every identifier the mangler writes
//     contributes -- the module, the base name, each argument label, each
//     nominal name, each tuple element label -- in the order the symbol writes
//     them, and each new word takes the next index. So the index of a word is a
//     function of everything preceding it in that one symbol and no table keyed
//     by type name can produce it.
//   - Argument labels contribute. Measured: alphaTest(alphaBravo:delta:) is
//     $s7WordSub9alphaTest0C5Bravo5deltaS2i_AA0E7CharlieVtF, where the label's
//     Bravo takes an index and BravoCharlie, written later, spells it 0E7Charlie.
//     A mangler that scanned only type names writes 12BravoCharlie there.
//   - Matching is exact and case sensitive. Measured: osThenIOS(_:iOS:) is
//     $s7WordSub9osThenIOS_3iOSSiAA0F0O_SitF -- the label iOS holds OS, which
//     neither os nor IOS from the base name matches, so it is a new word, and
//     the OS that follows is the one substituted.
//   - A word of one character is never recorded. The i of iOS is written out.
//   - A repeat of a whole identifier is a back-reference to the entity table,
//     which is a different table. Measured: repeatWord(repeatWord:repeatOther:)
//     is $s7WordSub06repeatA0AB0C5OtherS2i_SitF -- the base name compresses to
//     06repeatA0, the identical label is AB, and repeatOther compresses against
//     the word repeat introduced by the base name.
//   - Words are split at an underscore and at an upper-case character following
//     a lower-case one, and nowhere else. Measured: OSKind is one word, so an
//     enum of that name gives iOS nothing to substitute, while an enum named OS
//     does.
//
// The four ladder symbols below are real SDK symbols of ascending substitution
// density. Each is verified two ways: `swift demangle --compact` prints the
// declaration named in its comment, and the fixture compiled by
// TestWordSubstitutionAgainstCompiler makes swiftc emit the same substitution
// atoms under a module of this project's choosing.
const (
	// ladder1 is one substitution in 37 bytes: 2OSO01iC0 spells iOS by
	// naming the word OS, introduced two components earlier by the enum's
	// own name, which is index 2 because CoreAIDelegates contributed Core
	// and AIDelegates first.
	//
	//	enum case for CoreAIDelegates.OS.iOS(CoreAIDelegates.OS.Type) -> CoreAIDelegates.OS
	ladder1 = "$s15CoreAIDelegates2OSO01iC0yA2CmFWC"

	// ladder2 is two substitutions in 67 bytes, and the first nested type:
	// the label unownedView spells View from RawView, and the parameter
	// UnownedView spells it again against the same entry.
	//
	//	CoreAIRuntime.NDArray.RawView.init(unownedView: CoreAIRuntime.NDArray.UnownedView) -> CoreAIRuntime.NDArray.RawView
	ladder2 = "$s13CoreAIRuntime7NDArrayV7RawViewV07unownedE0AeC07UnownedE0V_tcfC"

	// ladder3 is three substitutions in 120 bytes. All three name Type,
	// index 2, introduced by the receiver TypeInferenceResult: once in the
	// base name, once in the nested enum ScalarType and once in the tuple
	// element label scalarType, which is a different word from Scalar
	// because the match is case sensitive.
	//
	//	CoreAIRuntime.TypeInferenceResult.tensorShapeAndType(atInout:) -> (shape: [Int], scalarType: CoreAIRuntime.NDArray.ScalarType)?
	ladder3 = "$s13CoreAIRuntime19TypeInferenceResultV014tensorShapeAndC07atInoutSaySiG5shape_AA7NDArrayV06ScalarC0O06scalarC0tSgSi_tF"

	// ladder4 is four substitutions in 159 bytes, the densest in the stack.
	// Context, index 4, is named three times from three different starting
	// points, and Kernel is introduced by OwnedKernelDescriptor at index 10
	// and named again as the enum the two nested contexts live in -- an
	// index a lookup table keyed by type name cannot assign, because
	// OwnedKernelDescriptor is where it came from.
	//
	//	CoreAIRuntime.OwnedExecutionContext.init(descriptor:profilingContext:debugContext:kernelState:)
	ladder4 = "$s13CoreAIRuntime21OwnedExecutionContextV10descriptor09profilingE005debugE011kernelStateAcA0C16KernelDescriptorV_AA0K0O09ProfilingE0VAK09DebuggingE0VyXlSgtcfC"
)

// coreAILoadKinds are the nominal kinds the seven loadFunction overloads name.
// Every one is a struct; Kernel, the one enum in the CoreAI shapes here, is
// reached only through ladder4.
var coreAILoadKinds = map[string]Nominal{
	"CoreAIRuntime.InferenceFunction":            Struct,
	"CoreAIRuntime.InferenceFunctionState":       Struct,
	"CoreAIRuntime.AIModel":                      Struct,
	"CoreAIRuntime.IntermediateLogger":           Struct,
	"CoreAIRuntime.KernelBinding":                Struct,
	"CoreAIRuntime.KernelResolutionContext":      Struct,
	"CoreAIRuntime.OwnedKernelResolutionContext": Struct,
	"CoreAICommon.Profiler":                      Struct,
}

// coreAILoadOverloads are the seven AIModel.loadFunction and
// .loadFunctionState symbols read from the tbds shipped in MacOSX27.0.sdk, two
// from CoreAIDelegates.dylib and five from CoreAIRuntime.dylib.
//
// They are here as one table because the five long ones are where a mangler
// that concatenates length-prefixed identifiers parts company with the
// compiler: IntermediateLogger spells J0, K0, L0, M0 and M0 across them, five
// spellings of one type name, each an index into that symbol's own word table.
// The two short ones pass on such a mangler and are kept so the difference is
// visible in one place.
//
// The first argument label is not a spelling to normalize. CoreAIDelegates
// writes named: and CoreAIRuntime writes functionName: -- different
// declarations -- and loadFunctionState(named:) ships in CoreAIRuntime, so the
// library cannot be derived from the label either.
var coreAILoadOverloads = []struct {
	name string
	fn   Func
	want string
}{
	{
		name: "loadFunction(named:) in CoreAIDelegates.dylib",
		fn: Func{
			Module: "CoreAIRuntime", Nominal: "AIModel", NominalKind: Struct,
			Name:      "loadFunction",
			Labels:    []string{"named"},
			Params:    []string{"Swift.String"},
			Result:    "CoreAIRuntime.InferenceFunction?",
			Throws:    true,
			TypeKinds: coreAILoadKinds,
		},
		want: "$s13CoreAIRuntime7AIModelV12loadFunction5namedAA09InferenceE0VSgSS_tKF",
	},
	{
		name: "loadFunctionState(named:) in CoreAIDelegates.dylib",
		fn: Func{
			Module: "CoreAIRuntime", Nominal: "AIModel", NominalKind: Struct,
			Name:      "loadFunctionState",
			Labels:    []string{"named"},
			Params:    []string{"Swift.String"},
			Result:    "CoreAIRuntime.InferenceFunctionState?",
			Throws:    true,
			TypeKinds: coreAILoadKinds,
		},
		want: "$s13CoreAIRuntime7AIModelV17loadFunctionState5namedAA09InferenceeF0VSgSS_tKF",
	},
	{
		name: "loadFunction(named:profiler:dependencies:intermediateLogger:) in CoreAIDelegates.dylib",
		fn: Func{
			Module: "CoreAIRuntime", Nominal: "AIModel", NominalKind: Struct,
			Name:   "loadFunction",
			Labels: []string{"named", "profiler", "dependencies", "intermediateLogger"},
			Params: []string{
				"Swift.String",
				"CoreAICommon.Profiler?",
				"[CoreAIRuntime.AIModel]",
				"CoreAIRuntime.IntermediateLogger?",
			},
			Result:    "CoreAIRuntime.InferenceFunction?",
			Throws:    true,
			TypeKinds: coreAILoadKinds,
		},
		want: "$s13CoreAIRuntime7AIModelV12loadFunction5named8profiler12dependencies18intermediateLoggerAA09InferenceE0VSgSS_0A8AICommon8ProfilerVSgSayACGAA012IntermediateJ0VSgtKF",
	},
	{
		name: "loadFunctionState(named:profiler:dependencies:intermediateLogger:) in CoreAIDelegates.dylib",
		fn: Func{
			Module: "CoreAIRuntime", Nominal: "AIModel", NominalKind: Struct,
			Name:   "loadFunctionState",
			Labels: []string{"named", "profiler", "dependencies", "intermediateLogger"},
			Params: []string{
				"Swift.String",
				"CoreAICommon.Profiler?",
				"[CoreAIRuntime.AIModel]",
				"CoreAIRuntime.IntermediateLogger?",
			},
			Result:    "CoreAIRuntime.InferenceFunctionState?",
			Throws:    true,
			TypeKinds: coreAILoadKinds,
		},
		want: "$s13CoreAIRuntime7AIModelV17loadFunctionState5named8profiler12dependencies18intermediateLoggerAA09InferenceeF0VSgSS_0A8AICommon8ProfilerVSgSayACGAA012IntermediateK0VSgtKF",
	},
	{
		name: "loadFunction(functionName:ownedResolver:...) in CoreAIRuntime.dylib",
		fn: Func{
			Module: "CoreAIRuntime", Nominal: "AIModel", NominalKind: Struct,
			Name:   "loadFunction",
			Labels: []string{"functionName", "ownedResolver", "dependencies", "profiler", "intermediateLogger"},
			Params: []string{
				"Swift.String",
				"@escaping (CoreAIRuntime.OwnedKernelResolutionContext) throws -> CoreAIRuntime.KernelBinding?",
				"[CoreAIRuntime.AIModel]",
				"CoreAICommon.Profiler?",
				"CoreAIRuntime.IntermediateLogger?",
			},
			Result:    "CoreAIRuntime.InferenceFunction?",
			Throws:    true,
			TypeKinds: coreAILoadKinds,
		},
		want: "$s13CoreAIRuntime7AIModelV12loadFunction12functionName13ownedResolver12dependencies8profiler18intermediateLoggerAA09InferenceE0VSgSS_AA13KernelBindingVSgAA05OwnedO17ResolutionContextVKcSayACG0A8AICommon8ProfilerVSgAA012IntermediateM0VSgtKF",
	},
	{
		name: "loadFunction(functionName:resolver:...) in CoreAIRuntime.dylib",
		fn: Func{
			Module: "CoreAIRuntime", Nominal: "AIModel", NominalKind: Struct,
			Name:   "loadFunction",
			Labels: []string{"functionName", "resolver", "dependencies", "profiler", "intermediateLogger"},
			Params: []string{
				"Swift.String",
				"((CoreAIRuntime.KernelResolutionContext) throws -> CoreAIRuntime.KernelBinding?)?",
				"[CoreAIRuntime.AIModel]",
				"CoreAICommon.Profiler?",
				"CoreAIRuntime.IntermediateLogger?",
			},
			Result:    "CoreAIRuntime.InferenceFunction?",
			Throws:    true,
			TypeKinds: coreAILoadKinds,
		},
		want: "$s13CoreAIRuntime7AIModelV12loadFunction12functionName8resolver12dependencies8profiler18intermediateLoggerAA09InferenceE0VSgSS_AA13KernelBindingVSgAA0N17ResolutionContextVKcSgSayACG0A8AICommon8ProfilerVSgAA012IntermediateL0VSgtKF",
	},
	{
		name: "loadFunctionState(functionName:resolver:...) in CoreAIRuntime.dylib",
		fn: Func{
			Module: "CoreAIRuntime", Nominal: "AIModel", NominalKind: Struct,
			Name:   "loadFunctionState",
			Labels: []string{"functionName", "resolver", "dependencies", "profiler", "intermediateLogger"},
			Params: []string{
				"Swift.String",
				"((CoreAIRuntime.KernelResolutionContext) throws -> CoreAIRuntime.KernelBinding?)?",
				"[CoreAIRuntime.AIModel]",
				"CoreAICommon.Profiler?",
				"CoreAIRuntime.IntermediateLogger?",
			},
			Result:    "CoreAIRuntime.InferenceFunctionState?",
			Throws:    true,
			TypeKinds: coreAILoadKinds,
		},
		want: "$s13CoreAIRuntime7AIModelV17loadFunctionState12functionName8resolver12dependencies8profiler18intermediateLoggerAA09InferenceeF0VSgSS_AA13KernelBindingVSgAA0O17ResolutionContextVKcSgSayACG0A8AICommon8ProfilerVSgAA012IntermediateM0VSgtKF",
	},
}

// TestMangleCoreAILoadOverloads requires all seven shipped overloads byte for
// byte. A resolves-to-non-null check would not do even on a machine that has
// the framework: several of these differ only in atoms a demangler prints the
// same way, and dlsym takes the string.
func TestMangleCoreAILoadOverloads(t *testing.T) {
	seen := make(map[string]bool)
	for _, tt := range coreAILoadOverloads {
		t.Run(tt.name, func(t *testing.T) {
			got, err := MangleFunc(tt.fn)
			if err != nil {
				t.Fatalf("MangleFunc: %v", err)
			}
			if got != tt.want {
				t.Errorf("MangleFunc = %q\n           want %q (shipped in MacOSX27.0.sdk)", got, tt.want)
			}
		})
		if seen[tt.want] {
			t.Errorf("two rows claim the symbol %q", tt.want)
		}
		seen[tt.want] = true
	}
	if len(seen) != 7 {
		t.Errorf("the table holds %d distinct symbols, want the 7 known overloads", len(seen))
	}
}

// TestWordSubstitutionLadder walks the four SDK symbols of ascending
// substitution density. Each rung is a separate subtest so a failure names the
// density it broke at rather than reporting one aggregate.
func TestWordSubstitutionLadder(t *testing.T) {
	ndarrayKinds := map[string]Nominal{
		"CoreAIRuntime.NDArray":             Struct,
		"CoreAIRuntime.NDArray.RawView":     Struct,
		"CoreAIRuntime.NDArray.UnownedView": Struct,
		"CoreAIRuntime.NDArray.ScalarType":  Enum,
	}
	for _, tt := range []struct {
		name string
		got  func() (string, error)
		want string
	}{
		{
			name: "1 substitution, 37 bytes",
			got:  func() (string, error) { return MangleEnumCase("CoreAIDelegates", "OS", "iOS") },
			want: ladder1,
		},
		{
			name: "2 substitutions, 67 bytes",
			got: func() (string, error) {
				return MangleInitializer(Init{
					Module: "CoreAIRuntime", Nominal: "NDArray.RawView", NominalKind: Struct,
					Labels:    []string{"unownedView"},
					Params:    []string{"CoreAIRuntime.NDArray.UnownedView"},
					TypeKinds: ndarrayKinds,
				})
			},
			want: ladder2,
		},
		{
			name: "3 substitutions, 120 bytes",
			got: func() (string, error) {
				return MangleFunc(Func{
					Module: "CoreAIRuntime", Nominal: "TypeInferenceResult", NominalKind: Struct,
					Name:      "tensorShapeAndType",
					Labels:    []string{"atInout"},
					Params:    []string{"Swift.Int"},
					Result:    "(shape: [Swift.Int], scalarType: CoreAIRuntime.NDArray.ScalarType)?",
					TypeKinds: ndarrayKinds,
				})
			},
			want: ladder3,
		},
		{
			name: "4 substitutions, 159 bytes",
			got: func() (string, error) {
				return MangleInitializer(Init{
					Module: "CoreAIRuntime", Nominal: "OwnedExecutionContext", NominalKind: Struct,
					Labels: []string{"descriptor", "profilingContext", "debugContext", "kernelState"},
					Params: []string{
						"CoreAIRuntime.OwnedKernelDescriptor",
						"CoreAIRuntime.Kernel.ProfilingContext",
						"CoreAIRuntime.Kernel.DebuggingContext",
						"Swift.AnyObject?",
					},
					TypeKinds: map[string]Nominal{
						"CoreAIRuntime.OwnedKernelDescriptor":   Struct,
						"CoreAIRuntime.Kernel":                  Enum,
						"CoreAIRuntime.Kernel.ProfilingContext": Struct,
						"CoreAIRuntime.Kernel.DebuggingContext": Struct,
					},
				})
			},
			want: ladder4,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.got()
			if err != nil {
				t.Fatalf("mangle: %v", err)
			}
			if got != tt.want {
				t.Errorf("got  %q\nwant %q (shipped in MacOSX27.0.sdk)", got, tt.want)
			}
		})
	}
}

// wordSubstitutionShapes are the shapes the derivation fixture pins, with the
// symbol swiftc writes for each. Every want here was read from nm on a compiled
// fixture; TestWordSubstitutionAgainstCompiler recompiles it and checks these
// strings are still what the compiler writes. This test holds them on a machine
// that cannot run swiftc.
var wordSubstitutionShapes = []struct {
	name string
	decl string // as `swift demangle --compact` names it
	got  func() (string, error)
	want string
}{
	{
		name: "an argument label contributes a word a later type name substitutes",
		decl: "WordSub.alphaTest(alphaBravo: Swift.Int, delta: WordSub.BravoCharlie) -> Swift.Int",
		got: func() (string, error) {
			return MangleFunc(Func{Module: "WordSub", Name: "alphaTest",
				Labels: []string{"alphaBravo", "delta"},
				Params: []string{"Swift.Int", "WordSub.BravoCharlie"}, Result: "Swift.Int",
				TypeKinds: map[string]Nominal{"WordSub.BravoCharlie": Struct}})
		},
		want: "$s7WordSub9alphaTest0C5Bravo5deltaS2i_AA0E7CharlieVtF",
	},
	{
		name: "the match is case sensitive and a one-character word is written out",
		decl: "WordSub.osThenIOS(_: WordSub.OS, iOS: Swift.Int) -> Swift.Int",
		got: func() (string, error) {
			return MangleFunc(Func{Module: "WordSub", Name: "osThenIOS",
				Labels: []string{"", "iOS"},
				Params: []string{"WordSub.OS", "Swift.Int"}, Result: "Swift.Int",
				TypeKinds: map[string]Nominal{"WordSub.OS": Enum}})
		},
		want: "$s7WordSub9osThenIOS_3iOSSiAA0F0O_SitF",
	},
	{
		name: "a repeated whole identifier is an entity reference, not a word reference",
		decl: "WordSub.repeatWord(repeatWord: Swift.Int, repeatOther: Swift.Int) -> Swift.Int",
		got: func() (string, error) {
			return MangleFunc(Func{Module: "WordSub", Name: "repeatWord",
				Labels: []string{"repeatWord", "repeatOther"},
				Params: []string{"Swift.Int", "Swift.Int"}, Result: "Swift.Int"})
		},
		want: "$s7WordSub06repeatA0AB0C5OtherS2i_SitF",
	},
	{
		name: "a nonescaping throwing closure writes K before XE",
		decl: "WordSub.Model.plainThrowingClosure(f: (WordSub.KernelResolutionContext) throws -> WordSub.KernelBinding?) throws -> Swift.Int",
		got: func() (string, error) {
			return mangleClosureTaker("plainThrowingClosure", "(WordSub.KernelResolutionContext) throws -> WordSub.KernelBinding?")
		},
		want: "$s7WordSub5ModelV20plainThrowingClosure1fSiAA13KernelBindingVSgAA0G17ResolutionContextVKXE_tKF",
	},
	{
		name: "an escaping throwing closure writes K before c",
		decl: "WordSub.Model.escapingThrowingClosure(f: (WordSub.KernelResolutionContext) throws -> WordSub.KernelBinding?) throws -> Swift.Int",
		got: func() (string, error) {
			return mangleClosureTaker("escapingThrowingClosure", "@escaping (WordSub.KernelResolutionContext) throws -> WordSub.KernelBinding?")
		},
		want: "$s7WordSub5ModelV23escapingThrowingClosure1fSiAA13KernelBindingVSgAA0G17ResolutionContextVKc_tKF",
	},
	{
		name: "an optional closure is escaping whether or not the spelling says so",
		decl: "WordSub.Model.optionalThrowingClosure(f: ((WordSub.KernelResolutionContext) throws -> WordSub.KernelBinding?)?) throws -> Swift.Int",
		got: func() (string, error) {
			return mangleClosureTaker("optionalThrowingClosure", "((WordSub.KernelResolutionContext) throws -> WordSub.KernelBinding?)?")
		},
		want: "$s7WordSub5ModelV23optionalThrowingClosure1fSiAA13KernelBindingVSgAA0G17ResolutionContextVKcSg_tKF",
	},
	{
		name: "a nonthrowing escaping closure writes c alone",
		decl: "WordSub.Model.escapingClosure(f: (WordSub.KernelResolutionContext) -> WordSub.KernelBinding?) throws -> Swift.Int",
		got: func() (string, error) {
			return mangleClosureTaker("escapingClosure", "@escaping (WordSub.KernelResolutionContext) -> WordSub.KernelBinding?")
		},
		want: "$s7WordSub5ModelV15escapingClosure1fSiAA13KernelBindingVSgAA0F17ResolutionContextVc_tKF",
	},
	{
		name: "an array of the receiver's own type is a back-reference inside the argument list",
		decl: "WordSub.Model.arrayAndOptional(deps: [WordSub.Model], holder: WordSub.Holder?) throws -> Swift.Int",
		got: func() (string, error) {
			return MangleFunc(Func{Module: "WordSub", Nominal: "Model", NominalKind: Struct,
				Name: "arrayAndOptional", Labels: []string{"deps", "holder"},
				Params: []string{"[WordSub.Model]", "WordSub.Holder?"}, Result: "Swift.Int", Throws: true,
				TypeKinds: map[string]Nominal{"WordSub.Model": Struct, "WordSub.Holder": Struct}})
		},
		want: "$s7WordSub5ModelV16arrayAndOptional4deps6holderSiSayACG_AA6HolderVSgtKF",
	},
	{
		name: "a labelled tuple result writes each label after its element's type",
		decl: "WordSub.TypeInferenceResult.labelledTuple() -> (a: Swift.Int, Swift.Int, c: Swift.Int)",
		got: func() (string, error) {
			return MangleFunc(Func{Module: "WordSub", Nominal: "TypeInferenceResult", NominalKind: Struct,
				Name: "labelledTuple", Result: "(a: Swift.Int, Swift.Int, c: Swift.Int)"})
		},
		want: "$s7WordSub19TypeInferenceResultV13labelledTupleSi1a_S2i1ctyF",
	},
	{
		name: "a lone tuple parameter is wrapped even under the wildcard label",
		decl: "WordSub.TypeInferenceResult.tupleParameter((a: Swift.Int, b: Swift.Int)) -> ()",
		got: func() (string, error) {
			return MangleFunc(Func{Module: "WordSub", Nominal: "TypeInferenceResult", NominalKind: Struct,
				Name: "tupleParameter", Labels: []string{""},
				Params: []string{"(a: Swift.Int, b: Swift.Int)"}})
		},
		want: "$s7WordSub19TypeInferenceResultV14tupleParameteryySi1a_Si1bt_tF",
	},
	{
		name: "AnyObject takes no entity index, so a repeat is written again",
		decl: "WordSub.TypeInferenceResult.anyObj(Swift.AnyObject?) -> Swift.AnyObject",
		got: func() (string, error) {
			return MangleFunc(Func{Module: "WordSub", Nominal: "TypeInferenceResult", NominalKind: Struct,
				Name: "anyObj", Labels: []string{""},
				Params: []string{"Swift.AnyObject?"}, Result: "Swift.AnyObject"})
		},
		want: "$s7WordSub19TypeInferenceResultV6anyObjyyXlyXlSgF",
	},
	{
		name: "a nested type writes its enclosing declarations, and a repeat of one is a reference",
		decl: "WordSub.TypeInferenceResult.nested(_: WordSub.NDArray.RawView, w: WordSub.Outer.Mid.Inner) -> WordSub.NDArray.UnownedView",
		got: func() (string, error) {
			return MangleFunc(Func{Module: "WordSub", Nominal: "TypeInferenceResult", NominalKind: Struct,
				Name: "nested", Labels: []string{"", "w"},
				Params: []string{"WordSub.NDArray.RawView", "WordSub.Outer.Mid.Inner"},
				Result: "WordSub.NDArray.UnownedView",
				TypeKinds: map[string]Nominal{
					"WordSub.NDArray": Struct, "WordSub.NDArray.RawView": Struct,
					"WordSub.NDArray.UnownedView": Struct,
					"WordSub.Outer":               Struct, "WordSub.Outer.Mid": Struct,
					"WordSub.Outer.Mid.Inner": Struct}})
		},
		want: "$s7WordSub19TypeInferenceResultV6nested_1wAA7NDArrayV11UnownedViewVAG03RawI0V_AA5OuterV3MidV5InnerVtF",
	},
	{
		name: "ladder3's shape under a module of this project's choosing",
		decl: "WordSub.TypeInferenceResult.tensorShapeAndType(atInout: Swift.Int) -> (shape: [Swift.Int], scalarType: WordSub.NDArray.ScalarType)?",
		got: func() (string, error) {
			return MangleFunc(Func{Module: "WordSub", Nominal: "TypeInferenceResult", NominalKind: Struct,
				Name: "tensorShapeAndType", Labels: []string{"atInout"}, Params: []string{"Swift.Int"},
				Result: "(shape: [Swift.Int], scalarType: WordSub.NDArray.ScalarType)?",
				TypeKinds: map[string]Nominal{
					"WordSub.NDArray": Struct, "WordSub.NDArray.ScalarType": Enum}})
		},
		want: "$s7WordSub19TypeInferenceResultV014tensorShapeAndC07atInoutSaySiG5shape_AA7NDArrayV06ScalarC0O06scalarC0tSgSi_tF",
	},
	{
		name: "ladder2's shape: an initializer of a nested type",
		decl: "WordSub.NDArray.RawView.init(unownedView: WordSub.NDArray.UnownedView) -> WordSub.NDArray.RawView",
		got: func() (string, error) {
			return MangleInitializer(Init{Module: "WordSub", Nominal: "NDArray.RawView", NominalKind: Struct,
				Labels: []string{"unownedView"}, Params: []string{"WordSub.NDArray.UnownedView"},
				TypeKinds: map[string]Nominal{
					"WordSub.NDArray": Struct, "WordSub.NDArray.RawView": Struct,
					"WordSub.NDArray.UnownedView": Struct}})
		},
		want: "$s7WordSub7NDArrayV7RawViewV07unownedE0AeC07UnownedE0V_tcfC",
	},
	{
		name: "the same initializer on a top-level type, which shifts every index",
		decl: "WordSub.RawView2.init(unownedView: WordSub.NDArray.UnownedView) -> WordSub.RawView2",
		got: func() (string, error) {
			return MangleInitializer(Init{Module: "WordSub", Nominal: "RawView2", NominalKind: Struct,
				Labels: []string{"unownedView"}, Params: []string{"WordSub.NDArray.UnownedView"},
				TypeKinds: map[string]Nominal{
					"WordSub.NDArray": Struct, "WordSub.NDArray.UnownedView": Struct}})
		},
		want: "$s7WordSub8RawView2V11unownedViewAcA7NDArrayV07UnownedF0V_tcfC",
	},
	{
		name: "ladder4's shape: four substitutions, two of them nested in an enum",
		decl: "WordSub.OwnedExecutionContext.init(descriptor: WordSub.OwnedKernelDescriptor, profilingContext: WordSub.Kernel.ProfilingContext, debugContext: WordSub.Kernel.DebuggingContext, kernelState: Swift.AnyObject?) -> WordSub.OwnedExecutionContext",
		got: func() (string, error) {
			return MangleInitializer(Init{Module: "WordSub", Nominal: "OwnedExecutionContext", NominalKind: Struct,
				Labels: []string{"descriptor", "profilingContext", "debugContext", "kernelState"},
				Params: []string{"WordSub.OwnedKernelDescriptor", "WordSub.Kernel.ProfilingContext",
					"WordSub.Kernel.DebuggingContext", "Swift.AnyObject?"},
				TypeKinds: map[string]Nominal{
					"WordSub.OwnedKernelDescriptor":   Struct,
					"WordSub.Kernel":                  Enum,
					"WordSub.Kernel.ProfilingContext": Struct,
					"WordSub.Kernel.DebuggingContext": Struct}})
		},
		want: "$s7WordSub21OwnedExecutionContextV10descriptor09profilingE005debugE011kernelStateAcA0C16KernelDescriptorV_AA0K0O09ProfilingE0VAK09DebuggingE0VyXlSgtcfC",
	},
	{
		name: "ladder1's shape: an enum case whose name substitutes the enum's own",
		decl: "enum case for WordSub.OS.iOS(WordSub.OS.Type) -> WordSub.OS",
		got:  func() (string, error) { return MangleEnumCase("WordSub", "OS", "iOS") },
		want: "$s7WordSub2OSO01iC0yA2CmFWC",
	},
	{
		name: "the sibling case, whose literal run precedes the substituted word",
		decl: "enum case for WordSub.OS.macOS(WordSub.OS.Type) -> WordSub.OS",
		got:  func() (string, error) { return MangleEnumCase("WordSub", "OS", "macOS") },
		want: "$s7WordSub2OSO03macC0yA2CmFWC",
	},
	{
		name: "the null control: the same case name against an enum whose name is one word",
		decl: "enum case for WordSub.Platform.iOS(WordSub.Platform.Type) -> WordSub.Platform",
		got:  func() (string, error) { return MangleEnumCase("WordSub", "Platform", "iOS") },
		want: "$s7WordSub8PlatformO3iOSyA2CmFWC",
	},
	{
		name: "the null control's sibling, also written out in full",
		decl: "enum case for WordSub.Platform.macOS(WordSub.Platform.Type) -> WordSub.Platform",
		got:  func() (string, error) { return MangleEnumCase("WordSub", "Platform", "macOS") },
		want: "$s7WordSub8PlatformO5macOSyA2CmFWC",
	},
	{
		name: "an enum case of one character",
		decl: "enum case for WordSub.Kernel.k(WordSub.Kernel.Type) -> WordSub.Kernel",
		got:  func() (string, error) { return MangleEnumCase("WordSub", "Kernel", "k") },
		want: "$s7WordSub6KernelO1kyA2CmFWC",
	},
}

// nestedEnumCaseDecl is the one enum case the derivation fixture exports that
// this package will not mangle. The symbol is
// $s7WordSub7NDArrayV10ScalarTypeO3f32yA2EmFWC and the shape is a case of an
// enum nested in a struct, which needs the enclosing declarations and their
// nominal kinds -- neither of which MangleEnumCase's arguments carry.
const nestedEnumCaseDecl = "enum case for WordSub.NDArray.ScalarType.f32(WordSub.NDArray.ScalarType.Type) -> WordSub.NDArray.ScalarType"

// TestMangleEnumCaseRefusesNestedEnum keeps the boundary of MangleEnumCase a
// refusal rather than a wrong symbol. A nested enum's case is a shape the
// fixture compiles and this package declines, and declining is checked here so
// the decline cannot quietly become a guess.
func TestMangleEnumCaseRefusesNestedEnum(t *testing.T) {
	got, err := MangleEnumCase("WordSub", "NDArray.ScalarType", "f32")
	if err == nil {
		t.Fatalf("MangleEnumCase = %q, want a refusal", got)
	}
	const want = "mangle enum case WordSub.NDArray.ScalarType.f32: a nested enum is not mangled here"
	if err.Error() != want {
		t.Errorf("refused as %q, want %q", err, want)
	}
}

// mangleClosureTaker builds the WordSub.Model methods that differ only in the
// spelling of their one closure parameter, so the four closure forms are one
// controlled variation rather than four hand-written tables.
func mangleClosureTaker(name, param string) (string, error) {
	return MangleFunc(Func{
		Module: "WordSub", Nominal: "Model", NominalKind: Struct,
		Name: name, Labels: []string{"f"}, Params: []string{param},
		Result: "Swift.Int", Throws: true,
		TypeKinds: map[string]Nominal{
			"WordSub.KernelBinding":                Struct,
			"WordSub.KernelResolutionContext":      Struct,
			"WordSub.OwnedKernelResolutionContext": Struct,
		},
	})
}

// TestWordSubstitutionShapes holds the measured shapes without needing a
// compiler. TestWordSubstitutionAgainstCompiler is the one with teeth; this one
// keeps the table honest on a machine that cannot run it.
func TestWordSubstitutionShapes(t *testing.T) {
	for _, tt := range wordSubstitutionShapes {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.got()
			if err != nil {
				t.Fatalf("mangle: %v", err)
			}
			if got != tt.want {
				t.Errorf("got  %q\nwant %q", got, tt.want)
			}
		})
	}
}
