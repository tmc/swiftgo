package tagcensus

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// declared is the decision record. Every custom build tag in the module must
// appear here with a disposition. Adding a tag without adding a row is what
// this gate exists to prevent — twice a tagged suite was red while
// "go test ./..." read green, and the second instance was found by accident.
//
// A disposition is a DECISION, not a status. It says who is responsible for
// running the tag's population, not whether it currently passes.
var declared = map[string]string{
	"swiftgenmutation": "mutation teeth for swiftgen; run by the untagged " +
		"TestSwiftgenMutationSuite launcher so the default path cannot read " +
		"green while these are red",
	"swiftuioracle": "SwiftUI render-oracle suite; run by the untagged " +
		"TestSwiftuiOracleSuite launcher (swiftui/oracle_suite_launcher_test.go) " +
		"so the default path cannot read green while these are red. It was RED " +
		"when this census was written (TestLifecycleOracle child panic), " +
		"repaired at 8769c54 the same day — unnoticed for a whole audit cycle, " +
		"which is why this gate exists. The launcher preserves child failure " +
		"output to swiftuioracle-suite-failure.log and requires a 90m parent " +
		"budget (fails fast naming the invocation otherwise)",
	"ownershipprobe": "CoreAI attribute ownership probes; host-dependent, " +
		"24 of 29 skip without the framework",
	"d2b3probe": "ObjC delegate/block probes for D2b3; runs clean on this host",
	"swiftstringprobe": "escaping String preparation and ownership probes in " +
		"swiftclosure. Externally driven: each arm needs a matched fixture " +
		"dylib named by SWIFTGO_STRING_LIBRARY and an arm named by " +
		"SWIFTGO_STRING_MODE, per swiftclosure/testdata/stringprep.md. There " +
		"is no untagged launcher — nobody runs this on a schedule; it is run " +
		"by hand when the String path changes. Missing prerequisites fail " +
		"rather than skip, so a bare `go test -tags swiftstringprobe` cannot " +
		"read green without actually probing anything",
	"swiftsetterprobe": "the bounded escaping String setter input-copy " +
		"experiment in swiftclosure, landed from E01B at 0063dab. Same " +
		"external drive as swiftstringprobe: SWIFTGO_SETTER_LIBRARY names the " +
		"matched dylib and SWIFTGO_SETTER_MODE selects fixed, null or " +
		"wrong-state, per swiftclosure/testdata/setterprep.md. No launcher. " +
		"By its recorded contract fixed and null pass and wrong-state MUST " +
		"fail on state assertions after complete work — verified on this host " +
		"at integration. It is a probe, not production setter support",
	"swiftgoasmcgocall": "the parked runtime.asmcgocall carrier in " +
		"attic/packages/cgofreeprobe. Nobody runs it: go1.27's " +
		"cmd/link/internal/loader.checkLinkname rejects a //go:linkname to a " +
		"std symbol defined in assembly, so the tagged build does not link on " +
		"this toolchain. 8934228 dropped the same reference from swiftcall, " +
		"where it was already dead; here it is the thing under probe, so the " +
		"source is parked verbatim rather than rewritten into a probe that no " +
		"longer probes",
	"bindingbridgeexample": "demonstration binary for SwiftUI binding bridge in example/bindingbridge; " +
		"there is no untagged launcher — run by hand or via package-app.sh for UI validation",
	"coremlservice": "CoreML linear model workload harness and classifier suite in example/coremlservice; " +
		"there is no untagged launcher — run by hand via scripts/test-downstream-consumer.sh or with -tags coremlservice; " +
		"if it rots, the default test path does not fail",
	"servicegenerated": "demonstration binary for local text service in example/localtextservice; " +
		"there is no untagged launcher — run by hand via run.sh during demonstration runs",
	"textserviceapp": "interactive SwiftUI text service application runner and tests in example/textserviceapp; " +
		"there is no untagged launcher — run by hand via test-controls.sh or with -tags textserviceapp; " +
		"if it rots, the default test path does not fail",
}

func TestEveryBuildTagIsDeclared(t *testing.T) {
	root := moduleRoot(t)
	tags, err := Census(root)
	if err != nil {
		t.Fatalf("census: %v", err)
	}

	// A census that enumerates nothing exits 0 and reads as a clean tree.
	// Refuse that outcome explicitly: this module is known to carry custom
	// tags, so an empty result is a broken instrument, not a result.
	if len(tags) == 0 {
		t.Fatal("census found NO custom build tags in a module known to have them — enumerator vacuous, refusing to evaluate")
	}

	negatedTags, err := NegatedCensus(root)
	if err != nil {
		t.Fatalf("negated census: %v", err)
	}
	negatedMap := map[string][]string{}
	for _, nt := range negatedTags {
		negatedMap[nt.Name] = nt.Files
	}

	var undeclared, stale, unverifiedLaunchers []string
	seen := map[string]bool{}
	for _, tag := range tags {
		seen[tag.Name] = true
		disp, ok := declared[tag.Name]
		if !ok {
			undeclared = append(undeclared, tag.Name+" ("+tag.Files[0]+", "+itoa(len(tag.Files))+" files)")
			continue
		}
		// When a disposition asserts that the tag is executed by an untagged launcher,
		// the module MUST contain an untagged runner file carrying a !<tag> constraint
		// so it is excluded when the tagged suite runs, preventing runaway recursion.
		if strings.Contains(disp, "launcher") && !strings.Contains(disp, "no untagged launcher") && !strings.Contains(disp, "No launcher") {
			files := negatedMap[tag.Name]
			if len(files) == 0 {
				unverifiedLaunchers = append(unverifiedLaunchers, tag.Name)
			}
		}
	}
	for name := range declared {
		if !seen[name] {
			stale = append(stale, name)
		}
	}
	sort.Strings(undeclared)
	sort.Strings(stale)
	sort.Strings(unverifiedLaunchers)

	if len(undeclared) > 0 {
		t.Errorf("UNDECLARED BUILD TAGS — a tagged population nobody has decided about is invisible to `go test ./...`:\n  %v\nAdd each to `declared` with a disposition naming who runs it.", undeclared)
	}
	if len(stale) > 0 {
		t.Errorf("DECLARED BUT ABSENT — these tags no longer exist in the tree, so their rows are stale claims:\n  %v", stale)
	}
	if len(unverifiedLaunchers) > 0 {
		t.Errorf("CLAIMED LAUNCHER MISSING NEGATED CONSTRAINT — these tags claim an untagged launcher but have no file with !<tag>:\n  %v\nA launcher must be excluded from tagged runs by a !<tag> build constraint.", unverifiedLaunchers)
	}
	for _, tag := range tags {
		t.Logf("tag %-18s %d files", tag.Name, len(tag.Files))
	}
}

// TestCensusFindsAPlantedTag proves the enumerator is not vacuous: a synthetic
// tag written into a temporary tree MUST be discovered. Without this, a census
// that silently stopped walking would report "no undeclared tags" forever —
// the failure mode this package was written to catch, reproduced one level up.
func TestCensusFindsAPlantedTag(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "pkg")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	src := "//go:build darwin && arm64 && zzplanteddecoytag\n\npackage pkg\n"
	if err := os.WriteFile(filepath.Join(sub, "x.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	tags, err := Census(dir)
	if err != nil {
		t.Fatalf("census: %v", err)
	}
	var found bool
	for _, tag := range tags {
		if tag.Name == "zzplanteddecoytag" {
			found = true
		}
		if tag.Name == "darwin" || tag.Name == "arm64" {
			t.Errorf("well-known constraint %q reported as a custom tag", tag.Name)
		}
	}
	if !found {
		t.Fatalf("PLANTED TAG NOT FOUND: census returned %v — enumerator vacuous, so TestEveryBuildTagIsDeclared proves nothing", tags)
	}
}

// TestCensusSkipsTestdata proves the walker's exclusions do not swallow real
// code: a tag under testdata must NOT be reported, and a tag beside it must.
func TestCensusSkipsTestdata(t *testing.T) {
	dir := t.TempDir()
	for _, d := range []string{"testdata", "real"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
		src := "//go:build zztag" + d + "\n\npackage p\n"
		if err := os.WriteFile(filepath.Join(dir, d, "x.go"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tags, err := Census(dir)
	if err != nil {
		t.Fatal(err)
	}
	var sawTestdata, sawReal bool
	for _, tag := range tags {
		switch tag.Name {
		case "zztagtestdata":
			sawTestdata = true
		case "zztagreal":
			sawReal = true
		}
	}
	if sawTestdata {
		t.Error("tag under testdata/ was reported; fixtures are not compiled code")
	}
	if !sawReal {
		t.Error("tag outside testdata/ was NOT reported; the exclusion is over-broad and the census is blind")
	}
}

// TestCensusReadsLegacyPlusBuild proves the census is not blind to the older
// constraint syntax. The go command honors "// +build zztag" exactly as it
// honors "//go:build zztag" — a file carrying only the legacy form is excluded
// from a build without that tag — so a census reading only the modern form
// would let a hidden suite arrive unnoticed through the old one.
//
// This test exists because the first version of this package WAS blind to it.
// The adversary lane B7E6CA9B refuted the gate by demonstrating the gap; the
// refutation is kept here as an executable assertion rather than a note.
func TestCensusReadsLegacyPlusBuild(t *testing.T) {
	dir := t.TempDir()
	for name, src := range map[string]string{
		"legacy.go": "// +build zzlegacyonlytag\n\npackage p\n",
		"modern.go": "//go:build zzmodernonlytag\n\npackage p\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tags, err := Census(dir)
	if err != nil {
		t.Fatal(err)
	}
	var legacy, modern bool
	for _, tag := range tags {
		switch tag.Name {
		case "zzlegacyonlytag":
			legacy = true
		case "zzmodernonlytag":
			modern = true
		}
	}
	if !modern {
		t.Error("//go:build tag not found — the census is broken outright")
	}
	if !legacy {
		t.Fatalf("LEGACY // +build TAG NOT FOUND: census returned %v — a suite hidden behind the old syntax would be invisible to this gate, which is the failure it exists to prevent", tags)
	}
}

// TestNegatedCensusFindsPlantedTag proves the negated tag enumerator finds !tag
// across both //go:build and // +build constraint lines.
func TestNegatedCensusFindsPlantedTag(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "pkg")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	srcModern := "//go:build darwin && arm64 && !zzplantednegatedmodern\n\npackage pkg\n"
	if err := os.WriteFile(filepath.Join(sub, "modern.go"), []byte(srcModern), 0o644); err != nil {
		t.Fatal(err)
	}
	srcLegacy := "// +build darwin,!zzplantednegatedlegacy\n\npackage pkg\n"
	if err := os.WriteFile(filepath.Join(sub, "legacy.go"), []byte(srcLegacy), 0o644); err != nil {
		t.Fatal(err)
	}

	tags, err := NegatedCensus(dir)
	if err != nil {
		t.Fatalf("negated census: %v", err)
	}
	var foundModern, foundLegacy bool
	for _, tag := range tags {
		if tag.Name == "zzplantednegatedmodern" {
			foundModern = true
		}
		if tag.Name == "zzplantednegatedlegacy" {
			foundLegacy = true
		}
		if tag.Name == "darwin" || tag.Name == "arm64" {
			t.Errorf("well-known constraint %q reported as a custom negated tag", tag.Name)
		}
	}
	if !foundModern {
		t.Errorf("modern negated tag not found: %v", tags)
	}
	if !foundLegacy {
		t.Errorf("legacy negated tag not found: %v", tags)
	}
}

// TestLauncherRequiresNegatedConstraint verifies that claiming an untagged launcher
// without a corresponding !<tag> constraint in the tree fails the launcher gate.
func TestLauncherRequiresNegatedConstraint(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "pkg")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	// Write a file with a custom tag but no launcher file carrying !zzfaketag
	src := "//go:build zzfaketag\n\npackage pkg\n"
	if err := os.WriteFile(filepath.Join(sub, "tagged.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	tags, err := Census(dir)
	if err != nil {
		t.Fatalf("census: %v", err)
	}
	negatedTags, err := NegatedCensus(dir)
	if err != nil {
		t.Fatalf("negated census: %v", err)
	}
	negatedMap := map[string][]string{}
	for _, nt := range negatedTags {
		negatedMap[nt.Name] = nt.Files
	}

	// Pretend zzfaketag claims a launcher in declared
	fakeDeclared := map[string]string{
		"zzfaketag": "fake tag run by untagged launcher",
	}

	var unverified []string
	for _, tag := range tags {
		disp := fakeDeclared[tag.Name]
		if strings.Contains(disp, "launcher") && !strings.Contains(disp, "no untagged launcher") && !strings.Contains(disp, "No launcher") {
			if len(negatedMap[tag.Name]) == 0 {
				unverified = append(unverified, tag.Name)
			}
		}
	}
	if len(unverified) != 1 || unverified[0] != "zzfaketag" {
		t.Fatalf("expected zzfaketag to fail launcher validation, got: %v", unverified)
	}

	// Now add a launcher file with !zzfaketag and verify it passes
	srcLauncher := "//go:build !zzfaketag\n\npackage pkg\n"
	if err := os.WriteFile(filepath.Join(sub, "launcher_test.go"), []byte(srcLauncher), 0o644); err != nil {
		t.Fatal(err)
	}

	negatedTags2, err := NegatedCensus(dir)
	if err != nil {
		t.Fatalf("negated census 2: %v", err)
	}
	negatedMap2 := map[string][]string{}
	for _, nt := range negatedTags2 {
		negatedMap2[nt.Name] = nt.Files
	}
	var unverified2 []string
	for _, tag := range tags {
		disp := fakeDeclared[tag.Name]
		if strings.Contains(disp, "launcher") && !strings.Contains(disp, "no untagged launcher") && !strings.Contains(disp, "No launcher") {
			if len(negatedMap2[tag.Name]) == 0 {
				unverified2 = append(unverified2, tag.Name)
			}
		}
	}
	if len(unverified2) != 0 {
		t.Fatalf("expected launcher to be verified after adding !zzfaketag file, got: %v", unverified2)
	}
}

func moduleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found above cwd")
		}
		dir = parent
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
