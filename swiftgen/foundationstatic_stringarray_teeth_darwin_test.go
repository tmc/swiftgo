//go:build darwin && swiftgenmutation

package swiftgen

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// staticStringArrayNames are the Foundation type-scope getters typed
// [Swift.String]. Every one of them is static and takes no argument, so none
// of them travels through the receiver-property path URL.pathComponents
// measured: the Array is the whole result of a plain call with no self.
var staticStringArrayNames = map[string]string{
	"preferredLanguages":       "Locale",
	"availableIdentifiers":     "Locale",
	"commonISOCurrencyCodes":   "Locale",
	"isoLanguageCodes":         "Locale",
	"isoRegionCodes":           "Locale",
	"isoCurrencyCodes":         "Locale",
	"knownTimeZoneIdentifiers": "TimeZone",
}

// TestV1FoundationStaticStringArray measures an Array of String returned by a
// call with no self.
//
// swiftinterface.Classify refused every [Swift.String] result with the reason
// arrayElementReason writes for a parameter, so these seven came out of the
// census as "unmeasured: Array of String parameter result" even after the
// result direction had been measured for URL.pathComponents. The reader is the
// same one; what this settles is that it is reached, and reached with the right
// symbol, from the static call path.
//
// The cross-symbol arm is the one that speaks to that. Locale.isoLanguageCodes
// and Locale.isoCurrencyCodes both resolve and both return [Swift.String], so
// the stride, count and register arms below all pass with one wired to the
// other's getter; only comparing against swiftc catches it, and only that arm
// establishes that each binding calls its own symbol rather than any getter
// whose result happens to have the admitted shape.
func TestV1FoundationStaticStringArray(t *testing.T) {
	path := foundationInterfacePath(t)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("no Foundation interface at %s: %v", path, err)
	}
	sum := sha256.Sum256(data)
	t.Logf("interface %s sha256=%s", path, hex.EncodeToString(sum[:]))

	parsed, err := swiftinterface.ParseModuleFile(path, "Foundation")
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	all := parsed.Decls
	for i := range all {
		all[i].Module = "Foundation"
		swiftinterface.Classify(&all[i], 0)
	}

	var decls []swiftinterface.Decl
	seen := map[string]bool{}
	for i := range all {
		d := &all[i]
		if d.Kind == swiftinterface.KindStruct && (d.Name == "Locale" || d.Name == "TimeZone") {
			decls = append(decls, *d)
			continue
		}
		if d.Kind != swiftinterface.KindVar || !d.IsStatic {
			continue
		}
		parent, want := staticStringArrayNames[d.Name]
		if !want || !strings.HasSuffix(d.ParentType, parent) {
			continue
		}
		if len(d.Results) != 1 || strings.TrimSpace(d.Results[0]) != "[Swift.String]" {
			continue
		}
		// The admission stated as a verdict. Before the result
		// direction was admitted this was VerdictUnmeasured with
		// arrayElementReason's parameter sentence, so a regression
		// that restored the refusal fails here rather than silently
		// generating an empty package below.
		if d.Verdict == swiftinterface.VerdictUnmeasured {
			t.Fatalf("%s.%s is refused %q; an Array of String result is measured", d.ParentType, d.Name, d.Reason)
		}
		seen[d.Name] = true
		decls = append(decls, *d)
	}
	for name := range staticStringArrayNames {
		if !seen[name] {
			t.Fatalf("Foundation's interface declares no static %s typed [Swift.String]", name)
		}
	}

	g := &Generator{
		Module:       "Foundation",
		Header:       testHeader("Foundation"),
		MinimumMacOS: "26.0",
		Library:      "/System/Library/Frameworks/Foundation.framework/Foundation",
		Decls:        decls,
		Probe:        resolveAll,
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	files := make(map[string][]byte, len(res.Files))
	for name, content := range res.Files {
		files[name] = content
	}
	gen := string(files["foundation.gen.go"])
	if gen == "" {
		t.Fatal("generated package has no implementation file")
	}
	genTest := string(files["foundation.gen_test.go"])
	if genTest == "" {
		t.Fatal("generated package has no differential file")
	}
	// Every one of the seven is compared, and compared as Swift prints an
	// Array rather than as fmt.Sprint spells a slice.
	for name := range staticStringArrayNames {
		if !strings.Contains(genTest, `Name:  "`+name+`/0"`) {
			t.Errorf("differential has no case for %s", name)
		}
	}
	if !strings.Contains(genTest, "swiftArrayString(got)") {
		t.Error("the verify helper does not render the slice the way Swift prints one")
	}

	dir := writeStaticStringArrayPackage(t, files)

	// The null control, run before any mutation is read as evidence.
	out, err := runStaticStringArrayChild(t, dir, "^TestDifferential$")
	t.Logf("child output:\n%s", firstLines(out, 40))
	for _, marker := range []string{"[build failed]", "[setup failed]", "build constraints exclude"} {
		if strings.Contains(out, marker) {
			t.Fatalf("the generated package did not run its tests: %s\n%s", marker, out)
		}
	}
	if !strings.Contains(out, "=== RUN   TestDifferential") {
		t.Fatalf("TestDifferential never ran, so nothing was compared:\n%s", out)
	}
	if strings.Contains(out, "--- SKIP: TestDifferential") {
		t.Fatalf("TestDifferential skipped, and a skip is not a pass:\n%s", out)
	}
	if err != nil {
		t.Fatalf("generated package failed: %v\n%s", err, out)
	}

	for _, arm := range []struct {
		name string
		why  string
		old  string
		new  string
	}{
		{
			name: "isoLanguageCodes wired to isoCurrencyCodes's getter",
			why:  "both symbols resolve and both return [Swift.String], so only the compiler's own value separates them; without this arm a binding that called any admitted getter would pass",
			old:  `{"$s10Foundation6LocaleV16isoLanguageCodesSaySSGvgZ", &lib.symLocaleIsoLanguageCodes}`,
			new:  `{"$s10Foundation6LocaleV16isoCurrencyCodesSaySSGvgZ", &lib.symLocaleIsoLanguageCodes}`,
		},
		{
			name: "static Array result read from x1 instead of x0",
			why:  "the static plan puts the type metadata in the self register and takes the Array back in one result register; R2 holds whatever the callee last spilled",
			old:  "LocaleIsoLanguageCodes: %v\", err))\n\t}\n\tret := lib.arrayBuilderString.Wrap(result.R1)",
			new:  "LocaleIsoLanguageCodes: %v\", err))\n\t}\n\tret := lib.arrayBuilderString.Wrap(result.R2)",
		},
		{
			name: "static getter element stride 32 instead of the value witness table's 16",
			why:  "the static path reaches the same reader URL.pathComponents measured, and a stride written into it rather than read would take every other element's object word for a String header",
			old:  "\t\tp, err := v.Element(i)\n",
			new:  "\t\tp, err := v.Element(i)\n\t\tp = swiftarray.ElementPointer(p, i, 16)\n",
		},
	} {
		mutated := clonePackageFiles(files)
		mutated["foundation.gen.go"] = []byte(mutateFileOnce(t, gen, arm.old, arm.new))
		mutDir := writeStaticStringArrayPackage(t, mutated)
		mutOut, mutErr := runStaticStringArrayChild(t, mutDir, "^TestDifferential$")
		for _, marker := range []string{"[build failed]", "[setup failed]", "build constraints exclude"} {
			if strings.Contains(mutOut, marker) {
				t.Errorf("%s did not build, and a build failure is not a caught mutation: %s\n%s", arm.name, marker, mutOut)
				continue
			}
		}
		if !strings.Contains(mutOut, "=== RUN   TestDifferential") {
			t.Errorf("%s never reached the differential, so nothing was compared:\n%s", arm.name, mutOut)
			continue
		}
		if mutErr == nil {
			t.Errorf("%s did not fail the differential, so %s was never observed:\n%s", arm.name, arm.why, mutOut)
			continue
		}
		t.Logf("calibration %q failed as required (%s):\n%s", arm.name, arm.why, firstLines(mutOut, 14))
	}

	// The self register, recorded as what it is: a passing perturbation.
	//
	// A static member takes no receiver value, so the generated call puts
	// the type's metadata in the self register and the emitted comment
	// says the metadata is placed whether or not the callee reads it.
	// Zeroing it leaves all seven differential rows comparing clean, which
	// settles that these getters do not read it. That is a fact about
	// them, not a calibration, and it is asserted in the direction it was
	// observed in: if a later Foundation made the self register
	// load-bearing here, this would go red and say so.
	//
	// It is deliberately not written as a case literal. The mutation
	// manifest discovers those by their name field and requires each one
	// to be red, and a case required to pass would be recorded there as
	// something it is not.
	zeroed := clonePackageFiles(files)
	zeroed["foundation.gen.go"] = []byte(mutateFileOnce(t, gen,
		"Execute(lib.symLocaleIsoLanguageCodes, m0.R1, 0, args)",
		"Execute(lib.symLocaleIsoLanguageCodes, m0.R1*0, 0, args)"))
	zeroDir := writeStaticStringArrayPackage(t, zeroed)
	zeroOut, zeroErr := runStaticStringArrayChild(t, zeroDir, "^TestDifferential$")
	if !strings.Contains(zeroOut, "=== RUN   TestDifferential") {
		t.Fatalf("the zeroed-metadata package never reached the differential:\n%s", zeroOut)
	}
	if zeroErr != nil {
		t.Errorf("zeroing the self register changed what the seven getters answer, so the metadata IS read and the generated comment is wrong:\n%s", firstLines(zeroOut, 14))
	} else {
		t.Logf("zeroing the self register left all seven rows comparing clean: these getters do not read the metadata the static plan places for them")
	}
}

// runStaticStringArrayChild runs the generated package's tests. The timeout is
// explicit: a parent go test's -timeout does not reach a child.
func runStaticStringArrayChild(t *testing.T, dir, run string) (string, error) {
	t.Helper()
	cmd := exec.Command("go", "test", "-count=1", "-v", "-run", run, "-timeout=600s", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// writeStaticStringArrayPackage writes a generated package into a throwaway
// directory inside the module, so its imports of swiftgo's own packages
// resolve.
func writeStaticStringArrayPackage(t *testing.T, files map[string][]byte) string {
	t.Helper()
	dir := writeTempDir(t, "v1staticstrarr")
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}
