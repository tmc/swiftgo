package swiftinterface

import (
	"strings"
	"testing"
)

// TestCorpus classifies declarations against the .swiftinterface files shipped
// in the command line tools SDK, under
// /Library/Developer/CommandLineTools/SDKs/MacOSX26.5.sdk.
//
// The table is mixed, and each entry says which kind it is. Most inputs are
// copied verbatim out of a shipping interface, with nothing but leading
// indentation removed; those carry a real module name and no mark. The
// fourteen entries marked synthesized are written here rather than quoted,
// each cut down to the one shape whose classification it states:
//
//	objcFunc, objcVar, keyPathParam, keyPathResult — module "F"
//	rethrowsIsRefused, storedProperty, addressorAccessors,
//	coroutineAccessors, getSetAccessors — module "Swift"
//	mutatingIsRefused, staticIsRefused, keywordInsideNameIsNotAFlag —
//	module "System"
//	arrayOfStringParam — module "NaturalLanguage"
//	arrayOfArrayParam — module "Corpus"
//
// A synthesized entry's module names the interface whose declarations it is
// written to resemble, not a file the line was found in; "Corpus" names no
// interface at all. Every one of them encodes a refusal or an over-refusal
// nothing else in the table covers, so none may be dropped: deleting one
// deletes the only statement of what Classify must do with that shape.
// Whether the SDK prints a verbatim line of the same shape has not been
// measured for these fourteen; a later pass may replace one with such a line,
// but may not remove the case.
//
// The verbatim claim was measured over all 888 .swiftinterface files in the
// SDK, matching each input as a fixed string with leading indentation stripped:
//
//	grep -rlF -- "<input>" $(find $SDK -name '*.swiftinterface')
//
// The three accessor entries are marked because their braces hold an assembled
// accessor set. coroutineAccessors and getSetAccessors quote a real declaration
// line, and no interface prints that line above those accessors.
//
// The gate is the refusals. A declaration this project cannot reach must not
// parse into something Classify calls bindable: a String, an Array or a
// variadic parameter bound as though it were a pointer produces a call that
// looks plausible and reads garbage, which is the failure the specifications
// exist to prevent. See Reachability, section 2, and Stdlib types, section 3.
func TestCorpus(t *testing.T) {
	tests := []struct {
		name string
		// module names the .swiftinterface the line came from,
		// or, when synthesized is set, the one it imitates.
		module string
		input  string
		// synthesized is true where input is not verbatim SDK
		// text. The header names every such case and why it
		// cannot be quoted.
		synthesized bool
		// wantDecl is false where the line declares nothing Parse
		// records. It must never be a line Parse turns into a
		// bindable declaration.
		wantDecl bool
		want     Verdict
	}{
		// Reachable: integers, Bool, enums and opaque struct types
		// travel in general-purpose registers.
		{
			name:     "intParamsIntResult",
			module:   "hvf",
			input:    "public func column(axis: Swift.Int, extremum: hvf.AxisExtremum) -> Swift.Int",
			wantDecl: true,
			want:     VerdictDirect,
		},
		{
			name:     "noParamsBoolResult",
			module:   "AppleArchive",
			input:    "public func decryptAttributes() -> Swift.Bool",
			wantDecl: true,
			want:     VerdictDirect,
		},
		{
			name:     "opaqueStructParam",
			module:   "CoreMedia",
			input:    "public func containsTime(_ time: CoreMedia.CMTime) -> Swift.Bool",
			wantDecl: true,
			want:     VerdictDirect,
		},
		// Deinitializers. Every class in a framework interface has one,
		// and until Parse read the keyword none of them parsed at all.
		{
			name:     "deinitObjC",
			module:   "Swift",
			input:    "@objc deinit",
			wantDecl: true,
			want:     VerdictDeinitializer,
		},
		{
			name:     "deinitBare",
			module:   "Swift",
			input:    "deinit",
			wantDecl: true,
			want:     VerdictDeinitializer,
		},
		{
			// The deinit reason comes before the attributes on
			// purpose: no attribute makes a deinitializer callable,
			// and inlinable is the shallower answer here.
			name:     "deinitInlinable",
			module:   "Swift",
			input:    "@objc @inlinable deinit {}",
			wantDecl: true,
			want:     VerdictDeinitializer,
		},
		{
			// "deinitialize" is not "deinit". Reading it as one
			// would refuse a method for a reason that is not true
			// of it, so the inlinable answer is the gate: a
			// deinitializer verdict here is the over-refusal.
			name:     "deinitializeIsNotADeinit",
			module:   "Swift",
			input:    "@inlinable @_preInverseGenerics public func deinitialize(count: Swift.Int) -> Swift.UnsafeMutableRawPointer {",
			wantDecl: true,
			want:     VerdictInlinable,
		},
		{
			// A call inside an inlinable body, not a declaration.
			// The identifier begins with an underscore, so the
			// keyword's leading boundary is what rejects it.
			name:     "deinitOnExecutorCallIsNotADecl",
			module:   "Swift",
			input:    "_deinitOnExecutor(object, work, executor, flags)",
			wantDecl: false,
		},

		// @objc members. The ObjC entry point is a local symbol reached
		// by selector, with self in x0 rather than x20.
		{
			name:        "objcFunc",
			module:      "F",
			input:       "@objc public func objcPing(_ x: Swift.Int) -> Swift.Int",
			synthesized: true,
			wantDecl:    true,
			want:        VerdictObjCEntry,
		},
		{
			name:        "objcVar",
			module:      "F",
			input:       "@objc public var objcCount: Swift.Int {",
			synthesized: true,
			wantDecl:    true,
			want:        VerdictObjCEntry,
		},
		{
			// The @objc check runs after the attribute loop, so a
			// declaration that is also emitted into the client
			// reports that instead: the shallower entry-point
			// question does not arise for a body with no symbol.
			name:     "objcAlwaysEmitIntoClient",
			module:   "AppKit",
			input:    "@objc @_alwaysEmitIntoClient dynamic public var isBlocked: Swift.Bool {",
			wantDecl: true,
			want:     VerdictEmitIntoClient,
		},
		{
			// @nonobjc says the opposite of @objc and must not be
			// swallowed by the prefix match. This declaration is
			// refused for its Array parameter, as it was before.
			name:     "nonobjcIsNotObjC",
			module:   "NaturalLanguage",
			input:    "@nonobjc public func predictedLabelHypotheses(forTokens tokens: [Swift.String], maximumCount maxCount: Swift.Int) -> [[Swift.String : Swift.Double]]",
			wantDecl: true,
			want:     VerdictUnmeasured,
		},

		// Key paths. The value is runtime-built and its accessors are
		// local symbols, so neither direction of the boundary works.
		{
			name:        "keyPathParam",
			module:      "F",
			input:       "public func get(_ kp: Swift.KeyPath<F.Pt, Swift.Int>) -> Swift.Int",
			synthesized: true,
			wantDecl:    true,
			want:        VerdictKeyPath,
		},
		{
			name:        "keyPathResult",
			module:      "F",
			input:       "public func path() -> Swift.KeyPath<F.Pt, Swift.Int>",
			synthesized: true,
			wantDecl:    true,
			want:        VerdictKeyPath,
		},
		{
			// AnyKeyPath, PartialKeyPath, WritableKeyPath and
			// ReferenceWritableKeyPath all end in the same word.
			// This one is inlinable as well, which answers first.
			name:     "anyKeyPathInlinable",
			module:   "Swift",
			input:    "@inlinable public func appending(path: Swift.AnyKeyPath) -> Swift.AnyKeyPath? {",
			wantDecl: true,
			want:     VerdictInlinable,
		},
		{
			// String.Index is a trivial index struct, not a String.
			// Refusing it would be over-refusal on a name.
			name:     "stringIndexIsNotAString",
			module:   "Swift",
			input:    "public func distance(from start: Swift.String.Index, to end: Swift.String.Index) -> Swift.Int",
			wantDecl: true,
			want:     VerdictDirect,
		},
		{
			// This case wanted VerdictDirect, on the reasoning that a
			// throwing function is called the same way a non-throwing
			// one is. It is, and the answer was still wrong: the call
			// returns an error in x21 that no binding extracted and
			// nothing released, so "direct" claimed a binding that
			// would drop and leak every thrown error.
			//
			// B4 measured that protocol — x21 zeroed before the call
			// and read after it, the box at +1, exactly one
			// swift_errorRelease — and the throws refusal was
			// lifted. So the value here is now VerdictDirect, and
			// the case's name records what it used to assert rather
			// than what it does.
			//
			// The name is kept rather than the case being replaced,
			// because the hazard it was written for has not gone
			// away, it has moved: what stops a thrown error being
			// dropped is no longer this verdict but the generated
			// binding's release, gated by
			// TestB4ThrownErrorReleasedExactlyOnce and by the
			// "the thrown error released twice" mutation. If that
			// gate is ever removed, this line becomes a licence to
			// leak again. See "## Changed expectations" in the B4
			// record.
			//
			// This particular declaration is still not bound: the
			// existential parameter is refused by the generator,
			// which is a separate answer from the classifier's.
			name:     "throwsIsRefused",
			module:   "System",
			input:    "public func encode(to encoder: any Swift.Encoder) throws",
			wantDecl: true,
			want:     VerdictDirect,
		},
		{
			// rethrows is throwing for this purpose: it throws when
			// its argument does, so the error register is live. It is
			// also byte-identical to throws in the mangled name —
			// measured, two modules differing only in the keyword
			// produce the same symbol set — so B4 could not admit one
			// without the other and did not try.
			//
			// What refuses it now is the thing rethrows requires: a
			// function-type parameter. The value moved from
			// throws-unmeasured to callback-swift; the declaration is
			// no more bound than it was.
			name:        "rethrowsIsRefused",
			module:      "Swift",
			input:       "public func withLock(_ body: () -> Swift.Int) rethrows -> Swift.Int",
			synthesized: true,
			wantDecl:    true,
			want:        VerdictCallbackSwift,
		},
		{
			name:        "mutatingIsRefused",
			module:      "System",
			input:       "public mutating func removeLast() -> Swift.Int",
			synthesized: true,
			wantDecl:    true,
			want:        VerdictMutatingSelf,
		},
		{
			name:        "staticIsRefused",
			module:      "System",
			input:       "public static func makeDefault() -> Swift.Int",
			synthesized: true,
			wantDecl:    true,
			want:        VerdictMetatypeSelf,
		},
		{
			// The flags refuse, so a false positive withholds a
			// binding silently. A declaration named for one of the
			// keywords must not trip it: Contains would have read
			// "staticSize" as static.
			name:        "keywordInsideNameIsNotAFlag",
			module:      "System",
			input:       "public func staticSize(rethrowsCount x: Swift.Int) -> Swift.Int",
			synthesized: true,
			wantDecl:    true,
			want:        VerdictDirect,
		},

		// Admitted: a bare String. It travels in two integer words,
		// at +0 as a parameter and +1 as a result, both measured.
		// A String inside anything else is still refused below.
		{
			name:     "stringParam",
			module:   "_StringProcessing",
			input:    "public func contains(captureNamed name: Swift.String) -> Swift.Bool",
			wantDecl: true,
			want:     VerdictDirect,
		},
		{
			name:     "optionalStringParam",
			module:   "Accelerate",
			input:    "public func argumentCount(forFunction function: Swift.String? = nil) -> Swift.Int",
			wantDecl: true,
			want:     VerdictUnmeasured,
		},

		// Refused: Array, in both spellings, and a container of
		// Strings, which is no more constructible than a String.
		{
			name:     "arraySugarOfStringsParam",
			module:   "NaturalLanguage",
			input:    "@nonobjc public func predictedLabelHypotheses(forTokens tokens: [Swift.String], maximumCount maxCount: Swift.Int) -> [[Swift.String : Swift.Double]]",
			wantDecl: true,
			want:     VerdictUnmeasured,
		},
		{
			// An Array of a nominal stays refused after B3c, and
			// the reason changed: the Array itself is measured —
			// one integer register, +0 in and +1 out — and the
			// element is what is not. CMTaggedBuffer's stride is
			// part of its ABI only if it is frozen, and this line
			// does not say that it is, so laying a buffer out at a
			// guessed stride is what admitting it would mean.
			// B3e changed nothing here. A variadic is lowered
			// through the Array path now, and this is not a
			// variadic; the Array RESULT of this declaration is
			// Swift.Bool, and what is refused is the Array
			// PARAMETER's element. An Array result of a measured
			// element is bound — swiftfixture..g1mxEchoInts
			// returns [Swift.Int] — so the verdict below is about
			// CMTaggedBuffer and nothing else.
			name:     "arrayResult",
			module:   "CoreMedia",
			input:    "public func appendTaggedBuffers(_ taggedBuffers: [CoreMedia.CMTaggedBuffer], withPresentationTime: CoreMedia.CMTime) -> Swift.Bool",
			wantDecl: true,
			want:     VerdictUnmeasured,
		},
		{
			// An Array of a measured element is admitted, so each
			// element type that is not measured must be refused for
			// what the element is rather than for being an Array.
			name:        "arrayOfStringParam",
			module:      "NaturalLanguage",
			input:       "public func tagHypotheses(_ tokens: [Swift.String]) -> Swift.Int",
			synthesized: true,
			wantDecl:    true,
			want:        VerdictUnmeasured,
		},
		{
			name:        "arrayOfArrayParam",
			module:      "Corpus",
			input:       "public func flatten(_ rows: [[Swift.Int]]) -> Swift.Int",
			synthesized: true,
			wantDecl:    true,
			want:        VerdictUnmeasured,
		},

		// Variadic. Swift builds an Array at the call site and hands
		// the callee that one Array — measured in B3e, where the
		// optimizer merges f(_ xs: Int...) with f(_ xs: [Int]) into a
		// single body — so a variadic is admitted exactly when an
		// Array of the same element is. No C-style variadic call is
		// emitted for one.
		{
			// Accelerate's Shape, a struct conforming to
			// ExpressibleByArrayLiteral. Admitted since B3e, and a
			// real line: the frozen SDK does hold variadics of a
			// measured element.
			//
			//	grep -rhoE 'public [^)]*(Swift\.Int|Swift\.Float|Swift\.Double)\.\.\.' \
			//	  /Library/Developer/CommandLineTools/SDKs/MacOSX26.5.sdk \
			//	  --include='*.swiftinterface' | sort -u
			//
			// returns 16 distinct forms. Over the whole variadic
			// population of the frozen SDK — 164 distinct public
			// or open declarations carrying an ellipsis — 14 flip
			// from unmeasured to direct under B3e and 150 keep
			// their verdict. See the B3e record, § SDK impact.
			name:     "variadicIntArrayLiteral",
			module:   "Accelerate",
			input:    "public init(arrayLiteral elements: Swift.Int...)",
			wantDecl: true,
			want:     VerdictDirect,
		},
		{
			// The one Swift.Float variadic in the frozen SDK.
			// Float is measured inside an Array, so the variadic
			// of it is admitted for the same reason Int is.
			name:     "variadicFloatArrayLiteral",
			module:   "RealityFoundation",
			input:    "public init(arrayLiteral elements: Swift.Float...)",
			wantDecl: true,
			want:     VerdictDirect,
		},
		{
			// A variadic followed by a defaulted trailing
			// parameter, feeding a nominal result. The default
			// belongs to the caller, so the ABI entry still takes
			// both parameters, and MLTensor is an opaque nominal
			// that travels indirectly like any other.
			name:     "variadicIntThenDefaulted",
			module:   "CoreML",
			input:    "public func sum(alongAxes axes: Swift.Int..., keepRank: Swift.Bool = false) -> CoreML.MLTensor",
			wantDecl: true,
			want:     VerdictDirect,
		},
		{
			// A CVarArg variadic is the one that really is a C
			// variadic call, and it stays refused: the element is
			// an existential, which is nothing an Array buffer
			// here can hold.
			name:     "variadicCVarArg",
			module:   "_DarwinFoundation2",
			input:    "public func dprintf(_ fd: Swift.Int, _ format: Swift.UnsafePointer<Swift.Int8>, _ args: any Swift.CVarArg...) -> Swift.Int32",
			wantDecl: true,
			want:     VerdictUnmeasured,
		},
		{
			// Still refused after B3e, and for the element rather
			// than for the ellipsis: no buffer of UInt8 was built
			// and compared, so UInt8 is not one of the four
			// element types measured inside an Array.
			name:     "variadicUInt8",
			module:   "CoreMIDI",
			input:    "public func append(_ midiBytes: Swift.UInt8...)",
			wantDecl: true,
			want:     VerdictUnmeasured,
		},
		{
			name:     "variadicUInt32",
			module:   "CoreMIDI",
			input:    "public func append(_ midiWords: Swift.UInt32...)",
			wantDecl: true,
			want:     VerdictUnmeasured,
		},

		// Refused: inlinable, and refused for a reason that expires.
		// The symbol usually exists; nothing here can name it. See
		// TestInlinableLinkageIsNotEmitIntoClient below.
		{
			name:     "inlinable",
			module:   "MLCompute",
			input:    "@inlinable public func reshape(shape: [Swift.Int], source: MLCompute.MLCTensor) -> MLCompute.MLCTensor? {",
			wantDecl: true,
			want:     VerdictInlinable,
		},
		{
			name:     "alwaysEmitIntoClient",
			module:   "System",
			input:    "@_alwaysEmitIntoClient public func dup() throws -> System.FileDescriptor {",
			wantDecl: true,
			want:     VerdictEmitIntoClient,
		},

		// Accessors. Each of these lines is inside a property's braces
		// in the file it came from, so the property carries it.
		{
			name:   "coroutineAccessors",
			module: "Swift",
			input: `public var startIndex: Swift.Int {
    _read
    _modify
  }`,
			synthesized: true,
			wantDecl:    true,
			want:        VerdictAccessorCoroutine,
		},
		{
			name:   "addressorAccessors",
			module: "Swift",
			input: `public var element: Swift.Int {
    @_transparent unsafeAddress {
      return _address
    }
    @_transparent unsafeMutableAddress {
      return _mutableAddress
    }
  }`,
			synthesized: true,
			wantDecl:    true,
			want:        VerdictAccessorAddressor,
		},
		{
			name:   "getSetAccessors",
			module: "Swift",
			input: `public var count: Swift.Int {
    get
    set
  }`,
			synthesized: true,
			wantDecl:    true,
			want:        VerdictUnmeasured,
		},
		{
			// A bare stored property. Under library evolution it
			// exports the same getter, setter and modify set as a
			// computed one, so it is refused for the same reason.
			name:        "storedProperty",
			module:      "Swift",
			input:       "public var stored: Swift.Int",
			synthesized: true,
			wantDecl:    true,
			want:        VerdictUnmeasured,
		},

		// Refused: async. Direct entry needs the task context in x22
		// and an executor. Reachability, section 2.
		{
			name:     "asyncThrows",
			module:   "CryptoTokenKit",
			input:    "public func changePassword(from oldValue: Swift.String, to newValue: Swift.String) async throws",
			wantDecl: true,
			want:     VerdictAsync,
		},
		{
			name:     "asyncNoParams",
			module:   "_Concurrency",
			input:    "public func completed() async {",
			wantDecl: true,
			want:     VerdictAsync,
		},

		// Refused: actor-isolated. Reaching one means entering the
		// actor's executor. Reachability, section 2.
		{
			name:     "mainActorIsolatedVar",
			module:   "Swift",
			input:    "@_Concurrency.MainActor @preconcurrency public var customPlaygroundQuickLook: Swift.PlaygroundQuickLook {",
			wantDecl: true,
			want:     VerdictActorIsolated,
		},

		// Refused: unspecialized generic. No symbol exists. A type
		// parameter on the declaration is what makes it generic; a
		// concrete generic type in a parameter does not.
		{
			name:     "genericSignature",
			module:   "System",
			input:    "public func withPlatformString<Result>(_ body: (Swift.UnsafePointer<System.CInterop.PlatformChar>) throws -> Result) rethrows -> Result",
			wantDecl: true,
			want:     VerdictGeneric,
		},
		{
			name:     "genericWithWhereClause",
			module:   "System",
			input:    "@_alwaysEmitIntoClient public func writeAll<S>(_ sequence: S) throws -> Swift.Int where S : Swift.Sequence, S.Element == Swift.UInt8 {",
			wantDecl: true,
			want:     VerdictEmitIntoClient,
		},

		// Refused: float and vector arguments travel in v0-v7, which
		// the trampoline does not write.
		{
			// A Float result and a String parameter are both
			// measured, so nothing here refuses this line. It is
			// kept because it was the case that used to rest on
			// the String refusal.
			name:     "floatResult",
			module:   "Darwin",
			input:    "@_transparent public func nan(_ tag: Swift.String) -> Swift.Float {",
			wantDecl: true,
			want:     VerdictDirect,
		},
		{
			name:     "simdParam",
			module:   "simd",
			input:    "public func log(_ q: simd.simd_quatd) -> simd.simd_quatd",
			wantDecl: true,
			want:     VerdictUnsupportedType,
		},

		// Lines Parse records no declaration for. Each must stay
		// silent rather than become a bindable declaration.
		{
			name:     "actorTypeDeclaration",
			module:   "CoreLocation",
			input:    "public actor CLMonitor {",
			wantDecl: false,
		},
		{
			name:     "extensionHeader",
			module:   "System",
			input:    "extension System.FilePath {",
			wantDecl: false,
		},
		{
			name:     "formatVersionComment",
			module:   "System",
			input:    "// swift-interface-format-version: 1.0",
			wantDecl: false,
		},
	}

	// The header names every synthesized case. A new one added without
	// naming it there turns this red.
	const wantSynthesized = 14
	got := 0
	for _, tt := range tests {
		if tt.synthesized {
			got++
		}
	}
	if got != wantSynthesized {
		t.Errorf("%d synthesized cases, want %d; the header must name each one",
			got, wantSynthesized)
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parsed, err := Parse(strings.NewReader(tt.input+"\n"), tt.module)
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			decls := parsed.Decls
			if !tt.wantDecl {
				for _, d := range decls {
					Classify(&d, 0)
					if isBindable(d.Verdict) {
						t.Errorf("line declares nothing, but Parse produced %s %q classified %q",
							d.Kind, d.Name, d.Verdict)
					}
				}
				return
			}
			if len(decls) != 1 {
				t.Fatalf("Parse produced %d decls, want 1", len(decls))
			}
			d := decls[0]
			Classify(&d, 0)
			if d.Verdict != tt.want {
				t.Errorf("Verdict = %q (%s), want %q", d.Verdict, d.Reason, tt.want)
			}
		})
	}
}

// TestInlinableLinkageIsNotEmitIntoClient states the one distinction the
// inlinable branch exists to make. @inlinable and @_alwaysEmitIntoClient were
// one verdict with one reason — "no ABI symbol is emitted" — which is true of
// the second and false of the first: 720 of 951 @inlinable public declarations
// in the shipping Swift.swiftinterface have an exported symbol and 716 of 716
// resolved through dlsym, against 0 of 700 for @_alwaysEmitIntoClient. See
// Inlinable linkage, sections 1 through 3.
//
// The gate is that the @_alwaysEmitIntoClient row's verdict differs from the
// @inlinable row's. Collapsing the two attributes back onto one verdict must
// turn this red.
func TestInlinableLinkageIsNotEmitIntoClient(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  Verdict
	}{
		{
			// The baseline. Neither attribute, so neither branch.
			name:  "public",
			input: "public func plainPublic(_ x: Swift.Int) -> Swift.Int",
			want:  VerdictDirect,
		},
		{
			// Exported and callable in three cases out of four. The
			// refusal stands because nothing here can tell which.
			name:  "inlinablePublic",
			input: "@inlinable public func inlinableFn(_ x: Swift.Int) -> Swift.Int {",
			want:  VerdictInlinable,
		},
		{
			// SILLinkage::PublicNonABI, which IRGen gives hidden
			// visibility. There is no symbol, by construction.
			name:  "alwaysEmitIntoClientPublic",
			input: "@_alwaysEmitIntoClient public func aeicFn(_ x: Swift.Int) -> Swift.Int {",
			want:  VerdictEmitIntoClient,
		},
		{
			// @backDeployed takes the same limit: the thunk and the
			// fallback are both emitted into the client.
			name:  "backDeployed",
			input: "@backDeployed(before: macOS 13.0) public func bd(_ x: Swift.Int) -> Swift.Int {",
			want:  VerdictEmitIntoClient,
		},
		{
			// Effective access is raised to public and the limit
			// stays None, so this one keeps an exported symbol too.
			// It carries neither attribute, so neither branch reads
			// it; recorded so that a future pass that starts
			// reading @usableFromInline has to state what it means.
			name:  "usableFromInlineInternal",
			input: "@usableFromInline internal func ufiHelper(_ x: Swift.Int) -> Swift.Int",
			want:  VerdictDirect,
		},
	}
	got := make(map[string]Verdict, len(tests))
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parsed, err := Parse(strings.NewReader(tt.input+"\n"), "InlLib")
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			decls := parsed.Decls
			if len(decls) != 1 {
				t.Fatalf("Parse produced %d decls, want 1", len(decls))
			}
			d := decls[0]
			Classify(&d, 0)
			got[tt.name] = d.Verdict
			if d.Verdict != tt.want {
				t.Errorf("Verdict = %q (%s), want %q", d.Verdict, d.Reason, tt.want)
			}
		})
	}
	if got["inlinablePublic"] == got["alwaysEmitIntoClientPublic"] {
		t.Errorf("@inlinable and @_alwaysEmitIntoClient both classified %q; "+
			"they have different linkage and must not share a verdict",
			got["inlinablePublic"])
	}
}

// TestAccessorShapes states what a property's printed accessors decide.
//
// VerdictAccessorCoroutine was declared and assigned nowhere, on the standing
// belief that _read and _modify are never printed into a .swiftinterface. They
// are, one per line inside the property's braces, and so are unsafeAddress and
// unsafeMutableAddress. A property whose accessors were unread classified as a
// direct call.
func TestAccessorShapes(t *testing.T) {
	tests := []struct {
		name          string
		src           string
		wantAccessors []string
		want          Verdict
	}{
		{
			name:          "bareStored",
			src:           "public var stored: Swift.Int",
			wantAccessors: nil,
			want:          VerdictUnmeasured,
		},
		{
			name: "getOnly",
			src: `public var computed: Swift.Int {
  get
}`,
			wantAccessors: []string{"get"},
			want:          VerdictUnmeasured,
		},
		{
			name: "coroutine",
			src: `public var coro: Swift.Int {
  _read
  _modify
}`,
			wantAccessors: []string{"_read", "_modify"},
			want:          VerdictAccessorCoroutine,
		},
		{
			// A modify alongside a getter and setter is still a
			// coroutine, and is what a resilient stored property
			// prints when its accessors are printed at all.
			name: "getSetModify",
			src: `public var rw: Swift.Int {
  get
  set
  _modify
}`,
			wantAccessors: []string{"get", "set", "_modify"},
			want:          VerdictAccessorCoroutine,
		},
		{
			name: "addressor",
			src: `public var addr: Swift.Int {
  @_transparent unsafeAddress {
    return _address
  }
  @_transparent unsafeMutableAddress {
    return _mutableAddress
  }
}`,
			wantAccessors: []string{"unsafeAddress", "unsafeMutableAddress"},
			want:          VerdictAccessorAddressor,
		},
		{
			// The accessor check runs before the attributes, so an
			// inlinable coroutine still reports the convention. In
			// the shipping stdlib nearly every _modify carries an
			// attribute, so without this the coroutine verdict
			// would almost never be the one reported.
			name: "inlinableCoroutine",
			src: `@inlinable public var coro: Swift.Int {
  _read
  _modify
}`,
			wantAccessors: []string{"_read", "_modify"},
			want:          VerdictAccessorCoroutine,
		},
		{
			// The whole block on one line. Not the format measured
			// from the compiler, which prints one accessor per
			// line, but the parser reads both.
			name:          "singleLineBlock",
			src:           "public var inline: Swift.Int { get set }",
			wantAccessors: []string{"get", "set"},
			want:          VerdictUnmeasured,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parsed, err := Parse(strings.NewReader(tt.src+"\n"), "Acc")
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			decls := parsed.Decls
			if len(decls) != 1 {
				t.Fatalf("Parse produced %d decls, want 1", len(decls))
			}
			d := decls[0]
			if strings.Join(d.Accessors, " ") != strings.Join(tt.wantAccessors, " ") {
				t.Errorf("Accessors = %q, want %q", d.Accessors, tt.wantAccessors)
			}
			Classify(&d, 0)
			if d.Verdict != tt.want {
				t.Errorf("Verdict = %q (%s), want %q", d.Verdict, d.Reason, tt.want)
			}
			if isBindable(d.Verdict) {
				t.Errorf("property classified %q, which claims it is callable", d.Verdict)
			}
		})
	}
}

// TestCallbackTiers states what a function-typed parameter or result gets.
//
// The five callback verdicts were declared and assigned nowhere, while a
// declaration taking a closure passed every check in Classify and came out
// direct: a closure is neither a String nor an Array nor a float nor a key
// path. That binding would have passed a single word where the callee expects
// a function pointer and a context. See Callbacks, section 7.
func TestCallbackTiers(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  Verdict
	}{
		{
			// Was callback-swift before C1a, which measured this one
			// function type: a nonescaping (Int) -> Int, whose two
			// words Go can build and whose invocation function Go
			// can supply. Every other tier below is unchanged.
			name:  "swiftClosureParam",
			input: "public func each(_ body: (Swift.Int) -> Swift.Int) -> Swift.Int",
			want:  VerdictDirect,
		},
		{
			// Escaping was the line C1a did not cross: the callee
			// retains the context, which must be a heap box. C2c
			// built that box, measured its destruction and put it
			// behind a generated callback value, so the shape is
			// admitted now. See "## Changed expectations" in the
			// C2c record.
			name:  "escapingSwiftClosureParam",
			input: "public func each(_ body: @escaping (Swift.Int) -> Swift.Int) -> Swift.Int",
			want:  VerdictDirect,
		},
		{
			// The other shape C2c lends. A nonescaping () -> Int is
			// still refused: only the escaping form of it was
			// measured, because only the escaping form needs the
			// reference-counted context that was the whole slice.
			name:  "escapingNullaryClosureParam",
			input: "public func each(_ body: @escaping () -> Swift.Int) -> Swift.Int",
			want:  VerdictDirect,
		},
		{
			name:  "nonescapingNullaryClosureParam",
			input: "public func each(_ body: () -> Swift.Int) -> Swift.Int",
			want:  VerdictCallbackSwift,
		},
		{
			// Two parameters is a second shape, not the measured
			// one.
			name:  "twoParameterSwiftClosureParam",
			input: "public func each(_ body: (Swift.Int, Swift.Int) -> Swift.Int) -> Swift.Int",
			want:  VerdictCallbackSwift,
		},
		{
			name:  "cConventionParam",
			input: "public func install(_ f: @convention(c) (Swift.Int) -> Swift.Void) -> Swift.Int",
			want:  VerdictCallbackC,
		},
		{
			name:  "blockConventionParam",
			input: "public func install(_ f: @convention(block) (Swift.Int) -> Swift.Void) -> Swift.Int",
			want:  VerdictCallbackBlock,
		},
		{
			name:  "closureResult",
			input: "public func adder(_ x: Swift.Int) -> (Swift.Int) -> Swift.Int",
			want:  VerdictClosureReturn,
		},
		{
			// A container of closures is no more constructible than
			// one, and the Array answer must not hide the closure.
			name:  "closureInsideArray",
			input: "public func run(_ fs: [(Swift.Int) -> Swift.Int]) -> Swift.Int",
			want:  VerdictCallbackSwift,
		},
		{
			// The control. No arrow, so no tier fires and the
			// declaration is bindable as it was.
			name:  "noFunctionType",
			input: "public func plain(_ x: Swift.Int) -> Swift.Int",
			want:  VerdictDirect,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parsed, err := Parse(strings.NewReader(tt.input+"\n"), "Cb")
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			decls := parsed.Decls
			if len(decls) != 1 {
				t.Fatalf("Parse produced %d decls, want 1", len(decls))
			}
			d := decls[0]
			Classify(&d, 0)
			if d.Verdict != tt.want {
				t.Errorf("Verdict = %q (%s), want %q", d.Verdict, d.Reason, tt.want)
			}
		})
	}
}

// isBindable reports whether a verdict claims a declaration can be called.
// Reachability, section 4, sorts every other verdict into bindable later or
// out of reach.
func isBindable(v Verdict) bool {
	return v == VerdictDirect || v == VerdictStub
}

// TestCorpusNoUnreachableShapeIsBindable is the gate stated as one property:
// no declaration whose text names a shape the specifications refuse may come
// out of Classify claiming to be callable. It restates the table above so that
// a future verdict added to Classify cannot quietly satisfy the table by
// renaming a refusal into a bindable one.
func TestCorpusNoUnreachableShapeIsBindable(t *testing.T) {
	// One line per refused shape. Eleven are verbatim SDK lines; the
	// last three and flatten are synthesized, for the reasons the
	// TestCorpus header gives.
	//
	// The three lines that open a brace are closed on the next line. They
	// were pasted from the SDK truncated at the brace, which left the
	// corpus unbalanced; the parser now reads a func's or a property's
	// brace as the declaration's own body or accessor block and drops the
	// text inside it, so an unclosed one swallowed the rest of the corpus
	// (15 decls became 7). Closing them restores the shipped shape. The
	// population assertion below is what caught it.
	const src = `public func argumentCount(forFunction function: Swift.String? = nil) -> Swift.Int
@nonobjc public func predictedLabelHypotheses(forTokens tokens: [Swift.String], maximumCount maxCount: Swift.Int) -> [[Swift.String : Swift.Double]]
public func appendTaggedBuffers(_ taggedBuffers: [CoreMedia.CMTaggedBuffer], withPresentationTime: CoreMedia.CMTime) -> Swift.Bool
public func flatten(_ rows: [[Swift.Int]]) -> Swift.Int
public func append(_ midiBytes: Swift.UInt8...)
public func changePassword(from oldValue: Swift.String, to newValue: Swift.String) async throws
public func completed() async {
}
@_Concurrency.MainActor @preconcurrency public var customPlaygroundQuickLook: Swift.PlaygroundQuickLook {
}
public func withPlatformString<Result>(_ body: (Swift.UnsafePointer<System.CInterop.PlatformChar>) throws -> Result) rethrows -> Result
@inlinable public func reshape(shape: [Swift.Int], source: MLCompute.MLCTensor) -> MLCompute.MLCTensor? {
}
public func log(_ q: simd.simd_quatd) -> simd.simd_quatd
@objc deinit
@objc public func objcPing(_ x: Swift.Int) -> Swift.Int
public func get(_ kp: Swift.KeyPath<F.Pt, Swift.Int>) -> Swift.Int
public func path() -> Swift.WritableKeyPath<F.Pt, Swift.Int>
`
	parsed, err := Parse(strings.NewReader(src), "Corpus")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	decls := parsed.Decls
	if len(decls) != 15 {
		t.Fatalf("Parse produced %d decls, want 15", len(decls))
	}
	for i := range decls {
		d := &decls[i]
		Classify(d, 0)
		if isBindable(d.Verdict) {
			t.Errorf("%q classified %q (%s), want a refusal", d.Name, d.Verdict, d.Reason)
		}
	}
}
