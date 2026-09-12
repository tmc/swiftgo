//go:build darwin && swiftgenmutation

package swiftgen

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
)

// foundationURLOptionalGate is the Optional<URL>-result gate, carried beside
// the generated package for the reason testdata/v1url's is: what it measures
// is a property of these two receivers, and swiftgen cannot know it for an
// arbitrary module.
//
//go:embed testdata/v1urlopt/zz_v1urlopt_test.go
var foundationURLOptionalGate []byte

// urlComponentsFailableInit is the URLComponents initializer this slice
// admits. It is named by identity so that the generator cannot fall back to
// another of the four URLComponents initializers.
const urlComponentsFailableInit = "Foundation.URLComponents.init?(string: Swift.String)"

// The two getters the mechanism binds, pinned as symbols. A generator that
// had handed the payload spelling to the accessor mangler would write
// $s10Foundation3URLV04baseB0ACvg -- well formed, and resolving to nothing;
// one that had stripped the question mark before mangling would lose the Sg.
const (
	urlBaseURLGetter        = "$s10Foundation3URLV04baseB0ACSgvg"
	urlComponentsURLGetter  = "$s10Foundation13URLComponentsV3urlAA3URLVSgvg"
	urlAbsoluteURLGetter    = "$s10Foundation3URLV08absoluteB0ACvg"
	foundationURLOptTimeout = "-timeout=900s"
)

// foundationURLOptionalGates are the tests the generated package must be seen
// to RUN. The parent's -timeout does not reach a child go test, so every run
// below passes one; without it the child would take the 600s default.
var foundationURLOptionalGates = []string{
	"TestDifferential",
	"TestURLOptionalOwnedResultAgainstSwift",
	"TestURLOptionalNoneIsNotAnError",
	"TestURLOptionalOwnershipBalances",
}

// differentialDisagreement matches one line Verify writes when a Go answer
// and the Swift compiler's answer differ. It is what distinguishes a caught
// mutation from a child that did not build or did not run.
var differentialDisagreement = regexp.MustCompile(`Go = .*, Swift = `)

// optionalCaseName matches one generated differential case naming a member
// that answers an optional owned value. The field's alignment is gofmt's and
// varies with the literal around it, so the pattern does not depend on it.
var optionalCaseName = regexp.MustCompile(`Name:\s+"(?:URL\.baseURL|URLComponents\.url)\.`)

// TestV1FoundationURLOptionalOwnedResult measures a getter answering
// Optional<Foundation.URL>.
//
// Foundation.URL as a plain result is bound and differentially verified: nine
// members answer one and the receiver wrapper hands it back through the
// indirect-result register. An indirect optional buffer with a
// SinglePayloadTag is read too, on the failable initializer's result. The
// intersection -- a PROPERTY GETTER answering an optional of a resilient
// struct -- was the part that had only been argued, and this test replaces
// the argument.
//
// It generates one package with two receivers and runs the package's own
// differential plus the gate beside it. Both receivers are needed. Nothing in
// Go can build a URL that HAS a base, because every Foundation route to one
// takes a Foundation.URL? PARAMETER, which is a different and unbound
// mechanism; so URL.baseURL answers .none on every row, and URLComponents.url
// is the only .some this shape can reach. A differential on baseURL alone
// would compare "nil" against "nil" and pass for a getter that returned nil
// unconditionally -- which is calibration arm E below.
func TestV1FoundationURLOptionalOwnedResult(t *testing.T) {
	res, dir, files := generateFoundationURLOptionalPackage(t)

	byName := map[string]ReceiverBinding{}
	for _, r := range res.Receivers {
		byName[r.TypeName] = r
	}
	if len(byName) != 2 || byName["URL"].TypeName == "" || byName["URLComponents"].TypeName == "" {
		t.Fatalf("generated %d receivers, want URL and URLComponents", len(res.Receivers))
	}

	// The admission, stated as a shape and a symbol rather than as a
	// count of bound members.
	for _, want := range []struct {
		receiver, property, getter string
		failable                   bool
	}{
		{"URL", "baseURL", urlBaseURLGetter, false},
		{"URLComponents", "url", urlComponentsURLGetter, true},
	} {
		r := byName[want.receiver]
		var got *PropertyBinding
		for i := range r.Properties {
			if r.Properties[i].Name == want.property {
				got = &r.Properties[i]
			}
		}
		if got == nil {
			t.Fatalf("%s.%s did not bind; the optional owned result was refused", want.receiver, want.property)
		}
		if !got.OptionalValue {
			t.Errorf("%s.%s OptionalValue = false, want true; the non-optional read would treat a .none buffer as a value", want.receiver, want.property)
		}
		if got.Type != "*URL" || got.ValueResult != "URL" {
			t.Errorf("%s.%s answers Go %q of Swift %q, want *URL of URL", want.receiver, want.property, got.Type, got.ValueResult)
		}
		if got.Getter != want.getter {
			t.Errorf("%s.%s getter %s, want %s; the full spelling with the question mark is what writes the Sg", want.receiver, want.property, got.Getter, want.getter)
		}
		if !got.GetterPlan.IndirectResult {
			t.Errorf("%s.%s getter plan has no indirect result; the callee writes the optional through x8", want.receiver, want.property)
		}
		if got.GetterPlan.Self != swiftcall.SelfPointer {
			t.Errorf("%s.%s getter plan self = %v, want swiftcall.SelfPointer", want.receiver, want.property, got.GetterPlan.Self)
		}
		if ins := r.initializers(); len(ins) != 1 || ins[0].Failable != want.failable {
			t.Errorf("%s initializers %#v, want exactly one with Failable=%v", want.receiver, ins, want.failable)
		}
	}

	// What the differential compares, before running it. A case list that
	// carried only the baseURL rows would pass for a getter that never
	// called anything, so both members are required to be in it.
	gen := string(files["foundation.gen_test.go"])
	if gen == "" {
		t.Fatal("generated package has no differential file")
	}
	cases := len(optionalCaseName.FindAllString(gen, -1))
	t.Logf("differential optional-owned cases: %d", cases)
	if cases == 0 {
		t.Fatal("the differential has no optional-owned case, so it compares nothing about this mechanism")
	}
	for _, want := range []string{
		`Name: "URL.baseURL.absoluteString"`,
		`Name: "URLComponents.url.absoluteString"`,
		`if let p = URL(fileURLWithPath: `,
		`if let v = URLComponents(string: `,
	} {
		if !strings.Contains(gen, want) {
			t.Errorf("the differential never writes %q, so the schedule does not exercise it", want)
		}
	}

	// The positive run: the generated differential and the gate beside it,
	// against the real Foundation image and the Swift compiler.
	ok, text := runFoundationURLOptionalPackage(t, dir)
	t.Logf("positive child run:\n%s", text)
	if why := foundationURLRunNotAResult(text); why != "" {
		t.Fatalf("the generated package did not run its tests: %s", why)
	}
	for _, gate := range foundationURLOptionalGates {
		if !strings.Contains(text, "=== RUN   "+gate) {
			t.Errorf("%s never ran", gate)
		}
		if strings.Contains(text, "--- SKIP: "+gate) {
			t.Errorf("%s skipped, and a skip is not a pass", gate)
		}
	}
	if !ok {
		t.Fatal("the generated package's own tests failed")
	}

	// Calibration D: point the baseURL getter's handle-table entry at
	// absoluteURL, the adjacent NON-optional sibling of the same type.
	// Both symbols resolve, both write a URL-sized answer through x8, and
	// the sizes agree, so nothing faults: the .none rows simply read a
	// value where the oracle prints "nil". This is the arm that shows the
	// symbol the mangler wrote is the one being called.
	swapped := clonePackageFiles(files)
	swapped["foundation.gen.go"] = []byte(mutateFileOnce(t,
		string(swapped["foundation.gen.go"]),
		`{"`+urlBaseURLGetter+`", &lib.symURLBaseURLGetter},`,
		`{"`+urlAbsoluteURLGetter+`", &lib.symURLBaseURLGetter},`))
	requireDifferentialDisagreement(t, swapped, "pointing baseURL's getter at absoluteURL")

	// Calibration E: answer .none unconditionally from URLComponents.url.
	// This is the perturbation a baseURL-only differential could not have:
	// every baseURL row would still agree, because every baseURL row IS
	// "nil". It fails only because the .some arm is in the case list.
	alwaysNone := clonePackageFiles(files)
	alwaysNone["foundation.gen.go"] = []byte(mutateFileOnce(t,
		string(alwaysNone["foundation.gen.go"]),
		"\t_, err = planURLComponentsUrlGetter.Execute(v.lib.symURLComponentsUrlGetter, uintptr(v.value.Pointer()), uintptr(optVal.Pointer()), nil)\n\truntime.KeepAlive(v)\n",
		"\t_, err = planURLComponentsUrlGetter.Execute(v.lib.symURLComponentsUrlGetter, uintptr(v.value.Pointer()), uintptr(optVal.Pointer()), nil)\n\truntime.KeepAlive(v)\n\treturn nil, err\n"))
	requireDifferentialDisagreement(t, alwaysNone, "answering .none unconditionally from URLComponents.url")

	// Calibration A: drop the indirect result from the baseURL getter's
	// plan, so the callee writes the optional through whatever x8 already
	// held. Measured to fault rather than to disagree, which is why it is
	// screened as a fault and not as a value mismatch: a mutation that
	// crashes the child is evidence that the register is load-bearing and
	// is NOT evidence about any compared value.
	noIndirect := clonePackageFiles(files)
	noIndirect["foundation.gen.go"] = []byte(mutateRegexpOnce(t,
		string(noIndirect["foundation.gen.go"]),
		regexp.MustCompile(`(?s)var planURLBaseURLGetter = swiftcall\.Plan\{.*?\n\}`),
		"var planURLBaseURLGetter = swiftcall.Plan{\nSymbol: \""+urlBaseURLGetter+"\",\nSelf: swiftcall.SelfPointer,\nResult: swiftcall.ResultSpec{Kind: swiftcall.ResultNone},\n}"))
	noIndirectDir := writeTempPackage(t, noIndirect)
	ok, text = runFoundationURLOptionalPackage(t, noIndirectDir)
	if ok {
		t.Fatalf("dropping the indirect result from the baseURL getter's plan did not fail the child:\n%s", text)
	}
	if strings.Contains(text, "[build failed]") {
		t.Fatalf("the indirect-result mutation did not build, so it screened nothing:\n%s", text)
	}
	if !strings.Contains(text, "=== RUN   TestDifferential") {
		t.Fatalf("the indirect-result mutation never reached the differential:\n%s", text)
	}
	if !regexp.MustCompile(`SIGSEGV|SIGBUS|signal|panic:|fatal error:`).MatchString(text) {
		t.Errorf("dropping the indirect result failed without faulting; the fault is what was measured:\n%s", firstLines(text, 20))
	}
	t.Logf("indirect-result calibration failed as required:\n%s", firstLines(text, 20))
}

// requireDifferentialDisagreement runs a mutated package and requires the
// generated differential to report a Go-versus-Swift disagreement. A build
// failure, a skip or a crash is not a caught mutation, so each is refused by
// name.
func requireDifferentialDisagreement(t *testing.T, files map[string][]byte, what string) {
	t.Helper()
	dir := writeTempPackage(t, files)
	ok, text := runFoundationURLOptionalPackage(t, dir)
	if why := foundationURLRunNotAResult(text); why != "" {
		t.Fatalf("%s: the mutated package did not run its tests (%s), so it screened nothing:\n%s", what, why, text)
	}
	if ok {
		t.Fatalf("%s did not fail the differential, so the schedule does not observe it:\n%s", what, text)
	}
	if !strings.Contains(text, "--- FAIL: TestDifferential") {
		t.Fatalf("%s failed the child without failing the differential:\n%s", what, firstLines(text, 40))
	}
	if !differentialDisagreement.MatchString(text) {
		t.Fatalf("%s failed the differential without a Go-versus-Swift disagreement:\n%s", what, firstLines(text, 40))
	}
	t.Logf("%s disagreed with the oracle as required:\n%s", what, firstLines(text, 14))
}

// mutateRegexpOnce replaces the single match of re with repl, literally, and
// refuses any other match count. It exists because a gofmt-aligned struct
// literal's column padding depends on the widest field beside it, so a fixed
// spacing in a pattern is a fast vacuous pass waiting to happen.
func mutateRegexpOnce(t *testing.T, src string, re *regexp.Regexp, repl string) string {
	t.Helper()
	if n := len(re.FindAllString(src, -1)); n != 1 {
		t.Fatalf("%s matched %d times, want 1", re, n)
	}
	return re.ReplaceAllLiteralString(src, repl)
}

// runFoundationURLOptionalPackage runs the generated package's own tests with
// an explicit timeout: the parent's does not reach a child go test, which
// would otherwise take the 600s default.
func runFoundationURLOptionalPackage(t *testing.T, dir string) (bool, string) {
	t.Helper()
	cmd := exec.Command("go", "test", "-count=1", "-v", foundationURLOptTimeout, ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	return err == nil, string(out)
}

// generateFoundationURLOptionalPackage parses the SDK's Foundation interface,
// generates a package with the URL and URLComponents receivers, writes it
// beside the optional gate into a throwaway directory, and returns the
// result, the directory and the generated files.
//
// The member selection is what keeps this about the mechanism: URL's
// initializer is the non-failable one already measured, URLComponents' is the
// failable one 6983ae0's slice measured, and the only new members are the two
// getters that answer an optional.
func generateFoundationURLOptionalPackage(t *testing.T) (*Result, string, map[string][]byte) {
	t.Helper()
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
	sawURLInit, sawComponentsInit, sawBase, sawURL := false, false, false, false
	for i := range all {
		d := &all[i]
		if (d.Name == "URL" || d.Name == "URLComponents") && d.Kind == swiftinterface.KindStruct {
			decls = append(decls, *d)
			continue
		}
		switch d.ParentType {
		case "URL":
			switch {
			case d.Kind == swiftinterface.KindInit && len(d.Params) == 1 && d.Params[0].Label == "fileURLWithPath":
				sawURLInit = true
				decls = append(decls, *d)
			case d.Kind == swiftinterface.KindVar && d.Name == "baseURL":
				if len(d.Results) != 1 || strings.TrimSpace(d.Results[0]) != "Foundation.URL?" {
					t.Fatalf("URL.baseURL answers %q, want Foundation.URL?", d.Results)
				}
				sawBase = true
				decls = append(decls, *d)
			case d.Kind == swiftinterface.KindVar && foundationURLProperties[d.Name]:
				decls = append(decls, *d)
			}
		case "URLComponents":
			switch {
			case d.Kind == swiftinterface.KindInit && declIdentity(d) == urlComponentsFailableInit:
				sawComponentsInit = true
				decls = append(decls, *d)
			case d.Kind == swiftinterface.KindVar && d.Name == "url" && len(d.Results) == 1 && strings.TrimSpace(d.Results[0]) == "Foundation.URL?":
				sawURL = true
				decls = append(decls, *d)
			}
		}
	}
	switch {
	case !sawURLInit:
		t.Fatal("Foundation declares no URL.init(fileURLWithPath:) with one parameter")
	case !sawComponentsInit:
		t.Fatalf("Foundation declares no %s", urlComponentsFailableInit)
	case !sawBase:
		t.Fatal("Foundation declares no URL.baseURL answering Foundation.URL?")
	case !sawURL:
		t.Fatal("Foundation declares no URLComponents.url answering Foundation.URL?")
	}

	g := &Generator{
		Module:               "Foundation",
		Header:               testHeader("Foundation"),
		MinimumMacOS:         "26.0",
		Library:              "/System/Library/Frameworks/Foundation.framework/Foundation",
		Decls:                decls,
		Probe:                resolveAll,
		ConformingReceivers:  []string{"URL", "URLComponents"},
		ReceiverInitializers: map[string][]string{"URL": {"fileURLWithPath"}, "URLComponents": {"string"}},
		FailableInitializers: []string{urlComponentsFailableInit},
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	files := clonePackageFiles(res.Files)
	files["zz_v1urlopt_test.go"] = append([]byte(nil), foundationURLOptionalGate...)
	return res, writeTempPackage(t, files), files
}
