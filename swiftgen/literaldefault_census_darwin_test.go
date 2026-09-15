//go:build darwin && arm64

package swiftgen

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftinterface"
)

// Literal default arguments, and what emitting them would and would not buy.
//
// [defaultArgumentRefusal] builds one sentence per defaulted parameter. The
// sentence has two halves and only the second one varies by
// [defaultKind]: the first half says the default-argument generator is a
// LOCAL symbol that dlsym does not resolve, and it is emitted for every kind
// including [defaultLiteral]. For a literal that half names a mechanism that
// did not decide the case. Nothing has to resolve to pass 60.0; the caller
// writes 60.0. TestLiteralDefaultRefusalIsKindIndependent proves the half is
// kind-independent structurally, without pinning any of its wording -- a
// refusal string this campaign pins is a refusal string a sibling reworders
// empties to zero rows.
//
// What that defect costs is bounded by a second fact: no production code
// reads [swiftinterface.Param.Default]. Its only readers are
// [classifyDefault] and [defaultArgumentRefusal], and every caller of those
// is a test. So the model refuses nothing, and emitting literal defaults
// would not bind one declaration that is not bound today. It is an API SHAPE
// question and nothing else: Swift permits URLRequest(url: u) and the
// generated Go requires all three arguments.
//
// TestLiteralDefaultCensus sizes that shape gap. It is keyed on declaration
// identity and never on a refusal string.

// literalDefaultCensus is the committed size of the literal-default shape gap.
type literalDefaultCensus struct {
	SDK string `json:"sdk"`
	// Interfaces is the SDK swiftinterfaces walked, and Population the
	// distinct declarations in them carrying at least one defaulted
	// parameter. Both are printed so a walk that produced nothing cannot
	// satisfy a pin for free.
	Interfaces int `json:"interfaces"`
	Population int `json:"population"`
	// AllLiteral is the subset whose EVERY defaulted parameter is a
	// literal -- the ones a wrapper could default without resolving any
	// symbol. Mixed carries at least one literal and at least one other
	// kind: a wrapper there still requires the non-literal arguments, so
	// it does not reach the published spelling. NoLiteral carries none.
	AllLiteral int `json:"allLiteral"`
	Mixed      int `json:"mixed"`
	NoLiteral  int `json:"noLiteral"`
	// ParamKinds counts defaulted PARAMETERS, not declarations, by kind.
	// It is the denominator the three declaration buckets are cut from.
	ParamKinds map[string]int `json:"paramKinds"`
	// Foundation is the same three buckets restricted to Foundation, which
	// is the module parity is measured against.
	FoundationAllLiteral int `json:"foundationAllLiteral"`
	FoundationMixed      int `json:"foundationMixed"`
	FoundationNoLiteral  int `json:"foundationNoLiteral"`
	// FoundationVerdicts counts, per verdict, the Foundation declarations
	// with at least one literal default. It is the ceiling on what a
	// wrapper could be attached to: a wrapper is Go code over a binding,
	// so a declaration this tree does not bind gains nothing. The verdicts
	// are read with a zero handle, so they are an upper bound -- no symbol
	// probe has had a say.
	FoundationVerdicts map[string]int `json:"foundationVerdicts"`
	// URLFamily names the Foundation URL-family declarations with at least
	// one literal default, keyed by identity and valued by "<bucket>
	// <verdict>". The URL family is the campaign's parity target, so these
	// rows are pinned by name rather than counted in prose.
	URLFamily map[string]string `json:"urlFamily"`
	// URLFamilyNoLiteral names the URL-family declarations whose every
	// default is a non-literal. They are the part of the family a literal
	// lever cannot touch at all, and they are pinned so the gap between
	// the family and the reachable slice of it is visible.
	URLFamilyNoLiteral []string `json:"urlFamilyNoLiteral"`
}

// literalDefaultKey identifies a declaration without reference to any refusal
// text: module, kind, enclosing type, name and the labelled parameter types.
func literalDefaultKey(d *swiftinterface.Decl) string {
	var ts []string
	for _, p := range d.Params {
		ts = append(ts, p.Label+":"+p.Type)
	}
	return d.Module + "|" + string(d.Kind) + "|" + d.ParentType + "|" + d.Name + "|" + strings.Join(ts, ",")
}

// literalDefaultLabels spells a declaration's argument labels, "_" for an
// unlabelled one, so a pinned row reads as the declaration a Swift caller
// would write.
func literalDefaultLabels(d *swiftinterface.Decl) string {
	var s []string
	for _, p := range d.Params {
		l := p.Label
		if l == "" {
			l = "_"
		}
		s = append(s, l+":")
	}
	return strings.Join(s, "")
}

// literalDefaultURLFamily reports whether a nominal is in the URL family the
// foundationurl parity target names.
func literalDefaultURLFamily(parent string) bool {
	n := parent
	if i := strings.LastIndex(n, "."); i >= 0 {
		n = n[i+1:]
	}
	switch {
	case n == "URL", n == "URLRequest", n == "URLComponents", n == "URLQueryItem", n == "URLResourceValues":
		return true
	case strings.HasPrefix(n, "URLSession"), strings.HasPrefix(n, "URLCredential"),
		strings.HasPrefix(n, "URLCache"), strings.HasPrefix(n, "URLProtection"):
		return true
	}
	return false
}

// literalDefaultAllLiteral reports whether every defaulted parameter is a
// literal, and how many defaults there are at all. The first return is the
// clause the counterfactual deletes.
func literalDefaultAllLiteral(d *swiftinterface.Decl) (all bool, defaults, literals int) {
	for _, p := range d.Params {
		if p.Default == "" {
			continue
		}
		defaults++
		if classifyDefault(p.Default) == defaultLiteral {
			literals++
		}
	}
	return defaults > 0 && literals == defaults, defaults, literals
}

func TestLiteralDefaultCensus(t *testing.T) {
	sdkOut, err := exec.Command("xcrun", "--show-sdk-path").Output()
	if err != nil {
		fixture.SkipOrFail(t, "xcrun --show-sdk-path: %v", err)
		return
	}
	sdk := strings.TrimSpace(string(sdkOut))
	verOut, _ := exec.Command("xcrun", "--show-sdk-version").Output()
	find, err := exec.Command("sh", "-c",
		"find "+sdk+"/System/Library/Frameworks -name arm64e-apple-macos.swiftinterface").Output()
	if err != nil {
		fixture.SkipOrFail(t, "finding swiftinterfaces under %s: %v", sdk, err)
		return
	}
	files := strings.Fields(string(find))
	if len(files) == 0 {
		t.Fatalf("no arm64e swiftinterfaces under %s: the walk measured nothing", sdk)
	}

	got := literalDefaultCensus{
		SDK:                strings.TrimSpace(string(verOut)),
		Interfaces:         len(files),
		ParamKinds:         map[string]int{},
		FoundationVerdicts: map[string]int{},
		URLFamily:          map[string]string{},
	}
	seen := map[string]bool{}
	for _, iface := range files {
		dir := filepath.Dir(iface)
		module := strings.TrimSuffix(filepath.Base(dir), ".swiftmodule")
		parsed, err := swiftinterface.ParseModuleFile(iface, module)
		if err != nil {
			continue
		}
		for i := range parsed.Decls {
			d := &parsed.Decls[i]
			all, defaults, literals := literalDefaultAllLiteral(d)
			if defaults == 0 {
				continue
			}
			key := literalDefaultKey(d)
			if seen[key] {
				continue
			}
			seen[key] = true
			got.Population++
			for _, p := range d.Params {
				if p.Default != "" {
					got.ParamKinds[string(classifyDefault(p.Default))]++
				}
			}
			bucket := "no-literal"
			switch {
			case all:
				bucket = "all-literal"
				got.AllLiteral++
			case literals > 0:
				bucket = "mixed"
				got.Mixed++
			default:
				got.NoLiteral++
			}
			if d.Module != "Foundation" {
				continue
			}
			switch bucket {
			case "all-literal":
				got.FoundationAllLiteral++
			case "mixed":
				got.FoundationMixed++
			default:
				got.FoundationNoLiteral++
			}
			row := strings.TrimPrefix(d.ParentType, "Foundation.") + "." + d.Name +
				"(" + literalDefaultLabels(d) + ")"
			if literals == 0 {
				if literalDefaultURLFamily(d.ParentType) {
					got.URLFamilyNoLiteral = append(got.URLFamilyNoLiteral, row)
				}
				continue
			}
			swiftinterface.Classify(d, 0)
			got.FoundationVerdicts[string(d.Verdict)]++
			if literalDefaultURLFamily(d.ParentType) {
				got.URLFamily[row] = bucket + " " + string(d.Verdict)
			}
		}
	}
	sort.Strings(got.URLFamilyNoLiteral)

	t.Logf("interfaces=%d population=%d all-literal=%d mixed=%d no-literal=%d",
		got.Interfaces, got.Population, got.AllLiteral, got.Mixed, got.NoLiteral)
	t.Logf("Foundation all-literal=%d mixed=%d no-literal=%d; URL family with a literal=%d, without=%d",
		got.FoundationAllLiteral, got.FoundationMixed, got.FoundationNoLiteral,
		len(got.URLFamily), len(got.URLFamilyNoLiteral))

	// Vacuity guards. Each names a way the walk could produce a green run
	// while having measured nothing.
	if got.Population == 0 {
		t.Fatal("no declaration carries a defaulted parameter: the parser is not reading defaults")
	}
	if got.AllLiteral == 0 || got.Mixed == 0 || got.NoLiteral == 0 {
		t.Fatalf("a bucket is empty (all=%d mixed=%d no=%d): the classifier is not separating kinds",
			got.AllLiteral, got.Mixed, got.NoLiteral)
	}
	if got.FoundationAllLiteral == 0 {
		t.Fatal("Foundation contributes no all-literal declaration: the module filter matched nothing")
	}
	if len(got.URLFamily) == 0 {
		t.Fatal("the URL family contributes no row: the family predicate matched nothing")
	}
	if got.AllLiteral+got.Mixed+got.NoLiteral != got.Population {
		t.Fatalf("buckets %d+%d+%d do not sum to the population %d",
			got.AllLiteral, got.Mixed, got.NoLiteral, got.Population)
	}

	path := filepath.Join("testdata", "literal-default-census.json")
	gotJSON, err := json.MarshalIndent(got, "", "\t")
	if err != nil {
		t.Fatalf("encoding census: %v", err)
	}
	gotJSON = append(gotJSON, '\n')
	if os.Getenv("SWIFTGO_UPDATE_LITERAL_DEFAULT_CENSUS") != "" {
		if err := os.WriteFile(path, gotJSON, 0o644); err != nil {
			t.Fatalf("writing %s: %v", path, err)
		}
		t.Logf("wrote %s", path)
	}
	want, err := os.ReadFile(path)
	if err != nil {
		fixture.SkipOrFail(t, "reading %s: %v", path, err)
		return
	}
	var pinned literalDefaultCensus
	if err := json.Unmarshal(want, &pinned); err != nil {
		t.Fatalf("parsing %s: %v", path, err)
	}
	if pinned.SDK != got.SDK {
		fixture.Foreign(t, "census recorded on SDK %s, this host is SDK %s", pinned.SDK, got.SDK)
		return
	}
	wantJSON, _ := json.MarshalIndent(pinned, "", "\t")
	wantJSON = append(wantJSON, '\n')
	if string(gotJSON) != string(wantJSON) {
		t.Errorf("literal-default census moved.\n got: %s\nwant: %s", gotJSON, wantJSON)
	}
}

// TestLiteralDefaultRefusalIsKindIndependent proves that the half of
// [defaultArgumentRefusal]'s sentence naming the local generator symbol is
// emitted for a literal default exactly as it is for kinds where a symbol
// genuinely has to resolve.
//
// It pins no wording. The sentence is split at its last "; ", the head is
// normalized by substituting back the two inputs that legitimately vary -- the
// expression text and the kind name -- and the four heads must then be equal.
// A reworded refusal moves all four together and the test stays green; a
// refusal that stopped naming the symbol for literals alone reddens it.
func TestLiteralDefaultRefusalIsKindIndependent(t *testing.T) {
	cases := []struct {
		expr string
		kind defaultKind
	}{
		{"60.0", defaultLiteral},
		{".useProtocolCachePolicy", defaultStaticMember},
		{"Foo()", defaultCall},
		{"a + b", defaultUnknown},
	}
	heads := map[defaultKind]string{}
	tails := map[defaultKind]string{}
	for _, c := range cases {
		if got := classifyDefault(c.expr); got != c.kind {
			t.Fatalf("classifyDefault(%q) = %q, want %q", c.expr, got, c.kind)
		}
		why := defaultArgumentRefusal("_$sTEST", []swiftinterface.Param{
			{Label: "p", Type: "Swift.Int", Default: c.expr},
		})
		if why == "" {
			t.Fatalf("defaultArgumentRefusal for %q returned nothing", c.expr)
		}
		i := strings.LastIndex(why, "; ")
		if i < 0 {
			t.Fatalf("refusal for %q has no final clause separator: %s", c.expr, why)
		}
		head, tail := why[:i], why[i+2:]
		// Substitute back the inputs that legitimately differ per case.
		head = strings.ReplaceAll(head, c.expr, "<EXPR>")
		head = strings.ReplaceAll(head, ", a "+string(c.kind)+" expression", ", a <KIND> expression")
		heads[c.kind] = head
		tails[c.kind] = tail
		t.Logf("%-14s head=%q tail=%q", c.kind, head, tail)
	}
	if len(heads) != len(cases) {
		t.Fatalf("measured %d kinds, want %d", len(heads), len(cases))
	}
	// The head is what names the local generator symbol. It must be the
	// same for a literal as for a kind that genuinely needs a symbol.
	for _, k := range []defaultKind{defaultStaticMember, defaultCall, defaultUnknown} {
		if heads[defaultLiteral] != heads[k] {
			t.Errorf("head differs between %s and %s:\n literal: %s\n %s: %s",
				defaultLiteral, k, heads[defaultLiteral], k, heads[k])
		}
	}
	// Vacuity guard: if every tail were equal too, the split would be
	// meaningless and the head equality would say nothing.
	if tails[defaultLiteral] == tails[defaultUnknown] {
		t.Fatal("the varying clause does not vary: the split at the last separator is not finding it")
	}
	// A literal shares its trailing clause with a call, which is the other
	// half of the defect: the clause that DOES vary still describes a
	// forward to an exported symbol, and a literal forwards to nothing.
	if tails[defaultLiteral] != tails[defaultCall] {
		t.Errorf("literal and call no longer share the default clause:\n literal: %s\n call: %s",
			tails[defaultLiteral], tails[defaultCall])
	}
}

// TestLiteralDefaultHasNoProductionReader records the fact that bounds every
// number above: [swiftinterface.Param.Default] is read by nothing this
// package emits from. If that changes, the "shape only, binds nothing new"
// claim has to be remeasured rather than repeated.
// literalDefaultReader matches a read of a default expression: the field
// selector .Default not continued by another identifier character -- so
// .DefaultGlassEffectShape is not one -- or a call of the classifier.
var literalDefaultReader = regexp.MustCompile(`\.Default[^A-Za-z0-9_]|classifyDefault`)

func TestLiteralDefaultHasNoProductionReader(t *testing.T) {
	out, err := exec.Command("go", "list", "-f",
		"{{.Dir}}\t{{range .GoFiles}}{{.}} {{end}}", "github.com/tmc/swiftgo/...").Output()
	if err != nil {
		fixture.SkipOrFail(t, "go list: %v", err)
		return
	}
	var readers []string
	files := 0
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		dir, names, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		for _, name := range strings.Fields(names) {
			files++
			b, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				continue
			}
			if !literalDefaultReader.Match(b) {
				continue
			}
			readers = append(readers, filepath.Join(filepath.Base(dir), name))
		}
	}
	if files == 0 {
		t.Fatal("go list reported no non-test Go files: the walk measured nothing")
	}
	sort.Strings(readers)
	t.Logf("non-test files scanned=%d, files mentioning a default expression=%v", files, readers)
	want := map[string]bool{
		"swiftgen/defaultargument.go":      true,
		"swiftinterface/swiftinterface.go": true,
	}
	for _, r := range readers {
		if !want[r] {
			t.Errorf("%s reads a default expression outside the model and the parser; "+
				"the shape-only claim must be remeasured", r)
		}
	}
}
