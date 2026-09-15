package swiftgen

import (
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

func TestFailableInitDeclarationIdentity(t *testing.T) {
	tests := []struct {
		name string
		decl swiftinterface.Decl
		want string
	}{
		{
			name: "ordinary struct init",
			decl: swiftinterface.Decl{
				Module:          "Foundation",
				ParentType:      "URL",
				Kind:            swiftinterface.KindInit,
				InitFailability: swiftinterface.FailableNone,
				Params: []swiftinterface.Param{
					{Label: "fileURLWithPath", Type: "Swift.String"},
				},
			},
			want: "Foundation.URL.init(fileURLWithPath: Swift.String)",
		},
		{
			name: "failable struct init",
			decl: swiftinterface.Decl{
				Module:          "Foundation",
				ParentType:      "URL",
				Kind:            swiftinterface.KindInit,
				InitFailability: swiftinterface.FailableOptional,
				Params: []swiftinterface.Param{
					{Label: "string", Type: "Swift.String"},
				},
			},
			want: "Foundation.URL.init?(string: Swift.String)",
		},
		{
			name: "iuo struct init",
			decl: swiftinterface.Decl{
				Module:          "Demo",
				ParentType:      "Target",
				Kind:            swiftinterface.KindInit,
				InitFailability: swiftinterface.FailableIUO,
				Params: []swiftinterface.Param{
					{Label: "value", Type: "Swift.Int"},
				},
			},
			want: "Demo.Target.init!(value: Swift.Int)",
		},
		{
			name: "extension failable init",
			decl: swiftinterface.Decl{
				Module:           "Demo",
				Scope:            swiftinterface.ScopeExtension,
				ExtensionNominal: "Demo.Target",
				Kind:             swiftinterface.KindInit,
				InitFailability:  swiftinterface.FailableOptional,
				Params: []swiftinterface.Param{
					{Label: "tag", Type: "Swift.Int"},
				},
			},
			want: "Demo.ext:Target.init?(tag: Swift.Int)",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := declIdentity(&tc.decl); got != tc.want {
				t.Errorf("declIdentity = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestFailableInitRefusedWithoutNonfailableEmission(t *testing.T) {
	receiver := ReceiverBinding{
		TypeName:    "Target",
		Initializer: "init",
		InitParams:  []string{"int"},
		InitLabels:  []string{"value"},
	}

	ordinaryInit := swiftinterface.Decl{
		Module:          "Demo",
		ParentType:      "Target",
		ParentKind:      swiftinterface.KindStruct,
		Kind:            swiftinterface.KindInit,
		InitFailability: swiftinterface.FailableNone,
		Params:          []swiftinterface.Param{{Label: "value", Type: "Swift.Int"}},
		Verdict:         swiftinterface.VerdictDirect,
	}

	failableInit := swiftinterface.Decl{
		Module:          "Demo",
		ParentType:      "Target",
		ParentKind:      swiftinterface.KindStruct,
		Kind:            swiftinterface.KindInit,
		InitFailability: swiftinterface.FailableOptional,
		Params:          []swiftinterface.Param{{Label: "value", Type: "Swift.Int"}},
		Verdict:         swiftinterface.VerdictFailableInit,
		Reason:          "failable initializer; admission is per identity and each parameter list needs its own measured lowering",
	}

	// 1. receiverDeclAccepted must accept ordinary init, but reject failable init even with matching params.
	if !receiverDeclAccepted(receiver, &ordinaryInit) {
		t.Errorf("receiverDeclAccepted(ordinaryInit) = false, want true")
	}
	if receiverDeclAccepted(receiver, &failableInit) {
		t.Errorf("receiverDeclAccepted(failableInit) = true, want false")
	}

	// 2. receiverDeclSymbols must return nil for failable init.
	if syms := receiverDeclSymbols(receiver, &failableInit); syms != nil {
		t.Errorf("receiverDeclSymbols(failableInit) = %v, want nil", syms)
	}

	// 3. addReceiverMember must not admit failable init into inits even if verdict was Direct.
	g := &Generator{}
	gr := &receiverGroup{name: "Target"}
	g.addReceiverMember(gr, &ordinaryInit)
	if len(gr.inits) != 1 {
		t.Fatalf("gr.inits after ordinaryInit = %d, want 1", len(gr.inits))
	}
	g.addReceiverMember(gr, &failableInit)
	if len(gr.inits) != 1 {
		t.Fatalf("gr.inits after failableInit = %d, want 1 (must not admit failable init)", len(gr.inits))
	}

	// 4. Refusal reason must be explicit.
	refusal := g.receiverRefusalKind(&failableInit, false)
	wantRefusal := "failable-initializer: failable initializer; admission is per identity and each parameter list needs its own measured lowering"
	if refusal != wantRefusal {
		t.Errorf("receiverRefusalKind = %q, want %q", refusal, wantRefusal)
	}
}

func TestFailableInitGeneratorEndToEnd(t *testing.T) {
	src := `// swift-interface-format-version: 1.0
// swift-compiler-version: Apple Swift version 6.3.3
// swift-module-flags: -target arm64-apple-macosx26.0 -enable-library-evolution -module-name Fixture
public struct Probe {
  public var value: Swift.Int
  public init(value: Swift.Int)
  public init?(failValue: Swift.Int)
}
`
	f, err := swiftinterface.Parse(strings.NewReader(src), "Fixture")
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}
	for i := range f.Decls {
		swiftinterface.Classify(&f.Decls[i], 0)
	}
	g := &Generator{
		Module:       "Fixture",
		Header:       f.Header,
		Decls:        f.Decls,
		Probe:        resolveAll,
		MinimumMacOS: "26.0",
		Library:      "libfixture.dylib",
		Selection: &Selection{
			Module: "Fixture",
			Receivers: []ReceiverSelection{{
				Kind: swiftinterface.KindStruct,
				Name: "Probe",
				Initializers: []Signature{
					{Labels: []string{"value"}, Params: []string{"Swift.Int"}},
				},
				Members: []MemberSelection{{Kind: swiftinterface.KindVar, Name: "value"}},
			}},
		},
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}

	// 1. Verify ordinary initializer is accepted in res.Accepted.
	var ordinaryAccepted bool
	for _, acc := range res.Accepted {
		d := &f.Decls[acc.Index]
		if d.Kind == swiftinterface.KindInit && d.InitFailability == swiftinterface.FailableNone {
			ordinaryAccepted = true
			if acc.Identity != "Fixture.Probe.init(value: Swift.Int)" {
				t.Errorf("ordinary init identity = %q, want Fixture.Probe.init(value: Swift.Int)", acc.Identity)
			}
		}
	}
	if !ordinaryAccepted {
		t.Fatalf("ordinary init was not accepted in generation")
	}

	// 2. Verify failable initializer is refused with explicit reason.
	var failableRefused bool
	for _, ref := range res.Refused {
		d := &f.Decls[ref.Index]
		if d.Kind == swiftinterface.KindInit && d.InitFailability == swiftinterface.FailableOptional {
			failableRefused = true
			wantReason := "failable-initializer: failable initializer; admission is per identity and each parameter list needs its own measured lowering"
			if ref.Reason != wantReason {
				t.Errorf("refusal reason = %q, want %q", ref.Reason, wantReason)
			}
		}
	}
	if !failableRefused {
		t.Errorf("failable init was not in refused list")
	}

	// 3. Verify that generated code contains constructor for ordinary init (NewProbe)
	// and NO constructor for failable init (failValue).
	goSrc := string(res.Files["fixture.gen.go"])
	if !strings.Contains(goSrc, "func (lib *Handle) NewProbe(") {
		t.Errorf("generated Go source missing ordinary constructor NewProbe: %s", goSrc)
	}
	if strings.Contains(goSrc, "failValue") || strings.Contains(goSrc, "FailValue") {
		t.Errorf("generated Go source contains reference to failable init: %s", goSrc)
	}
}

// TestUnmatchedFailableInitializerIsAnError pins the position
// [Generator.FailableInitializers] takes on an entry that names nothing.
//
// The list is surgical — one exact identity, parameter types spelled out, per
// initializer whose ABI has been measured — so an entry matching no
// declaration is a typo or a mangled flag value, never a deliberate no-op. It
// therefore follows [Generator.Substitutions] and errors, rather than
// [Generator.AsyncFuncs], where a list spanning frameworks expects most of its
// names to be absent from any single interface.
//
// The multi-parameter row is the case that motivated this. Its identity holds
// a comma of its own, so under the old comma-separated -failableinits flag it
// arrived as two fragments; each named nothing, and the generator bound nothing
// and said nothing. Now it is named.
func TestUnmatchedFailableInitializerIsAnError(t *testing.T) {
	const src = `public struct Wide {
  public init?(tag: Swift.String)
}
`
	for _, test := range []struct {
		name     string
		identity string
	}{
		{
			name:     "typo in the label",
			identity: "mp.Wide.init?(taag: Swift.String)",
		},
		{
			name:     "not marked failable",
			identity: "mp.Wide.init(tag: Swift.String)",
		},
		{
			// The fragments a comma-separated flag used to produce.
			name:     "fragment of a multi-parameter identity",
			identity: "mp.Wide.init?(tag: Swift.String",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			parsed, err := swiftinterface.Parse(strings.NewReader(src), "mp")
			if err != nil {
				t.Fatal(err)
			}
			decls := parsed.Decls
			for i := range decls {
				decls[i].Module = "mp"
				swiftinterface.Classify(&decls[i], 0)
			}
			g := Generator{Module: "mp", Header: testHeader("mp"), MinimumMacOS: "26.0",
				Library: "libmp.dylib", Decls: decls, Probe: resolveAll,
				FailableInitializers: []string{test.identity}}
			_, err = g.Generate()
			if err == nil {
				t.Fatalf("Generate accepted %q, which names no initializer", test.identity)
			}
			if !strings.Contains(err.Error(), "names no initializer") || !strings.Contains(err.Error(), test.identity) {
				t.Errorf("error %q does not name the unmatched identity", err)
			}
		})
	}

	// The control: the identity that does match is not rejected by this
	// check. It may still be refused by the measured contract, which is a
	// different and already-loud answer, so this half asserts only that
	// Generate does not fail with the unmatched-identity error.
	parsed, err := swiftinterface.Parse(strings.NewReader(src), "mp")
	if err != nil {
		t.Fatal(err)
	}
	decls := parsed.Decls
	for i := range decls {
		decls[i].Module = "mp"
		swiftinterface.Classify(&decls[i], 0)
	}
	g := Generator{Module: "mp", Header: testHeader("mp"), MinimumMacOS: "26.0",
		Library: "libmp.dylib", Decls: decls, Probe: resolveAll,
		FailableInitializers: []string{"mp.Wide.init?(tag: Swift.String)"}}
	if _, err := g.Generate(); err != nil && strings.Contains(err.Error(), "names no initializer") {
		t.Errorf("Generate rejected the identity that does match: %v", err)
	}
}
