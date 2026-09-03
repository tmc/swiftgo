//go:build darwin && arm64 && swiftgenmutation

package swiftgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRmwReceiverWidenTeeth is the mutation tooth of
// docs/specs/receiver-member-widen-2026-09-03.md, which admits Float and
// Int? parameters on receiver initializers and methods and Void receiver
// methods with witness properties.
//
// The rmw fixture (internal/fixture/fixture.swift) holds one receiver per
// mechanism: RmwFloatInit.init(scale: Float, bias: Int) takes its Float in
// s0 and its Int in x0, and its Void method bump(_:) adds to a counter the
// count property reads back; RmwOptionalInit.init(limit: Int?, bias: Int)
// takes the optional's payload in x0 and its tag in x1, and bias in x2.
// The generated differential renders each receiver's properties after
// construction, and, for bump, after the call, against Swift's own
// String(describing:) of the same expression.
//
// The falsifier named by the task — a Float init lands the value in x1
// rather than s0 — was refuted by the compiler's own assembly
// (scratch/asm/rmwprobe.s: mov.16b v8, v0 at the top of the initializer),
// so the arms rewrite the generated package to do exactly the wrong things
// and require the same differential to fail:
//
//	A. scale is placed in x1 as an integer word: the callee reads an s0 the
//	   binding never wrote, so scale and scaled disagree;
//	B. limit's tag word is omitted and bias moves into x1: the callee reads
//	   bias as the tag and a stale x2 as bias, so limited disagrees;
//	C. bump's call plan is dropped: count stays zero on every bump row.
func TestRmwReceiverWidenTeeth(t *testing.T) {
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
	for _, header := range []string{
		"func (lib *Handle) NewRmwFloatInit(a0 float32, a1 int) (*RmwFloatInit, error) {",
		"func (lib *Handle) NewRmwOptionalInit(a0 OptionalInt, a1 int) (*RmwOptionalInit, error) {",
		"func (v *RmwFloatInit) Bump(a0 int) error {",
	} {
		if !strings.Contains(orig, header) {
			t.Fatalf("the generated package does not declare %q; the admission this test measures is not in force", header)
		}
	}
	const floatInitPlan = "Symbol:         \"$s12swiftfixture12RmwFloatInitV5scale4biasACSf_SitcfC\",\n\tSelf:           swiftcall.SelfMetatype,\n\tIndirectResult: true,\n\tArgs: []swiftcall.ArgSpec{\n\t\t{Kind: swiftcall.KindFloat, Width: 4, Align: 4, Reg: 0, Stack: -1},\n\t\t{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},\n\t},\n"
	const optInitPlan = "Symbol:         \"$s12swiftfixture15RmwOptionalInitV5limit4biasACSiSg_SitcfC\",\n\tSelf:           swiftcall.SelfMetatype,\n\tIndirectResult: true,\n\tArgs: []swiftcall.ArgSpec{\n\t\t{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1, Count: 2},\n\t\t{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 2, Stack: -1},\n\t},\n"
	armA := mutateOnce(t, orig, floatInitPlan,
		strings.Replace(floatInitPlan,
			"{Kind: swiftcall.KindFloat, Width: 4, Align: 4, Reg: 0, Stack: -1}",
			"{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1}", 1))
	armA = mutateGenFunc(t, armA, "func (lib *Handle) NewRmwFloatInit(a0 float32, a1 int) (*RmwFloatInit, error) {",
		"args = append(args, swiftcall.Float(uint64(math.Float32bits(a0))))",
		"args = append(args, swiftcall.Int(uintptr(math.Float32bits(a0))))")
	armB := mutateOnce(t, orig, optInitPlan,
		strings.NewReplacer(
			"{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1, Count: 2}",
			"{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1}",
			"{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 2, Stack: -1}",
			"{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1}",
		).Replace(optInitPlan))
	armB = mutateGenFunc(t, armB, "func (lib *Handle) NewRmwOptionalInit(a0 OptionalInt, a1 int) (*RmwOptionalInit, error) {",
		"args = append(args, swiftcall.Arg{Lo: pay0, Hi: tag0, Kind: swiftcall.KindInt})",
		"args = append(args, swiftcall.Int(pay0))\n\t_ = tag0")
	armC := mutateGenFunc(t, orig, "func (v *RmwFloatInit) Bump(a0 int) error {",
		"_, err := planRmwFloatInitBump.Execute(v.lib.symRmwFloatInitBump, uintptr(v.value.Pointer()), 0, args)",
		"var err error\n\t_ = args")
	arms := []struct {
		name    string
		mutated string
	}{
		{"A: scale is placed in x1 as an integer word", armA},
		{"B: limit's tag word is omitted", armB},
		{"C: bump's call plan is dropped", armC},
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
