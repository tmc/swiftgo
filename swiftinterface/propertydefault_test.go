package swiftinterface

import (
	"sort"
	"strings"
	"testing"
)

// mechanismWords are the words a refusal reason uses to name machinery: a
// symbol that is or is not mangled, an accessor that is or is not called, a
// witness table, a thunk, a register, a metadata record. A reason containing
// one of these is making a claim about the toolchain or the ABI, and that
// claim has to have been evaluated by the branch that wrote it.
var mechanismWords = []string{
	"mangle", "mangled", "symbol", "accessor", "call", "called",
	"resolve", "resolves", "witness", "thunk", "register", "metadata",
	"export", "exported", "dlsym", "inlinable", "descriptor",
}

// TestPropertyDefaultAssertsNoMechanism holds the rule the blanket property
// refusal broke for four campaign lanes running: a reason [Classify] reaches
// without evaluating anything must not name a mechanism.
//
// The rule is held by construction and not by reading one pinned string. The
// matrix below is non-static vars that disagree about everything a property
// reason could be about — the module, the enclosing nominal and its kind, the
// result type, the accessor lines, mutability, and whether the property is
// written in the type's body or in an extension of it. Any answer two of them
// share was derived from none of the facts they differ in, which is what
// makes it a default; and a default carrying a word from [mechanismWords] is
// asserting machinery its branch did not look at.
//
// The string this replaced, "unmeasured: property; no accessor symbol is
// mangled or called", fails the rule on three words at once, and it was false
// on every row it appeared on: measured SDK-wide, the direct getter this
// project mangles for those declarations resolves in the shipping image for a
// majority of them. See
// docs/specs/instance-extension-property-blocker-2026-09-15.md.
//
// Scope, stated so a green run is not read as more than it is: this gates the
// answers Classify gives a non-static var. It does not gate every reason in
// the package, and it does not gate the reasons swiftgen composes.
func TestPropertyDefaultAssertsNoMechanism(t *testing.T) {
	type variant struct {
		name string
		decl Decl
	}
	var matrix []variant
	for _, module := range []string{"Alpha", "Beta"} {
		for _, parent := range []struct {
			name string
			kind DeclKind
		}{{"Widget", KindStruct}, {"Gadget", KindClass}, {"Knob", KindEnum}} {
			for _, result := range []string{"Swift.Int", "Swift.String", "Alpha.Thing"} {
				for _, accessors := range [][]string{nil, {"get"}, {"get", "set"}} {
					for _, scope := range []ScopeKind{ScopeType, ScopeExtension} {
						d := Decl{
							Kind: KindVar, Name: "value", Module: module,
							Results: []string{result}, Accessors: accessors,
							Scope: scope, ScopeName: parent.name,
							ParentType: parent.name, ParentKind: parent.kind,
							IsLet: len(accessors) == 1,
						}
						if scope == ScopeExtension {
							d.ExtensionNominal = parent.name
							d.ExtensionModule = module
							d.ExtensionManglingModule = module
							d.ExtensionResolved = true
						}
						matrix = append(matrix, variant{
							name: module + "." + parent.name + "." + result + strings.Join(accessors, "-") + string(scope),
							decl: d,
						})
					}
				}
			}
		}
	}
	// A matrix that classified nothing satisfies every check below for
	// free, and so does one whose members all came out with distinct
	// reasons for the wrong reason.
	if len(matrix) < 2 {
		t.Fatalf("matrix has %d variants; the pairwise rule below compares nothing", len(matrix))
	}

	shared := map[string][]string{}
	for _, v := range matrix {
		d := v.decl
		Classify(&d, 0)
		if d.Reason == "" {
			continue
		}
		shared[d.Reason] = append(shared[d.Reason], v.name)
	}
	if len(shared) == 0 {
		t.Fatalf("no variant was refused with a reason; this gate read nothing")
	}
	defaults := 0
	var reasons []string
	for reason := range shared {
		reasons = append(reasons, reason)
	}
	sort.Strings(reasons)
	for _, reason := range reasons {
		carriers := shared[reason]
		if len(carriers) < 2 {
			continue
		}
		defaults++
		for _, word := range mechanismWords {
			if !strings.Contains(strings.ToLower(reason), word) {
				continue
			}
			t.Errorf("%d variants that disagree about every property fact share the reason %q, "+
				"so it was derived from none of them — and it names the mechanism %q",
				len(carriers), reason, word)
		}
	}
	if defaults == 0 {
		t.Fatalf("no reason was shared by two variants; the pairwise rule found no default to check")
	}
	t.Logf("%d variants, %d distinct reasons, %d of them defaults", len(matrix), len(shared), defaults)
}
