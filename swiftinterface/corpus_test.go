package swiftinterface

import (
	"strings"
	"testing"
)

// TestCorpus classifies declarations copied verbatim out of the .swiftinterface
// files shipped in the command line tools SDK, under
// /Library/Developer/CommandLineTools/SDKs/MacOSX26.5.sdk/usr/lib/swift, plus
// the Testing framework's own module interface. Every input below is a real
// line from one of those files with nothing but leading indentation removed.
//
// The gate is the refusals. A declaration this project cannot reach must not
// parse into something Classify calls bindable: a String, an Array or a
// variadic parameter bound as though it were a pointer produces a call that
// looks plausible and reads garbage, which is the failure the specifications
// exist to prevent. See Reachability, section 2, and Stdlib types, section 3.
func TestCorpus(t *testing.T) {
	tests := []struct {
		name string
		// module names the .swiftinterface the line came from.
		module string
		input  string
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
			name:     "objcFunc",
			module:   "F",
			input:    "@objc public func objcPing(_ x: Swift.Int) -> Swift.Int",
			wantDecl: true,
			want:     VerdictObjCEntry,
		},
		{
			name:     "objcVar",
			module:   "F",
			input:    "@objc public var objcCount: Swift.Int {",
			wantDecl: true,
			want:     VerdictObjCEntry,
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
			want:     VerdictInlinable,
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
			name:     "keyPathParam",
			module:   "F",
			input:    "public func get(_ kp: Swift.KeyPath<F.Pt, Swift.Int>) -> Swift.Int",
			wantDecl: true,
			want:     VerdictKeyPath,
		},
		{
			name:     "keyPathResult",
			module:   "F",
			input:    "public func path() -> Swift.KeyPath<F.Pt, Swift.Int>",
			wantDecl: true,
			want:     VerdictKeyPath,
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
			// returns an error in x21 that no binding extracts and
			// nothing releases, so "direct" claimed a binding that
			// would drop and leak every thrown error.
			name:     "throwsIsRefused",
			module:   "System",
			input:    "public func encode(to encoder: any Swift.Encoder) throws",
			wantDecl: true,
			want:     VerdictThrowsUnmeasured,
		},
		{
			// rethrows is throwing for this purpose: it throws when
			// its argument does, so the error register is live.
			name:     "rethrowsIsRefused",
			module:   "Swift",
			input:    "public func withLock(_ body: () -> Swift.Int) rethrows -> Swift.Int",
			wantDecl: true,
			want:     VerdictThrowsUnmeasured,
		},
		{
			name:     "mutatingIsRefused",
			module:   "System",
			input:    "public mutating func removeLast() -> Swift.Int",
			wantDecl: true,
			want:     VerdictMutatingSelf,
		},
		{
			name:     "staticIsRefused",
			module:   "System",
			input:    "public static func makeDefault() -> Swift.Int",
			wantDecl: true,
			want:     VerdictMetatypeSelf,
		},
		{
			// The flags refuse, so a false positive withholds a
			// binding silently. A declaration named for one of the
			// keywords must not trip it: Contains would have read
			// "staticSize" as static.
			name:     "keywordInsideNameIsNotAFlag",
			module:   "System",
			input:    "public func staticSize(rethrowsCount x: Swift.Int) -> Swift.Int",
			wantDecl: true,
			want:     VerdictDirect,
		},

		// Refused: String. Constructing one requires the standard
		// library and nothing measured does. Stdlib types, section 3.
		{
			name:     "stringParam",
			module:   "_StringProcessing",
			input:    "public func contains(captureNamed name: Swift.String) -> Swift.Bool",
			wantDecl: true,
			want:     VerdictUnmeasured,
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
			name:     "arrayResult",
			module:   "CoreMedia",
			input:    "public func appendTaggedBuffers(_ taggedBuffers: [CoreMedia.CMTaggedBuffer], withPresentationTime: CoreMedia.CMTime) -> Swift.Bool",
			wantDecl: true,
			want:     VerdictUnmeasured,
		},

		// Refused: variadic. Swift builds an Array at the call site;
		// a C-style variadic call reads garbage. Stdlib types, § 2.
		{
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

		// Refused: inlinable. The body is emitted into the client, so
		// no symbol exists to call, ever.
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
			want:     VerdictInlinable,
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
			want:     VerdictInlinable,
		},

		// Refused: float and vector arguments travel in v0-v7, which
		// the trampoline does not write.
		{
			name:     "floatResult",
			module:   "Darwin",
			input:    "@_transparent public func nan(_ tag: Swift.String) -> Swift.Float {",
			wantDecl: true,
			want:     VerdictUnmeasured, // String parameter is the first reason.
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

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			decls, err := Parse(strings.NewReader(tt.input+"\n"), tt.module)
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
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
	// Real lines, one per refused shape.
	const src = `public func contains(captureNamed name: Swift.String) -> Swift.Bool
public func argumentCount(forFunction function: Swift.String? = nil) -> Swift.Int
@nonobjc public func predictedLabelHypotheses(forTokens tokens: [Swift.String], maximumCount maxCount: Swift.Int) -> [[Swift.String : Swift.Double]]
public func appendTaggedBuffers(_ taggedBuffers: [CoreMedia.CMTaggedBuffer], withPresentationTime: CoreMedia.CMTime) -> Swift.Bool
public func append(_ midiBytes: Swift.UInt8...)
public func changePassword(from oldValue: Swift.String, to newValue: Swift.String) async throws
public func completed() async {
@_Concurrency.MainActor @preconcurrency public var customPlaygroundQuickLook: Swift.PlaygroundQuickLook {
public func withPlatformString<Result>(_ body: (Swift.UnsafePointer<System.CInterop.PlatformChar>) throws -> Result) rethrows -> Result
@inlinable public func reshape(shape: [Swift.Int], source: MLCompute.MLCTensor) -> MLCompute.MLCTensor? {
public func log(_ q: simd.simd_quatd) -> simd.simd_quatd
@objc deinit
@objc public func objcPing(_ x: Swift.Int) -> Swift.Int
public func get(_ kp: Swift.KeyPath<F.Pt, Swift.Int>) -> Swift.Int
public func path() -> Swift.WritableKeyPath<F.Pt, Swift.Int>
`
	decls, err := Parse(strings.NewReader(src), "Corpus")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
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
