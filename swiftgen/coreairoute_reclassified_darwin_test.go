//go:build darwin

package swiftgen

import (
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

// V1's re-classification of the two CoreAI model-construction routes.
//
// This EXTENDS TestF2CoreAIRoutesClassified rather than replacing it: that
// test still runs, unchanged, and still walks the refusal chain. What this
// file adds is the three things F2 named as what was left — a foreign module's
// types, the resilient aggregates, and the defaults — measured again after V1,
// so the slice reports progress on DEV whether or not H27 ever answers.
//
// Nothing here resolves a CoreAI symbol, opens a CoreAI image or calls either
// route. It is a read of an interface FILE and a run of swiftgo's own parser,
// mangler and generator over it. H27 was unreachable at both ends of this
// slice, as it was through A1 and F2.

// TestV1CoreAIRoutesReclassified says, per route and per blocker, what is true
// now. Each assertion is either a fact V1 established or a blocker V1
// deliberately did not remove; a later slice that lifted one without measuring
// it reddens here rather than quietly producing a binding.
func TestV1CoreAIRoutesReclassified(t *testing.T) {
	routes, decls := loadCoreAIRoutes(t)
	both := append(append([]swiftinterface.Decl{}, decls...), coreAIRuntimeDecls(t)...)

	for _, r := range routes {
		d := r.decl
		t.Run(r.name, func(t *testing.T) {
			// BLOCKER: the resilient aggregate arguments. What V1
			// establishes about them is the OWNERSHIP, and it is
			// read off the declaration rather than assumed: not one
			// parameter of either route carries an ownership
			// modifier, so every one is @in_guaranteed — the caller
			// allocates the buffer, the callee only borrows it, and
			// the caller destroys it exactly once.
			//
			// Before V1 the parser discarded the modifier, so this
			// could not have been read at all: a route whose
			// aggregate was spelled consuming would have looked
			// identical, and the binding would have destroyed a
			// value the callee had already destroyed.
			for i, p := range d.Params {
				if p.Ownership != "" {
					t.Errorf("parameter %d (%s) is spelled %s; every aggregate of both routes was read as @in_guaranteed, and an @in one is refused by name", i, p.Label, p.Ownership)
				}
				if why := paramOwnershipReason(i, p); why != "" {
					t.Errorf("parameter %d is refused for its ownership: %s", i, why)
				}
			}

			// BLOCKER: the defaults. V1 records the expression
			// verbatim, which F2 recorded as something nothing in
			// swiftgo did. Every defaulted parameter of both routes
			// is spelled ".default".
			var defaulted []string
			for i, p := range d.Params {
				if p.Default == "" {
					continue
				}
				defaulted = append(defaulted, p.Label)
				if p.Default != ".default" {
					t.Errorf("parameter %d (%s) defaults to %q; both routes default every optional argument to .default", i, p.Label, p.Default)
				}
				if got := classifyDefault(p.Default); got != defaultStaticMember {
					t.Errorf("parameter %d default %q classified %q, want %q", i, p.Default, got, defaultStaticMember)
				}
			}
			t.Logf("defaulted parameters: %v", defaulted)
			if len(defaulted) == 0 {
				t.Fatal("no parameter of this route carries a default; F2 read one for init and three for specialize, so either the interface changed or the parser stopped recording them")
			}

			// THE DELIVERABLE for the defaults: a refusal that names
			// the symbol. The generator symbol is derived from the
			// route's own symbol, which swiftgo can now spell —
			// including the extension-context component that says
			// the subject type is another module's.
			sym, err := v1CoreAIRouteSymbol(d)
			if err != nil {
				t.Fatalf("mangling this route: %v", err)
			}
			t.Logf("route symbol: %s", sym)
			why := defaultArgumentRefusal(sym, d.Params)
			t.Logf("default-argument refusal: %s", why)
			if why == "" {
				t.Fatal("no refusal for the defaults; every optional argument of both routes is defaulted and none is synthesized")
			}
			for i, p := range d.Params {
				if p.Default == "" {
					continue
				}
				gen := defaultArgumentGenerator(sym, i)
				if !strings.Contains(why, gen) {
					t.Errorf("the refusal does not name parameter %d's default-argument generator %s", i, gen)
				}
			}
			if !strings.Contains(why, "LOCAL symbol") {
				t.Error("the refusal does not say the generator is local, which is the whole reason it cannot be called")
			}

			// BLOCKER: the foreign-module subject type. What V1
			// establishes is that this is a CLASSIFIER limitation
			// and not a MANGLER one — the symbol above carries the
			// extension-context component, and it is the shape the
			// compiler emits for an extension of another module's
			// type. What is still missing is that the extension does
			// not resolve for the generator, so no member path owns
			// the declaration.
			switch d.Kind {
			case swiftinterface.KindInit:
				// A NEW blocker this slice measured, and it is a
				// MANGLER one rather than a classifier one:
				// swiftmangle.Init carries one module, so it
				// cannot say that the initializer is written in
				// CoreAIDelegates while the type it initializes
				// is CoreAIRuntime's. The symbol below is rooted
				// in the wrong module and carries no
				// extension-context component at all — the
				// silent-wrong-symbol shape this project
				// refuses — so it is recorded here rather than
				// used.
				if strings.HasPrefix(sym, "$s13CoreAIRuntime") {
					t.Errorf("the initializer now mangles rooted in CoreAIRuntime (%s); swiftmangle.Init has no NominalModule, and this assertion is what records that it does not", sym)
				}
				t.Logf("BLOCKER, new in V1: swiftmangle.Init has no NominalModule, so an initializer written in an extension of ANOTHER module's type cannot be spelled. It mangles %s, rooted in CoreAIDelegates with no extension context, which is a well-formed symbol naming nothing", sym)
			default:
				if !strings.HasPrefix(sym, "$s13CoreAIRuntime7AIModelV0A11AIDelegatesE") {
					t.Errorf("route symbol %s is not rooted in CoreAIRuntime.AIModel with a CoreAIDelegates extension context; the foreign-module shape is the first blocker and this is what says swiftgo can spell it", sym)
				}
			}
			if d.ExtensionResolved {
				t.Error("the extension now resolves; the first blocker was read as an unresolved foreign extension and that is no longer what the parser says")
			}
			if receiverMemberOf(d) != "" {
				t.Error("a member path now owns this declaration; the blocker chain this file reports is stale")
			}

			// The generator still refuses, and V1 did not change
			// that. The refusal is walked exactly as F2 walks it,
			// and the LAST link is what this slice reports.
			local := *d
			local.ExtensionResolved = true
			local.Module = "CoreAIDelegates"
			g := &Generator{
				Module: "CoreAIDelegates", MinimumMacOS: "27.0",
				Decls: both, Probe: func(string) error { return nil },
				AsyncFuncs: []string{"specialize", "init"},
			}
			if local.Kind == swiftinterface.KindInit {
				t.Log("last link for init: an async INITIALIZER, which is neither of the two member shapes F2 landed; its symbol is the cfC/cfc pair and its self is a metatype")
				return
			}
			_, last := g.bindStaticAsync(&local)
			t.Logf("last link: %s", last)
			if last == "" {
				t.Fatal("the generator bound specialize; nothing in this slice passed a resilient aggregate to an ASYNC callee and nothing called CoreAI at all")
			}
		})
	}
}

// v1CoreAIRouteSymbol mangles one of the two routes with swiftgo's own
// mangler. It is the fact that the foreign-module blocker is a classifier
// limitation rather than a mangler one: the subject type is CoreAIRuntime's
// and the declaration is written in CoreAIDelegates, and the symbol carries
// both.
func v1CoreAIRouteSymbol(d *swiftinterface.Decl) (string, error) {
	kinds := map[string]swiftmangle.Nominal{
		"CoreAIRuntime.AIModel":                 swiftmangle.Struct,
		"Foundation.URL":                        swiftmangle.Struct,
		"CoreAIDelegates.SpecializationOptions": swiftmangle.Struct,
		"CoreAIDelegates.AIModelCache":          swiftmangle.Class,
		"CoreAIDelegates.AIModelCache.Policy":   swiftmangle.Enum,
	}
	params := swiftParamTypes(d.Params)
	labels := make([]string, len(d.Params))
	for i, p := range d.Params {
		labels[i] = p.Label
	}
	if d.Kind == swiftinterface.KindInit {
		return swiftmangle.MangleInitializer(swiftmangle.Init{
			Module:  "CoreAIDelegates",
			Nominal: "AIModel", NominalKind: swiftmangle.Struct,
			Params: params, Labels: labels, TypeKinds: kinds,
		})
	}
	result := ""
	if len(d.Results) == 1 {
		result = d.Results[0]
	}
	return swiftmangle.MangleFunc(swiftmangle.Func{
		Module:  "CoreAIDelegates",
		Nominal: "AIModel", NominalKind: swiftmangle.Struct, NominalModule: "CoreAIRuntime",
		Name:   d.Name,
		Params: params, Labels: labels, Result: result,
		Async: d.IsAsync, Throws: d.IsThrows, Static: d.IsStatic,
		TypeKinds: kinds,
	})
}
