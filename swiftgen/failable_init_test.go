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
		Reason:          "failable initializer; return representation is unmeasured",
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
	wantRefusal := "failable-initializer: failable initializer; return representation is unmeasured"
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
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}
	var failableRefused bool
	for _, ref := range res.Refused {
		d := &f.Decls[ref.Index]
		if d.Kind == swiftinterface.KindInit && d.InitFailability == swiftinterface.FailableOptional {
			failableRefused = true
			wantReason := "failable-initializer: failable initializer; return representation is unmeasured"
			if ref.Reason != wantReason {
				t.Errorf("refusal reason = %q, want %q", ref.Reason, wantReason)
			}
		}
	}
	if !failableRefused {
		t.Errorf("failable init was not in refused list")
	}
	// Verify that generated code contains no constructor for failValue
	for name, content := range res.Files {
		if strings.HasSuffix(name, ".go") {
			s := string(content)
			if strings.Contains(s, "failValue") || strings.Contains(s, "FailValue") {
				t.Errorf("generated Go file %s contains reference to failable init: %s", name, s)
			}
		}
	}
}
