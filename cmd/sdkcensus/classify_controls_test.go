package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

type refusalControl struct {
	ID        string `json:"id"`
	Original  int    `json:"original_rule_id"`
	Mechanism string `json:"mechanism"`
	Positive  string `json:"positive"`
	Negative  string `json:"negative"`
}

func controlFixture(t *testing.T, name, hash string, value any) {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != hash {
		t.Fatalf("%s: control hash mismatch", name)
	}
	if err := json.Unmarshal(data, value); err != nil {
		t.Fatal(err)
	}
}

// manglerRetirementRecord holds the measurement that retired lineages 18 and
// 19, including the decomposition of the band those lineages used to name.
// Two gates read it -- this file for the retired lineages and
// TestExtensionInitializerSplitIsRecorded for the decomposition -- so the
// name and hash are written once. A drifted census is repinned by editing
// the record, which moves the hash, which is the point.
const (
	manglerRetirementRecord = "classifier-retirement1819-v2.json"
	manglerRetirementSHA256 = "8d27e863e899034faa4a387e56fee63454727ef0d99b0aa2a6f759c59fea6bf5"
)

func refusalControls(t *testing.T) []refusalControl {
	t.Helper()
	var manifest struct {
		Controls []refusalControl `json:"controls"`
	}
	controlFixture(t, "classifier-controls-v1.json", "aa020ee58b276b252c1667a5c2a91b2a3ffb0331e8dada22bdd61b49772bea0a", &manifest)
	if len(manifest.Controls) != 89 {
		t.Fatalf("controls=%d, want89", len(manifest.Controls))
	}
	ids := map[string]bool{}
	lineages := map[int]bool{}
	for _, c := range manifest.Controls {
		if ids[c.ID] {
			t.Fatalf("duplicate control %s", c.ID)
		}
		ids[c.ID] = true
		lineages[c.Original] = true
	}
	if len(lineages) != 88 || lineages[9] {
		t.Fatalf("lineage coverage=%d, foreign=%v", len(lineages), lineages[9])
	}
	var replacement struct {
		Positive string `json:"replacement_positive"`
		Negative string `json:"negative"`
	}
	controlFixture(t, "classifier-control46-v2.json", "4ccd297569a33d54b80ef751dba9f172695b4c0dd91ba6fe6dcc6f2b31c4f32f", &replacement)
	for i := range manifest.Controls {
		if manifest.Controls[i].ID == "46" {
			if manifest.Controls[i].Negative != replacement.Negative {
				t.Fatal("replacement changed negative")
			}
			manifest.Controls[i].Positive = replacement.Positive
		}
	}
	// Rule70's clause moved because a payload that was unmeasured got
	// measured: optionalShape now names UInt64 beside Int and Int64, so the
	// v1 positive instantiates a grammar the emitter no longer prints. The
	// frozen bytes stay frozen and the new wording arrives the same way
	// control 46's did, with the negative required to be unchanged -- a
	// replacement that moved both halves could hide a weakened rule.
	var tagPlacement struct {
		Positive string `json:"replacement_positive"`
		Negative string `json:"negative"`
	}
	controlFixture(t, "classifier-control70-v2.json", "7a436a6ab73b350cf8f040f93732721eab66087e8c8dd838a41ca6df316ff914", &tagPlacement)
	for i := range manifest.Controls {
		if manifest.Controls[i].ID == "70" {
			if manifest.Controls[i].Negative != tagPlacement.Negative {
				t.Fatal("replacement changed negative")
			}
			manifest.Controls[i].Positive = tagPlacement.Positive
		}
	}

	// Rule22's clause moved because the clause was false: it asserted that
	// no accessor symbol is mangled or called for a non-static var, and the
	// getters of the declarations carrying it mangle and resolve. The frozen
	// bytes stay frozen and the new wording arrives the way control 46's and
	// control 70's did, with the negative required to be unchanged.
	var propertyDefault struct {
		Positive string `json:"replacement_positive"`
		Negative string `json:"negative"`
	}
	controlFixture(t, "classifier-control22-v2.json", "3ade7bd230007314160f89a9cc13ff03f69a3cc3352684859a08b543bde1c3b9", &propertyDefault)
	for i := range manifest.Controls {
		if manifest.Controls[i].ID == "22" {
			if manifest.Controls[i].Negative != propertyDefault.Negative {
				t.Fatal("replacement changed negative")
			}
			manifest.Controls[i].Positive = propertyDefault.Positive
		}
	}

	var retirement struct {
		Original int `json:"original_rule"`
	}
	controlFixture(t, "classifier-retirement64-v2.json", "4ed7c5ad1becc6526c9afe998a7af04a3dedd322fd7bf1579475cbcb067b87e7", &retirement)
	if retirement.Original != 64 {
		t.Fatal("retired lineage mismatch")
	}

	// Lineages 18 and 19 retired together: both named a mangler limitation
	// that the census falsifies, because seven same-module extension
	// initializers are accepted. The frozen manifest keeps their bytes, the
	// way lineage 64's were kept, and the record beside it carries the
	// measurement the deletion rests on.
	var manglerRetirement struct {
		Originals []int `json:"original_rules"`
	}
	controlFixture(t, manglerRetirementRecord, manglerRetirementSHA256, &manglerRetirement)
	if len(manglerRetirement.Originals) != 2 || manglerRetirement.Originals[0] != 18 || manglerRetirement.Originals[1] != 19 {
		t.Fatal("retired mangler lineages mismatch")
	}
	return manifest.Controls
}

// retiredLineages are the v1 predicates that have been deleted from rules.
// The manifest keeps their bytes, so a control naming one must resolve to no
// rule at all rather than to whichever predicate slid into its index.
var retiredLineages = []int{18, 19, 64}

func refusalControlRule(c refusalControl) int {
	shift := 0
	for _, r := range retiredLineages {
		if c.Original == r {
			return -1
		}
		if c.Original > r {
			shift++
		}
	}
	if c.ID == "4b" {
		return 4 - shift
	}
	if c.Original > 4 {
		return c.Original - shift
	}
	return c.Original - 1 - shift
}

func TestRefusalRuleControls(t *testing.T) {
	if rulePatternError != nil {
		t.Fatal(rulePatternError)
	}
	// 87 predicates carry the v1 lineage; the two the census-hygiene
	// relabel needed, the failable-initializer clause and the extension
	// initializer clause are held by TestRefusalSupplementalControls, the
	// way the deinitializer anchors are, so the v1 manifest and its hash
	// stay as they were frozen. Every rule added since the freeze is
	// appended after the lineage, because a control names its rule by index
	// and an insertion would renumber the rules below it.
	if len(rules) != 116 {
		t.Fatalf("rules=%d, want116 including opaque foreign rule and the twenty-nine live post-freeze rules controlled in TestRefusalSupplementalControls", len(rules))
	}
	reached := map[int]bool{}
	positives, negatives, retired := 0, 0, 0
	for _, c := range refusalControls(t) {
		t.Run(c.ID, func(t *testing.T) {
			index := refusalControlRule(c)
			if index < 0 {
				retired++
				if got, ok := Classify(c.Positive); ok {
					t.Errorf("retired positive accepted as %s", got.Name)
				}
			} else {
				positives++
				reached[index] = true
				if rules[index].Mechanism != c.Mechanism {
					t.Fatalf("control maps to rule%d mechanism%s", index+1, rules[index].Mechanism)
				}
				if !rules[index].matches(c.Positive) {
					t.Errorf("intended rule%d did not match positive", index+1)
				}
				if got, ok := Classify(c.Positive); !ok || got.Name != c.Mechanism {
					t.Errorf("positive classified as %s,%v; want%s,true", got.Name, ok, c.Mechanism)
				}
				if rules[index].matches(c.Negative) {
					t.Errorf("intended rule%d accepted negative", index+1)
				}
			}
			negatives++
			if got, ok := Classify(c.Negative); ok {
				t.Errorf("negative accepted as %s: %q", got.Name, c.Negative)
			}
		})
	}
	if positives != 86 || negatives != 89 || retired != 3 || len(reached) != 86 {
		t.Fatalf("coverage: positives%d negatives%d retired%d predicates%d", positives, negatives, retired, len(reached))
	}
	t.Logf("86 active predicates,86 positive controls,89 negatives,3 retired positives,88 original lineages")
}

func TestRefusalSupplementalControls(t *testing.T) {
	var deinit []struct{ ID, Positive, Negative string }
	controlFixture(t, "classifier-deinit-anchors-v1.json", "8fe66b89dbf24a18df563d887a694b904cd3d78fbd7cf16c95adabf05f52ce2f", &deinit)
	if len(deinit) != 2 {
		t.Fatal("deinitializer supplement count")
	}
	for _, c := range deinit {
		if got, ok := Classify(c.Positive); !ok || got.Name != "deinitializer" {
			t.Errorf("deinit positive%s failed", c.ID)
		}
		if got, ok := Classify(c.Negative); ok {
			t.Errorf("deinit negative%s accepted as%s", c.ID, got.Name)
		}
	}
	var wrappers struct {
		Negatives []string `json:"negative_controls"`
	}
	controlFixture(t, "classifier-wrappers-v1.json", "b270078c876d8789131a3620072b927378b7f2c6a349664ac6abb2bb0acdcff7", &wrappers)
	if len(wrappers.Negatives) != 6 {
		t.Fatal("wrapper supplement count")
	}
	for _, reason := range wrappers.Negatives {
		if got, ok := Classify(reason); ok {
			t.Errorf("wrapper negative accepted as%s: %q", got.Name, reason)
		}
	}
	if got, ok := Classify("initializer constructor name collision: NewWidget"); ok {
		t.Errorf("invalid original46 positive accepted as%s", got.Name)
	}

	// The census-hygiene relabel emitted two refusal clauses no rule in the
	// v1 lineage was written for: a Never-typed getter, and an owned-value
	// property whose parent declares initializers the receiver path refused.
	// Each got its own whole-clause rule rather than a widened alternation,
	// so each needs its own control.
	var hygiene []struct {
		ID                string `json:"id"`
		Positive          string `json:"positive"`
		Negative          string `json:"negative"`
		ExpectedMechanism string `json:"expected_mechanism"`
	}
	controlFixture(t, "classifier-census-hygiene-v1.json", "a18409046b720b8e652230267c19b5f74ab2819bb362448f31b787b37d661237", &hygiene)
	if len(hygiene) != 2 {
		t.Fatal("census-hygiene supplement count")
	}
	// One of the two is retired. 2e7bb1f8 deleted the branch that emitted
	// the owned-value initializer sentence, so rule 89 matched text nothing
	// produces. The frozen control bytes stay as they were -- the way
	// lineages 18, 19 and 64 kept theirs -- and the positive is required to
	// classify as nothing instead. The record beside it carries the
	// measurement the deletion rests on.
	var retirement89 struct {
		Original int `json:"original_rule"`
	}
	controlFixture(t, "classifier-retirement89-v1.json", "9e61118c92ebd874fa31d9c704e7bcf79dc83d03f031889bbdfc2d0b45e718fc", &retirement89)
	if retirement89.Original != 89 {
		t.Fatalf("retired lineage mismatch: %d", retirement89.Original)
	}
	const retiredHygieneControl = "owned-value-parent-initializers"
	retiredSeen := false
	for _, c := range hygiene {
		if c.ID == retiredHygieneControl {
			retiredSeen = true
			if got, ok := Classify(c.Positive); ok {
				t.Errorf("retired census-hygiene positive %s accepted as %s; rule 89's subject was deleted from swiftgen", c.ID, got.Name)
			}
		} else if got, ok := Classify(c.Positive); !ok || got.Name != c.ExpectedMechanism {
			t.Errorf("census-hygiene positive %s classified as %s,%v; want %s,true", c.ID, got.Name, ok, c.ExpectedMechanism)
		}
		if got, ok := Classify(c.Negative); ok {
			t.Errorf("census-hygiene negative %s accepted as %s", c.ID, got.Name)
		}
	}
	if !retiredSeen {
		t.Fatalf("control %s is gone from the frozen census-hygiene fixture; a retirement keeps its bytes", retiredHygieneControl)
	}

	// A failable initializer is refused by one fixed clause with no
	// formatted part, so its grammar has a single spelling to accept. The
	// rule is keyed on that whole clause rather than on the
	// "failable-initializer:" prefix, and this control is what holds it
	// there.
	var failable []struct {
		ID                string `json:"id"`
		Positive          string `json:"positive"`
		Negative          string `json:"negative"`
		ExpectedMechanism string `json:"expected_mechanism"`
	}
	controlFixture(t, "classifier-failable-initializer-v1.json", "4d24ba0789d7293dc4da0cd6a633f635241eb5d3cb84fe44b6d0ebc98870eb3d", &failable)
	if len(failable) != 1 {
		t.Fatal("failable-initializer supplement count")
	}
	for _, c := range failable {
		if got, ok := Classify(c.Positive); !ok || got.Name != c.ExpectedMechanism {
			t.Errorf("failable-initializer positive %s classified as %s,%v; want %s,true", c.ID, got.Name, ok, c.ExpectedMechanism)
		}
		if got, ok := Classify(c.Negative); ok {
			t.Errorf("failable-initializer negative %s accepted as %s", c.ID, got.Name)
		}
	}

	// The clause an extension initializer is refused with when its
	// parameters have a measured Go lowering but are outside the narrower
	// set a receiver constructor spends in registers. It replaced half of
	// the retired mangler lineage and needs its own control, because it is
	// the only rule of that grammar.
	// The three property clauses [swiftgen.Generator.derivedPropertyRefusal]
	// made reachable. They were emitted before it and reported as
	// [swiftinterface.Classify]'s default, so the census never saw them and
	// the rule table was written without them. Each is its own whole-clause
	// rule and so needs its own control.
	var labels struct {
		Controls []struct {
			ID                string `json:"id"`
			Positive          string `json:"positive"`
			Negative          string `json:"negative"`
			ExpectedMechanism string `json:"expected_mechanism"`
		} `json:"controls"`
	}
	controlFixture(t, "classifier-refusal-labels-v1.json", "60417b3ab73dad593e63fc2065bc94b360f18cd6b752936bc6a32e54269f8af7", &labels)
	if len(labels.Controls) != 3 {
		t.Fatal("refusal-label supplement count")
	}
	for _, c := range labels.Controls {
		if got, ok := Classify(c.Positive); !ok || got.Name != c.ExpectedMechanism {
			t.Errorf("refusal-label positive %s classified as %s,%v; want %s,true", c.ID, got.Name, ok, c.ExpectedMechanism)
		}
		if got, ok := Classify(c.Negative); ok {
			t.Errorf("refusal-label negative %s accepted as %s", c.ID, got.Name)
		}
	}

	var propertyRefusal struct {
		Controls []struct {
			ID                string `json:"id"`
			Positive          string `json:"positive"`
			Negative          string `json:"negative"`
			ExpectedMechanism string `json:"expected_mechanism"`
		} `json:"controls"`
	}
	controlFixture(t, "classifier-property-refusal-v1.json", "2bfcc96c17590db3188f14d67e9db3e32302545eba5fee533c578d2ae1a4c61d", &propertyRefusal)
	if len(propertyRefusal.Controls) != 15 {
		t.Fatal("property-refusal supplement count")
	}
	for _, c := range propertyRefusal.Controls {
		if got, ok := Classify(c.Positive); !ok || got.Name != c.ExpectedMechanism {
			t.Errorf("property-refusal positive %s classified as %s,%v; want %s,true", c.ID, got.Name, ok, c.ExpectedMechanism)
		}
		if got, ok := Classify(c.Negative); ok {
			t.Errorf("FALSE_ACCEPTANCE property-refusal negative %s accepted as %s", c.ID, got.Name)
		}
	}

	var extInit []struct {
		ID                string `json:"id"`
		Positive          string `json:"positive"`
		Negative          string `json:"negative"`
		ExpectedMechanism string `json:"expected_mechanism"`
	}
	controlFixture(t, "classifier-extension-initializer-v1.json", "6afa26ad15cfed159a5e0e2b39220fbf2623a57f3ce9d2ad43072121ef7e8914", &extInit)
	if len(extInit) != 1 {
		t.Fatal("extension-initializer supplement count")
	}
	for _, c := range extInit {
		if got, ok := Classify(c.Positive); !ok || got.Name != c.ExpectedMechanism {
			t.Errorf("extension-initializer positive %s classified as %s,%v; want %s,true", c.ID, got.Name, ok, c.ExpectedMechanism)
		}
		if got, ok := Classify(c.Negative); ok {
			t.Errorf("extension-initializer negative %s accepted as %s", c.ID, got.Name)
		}
	}

	// The two clauses a URL.FormatStyle format(_:) is refused with when the
	// differential has no URL to format. The negative differs from the
	// first positive only in the receiver, so a rule widened to any
	// FormatStyle would accept it.
	for _, reason := range []string{
		"format(_:) of URL.FormatStyle is verified on URLs built by Foundation.URL.init?(string: Swift.String), which is not admitted",
		"format(_:) of URL.FormatStyle is verified on the verify-sample string rows of Foundation.URL.init?(string: Swift.String), and there are none",
	} {
		if got, ok := Classify(reason); !ok || got.Name != "oracle-witness" {
			t.Errorf("format-style positive %q classified as %s,%v; want oracle-witness,true", reason, got.Name, ok)
		}
	}
	if got, ok := Classify("format(_:) of Date.FormatStyle is verified on URLs built by Foundation.URL.init?(string: Swift.String), which is not admitted"); ok {
		t.Errorf("format-style negative accepted as %s", got.Name)
	}

	// The clause a URL.FormatStyle component builder is refused with when
	// format(_:) is. The negatives differ from the positive only in the
	// member and the receiver, so a rule widened to any member or any
	// FormatStyle would accept one of them.
	builder := "host(_:) of URL.FormatStyle is verified through format(_:), which is not bound"
	if got, ok := Classify(builder); !ok || got.Name != "oracle-witness" {
		t.Errorf("format-style builder positive %q classified as %s,%v; want oracle-witness,true", builder, got.Name, ok)
	}
	for _, reason := range []string{
		"format(_:) of URL.FormatStyle is verified through format(_:), which is not bound",
		"host(_:) of Date.FormatStyle is verified through format(_:), which is not bound",
	} {
		if got, ok := Classify(reason); ok {
			t.Errorf("format-style builder negative %q accepted as %s", reason, got.Name)
		}
	}

	// The clauses the receiver pass records when it declines a member,
	// which the refusal path now reports in place of its defaults. Every
	// positive is a reason the live census printed on 2026-09-24. Each
	// negative keeps the rule's keyword and breaks the grammar -- an
	// unmeasured family, a measured scalar, a second sentence, a different
	// subject -- so a rule widened to its keyword accepts it.
	for _, c := range []struct{ positive, negative, mechanism string }{
		{
			`parameter 0 has type "Foundation.Data": parameter type nominal Foundation.Data`,
			`parameter 0 has type "Foundation.Data": parameter type borrowed nominal Foundation.Data`,
			"type-lowering",
		},
		{
			`parameter 0 has type "any Swift.Decoder": parameter type existential`,
			`parameter type existential`,
			"type-lowering",
		},
		{
			`parameter 1 has type "Swift.Bool?": parameter type Optional of Swift.Bool`,
			`parameter 1 has type "Swift.Bool?": parameter type Optional of Swift.Bool; a future clause`,
			"type-lowering",
		},
		{
			`parameter 0 has type "Swift.UInt32": narrow scalar parameter uint32`,
			`parameter 0 has type "Swift.Int": narrow scalar parameter int64`,
			"type-lowering",
		},
		{
			`result type "CoreML.MLTensor" has no receiver-method Go lowering`,
			`result type "CoreML.MLTensor" has no receiver-property Go lowering`,
			"type-lowering",
		},
		{
			"method answers more than one result",
			"method answers more than one result; a tuple is measured",
			"type-lowering",
		},
		{
			`value chain: parameter 0 has type "CoreFoundation.CGFloat": no value-chain lowering`,
			`value chain: parameter 0 has type "CoreFoundation.CGFloat": inout`,
			"type-lowering",
		},
		{
			"receiver Calendar has no initializer whose parameters and symbol the wrapper can call",
			"receiver Calendar has no initializer the caller can construct",
			"receiver-shape",
		},
		{
			"receiver __Downsampling.Factor binds no member, so no wrapper is built",
			"receiver binds no member, so no wrapper is built",
			"receiver-shape",
		},
		{
			"mutating method that answers a value; only a Void mutation is measured",
			"mutating method that answers a value; only a Void mutation is measured on a class",
			"receiver-shape",
		},
		{
			"value chain: extension member; only a member of the type's own body, or the query-item append, is measured",
			"value chain: static method",
			"receiver-shape",
		},
		{
			"receiver ConcentricRectangle; its metadata accessor is not mangled or does not resolve",
			"receiver ConcentricRectangle; its witness table is not mangled or does not resolve",
			"symbol-resolution",
		},
		{
			"initializer symbol does not resolve in the image",
			"method symbol does not resolve in the image",
			"symbol-resolution",
		},
		{
			"Void method that throws, suspends or mutates; the readback is measured for the plain convention only",
			"Void method; the readback is measured for the plain convention only",
			"oracle-witness",
		},
	} {
		if got, ok := Classify(c.positive); !ok || got.Name != c.mechanism {
			t.Errorf("declined-cause positive %q classified as %s,%v; want %s,true", c.positive, got.Name, ok, c.mechanism)
		}
		if got, ok := Classify(c.negative); ok {
			t.Errorf("declined-cause negative %q accepted as %s", c.negative, got.Name)
		}
	}
}

func TestRefusalRulePatterns(t *testing.T) {
	if rulePatternError != nil {
		t.Fatal(rulePatternError)
	}
	for i, r := range rules {
		if r.Mechanism == "foreign-module-extension" {
			continue
		}
		if !strings.HasPrefix(r.Pattern, "^") || !strings.HasSuffix(r.Pattern, "$") || r.pattern == nil {
			t.Errorf("rule%d lacks compiled whole-reason grammar", i+1)
		}
	}
}

func TestRefusalContextTypes(t *testing.T) {
	cases := []struct {
		text string
		want bool
	}{
		{"Swift.Int", true}, {"[Swift.String : [Control.Widget]]", true}, {"(name: Swift.Int, any Control.P)", true}, {"@Sendable (Swift.Int) async throws -> Swift.Void", true}, {"Swift.Array<(Swift.Int) -> Swift.Int>", true}, {"(any Control.P & Control.Q)?", true},
		{"Swift.Int: future ownership rule is unread", false}, {"Swift.Int future ownership rule", false}, {"[Swift.String: Control.Widget", false}, {"", false}, {"Swift.Int async", false}, {"@convention(c) (Swift.Int) -> Swift.Int", true},
	}
	for _, c := range cases {
		if got := validReasonType(c.text); got != c.want {
			t.Errorf("validReasonType(%q)=%v, want%v", c.text, got, c.want)
		}
	}
}

// This test reads only the retained corpus. It never walks the SDK.
func TestRefusalRetainedCorpus(t *testing.T) {
	path := os.Getenv("SWIFTGO_RULE_CORPUS")
	if path == "" {
		t.Skip("set SWIFTGO_RULE_CORPUS to the retained accd4ef detail JSONL")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	rows, refused, foreign, kept, unknown := 0, 0, 0, 0, 0
	reasons := map[string]bool{}
	keptReasons := map[string]bool{}
	hits := make([]int, len(rules))
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		var row struct {
			Reason string `json:"reason"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &row); err != nil {
			t.Fatal(err)
		}
		rows++
		if row.Reason == "" {
			continue
		}
		refused++
		reasons[row.Reason] = true
		if strings.Contains(row.Reason, "extension target is foreign module") {
			foreign++
			continue
		}
		kept++
		keptReasons[row.Reason] = true
		for i, r := range rules {
			if r.matches(row.Reason) {
				hits[i]++
			}
		}
		if _, ok := Classify(row.Reason); !ok {
			unknown++
			t.Errorf("unclassified: %s", row.Reason)
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	t.Logf("raw%d refused%d reasons%d foreign%d retained%d reasons%d unknown%d per-rule%v", rows, refused, len(reasons), foreign, kept, len(keptReasons), unknown, hits)
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != "70e6cc4112e4553afe81735b22b9674b49f6d0fa0a903b0eb57e78242dcbc15c" {
		t.Fatal("retained corpus hash mismatch")
	}
	if rows != 50694 || refused != 47824 || len(reasons) != 3626 || foreign != 1696 || kept != 46128 || len(keptReasons) != 3439 || unknown != 0 {
		t.Fatal("retained corpus guard failed")
	}
}

func TestRefusalObsoletedPopulation(t *testing.T) {
	var c struct{ Positive, Negative string }
	controlFixture(t, "classifier-obsoleted-v1.json", "4be89c3eb2581eefeb86a67955f4ac959c6cf069fb5e00119bf98dd29c11ffec", &c)
	if got, ok := Classify(c.Positive); !ok || got.Name != "obsoleted" {
		t.Errorf("retained obsoleted positive failed")
	}
	if got, ok := Classify(c.Negative); ok {
		t.Errorf("FALSE_ACCEPTANCE unmeasured obsoleted population as %s", got.Name)
	}
}
