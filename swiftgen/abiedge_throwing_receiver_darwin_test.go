//go:build darwin && arm64 && swiftgenmutation

package swiftgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestAexThrowingReceiverTeeth is the differential oracle for throwing
// receiver methods, the first ABI edge of
// docs/specs/abi-edge-throwing-receiver-2026-09-02.md.
//
// The refusal it lifts said that x20 self and x21 error were two separate
// measurements and only the second had been made. The aex fixture makes
// both on one call: AexThrower.fallible (a resilient struct, self is the
// address of the wrapper's storage) and AexThrowerBox.fallible (a final
// class, self is the object reference) each read self and throw on a
// negative argument. The generated differential compares the string Swift's
// own do/catch renders — "ok:<value>" or "threw" — across the throwing
// sample schedule, so both branches of each predicate are rows.
//
// The falsifier, named before the binding was written: a binding that
// delivers the receiver in x20 but never reads x21 reports a value on the
// throw rows, and a binding that reads x21 but delivers the wrong address
// in x20 reports a wrong number on the success rows. Four RED arms rewrite
// the generated file on disk and require the same differential to fail:
//
//	A. the struct method does not read x21: the throw rows render a value;
//	B. the struct method's self is one word past the storage: the success
//	   rows read a number the receiver does not hold;
//	C. the class method's plan drops Throws, so the executor never reports
//	   the error register: the throw rows render a value;
//	D. the class method's self is one word past the reference: the callee
//	   reads a header word, or faults, on every row.
func TestAexThrowingReceiverTeeth(t *testing.T) {
	_, outDir := generate(t)
	if ok, out := runDifferential(t, outDir); !ok {
		t.Fatalf("GREEN arm RED: the unmutated generated package does not pass its differential, so no arm below proves anything:\n%s", out)
	}
	path := filepath.Join(outDir, "swiftfixture.gen.go")
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	orig := string(original)
	if !strings.Contains(orig, "func (v *AexThrower) Fallible(a0 int) (int, error) {") ||
		!strings.Contains(orig, "func (v *AexThrowerBox) Fallible(a0 int) (int, error) {") {
		t.Fatal("the generated package binds neither aex throwing method; the admission this test measures is not in force")
	}
	arms := []struct {
		name    string
		mutated string
	}{
		{
			"A: the struct method does not read x21",
			mutateGenFunc(t, orig, "func (v *AexThrower) Fallible(a0 int) (int, error) {",
				"\tif result.Err != 0 {\n",
				"\tif false {\n"),
		},
		{
			"B: the struct method's self is one word past the storage",
			mutateGenFunc(t, orig, "func (v *AexThrower) Fallible(a0 int) (int, error) {",
				"uintptr(v.value.Pointer()), 0, args)",
				"uintptr(v.value.Pointer())+8, 0, args)"),
		},
		{
			"C: the class method's plan drops Throws",
			mutateOnce(t, orig,
				"Symbol: \"$s12swiftfixture13AexThrowerBoxC8fallibleyS2iKF\",\n\tSelf:   swiftcall.SelfPointer,\n\tArgs: []swiftcall.ArgSpec{\n\t\t{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},\n\t},\n\tResult: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},\n\tThrows: true,\n",
				"Symbol: \"$s12swiftfixture13AexThrowerBoxC8fallibleyS2iKF\",\n\tSelf:   swiftcall.SelfPointer,\n\tArgs: []swiftcall.ArgSpec{\n\t\t{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},\n\t},\n\tResult: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},\n"),
		},
		{
			"D: the class method's self is one word past the reference",
			mutateGenFunc(t, orig, "func (v *AexThrowerBox) Fallible(a0 int) (int, error) {",
				"uintptr(v.object), 0, args)",
				"uintptr(v.object)+8, 0, args)"),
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
		if differentialNeverRan(out) {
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

// mutateOnce rewrites the one occurrence of old in src, and fails if the
// text is not found exactly once, so an arm that stopped matching the
// generator's output is reported as such rather than as a passing mutation.
func mutateOnce(t *testing.T, src, old, new string) string {
	t.Helper()
	if n := strings.Count(src, old); n != 1 {
		t.Fatalf("%q appears %d times in the generated package, want 1", old, n)
	}
	return strings.Replace(src, old, new, 1)
}
