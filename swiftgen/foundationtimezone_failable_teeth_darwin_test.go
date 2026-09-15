//go:build darwin && swiftgenmutation

package swiftgen

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// A timeZoneFailableTooth plants one fault in a generated TimeZone package and
// names the gate that must go red for it.
type timeZoneFailableTooth struct {
	// name is the case's name, unique across the tagged suite.
	name string
	// identity selects which admission's package the fault is planted in.
	identity string
	// file, old and new are the rewrite. old must occur exactly once.
	file string
	old  string
	new  string
	// gate is the test in the generated package that must fail.
	gate string
	// why says what a GREEN run under this fault would mean. It is the
	// sentence the manifest anchors on, so it is unique to this case.
	why string
}

// runTimeZoneFailableTooth writes the mutated package, runs the gate, and
// reports whether the gate went red for the right reason.
//
// A mutated package that no longer compiles fails the child for a reason that
// has nothing to do with the binding, and reading that as a caught fault would
// make every tooth in this file green the moment the anchors went stale. So a
// build failure is a separate outcome, and it is not a pass.
func runTimeZoneFailableTooth(t *testing.T, files map[string][]byte, tooth timeZoneFailableTooth) string {
	t.Helper()
	mutated := clonePackageFiles(files)
	src, ok := mutated[tooth.file]
	if !ok {
		t.Fatalf("%s: the package has no file %s", tooth.name, tooth.file)
	}
	mutated[tooth.file] = []byte(mutateFileOnce(t, string(src), tooth.old, tooth.new))
	dir := writeTempPackage(t, mutated)
	cmd := exec.Command("go", "test", "-count=1", "-run", "^"+tooth.gate+"$", "-timeout=300s", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	text := string(out)
	switch {
	case strings.Contains(text, "[build failed]") || strings.Contains(text, "# github.com/tmc/swiftgo/swiftgen/testdata"):
		t.Logf("%s child output:\n%s", tooth.name, firstLines(text, 20))
		return "UNSCREENED"
	case strings.Contains(text, "no tests to run"):
		return "UNSCREENED"
	case err == nil:
		t.Logf("%s child output:\n%s", tooth.name, firstLines(text, 20))
		return "PASS"
	}
	t.Logf("%s caught, child output:\n%s", tooth.name, firstLines(text, 12))
	return "CAUGHT"
}

// TestV1FoundationTimeZoneFailableTeeth is the calibration arm for the two new
// failable initializer admissions.
//
// TestV1FoundationTimeZoneFailableAdmissions runs both bindings unmutated and
// they agree with Swift. That is consistent with several bindings that are not
// the one claimed: one whose argument is never read, one that reads the
// Optional discriminator inverted, and one that answers .none for every
// argument. Each is planted here, and each must make a named gate fail.
//
// The .none and .some halves of the row tables are what make the two tag
// faults separable. An always-none binding is caught only by a row where Swift
// answers .some; a never-none binding only by a row where Swift answers .none.
// A table with rows in one direction alone would catch one of the two and
// report the other as measured.
func TestV1FoundationTimeZoneFailableTeeth(t *testing.T) {
	teeth := []timeZoneFailableTooth{
		{
			name:     "timezone_identifier_argument_ignored",
			identity: "Foundation.TimeZone.init?(identifier: Swift.String)",
			file:     "foundation.gen.go",
			old:      "swiftString0, err := swiftstring.FromUTF8(a0)",
			new:      "swiftString0, err := swiftstring.FromUTF8(\"America/New_York\")",
			gate:     "TestDifferential",
			why:      "timezone identifier: every call is made with one constant argument, so a green differential would mean the identifier the caller passed never reached Swift",
		},
		{
			name:     "timezone_identifier_tag_always_none",
			identity: "Foundation.TimeZone.init?(identifier: Swift.String)",
			file:     "foundation.gen.go",
			old:      "\tif tag == 1 {\n",
			new:      "\tif tag <= 1 {\n",
			gate:     "TestTimeZoneFailableIdentifier",
			why:      "timezone identifier: the discriminator is read as .none for both tags, so a green gate would mean no row in the table asks Swift for a time zone that exists",
		},
		{
			name:     "timezone_identifier_tag_never_none",
			identity: "Foundation.TimeZone.init?(identifier: Swift.String)",
			file:     "foundation.gen.go",
			old:      "\tif tag == 1 {\n",
			new:      "\tif tag == 2 {\n",
			gate:     "TestTimeZoneFailableIdentifier",
			why:      "timezone identifier: the .none tag is never recognised, so a green gate would mean no row in the table asks Swift for an identifier it rejects",
		},
		{
			name:     "timezone_seconds_argument_negated",
			identity: "Foundation.TimeZone.init?(secondsFromGMT: Swift.Int)",
			file:     "foundation.gen.go",
			old:      "args = append(args, swiftcall.Int(uintptr(a0)))",
			new:      "args = append(args, swiftcall.Int(uintptr(-a0)))",
			gate:     "TestDifferential",
			why:      "timezone secondsFromGMT: the integer word is negated on the way into x0, so a green differential would mean the sign of the offset is not observed and the one-word argument might as well not be there",
		},
		{
			name:     "timezone_seconds_tag_always_none",
			identity: "Foundation.TimeZone.init?(secondsFromGMT: Swift.Int)",
			file:     "foundation.gen.go",
			old:      "\tif tag == 1 {\n",
			new:      "\tif tag <= 1 {\n",
			gate:     "TestTimeZoneFailableSecondsFromGMT",
			why:      "timezone secondsFromGMT: the discriminator is read as .none for both tags, so a green gate would mean no row in the offset table names an offset Foundation accepts",
		},
	}

	byIdentity := map[string]map[string][]byte{}
	for _, a := range timeZoneFailableAdmissions {
		_, files := generateTimeZoneFailablePackage(t, a)
		byIdentity[a.identity] = files

		// The null control. Every verdict below is read against this:
		// a tooth that goes red in a package whose unmutated gates
		// were already red reports nothing about the fault it planted.
		dir := writeTempPackage(t, files)
		for _, gate := range append([]string{"TestDifferential"}, a.gateTests...) {
			if ok, text := runTimeZoneFailableChild(t, dir, gate); !ok {
				t.Fatalf("null control: %s is already red in the unmutated package for %s, so no tooth below is evidence:\n%s", gate, a.identity, text)
			}
		}
	}

	caught := 0
	for _, tooth := range teeth {
		files, ok := byIdentity[tooth.identity]
		if !ok {
			t.Fatalf("%s names identity %s, which this file does not generate", tooth.name, tooth.identity)
		}
		switch got := runTimeZoneFailableTooth(t, files, tooth); got {
		case "CAUGHT":
			caught++
		default:
			t.Errorf("%s: %s did not go red, outcome %s.\n\t%s", tooth.name, tooth.gate, got, tooth.why)
		}
	}
	if caught != len(teeth) {
		t.Fatalf("caught %d of %d planted faults", caught, len(teeth))
	}
	t.Logf("timezone failable teeth: planted=%d caught=%d nullcontrols=%d", len(teeth), caught, 2*len(timeZoneFailableAdmissions))
}
