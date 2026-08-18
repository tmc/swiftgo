//go:build darwin

package swiftgen

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// The F2 classification of the two CoreAI routes.
//
// F1 established that the SYNCHRONOUS route reads an already-specialized
// asset: 301 candidates on H27, zero loadable, 93 failing "Missing hash file".
// The two routes that BUILD one are both async throws:
//
//	AIModel.init(contentsOf:options:) async throws
//	AIModel.specialize(contentsOf:options:cache:cachePolicy:) async throws
//	    -> AIModel
//
// This file runs swiftgo's own parser, classifier and generator over the real
// CoreAIDelegates interface and records what each route gets. It is a
// DEV-measurable answer: the interface is a file, and reading it needs no
// CoreAI at all. It says nothing whatever about calling either route — no
// symbol is resolved here, no library is opened, and the probe below accepts
// every symbol precisely so that what is reported is the SHAPE verdict and not
// a missing image.
//
// The interface is a copy taken from an SDK, not the interface of any running
// system: its digest is logged so a later reader can tell which build was
// read. On a host without the copy this skips, and a skip is not a pass.

// coreAIInterfaceDir is where the interface copies live. The default is the
// DEV path; SWIFTGO_COREAI_INTERFACES overrides it.
func coreAIInterfaceDir() string {
	if dir := os.Getenv("SWIFTGO_COREAI_INTERFACES"); dir != "" {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, "tmp", "coreai-interfaces")
}

// coreAIRoute is one of the two declarations this slice is about.
type coreAIRoute struct {
	name string // "init(contentsOf:options:)" or "specialize"
	decl *swiftinterface.Decl
}

func loadCoreAIRoutes(t *testing.T) ([]coreAIRoute, []swiftinterface.Decl) {
	t.Helper()
	path := filepath.Join(coreAIInterfaceDir(), "CoreAIDelegates.arm64e-apple-macos.swiftinterface")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("no CoreAIDelegates interface at %s: %v", path, err)
	}
	sum := sha256.Sum256(data)
	t.Logf("interface %s sha256=%s", path, hex.EncodeToString(sum[:]))

	parsed, err := swiftinterface.ParseModuleFile(path, "CoreAIDelegates")
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	decls := parsed.Decls
	for i := range decls {
		decls[i].Module = "CoreAIDelegates"
		swiftinterface.Classify(&decls[i], 0)
	}
	var routes []coreAIRoute
	for i := range decls {
		d := &decls[i]
		if !d.IsAsync {
			continue
		}
		switch {
		case d.Kind == swiftinterface.KindInit && len(d.Params) == 2 && d.Params[0].Label == "contentsOf":
			routes = append(routes, coreAIRoute{"init(contentsOf:options:)", d})
		case d.Kind == swiftinterface.KindFunc && d.Name == "specialize":
			routes = append(routes, coreAIRoute{"specialize(contentsOf:options:cache:cachePolicy:)", d})
		}
	}
	if len(routes) != 2 {
		t.Fatalf("found %d of the two async routes in the interface, want 2", len(routes))
	}
	return routes, decls
}

// coreAIRuntimeDecls parses the CoreAIRuntime interface beside the delegates
// one. It is needed only by the controlled variation below: AIModel is
// declared there, and swiftgo generates one module at a time, so a generator
// told only about CoreAIDelegates cannot read the extended type's nominal
// kind.
func coreAIRuntimeDecls(t *testing.T) []swiftinterface.Decl {
	t.Helper()
	path := filepath.Join(coreAIInterfaceDir(), "CoreAIRuntime.arm64e-apple-macos.swiftinterface")
	parsed, err := swiftinterface.ParseModuleFile(path, "CoreAIRuntime")
	if err != nil {
		t.Skipf("no CoreAIRuntime interface at %s: %v", path, err)
	}
	decls := parsed.Decls
	for i := range decls {
		decls[i].Module = "CoreAIRuntime"
		swiftinterface.Classify(&decls[i], 0)
	}
	return decls
}

// TestF2CoreAIRoutesClassified records, for each route, the classifier's
// verdict and the generator's answer, and pins what each still needs.
//
// The assertions are the point rather than the log. Each says something that
// is true after F2 and was not true before it, or names a blocker that F2
// deliberately did not remove; a slice that lifted one of those blockers
// without measuring it would redden here rather than quietly produce a
// binding.
func TestF2CoreAIRoutesClassified(t *testing.T) {
	routes, decls := loadCoreAIRoutes(t)

	// The probe accepts every symbol. Nothing here resolves anything: the
	// question is what shape the generator makes of the declaration, and a
	// refusal for a missing image would answer a different one.
	g := &Generator{
		Module:       "CoreAIDelegates",
		MinimumMacOS: "27.0",
		Decls:        decls,
		Probe:        func(string) error { return nil },
		AsyncFuncs:   []string{"specialize", "init"},
	}

	for _, r := range routes {
		d := r.decl
		t.Run(r.name, func(t *testing.T) {
			t.Logf("verdict=%s reason=%q", d.Verdict, d.Reason)
			t.Logf("kind=%v static=%v async=%v throws=%v throwsType=%q scope=%v extends=%q manglingModule=%q",
				d.Kind, d.IsStatic, d.IsAsync, d.IsThrows, d.ThrowsType, d.Scope, d.ExtensionNominal, d.ManglingModule)
			for i, p := range d.Params {
				t.Logf("param %d: %s: %s", i, p.Label, p.Type)
			}
			t.Logf("results=%v", d.Results)

			if d.Verdict != swiftinterface.VerdictAsync {
				t.Fatalf("verdict %s; both routes are async and the classifier must say so before anything below means anything", d.Verdict)
			}
			// Plain `async throws`, not `throws(E)`. This is what
			// says the typed-throws refusal F2 kept does not block
			// either route.
			if !d.IsThrows || d.ThrowsType != "" {
				t.Fatalf("throws=%v throwsType=%q; both routes are plain async throws", d.IsThrows, d.ThrowsType)
			}

			var why string
			switch {
			case g.staticAsyncOwned(d):
				_, why = g.bindStaticAsync(d)
				t.Logf("path=static-async refusal=%q", why)
			default:
				_, why = g.bindAsync(d)
				t.Logf("path=top-level-async refusal=%q", why)
			}
			if why == "" {
				t.Fatalf("the generator produced a binding for %s. Nothing in this slice called either route, "+
					"and a binding for a declaration whose arguments were never measured is exactly the guess "+
					"this project refuses; if a later slice measured them, move this assertion rather than deleting it", r.name)
			}

			// THE FIRST BLOCKER, named exactly. It is not the async
			// ABI and it is not the argument list: it is that the
			// extension extends a type of ANOTHER module, which
			// neither member path owns. The parser says so — the
			// extension does not resolve, and its target module is
			// CoreAIRuntime while the declaration is written in
			// CoreAIDelegates — so no receiver wrapper exists for
			// AIModel and the static-async path, which is
			// specialize's shape, never sees the declaration at all.
			if d.ExtensionResolved {
				t.Errorf("the extension resolves; this route's first blocker was read as an unresolved foreign extension and that is no longer what the parser says")
			}
			if d.ExtensionModule == "" || d.ExtensionModule == "CoreAIDelegates" {
				t.Errorf("extension module %q; the route extends another module's type and that is the fact this blocker rests on", d.ExtensionModule)
			}
			if receiverMemberOf(d) != "" {
				t.Errorf("the member paths own this declaration; then the refusal above is not the one this test explains")
			}
			if !strings.Contains(why, "not a top-level function") {
				t.Errorf("refusal %q; with the member paths not owning it, the top-level path is what refuses it", why)
			}

			// THE SECOND BLOCKER, isolated by controlled variation.
			// The same declaration with its extension marked
			// resolved — the one fact the foreign target withholds —
			// reaches the shape checks, and what refuses it there is
			// the ARGUMENT LIST. Nothing else about the declaration
			// is altered, so this separates "swiftgo cannot see the
			// receiver" from "swiftgo cannot pass the arguments",
			// which the single refusal above cannot.
			//
			// This is a variation on a parsed declaration and not a
			// claim about the shipped framework: it says what
			// swiftgo would do next, not that the call would work.
			local := *d
			local.ExtensionResolved = true
			local.Module = "CoreAIDelegates"
			if local.Kind == swiftinterface.KindInit {
				t.Logf("second blocker (an initializer never reaches the member paths): an async initializer is neither of the two member shapes F2 landed; its symbol is the cfC/cfc pair and its self is a metatype")
				return
			}
			if !g.staticAsyncOwned(&local) {
				t.Fatalf("with the extension resolved the static-async path still does not own %s; the variation did not isolate anything", r.name)
			}
			_, second := g.bindStaticAsync(&local)
			t.Logf("second blocker: %s", second)
			if second == "" {
				t.Fatalf("with only the extension resolved the generator bound %s; every argument of it is a resilient aggregate this slice never passed", r.name)
			}
			if !strings.Contains(second, "AIModel") {
				t.Errorf("second blocker %q does not name AIModel; it is supposed to be that the extended type is declared in another module and its nominal kind was never read", second)
			}

			// THE THIRD BLOCKER. Told about CoreAIRuntime as well —
			// so the extended type's own declaration is in hand —
			// what refuses the route is a VALUE: the result is
			// another module's resilient struct, for which this
			// package builds no wrapper and can size no buffer.
			// After that comes the argument list, which is four
			// resilient aggregates.
			//
			// The point of walking the chain is that the single
			// refusal the generator prints names only the first
			// link, and the first link is not the interesting one.
			both := &Generator{
				Module:       "CoreAIDelegates",
				MinimumMacOS: "27.0",
				Decls:        append(append([]swiftinterface.Decl{}, decls...), coreAIRuntimeDecls(t)...),
				Probe:        func(string) error { return nil },
				AsyncFuncs:   []string{"specialize"},
			}
			_, third := both.bindStaticAsync(&local)
			t.Logf("third blocker: %s", third)
			if third == "" {
				t.Fatalf("with both modules' declarations in hand the generator bound %s; nothing in this slice passed a resilient aggregate to an async callee, and nothing called CoreAI at all", r.name)
			}
			for _, wrong := range []string{"dispatch thunk", "x20", "Tj"} {
				if strings.Contains(third, wrong) {
					t.Errorf("third blocker %q still names the async member ABI, which F2 measured and landed", wrong)
				}
			}
			if !strings.Contains(third, "async result type") && !strings.Contains(third, "parameter") {
				t.Errorf("third blocker %q names neither the result nor a parameter; after F2 what is left in the way is the values, not the call", third)
			}
		})
	}
}

// TestF2CoreAIRoutesNeed enumerates, per route, exactly what is still missing.
// It is a checklist rather than a gate: each line is one measurement a later
// slice would have to make, and the test fails only if the checklist is empty,
// which would mean the route is callable and this file is stale.
func TestF2CoreAIRoutesNeed(t *testing.T) {
	routes, _ := loadCoreAIRoutes(t)
	for _, r := range routes {
		d := r.decl
		t.Run(r.name, func(t *testing.T) {
			var need []string
			need = append(need, "an extension of ANOTHER MODULE's type: the extension does not resolve for swiftgo (target module CoreAIRuntime, declaration written in CoreAIDelegates), so neither member path owns the declaration and the extended type's nominal kind is not read either. Measured by walking it: with the extension marked resolved the refusal becomes \"static async member of AIModel, whose nominal kind was not read\", and with CoreAIRuntime's declarations in hand as well it becomes the result type")
			if d.Kind == swiftinterface.KindInit {
				need = append(need, "an async INITIALIZER: F2 landed a static member and an instance member, and an initializer is neither; its symbol is the cfC/cfc pair and its self is a metatype")
			}
			for i, p := range d.Params {
				switch {
				case p.Type == "Swift.Int":
				default:
					need = append(need, fmt.Sprintf("parameter %d (%s: %s): a resilient aggregate argument, allocated by the caller from the task allocator and freed in a resume funclet -- read from the compiler's own caller, never run", i, p.Label, p.Type))
				}
			}
			// Every parameter but the first is defaulted in the
			// interface, and the parser does not record defaults at
			// all: what the binding sees is a complete argument
			// list. The value is what is missing, and it is not
			// fetchable -- the default-argument generator is a
			// local symbol of the shipped framework.
			// UPDATED IN V1 to what is true now. F2 wrote "nothing
			// in swiftgo parses a default expression out of an
			// interface"; V1's parser records the expression
			// verbatim in Param.Default, and swiftgen names the
			// generator symbol in a refusal. What is still missing
			// is smaller and is what this line now says.
			need = append(need, "the default values .default (SpecializationOptions), .default (AIModelCache) and .default (Policy): the parser now records each expression verbatim and the refusal names the default-argument generator that does not resolve, so what is left is materializing the value — and \".default\" does not say WHICH exported symbol to call, because the leading dot elides the type and a static property's getter and an enum case's descriptor are different symbols")
			if len(d.Results) == 1 && strings.HasPrefix(d.Results[0], "CoreAIRuntime.") {
				need = append(need, "the result type CoreAIRuntime.AIModel is another module's resilient struct: F2 sizes an indirect result from a receiver wrapper of the module being generated, and no wrapper is built for a foreign type")
			}
			need = append(need, "arm64e: the CoreAI images ship only an arm64e slice, where the AsyncContextParent (0xbda2) and AsyncContextResume (0xd707) discriminators and the async function pointer's own signing are real rather than the no-ops they are on the plain arm64 everything in this slice was measured on")
			need = append(need, "a host with CoreAI. H27 was unreachable throughout this slice, so no symbol of either route was resolved and neither was called")
			if len(need) == 0 {
				t.Fatal("nothing is missing for this route, which would mean it is callable; this checklist is stale")
			}
			for i, n := range need {
				t.Logf("still needs %d: %s", i+1, n)
			}
		})
	}
}
