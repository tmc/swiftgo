package instrumentcensus

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// repoRoot is where the census runs. The package lives two levels down.
const repoRoot = "../.."

// caller names, for each instrument, one tracked file that reaches for it.
//
// The value is evidence, not decoration: TestNamedCallersStillCite opens each
// file and requires it to still name the instrument. A caller that is deleted,
// or that stops mentioning what it used to run, fails the test instead of
// leaving a row that reads true and is not.
//
// One file is enough. The question this gate asks is whether anything at all
// reaches for the instrument, not how many things do, and a count would be a
// number to maintain for no gain.
var caller = map[string]string{
	"archive/2026-08-25/speclint-superseded-a83e3f2": "docs/specs/speclint-landing-2026-08-25.md",
	"cmd/gateledger":                          "docs/README.md",
	"cmd/runtimematrixobserve":                "internal/gateledger/gateledger.go",
	"cmd/runtimematrixrun":                    "cmd/runtimematrixobserve/main.go",
	"cmd/sdkcensus":                           "docs/specs/classifier-rule-audit-20260907.md",
	"cmd/speclint":                            "archive/2026-08-25/speclint-superseded-a83e3f2/main.go",
	"cmd/swiftcensus":                         "docs/README.md",
	"cmd/swiftgo":                             "cmd/speclint/ephemeral_test.go",
	"docs/specs/evidence-2026-08-25/testdata": "cmd/speclint/main.go",
	"docs/specs/residual-initializer-execution-2026-09-07.py":         "docs/specs/residual-initializer-execution-2026-09-07.md",
	"example/bindingbridge":                                           "internal/tagcensus/tagcensus_test.go",
	"example/bindingbridge/build.sh":                                  "example/bindingbridge/package-app.sh",
	"example/bindingbridge/package-app.sh":                            "example/bindingbridge/README.md",
	"example/coremlservice":                                           "internal/tagcensus/tagcensus_test.go",
	"example/coremlservice/build.sh":                                  "example/coremlservice/README.md",
	"example/coremlservice/cmd/coremlservice":                         "example/coremlservice/main_darwin_arm64_test.go",
	"example/localtextservice/cmd/localtextservice":                   "example/localtextservice/run.sh",
	"example/localtextservice/run.sh":                                 "example/localtextservice/README.md",
	"example/swiftuicounter":                                          "README.md",
	"example/textserviceapp":                                          "internal/tagcensus/tagcensus_test.go",
	"example/textserviceapp/build.sh":                                 "example/textserviceapp/package-app.sh",
	"example/textserviceapp/package-app.sh":                           "example/textserviceapp/README.md",
	"example/textserviceapp/test-controls.sh":                         "internal/tagcensus/tagcensus_test.go",
	"internal/swiftuiprobe/s1gen":                                     "docs/specs/s1-generated-leaves-2026-08-19.md",
	"internal/swiftuiprobe/testdata/census/census_rows.py":            "internal/swiftuiprobe/testdata/census/README.md",
	"internal/swiftuiprobe/testdata/census/swiftui-nested-buckets.py": "internal/swiftuiprobe/testdata/census/README.md",
	"internal/swiftuiprobe/v2gen":                                     "swiftui/generate.go",
	"scripts/census_initializers.py":                                  "docs/specs/initializer-residual-census-2026-09-06.md",
	"scripts/collect-core-coverage.py":                                "docs/core-coverage.md",
	"scripts/collect-core-coverage_test.py":                           "docs/core-coverage.md",
	"scripts/count-ledgers.sh":                                        "docs/specs/direct-resolution-ledger-2026-08-24.md",
	"scripts/test-downstream-consumer.sh":                             "internal/tagcensus/tagcensus_test.go",
	"scripts/verify-final-tractability.py":                            "docs/specs/final-tractability-mechanisms-2026-09-07.md",
}

// orphan records the instruments nothing in the tree reaches for, and what was
// decided about each. Being listed here is not approval; it is a decision on
// the record, which is the thing the 2026-08-25 hand sweep could not keep.
//
// .gitignore does not count as a caller. Several commands are named there only
// so their built binary stays untracked, which says nothing about whether
// anyone runs them.
var orphan = map[string]string{
	"attic/packages/nlmaudit/nlmaudit.sh": "attic'd; the prose that names it still uses the pre-move internal/nlmaudit/ path, so nothing cites where it now lives. Kept as a record, not revived.",
	"cmd/construct":                       "no tracked file contains the string \"cmd/construct\"; its several hundred basename matches are the English word. Run by hand.",
	"cmd/corpusaudit":                     "no tracked file names the command; the basename matches are internal/corpusaudit, the library it imports. Run by hand.",
	"cmd/r1runner":                        "the RC release gate. This module has no CI of any kind, so the gate runs by hand at release time and nothing but .gitignore names it. Recorded as the gap it is.",
	"example/localefacts":                 "example binary; no README, doc or test points at it. Its generated internal/foundation package is covered by the drift gate, the program itself by nothing.",
	"scripts/pintax.py":                   "one of two implementations of the same pin classification, landed together in d04d655. They disagree on the same input, so neither is wired up pending reconciliation.",
	"scripts/pintax.sh":                   "the other implementation from d04d655; see scripts/pintax.py. Unreferenced by design until one of the two wins.",
	"scripts/pintax_selftest.py":          "imports the pintax module; blocked on the same reconciliation.",
}

func census(t *testing.T) []Instrument {
	t.Helper()
	got, err := Census(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	// An empty census is a broken measurement, not a clean tree: Census
	// reports no instruments when git cannot read the checkout.
	if len(got) == 0 {
		t.Fatal("census is empty; the measurement failed rather than the tree being clean")
	}
	return got
}

// TestEveryInstrumentIsDisposed is the gate. An executable-shaped file that
// nobody has decided about fails here, which is what the 2026-08-25 sweep could
// not do: it declared a population of six on a day, and scripts/pintax.sh
// arrived twelve days later with no caller and nothing to notice it.
func TestEveryInstrumentIsDisposed(t *testing.T) {
	disposed := map[string]bool{}
	for p := range caller {
		disposed[p] = true
	}
	for p := range orphan {
		if disposed[p] {
			t.Errorf("%s is listed both as called and as an orphan", p)
		}
		disposed[p] = true
	}

	found := map[string]bool{}
	for _, in := range census(t) {
		found[in.Path] = true
		if !disposed[in.Path] {
			t.Errorf("undisposed %s %s: add it to caller with the file that runs it, or to orphan with the decision", in.Kind, in.Path)
		}
	}
	for _, p := range sorted(disposed) {
		if !found[p] {
			t.Errorf("%s is disposed here but is no longer a tracked instrument; drop the row", p)
		}
	}
}

// TestNamedCallersStillCite keeps the caller map from rotting into prose. Every
// named file must exist and must still name the instrument it is claimed to
// run, by full path or by base name.
func TestNamedCallersStillCite(t *testing.T) {
	for _, path := range sorted(toSet(caller)) {
		ref := caller[path]
		b, err := os.ReadFile(filepath.Join(repoRoot, ref))
		if err != nil {
			t.Errorf("%s: caller %s: %v", path, ref, err)
			continue
		}
		if body := string(b); !strings.Contains(body, path) && !strings.Contains(body, filepath.Base(path)) {
			t.Errorf("%s: caller %s no longer names it", path, ref)
		}
	}
}

func toSet(m map[string]string) map[string]bool {
	s := make(map[string]bool, len(m))
	for k := range m {
		s[k] = true
	}
	return s
}

func sorted(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
