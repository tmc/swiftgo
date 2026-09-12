//go:build darwin && arm64 && swiftgenmutation

package swiftgen

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// TestFoundationURLSetResourceValues measures the one shape this slice added:
// a RESILIENT STRUCT OF THIS MODULE PASSED BY ADDRESS to a mutating throwing
// method of a value chain, together with the Optional<Bool> property setter
// that lets a differential name what the argument holds.
//
// Foundation.URL.setResourceValues(_:) was refused by three independent
// clauses before this: addReceiverMember kept a throwing mutating method out
// of the group, valueChainMethodBinding refused a throwing method again, and
// valueChainParamType answered for integer words only. Its parameter type had
// no settable property either, so the value a differential passes would have
// been the default-constructed one, which is the value a SKIPPED call also
// leaves behind.
//
// What is compared is not a layout claim and not "it did not crash". Both
// sides construct a URLResourceValues, set isHidden on it, apply it to a file
// each side creates itself, and print what the KERNEL then says about that
// file — st_flags & UF_HIDDEN, read with stat on the Go side and with stat on
// the Swift side. Eight observables:
//
//  0. isHidden read back out of the value before the call: the half that
//     satisfies resilientParamShape's rule, that a differential must be
//     able to name what it passed;
//  1. whether setResourceValues reported an error on a file that exists;
//  2. the hidden bit of that file afterwards;
//  3. isHidden read back out of the SAME value after the call: the argument
//     is @in_guaranteed, so it is still the caller's and still holds what
//     the caller put in it;
//  4. isHidden read back out of a second value whose isHidden is nil;
//  5. whether applying that second value reported an error;
//  6. the hidden bit of a file that was ALREADY hidden after applying it —
//     .none must leave the bit alone, which is what distinguishes the
//     measured 2 from a 0;
//  7. whether a path that does not exist threw, the only observable that
//     reads x21.
//
// The by-address claim is pinned by arm F, which keeps the word a valid
// address of a live URLResourceValues and changes only WHICH one: the callee
// dereferences it, does not trap, reads the .none that box holds, and the
// file does not become hidden. An arm that hands the callee a number to
// dereference is arm G, and it is a diagnostic rather than evidence, because
// mutation_child_test.go scores a trap UNSCREENED.
func TestFoundationURLSetResourceValues(t *testing.T) {
	sdkOut, err := exec.Command("xcrun", "--show-sdk-path").Output()
	if err != nil {
		t.Fatal(err)
	}
	sdk := strings.TrimSpace(string(sdkOut))
	iface := filepath.Join(sdk, "System/Library/Frameworks/Foundation.framework/Modules/Foundation.swiftmodule/arm64e-apple-macos.swiftinterface")
	dylib := "/System/Library/Frameworks/Foundation.framework/Foundation"

	parsed, err := swiftinterface.ParseModuleFile(iface, "Foundation")
	if err != nil {
		t.Fatal(err)
	}
	for i := range parsed.Decls {
		parsed.Decls[i].Module = "Foundation"
		swiftinterface.Classify(&parsed.Decls[i], 0)
	}
	probe, err := ProbeImage(dylib)
	if err != nil {
		t.Fatal(err)
	}
	req, _ := RequirementsFor("Foundation", "arm64e")
	g := Generator{
		Module: "Foundation", Library: dylib, Interface: iface,
		Header: parsed.Header, MinimumMacOS: "26.0",
		Decls: parsed.Decls, Protocols: parsed.Protocols, Typealiases: parsed.Typealiases,
		Probe: probe, Require: &req,
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatalf("generator failed: %v", err)
	}

	tmpdir := t.TempDir()
	if dir := os.Getenv("SWIFTGO_URLRESOURCEVALUES_EVIDENCE_DIR"); dir != "" {
		tmpdir, err = os.MkdirTemp(dir, "urlresourcevalues-")
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("retained evidence: %s", tmpdir)
	}
	genDir := filepath.Join(tmpdir, "foundationgen")
	if err := os.MkdirAll(genDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range res.Files {
		if err := os.WriteFile(filepath.Join(genDir, name), content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	genGoPath := filepath.Join(genDir, "foundation.gen.go")
	original, err := os.ReadFile(genGoPath)
	if err != nil {
		t.Fatal(err)
	}
	orig := string(original)

	// The binding this test exists for has to be in the file before any
	// arm runs. A -run that matches a test whose subject was never
	// generated reports PASS on an empty comparison.
	for _, want := range []string{
		"func (v *URL) SetResourceValues(a0 *URLResourceValues) error {",
		"func (v *URLResourceValues) SetIsHidden(x OptionalBool) error {",
		"planURLSetResourceValues = swiftcall.Plan{",
	} {
		if strings.Count(orig, want) != 1 {
			t.Fatalf("generated Foundation does not declare %q exactly once", want)
		}
	}

	cwd, _ := os.Getwd()
	root := filepath.Clean(filepath.Join(cwd, ".."))
	goMod := fmt.Sprintf("module foundationgen\n\ngo 1.25.0\n\nrequire (\n\tgithub.com/ebitengine/purego v0.10.2 // indirect\n\tgithub.com/tmc/swiftgo v0.0.0\n)\n\nreplace github.com/tmc/swiftgo => %s\n", root)
	if err := os.WriteFile(filepath.Join(genDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}

	// Each side works in a directory of its own and creates its own files,
	// so neither observes state the other produced.
	swiftDir := filepath.Join(tmpdir, "swift")
	goDir := filepath.Join(tmpdir, "go")
	for _, dir := range []string{swiftDir, goDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	want := urlResourceValuesOracle(t, tmpdir, swiftDir)
	if len(want) != 8 {
		t.Fatalf("swift oracle printed %d lines, want 8:\n%s", len(want), strings.Join(want, "\n"))
	}
	if want[0] != "Optional(true)" || want[2] != "true" || want[3] != "Optional(true)" ||
		want[4] != "nil" || want[6] != "true" || want[7] != "threw" {
		t.Fatalf("swift oracle did not observe the effect this test compares:\n%s", strings.Join(want, "\n"))
	}
	wantJSON, err := json.Marshal(struct {
		Dir  string   `json:"dir"`
		Want []string `json:"want"`
	}{goDir, want})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(genDir, "urlresourcevalues.json"), wantJSON, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(genDir, "urlresourcevalues_test.go"), []byte(urlResourceValuesChildTest), 0o644); err != nil {
		t.Fatal(err)
	}

	runIndex := 0
	run := func(test string) ([]byte, error) {
		runIndex++
		caller, err := os.ReadFile(genGoPath)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(tmpdir, fmt.Sprintf("child-%02d.go", runIndex)), caller, 0o644); err != nil {
			t.Fatal(err)
		}
		// Every arm starts from an empty directory, so a file one arm
		// hid cannot be what the next arm observes.
		if err := os.RemoveAll(goDir); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(goDir, 0o755); err != nil {
			t.Fatal(err)
		}
		bin := filepath.Join(tmpdir, fmt.Sprintf("child-%02d.test", runIndex))
		build := exec.Command("go", "test", "-mod=mod", "-c", "-o", bin, ".")
		build.Dir = genDir
		build.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
		out, runErr := build.CombinedOutput()
		if runErr == nil {
			// The child's timeout is its own: the parent's does not
			// reach it, and its default is 600s.
			cmd := exec.Command("go", "tool", "test2json", "-t", "-p", "foundationgen", bin,
				"-test.v=test2json", "-test.count=1", "-test.timeout=2m", "-test.run=^"+test+"$")
			cmd.Dir = genDir
			out, runErr = cmd.CombinedOutput()
		}
		for suffix, data := range map[string][]byte{"jsonl": out, "exit": []byte(fmt.Sprintln(runErr))} {
			if err := os.WriteFile(filepath.Join(tmpdir, fmt.Sprintf("child-%02d.%s", runIndex, suffix)), data, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return out, runErr
	}

	const test = "TestURLResourceValues"
	const work = "URLResourceValues work: comparisons=8 cleanup=5"
	if out, err := run(test); mutationChildOutcome(out, err, test, work) != "PASS" {
		t.Fatalf("fixed arm failed: %v\n%s", err, out)
	}
	t.Logf("GREEN arm passed: the Go binding and the swift oracle agree on all eight observables:\n%s", strings.Join(want, "\n"))

	const setResourceValues = "func (v *URL) SetResourceValues(a0 *URLResourceValues) error {"
	const setIsHidden = "func (v *URLResourceValues) SetIsHidden(x OptionalBool) error {"
	arms := []struct {
		name    string
		want    string
		mutated string
	}{
		{
			// The call is the whole mechanism. Without this arm
			// every other observation could be the filesystem's.
			"A: the setResourceValues call is skipped", "SEMANTIC-FAIL",
			mutateGenFunc(t, orig, setResourceValues,
				"\tresult, err := planURLSetResourceValues.Execute(v.lib.symURLSetResourceValues, uintptr(v.value.Pointer()), 0, args)\n",
				"\tvar result swiftcall.Result\n\tvar err error\n\t_ = args\n"),
		},
		{
			// 1 and 0 swapped. The measured encoding is the claim;
			// this is the arm that makes it one.
			"B: the isHidden setter word is inverted", "SEMANTIC-FAIL",
			mutateGenFunc(t, orig, setIsHidden,
				"\t\tword = 0\n\t\tif x.Value {\n\t\t\tword = 1\n\t\t}\n",
				"\t\tword = 1\n\t\tif x.Value {\n\t\t\tword = 0\n\t\t}\n"),
		},
		{
			// .none as 0 instead of 2. A 0 is Optional(false),
			// which CLEARS a hidden bit the measured 2 leaves.
			"C: nil is encoded as 0 instead of 2", "SEMANTIC-FAIL",
			mutateGenFunc(t, orig, setIsHidden,
				"\tword := uintptr(2)\n",
				"\tword := uintptr(0)\n"),
		},
		{
			// x21 is not zeroed and never read, so the throw is
			// invisible and the nonexistent path reports success.
			"D: the error register is not spent", "SEMANTIC-FAIL",
			mutateGenDecl(t, orig, "var planURLSetResourceValues = swiftcall.Plan{",
				"\tThrows: true,\n", "\tThrows: false,\n"),
		},
		{
			// @in_guaranteed: the callee consumed nothing, so this
			// caller's own destroy is the only one and the emitter
			// must not add another.
			"E: the argument is released by the binding", "SEMANTIC-FAIL",
			mutateGenFunc(t, orig, setResourceValues,
				"\truntime.KeepAlive(a0)\n",
				"\truntime.KeepAlive(a0)\n\t_ = a0.Close()\n"),
		},
		{
			// The by-address arm, and the one that is evidence: the
			// word is still the address of a LIVE, correctly
			// constructed URLResourceValues box, just not a0's. So
			// the callee dereferences something valid, does not
			// crash, and reads the isHidden that box holds, which
			// is .none. The file does not become hidden.
			//
			// That is what pins the word to a0's OWN storage. An
			// arm that hands the callee a number to dereference
			// only proves it dereferences something.
			"F: the address is a different value's storage", "SEMANTIC-FAIL",
			mutateGenFunc(t, orig, setResourceValues,
				"\targs = append(args, swiftcall.Int(uintptr(a0.value.Pointer())))\n",
				"\tother, oerr := v.lib.NewURLResourceValues()\n\tif oerr != nil {\n\t\treturn oerr\n\t}\n\tdefer other.Close()\n\targs = append(args, swiftcall.Int(uintptr(other.value.Pointer())))\n"),
		},
		{
			// A diagnostic and not evidence, kept because the
			// classifier's own rule is worth showing: reading the
			// first word AT the box's address and passing that
			// hands the callee a number to dereference, which
			// traps, and mutation_child_test.go scores a trap
			// UNSCREENED rather than as a failure.
			"G: the argument travels by value instead of by address", "UNSCREENED",
			mutateGenFunc(t, orig, setResourceValues,
				"swiftcall.Int(uintptr(a0.value.Pointer()))",
				"swiftcall.Int(*(*uintptr)(unsafe.Pointer(a0.value.Pointer())))"),
		},
		{"build failure", "UNSCREENED", orig + "\ninvalid Go syntax\n"},
		{"init panic", "UNSCREENED", orig + "\nfunc init() { panic(\"setResourceValues control\") }\n"},
		{"null", "PASS", orig},
	}
	for _, arm := range arms {
		if err := os.WriteFile(genGoPath, []byte(arm.mutated), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := run(test)
		got := mutationChildOutcome(out, err, test, work)
		if got != arm.want {
			t.Fatalf("arm %s: got %s, want %s: %v\n%s", arm.name, got, arm.want, err, out)
		}
		t.Logf("arm %s: %s", arm.name, got)
	}
	if err := os.WriteFile(genGoPath, original, 0o644); err != nil {
		t.Fatal(err)
	}
}

// mutateGenDecl is [mutateGenFunc] for a generated top-level var: the
// declaration runs from its header to the first line that is a bare closing
// brace, which is where gofmt puts the end of a composite literal.
func mutateGenDecl(t *testing.T, src, header, old, new string) string {
	t.Helper()
	start := strings.Index(src, header)
	if start < 0 || strings.Contains(src[start+len(header):], header) {
		t.Fatalf("generated code does not declare %q exactly once", header)
	}
	rel := strings.Index(src[start:], "\n}\n")
	if rel < 0 {
		t.Fatalf("%s: no closing brace", header)
	}
	end := start + rel + len("\n}\n")
	body := src[start:end]
	if n := strings.Count(body, old); n != 1 {
		t.Fatalf("%s: %q appears %d times, want 1", header, old, n)
	}
	return src[:start] + strings.Replace(body, old, new, 1) + src[end:]
}

// urlResourceValuesOracle compiles the Swift side with swiftc -O and returns
// the eight lines it printed. It creates its own files in its own directory
// and reads the hidden bit with stat, so nothing it prints came from
// Foundation's own resource-value cache.
func urlResourceValuesOracle(t *testing.T, dir, work string) []string {
	t.Helper()
	const src = `import Foundation

func hiddenBit(_ path: String) -> Bool {
  var st = stat()
  if stat(path, &st) != 0 { return false }
  return (st.st_flags & UInt32(UF_HIDDEN)) != 0
}

func report(_ body: () throws -> Void) {
  do { try body(); print("no-error") } catch { print("threw") }
}

let dir = CommandLine.arguments[1]
let plain = dir + "/plain.txt"
let alreadyHidden = dir + "/hidden.txt"
FileManager.default.createFile(atPath: plain, contents: Data())
FileManager.default.createFile(atPath: alreadyHidden, contents: Data())
_ = chflags(alreadyHidden, UInt32(UF_HIDDEN))

var v = URLResourceValues()
v.isHidden = true
print(String(describing: v.isHidden))
var u = URL(fileURLWithPath: plain)
report { try u.setResourceValues(v) }
print(hiddenBit(plain))
print(String(describing: v.isHidden))

var none = URLResourceValues()
none.isHidden = nil
print(String(describing: none.isHidden))
var h = URL(fileURLWithPath: alreadyHidden)
report { try h.setResourceValues(none) }
print(hiddenBit(alreadyHidden))

var missing = URL(fileURLWithPath: dir + "/no/such/file.txt")
report { try missing.setResourceValues(v) }
`
	srcPath := filepath.Join(dir, "urlresourcevalues_oracle.swift")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "urlresourcevalues_oracle")
	build := exec.Command("swiftc", "-O", "-o", bin, srcPath)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("swiftc oracle: %v\n%s", err, out)
	}
	out, err := exec.Command(bin, work).CombinedOutput()
	if err != nil {
		t.Fatalf("oracle: %v\n%s", err, out)
	}
	return strings.Split(strings.TrimRight(string(out), "\n"), "\n")
}

// urlResourceValuesChildTest is the Go side of the differential. It runs
// inside the generated package, creates its own files, and reads the hidden
// bit with the same stat the oracle reads.
//
// A cleanup failure is reported as a comparison and not counted, because one
// arm releases the argument the binding does not own: the work marker has to
// stay "comparisons=8 cleanup=5" through that arm so mutationChildOutcome
// scores it a semantic failure rather than incomplete work.
const urlResourceValuesChildTest = `package foundation

import (
	"encoding/json"
	"os"
	"syscall"
	"testing"
)

func TestURLResourceValues(t *testing.T) {
	requireImage(t)
	data, err := os.ReadFile("urlresourcevalues.json")
	if err != nil {
		t.Fatal(err)
	}
	var w struct {
		Dir  string   ` + "`json:\"dir\"`" + `
		Want []string ` + "`json:\"want\"`" + `
	}
	if err := json.Unmarshal(data, &w); err != nil {
		t.Fatal(err)
	}
	if len(w.Want) != 8 {
		t.Fatalf("oracle printed %d lines, want 8", len(w.Want))
	}
	comparisons, cleanup := 0, 0
	check := func(i int, name, got string) {
		t.Helper()
		comparisons++
		if got != w.Want[i] {
			t.Errorf("semantic mismatch: %s = %q, swift oracle printed %q", name, got, w.Want[i])
		}
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	hiddenBit := func(path string) string {
		var st syscall.Stat_t
		if err := syscall.Stat(path, &st); err != nil {
			return "stat: " + err.Error()
		}
		if st.Flags&0x8000 != 0 {
			return "true"
		}
		return "false"
	}
	report := func(err error) string {
		if err != nil {
			return "threw"
		}
		return "no-error"
	}
	isHidden := func(v *URLResourceValues) string {
		b, err := v.IsHidden()
		if err != nil {
			return "error: " + err.Error()
		}
		return b.String()
	}

	plain := w.Dir + "/plain.txt"
	alreadyHidden := w.Dir + "/hidden.txt"
	must(os.WriteFile(plain, nil, 0o644))
	must(os.WriteFile(alreadyHidden, nil, 0o644))
	must(syscall.Chflags(alreadyHidden, 0x8000))
	if hiddenBit(alreadyHidden) != "true" {
		t.Fatalf("setup: %s is not hidden before the call", alreadyHidden)
	}

	v, err := lib.NewURLResourceValues()
	must(err)
	must(v.SetIsHidden(OptionalBool{Value: true, Some: true}))
	check(0, "URLResourceValues().isHidden after setting true", isHidden(v))

	u, err := lib.NewURLWithFileURLWithPath(plain)
	must(err)
	check(1, "setResourceValues on a file that exists", report(u.SetResourceValues(v)))
	check(2, "st_flags & UF_HIDDEN of that file", hiddenBit(plain))
	check(3, "URLResourceValues().isHidden after the call", isHidden(v))

	none, err := lib.NewURLResourceValues()
	must(err)
	must(none.SetIsHidden(OptionalBool{}))
	check(4, "URLResourceValues().isHidden after setting nil", isHidden(none))

	h, err := lib.NewURLWithFileURLWithPath(alreadyHidden)
	must(err)
	check(5, "setResourceValues of a nil isHidden", report(h.SetResourceValues(none)))
	check(6, "st_flags & UF_HIDDEN of the already hidden file", hiddenBit(alreadyHidden))

	missing, err := lib.NewURLWithFileURLWithPath(w.Dir + "/no/such/file.txt")
	must(err)
	check(7, "setResourceValues on a path that does not exist", report(missing.SetResourceValues(v)))

	for _, c := range []interface{ Close() error }{v, u, none, h, missing} {
		cleanup++
		if err := c.Close(); err != nil {
			t.Errorf("semantic mismatch: close: %v", err)
		}
	}
	t.Logf("URLResourceValues work: comparisons=%d cleanup=%d", comparisons, cleanup)
}
`
