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

// optionalInt64Members are the three Foundation.URLResourceValues properties
// typed Swift.Int64? that this measurement admits.
var optionalInt64Members = []string{
	"fileContentIdentifier",
	"volumeAvailableCapacityForImportantUsage",
	"volumeAvailableCapacityForOpportunisticUsage",
}

// optionalUint64Member is the one typed Swift.UInt64?, and it is the reason
// this test names the two halves separately rather than counting four
// properties.
//
// It refused as "property accessor is unresolved or unsupported" after the
// lowering admitted its type, which reads as a missing symbol. The framework
// exports the symbol: the assertion below is the mangled name, and it was read
// out of `dyld_info -exports` before swiftgo could produce it. What was
// missing was the mangling -- Swift.UInt64 was not in swiftmangle's stdlib
// table -- so the refusal named the wrong cause, and a test that carried
// fileIdentifier as a refusal would have preserved that wrong cause as
// evidence.
const optionalUint64Member = "fileIdentifier"

// optionalUint64Getter is the symbol the UInt64? half of this lowering turns
// on, and it is the compiler's rather than swiftgo's: it is the line
//
//	_$s10Foundation17URLResourceValuesV14fileIdentifiers6UInt64VSgvg
//
// from `dyld_info -exports` on the shipped Foundation, less the underscore
// that the export table's C linkage adds.
const optionalUint64Getter = "$s10Foundation17URLResourceValuesV14fileIdentifiers6UInt64VSgvg"

// optionalInt64Row matches one generated differential row naming the property
// whose live answer this compares. The field's alignment is gofmt's and varies
// with the literal around it, so the pattern does not depend on it.
var optionalInt64Row = regexp.MustCompile(`Name:\s+"URLResourceValues\.fileContentIdentifier"`)

// optionalInt64SomeGate is the some-path half of the measurement, carried
// beside the generated package because the generated differential cannot
// reach it.
//
// Every URLResourceValues property this landing binds answers nil on a
// default-constructed value, and a default-constructed value is the only one
// the generated package can build: URLResourceValues() is its sole
// initializer and the fields are populated by URL.resourceValues(forKeys:),
// which is refused. So the generated rows exercise the none path and the some
// path zero times, and a decoder that read the payload word wrongly would
// pass all of them. That is not a flaw in the rows; it is what a nil answer
// can prove.
//
// This gate supplies the other half by measuring the bytes directly. swiftc
// writes an Int64? and a UInt64? of its own into memory and prints them; the
// generated decoder reads the same two fields out of those bytes. The payload
// arm below is red only because of this gate, which is the whole reason it is
// carried.
const optionalInt64SomeGate = `package foundation

import (
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// optionalProbe is the Swift half. It prints Int64?'s and UInt64?'s own
// layout and then the raw bytes of five values, so the Go side below reads
// the payload and the tag out of storage Swift wrote rather than out of
// registers this package filled in.
const optionalProbe = ` + "`" + `
func swiftgoHex<T>(_ v: T) -> String {
    var x = v
    return withUnsafeBytes(of: &x) { bytes in
        bytes.map { byte -> String in
            let d = String(byte, radix: 16)
            return byte < 16 ? "0" + d : d
        }.joined()
    }
}

print(MemoryLayout<Int64?>.size, MemoryLayout<Int64?>.stride, MemoryLayout<Int64?>.alignment)
print(MemoryLayout<UInt64?>.size, MemoryLayout<UInt64?>.stride, MemoryLayout<UInt64?>.alignment)
let i64some: Int64? = 7
let i64neg: Int64? = -1
let i64none: Int64? = nil
let u64max: UInt64? = UInt64.max
let u64none: UInt64? = nil
print(swiftgoHex(i64some))
print(swiftgoHex(i64neg))
print(swiftgoHex(i64none))
print(swiftgoHex(u64max))
print(swiftgoHex(u64none))
` + "`" + `

// TestV1OptionalInt64DecodesSwiftWrittenBytes measures the some path of the
// Int64? and UInt64? lowering against bytes Swift wrote.
//
// The generated differential compares the none path only, because every
// property this binds is nil on a default-constructed URLResourceValues. This
// reads the payload too: it compiles a Swift program that stores five
// optionals and prints their bytes, then hands the first word and the tag
// byte to the same decoder the generated getters call.
func TestV1OptionalInt64DecodesSwiftWrittenBytes(t *testing.T) {
	swiftc, err := exec.LookPath("swiftc")
	if err != nil {
		t.Skipf("swiftc not installed")
	}
	dir := t.TempDir()
	prog := filepath.Join(dir, "main.swift")
	if err := os.WriteFile(prog, []byte(optionalProbe), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "probe")
	build := exec.Command(swiftc, "-O", "-o", bin, prog)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("swiftc: %v\n%s", err, out)
	}
	out, err := exec.Command(bin).CombinedOutput()
	if err != nil {
		t.Fatalf("run probe: %v\n%s", err, out)
	}
	lines := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	if len(lines) != 7 {
		t.Fatalf("probe printed %d lines, want 7:\n%s", len(lines), out)
	}
	t.Logf("Int64? size/stride/align = %s", lines[0])
	t.Logf("UInt64? size/stride/align = %s", lines[1])

	// The placement the lowering is derived from, restated as the
	// compiler's own numbers. A payload that filled fewer than eight
	// bytes would pack its tag inside the word instead, which is a
	// different decoder; this is the assertion that says the SDK still
	// agrees with the one that was written.
	for i, want := range []string{"9 16 8", "9 16 8"} {
		if lines[i] != want {
			t.Fatalf("line %d = %q, want %q; the tag is no longer a ninth byte and OptionalInt64FromTag reads the wrong field", i, lines[i], want)
		}
	}

	// word reads the little-endian payload and the tag byte out of the
	// nine bytes Swift stored.
	word := func(t *testing.T, s string) (uintptr, uintptr) {
		t.Helper()
		b, err := hex.DecodeString(s)
		if err != nil {
			t.Fatalf("probe line %q is not hex: %v", s, err)
		}
		if len(b) != 9 {
			t.Fatalf("probe wrote %d bytes for a nine-byte optional: %q", len(b), s)
		}
		var lo uint64
		for i := 7; i >= 0; i-- {
			lo = lo<<8 | uint64(b[i])
		}
		return uintptr(lo), uintptr(b[8])
	}

	lo, tag := word(t, lines[2])
	if got := OptionalInt64FromTag(lo, tag); !got.Some || got.Value != 7 {
		t.Errorf("Int64?(7) decoded as %v, want Optional(7); payload word %#x tag %#x", got, lo, tag)
	}
	lo, tag = word(t, lines[3])
	if got := OptionalInt64FromTag(lo, tag); !got.Some || got.Value != -1 {
		t.Errorf("Int64?(-1) decoded as %v, want Optional(-1); a payload that fills every bit of its word leaves no spare bit for the tag, which is why the tag is a byte of its own", got)
	}
	lo, tag = word(t, lines[4])
	if got := OptionalInt64FromTag(lo, tag); got.Some {
		t.Errorf("Int64?(nil) decoded as %v, want nil; the tag byte was %#x", got, tag)
	}
	lo, tag = word(t, lines[5])
	want, err := strconv.ParseUint("18446744073709551615", 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	if got := OptionalUint64FromTag(lo, tag); !got.Some || got.Value != want {
		t.Errorf("UInt64?(max) decoded as %v, want Optional(%d); the unsigned pair shares Int64?'s placement and the widest unsigned payload is where a signed read would show", got, want)
	}
	lo, tag = word(t, lines[6])
	if got := OptionalUint64FromTag(lo, tag); got.Some {
		t.Errorf("UInt64?(nil) decoded as %v, want nil; the tag byte was %#x", got, tag)
	}
}
`

// TestV1FoundationURLResourceValuesOptionalInt64 measures Swift.Int64? and
// Swift.UInt64? as a property result.
//
// Foundation prints
//
//	public var fileContentIdentifier: Swift.Int64? { get }
//
// and it was refused as an "unsupported property type": the optional shape
// had a measured tag placement for a spare-bit payload and for Int, and
// nothing had measured that Int64 and UInt64 share Int's. MemoryLayout says
// they do -- size 9, stride 16, align 8, the tag a ninth byte reading 1 for
// .none -- and this test is that measurement carried as a test rather than as
// a claim in a comment.
//
// It settles the lowering twice, because the two halves prove different
// things. The generated differential compares the live answers of the four
// properties this admits against the same expressions compiled by swiftc; all
// four are nil on a default-constructed URLResourceValues, so what it
// establishes is the none path and the register the tag arrives in. The
// carried gate compiles Swift optionals of its own and hands their bytes to
// the same decoder, which is the only thing here that reads a payload.
//
// The calibration arms then perturb each thing claimed and require it to be
// seen, and the payload arm is the one that justifies carrying the gate: it is
// green under the differential and red under the gate, which is exactly the
// shape of the blind spot a nil-only comparison has.
func TestV1FoundationURLResourceValuesOptionalInt64(t *testing.T) {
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

	// Only the four optional-integer properties are admitted, so no row
	// the differential compares belongs to a member measured earlier. The
	// struct's sole initializer takes no arguments, which is why no
	// ReceiverInitializers entry disambiguates it.
	want := make(map[string]string, len(optionalInt64Members)+1)
	for _, name := range optionalInt64Members {
		want[name] = "Swift.Int64?"
	}
	want[optionalUint64Member] = "Swift.UInt64?"

	var decls []swiftinterface.Decl
	seen := map[string]bool{}
	sawInit := false
	for i := range all {
		d := &all[i]
		if d.Name == "URLResourceValues" && d.Kind == swiftinterface.KindStruct {
			decls = append(decls, *d)
			continue
		}
		if d.ParentType != "URLResourceValues" {
			continue
		}
		switch {
		case d.Kind == swiftinterface.KindInit && len(d.Params) == 0:
			sawInit = true
			decls = append(decls, *d)
		case d.Kind == swiftinterface.KindVar && want[d.Name] != "":
			if got := strings.TrimSpace(d.Results[0]); got != want[d.Name] {
				t.Fatalf("URLResourceValues.%s is typed %q, want %q", d.Name, got, want[d.Name])
			}
			seen[d.Name] = true
			decls = append(decls, *d)
		}
	}
	if !sawInit {
		t.Fatal("Foundation's interface declares no URLResourceValues.init() taking no arguments")
	}
	for name := range want {
		if !seen[name] {
			t.Fatalf("Foundation's interface declares no URLResourceValues.%s", name)
		}
	}

	g := &Generator{
		Module:              "Foundation",
		Header:              testHeader("Foundation"),
		MinimumMacOS:        "26.0",
		Library:             "/System/Library/Frameworks/Foundation.framework/Foundation",
		Decls:               decls,
		Probe:               resolveAll,
		ConformingReceivers: []string{"URLResourceValues"},
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(res.Receivers) != 1 || res.Receivers[0].TypeName != "URLResourceValues" {
		t.Fatalf("generated %d receivers, want exactly URLResourceValues", len(res.Receivers))
	}
	r := res.Receivers[0]

	bound := map[string]*PropertyBinding{}
	for i := range r.Properties {
		bound[r.Properties[i].Name] = &r.Properties[i]
	}
	if len(bound) != len(want) {
		var got []string
		for _, p := range r.Properties {
			got = append(got, p.Name+":"+p.Type)
		}
		t.Fatalf("generated properties %v, want the three Int64? answers and the one UInt64?", got)
	}
	for name := range want {
		p := bound[name]
		if p == nil {
			var refused string
			for _, x := range res.Refused {
				if x.Name == name {
					refused = x.Reason
				}
			}
			t.Fatalf("URLResourceValues.%s did not bind: %s", name, refused)
		}
		lowering := "OptionalInt64"
		if name == optionalUint64Member {
			lowering = "OptionalUint64"
		}
		if p.Type != lowering {
			t.Errorf("%s binds as %q, want %s", name, p.Type, lowering)
		}
		if p.HasSetter {
			t.Errorf("%s bound a setter; an optional PARAMETER has no measured placement and the setter stays refused", name)
		}
		// Two integer result registers: the payload fills its word, so
		// the tag cannot ride inside it and travels in the second.
		if got := p.GetterPlan.Result.Count; got != 2 {
			t.Errorf("%s getter result count = %d, want 2", name, got)
		}
	}
	// The symbol is the admission stated as a name. swiftmangle needed no
	// change for it: s5Int64VSg is Int64?, and the getter resolves.
	const wantGetter = "$s10Foundation17URLResourceValuesV21fileContentIdentifiers5Int64VSgvg"
	if got := bound["fileContentIdentifier"].Getter; got != wantGetter {
		t.Fatalf("fileContentIdentifier getter %s, want %s", got, wantGetter)
	}

	// The UInt64? half, stated as the compiler's own symbol. This is the
	// assertion that would have caught the wrong reading: before
	// swiftmangle could spell Swift.UInt64 the generator produced no
	// symbol here at all and refused the accessor, which named the
	// framework rather than swiftgo.
	if got := bound[optionalUint64Member].Getter; got != optionalUint64Getter {
		t.Fatalf("%s getter %s, want %s", optionalUint64Member, got, optionalUint64Getter)
	}

	files := make(map[string][]byte, len(res.Files))
	for name, content := range res.Files {
		files[name] = content
	}
	gen := string(files["foundation.gen.go"])
	if gen == "" {
		t.Fatal("generated package has no implementation file")
	}
	// What the decoder is, stated as generated source. Both types are
	// declared even though only one has a live member, because the
	// unsigned half is what the carried gate reads.
	for _, want := range []*regexp.Regexp{
		regexp.MustCompile(`type OptionalInt64 struct`),
		regexp.MustCompile(`type OptionalUint64 struct`),
		regexp.MustCompile(`func OptionalInt64FromTag\(lo, tag uintptr\) OptionalInt64`),
		regexp.MustCompile(`func OptionalUint64FromTag\(lo, tag uintptr\) OptionalUint64`),
		regexp.MustCompile(`return OptionalInt64FromTag\(result\.R1, result\.R2\), nil`),
	} {
		if !want.MatchString(gen) {
			t.Errorf("generated implementation never writes %s", want)
		}
	}

	genTest := string(files["foundation.gen_test.go"])
	if genTest == "" {
		t.Fatal("generated package has no differential file")
	}
	rows := len(optionalInt64Row.FindAllString(genTest, -1))
	t.Logf("differential URLResourceValues.fileContentIdentifier rows: %d", rows)
	if rows == 0 {
		t.Fatal("the differential has no fileContentIdentifier row, so it compares nothing about this getter")
	}
	if !strings.Contains(genTest, "URLResourceValues().fileContentIdentifier") {
		t.Fatal("no Swift expression reads fileContentIdentifier, so the oracle computes something else")
	}

	files["zz_optionalint64_test.go"] = []byte(optionalInt64SomeGate)
	dir := writeOptionalInt64Package(t, files)

	// The null control, run before any mutation is read as evidence: the
	// unmutated package must compare clean through both halves, or a red
	// arm below says nothing about what the arm perturbed.
	const bothGates = "^(TestDifferential|TestV1OptionalInt64DecodesSwiftWrittenBytes)$"
	out, err := runOptionalInt64Child(t, dir, bothGates)
	t.Logf("child output:\n%s", firstLines(out, 40))
	for _, marker := range []string{"[build failed]", "[setup failed]", "build constraints exclude"} {
		if strings.Contains(out, marker) {
			t.Fatalf("the generated package did not run its tests: %s", marker)
		}
	}
	for _, gate := range []string{"TestDifferential", "TestV1OptionalInt64DecodesSwiftWrittenBytes"} {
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

	// Calibration. Each arm perturbs one thing this claims to have
	// measured; `gates` names the half that must see it.
	//
	// One perturbation is deliberately NOT here. Decoding a tag of 1 as a
	// some-zero -- rewriting OptionalInt64FromTag's none return -- is
	// already a gated tooth: TestB3aEnumMutationTeeth carries it as
	// "tag-word none decoded as a zero payload" over the same generated
	// type. Repeating it would give one measurement two names in the
	// manifest, and the manifest reddens on a shared anchor for exactly
	// that reason. The none path of THESE getters is still calibrated
	// here, by the register arm below: every live row it fails is nil.
	//
	// The payload arm is the reason the some-path gate exists: under the
	// differential alone it is GREEN, because every live answer is nil and
	// a wrong payload is never read. An arm that can only be caught by one
	// half is the strongest statement available about why that half is
	// carried, so it is run against both and required to differ.
	for _, arm := range []struct {
		name  string
		why   string
		gates string
		old   string
		new   string
		// green names a half that must PASS the mutation, which is how
		// the blind spot is stated as a measurement rather than as a
		// caveat in a comment.
		green string
		// unresolved records that the mutation leaves the getter symbol
		// unresolvable, so Open fails and the child SKIPS rather than
		// comparing anything. A skip exits 0, so that arm is caught by
		// the skip and the resolver's message rather than by a failure.
		unresolved bool
	}{
		{
			// Anchored on the unsigned getter because it is the one
			// member of the four whose call site is unique in the
			// file; the three Int64? getters emit the same line.
			name:  "optional payload and tag registers swapped",
			why:   "the payload arrives in the first integer result register and the tag in the second; reading them the other way round makes the tag byte the payload and the payload the tag",
			gates: "^TestDifferential$",
			old:   "return OptionalUint64FromTag(result.R1, result.R2), nil",
			new:   "return OptionalUint64FromTag(result.R2, result.R1), nil",
		},
		{
			name:  "payload word off by one",
			why:   "the payload is the whole first word; every live answer this package can build is nil, so only bytes Swift wrote itself can show a payload misread",
			gates: "^TestV1OptionalInt64DecodesSwiftWrittenBytes$",
			green: "^TestDifferential$",
			old:   "return OptionalInt64{Value: int64(lo), Some: true}",
			new:   "return OptionalInt64{Value: int64(lo) + 1, Some: true}",
		},
		{
			name:  "unsigned payload truncated to 32 bits",
			why:   "the unsigned half has a live member, fileIdentifier, but its live answer is nil like every other; truncation is invisible until a payload wider than 32 bits is decoded, which only the gate supplies",
			gates: "^TestV1OptionalInt64DecodesSwiftWrittenBytes$",
			green: "^TestDifferential$",
			old:   "return OptionalUint64{Value: uint64(lo), Some: true}",
			new:   "return OptionalUint64{Value: uint64(uint32(lo)), Some: true}",
		},
		{
			name:       "getter symbol mangled for Int32? instead of Int64?",
			why:        "the symbol is the admission; s5Int32VSg is a well-formed mangling of a declaration Foundation does not have",
			gates:      "^TestDifferential$",
			old:        `fileContentIdentifiers5Int64VSgvg", &lib.sym`,
			new:        `fileContentIdentifiers5Int32VSgvg", &lib.sym`,
			unresolved: true,
		},
	} {
		mutated := clonePackageFiles(files)
		mutated["foundation.gen.go"] = []byte(mutateFileOnce(t, gen, arm.old, arm.new))
		mutDir := writeOptionalInt64Package(t, mutated)
		mutOut, mutErr := runOptionalInt64Child(t, mutDir, arm.gates)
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
			if !strings.Contains(mutOut, "symbol not found") {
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
		if !strings.Contains(mutOut, "=== RUN   ") {
			t.Errorf("%s never reached a gate, so nothing was compared:\n%s", arm.name, mutOut)
			continue
		}
		if mutErr == nil {
			t.Errorf("%s did not fail %s, so %s was never observed:\n%s", arm.name, arm.gates, arm.why, mutOut)
			continue
		}
		t.Logf("calibration %q failed %s as required (%s):\n%s", arm.name, arm.gates, arm.why, firstLines(mutOut, 14))

		if arm.green == "" {
			continue
		}
		greenOut, greenErr := runOptionalInt64Child(t, mutDir, arm.green)
		if !strings.Contains(greenOut, "=== RUN   ") {
			t.Errorf("%s: %s never ran, so its blindness is unmeasured:\n%s", arm.name, arm.green, greenOut)
			continue
		}
		if greenErr != nil {
			t.Errorf("%s: %s caught the mutation after all, so the some-path gate is not what catches it:\n%s", arm.name, arm.green, firstLines(greenOut, 14))
			continue
		}
		t.Logf("calibration %q passed %s as required: a nil-only comparison cannot see a payload misread", arm.name, arm.green)
	}
}

// runOptionalInt64Child runs the generated package's tests. The timeout is
// explicit: a parent go test's -timeout does not reach a child, which would
// otherwise take the 600s default whatever the parent was given.
func runOptionalInt64Child(t *testing.T, dir, run string) (string, error) {
	t.Helper()
	cmd := exec.Command("go", "test", "-count=1", "-v", "-run", run, "-timeout=600s", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// writeOptionalInt64Package writes a generated package into a throwaway
// directory inside the module, so its imports of swiftgo's own packages
// resolve.
func writeOptionalInt64Package(t *testing.T, files map[string][]byte) string {
	t.Helper()
	// The prefix is NOT carried in
	// internal/treecopy.TestdataScratchPrefixes, and that is the list's
	// rule rather than an omission: its gate requires every entry to be
	// created by a literal os.MkdirTemp("testdata", ...) call, and this one
	// reaches MkdirTemp through writeTempDir. Adding it reddens that gate,
	// measured. The directories the writeTempDir tests create are
	// therefore not pruned by treecopy.Scratch, which is the same footing
	// v1urlstrarr and v1urlfailablegen already stand on.
	dir := writeTempDir(t, "v1urloptint64")
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}
