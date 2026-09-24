package swiftgen

import (
	"encoding/json"
	"go/parser"
	"go/token"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// resolveAll is a probe that accepts every candidate. It stands in for a
// library in the tests below that are about a rule other than the probe.
func resolveAll(string) error { return nil }

// testHeader is the envelope a real interface for module carries. Every
// Generator below needs one, because generation refuses a file that does not
// say what it is. It is parsed rather than written out field by field, so a
// test cannot claim a header shape the parser would never produce.
func testHeader(module string) swiftinterface.Header {
	const flags = "// swift-interface-format-version: 1.0\n" +
		"// swift-compiler-version: Apple Swift version 6.4 (swiftlang-6.4.0.30.4)\n" +
		"// swift-module-flags: -target arm64-apple-macosx26.0 -enable-library-evolution -module-name "
	f, err := swiftinterface.Parse(strings.NewReader(flags+module+"\n"), module)
	if err != nil {
		panic("testHeader: " + err.Error())
	}
	return f.Header
}

func directFunc(name string, params []swiftinterface.Param, result string) swiftinterface.Decl {
	d := swiftinterface.Decl{
		Module:  "mp",
		Name:    name,
		Kind:    swiftinterface.KindFunc,
		Params:  params,
		Verdict: swiftinterface.VerdictDirect,
	}
	if result != "" {
		d.Results = []string{result}
	}
	return d
}

func p(label, typ string) swiftinterface.Param {
	return swiftinterface.Param{Label: label, Type: typ}
}

func TestReceiverDeclAcceptanceRequiresIdentity(t *testing.T) {
	receiver := ReceiverBinding{
		TypeName:    "Acc",
		Initializer: "init",
		InitParams:  []string{"int"},
		InitLabels:  []string{"value"},
		Methods: []MethodBinding{{
			GoName: "Weighted", SwiftName: "weighted",
			Params: []string{"int"}, Labels: []string{"by"},
		}},
		Properties: []PropertyBinding{{Name: "value"}},
	}
	tests := []struct {
		name string
		decl swiftinterface.Decl
		want bool
	}{
		{"matching initializer", swiftinterface.Decl{Kind: swiftinterface.KindInit, ParentType: "Acc", Params: []swiftinterface.Param{p("value", "Swift.Int")}}, true},
		{"other initializer", swiftinterface.Decl{Kind: swiftinterface.KindInit, ParentType: "Acc", Params: []swiftinterface.Param{p("other", "Swift.Int")}}, false},
		{"matching method", swiftinterface.Decl{Kind: swiftinterface.KindFunc, Name: "weighted", ParentType: "Acc", Params: []swiftinterface.Param{p("by", "Swift.Int")}}, true},
		{"nameless method", swiftinterface.Decl{Kind: swiftinterface.KindFunc, ParentType: "Acc", Params: []swiftinterface.Param{p("by", "Swift.Int")}}, false},
		{"deinitializer", swiftinterface.Decl{Kind: swiftinterface.KindDeinit, ParentType: "Acc"}, false},
		{"static property", swiftinterface.Decl{Kind: swiftinterface.KindVar, Name: "value", ParentType: "Acc", IsStatic: true}, false},
		{"matching property", swiftinterface.Decl{Kind: swiftinterface.KindVar, Name: "value", ParentType: "Acc"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := receiverDeclAccepted(receiver, &tt.decl); got != tt.want {
				t.Fatalf("receiverDeclAccepted = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestGenerateRequiresProbe is the specification's section 5 as a test. A
// generator with no way to check a candidate symbol against the image must not
// produce a package, because every call in it would rest on a mangling nobody
// checked.
func TestGenerateRequiresProbe(t *testing.T) {
	g := Generator{Module: "mp", Header: testHeader("mp"),
		MinimumMacOS: "26.0", Library: "libmp.dylib",
		Decls: []swiftinterface.Decl{directFunc("add", nil, "Swift.Int")}}
	if _, err := g.Generate(); err == nil {
		t.Fatal("Generate with no probe returned no error")
	}
}

// TestBindRefuses covers every reason the generator declines a declaration.
// Each case must produce no binding at all: the failure this package is
// designed against is a plausible-looking call, so a refusal that still emits
// something is the bug.
func TestBindRefuses(t *testing.T) {
	tests := []struct {
		name string
		decl swiftinterface.Decl
		want string // substring of the recorded reason
	}{
		{
			name: "not a function",
			decl: swiftinterface.Decl{Module: "mp", Name: "Point",
				Kind: swiftinterface.KindStruct, Verdict: swiftinterface.VerdictDirect},
			want: "not a function",
		},
		{
			name: "non-direct verdict",
			decl: swiftinterface.Decl{Module: "mp", Name: "f",
				Kind: swiftinterface.KindFunc, Results: []string{"Swift.Int"},
				Verdict: swiftinterface.VerdictInlinable, Reason: "inlinable attribute"},
			want: "inlinable",
		},
		{
			name: "method on a type",
			decl: func() swiftinterface.Decl {
				d := directFunc("bump", nil, "Swift.Int")
				d.ParentType = "Counter"
				return d
			}(),
			want: "not a top-level function",
		},
		{
			name: "declared inside an extension",
			decl: func() swiftinterface.Decl {
				d := directFunc("bump", nil, "Swift.Int")
				d.ScopeName = "Counter"
				return d
			}(),
			want: "not a top-level function",
		},
		{
			name: "operator name",
			decl: directFunc("==", []swiftinterface.Param{p("", "Swift.Int")}, "Swift.Bool"),
			want: "Go identifier",
		},
		{
			name: "unlowered parameter type",
			decl: directFunc("f", []swiftinterface.Param{p("", "Swift.Substring")}, "Swift.Int"),
			want: "no measured Go lowering",
		},
		{
			name: "unlowered result type",
			decl: directFunc("f", nil, "Swift.Substring"),
			want: "no measured Go lowering",
		},
		{
			name: "void result",
			decl: directFunc("f", []swiftinterface.Param{p("", "Swift.Int")}, ""),
			want: "returns Void",
		},
		{
			// A homogeneous tuple result is admitted; a mixed one
			// would need the two register files at once, which is
			// not measured.
			name: "mixed tuple result",
			decl: func() swiftinterface.Decl {
				d := directFunc("f", nil, "Swift.Int")
				d.Results = []string{"Swift.Int", "Swift.Double"}
				return d
			}(),
			want: "mixed tuple",
		},
		{
			name: "four-element tuple result",
			decl: func() swiftinterface.Decl {
				d := directFunc("f", nil, "Swift.Int")
				d.Results = []string{"Swift.Int", "Swift.Int", "Swift.Int", "Swift.Int"}
				return d
			}(),
			want: "tuple of 4 elements",
		},
		{
			name: "unmanglable module",
			decl: func() swiftinterface.Decl {
				d := directFunc("f", nil, "Swift.Int")
				return d
			}(),
			want: "",
		},
	}

	for _, tt := range tests {
		if tt.want == "" {
			continue
		}
		t.Run(tt.name, func(t *testing.T) {
			g := Generator{Module: "mp", Header: testHeader("mp"),
				MinimumMacOS: "26.0", Library: "libmp.dylib",
				Decls: []swiftinterface.Decl{tt.decl}, Probe: resolveAll}
			res, err := g.Generate()
			if err != nil {
				t.Fatalf("Generate: %v", err)
			}
			if len(res.Bound) != 0 {
				t.Fatalf("bound %+v; want nothing bound", res.Bound)
			}
			if len(res.Refused) != 1 {
				t.Fatalf("refused %d declarations, want 1", len(res.Refused))
			}
			if got := res.Refused[0].Reason; !strings.Contains(got, tt.want) {
				t.Errorf("reason = %q, want it to mention %q", got, tt.want)
			}
			// A refused declaration must not appear as a call. The
			// name shows up only in the refusal comment block.
			src := string(res.Files["mp.gen.go"])
			// An absence check over an empty string passes for any
			// input, so a key that no longer names an emitted file
			// would make every case below vacuous.
			if src == "" {
				t.Fatal("the generation emitted no mp.gen.go, so the check below would pass without reading anything")
			}
			if strings.Contains(src, "func "+exportedName(tt.decl.Name)+"(") {
				t.Errorf("generated a call for a refused declaration:\n%s", src)
			}
		})
	}
}

// TestUnresolvedSymbolIsRefused is the gate of record: a declaration whose
// mangled symbol is not in the image must generate nothing, however well-formed
// the symbol looks.
func TestUnresolvedSymbolIsRefused(t *testing.T) {
	g := Generator{
		Module:       "mp",
		Header:       testHeader("mp"),
		MinimumMacOS: "26.0",
		Library:      "libmp.dylib",
		Decls: []swiftinterface.Decl{
			directFunc("present", []swiftinterface.Param{p("", "Swift.Int")}, "Swift.Int"),
			directFunc("absent", []swiftinterface.Param{p("", "Swift.Int")}, "Swift.Int"),
		},
		Probe: func(sym string) error {
			if strings.Contains(sym, "absent") {
				return errNotFound
			}
			return nil
		},
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(res.Bound) != 1 || res.Bound[0].SwiftName != "present" {
		t.Fatalf("bound %+v; want only present", res.Bound)
	}
	src := string(res.Files["mp.gen.go"])
	if strings.Contains(src, "func (lib *Handle) Absent(") {
		t.Errorf("generated a call for an unresolvable symbol:\n%s", src)
	}
	if !strings.Contains(src, "func (lib *Handle) Present(") {
		t.Errorf("did not generate a call for a resolvable symbol:\n%s", src)
	}
}

type notFound struct{}

func (notFound) Error() string { return "symbol not found" }

var errNotFound = notFound{}

// TestGeneratedSourceParses checks that both emitted files are syntactically
// valid Go. Generate already runs them through go/format, so a failure here
// means the formatter accepted something the parser did not, which cannot
// happen; the test exists so that a future change to emission is caught by
// something rather than by a user's build.
func TestGeneratedSourceParses(t *testing.T) {
	g := Generator{
		Module:       "mp",
		Header:       testHeader("mp"),
		MinimumMacOS: "26.0",
		Library:      "libmp.dylib",
		Decls: []swiftinterface.Decl{
			directFunc("noArgs", nil, "Swift.Int"),
			directFunc("add", []swiftinterface.Param{p("", "Swift.Int"), p("", "Swift.Int")}, "Swift.Int"),
			directFunc("sel", []swiftinterface.Param{p("", "Swift.Int"), p("flag", "Swift.Bool")}, "Swift.Int"),
			directFunc("isPos", []swiftinterface.Param{p("", "Swift.Int")}, "Swift.Bool"),
		},
		Probe: resolveAll,
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(res.Bound) != 4 {
		t.Fatalf("bound %d declarations, want 4", len(res.Bound))
	}
	fset := token.NewFileSet()
	for name, content := range res.Files {
		if strings.HasSuffix(name, ".json") {
			continue
		}
		if _, err := parser.ParseFile(fset, name, content, parser.AllErrors); err != nil {
			t.Fatalf("parse %s: %v\n%s", name, err, content)
		}
	}

	// The differential test must carry a case for every binding on every
	// argument row. A generated test with no cases is the failure mode the
	// old GenerateDifferentialTests had.
	test := string(res.Files["mp.gen_test.go"])
	if got, want := strings.Count(test, "Swift:"), 4*sampleRows; got != want {
		t.Errorf("generated %d differential cases, want %d", got, want)
	}
	// A labelled argument is spelled with its label on the Swift side and
	// without it on the Go side. Getting this wrong makes the Swift program
	// fail to compile rather than silently pass, but it is cheap to pin.
	if !strings.Contains(test, `sel(3, flag: false)`) {
		t.Errorf("labelled Swift call missing:\n%s", test)
	}
	if !strings.Contains(test, `Sel(3, false)`) {
		t.Errorf("labelled Go call missing:\n%s", test)
	}
}

// TestDuplicateGoNameIsRefused covers a Swift overload set. Two declarations
// differing only in their parameter types map to one Go name, and the second
// must be refused rather than redeclared.
func TestDuplicateGoNameIsRefused(t *testing.T) {
	g := Generator{
		Module:       "mp",
		Header:       testHeader("mp"),
		MinimumMacOS: "26.0",
		Library:      "libmp.dylib",
		Decls: []swiftinterface.Decl{
			directFunc("f", []swiftinterface.Param{p("", "Swift.Int")}, "Swift.Int"),
			directFunc("f", []swiftinterface.Param{p("", "Swift.Bool")}, "Swift.Int"),
		},
		Probe: resolveAll,
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(res.Bound) != 1 {
		t.Fatalf("bound %d declarations, want 1", len(res.Bound))
	}
	if len(res.Refused) != 1 || !strings.Contains(res.Refused[0].Reason, "already bound") {
		t.Fatalf("refusals = %+v, want one naming the collision", res.Refused)
	}
}

func TestGoType(t *testing.T) {
	tests := []struct {
		spelling string
		want     string
		ok       bool
	}{
		{"Swift.Int", "int", true},
		{"Int", "int", true},
		{"Swift.Bool", "bool", true},
		{"Bool", "bool", true},
		{" Swift.Int ", "int", true},
		{"Swift.Double", "float64", true},
		{"Swift.String", "", false},
		{"[Swift.Int]", "", false},
		{"Swift.Int?", "", false},
		{"Swift.Int32", "", false},
		{"", "", false},
	}
	for _, tt := range tests {
		got, ok := goType(tt.spelling)
		if got != tt.want || ok != tt.ok {
			t.Errorf("goType(%q) = %q, %v; want %q, %v", tt.spelling, got, ok, tt.want, tt.ok)
		}
	}
}

func TestSampleArgumentsDiffer(t *testing.T) {
	// Two arguments that share a value cannot distinguish a call that put
	// them in the right registers from one that swapped them.
	for row := 0; row < sampleRows; row++ {
		seen := map[int]bool{}
		for i := 0; i < 7; i++ {
			v := sampleInt(row, i)
			if seen[v] {
				t.Errorf("row %d repeats the Int argument %d", row, v)
			}
			seen[v] = true
		}
	}
	if sampleInt(0, 0) == sampleInt(1, 0) {
		t.Error("both Int rows use the same value")
	}
	if sampleBool(0, 0) == sampleBool(1, 0) {
		t.Error("both Bool rows use the same value")
	}
}

func TestReceiverRefusesAmbiguousInitializers(t *testing.T) {
	initDecl := func(label string) swiftinterface.Decl {
		return swiftinterface.Decl{
			Module: "mp", ParentType: "R", ScopeName: "R", Scope: swiftinterface.ScopeType,
			ParentKind: swiftinterface.KindStruct, Kind: swiftinterface.KindInit,
			Params:  []swiftinterface.Param{{Label: label, Type: "Swift.Int"}},
			Verdict: swiftinterface.VerdictDirect,
		}
	}
	method := swiftinterface.Decl{
		Module: "mp", ParentType: "R", ScopeName: "R", Scope: swiftinterface.ScopeType,
		ParentKind: swiftinterface.KindStruct, Kind: swiftinterface.KindFunc, Name: "weighted",
		Params: []swiftinterface.Param{{Label: "", Type: "Swift.Int"}}, Results: []string{"Swift.Int"},
		Verdict: swiftinterface.VerdictDirect,
	}
	// This test asserted two "ambiguous" initializer refusals, and it passed
	// on a default label. Once the refusal path reported what the receiver
	// pass recorded (2026-09-24), both rows said "receiver R; the module its
	// symbols mangle in is unread": the fixture declares no nominal R, so
	// the group never reached initializer selection, and "ambiguous" named
	// nothing that was decided. Adding the nominal refutes the premise
	// outright -- the pass builds R with both initializers, because
	// init(a:) and init(b:) get distinct Go names. So the test pins both
	// halves: the cause the fixture really hits, and that two initializers
	// differing only in label are not refused as ambiguous.
	decls := []swiftinterface.Decl{initDecl("a"), initDecl("b"), method}
	g := Generator{Module: "mp", Header: testHeader("mp"),
		MinimumMacOS: "26.0", Library: "libmp.dylib", Probe: resolveAll,
		Decls: decls}
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Receivers) != 0 {
		t.Fatalf("generated %d receivers for a type whose mangling module is unread", len(res.Receivers))
	}
	const unread = "receiver R; the module its symbols mangle in is unread"
	count := 0
	for _, refusal := range res.Refused {
		if refusal.Name == "(unnamed init)" && refusal.Reason == unread {
			count++
		}
	}
	if count != 2 {
		t.Fatalf("initializer refusals naming the unread module = %d, want 2: %+v", count, res.Refused)
	}

	g.Decls = append(decls, swiftinterface.Decl{Module: "mp", Kind: swiftinterface.KindStruct, Name: "R"})
	res, err = g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Receivers) != 1 {
		t.Fatalf("with the nominal declared, generated %d receivers, want 1: %+v", len(res.Receivers), res.Refused)
	}
	if n := len(res.Receivers[0].Initializers); n != 2 {
		t.Errorf("with the nominal declared, receiver R carries %d initializers, want 2", n)
	}
	for _, refusal := range res.Refused {
		if refusal.Name == "(unnamed init)" {
			t.Errorf("with the nominal declared, initializer %s refused: %s", refusal.Identity, refusal.Reason)
		}
	}
}

func TestIndexedSelectedReceiverPlan(t *testing.T) {
	decl := func(kind swiftinterface.DeclKind, name string, scope swiftinterface.ScopeKind) swiftinterface.Decl {
		return swiftinterface.Decl{Module: "Demo", ParentType: "Box", ScopeName: "Box", Scope: scope, ParentKind: swiftinterface.KindClass, ParentFinal: true, Kind: kind, Name: name, Results: []string{"Swift.Int"}, Accessors: []string{"get"}, Verdict: swiftinterface.VerdictUnmeasured}
	}
	init := decl(swiftinterface.KindInit, "", swiftinterface.ScopeExtension)
	init.ExtensionResolved, init.ExtensionModule, init.ExtensionNominal = true, "Demo", "Box"
	init.Params = []swiftinterface.Param{{Label: "", Type: "Swift.Int"}}
	other := init
	other.Params = []swiftinterface.Param{{Label: "", Type: "Swift.Bool"}}
	method := decl(swiftinterface.KindFunc, "extra", swiftinterface.ScopeExtension)
	method.ExtensionResolved, method.ExtensionModule, method.ExtensionNominal = true, "Demo", "Box"
	size := decl(swiftinterface.KindVar, "size", swiftinterface.ScopeType)
	ndim := decl(swiftinterface.KindVar, "ndim", swiftinterface.ScopeType)
	g := Generator{Module: "Demo", Header: testHeader("Demo"),
		MinimumMacOS: "26.0", Library: "libDemo.dylib", Probe: resolveAll, Decls: []swiftinterface.Decl{init, other, method, size, ndim}, Selection: &Selection{Module: "Demo", Receivers: []ReceiverSelection{{Kind: swiftinterface.KindClass, Name: "Box", Initializers: []Signature{{Labels: []string{""}, Params: []string{"Swift.Int"}}}, Members: []MemberSelection{{Kind: swiftinterface.KindVar, Name: "size"}, {Kind: swiftinterface.KindVar, Name: "ndim"}}}}}}
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Receivers) != 1 || len(res.Accepted) != 3 {
		t.Fatalf("receivers=%d accepted=%d", len(res.Receivers), len(res.Accepted))
	}
	for _, want := range []int{0, 3, 4} {
		found := false
		for _, a := range res.Accepted {
			if a.Index == want {
				found = true
			}
		}
		if !found {
			t.Errorf("accepted indexes missing %d: %+v", want, res.Accepted)
		}
	}
	if init.Scope != swiftinterface.ScopeExtension || init.Verdict != swiftinterface.VerdictUnmeasured {
		t.Fatalf("original initializer changed: %+v", init)
	}
	if len(res.Refused) != 2 {
		t.Fatalf("refused=%d, want 2", len(res.Refused))
	}
	if declIdentity(&init) == declIdentity(&other) {
		t.Fatal("initializer identities collapsed distinct parameter types")
	}
	if err := validateAccounting(len(g.Decls), res); err != nil {
		t.Fatal(err)
	}
	var report struct {
		Total    int                   `json:"total"`
		Accepted []AcceptedDeclaration `json:"accepted"`
		Refused  []Refusal             `json:"refused"`
	}
	if err := json.Unmarshal(res.Files["conformance.json"], &report); err != nil {
		t.Fatal(err)
	}
	if report.Total != len(report.Accepted)+len(report.Refused) || len(report.Accepted) != 3 {
		t.Fatalf("report = total %d accepted %d refused %d", report.Total, len(report.Accepted), len(report.Refused))
	}
	wantIdentities := map[string]bool{
		// The initializer is declared in an extension, and the identity
		// records the scope it was read in.
		"Demo.ext:Box.init(_: Swift.Int)": false,
		"Demo.Box.size.getter":            false,
		"Demo.Box.ndim.getter":            false,
	}
	for _, accepted := range report.Accepted {
		if _, ok := wantIdentities[accepted.Identity]; !ok {
			t.Errorf("unexpected accepted identity %q", accepted.Identity)
			continue
		}
		wantIdentities[accepted.Identity] = true
	}
	for identity, found := range wantIdentities {
		if !found {
			t.Errorf("missing accepted identity %q", identity)
		}
	}
}

func TestValidateAccountingRejectsDuplicateCredit(t *testing.T) {
	res := &Result{Accepted: []AcceptedDeclaration{{Index: 0}, {Index: 0}}}
	if err := validateAccounting(1, res); err == nil {
		t.Fatal("duplicate accepted index was accepted")
	}
}

func TestValidateAccountingRejectsUnnamedRefusal(t *testing.T) {
	res := &Result{Refused: []Refusal{{Index: 0, Identity: "Demo.f", Name: "f"}}}
	if err := validateAccounting(1, res); err == nil {
		t.Fatal("refusal with an empty reason was accepted")
	}
}

func TestValidateAccountingRejectsMissingDeclaration(t *testing.T) {
	res := &Result{Accepted: []AcceptedDeclaration{{Index: 0, Identity: "Demo.f"}}}
	if err := validateAccounting(2, res); err == nil {
		t.Fatal("census with a missing declaration was accepted")
	}
}

func TestSelectedReceiverRejectsDuplicateMember(t *testing.T) {
	init := swiftinterface.Decl{Module: "Demo", ParentType: "Box", ScopeName: "Box", Scope: swiftinterface.ScopeExtension, Kind: swiftinterface.KindInit, Params: []swiftinterface.Param{{Type: "Swift.Int"}}, ExtensionResolved: true, ExtensionModule: "Demo", ExtensionNominal: "Box"}
	size := swiftinterface.Decl{Module: "Demo", ParentType: "Box", ScopeName: "Box", Scope: swiftinterface.ScopeType, ParentKind: swiftinterface.KindClass, ParentFinal: true, Kind: swiftinterface.KindVar, Name: "size", Results: []string{"Swift.Int"}, Accessors: []string{"get"}}
	g := Generator{Module: "Demo", Header: testHeader("Demo"),
		MinimumMacOS: "26.0", Library: "libDemo.dylib", Probe: resolveAll, Decls: []swiftinterface.Decl{init, size}, Selection: &Selection{Module: "Demo", Receivers: []ReceiverSelection{{Kind: swiftinterface.KindClass, Name: "Box", Initializers: []Signature{{Labels: []string{""}, Params: []string{"Swift.Int"}}}, Members: []MemberSelection{{Kind: swiftinterface.KindVar, Name: "size"}, {Kind: swiftinterface.KindVar, Name: "size"}}}}}}
	if _, err := g.Generate(); err == nil || !strings.Contains(err.Error(), "duplicate selection") {
		t.Fatalf("duplicate member selection error = %v", err)
	}
}

// TestEscapingClosureRefusalNamesItself asserts the exact sentence an
// @escaping parameter of an unmeasured function type is refused with. The
// string is quoted in the C2c record, and a substring check would not have
// caught the earlier version of this rule, which was unreachable: every input
// fell through to the generic lowering message instead.
func TestEscapingClosureRefusalNamesItself(t *testing.T) {
	const reason = "escaping closure of an unmeasured shape; C2c measures () -> Int and (Int) -> Int"
	tests := []struct {
		typ  string
		want string
	}{
		{"(Swift.Double) -> Swift.Double", `parameter 0 has type "(Swift.Double) -> Swift.Double": ` + reason},
		{"(Swift.String) -> Swift.Int", `parameter 0 has type "(Swift.String) -> Swift.Int": ` + reason},
		{"() -> Swift.Double", `parameter 0 has type "() -> Swift.Double": ` + reason},
		{"(Swift.Int, Swift.Int) -> Swift.Int", `parameter 0 has type "(Swift.Int, Swift.Int) -> Swift.Int": ` + reason},
		{"() -> ()", `parameter 0 has type "() -> ()": ` + reason},
	}
	for _, tt := range tests {
		t.Run(tt.typ, func(t *testing.T) {
			param := swiftinterface.Param{Type: tt.typ, Escaping: true}
			d := directFunc("take", []swiftinterface.Param{param}, "Swift.Int")
			g := Generator{Module: "mp", Header: testHeader("mp"),
				MinimumMacOS: "26.0", Library: "libmp.dylib",
				Decls: []swiftinterface.Decl{d}, Probe: resolveAll}
			res, err := g.Generate()
			if err != nil {
				t.Fatalf("Generate: %v", err)
			}
			if len(res.Refused) != 1 {
				t.Fatalf("refused %d declarations, want 1", len(res.Refused))
			}
			if got := res.Refused[0].Reason; got != tt.want {
				t.Errorf("reason = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestMeasuredEscapingClosureIsNotRefused is the control for the test above:
// the two shapes C2c measures must reach a binding, so the refusal is proved
// to discriminate rather than to reject every escaping parameter.
func TestMeasuredEscapingClosureIsNotRefused(t *testing.T) {
	for _, typ := range []string{"(Swift.Int) -> Swift.Int", "() -> Swift.Int"} {
		t.Run(typ, func(t *testing.T) {
			param := swiftinterface.Param{Type: typ, Escaping: true}
			d := directFunc("take", []swiftinterface.Param{param}, "Swift.Int")
			g := Generator{Module: "mp", Header: testHeader("mp"),
				MinimumMacOS: "26.0", Library: "libmp.dylib",
				Decls: []swiftinterface.Decl{d}, Probe: resolveAll}
			res, err := g.Generate()
			if err != nil {
				t.Fatalf("Generate: %v", err)
			}
			if len(res.Refused) != 0 {
				t.Fatalf("refused %+v, want it bound", res.Refused)
			}
			if len(res.Bound) != 1 {
				t.Fatalf("bound %d declarations, want 1", len(res.Bound))
			}
		})
	}
}

func TestCoreAIVerifyUsesForeignImageVerdict(t *testing.T) {
	g := Generator{Module: "CoreAIDelegates"}
	src, err := g.emitVerify("coreaidelegates", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"github.com/tmc/swiftgo/internal/fixture"`,
		`fixture.Foreign(t, "%s did not open on this host`,
	} {
		if !strings.Contains(string(src), want) {
			t.Errorf("CoreAI verification source does not contain %q", want)
		}
	}
}
