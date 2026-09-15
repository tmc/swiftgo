package swiftinterface

import (
	"strings"
	"testing"
)

func TestFailableInitParsing(t *testing.T) {
	tests := []struct {
		name            string
		input           string
		wantFailability Failability
		wantParams      []string
		wantLabels      []string
		wantGenerics    []string
		wantParentKind  DeclKind
		wantParentType  string
		wantScope       ScopeKind
		wantAvail       bool
	}{
		{
			name: "ordinary struct init",
			input: `public struct Target {
  public init(value: Swift.Int)
}`,
			wantFailability: FailableNone,
			wantParams:      []string{"Swift.Int"},
			wantLabels:      []string{"value"},
			wantParentKind:  KindStruct,
			wantParentType:  "Target",
			wantScope:       ScopeType,
		},
		{
			name: "failable struct init",
			input: `public struct Target {
  public init?(value: Swift.Int)
}`,
			wantFailability: FailableOptional,
			wantParams:      []string{"Swift.Int"},
			wantLabels:      []string{"value"},
			wantParentKind:  KindStruct,
			wantParentType:  "Target",
			wantScope:       ScopeType,
		},
		{
			name: "implicitly unwrapped struct init",
			input: `public struct Target {
  public init!(value: Swift.Int)
}`,
			wantFailability: FailableIUO,
			wantParams:      []string{"Swift.Int"},
			wantLabels:      []string{"value"},
			wantParentKind:  KindStruct,
			wantParentType:  "Target",
			wantScope:       ScopeType,
		},
		{
			name: "generic non-failable init",
			input: `public struct Target {
  public init<T>(value: T)
}`,
			wantFailability: FailableNone,
			wantParams:      []string{"T"},
			wantLabels:      []string{"value"},
			wantGenerics:    []string{"T"},
			wantParentKind:  KindStruct,
			wantParentType:  "Target",
			wantScope:       ScopeType,
		},
		{
			name: "generic failable init",
			input: `public struct Target {
  public init?<T>(value: T)
}`,
			wantFailability: FailableOptional,
			wantParams:      []string{"T"},
			wantLabels:      []string{"value"},
			wantGenerics:    []string{"T"},
			wantParentKind:  KindStruct,
			wantParentType:  "Target",
			wantScope:       ScopeType,
		},
		{
			name: "generic IUO init",
			input: `public struct Target {
  public init!<T>(value: T)
}`,
			wantFailability: FailableIUO,
			wantParams:      []string{"T"},
			wantLabels:      []string{"value"},
			wantGenerics:    []string{"T"},
			wantParentKind:  KindStruct,
			wantParentType:  "Target",
			wantScope:       ScopeType,
		},
		{
			name: "multiline attributes and availability",
			input: `public struct Target {
  @available(macOS 10.10, *)
  @_disfavoredOverload
  public init?(string: Swift.String)
}`,
			wantFailability: FailableOptional,
			wantParams:      []string{"Swift.String"},
			wantLabels:      []string{"string"},
			wantParentKind:  KindStruct,
			wantParentType:  "Target",
			wantScope:       ScopeType,
			wantAvail:       true,
		},
		{
			name: "class context",
			input: `public class ClassTarget {
  public init?(code: Swift.Int)
}`,
			wantFailability: FailableOptional,
			wantParams:      []string{"Swift.Int"},
			wantLabels:      []string{"code"},
			wantParentKind:  KindClass,
			wantParentType:  "ClassTarget",
			wantScope:       ScopeType,
		},
		{
			name: "extension context",
			input: `extension Target {
  public init?(tag: Swift.Int)
}`,
			wantFailability: FailableOptional,
			wantParams:      []string{"Swift.Int"},
			wantLabels:      []string{"tag"},
			wantParentType:  "",
			wantScope:       ScopeExtension,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			parsed, err := Parse(strings.NewReader(tc.input), "TestModule")
			if err != nil {
				t.Fatalf("Parse failed: %v", err)
			}
			var inits []Decl
			for _, d := range parsed.Decls {
				if d.Kind == KindInit {
					inits = append(inits, d)
				}
			}
			if len(inits) != 1 {
				t.Fatalf("found %d initializers, want 1", len(inits))
			}
			d := inits[0]
			if d.InitFailability != tc.wantFailability {
				t.Errorf("InitFailability = %q, want %q", d.InitFailability, tc.wantFailability)
			}
			if tc.wantParentKind != "" && d.ParentKind != tc.wantParentKind {
				t.Errorf("ParentKind = %q, want %q", d.ParentKind, tc.wantParentKind)
			}
			if tc.wantParentType != "" && d.ParentType != tc.wantParentType {
				t.Errorf("ParentType = %q, want %q", d.ParentType, tc.wantParentType)
			}
			if d.Scope != tc.wantScope {
				t.Errorf("Scope = %q, want %q", d.Scope, tc.wantScope)
			}
			if len(d.Params) != len(tc.wantParams) {
				t.Fatalf("len(Params) = %d, want %d", len(d.Params), len(tc.wantParams))
			}
			for i, p := range d.Params {
				if p.Type != tc.wantParams[i] {
					t.Errorf("param[%d].Type = %q, want %q", i, p.Type, tc.wantParams[i])
				}
				if p.Label != tc.wantLabels[i] {
					t.Errorf("param[%d].Label = %q, want %q", i, p.Label, tc.wantLabels[i])
				}
			}
			if len(tc.wantGenerics) > 0 {
				var gotGenerics []string
				for _, g := range d.GenericParams {
					gotGenerics = append(gotGenerics, g.Name)
				}
				if strings.Join(gotGenerics, ",") != strings.Join(tc.wantGenerics, ",") {
					t.Errorf("GenericParams = %v, want %v", gotGenerics, tc.wantGenerics)
				}
			}
			if tc.wantAvail && len(d.Availability) == 0 {
				t.Errorf("Availability is empty, want non-empty")
			}
		})
	}
}

func TestFailableInitFollowingSiblings(t *testing.T) {
	src := `public struct SiblingTarget {
  public init?(code: Swift.Int)
  public func siblingMethod() -> Swift.Int
  public var siblingProp: Swift.Int
}
`
	parsed, err := Parse(strings.NewReader(src), "TestModule")
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if len(parsed.Decls) != 4 { // Struct, Init, Func, Var
		t.Fatalf("parsed %d decls, want 4", len(parsed.Decls))
	}
	dInit := parsed.Decls[1]
	if dInit.Kind != KindInit || dInit.InitFailability != FailableOptional {
		t.Errorf("dInit = %+v, want KindInit and FailableOptional", dInit)
	}
	dFunc := parsed.Decls[2]
	if dFunc.Kind != KindFunc || dFunc.Name != "siblingMethod" || dFunc.ParentType != "SiblingTarget" {
		t.Errorf("dFunc = %+v, want siblingMethod on SiblingTarget", dFunc)
	}
	dVar := parsed.Decls[3]
	if dVar.Kind != KindVar || dVar.Name != "siblingProp" || dVar.ParentType != "SiblingTarget" {
		t.Errorf("dVar = %+v, want siblingProp on SiblingTarget", dVar)
	}
}

func TestFailableInitClassification(t *testing.T) {
	src := `public struct Target {
  public init(ordinary: Swift.Int)
  public init?(failable: Swift.Int)
  public init!(iuo: Swift.Int)
  @inlinable public init?(inlinableFailable: Swift.Int)
  public init?<T>(genericFailable: T)
}
`
	parsed, err := Parse(strings.NewReader(src), "TestModule")
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	var inits []Decl
	for _, d := range parsed.Decls {
		if d.Kind == KindInit {
			inits = append(inits, d)
		}
	}
	if len(inits) != 5 {
		t.Fatalf("found %d inits, want 5", len(inits))
	}
	for i := range inits {
		Classify(&inits[i], 0)
	}

	wantVerdicts := []struct {
		label   string
		verdict Verdict
		reason  string
	}{
		{"ordinary", VerdictDirect, "direct call"},
		{"failable", VerdictFailableInit, "failable initializer; admission is per identity and each parameter list needs its own measured lowering"},
		{"iuo", VerdictFailableInit, "failable initializer; admission is per identity and each parameter list needs its own measured lowering"},
		{"inlinableFailable", VerdictInlinable, "inlinable declaration; no function mangler names its symbol to resolve"},
		{"genericFailable", VerdictGeneric, "generic signature"},
	}

	for i, w := range wantVerdicts {
		d := inits[i]
		if d.Verdict != w.verdict {
			t.Errorf("[%s] verdict = %q, want %q", w.label, d.Verdict, w.verdict)
		}
		if d.Reason != w.reason {
			t.Errorf("[%s] reason = %q, want %q", w.label, d.Reason, w.reason)
		}
	}
}

func TestFailableInitMutationDetection(t *testing.T) {
	// A mutation removing '?' recognition must fail this test:
	// init?(...) must parse as KindInit with InitFailability == FailableOptional,
	// not be dropped or swallowed.
	src := "public struct Probe {\n  public init?(value: Swift.Int)\n}\n"
	parsed, err := Parse(strings.NewReader(src), "Fixture")
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}
	var found int
	for _, d := range parsed.Decls {
		if d.Kind == KindInit && d.InitFailability == FailableOptional {
			found++
		}
	}
	if found != 1 {
		t.Fatalf("mutation detection failed: found %d failable initializers with FailableOptional, want 1", found)
	}
}
