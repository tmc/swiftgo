package swiftinterface

import (
	"reflect"
	"strings"
	"testing"
)

// The T1a gates: what a generic signature parses into, and which requirement
// kind a refusal names.
//
// Most inputs are copied verbatim out of a .swiftinterface shipped in the
// command line tools SDK, under /Library/Developer/CommandLineTools/SDKs/
// MacOSX26.5.sdk, with nothing but leading indentation removed. The claim was
// measured over all 888 interfaces there, matching each input as a fixed
// string:
//
//	F=$(find $SDK -name '*.swiftinterface')
//	grep -rlF -- "<input>" $F
//
// Ten rows are quoted that way — unconstrainedFunc, conformanceRequirement,
// sameTypeRequirement, layoutRequirementFunc, layoutRequirementStruct,
// superclassOfAnotherModuleReadsAsConformance, dependentMemberAndSubstitution,
// operatorNamedAngleBracket, varWithBoundGenericTypeIsStillMarked and
// emitIntoClientOutranksTheRequirement — and each was found in four of the 888
// files. The two lines superclassRequirement is assembled from were found in
// four each as well.
//
// Two more rows are copied out of the interface swiftc emits for
// internal/fixture/fixture.swift, built by buildFixture:
// specializeAttributeIsNotARequirement and boundGenericParamIsNotASignature.
//
// The rest are synthesized, and each is synthesized for a measured reason:
//
//   - superclassRequirement joins two verbatim lines from one SDK interface,
//     RealityFoundation, with a closing brace between them. A superclass
//     requirement is spelled exactly like a conformance, so telling the two
//     apart needs the class declaration as well as the constraint, and no
//     single line carries both.
//   - nestedGenericParent, nonGenericParentTakesNoDepth and
//     memberOfGenericExtension state what a declaration inherits from the
//     declaration it stands inside, which again is not one line.
//   - dependentMemberChain spells a two-component member, "T.Iterator.Element".
//     The SDK prints 25306 dependent-member occurrences and this parser must
//     read a chain as one member rather than two, which is a property of the
//     spelling rather than of any one declaration.
//   - parameterPack is cut down from the WeatherKit spelling. The SDK prints
//     parameter packs only on declarations that are also async and carry three
//     or four requirements, and this row is about one fact: a list this parser
//     does not enumerate is recorded as unread rather than as absent.
//   - specializeOnTheDeclarationLine puts @_specialize on the declaration's own
//     line. No SDK interface prints it that way — measured as
//     `grep -hE '@_specialize\([^)]*where[^)]*\).*func '` over all 888,
//     which matched nothing — and the fixture prints it on the line above, so
//     the row above this one quotes that form and this one states that the
//     same text on one line is still not a requirement.
//
// Nothing in the SDK spells a constraint inside the generic parameter list:
// `grep -hE 'func [A-Za-z_][A-Za-z0-9_]*<[A-Za-z_][A-Za-z0-9_]* : [A-Za-z_.]+>\('`
// over all 888 interfaces matched nothing, because swiftc prints every
// constraint into the where clause. The inline form is accepted by the parser
// and is stated by inlineConstraint below, which is therefore synthesized too.

// genericCase is one statement of what a declaration's generic signature parses
// into and what Classify does with it. Every field is asserted, so a row says
// the whole answer rather than the part that happened to be interesting.
type genericCase struct {
	name   string
	module string
	// src is one or more interface lines. index selects the declaration to
	// assert; decls says how many the source must produce, so a row cannot
	// pass by parsing into something other than what it describes.
	src         string
	synthesized bool
	decls       int
	index       int

	wantParams        []GenericParam
	wantParamsUnread  bool
	wantContextUnread bool
	wantReqs          []Requirement
	wantExtReqs       []Requirement
	wantSubs          []Substitution
	wantDeps          []string
	wantVerdict       Verdict
	wantReason        string
}

var genericCases = []genericCase{
	// An unconstrained signature. It states no requirement, so there is no
	// kind to name and the answer is the one this tree gave before T1a.
	{
		name:   "unconstrainedFunc",
		module: "System",
		src:    "public func withPlatformString<Result>(_ body: (Swift.UnsafePointer<System.CInterop.PlatformChar>) throws -> Result) rethrows -> Result",
		decls:  1,
		wantParams: []GenericParam{
			{Name: "Result", Depth: 0, Index: 0},
		},
		wantSubs: []Substitution{
			{Site: SubstitutionParam, Index: 0, Generic: "Swift.UnsafePointer", Arguments: []string{"System.CInterop.PlatformChar"}},
		},
		wantVerdict: VerdictGeneric,
		wantReason:  "generic signature",
	},

	// One row per requirement kind. Each names its own kind, and the four
	// strings are held apart by TestT1aEveryRequirementKindHasItsOwnRefusal.
	{
		name:        "conformanceRequirement",
		module:      "Swift",
		src:         "public func _getDefaultErrorCode<T>(_ error: T) -> Swift.Int where T : Swift.Error",
		decls:       1,
		wantParams:  []GenericParam{{Name: "T", Depth: 0, Index: 0}},
		wantReqs:    []Requirement{{Kind: RequirementConformance, Subject: "T", Object: "Swift.Error"}},
		wantVerdict: VerdictGenericRuntime,
		wantReason:  "conformance requirement T : Swift.Error; no witness table is acquired",
	},
	{
		// Two requirements, and the same-type one is spelled first. The
		// refusal names the first, so a signature does not report a
		// different kind depending on which requirement is read first.
		name:       "sameTypeRequirement",
		module:     "Combine",
		src:        "public func append<S>(_ elements: S) -> Combine.Publishers.Sequence<[Output], Combine.Just<Output>.Failure> where Output == S.Element, S : Swift.Sequence",
		decls:      1,
		wantParams: []GenericParam{{Name: "S", Depth: 0, Index: 0}},
		wantReqs: []Requirement{
			{Kind: RequirementSameType, Subject: "Output", Object: "S.Element"},
			{Kind: RequirementConformance, Subject: "S", Object: "Swift.Sequence"},
		},
		wantSubs: []Substitution{
			{Site: SubstitutionResult, Index: 0, Generic: "Combine.Publishers.Sequence", Arguments: []string{"[Output]", "Combine.Just<Output>.Failure"}},
			{Site: SubstitutionResult, Index: 0, Generic: "Combine.Just", Arguments: []string{"Output"}},
		},
		wantDeps:    []string{"S.Element"},
		wantVerdict: VerdictGenericRuntime,
		wantReason:  "same-type requirement Output == S.Element; no substitution map is formed",
	},
	{
		// A layout constraint, and the metatype negative in the same row:
		// "T.Type" is written as a member of a type parameter and names no
		// associated type, so it is not a dependent member.
		name:        "layoutRequirementFunc",
		module:      "Swift",
		src:         "@_transparent @unsafe public func _unsafeUncheckedDowncast<T>(_ x: Swift.AnyObject, to type: T.Type) -> T where T : AnyObject {",
		decls:       1,
		wantParams:  []GenericParam{{Name: "T", Depth: 0, Index: 0}},
		wantReqs:    []Requirement{{Kind: RequirementLayout, Subject: "T", Object: "AnyObject"}},
		wantVerdict: VerdictGenericRuntime,
		wantReason:  "layout requirement T : AnyObject; no layout constraint is read",
	},
	{
		// A nominal states requirements too, and its list stands after its
		// name rather than before its parameter list.
		name:        "layoutRequirementStruct",
		module:      "Swift",
		src:         "@frozen @unsafe public struct Unmanaged<Instance> where Instance : AnyObject {",
		decls:       1,
		wantParams:  []GenericParam{{Name: "Instance", Depth: 0, Index: 0}},
		wantReqs:    []Requirement{{Kind: RequirementLayout, Subject: "Instance", Object: "AnyObject"}},
		wantVerdict: VerdictGenericRuntime,
		wantReason:  "layout requirement Instance : AnyObject; no layout constraint is read",
	},
	{
		// "T : C" where C is a class. The syntax is the conformance one,
		// and the class declaration above it is the only thing that tells
		// them apart.
		name:        "superclassRequirement",
		module:      "RealityFoundation",
		synthesized: true,
		src: "open class __RKEntityTrigger : Swift.CustomStringConvertible {\n" +
			"}\n" +
			"public func __hasInteractionsForTrigger<T>(of objectType: T.Type) -> Swift.Bool where T : RealityFoundation.__RKEntityTrigger",
		decls:       2,
		index:       1,
		wantParams:  []GenericParam{{Name: "T", Depth: 0, Index: 0}},
		wantReqs:    []Requirement{{Kind: RequirementSuperclass, Subject: "T", Object: "RealityFoundation.__RKEntityTrigger"}},
		wantVerdict: VerdictGenericRuntime,
		wantReason:  "superclass requirement T : RealityFoundation.__RKEntityTrigger; no class metadata is resolved",
	},
	{
		// A class in another module is on no line of this file, so the
		// same constraint reads as a conformance. Both are refused; the
		// refusal names the kind that was read rather than one that was
		// guessed at.
		name:        "superclassOfAnotherModuleReadsAsConformance",
		module:      "RealityFoundation",
		src:         "public func __hasInteractionsForTrigger<T>(of objectType: T.Type) -> Swift.Bool where T : RealityFoundation.__RKEntityTrigger",
		decls:       1,
		wantParams:  []GenericParam{{Name: "T", Depth: 0, Index: 0}},
		wantReqs:    []Requirement{{Kind: RequirementConformance, Subject: "T", Object: "RealityFoundation.__RKEntityTrigger"}},
		wantVerdict: VerdictGenericRuntime,
		wantReason:  "conformance requirement T : RealityFoundation.__RKEntityTrigger; no witness table is acquired",
	},

	// Dependent members and substitutions.
	{
		// C.Element is named twice — as the metatype of a parameter and
		// inside the result's argument list — and recorded once.
		name:        "dependentMemberAndSubstitution",
		module:      "Swift",
		src:         "public func initializeMemory<C>(as type: C.Element.Type, from source: C) -> Swift.UnsafeMutablePointer<C.Element> where C : Swift.Collection",
		decls:       1,
		wantParams:  []GenericParam{{Name: "C", Depth: 0, Index: 0}},
		wantReqs:    []Requirement{{Kind: RequirementConformance, Subject: "C", Object: "Swift.Collection"}},
		wantSubs:    []Substitution{{Site: SubstitutionResult, Index: 0, Generic: "Swift.UnsafeMutablePointer", Arguments: []string{"C.Element"}}},
		wantDeps:    []string{"C.Element"},
		wantVerdict: VerdictGenericRuntime,
		wantReason:  "conformance requirement C : Swift.Collection; no witness table is acquired",
	},
	{
		name:        "dependentMemberChain",
		module:      "F",
		synthesized: true,
		src:         "public func drain<T>(_ v: T.Iterator.Element) -> T.Element",
		decls:       1,
		wantParams:  []GenericParam{{Name: "T", Depth: 0, Index: 0}},
		wantDeps:    []string{"T.Iterator.Element", "T.Element"},
		wantVerdict: VerdictGeneric,
		wantReason:  "generic signature",
	},

	// Depth and index.
	{
		// A member of a generic type: the parent's parameter is inherited
		// at depth 0 and the member's own stands one deeper, which is the
		// depth a mangled parameter carries.
		name:        "nestedGenericParent",
		module:      "F",
		synthesized: true,
		src: "public struct Box<T> {\n" +
			"  public func f<U>(_ v: U) -> T\n" +
			"}",
		decls: 2,
		index: 1,
		wantParams: []GenericParam{
			{Name: "T", Depth: 0, Index: 0, Inherited: true},
			{Name: "U", Depth: 1, Index: 0},
		},
		wantVerdict: VerdictGeneric,
		wantReason:  "generic signature",
	},
	{
		// A member of a non-generic type declares its own parameters at
		// depth 0: an enclosing declaration that contributes none does not
		// take a level.
		name:        "nonGenericParentTakesNoDepth",
		module:      "F",
		synthesized: true,
		src: "public struct Plain {\n" +
			"  public func f<U>(_ v: U) -> Swift.Int\n" +
			"}",
		decls:       2,
		index:       1,
		wantParams:  []GenericParam{{Name: "U", Depth: 0, Index: 0}},
		wantVerdict: VerdictGeneric,
		wantReason:  "generic signature",
	},
	{
		// An extension of a generic type does not spell the parameters it
		// constrains, so the context is recorded as unread rather than as
		// empty. Its requirements are retained without being classified:
		// the member is already refused for its scope.
		name:        "memberOfGenericExtension",
		module:      "F",
		synthesized: true,
		src: "extension F.Box : F.P where T : F.Q {\n" +
			"  public func carried() -> Swift.Int\n" +
			"}",
		decls:             1,
		wantContextUnread: true,
		wantExtReqs:       []Requirement{{Kind: RequirementConformance, Subject: "T", Object: "F.Q"}},
		wantVerdict:       VerdictUnsupportedShape,
		wantReason:        "member of extension F.Box; extension has conformance",
	},

	// A constraint spelled inside the parameter list is the same constraint
	// as one spelled in a where clause, and is not the same text.
	{
		name:        "inlineConstraint",
		module:      "F",
		synthesized: true,
		src:         "public func sum<S : Swift.Sequence>(_ s: S) -> Swift.Int",
		decls:       1,
		wantParams:  []GenericParam{{Name: "S", Depth: 0, Index: 0}},
		wantReqs:    []Requirement{{Kind: RequirementConformance, Subject: "S", Object: "Swift.Sequence", Inline: true}},
		wantVerdict: VerdictGenericRuntime,
		wantReason:  "conformance requirement S : Swift.Sequence; no witness table is acquired",
	},

	// Negatives. Each is a shape that must NOT read as a requirement.
	{
		// The fixture's form: @_specialize on the line above. The
		// attribute is an optimization hint the compiler emitted, and its
		// "where T == Swift.Int64" is not a constraint the declaration
		// states. Reading it as one would report a same-type requirement
		// on a declaration that has none.
		name:   "specializeAttributeIsNotARequirement",
		module: "swiftfixture",
		src: "@_specialize(exported: false, kind: full, where T == Swift.Int64)\n" +
			"public func genericIdentity<T>(_ val: T) -> T",
		decls:       1,
		wantParams:  []GenericParam{{Name: "T", Depth: 0, Index: 0}},
		wantVerdict: VerdictGeneric,
		wantReason:  "generic signature",
	},
	{
		// The same text on the declaration's own line. The where is inside
		// the attribute's parentheses, so it is not at top level and is not
		// a where clause.
		name:        "specializeOnTheDeclarationLine",
		module:      "swiftfixture",
		synthesized: true,
		src:         "@_specialize(exported: false, kind: full, where T == Swift.Int64) public func genericIdentity<T>(_ val: T) -> T",
		decls:       1,
		wantParams:  []GenericParam{{Name: "T", Depth: 0, Index: 0}},
		wantVerdict: VerdictGeneric,
		wantReason:  "generic signature",
	},
	{
		// A generic argument list at a use site is a substitution, not a
		// signature: the declaration abstracts over nothing.
		name:        "boundGenericParamIsNotASignature",
		module:      "swiftfixture",
		src:         "public func setContains(_ s: Swift.Set<Swift.Int>, _ v: Swift.Int) -> Swift.Bool",
		decls:       1,
		wantSubs:    []Substitution{{Site: SubstitutionParam, Index: 0, Generic: "Swift.Set", Arguments: []string{"Swift.Int"}}},
		wantVerdict: VerdictDirect,
		wantReason:  "direct call",
	},
	{
		// A name that is itself an angle bracket. There is no list to
		// enumerate, and the truncated name is what reaches the refusal:
		// no symbol is mangled from an operator.
		name:             "operatorNamedAngleBracket",
		module:           "Synchronization",
		src:              "@_alwaysEmitIntoClient @_transparent public static func < (lhs: Synchronization.WordPair, rhs: Synchronization.WordPair) -> Swift.Bool {",
		decls:            1,
		wantParamsUnread: true,
		wantVerdict:      VerdictNoSymbol,
		wantReason:       "no declaration name",
	},
	{
		// A parameter pack. The declaration is generic and its parameters
		// are not enumerated, which is a different answer from having
		// none.
		name:             "parameterPack",
		module:           "WeatherKit",
		synthesized:      true,
		src:              "public func weather<each T>(_ v: Swift.Int) -> Swift.Int",
		decls:            1,
		wantParamsUnread: true,
		wantVerdict:      VerdictGeneric,
		wantReason:       "generic signature",
	},
	{
		// A property applies generic arguments and declares no type
		// parameters. The coarse detector still marks it, which T1a leaves
		// exactly as it found it: reading a signature and deciding which
		// declarations are refused are separate changes, and moving both
		// at once would reclassify declarations no measurement covers.
		// This row is the checked-in statement of that over-refusal.
		name:        "varWithBoundGenericTypeIsStillMarked",
		module:      "PermissionKit",
		src:         "public var actions: Swift.Set<PermissionKit.CommunicationTopic.Action>",
		decls:       1,
		wantSubs:    []Substitution{{Site: SubstitutionResult, Index: 0, Generic: "Swift.Set", Arguments: []string{"PermissionKit.CommunicationTopic.Action"}}},
		wantVerdict: VerdictGeneric,
		wantReason:  "generic signature",
	},
	{
		// The attribute decides this one, not the signature. A refusal for
		// a requirement inserted above @_alwaysEmitIntoClient would take
		// it, and linkage is the more fundamental answer: there is no
		// symbol to call whatever the requirements say.
		name:       "emitIntoClientOutranksTheRequirement",
		module:     "System",
		src:        "@_alwaysEmitIntoClient public func writeAll<S>(_ sequence: S) throws -> Swift.Int where S : Swift.Sequence, S.Element == Swift.UInt8 {",
		decls:      1,
		wantParams: []GenericParam{{Name: "S", Depth: 0, Index: 0}},
		wantReqs: []Requirement{
			{Kind: RequirementConformance, Subject: "S", Object: "Swift.Sequence"},
			{Kind: RequirementSameType, Subject: "S.Element", Object: "Swift.UInt8"},
		},
		wantDeps:    []string{"S.Element"},
		wantVerdict: VerdictEmitIntoClient,
		wantReason:  "body is emitted into the client; no ABI symbol exists to call",
	},
}

// TestT1aGenericSignatureParse is the parse gate: what each spelling parses
// into, and what Classify does with it.
func TestT1aGenericSignatureParse(t *testing.T) {
	// The header names every synthesized case and why it cannot be quoted.
	// A new one added without naming it there turns this red.
	const wantSynthesized = 8
	got := 0
	for _, tt := range genericCases {
		if tt.synthesized {
			got++
		}
	}
	if got != wantSynthesized {
		t.Errorf("%d synthesized cases, want %d; the header must name each one", got, wantSynthesized)
	}

	for _, tt := range genericCases {
		t.Run(tt.name, func(t *testing.T) {
			d := classifyOne(t, tt.src, tt.module, tt.decls, tt.index)
			if !reflect.DeepEqual(d.GenericParams, tt.wantParams) {
				t.Errorf("GenericParams = %+v, want %+v", d.GenericParams, tt.wantParams)
			}
			if d.GenericParamsUnread != tt.wantParamsUnread {
				t.Errorf("GenericParamsUnread = %v, want %v", d.GenericParamsUnread, tt.wantParamsUnread)
			}
			if d.GenericContextUnread != tt.wantContextUnread {
				t.Errorf("GenericContextUnread = %v, want %v", d.GenericContextUnread, tt.wantContextUnread)
			}
			if !reflect.DeepEqual(d.GenericRequirements, tt.wantReqs) {
				t.Errorf("GenericRequirements = %+v, want %+v", d.GenericRequirements, tt.wantReqs)
			}
			if !reflect.DeepEqual(d.ExtensionRequirements, tt.wantExtReqs) {
				t.Errorf("ExtensionRequirements = %+v, want %+v", d.ExtensionRequirements, tt.wantExtReqs)
			}
			if !reflect.DeepEqual(d.Substitutions, tt.wantSubs) {
				t.Errorf("Substitutions = %+v, want %+v", d.Substitutions, tt.wantSubs)
			}
			var deps []string
			for _, m := range d.DependentMembers {
				deps = append(deps, m.String())
			}
			if !reflect.DeepEqual(deps, tt.wantDeps) {
				t.Errorf("DependentMembers = %q, want %q", deps, tt.wantDeps)
			}
			if d.Verdict != tt.wantVerdict || d.Reason != tt.wantReason {
				t.Errorf("Classify = %q (%s), want %q (%s)", d.Verdict, d.Reason, tt.wantVerdict, tt.wantReason)
			}
		})
	}
}

func TestConcreteGenericParameterTypeDoesNotMarkInitializerGeneric(t *testing.T) {
	const src = `public init(fileURLWithFileSystemRepresentation path: Swift.UnsafePointer<Swift.Int8>, isDirectory: Swift.Bool, relativeTo base: Foundation.URL?)`
	d := classifyOne(t, src, "Foundation", 1, 0)
	if d.Verdict == VerdictGeneric || d.Reason == "generic signature" {
		t.Fatalf("concrete UnsafePointer parameter misclassified as generic: verdict=%q reason=%q", d.Verdict, d.Reason)
	}
}

func TestNamedGenericFunctionWithConcretePointerRemainsGeneric(t *testing.T) {
	const src = `public func withUnsafeFileSystemRepresentation<ResultType>(_ block: (Swift.UnsafePointer<Swift.Int8>?) throws -> ResultType) rethrows -> ResultType`
	d := classifyOne(t, src, "Foundation", 1, 0)
	if d.Verdict != VerdictGeneric || d.Reason != "generic signature" {
		t.Fatalf("named ResultType signature was not classified as generic: verdict=%q reason=%q", d.Verdict, d.Reason)
	}
	if len(d.GenericParams) != 1 || d.GenericParams[0].Name != "ResultType" {
		t.Fatalf("GenericParams = %+v, want ResultType", d.GenericParams)
	}
}

func TestConcreteGenericResultTypeDoesNotMarkSubscriptGeneric(t *testing.T) {
	const src = `public subscript(index: Swift.Int) -> Swift.Array<Swift.Int>`
	d := classifyOne(t, src, "Swift", 1, 0)
	if d.Verdict == VerdictGeneric || d.Reason == "generic signature" {
		t.Fatalf("concrete generic result misclassified as generic: verdict=%q reason=%q", d.Verdict, d.Reason)
	}
}

// TestT1aEveryRequirementKindHasItsOwnRefusal is the refusal gate. Every
// requirement kind must reach Classify with a string of its own: a kind
// answered with another kind's message, or with the unconstrained
// "generic signature", tells a caller nothing about what stopped it. The
// C2c lesson is that an unasserted string is an unreachable one, so each is
// asserted whole rather than by substring.
func TestT1aEveryRequirementKindHasItsOwnRefusal(t *testing.T) {
	tests := []struct {
		kind   RequirementKind
		module string
		src    string
		want   string
	}{
		{
			kind:   RequirementConformance,
			module: "Swift",
			src:    "public func _getDefaultErrorCode<T>(_ error: T) -> Swift.Int where T : Swift.Error",
			want:   "conformance requirement T : Swift.Error; no witness table is acquired",
		},
		{
			kind:   RequirementSameType,
			module: "Combine",
			src:    "public func append<S>(_ elements: S) -> Combine.Publishers.Sequence<[Output], Combine.Just<Output>.Failure> where Output == S.Element, S : Swift.Sequence",
			want:   "same-type requirement Output == S.Element; no substitution map is formed",
		},
		{
			kind:   RequirementLayout,
			module: "Swift",
			src:    "@_transparent @unsafe public func _unsafeUncheckedDowncast<T>(_ x: Swift.AnyObject, to type: T.Type) -> T where T : AnyObject {",
			want:   "layout requirement T : AnyObject; no layout constraint is read",
		},
		{
			kind:   RequirementSuperclass,
			module: "RealityFoundation",
			src: "open class __RKEntityTrigger : Swift.CustomStringConvertible {\n" +
				"}\n" +
				"public func __hasInteractionsForTrigger<T>(of objectType: T.Type) -> Swift.Bool where T : RealityFoundation.__RKEntityTrigger",
			want: "superclass requirement T : RealityFoundation.__RKEntityTrigger; no class metadata is resolved",
		},
	}

	// Every kind the package declares must be in the table. A kind added to
	// the parser without a refusal of its own would otherwise fall through
	// to the conformance message, which is exactly the collapse this gate
	// exists to prevent.
	declared := []RequirementKind{
		RequirementConformance, RequirementSameType, RequirementLayout, RequirementSuperclass,
	}
	covered := map[RequirementKind]bool{}
	for _, tt := range tests {
		covered[tt.kind] = true
	}
	for _, k := range declared {
		if !covered[k] {
			t.Errorf("requirement kind %q reaches no refusal in this table", k)
		}
	}

	seen := map[string]RequirementKind{}
	for _, tt := range tests {
		t.Run(string(tt.kind), func(t *testing.T) {
			index := 0
			decls := 1
			if strings.Contains(tt.src, "\n") {
				index, decls = 1, 2
			}
			d := classifyOne(t, tt.src, tt.module, decls, index)
			r, ok := unhonouredRequirement(d)
			if !ok {
				t.Fatalf("no requirement was read, so this row asserts nothing about %q", tt.kind)
			}
			if r.Kind != tt.kind {
				t.Fatalf("read requirement kind %q, want %q", r.Kind, tt.kind)
			}
			if d.Verdict != VerdictGenericRuntime {
				t.Errorf("Verdict = %q, want %q", d.Verdict, VerdictGenericRuntime)
			}
			if d.Reason != tt.want {
				t.Errorf("Reason = %q, want %q", d.Reason, tt.want)
			}
			if d.Reason == "generic signature" {
				t.Errorf("%q was answered with the unconstrained message", tt.kind)
			}
		})
		if other, dup := seen[tt.want]; dup {
			t.Errorf("requirement kinds %q and %q share the refusal %q", other, tt.kind, tt.want)
		}
		seen[tt.want] = tt.kind
	}
}

// TestT1aAttributeWhereIsNotARequirement holds the one confound the fixture
// proves is real: @_specialize spells a where clause inside its own
// parentheses. A parser that found " where " with strings.Index rather than at
// top level reads an optimization hint as a constraint the declaration states,
// and reports a same-type requirement on a declaration that has none.
func TestT1aAttributeWhereIsNotARequirement(t *testing.T) {
	const specialize = "@_specialize(exported: false, kind: full, where T == Swift.Int64)"
	tests := []struct {
		name string
		src  string
	}{
		{
			name: "attributeOnItsOwnLine",
			src:  specialize + "\npublic func genericIdentity<T>(_ val: T) -> T",
		},
		{
			name: "attributeOnTheDeclarationLine",
			src:  specialize + " public func genericIdentity<T>(_ val: T) -> T",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := classifyOne(t, tt.src, "swiftfixture", 1, 0)
			if len(d.GenericRequirements) != 0 {
				t.Fatalf("read %+v out of an attribute; the declaration states no requirement", d.GenericRequirements)
			}
			if d.Verdict != VerdictGeneric || d.Reason != "generic signature" {
				t.Errorf("Classify = %q (%s), want %q (generic signature)", d.Verdict, d.Reason, VerdictGeneric)
			}
		})
	}
}

// classifyOne parses src, requires it to produce exactly decls declarations,
// and returns the one at index, classified.
func classifyOne(t *testing.T, src, module string, decls, index int) *Decl {
	t.Helper()
	parsed, err := Parse(strings.NewReader(src+"\n"), module)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(parsed.Decls) != decls {
		t.Fatalf("Parse produced %d declarations, want %d", len(parsed.Decls), decls)
	}
	d := &parsed.Decls[index]
	Classify(d, 0)
	return d
}
