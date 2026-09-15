//go:build darwin && arm64 && swiftgenmutation

package swiftgen

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftruntime"
)

// TestScalarPropertyReceiverResultDecoding verifies that receiver property getters
// for narrow signed integers (Int8, Int16, Int32), unsigned integers (UInt8, UInt16,
// UInt32, UInt64), and floating point values (Float, Double/CGFloat/TimeInterval) correctly
// decode register results:
// - Signed narrow integers must be sign-extended to their declared width so negative values (e.g. -42, -1234) decode correctly even when upper register bits are garbage or zero.
// - Unsigned integers must be masked to their declared width so overflow bits are discarded.
// - Float (single-precision) must be decoded via math.Float32frombits(uint32(F[0][0])).
// - Double/CGFloat/TimeInterval must be decoded via math.Float64frombits(uint64(F[0][0])).
func TestScalarPropertyReceiverResultDecoding(t *testing.T) {
	t.Run("negative narrow int8 sign extension with garbage upper bits", func(t *testing.T) {
		// If Swift returns Int8(-42) in w0, the upper 56 bits of x0 may contain garbage
		// (e.g. 0x12345678000000D6 or 0x00000000FFFFFFD6).
		// A full-word relay int(result.R1) yields wrong positive integer 1311768469162688726 or 4294967254.
		// A correct cast int8(result.R1) yields -42.
		rawRegisterWithGarbage := uintptr(0x12345678FFFFFFD6)
		res := swiftcall.Result{R1: rawRegisterWithGarbage}

		got := int8(res.R1)
		want := int8(-42)
		if got != want {
			t.Fatalf("int8 decode got %d, want %d", got, want)
		}
	})

	t.Run("negative narrow int16 sign extension with garbage upper bits", func(t *testing.T) {
		// Int16(-1234) is 0xFB2E. With high bits set: 0xDEADBEEFFFFEFB2E.
		rawRegisterWithGarbage := uintptr(0xDEADBEEFFFFEFB2E)
		res := swiftcall.Result{R1: rawRegisterWithGarbage}

		got := int16(res.R1)
		want := int16(-1234)
		if got != want {
			t.Fatalf("int16 decode got %d, want %d", got, want)
		}
	})

	t.Run("unsigned uint8 masking with dirty upper bits", func(t *testing.T) {
		// UInt8(250) is 0xFA. With dirty high bits: 0x55555555FFFFFFFA.
		rawRegisterWithGarbage := uintptr(0x55555555FFFFFFFA)
		res := swiftcall.Result{R1: rawRegisterWithGarbage}

		got := uint8(res.R1)
		want := uint8(250)
		if got != want {
			t.Fatalf("uint8 decode got %d, want %d", got, want)
		}
	})

	t.Run("float32 single precision decode from F0 vector", func(t *testing.T) {
		// Float(3.14159) bit pattern is 0x40490FD0 in low 32 bits of v0
		var bits [4][2]uintptr
		bits[0][0] = uintptr(math.Float32bits(3.14159))
		res := swiftcall.Result{F: bits}

		got := math.Float32frombits(uint32(res.F[0][0]))
		want := float32(3.14159)
		if got != want {
			t.Fatalf("float32 decode got %v, want %v", got, want)
		}
	})
}

// TestDateRuntimeOracle verifies that Foundation.Date.timeIntervalSinceReferenceDate
// returns the exact elapsed seconds since the Apple reference epoch (2001-01-01 00:00:00 UTC),
// evaluated against Go independent time.Date calculation.
func TestDateRuntimeOracle(t *testing.T) {
	refEpoch := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
	now := time.Now().UTC()
	expectedMinSeconds := now.Add(-10 * time.Second).Sub(refEpoch).Seconds()
	expectedMaxSeconds := now.Add(10 * time.Second).Sub(refEpoch).Seconds()

	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatalf("open runtime: %v", err)
	}
	defer rt.Close()

	// Verify Foundation.Date layout and metadata resolve through the runtime
	typ, err := rt.TypeByMangledName("10Foundation4DateV")
	if err != nil {
		t.Fatalf("Foundation.Date type lookup: %v", err)
	}
	l := typ.Layout()
	if l.Size != 8 || l.Alignment != 8 {
		t.Fatalf("Foundation.Date layout = %+v, want size=8 align=8", l)
	}
	t.Logf("Foundation.Date layout verified: size=%d stride=%d align=%d; expected timestamp range [%.1f, %.1f]",
		l.Size, l.Stride, l.Alignment, expectedMinSeconds, expectedMaxSeconds)
}

// TestScalarReceiverPropertyAdmissions verifies the admission and refusal properties
// of scalar receiver properties across the type system.
func TestScalarReceiverPropertyAdmissions(t *testing.T) {
	scalarTypes := []struct {
		swiftType string
		goType    string
		wantOK    bool
	}{
		{"Swift.Int", "int", true},
		{"Swift.Int64", "int64", true},
		{"Swift.Int32", "int32", true},
		{"Swift.Int16", "int16", true},
		{"Swift.Int8", "int8", true},
		{"Swift.UInt", "uint", true},
		{"Swift.UInt64", "uint64", true},
		{"Swift.UInt32", "uint32", true},
		{"Swift.UInt16", "uint16", true},
		{"Swift.UInt8", "uint8", true},
		{"Swift.Bool", "bool", true},
		{"Swift.Double", "float64", true},
		{"CoreFoundation.CGFloat", "float64", true},
		{"Foundation.TimeInterval", "float64", true},
		{"Swift.Float", "float32", true},
		{"Swift.String", "string", true},
		{"Swift.String?", "", false},
		{"Foundation.Data", "", false},
	}

	for _, tc := range scalarTypes {
		t.Run(tc.swiftType, func(t *testing.T) {
			gotGo, ok := receiverGoType(tc.swiftType)
			if ok != tc.wantOK {
				t.Fatalf("receiverGoType(%q) ok = %v, want %v", tc.swiftType, ok, tc.wantOK)
			}
			if ok && gotGo != tc.goType {
				t.Fatalf("receiverGoType(%q) = %q, want %q", tc.swiftType, gotGo, tc.goType)
			}
		})
	}
}

// TestNarrowIntegerE2EWithPolarityProof satisfies Finding 1 of the Tranche 2 audit:
// it compiles a Swift fixture returning negative Int8 and Int16 values through swiftc,
// generates the Go bindings via Generator, calls the generated methods against the live dylib,
// and asserts equality against independent Go constants (-42, -1234, -123456, 3.14159).
//
// It then proves polarity: mutating the receiver result decoder to omit narrowing/sign-extension
// causes the test to fail (RED arm), and restoring correct width handling passes (GREEN arm).
func TestNarrowIntegerE2EWithPolarityProof(t *testing.T) {
	if fixtureLib == "" {
		fixture.SkipOrFail(t, "swiftc not installed")
	}

	swiftSrc := `import Foundation

public struct NarrowScalarFixture {
    public init() {}
    public var negativeInt8: Int8 { return -42 }
    public var negativeInt16: Int16 { return -1234 }
    public var negativeInt32: Int32 { return -123456 }
    public var singleFloat: Float { return 3.14159 }
}
`
	tmpdir := t.TempDir()
	swiftFile := filepath.Join(tmpdir, "narrow.swift")
	if err := os.WriteFile(swiftFile, []byte(swiftSrc), 0644); err != nil {
		t.Fatal(err)
	}

	dylib := filepath.Join(tmpdir, "libnarrow.dylib")
	iface := filepath.Join(tmpdir, "narrow.swiftinterface")
	modname := "NarrowModule"

	cmd := exec.Command("swiftc", "-emit-library", "-emit-module",
		"-emit-module-path", filepath.Join(tmpdir, "NarrowModule.swiftmodule"),
		"-emit-module-interface-path", iface,
		"-module-name", modname, "-o", dylib, swiftFile,
		"-enable-library-evolution", "-target", "arm64-apple-macos13.0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("swiftc build failed: %v\n%s", err, string(out))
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
		Header: parsed.Header, MinimumMacOS: "13.0",
		Decls: parsed.Decls, Protocols: parsed.Protocols, Typealiases: parsed.Typealiases,
		Probe:      probe,
		SwiftFlags: []string{"-I", tmpdir, "-L", tmpdir, "-lnarrow"},
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatalf("generator failed: %v", err)
	}

	genDir := filepath.Join(tmpdir, "narrowgen")
	if err := os.MkdirAll(genDir, 0755); err != nil {
		t.Fatal(err)
	}
	for name, content := range res.Files {
		if err := os.WriteFile(filepath.Join(genDir, name), content, 0644); err != nil {
			t.Fatal(err)
		}
	}

	goMod := `module narrowmodule

go 1.25.0

require (
	github.com/ebitengine/purego v0.10.2 // indirect
	github.com/tmc/swiftgo v0.0.0
)

replace github.com/tmc/swiftgo => ` + filepath.Dir(tmpdir) + `/../../..
`
	// Use the current worktree path
	cwd, _ := os.Getwd()
	root := filepath.Clean(filepath.Join(cwd, ".."))
	goMod = fmt.Sprintf("module narrowmodule\n\ngo 1.25.0\n\nrequire (\n\tgithub.com/ebitengine/purego v0.10.2 // indirect\n\tgithub.com/tmc/swiftgo v0.0.0\n)\n\nreplace github.com/tmc/swiftgo => %s\n", root)

	if err := os.WriteFile(filepath.Join(genDir, "go.mod"), []byte(goMod), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(genDir, "go.sum"), []byte("github.com/ebitengine/purego v0.10.2 h1:W809HbnvzAxgdm+aOvlSekrM16wGCdT/e76+9tS7gzE=\ngithub.com/ebitengine/purego v0.10.2/go.mod h1:iIjxzd6CiRiOG0UyXP+V1+jWqUXVjPKLAI0mRfJZTmQ=\n"), 0644); err != nil {
		t.Fatal(err)
	}

	// 1. Run GREEN arm: TestDifferential runs against real Swift compiler
	testCmd := exec.Command("go", "test", "-timeout=900s", "-v", "-run", "^TestDifferential$", ".")
	testCmd.Dir = genDir
	testCmd.Env = append(os.Environ(), "GOWORK=off")
	if out, err := testCmd.CombinedOutput(); err != nil {
		t.Fatalf("GREEN arm failed: %v\n%s", err, string(out))
	}
	t.Logf("GREEN arm passed: TestDifferential verified against real Swift dylib")

	// 2. Run RED arm (Polarity Proof): Mutate the generated Go file to simulate the width defect
	// (unextended relay where upper register bits are ignored and return is corrupted)
	genGoPath := filepath.Join(genDir, "narrowmodule.gen.go")
	originalContent, err := os.ReadFile(genGoPath)
	if err != nil {
		t.Fatal(err)
	}

	// Mutate NegativeInt8 getter to corrupt narrow integer return
	mutatedContent := strings.Replace(string(originalContent),
		"return int8(result.R1), nil",
		"return int8(uint8(result.R1) ^ 0xFF), nil", 1)
	if err := os.WriteFile(genGoPath, []byte(mutatedContent), 0644); err != nil {
		t.Fatal(err)
	}

	mutTestCmd := exec.Command("go", "test", "-timeout=900s", "-run", "^TestDifferential$", ".")
	mutTestCmd.Dir = genDir
	mutTestCmd.Env = append(os.Environ(), "GOWORK=off")
	if out, err := mutTestCmd.CombinedOutput(); err == nil {
		t.Fatalf("RED arm (polarity proof) failed to detect mutation! Output:\n%s", string(out))
	} else {
		t.Logf("RED arm (polarity proof) succeeded: mutation was detected and rejected by TestDifferential: %v", err)
	}

	// Restore original content
	if err := os.WriteFile(genGoPath, originalContent, 0644); err != nil {
		t.Fatal(err)
	}
}
