//go:build darwin && arm64 && swiftgenmutation

package swiftgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestAexThrowingInitTeeth is the differential oracle for throwing
// initializers, the second ABI edge of
// docs/specs/abi-edge-throwing-init-2026-09-02.md.
//
// The classifier refused a throwing initializer because only a throwing
// function's error register had been measured, and an initializer has more
// live on the call: metadata in x20, a resilient struct's result buffer in
// x8, and the error in x21. The aex fixture makes all of it on one call:
// AexThrowingInit.init(base:) (a resilient struct, written through x8) and
// AexThrowingInitBox.init(base:) (a final class, returned in x0) each store
// their argument when it is non-negative and throw otherwise. The generated
// differential draws the argument from the throwing schedule and renders
// every row of each receiver through Swift's own do/catch.
//
// The falsifier, named before the binding was written: a constructor that
// delivers x20 and x8 but never reads x21 reports a constructed value on the
// rows where Swift threw, and one that reads x21 but hands the callee the
// wrong buffer address writes the value somewhere the wrapper does not read.
// Five RED arms rewrite the generated file on disk and require the same
// differential to fail:
//
//	A. the struct constructor does not read x21: the throw rows render a
//	   value read out of a buffer nothing wrote;
//	B. the struct constructor passes 0 in x8: the callee writes its result
//	   through a null buffer on the success rows;
//	C. the class constructor does not read x21: the throw rows wrap a word
//	   that is not an object;
//	D. the class plan drops Throws, so the executor never reports x21;
//	E. the struct plan drops Throws, the same at the plan level.
//
// The String-argument pair, AexThrowingInitText (plain, callee-consumed) and
// AexSharedInitText (__shared, caller-owned), is the ownership half of the
// edge: admitting throwing initializers admitted CryptoKit's
// init(pemRepresentation:) on twelve key types, and the constructor's
// unconditional release of its String argument faulted in Type.Destroy on
// the first differential row. Ownership is per parameter, read from the
// interface (ownership.go), and two more arms measure it in both
// directions through a balance gate written next to the generated package:
//
//	F. the plain constructor releases its argument after the call, which
//	   destroys storage the value owns (a fault, or a failed balance);
//	G. the __shared constructor drops its release, which leaks one block
//	   per construction and fails the balance gate.
func TestAexThrowingInitTeeth(t *testing.T) {
	_, outDir := generate(t)
	writeAexInitStringBalance(t, outDir)
	if ok, out := runDifferential(t, outDir); !ok {
		t.Fatalf("GREEN arm RED: the unmutated generated package does not pass its differential, so no arm below proves anything:\n%s", out)
	}
	path := filepath.Join(outDir, "swiftfixture.gen.go")
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	orig := string(original)
	const structCtor = "func (lib *Handle) NewAexThrowingInit(a0 int) (*AexThrowingInit, error) {"
	const classCtor = "func (lib *Handle) NewAexThrowingInitBox(a0 int) (*AexThrowingInitBox, error) {"
	if !strings.Contains(orig, structCtor) || !strings.Contains(orig, classCtor) {
		t.Fatal("the generated package binds neither aex throwing initializer; the admission this test measures is not in force")
	}
	const plainCtor = "func (lib *Handle) NewAexThrowingInitText(a0 string) (*AexThrowingInitText, error) {"
	const sharedCtor = "func (lib *Handle) NewAexSharedInitText(a0 string) (*AexSharedInitText, error) {"
	const fromUTF8 = "\tswiftString0, err := swiftstring.FromUTF8(a0)\n\tif err != nil {\n\t\treturn nil, err\n\t}\n"
	const release = "\tdefer func() { _ = swiftString0.Release() }()\n"
	if !strings.Contains(orig, plainCtor) || !strings.Contains(orig, sharedCtor) {
		t.Fatal("the generated package binds neither aex String initializer; the ownership arms have nothing to measure")
	}
	if strings.Contains(genFunc(t, orig, plainCtor), release) {
		t.Fatal("the plain String constructor releases an argument the callee consumed")
	}
	if !strings.Contains(genFunc(t, orig, sharedCtor), release) {
		t.Fatal("the __shared String constructor does not release the argument it still owns")
	}
	const structPlan = "Symbol:         \"$s12swiftfixture15AexThrowingInitV4baseACSi_tKcfC\",\n\tSelf:           swiftcall.SelfMetatype,\n\tIndirectResult: true,\n\tArgs: []swiftcall.ArgSpec{\n\t\t{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},\n\t},\n\tResult: swiftcall.ResultSpec{Kind: swiftcall.ResultNone},\n\tThrows: true,\n"
	const classPlan = "Symbol: \"$s12swiftfixture18AexThrowingInitBoxC4baseACSi_tKcfC\",\n\tSelf:   swiftcall.SelfMetatype,\n\tArgs: []swiftcall.ArgSpec{\n\t\t{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},\n\t},\n\tResult: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},\n\tThrows: true,\n"
	arms := []struct {
		name    string
		mutated string
	}{
		{
			"A: the struct constructor does not read x21",
			// Err is a box address or zero, never one, so the
			// check is dead and result stays a used variable.
			mutateGenFunc(t, orig, structCtor, "\tif result.Err != 0 {\n", "\tif result.Err == 1 {\n"),
		},
		{
			"B: the struct constructor passes 0 in x8",
			mutateGenFunc(t, orig, structCtor, "meta.R1, uintptr(value.Pointer()), args)", "meta.R1, 0, args)"),
		},
		{
			"C: the class constructor does not read x21",
			mutateGenFunc(t, orig, classCtor, "\tif object.Err != 0 {\n", "\tif object.Err == 1 {\n"),
		},
		{
			"D: the class plan drops Throws",
			mutateOnce(t, orig, classPlan, strings.TrimSuffix(classPlan, "\tThrows: true,\n")),
		},
		{
			"E: the struct plan drops Throws",
			mutateOnce(t, orig, structPlan, strings.TrimSuffix(structPlan, "\tThrows: true,\n")),
		},
		{
			"F: the plain String constructor releases its consumed argument",
			mutateGenFunc(t, orig, plainCtor, fromUTF8, fromUTF8+release),
		},
		{
			"G: the __shared String constructor drops its release",
			mutateGenFunc(t, orig, sharedCtor, fromUTF8+release, fromUTF8),
		},
	}
	for _, arm := range arms {
		if err := os.WriteFile(path, []byte(arm.mutated), 0o644); err != nil {
			t.Fatal(err)
		}
		ok, out := runDifferential(t, outDir)
		if ok {
			t.Fatalf("RED arm %s: the differential passed under the mutation\n%s", arm.name, out)
		}
		// The balance gate sorts before TestDifferential, so a fault
		// inside it ends the run before the differential's RUN line;
		// that is a caught mutation (arm F faults in Close), not a
		// build error, and only a run that started neither is one.
		if differentialNeverRan(out) && !strings.Contains(out, "=== RUN   TestAexInitStringBalance") {
			t.Fatalf("RED arm %s: the mutated package failed before the differential ran, which is a build error rather than a caught mutation:\n%s", arm.name, out)
		}
		if differentialDisagreed(out) {
			t.Logf("RED arm %s: detected by disagreement", arm.name)
		} else {
			t.Logf("RED arm %s: detected by a fault during the differential", arm.name)
		}
	}
	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatal(err)
	}
}

// genFunc is the body of the generated function whose header is header, up
// to the next top-level closing brace.
func genFunc(t *testing.T, src, header string) string {
	t.Helper()
	start := strings.Index(src, header)
	if start < 0 {
		t.Fatalf("generated source has no %q", header)
	}
	end := strings.Index(src[start:], "\n}\n")
	if end < 0 {
		t.Fatalf("generated function %q does not end", header)
	}
	return src[start : start+end+3]
}

// writeAexInitStringBalance adds the ownership gate the differential is
// blind to: a loop that constructs and closes both String-initialized aex
// receivers, on a success row and on a throw row, and must leave the heap
// where it found it, judged against a loop that deliberately leaks one
// String per cycle. It is a generated-package test so that arms F and G,
// which rewrite the generated file, are measured by the same run.
func writeAexInitStringBalance(t *testing.T, outDir string) {
	t.Helper()
	const src = `package swiftfixture

import (
	"testing"

	"github.com/tmc/swiftgo/swiftgen"
	"github.com/tmc/swiftgo/swiftstring"
)

// Both texts are past the fifteen-byte inline limit, so every String the
// loop builds is heap-backed; the second ends in .dat, so each initializer
// throws on it and the throw path is a cycle too.
var aexBalanceTexts = []string{
	"/usr/local/share/a comfortably long component name/file.txt",
	"/tmp/1001/leaf.dat",
}

func TestAexInitStringBalance(t *testing.T) {
	requireImage(t)
	swiftgen.Balance(t, 20000, func(n int) {
		for i := 0; i < n; i++ {
			text := aexBalanceTexts[i%2]
			if v, err := lib.NewAexThrowingInitText(text); err == nil {
				if _, err := v.Length(); err != nil {
					t.Fatal(err)
				}
				if err := v.Close(); err != nil {
					t.Fatal(err)
				}
			}
			if v, err := lib.NewAexSharedInitText(text); err == nil {
				if _, err := v.Length(); err != nil {
					t.Fatal(err)
				}
				if err := v.Close(); err != nil {
					t.Fatal(err)
				}
			}
		}
	}, func(n int) {
		for i := 0; i < n; i++ {
			if _, err := swiftstring.FromUTF8(aexBalanceTexts[0]); err != nil {
				t.Fatal(err)
			}
		}
	})
}
`
	if err := os.WriteFile(filepath.Join(outDir, "aex_init_string_balance_test.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
}
