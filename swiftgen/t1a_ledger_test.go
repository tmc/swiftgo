package swiftgen

import (
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// TestT1aRequirementRefusalReachesTheLedger states the string a generic
// requirement puts in the ledger, through the machinery that puts it there.
//
// swiftinterface.Classify writes a verdict and a reason onto the declaration;
// this package composes the ledger reason out of the two, so the string a
// ledger carries is neither of them on its own. A test that asserted only
// Classify's reason would state half of it, and the fixture states none of it:
// nothing in internal/fixture/fixture.swift declares a requirement of any kind
// — measured as 0 layout, 0 superclass, 0 dependent-member and 0 same-type
// requirements over its 344 declarations, the one same-type spelling being
// inside an @_specialize attribute — so growing the fixture is the only way to
// put one in the frozen ledger, and that shifts every declaration index after
// the insertion point and rewrites all 344 entries.
//
// So the refusal is driven through Generate with the declaration parsed from a
// real interface line instead. Each want below is the exact string, and each
// carries the verdict prefix a ledger bucket has.
func TestT1aRequirementRefusalReachesTheLedger(t *testing.T) {
	tests := []struct {
		name   string
		module string
		src    string
		want   string
	}{
		{
			name:   "conformance",
			module: "Swift",
			src:    "public func _getDefaultErrorCode<T>(_ error: T) -> Swift.Int where T : Swift.Error",
			want:   "generic-runtime: conformance requirement T : Swift.Error; no witness table is acquired",
		},
		{
			name:   "sameType",
			module: "Combine",
			src:    "public func append<S>(_ elements: S) -> Combine.Publishers.Sequence<[Output], Combine.Just<Output>.Failure> where Output == S.Element, S : Swift.Sequence",
			want:   "generic-runtime: same-type requirement Output == S.Element; no substitution map is formed",
		},
		{
			name:   "layout",
			module: "Swift",
			src:    "@_transparent @unsafe public func _unsafeUncheckedDowncast<T>(_ x: Swift.AnyObject, to type: T.Type) -> T where T : AnyObject {",
			want:   "generic-runtime: layout requirement T : AnyObject; no layout constraint is read",
		},
		{
			name:   "superclass",
			module: "RealityFoundation",
			src: "open class __RKEntityTrigger : Swift.CustomStringConvertible {\n" +
				"}\n" +
				"public func __hasInteractionsForTrigger<T>(of objectType: T.Type) -> Swift.Bool where T : RealityFoundation.__RKEntityTrigger",
			want: "generic-runtime: superclass requirement T : RealityFoundation.__RKEntityTrigger; no class metadata is resolved",
		},
		{
			// The control. An unconstrained signature keeps the string
			// the ledger already carries three times, so the requirement
			// refusals are an addition rather than a rename.
			name:   "unconstrained",
			module: "swiftfixture",
			src:    "public func genericIdentity<T>(_ val: T) -> T",
			want:   "generic: generic signature",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parsed, err := swiftinterface.Parse(strings.NewReader(tt.src+"\n"), tt.module)
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			decls := parsed.Decls
			for i := range decls {
				decls[i].Module = "mp"
				swiftinterface.Classify(&decls[i], 0)
			}
			g := Generator{Module: "mp", Header: testHeader("mp"),
				MinimumMacOS: "26.0", Library: "libmp.dylib",
				Decls: decls, Probe: resolveAll}
			res, err := g.Generate()
			if err != nil {
				t.Fatalf("Generate: %v", err)
			}
			if len(res.Bound) != 0 {
				t.Fatalf("bound %+v; a declaration with a generic signature must bind nothing", res.Bound)
			}
			last := res.Refused[len(res.Refused)-1]
			if last.Reason != tt.want {
				t.Errorf("ledger reason = %q, want %q", last.Reason, tt.want)
			}
		})
	}
}
