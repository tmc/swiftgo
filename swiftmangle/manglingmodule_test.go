package swiftmangle

import "testing"

// coreAILoadFunction is the symbol CoreAIDelegates.dylib exports for
// AIModel.loadFunction(named:) on macOS 27.0, read from the shipped tbd and
// resolved by dlsym on H27 to 0x2c3c27c54; see
// docs/specs/coreai-feasibility-2026-08-17.md section 2.
//
// It is the single hardest case this package has, because every atom in it is
// a place a plausible symbol can be wrong:
//
//   - 13CoreAIRuntime is the mangling module. The declaration is written in
//     CoreAIDelegates.swiftinterface and ships in CoreAIDelegates.dylib. A
//     mangler that took the module from the file it parsed writes
//     19CoreAIDelegates, which exists in no library and which dlsym answers
//     with a null and no error.
//   - There is no extension-context component, even though the declaration is
//     a member of an extension. The extension is retargeted to the extended
//     type's own module, so the two modules coincide and the component is
//     absent. It is absent for the same reason it is present on the
//     non-retargeted extension in the same file, which is the point of
//     TestManglingModuleOverrideBelongsToTheDeclaration.
//   - AA09InferenceE0V is not a concatenation. AA is a back-reference to the
//     module entity and E0 is a back-reference to the word "Function",
//     introduced earlier in this same symbol by loadFunction. The index is a
//     function of everything preceding it, so no table keyed by type name can
//     produce it.
//   - K is the throws marker and it sits inside the function signature.
const coreAILoadFunction = "$s13CoreAIRuntime7AIModelV12loadFunction5namedAA09InferenceE0VSgSS_tKF"

// coreAILoadFunctionState is the sibling overload. It differs from
// coreAILoadFunction only in the base name and the result type, and the word
// table makes the difference land in two places at once: the result becomes
// AA09InferenceeF0V, where e names "Function" and F names "State", a word this
// symbol introduces and the other never has.
const coreAILoadFunctionState = "$s13CoreAIRuntime7AIModelV17loadFunctionState5namedAA09InferenceeF0VSgSS_tKF"

// coreAIModel describes AIModel.loadFunction(named:) as the mangler takes it.
// The mangling module is stated, not derived: nothing in this value says which
// file the declaration was read from, and nothing needs to.
func coreAIModel(name, result string) Func {
	return Func{
		Module:      "CoreAIRuntime",
		Nominal:     "AIModel",
		NominalKind: Struct,
		Name:        name,
		Labels:      []string{"named"},
		Params:      []string{"Swift.String"},
		Result:      result,
		Throws:      true,
		TypeKinds: map[string]Nominal{
			"CoreAIRuntime.InferenceFunction":      Struct,
			"CoreAIRuntime.InferenceFunctionState": Struct,
		},
	}
}

// TestMangleCoreAILoadFunction requires the two CoreAI symbols byte for byte.
// A resolves-to-non-null check would not do here even on a machine that has
// the framework: the two overloads differ in atoms a demangler prints the same
// way, and dlsym takes the string.
func TestMangleCoreAILoadFunction(t *testing.T) {
	for _, tt := range []struct {
		name, result, want string
	}{
		{"loadFunction", "CoreAIRuntime.InferenceFunction?", coreAILoadFunction},
		{"loadFunctionState", "CoreAIRuntime.InferenceFunctionState?", coreAILoadFunctionState},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := MangleFunc(coreAIModel(tt.name, tt.result))
			if err != nil {
				t.Fatalf("MangleFunc: %v", err)
			}
			if got != tt.want {
				t.Errorf("MangleFunc = %q\n           want %q (shipped in CoreAIDelegates.dylib)", got, tt.want)
			}
		})
	}
}

// TestManglingModuleIsNotTakenFromTheDeclaringModule is the gate the CoreAI
// brief asks for, in the falsifiable form it asks for it in.
//
// "The mangling module is not the parsed file's module" is not by itself a
// gate: the non-retargeted declarations in CoreAIDelegates also name
// CoreAIRuntime, as the extended type. What discriminates is that two
// declarations on the same extended type in the same file must emit different
// shapes -- one with an extension-context component naming CoreAIDelegates and
// one with none at all -- and no rule keyed on the file or on the extended type
// can produce both.
func TestManglingModuleOverrideBelongsToTheDeclaration(t *testing.T) {
	// Retargeted to the extended type's own module: no component.
	moved, err := MangleFunc(coreAIModel("loadFunction", "CoreAIRuntime.InferenceFunction?"))
	if err != nil {
		t.Fatal(err)
	}
	// Same file, same extended type, no attribute: the component is
	// present and holds the declaring module. Measured against the
	// compiler on a two-module reproduction; see
	// TestManglingModuleAgainstCompiler.
	plain, err := MangleFunc(Func{
		Module:        "CoreAIDelegates",
		Nominal:       "AIModel",
		NominalKind:   Struct,
		NominalModule: "CoreAIRuntime",
		Name:          "contentsOf",
		Labels:        []string{"url", "options"},
		Params:        []string{"Swift.String", "Swift.Int"},
		Result:        "Swift.Int",
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := "$s13CoreAIRuntime7AIModelV0A11AIDelegatesE10contentsOf3url7optionsSiSS_SitF"; plain != want {
		t.Errorf("non-retargeted member = %q\n                      want %q", plain, want)
	}
	if moved == plain {
		t.Fatal("the two shapes are identical")
	}
	// Both name CoreAIRuntime, which is why naming it is not the test.
	for _, s := range []string{moved, plain} {
		if got := s[:len("$s13CoreAIRuntime")]; got != "$s13CoreAIRuntime" {
			t.Errorf("%q does not open with the extended type's module", s)
		}
	}
	if got := plain[len("$s13CoreAIRuntime7AIModelV"):]; got[:len("0A11AIDelegatesE")] != "0A11AIDelegatesE" {
		t.Errorf("non-retargeted member carries %q where the extension context belongs", got)
	}
	if got := moved[len("$s13CoreAIRuntime7AIModelV"):]; got[0] != '1' {
		t.Errorf("retargeted member carries an extension context: %q", got)
	}
}

// measuredShapes are the four extension shapes and the three non-extension
// ones, with the symbol swiftc emits for each. Every want here is read from nm
// on a compiled fixture; TestManglingModuleAgainstCompiler recompiles that
// fixture and checks these strings are still what the compiler writes.
var measuredShapes = []struct {
	name string
	decl string // as `swift demangle --compact` names it
	fn   Func
	want string
}{
	{
		name: "an extension of a type in the same module mangles like the type's own body",
		decl: "mfix.MHost.sameModule() -> Swift.Int",
		fn:   Func{Module: "mfix", Nominal: "MHost", NominalKind: Struct, Name: "sameModule", Result: "Swift.Int"},
		want: "$s4mfix5MHostV10sameModuleSiyF",
	},
	{
		name: "a retargeted extension of a local type keeps the component and it holds the new module",
		decl: "(extension in MMoved):mfix.MHost.movedLocal() -> Swift.Int",
		fn:   Func{Module: "MMoved", Nominal: "MHost", NominalKind: Struct, NominalModule: "mfix", Name: "movedLocal", Result: "Swift.Int"},
		want: "$s4mfix5MHostV6MMovedE10movedLocalSiyF",
	},
	{
		name: "an extension of another module's type carries the extending module",
		decl: "(extension in mfix):Foundation.UUID.mfixForeignPlain() -> Swift.Int",
		fn:   Func{Module: "mfix", Nominal: "UUID", NominalKind: Struct, NominalModule: "Foundation", Name: "mfixForeignPlain", Result: "Swift.Int"},
		want: "$s10Foundation4UUIDV4mfixE0C12ForeignPlainSiyF",
	},
	{
		name: "retargeting that extension to the extended type's module removes the component",
		decl: "Foundation.UUID.mfixForeignMoved() -> Swift.Int",
		fn:   Func{Module: "Foundation", Nominal: "UUID", NominalKind: Struct, NominalModule: "Foundation", Name: "mfixForeignMoved", Result: "Swift.Int"},
		want: "$s10Foundation4UUIDV16mfixForeignMovedSiyF",
	},
	{
		name: "a protocol extension carries the component even in its own module",
		decl: "(extension in mfix):mfix.PSpec.plainDefault() -> Swift.Int",
		fn:   Func{Module: "mfix", Nominal: "PSpec", NominalKind: Protocol, Name: "plainDefault", Result: "Swift.Int"},
		want: "$s4mfix5PSpecPAAE12plainDefaultSiyF",
	},
	{
		name: "retargeting a protocol extension to its own module changes nothing",
		decl: "(extension in mfix):mfix.PSpec.movedHome() -> Swift.Int",
		fn:   Func{Module: "mfix", Nominal: "PSpec", NominalKind: Protocol, NominalModule: "mfix", Name: "movedHome", Result: "Swift.Int"},
		want: "$s4mfix5PSpecPAAE9movedHomeSiyF",
	},
	{
		name: "retargeting a protocol extension elsewhere moves what the component holds",
		decl: "(extension in PMoved):mfix.PSpec.movedAway() -> Swift.Int",
		fn:   Func{Module: "PMoved", Nominal: "PSpec", NominalKind: Protocol, NominalModule: "mfix", Name: "movedAway", Result: "Swift.Int"},
		want: "$s4mfix5PSpecP6PMovedE9movedAwaySiyF",
	},
	{
		name: "a member of a retargeted struct, which is not an extension at all",
		decl: "MMoved.MMovedStruct.member() -> Swift.Int",
		fn:   Func{Module: "MMoved", Nominal: "MMovedStruct", NominalKind: Struct, Name: "member", Result: "Swift.Int"},
		want: "$s6MMoved0A6StructV6memberSiyF",
	},
	{
		name: "a retargeted top-level function, which is not an extension either",
		decl: "MMoved.movedFree(Swift.Int) -> Swift.Int",
		fn:   Func{Module: "MMoved", Name: "movedFree", Params: []string{"Swift.Int"}, Result: "Swift.Int"},
		want: "$s6MMoved9movedFreeyS2iF",
	},
	{
		name: "throws inside an extension of the same module",
		decl: "mfix.Thrower.mayThrow(named: Swift.String) throws -> Swift.Int",
		fn: Func{Module: "mfix", Nominal: "Thrower", NominalKind: Struct, Name: "mayThrow",
			Labels: []string{"named"}, Params: []string{"Swift.String"}, Result: "Swift.Int", Throws: true},
		want: "$s4mfix7ThrowerV8mayThrow5namedSiSS_tKF",
	},
	{
		name: "the throws marker precedes the generic signature",
		decl: "mfix.genThrow<A>(A) throws -> Swift.Int",
		fn: Func{Module: "mfix", Name: "genThrow", GenericParams: []string{"T"},
			Params: []string{"T"}, Result: "Swift.Int", Throws: true},
		want: "$s4mfix8genThrowySixKlF",
	},
	{
		name: "the throws marker precedes the requirements too",
		decl: "mfix.genThrowReq<A where A: Swift.Hashable>(A) throws -> Swift.Int",
		fn: Func{Module: "mfix", Name: "genThrowReq", GenericParams: []string{"T"},
			Requirements: []Requirement{{Subject: "T", Protocol: "Swift.Hashable"}},
			Params:       []string{"T"}, Result: "Swift.Int", Throws: true},
		want: "$s4mfix11genThrowReqySixKSHRzlF",
	},
}

// TestManglingModuleShapes holds the measured shapes without needing a
// compiler. TestManglingModuleAgainstCompiler is the one with teeth; this one
// keeps the table honest on a machine that cannot run it.
func TestManglingModuleShapes(t *testing.T) {
	for _, tt := range measuredShapes {
		t.Run(tt.name, func(t *testing.T) {
			got, err := MangleFunc(tt.fn)
			if err != nil {
				t.Fatalf("MangleFunc: %v", err)
			}
			if got != tt.want {
				t.Errorf("MangleFunc = %q\n           want %q", got, tt.want)
			}
		})
	}
}

// TestRetargetedNominalWordSubstitution covers the non-extension half of the
// attribute, which is 944 of the 2,160 blocks in MacOSX27.0.sdk and the half an
// implementation written on the extension path never reaches.
//
// A retargeted type almost always shares a word with the module it is
// retargeted to, because the retarget is what a submodule does to its umbrella:
// SwiftUICore to SwiftUI, CoreAIDelegates to CoreAIRuntime. So the metadata
// symbol of a moved type is the case where a mangler that concatenates
// length-prefixed identifiers, rather than consulting the word table, emits a
// symbol that does not exist.
func TestRetargetedNominalWordSubstitution(t *testing.T) {
	cases := []struct {
		name string
		got  func() (string, error)
		want string
	}{
		{"type metadata", func() (string, error) { return MangleMetadataSymbol("MMoved", "MMovedStruct", Struct, nil) }, "$s6MMoved0A6StructVN"},
		{"metadata accessor", func() (string, error) { return MangleMetadataAccessor("MMoved", "MMovedStruct", Struct, nil) }, "$s6MMoved0A6StructVMa"},
		{"initializer", func() (string, error) {
			return MangleInitializer(Init{Module: "MMoved", Nominal: "MMovedStruct", NominalKind: Struct, Labels: []string{"v"}, Params: []string{"Swift.Int"}})
		}, "$s6MMoved0A6StructV1vACSi_tcfC"},
		{"property getter", func() (string, error) {
			return MangleAccessor(Property{Module: "MMoved", Nominal: "MMovedStruct", NominalKind: Struct, Name: "v", Type: "Swift.Int"}, Get)
		}, "$s6MMoved0A6StructV1vSivg"},
		{"property setter", func() (string, error) {
			return MangleAccessor(Property{Module: "MMoved", Nominal: "MMovedStruct", NominalKind: Struct, Name: "v", Type: "Swift.Int"}, Set)
		}, "$s6MMoved0A6StructV1vSivs"},
		{"struct metadata of a name sharing no word", func() (string, error) { return MangleMetadataSymbol("mfix", "MHost", Struct, nil) }, "$s4mfix5MHostVN"},
		{"protocol descriptor sharing a word with its module", func() (string, error) { return MangleProtocolDescriptor("wfx", "wfxSpec") }, "$s3wfx0A4SpecMp"},
		{"class metadata sharing a word with its module", func() (string, error) { return MangleMetadataSymbol("wfx", "wfxCls", Class, nil) }, "$s3wfx0A3ClsCN"},
		{"enum metadata sharing a word with its module", func() (string, error) { return MangleMetadataSymbol("wfx", "wfxEnum", Enum, nil) }, "$s3wfx0A4EnumON"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := c.got()
			if err != nil {
				t.Fatal(err)
			}
			if got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

// TestExistentialRepeatIsTwoReferences pins the substitution shape of a
// repeated existential, which the protocol-receiver work above shares a code
// path with. The composite takes no entity index: the second mention is the
// module and the name as two back-references, not one reference to a protocol.
// Measured, zfx.ZHost.two(p: any ZSpec, q: any ZSpec).
func TestExistentialRepeatIsTwoReferences(t *testing.T) {
	got, err := MangleFunc(Func{
		Module: "zfx", Nominal: "ZHost", NominalKind: Struct, Name: "two",
		Labels: []string{"p", "q"},
		Params: []string{"any zfx.ZSpec", "any zfx.ZSpec"},
		Result: "Swift.Int",
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := "$s3zfx5ZHostV3two1p1qSiAA5ZSpec_p_AaG_ptF"; got != want {
		t.Errorf("MangleFunc = %q\n           want %q", got, want)
	}
}

// TestManglingModuleRefusals holds the new refusals to their exact strings.
func TestManglingModuleRefusals(t *testing.T) {
	cases := []struct {
		name string
		call func() (string, error)
		want string
	}{
		{
			name: "a nominal module with no nominal type",
			call: func() (string, error) {
				return MangleFunc(Func{Module: "m", Name: "f", NominalModule: "other", Result: "Swift.Int"})
			},
			want: `mangle func m.f: nominal module "other" with no nominal type`,
		},
		{
			name: "a protocol is not a nominal kind a metadata symbol has",
			call: func() (string, error) { return MangleMetadataSymbol("m", "P", Protocol, nil) },
			want: `metadata for m.P: invalid nominal kind "P"`,
		},
		{
			name: "an unknown receiver kind",
			call: func() (string, error) {
				return MangleFunc(Func{Module: "m", Nominal: "T", NominalKind: Nominal("Q"), Name: "f", Result: "Swift.Int"})
			},
			want: `mangle func m.f: invalid nominal kind "Q"`,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := c.call()
			if err == nil {
				t.Fatalf("no error, got symbol %q", got)
			}
			if err.Error() != c.want {
				t.Fatalf("error = %q, want %q", err.Error(), c.want)
			}
		})
	}
}
