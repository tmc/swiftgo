//go:build darwin

package swiftgen

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftinterface"
)

// G1's control at generic-interop-roadmap-2026-08-14.md:193 says to delete each
// retained fact from on-disk input in separate tests, and requires acceptance to
// change to a named refusal rather than to a guessed default.
//
// The row lists ten fact kinds and its control would be satisfied by ONE tooth.
// That is the defect: a fact that is retained but never CONSUMED cannot fail
// such a tooth, because deleting it changes nothing, and one tooth standing for
// ten facts hides every one of them that is inert. So each case below names the
// fact, the declaration that carries it, and the field it feeds.
//
// Two things this measures at the GENERATOR rather than at the classifier, both
// found by measuring the wrong thing first:
//
//   - Acceptance is Generate's, not Classify's. The interface header is
//     validated at swiftgen.go:630 and nothing in Classify reads it, so a probe
//     that stopped at Classify reported the header fact inert when it is not.
//   - A fact can be consumed by the generated OUTPUT without moving the
//     accepted set. Renaming a protocol requirement leaves the accepted
//     identities alone and changes the delegate constructor's Plan.Selector. A
//     fingerprint over plans alone called that inert; reading the emitted files
//     corrected it. The case asserts the exact Selector rather than that the
//     files differ, because a changed comment also makes files differ.
//
// The accepted comparison is element-wise over the identity LIST. A count is
// satisfied by one identity gained and one unrelated identity lost, which is
// exactly what the accessor case below would look like to a counter: it loses
// one identity and gains another.
type factCase struct {
	// fact is the roadmap's name for the retained fact.
	fact string
	// field names what the fact feeds. This is the part the row's single
	// control leaves out, and the part that makes a case falsifiable
	// rather than decorative.
	field string
	// old and new delete the fact from the interface text.
	old, new string
	// lost and gained are the accepted identities that must disappear and
	// appear. Both empty means the fact is consumed by the generated
	// output rather than by the accepted set, which outputLoses and
	// outputGains then name.
	lost, gained []string
	// generateRefuses, when set, is the substring of the error Generate
	// itself must report. A fact consumed before any declaration is
	// considered lands here.
	generateRefuses string
	// outputLoses and outputGains are exact strings that must disappear
	// from and appear in the generated files. They name the field the fact
	// feeds, for a fact consumed by the emitted output rather than by the
	// accepted set. A bare "the files differ" would be satisfied by a
	// comment, which is not a plan field.
	outputLoses, outputGains string
}

// factCases is one case per retained fact the fixture can carry. Three of the
// row's ten kinds are deliberately absent, and each absence is a statement
// rather than an omission -- see TestG1UngatedFactsAreDeclared.
var factCases = []factCase{
	{
		// @_Concurrency.MainActor is how the interface spells it; the
		// source says @MainActor. A probe grepping for the source
		// spelling finds nothing and would report the fact absent.
		fact:   "isolation",
		field:  "eligibility: an actor-isolated declaration has no callable synchronous entry from a Go thread",
		old:    "@_Concurrency.MainActor public func mainActorIdentity",
		new:    "public func mainActorIdentity",
		gained: []string{"swiftfixture..mainActorIdentity:=Swift.Int#false->Swift.Int"},
	},
	{
		fact:  "generic requirement",
		field: "the generic signature mangled into the symbol, and the witness table the call must acquire",
		old:   "public func t1cxUnit<T>(_ t: T.Type) -> Swift.Int where T : swiftfixture.T1cxUnit",
		new:   "public func t1cxUnit<T>(_ t: T.Type) -> Swift.Int",
		lost:  []string{"swiftfixture..t1cxUnit:=T.Type#false->Swift.Int"},
	},
	{
		fact:  "opaque result",
		field: "the result lowering: an opaque result is returned through its underlying type, an existential through a container",
		old:   "public func makeOpaqueValue(_ base: Swift.Int) -> some swiftfixture.CustomValueProtocol",
		new:   "public func makeOpaqueValue(_ base: Swift.Int) -> swiftfixture.CustomValueProtocol",
		lost:  []string{"swiftfixture..makeOpaqueValue:=Swift.Int#false->some swiftfixture.CustomValueProtocol"},
	},
	{
		// The module qualifier, not the extension itself. An extension
		// whose target is written unqualified names a different nominal
		// and mangles to a symbol the compiler did not emit.
		fact:  "extension",
		field: "the extension context in the mangled symbol",
		old:   "extension swiftfixture.E1xHost {\n  public func e1xMovedMember() -> Swift.Int",
		new:   "extension E1xHost {\n  public func e1xMovedMember() -> Swift.Int",
		lost:  []string{"swiftfixture.ext:E1xHost.e1xMovedMember->Swift.Int"},
	},
	{
		// The case a COUNT cannot see: one identity lost and one gained.
		fact:   "accessor",
		field:  "which accessor symbols the binding resolves and calls",
		old:    "public var v: Swift.Int {\n    get\n    set\n  }",
		new:    "public var v: Swift.Int {\n    get\n  }",
		lost:   []string{"swiftfixture.AccComputed.v.getter,setter"},
		gained: []string{"swiftfixture.AccComputed.v.getter"},
	},
	{
		fact:            "interface header",
		field:           "Generator.Header, validated at swiftgen.go:630 before any declaration is considered",
		old:             "-module-name swiftfixture",
		new:             "",
		generateRefuses: "no -module-name in swift-module-flags",
	},
	{
		// An @objc protocol's requirement list. The first anchor tried
		// here deleted a requirement from a NON-@objc protocol and moved
		// nothing, which is why this one names the protocol kind: the
		// requirement is read on the Objective-C route, and a case
		// aimed at the other route would have reported the fact inert.
		fact:  "protocol requirement",
		field: "the requirement list an @objc existential parameter is lowered against",
		old:   "@objc public protocol T2axObjC {\n  @objc func t2axObjCCode() -> Swift.Int\n}",
		new:   "@objc public protocol T2axObjC {\n}",
		lost:  []string{"swiftfixture..t2axCallObjC:=any swiftfixture.T2axObjC#false->Swift.Int"},
	},
	{
		// The row's word is "protocol", and until the G1/G2
		// consolidation gate enumerated the row this was covered only by
		// "protocol requirement" -- a different fact. Deleting a
		// requirement leaves the protocol declared; deleting the
		// DECLARATION removes the nominal an existential parameter is
		// lowered against.
		//
		// PREDICTION made before running: t2axCallObjC loses its
		// accepted identity, because its parameter type no longer names
		// a known @objc protocol.
		fact:  "protocol",
		field: "the protocol declaration an existential parameter's nominal resolves to",
		old:   "@objc public protocol T2axObjC {\n  @objc func t2axObjCCode() -> Swift.Int\n}\n",
		new:   "",
		lost:  []string{"swiftfixture..t2axCallObjC:=any swiftfixture.T2axObjC#false->Swift.Int"},
	},
	{
		// The requirement's NAME, separately from its presence. It moves
		// no accepted identity and does change the emitted files, so a
		// gate watching only the accepted set would call the name inert.
		fact:        "protocol requirement name",
		field:       "Plan.Selector in the generated delegate constructor",
		old:         "  @objc func t2axObjCCode() -> Swift.Int",
		new:         "  @objc func t2axObjCRenamed() -> Swift.Int",
		outputLoses: `{Selector: "t2axObjCCode", Args: 0, Result: true}`,
		outputGains: `{Selector: "t2axObjCRenamed", Args: 0, Result: true}`,
	},
}

// g1Generate parses an interface file, classifies it, and runs the generator
// over it with the same wiring the fixture gate uses.
func g1Generate(t *testing.T, path string) (*Result, error) {
	t.Helper()
	parsed, err := swiftinterface.ParseModuleFile(path, "swiftfixture")
	if err != nil {
		return nil, err
	}
	decls := parsed.Decls
	for i := range decls {
		decls[i].Module = "swiftfixture"
		swiftinterface.Classify(&decls[i], 0)
	}
	g := Generator{
		Module:       "swiftfixture",
		Library:      fixtureLib,
		Header:       parsed.Header,
		MinimumMacOS: "26.0",
		Decls:        decls,
		Protocols:    parsed.Protocols,
		Probe:        fixtureProbe,
		SwiftFlags: []string{
			"-I", fixtureDir, "-L", fixtureDir, "-lswiftfixture",
			"-Xlinker", "-rpath", "-Xlinker", fixtureDir,
		},
		SwiftEnv:      []string{"DYLD_LIBRARY_PATH=" + fixtureDir},
		Substitutions: fixtureSubstitutions,
		AsyncFuncs:    fixtureAsyncFuncs,
	}
	return g.Generate()
}

// g1Accepted returns the accepted identity list as a set.
func g1Accepted(res *Result) map[string]bool {
	out := make(map[string]bool, len(res.Accepted))
	for _, a := range res.Accepted {
		out[a.Identity] = true
	}
	return out
}

// g1Files returns the generated files as one comparable string.
func g1Files(res *Result) string {
	names := make([]string, 0, len(res.Files))
	for n := range res.Files {
		names = append(names, n)
	}
	sort.Strings(names)
	var b strings.Builder
	for _, n := range names {
		b.WriteString(n)
		b.WriteByte(0)
		b.Write(res.Files[n])
	}
	return b.String()
}

// TestG1RetainedFactsAreConsumed deletes each retained fact from the on-disk
// interface and requires the generator to answer differently.
func TestG1RetainedFactsAreConsumed(t *testing.T) {
	if fixtureLib == "" {
		fixture.SkipOrFail(t, "swiftc not installed")
	}
	text, err := os.ReadFile(fixtureIface)
	if err != nil {
		t.Fatal(err)
	}
	base, err := g1Generate(t, fixtureIface)
	if err != nil {
		t.Fatalf("baseline Generate: %v", err)
	}
	baseAccepted := g1Accepted(base)
	baseFiles := g1Files(base)

	for _, c := range factCases {
		t.Run(c.fact, func(t *testing.T) {
			if !strings.Contains(string(text), c.old) {
				t.Fatalf("the interface does not contain %q, so this deletion never applied and proves nothing", c.old)
			}
			path := filepath.Join(t.TempDir(), "swiftfixture.swiftinterface")
			mutated := strings.Replace(string(text), c.old, c.new, 1)
			if err := os.WriteFile(path, []byte(mutated), 0o644); err != nil {
				t.Fatal(err)
			}

			res, err := g1Generate(t, path)
			if c.generateRefuses != "" {
				if err == nil {
					t.Fatalf("Generate accepted the interface after deleting the %s fact, want a refusal naming %q",
						c.fact, c.generateRefuses)
				}
				if !strings.Contains(err.Error(), c.generateRefuses) {
					t.Fatalf("Generate refused with %v, want a refusal naming %q", err, c.generateRefuses)
				}
				return
			}
			if err != nil {
				t.Fatalf("Generate: %v", err)
			}

			got := g1Accepted(res)
			for _, id := range c.lost {
				if !baseAccepted[id] {
					t.Fatalf("%s is not accepted in the baseline, so this case cannot show it lost", id)
				}
				if got[id] {
					t.Errorf("%s is still accepted after deleting the %s fact, so the fact is retained but not consumed by %s",
						id, c.fact, c.field)
				}
			}
			for _, id := range c.gained {
				if baseAccepted[id] {
					t.Fatalf("%s is already accepted in the baseline, so this case cannot show it gained", id)
				}
				if !got[id] {
					t.Errorf("%s is still not accepted after deleting the %s fact, so the fact is retained but not consumed by %s",
						id, c.fact, c.field)
				}
			}
			if c.outputLoses != "" {
				if !strings.Contains(baseFiles, c.outputLoses) {
					t.Fatalf("the baseline output does not contain %q, so this case cannot show it lost", c.outputLoses)
				}
				if strings.Contains(g1Files(res), c.outputLoses) {
					t.Errorf("the generated output still contains %q after changing the %s fact, so the fact is retained but not consumed by %s",
						c.outputLoses, c.fact, c.field)
				}
			}
			if c.outputGains != "" {
				if strings.Contains(baseFiles, c.outputGains) {
					t.Fatalf("the baseline output already contains %q, so this case cannot show it gained", c.outputGains)
				}
				if !strings.Contains(g1Files(res), c.outputGains) {
					t.Errorf("the generated output does not contain %q after changing the %s fact, so the fact is retained but not consumed by %s",
						c.outputGains, c.fact, c.field)
				}
			}
		})
	}
}

// TestG1UngatedFactsAreDeclared pins the three fact kinds G1's row names that
// TestG1RetainedFactsAreConsumed does NOT gate, so that "seven of ten" is a
// stated result rather than a silent shortfall.
//
// A gate that quietly covered seven and read as covering ten would be the same
// defect this whole slice is about: a control whose verdict comes from
// somewhere other than the property it names.
func TestG1UngatedFactsAreDeclared(t *testing.T) {
	gated := map[string]bool{}
	for _, c := range factCases {
		gated[c.fact] = true
	}
	for _, want := range []string{
		"isolation", "generic requirement", "opaque result", "extension",
		"accessor", "interface header", "protocol", "protocol requirement",
	} {
		if !gated[want] {
			t.Errorf("the %s fact lost its case; it was gated when this list was written", want)
		}
	}

	// Measured, not assumed. Each of these was probed against the fixture
	// the same way the gated seven were.
	for _, ungated := range g1UngatedFacts {
		if gated[ungated.fact] {
			t.Errorf("the %s fact is now gated; move it out of the ungated list", ungated.fact)
		}
		t.Logf("UNGATED %s: %s", ungated.fact, ungated.why)
	}
}

// g1UngatedFacts names the retained-fact classes that TestG1RetainedFactsAreConsumed
// deliberately does not gate, each with the measurement that says why. It is a
// package-level var so the G1/G2 consolidation gate can enumerate the roadmap's
// fact list and require every class to be either gated or declared here.
var g1UngatedFacts = []struct{ fact, why string }{
	{
			"associated type",
			"deleting `associatedtype Element` from T3xRooted moves no accepted identity, changes no plan, " +
				"changes no refusal reason and leaves the generated files byte-identical. Every declaration " +
				"that names an associated type is already refused for its conformance requirement, which is " +
				"read first, so nothing in the accepted set reaches the associated type. The fact is retained " +
				"and inert AT THIS ACCEPTED SET; a tooth over it would pass whatever the parser did.",
		},
		{
			"availability",
			"consumed, and already gated by TestDeletingAnAvailabilityClauseGoesRed in " +
				"availability_darwin_test.go, which deletes the clause from on-disk input against a fixture " +
				"built for a lower minimum. It is not gated here because the fixture's own clauses are all " +
				"macOS 15.0 against a minimum of 26.0, so deleting one gates nothing -- the anchor is " +
				"uninformative, not the fact inert.",
		},
		{
			"ownership",
			"the fixture carries no ownership modifier at all: no __shared, __owned, borrowing or consuming " +
				"appears in fixture.swift or in the interface printed from it. The fact is consumed -- V1 " +
				"measured it moving both the mangled symbol and who destroys the value -- but it was measured " +
				"against Foundation.URL, and it cannot be gated by deleting it from THIS input.",
	},
}
