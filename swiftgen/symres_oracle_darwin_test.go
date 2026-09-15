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

// TestSymbolResolutionRoundTrip is the differential for the symbol-resolution
// slice (docs/specs/symbol-resolution-2026-09-02.md). It compiles a module
// holding the fixture's four shapes with swiftc, generates it, and compares
// six values read through the generated package against a Swift oracle
// compiled -O from the same source:
//
//  1. SrxHost.Inner.Deep(n: 5).quadrupled, a struct declared in an
//     extension of a nested struct, the dotted-target shape;
//  2. SrxHost.Inner.Deep(n: 5).label, a String from the same receiver;
//  3. SrxHost.Inner(n: 7).tripled, a struct declared in an extension of a
//     top-level struct;
//  4. SrxTimed(n: 9).elapsed, a Foundation.TimeInterval getter, mangled Sd;
//  5. SrxTimed(n: 9).width, a CoreFoundation.CGFloat getter, mangled
//     12CoreGraphics7CGFloatV;
//  6. SrxTimed(n: 9).elapsed after elapsed = 2.75, the Double setter, whose
//     wrapper took an int and passed x2 before this slice.
//
// Three RED arms then rewrite the generated file and require the same child
// test to fail:
//
//	A. the nested-extension getter returns the receiver's stored field
//	   instead of calling the accessor: quadrupled reads back n;
//	B. the TimeInterval getter decodes the integer register instead of
//	   d0: elapsed reads back the bits of whatever x0 held;
//	C. the Double setter passes the value as an integer in x2, the
//	   wrapper this slice replaced: the callee's d0 is stale and elapsed
//	   does not change.
func TestSymbolResolutionRoundTrip(t *testing.T) {
	if _, err := exec.LookPath("swiftc"); err != nil {
		t.Fatal("swiftc is not installed; a skip here is not evidence")
	}
	tmpdir := t.TempDir()
	const modname = "SymresModule"
	swiftSrc := filepath.Join(tmpdir, "symres.swift")
	if err := os.WriteFile(swiftSrc, []byte(symresModuleSource), 0o644); err != nil {
		t.Fatal(err)
	}
	dylib := filepath.Join(tmpdir, "libsymres.dylib")
	iface := filepath.Join(tmpdir, "symres.swiftinterface")
	build := exec.Command("swiftc", "-emit-library", "-emit-module",
		"-emit-module-path", filepath.Join(tmpdir, modname+".swiftmodule"),
		"-emit-module-interface-path", iface,
		"-module-name", modname, "-o", dylib, swiftSrc,
		"-enable-library-evolution", "-swift-version", "5", "-O",
		"-target", "arm64-apple-macos26.0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("swiftc: %v\n%s", err, out)
	}

	parsed, err := swiftinterface.ParseModuleFile(iface, modname)
	if err != nil {
		t.Fatal(err)
	}
	for i := range parsed.Decls {
		parsed.Decls[i].Module = modname
		swiftinterface.Classify(&parsed.Decls[i], 0)
	}
	probe, err := ProbeImage(dylib)
	if err != nil {
		t.Fatal(err)
	}
	g := Generator{
		Module: modname, Library: dylib, Interface: iface,
		Header: parsed.Header, MinimumMacOS: "26.0",
		Decls: parsed.Decls, Protocols: parsed.Protocols, Typealiases: parsed.Typealiases,
		Probe:      probe,
		SwiftFlags: []string{"-I", tmpdir, "-L", tmpdir, "-lsymres"},
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatalf("generator failed: %v", err)
	}
	for _, want := range []string{
		"SymresModule.SrxHost.Inner.Deep.quadrupled.getter",
		"SymresModule.SrxHost.Inner.Deep.label.getter",
		"SymresModule.SrxHost.Inner.tripled.getter",
		"SymresModule.SrxTimed.elapsed.getter",
		"SymresModule.SrxTimed.width.getter",
	} {
		found := false
		for _, a := range res.Accepted {
			if a.Identity == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("%s was not accepted; the shape this test measures is not in force", want)
		}
	}

	genDir := filepath.Join(tmpdir, "symresgen")
	if err := os.MkdirAll(genDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range res.Files {
		if err := os.WriteFile(filepath.Join(genDir, name), content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cwd, _ := os.Getwd()
	root := filepath.Clean(filepath.Join(cwd, ".."))
	goMod := fmt.Sprintf("module symresgen\n\ngo 1.25.0\n\nrequire (\n\tgithub.com/ebitengine/purego v0.10.2 // indirect\n\tgithub.com/tmc/swiftgo v0.0.0\n)\n\nreplace github.com/tmc/swiftgo => %s\n", root)
	if err := os.WriteFile(filepath.Join(genDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	if sum, err := os.ReadFile(filepath.Join(root, "go.sum")); err == nil {
		if err := os.WriteFile(filepath.Join(genDir, "go.sum"), sum, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	want := symresOracle(t, tmpdir)
	if len(want) != 6 {
		t.Fatalf("swift oracle printed %d lines, want 6:\n%s", len(want), strings.Join(want, "\n"))
	}
	wantJSON, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(genDir, "symres.json"), wantJSON, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(genDir, "symres_test.go"), []byte(symresChildTest), 0o644); err != nil {
		t.Fatal(err)
	}

	run := func() ([]byte, error) {
		cmd := exec.Command("go", "test", "-timeout=900s", "-count=1", "-v", "-run", "^TestSymresValues$", ".")
		cmd.Dir = genDir
		cmd.Env = append(os.Environ(), "GOWORK=off", "DYLD_LIBRARY_PATH="+tmpdir, "SYMRES_DYLIB="+dylib)
		return cmd.CombinedOutput()
	}
	if out, err := run(); err != nil {
		t.Fatalf("GREEN arm failed: %v\n%s", err, out)
	}
	t.Logf("GREEN arm passed: six values agree with the swift oracle:\n%s", strings.Join(want, "\n"))

	genGoPath := filepath.Join(genDir, "symresmodule.gen.go")
	original, err := os.ReadFile(genGoPath)
	if err != nil {
		t.Fatal(err)
	}
	orig := string(original)
	arms := []struct {
		name    string
		mutated string
	}{
		{
			"A: the nested-extension getter returns the receiver's stored field",
			mutateGenFunc(t, orig, "func (v *SrxHostInnerDeep) Quadrupled() (int, error) {",
				"return int(result.R1), nil",
				"_ = result\n\treturn v.N()"),
		},
		{
			"B: the TimeInterval getter decodes the integer register",
			mutateGenFunc(t, orig, "func (v *SrxTimed) Elapsed() (float64, error) {",
				"return math.Float64frombits(uint64(result.F[0][0])), nil",
				"return math.Float64frombits(uint64(result.R1)), nil"),
		},
		{
			"C: the Double setter passes the value as an integer",
			mutateGenFunc(t, orig, "func (v *SrxTimed) SetElapsed(x float64) error {",
				"[]swiftcall.Arg{swiftcall.Float(math.Float64bits(x))}",
				"[]swiftcall.Arg{swiftcall.Int(uintptr(x))}"),
		},
	}
	for _, arm := range arms {
		if err := os.WriteFile(genGoPath, []byte(arm.mutated), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := run()
		if err == nil {
			t.Fatalf("RED arm %s: the child test passed under the mutation\n%s", arm.name, out)
		}
		if strings.Contains(string(out), "build failed") {
			t.Fatalf("RED arm %s: the mutation did not compile, so the failure is not a detection\n%s", arm.name, out)
		}
		t.Logf("RED arm %s: detected: %v\n%s", arm.name, err, out)
	}
	if err := os.WriteFile(genGoPath, original, 0o644); err != nil {
		t.Fatal(err)
	}
}

// symresModuleSource is the fixture's symbol-resolution block with the
// module name it is compiled under; the extension subjects are spelled
// module-qualified the way a 27.0 SDK interface prints them.
const symresModuleSource = `import Foundation

public struct SrxHost {
    public var n: Swift.Int
    public init(n: Swift.Int) { self.n = n }
}

extension SymresModule.SrxHost {
    public enum Mode: Swift.Int {
        case slow = 3
        case fast = 7
        public var doubled: Swift.Int { return rawValue &* 2 }
        public static var count: Swift.Int { return 2 }
    }
    public struct Inner {
        public var n: Swift.Int
        public init(n: Swift.Int) { self.n = n }
        public var tripled: Swift.Int { return n &* 3 }
    }
}

extension SymresModule.SrxHost.Inner {
    public struct Deep {
        public var n: Swift.Int
        public init(n: Swift.Int) { self.n = n }
        public var quadrupled: Swift.Int { return n &* 4 }
        public var label: Swift.String { return "deep\(n)" }
    }
}

public struct SrxTimed {
    public var elapsed: Foundation.TimeInterval
    public var width: CGFloat
    public init(n: Swift.Int) { self.elapsed = Foundation.TimeInterval(n) / 4; self.width = CGFloat(n) * 1.5 }
    public var halfElapsed: Foundation.TimeInterval { return elapsed / 2 }
    public var doubleWidth: CGFloat { return width * 2 }
}
`

// symresOracle compiles and runs the Swift side of the differential against
// the module built above and returns the six lines it printed.
func symresOracle(t *testing.T, dir string) []string {
	t.Helper()
	const src = `import Foundation
import SymresModule

let deep = SrxHost.Inner.Deep(n: 5)
print(deep.quadrupled)
print(deep.label)
print(SrxHost.Inner(n: 7).tripled)
var timed = SrxTimed(n: 9)
print(timed.elapsed)
print(timed.width)
timed.elapsed = 2.75
print(timed.elapsed)
`
	srcPath := filepath.Join(dir, "symres_oracle.swift")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "symres_oracle")
	build := exec.Command("swiftc", "-O", "-I", dir, "-L", dir, "-lsymres",
		"-Xlinker", "-rpath", "-Xlinker", dir, "-o", bin, srcPath)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("swiftc oracle: %v\n%s", err, out)
	}
	cmd := exec.Command(bin)
	cmd.Env = append(os.Environ(), "DYLD_LIBRARY_PATH="+dir)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("oracle: %v\n%s", err, out)
	}
	return strings.Split(strings.TrimRight(string(out), "\n"), "\n")
}

// symresChildTest is the Go side of the differential. It formats every value
// the way Swift's print does so the two sides compare as text.
const symresChildTest = `package symresmodule

import (
	"encoding/json"
	"os"
	"strconv"
	"testing"
)

func symresFloat(f float64) string {
	s := strconv.FormatFloat(f, 'f', -1, 64)
	if !contains(s, '.') {
		s += ".0"
	}
	return s
}

func contains(s string, c byte) bool {
	for i := 0; i < len(s); i++ {
		if s[i] == c {
			return true
		}
	}
	return false
}

func TestSymresValues(t *testing.T) {
	data, err := os.ReadFile("symres.json")
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	lib, err := Open(os.Getenv("SYMRES_DYLIB"))
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()
	deep, err := lib.NewSrxHostInnerDeep(5)
	if err != nil {
		t.Fatal(err)
	}
	defer deep.Close()
	quadrupled, err := deep.Quadrupled()
	if err != nil {
		t.Fatal(err)
	}
	label, err := deep.Label()
	if err != nil {
		t.Fatal(err)
	}
	inner, err := lib.NewSrxHostInner(7)
	if err != nil {
		t.Fatal(err)
	}
	defer inner.Close()
	tripled, err := inner.Tripled()
	if err != nil {
		t.Fatal(err)
	}
	timed, err := lib.NewSrxTimed(9)
	if err != nil {
		t.Fatal(err)
	}
	defer timed.Close()
	elapsed, err := timed.Elapsed()
	if err != nil {
		t.Fatal(err)
	}
	width, err := timed.Width()
	if err != nil {
		t.Fatal(err)
	}
	if err := timed.SetElapsed(2.75); err != nil {
		t.Fatal(err)
	}
	elapsed2, err := timed.Elapsed()
	if err != nil {
		t.Fatal(err)
	}
	got := []string{
		strconv.Itoa(quadrupled),
		label,
		strconv.Itoa(tripled),
		symresFloat(elapsed),
		symresFloat(width),
		symresFloat(elapsed2),
	}
	for i := range want {
		if i >= len(got) || got[i] != want[i] {
			t.Fatalf("value %d: got %q, want %q (all got %q, want %q)", i, got[i], want[i], got, want)
		}
	}
}
`
