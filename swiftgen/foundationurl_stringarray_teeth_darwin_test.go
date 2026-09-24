//go:build darwin && swiftgenmutation

package swiftgen

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// stringArrayCaseName matches the generated differential case naming the
// property this measures. The field's alignment is gofmt's and varies with the
// literal around it, so the pattern does not depend on it.
var stringArrayCaseName = regexp.MustCompile(`Name:\s+"URL\.pathComponents"`)

// urlPathComponentRows are the paths the differential builds a URL from.
//
// Every one is ABSOLUTE, and that is load-bearing rather than tidy:
// URL(fileURLWithPath:) resolves a relative path against the process's working
// directory, and the Swift oracle and the Go child run in different
// directories, so a relative row would compare two different values and fail
// for a reason that has nothing to do with the ABI.
//
// What each row is for:
//
//   - row 0 is short and shallow, so every component's String is held inline
//     in the two words.
//   - row 1 carries a space inside a component.
//   - row 2 carries a double quote, which Swift escapes when it prints a
//     String inside a collection and prints bare at the top level. Without
//     this row the escape table swiftStringQuoted implements is never
//     exercised.
//   - row 3 has a component of 70 UTF-8 bytes, well past the fifteen a small
//     String holds, so the element is heap-backed and the buffer's destroy
//     witness has real work to do for it.
//   - row 4 is NFC-accented on the way in. Foundation decomposes a file URL's
//     path, so what comes back is NFD and no Go-side expectation about the
//     bytes would be right. That is exactly why the comparator is the Swift
//     compiler and why no path/filepath expectation appears anywhere here.
var urlPathComponentRows = [][]string{
	{"/tmp/swiftgo-v1"},
	{"/usr/share/a long component name/file.txt"},
	{`/tmp/quo"te/leaf.dat`},
	{"/private/var/tmp/a-single-component-comfortably-past-the-fifteen-byte-small-string-limit/leaf.dat"},
	{"/tmp/café/naïve.txt"},
}

// stringArrayOwnershipGate is the ownership half, carried beside the generated
// package for the reason the v1url gate is: what it measures is a property of
// this getter and swiftgen cannot know it for an arbitrary module.
//
// The differential is blind to it. A leaked buffer and a released one hand Go
// the same five strings, so the value comparison cannot see the difference and
// a count is the only thing that can. Measured while this was being built: a
// loop that releases every call gets the SAME buffer word back each time,
// because the allocator reuses the storage it just freed, and a loop that
// never releases walks the word forward by exactly 0x70 per call -- a
// thirty-two byte header plus five sixteen-byte elements.
const stringArrayOwnershipGate = `package foundation

import (
	"testing"

	"github.com/tmc/swiftgo/swiftgen"
)

const gatePath = "/private/var/tmp/a-single-component-comfortably-past-the-fifteen-byte-small-string-limit/leaf.dat"

// TestV1URLPathComponentsOwnershipBalances requires the getter to leave the
// heap where it found it, against a control that deliberately leaks.
//
// The balanced direction reads the property through the generated binding,
// which copies the elements out and then releases the buffer. The leaking
// direction wraps the same word and never releases it, which is the one line
// of the generated reader this asserts is load-bearing.
func TestV1URLPathComponentsOwnershipBalances(t *testing.T) {
	requireImage(t)
	const n = 512

	u, err := lib.NewURL(gatePath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = u.Close() }()

	// Warm Foundation's own caches and the runtime's type record for
	// Array<String>, so that what the two loops below differ in is the
	// release and nothing else.
	for i := 0; i < 16; i++ {
		got, err := u.PathComponents()
		if err != nil {
			t.Fatal(err)
		}
		if len(got) < 2 {
			t.Fatalf("PathComponents() = %q, want at least the leading / and one component", got)
		}
	}

	// The balanced and recovered directions are judged on the floor over
	// eight windows of cycles/8. One window against a fixed bound measures
	// the allocator's own chunked growth as often as it measures a leak; a
	// leak is paid for in every window.
	const cycles = 2048
	if _, err := swiftgen.LiveBlocks(); err != nil {
		t.Skipf("live block count unavailable: %v", err)
	}
	failed := t.Failed()
	reads := 0
	floor, per := swiftgen.Footprint(t, cycles, func(n int) {
		for i := 0; i < n; i++ {
			if _, err := u.PathComponents(); err != nil {
				t.Fatal(err)
			}
			reads++
		}
	})
	t.Logf("balanced: %d reads, floor %d windows %v", reads, floor, per)
	if !failed && t.Failed() {
		t.Fatalf("%d PathComponents() calls left a floor of %d live blocks behind in every window %v; the buffer arrives at +1 and the getter owes exactly one release", reads, floor, per)
	}

	// The direction that moves, and the reason the one above means
	// anything: the same call with the release dropped. The words are kept
	// so nothing else can reclaim them.
	kept := make([]uintptr, 0, n)
	leakBefore, err := swiftgen.LiveBlocks()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < n; i++ {
		w, err := u.pathComponentsWordForGate()
		if err != nil {
			t.Fatal(err)
		}
		kept = append(kept, w)
	}
	leaked, err := swiftgen.LiveBlocks()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("leaked: %d reads with the release dropped moved the live block count by %d (first word %#x, last %#x)", n, leaked-leakBefore, kept[0], kept[len(kept)-1])
	if leaked-leakBefore < n {
		t.Fatalf("%d unreleased buffers moved the live block count by only %d, want at least %d; if not releasing is invisible then the balanced direction proves nothing", n, leaked-leakBefore, n)
	}
	for _, w := range kept {
		if err := lib.arrayBuilderString.Wrap(w).Release(); err != nil {
			t.Fatal(err)
		}
	}
	// Recovery is a cycle too: hold a window of raw buffers, then release
	// them. Its floor is zero.
	failed = t.Failed()
	released := 0
	floor, per = swiftgen.Footprint(t, cycles, func(n int) {
		held := make([]uintptr, 0, n)
		for i := 0; i < n; i++ {
			w, err := u.pathComponentsWordForGate()
			if err != nil {
				t.Fatal(err)
			}
			held = append(held, w)
		}
		for _, w := range held {
			if err := lib.arrayBuilderString.Wrap(w).Release(); err != nil {
				t.Fatal(err)
			}
			released++
		}
	})
	t.Logf("recovered: holding then releasing %d buffers, floor %d windows %v", released, floor, per)
	if !failed && t.Failed() {
		t.Fatalf("releasing held buffers left a floor of %d live blocks in every window %v", floor, per)
	}
}
`

// stringArrayLeakingReader is the leaking arm's call, written into the
// generated package beside the binding it copies. It is the generated getter
// with the copy-out and the release removed, so what it and PathComponents
// differ in is one release.
const stringArrayLeakingReader = `package foundation

import (
	"runtime"

	"github.com/tmc/swiftgo/swiftcall"
)

// pathComponentsWordForGate calls the same getter through the same plan and
// answers the raw buffer word without releasing it.
func (v *URL) pathComponentsWordForGate() (uintptr, error) {
	if err := v.check(nil); err != nil {
		return 0, err
	}
	result, err := planURLPathComponentsGetter.Execute(v.lib.symURLPathComponentsGetter, uintptr(v.value.Pointer()), 0, nil)
	runtime.KeepAlive(v)
	if err != nil {
		return 0, err
	}
	_ = swiftcall.ErrClosed
	return result.R1, nil
}
`

// TestV1FoundationURLPathComponents measures [Swift.String] as a result.
//
// Foundation prints
//
//	public var pathComponents: [Swift.String] { get }
//
// and it was refused as an "unsupported property type" because an Array
// element that owns a reference had not been measured inside a buffer. The
// element layout is what this settles, and it settles it twice: the generated
// differential compares five URLs' components against the same expression
// compiled by swiftc, and the calibration arms below perturb the element
// stride, the element count, the result register and the symbol and require
// each perturbation to be seen.
//
// The stride arm is the one that speaks to the refusal. Most path components
// are short, so a reader that walked the buffer at eight bytes instead of the
// value witness table's sixteen can still land on a plausible small-form
// String header on some rows; only observing that arm FAIL establishes that
// the stride is read rather than guessed.
func TestV1FoundationURLPathComponents(t *testing.T) {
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

	// Only pathComponents is admitted as a property, so the differential
	// cannot pass on the String and Bool properties that were already
	// measured: every row it compares is this getter's.
	const initIdentity = "Foundation.URL.init(fileURLWithPath: Swift.String)"
	var decls []swiftinterface.Decl
	sawInit, sawProperty := false, false
	for i := range all {
		d := &all[i]
		if d.Name == "URL" && d.Kind == swiftinterface.KindStruct {
			decls = append(decls, *d)
			continue
		}
		if d.ParentType != "URL" {
			continue
		}
		switch {
		case d.Kind == swiftinterface.KindInit && len(d.Params) == 1 && d.Params[0].Label == "fileURLWithPath":
			sawInit = true
			decls = append(decls, *d)
		case d.Kind == swiftinterface.KindVar && d.Name == "pathComponents":
			if got := strings.TrimSpace(d.Results[0]); got != "[Swift.String]" {
				t.Fatalf("URL.pathComponents is typed %q, want [Swift.String]", got)
			}
			sawProperty = true
			decls = append(decls, *d)
		}
	}
	if !sawInit {
		t.Fatal("Foundation's interface declares no URL.init(fileURLWithPath:) with one parameter")
	}
	if !sawProperty {
		t.Fatal("Foundation's interface declares no URL.pathComponents")
	}

	g := &Generator{
		Module:               "Foundation",
		Header:               testHeader("Foundation"),
		MinimumMacOS:         "26.0",
		Library:              "/System/Library/Frameworks/Foundation.framework/Foundation",
		Decls:                decls,
		Probe:                resolveAll,
		ConformingReceivers:  []string{"URL"},
		ReceiverInitializers: map[string][]string{"URL": {"fileURLWithPath"}},
		VerifySamples: &VerifySamples{
			Module: "Foundation",
			Bindings: []BindingSample{{
				Identity: initIdentity,
				Source:   "swiftgen/foundationurl_stringarray_teeth_darwin_test.go: absolute paths chosen for inline, spaced, quoted, heap-backed and decomposed components",
				StringRows: func() [][]string {
					rows := make([][]string, len(urlPathComponentRows))
					for i, r := range urlPathComponentRows {
						rows[i] = append([]string(nil), r...)
					}
					return rows
				}(),
			}},
		},
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(res.Receivers) != 1 || res.Receivers[0].TypeName != "URL" {
		t.Fatalf("generated %d receivers, want exactly URL", len(res.Receivers))
	}
	r := res.Receivers[0]
	if len(r.Properties) != 1 {
		var got []string
		for _, p := range r.Properties {
			got = append(got, p.Name+":"+p.Type)
		}
		t.Fatalf("generated properties %v, want exactly pathComponents", got)
	}
	p := r.Properties[0]
	if p.Name != "pathComponents" || p.Type != "[]string" {
		t.Fatalf("property %s has Go type %q, want pathComponents with []string", p.Name, p.Type)
	}
	// The symbol is the admission stated as a name. swiftmangle needed no
	// change for it: SaySSG is Array<String>, and the getter resolves.
	const wantGetter = "$s10Foundation3URLV14pathComponentsSaySSGvg"
	if p.Getter != wantGetter {
		t.Fatalf("pathComponents getter %s, want %s", p.Getter, wantGetter)
	}
	if p.HasSetter {
		t.Fatal("pathComponents bound a setter; an Array-of-String setter is unmeasured")
	}
	// The plan the measurement says: self as a pointer, ONE integer result
	// register. R2 held leftover garbage when this was probed, so a plan
	// declaring two would hand the reader a word Swift did not set.
	if got := p.GetterPlan.Result.Count; got != 1 {
		t.Fatalf("getter result count = %d, want 1; the Array is one word in x0 and nothing travels in x1", got)
	}

	files := make(map[string][]byte, len(res.Files))
	for name, content := range res.Files {
		files[name] = content
	}
	gen := string(files["foundation.gen.go"])
	if gen == "" {
		t.Fatal("generated package has no implementation file")
	}
	// What the element layout is read FROM, stated as generated source: the
	// Array metadata and the element's value witness table, resolved at
	// Open from the element's mangled name. A reader with a stride written
	// into it would not carry these.
	//
	// The patterns are regexps because gofmt aligns a struct field's type
	// with its neighbours, so the run of spaces inside a declaration is a
	// property of the literal around it and not of what is being asserted.
	for _, want := range []*regexp.Regexp{
		regexp.MustCompile(`swiftarray\.NewBuilder\("SS"\)`),
		regexp.MustCompile(`arrayBuilderString\s+\*swiftarray\.Builder`),
		regexp.MustCompile(`func arrayReadString\(v swiftarray\.Value\) \(\[\]string, error\)`),
		regexp.MustCompile(`sv := \*\(\*swiftstring\.String\)\(p\)`),
		regexp.MustCompile(`func swiftStringQuoted\(v string\) string`),
	} {
		if !want.MatchString(gen) {
			t.Errorf("generated implementation never writes %s", want)
		}
	}

	genTest := string(files["foundation.gen_test.go"])
	if genTest == "" {
		t.Fatal("generated package has no differential file")
	}
	cases := len(stringArrayCaseName.FindAllString(genTest, -1))
	t.Logf("differential URL.pathComponents cases: %d", cases)
	if cases != len(urlPathComponentRows) {
		t.Fatalf("differential has %d pathComponents cases, want %d", cases, len(urlPathComponentRows))
	}
	// The rows, as the Swift side spells them. A schedule that quietly
	// dropped the quoted or the long-component row would compare less than
	// this test claims.
	for _, row := range urlPathComponentRows {
		if !strings.Contains(genTest, swiftStringLiteral(row[0])) {
			t.Errorf("differential never builds a URL from %q", row[0])
		}
	}
	if !strings.Contains(genTest, "swiftArrayString(got)") {
		t.Error("the verify helper does not render the slice the way Swift prints one, so a passing row would be comparing fmt.Sprint's spelling")
	}

	files["zz_pathcomponents_leak.go"] = []byte(stringArrayLeakingReader)
	files["zz_pathcomponents_test.go"] = []byte(stringArrayOwnershipGate)
	dir := writeStringArrayPackage(t, files)

	// The null control, and it runs before any mutation is read as
	// evidence: the unmutated package must compare clean, or a red arm
	// below says nothing about what the arm perturbed.
	//
	// The differential is the oracle: it builds the URL in Swift and in Go
	// over the same five paths and requires byte equality of Swift's own
	// print of the components.
	out, err := runStringArrayChild(t, dir, "^(TestDifferential|TestV1URLPathComponentsOwnershipBalances)$")
	t.Logf("child output:\n%s", out)
	for _, marker := range []string{"[build failed]", "[setup failed]", "build constraints exclude"} {
		if strings.Contains(out, marker) {
			t.Fatalf("the generated package did not run its tests: %s", marker)
		}
	}
	for _, gate := range []string{"TestDifferential", "TestV1URLPathComponentsOwnershipBalances"} {
		if !strings.Contains(out, "=== RUN   "+gate) {
			t.Fatalf("%s never ran, so nothing was compared", gate)
		}
		if strings.Contains(out, "--- SKIP: "+gate) {
			t.Fatalf("%s skipped, and a skip is not a pass", gate)
		}
	}
	if err != nil {
		t.Fatalf("generated package failed: %v", err)
	}

	// Calibration. Each arm perturbs one thing the reader claims to have
	// measured and requires the differential to say so. An arm that passes
	// means the differential never exercised what it was about.
	for _, arm := range []struct {
		name string
		why  string
		old  string
		new  string
		// unresolved records that the mutation leaves the getter symbol
		// unresolvable, so Open fails and the child SKIPS rather than
		// comparing anything. A skip exits 0, so that arm is caught by
		// the skip and the resolver's message rather than by a failure.
		unresolved bool
	}{
		{
			name: "element stride 8 instead of the value witness table's 16",
			why:  "the element layout is what the refusal was about; a reader that walked the buffer at eight bytes interleaves each element's count word with the previous object word",
			old:  "\t\tp, err := v.Element(i)\n",
			new:  "\t\tp, err := v.Element(0)\n\t\tp = swiftarray.ElementPointer(p, i, 8)\n",
		},
		{
			name: "one element short of the buffer's own count",
			why:  "the count comes from the buffer header at +16 and nothing here tracks a length beside the word; every row has at least the leading / and one component, so dropping the last is visible on all of them",
			old:  "\tout := make([]string, n)\n",
			new:  "\tout := make([]string, n-1)\n",
		},
		{
			name: "result read from x1 instead of x0",
			why:  "the Array arrives in one register and R2 holds whatever the callee last spilled",
			old:  "v.lib.arrayBuilderString.Wrap(result.R1)",
			new:  "v.lib.arrayBuilderString.Wrap(result.R2)",
		},
		{
			name:       "getter symbol mangled for [Int] instead of [String]",
			why:        "the symbol is the admission; SaySiG is a well-formed mangling of a declaration Foundation does not have",
			old:        `pathComponentsSaySSGvg", &lib.sym`,
			new:        `pathComponentsSaySiGvg", &lib.sym`,
			unresolved: true,
		},
	} {
		mutated := clonePackageFiles(files)
		mutated["foundation.gen.go"] = []byte(mutateFileOnce(t, gen, arm.old, arm.new))
		mutDir := writeStringArrayPackage(t, mutated)
		mutOut, mutErr := runStringArrayChild(t, mutDir, "^TestDifferential$")
		for _, marker := range []string{"[build failed]", "[setup failed]", "build constraints exclude"} {
			if strings.Contains(mutOut, marker) {
				t.Errorf("%s did not build, and a build failure is not a caught mutation: %s\n%s", arm.name, marker, mutOut)
				continue
			}
		}
		if arm.unresolved {
			// The symbol, not the bytes: the mangled name the mutation
			// wrote is not exported by Foundation, so Open cannot
			// resolve it and the package refuses to call anything.
			if !strings.Contains(mutOut, "symbol not found") || !strings.Contains(mutOut, arm.new[:strings.Index(arm.new, `"`)]) {
				t.Errorf("%s left the getter resolvable, so %s was never observed:\n%s", arm.name, arm.why, mutOut)
				continue
			}
			if !strings.Contains(mutOut, "--- SKIP: TestDifferential") {
				t.Errorf("%s did not stop the differential:\n%s", arm.name, mutOut)
				continue
			}
			t.Logf("calibration %q left the symbol unresolvable as required (%s):\n%s", arm.name, arm.why, firstLines(mutOut, 6))
			continue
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
}

// runStringArrayChild runs the generated package's tests. The timeout is
// explicit: a parent go test's -timeout does not reach a child, which would
// otherwise take the 600s default whatever the parent was given.
func runStringArrayChild(t *testing.T, dir, run string) (string, error) {
	t.Helper()
	cmd := exec.Command("go", "test", "-count=1", "-v", "-run", run, "-timeout=600s", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// writeStringArrayPackage writes a generated package into a throwaway
// directory inside the module, so its imports of swiftgo's own packages
// resolve.
func writeStringArrayPackage(t *testing.T, files map[string][]byte) string {
	t.Helper()
	dir := writeTempDir(t, "v1urlstrarr")
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}
