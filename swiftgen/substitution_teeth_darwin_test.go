//go:build darwin && swiftgenmutation

package swiftgen

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestT1bMetadataOrderSwapGate is T1b's gate of record.
//
// A generic call carries one type-metadata pointer per type parameter in the
// argument registers that follow the formal arguments. Exchanging two of those
// words does not fault: the callee reads the other type's value witness table
// and returns the other substitution's plausible integer. That is the
// specification's section 3.2, and it is why a successful call is not evidence
// and the swap is.
//
// So each case exchanges the two Hidden placements of one substitution's plan
// in a scratch copy of the generated package, and requires the differential to
// disagree by the exact wrong integer. The exact integer matters twice over.
// Asserting only "the differential failed" would credit a build error or a
// fault; and asserting only "swapped differs from correct" would be satisfied
// by a wrong implementation, because the two substitutions' layout codes are
// each other's swapped answer — 8024 against 24008.
//
// Both substitutions are mutated, in separate cases, because a gate that went
// red for one and not the other would be a gate over one metadata word rather
// than over the order of two. Each case also requires the OTHER substitution
// to stay green, which is what says the mutation landed on the plan it names
// rather than on the call in general.
func TestT1bMetadataOrderSwapGate(t *testing.T) {
	cases := []struct {
		// name is the case's name in the mutation manifest.
		name string
		// gate is the generated test that must go red.
		gate string
		// plan is the generated plan variable whose Hidden placements are
		// exchanged.
		plan string
		// red is the exact disagreement the swap must produce, and is the
		// case's manifest anchor: the plan name alone is not unique,
		// because a case of TestT1bGenerationMutationTeeth names it too.
		red string
		// green is the other substitution's case prefix, which must not
		// appear in any failure line.
		green string
	}{
		{
			name:  "metadata order swapped for <Swift.Int, T1bxWide>",
			gate:  "TestDifferential",
			plan:  "planT1bxLayoutCodeOfIntT1bxWide",
			red:   "t1bxLayoutCode<Swift.Int, swiftfixture.T1bxWide>/0: Go = 24008003024, Swift = 8024003024",
			green: "t1bxLayoutCode<swiftfixture.T1bxWide, Swift.Int>/",
		},
		{
			name:  "metadata order swapped for <T1bxWide, Swift.Int>",
			gate:  "TestDifferential",
			plan:  "planT1bxLayoutCodeOfT1bxWideInt",
			red:   "t1bxLayoutCode<swiftfixture.T1bxWide, Swift.Int>/0: Go = 8024003010, Swift = 24008003010",
			green: "t1bxLayoutCode<Swift.Int, swiftfixture.T1bxWide>/",
		},
	}

	// Null control. A failing differential below is read as evidence about
	// the metadata order only if a passing one was reachable from the same
	// generated package with nothing mutated.
	_, cleanDir := generate(t)
	if ok, out := runDifferential(t, cleanDir); !ok {
		t.Fatalf("null control RED: the unmutated generated package does not pass its differential, so no swap below proves anything:\n%s", out)
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, outDir := generate(t)
			path := filepath.Join(outDir, "swiftfixture.gen.go")
			src, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			old, want := hiddenOrder(c.plan, 2, 3), hiddenOrder(c.plan, 3, 2)
			if !strings.Contains(string(src), old) {
				t.Fatalf("the generated package does not contain\n%s\nso this swap never applied and proves nothing", old)
			}
			mutated := strings.Replace(string(src), old, want, 1)
			if err := os.WriteFile(path, []byte(mutated), 0o644); err != nil {
				t.Fatal(err)
			}
			// Read the file back before believing a survivor: a rewrite
			// that never landed makes an untested order look tested.
			check, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(check), want) || strings.Contains(string(check), old) {
				t.Fatal("the swap is not in the file on disk")
			}

			ok, out := runDifferential(t, outDir)
			if ok {
				t.Fatalf("the differential passed with %s's metadata words exchanged, so the order is not gated:\n%s", c.plan, out)
			}
			if differentialNeverRan(out) {
				t.Fatalf("the mutated package failed before the differential ran, so this is a build error rather than a caught swap:\n%s", out)
			}
			if !strings.Contains(out, "=== RUN   "+c.gate) {
				t.Fatalf("%s never ran under this swap:\n%s", c.gate, out)
			}
			if !strings.Contains(out, "--- FAIL: "+c.gate) {
				t.Fatalf("%s passed under this swap; something else failed instead:\n%s", c.gate, out)
			}
			if !strings.Contains(out, c.red) {
				t.Fatalf("the differential failed, but not with the disagreement the swap predicts.\nwant a line containing: %s\ngot:\n%s", c.red, out)
			}
			for _, line := range strings.Split(out, "\n") {
				if strings.Contains(line, "Go = ") && strings.Contains(line, c.green) {
					t.Fatalf("swapping %s's metadata words also broke the other substitution, so the mutation is not anchored on one plan: %s", c.plan, line)
				}
			}
		})
	}
}

// hiddenOrder is the generated Hidden block of one substituted plan, with the
// two metadata words in the given registers. The whole plan literal is spelled
// out because the two substitutions' plans are identical apart from the
// variable name, and an anchor that matched either would prove nothing about
// the one it names.
func hiddenOrder(plan string, first, second int) string {
	return fmt.Sprintf(`var %s = swiftcall.Plan{
	Symbol: "$s12swiftfixture14t1bxLayoutCodeySix_q_tr0_lF",
	Args: []swiftcall.ArgSpec{
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1},
	},
	Hidden: []swiftcall.ArgSpec{
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: %d, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: %d, Stack: -1},
	},
`, plan, first, second)
}

// TestT1bGenerationMutationTeeth proves the rest of T1b's lowering is gated:
// the trailing position of the hidden words, the indirection every substituted
// value travels by, and which type each metadata word describes.
//
// Each case rewrites the generated package on disk and reads the differential
// back, the same discipline as the swap gate above.
func TestT1bGenerationMutationTeeth(t *testing.T) {
	generated := []struct{ name, gate, old, new string }{
		{
			// The hidden words placed before the formal arguments
			// rather than after them. This is the error
			// witness-convention-2026-08-07.md was written to
			// correct. It is a separate case from the order swap
			// and is not the gate of record: a wrong placement can
			// fault, because the callee dereferences what it is
			// handed as metadata, and faulting is a property of
			// this body rather than of the ABI. The order swap is
			// the one that returns a plausible integer instead.
			name: "hidden words placed before the formal arguments",
			gate: "TestDifferential",
			old: `var planT1bxLayoutCodeOfIntT1bxWide = swiftcall.Plan{
	Symbol: "$s12swiftfixture14t1bxLayoutCodeySix_q_tr0_lF",
	Args: []swiftcall.ArgSpec{
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1},
	},
	Hidden: []swiftcall.ArgSpec{
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 2, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 3, Stack: -1},
	},`,
			new: `var planT1bxLayoutCodeOfIntT1bxWide = swiftcall.Plan{
	Symbol: "$s12swiftfixture14t1bxLayoutCodeySix_q_tr0_lF",
	Args: []swiftcall.ArgSpec{
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 2, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 3, Stack: -1},
	},
	Hidden: []swiftcall.ArgSpec{
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1},
	},`,
		},
		{
			// A substituted Int passed by value rather than by
			// address. An unspecialized generic parameter is passed
			// indirectly whatever its size, so the callee reads the
			// value as if it were a pointer.
			name: "substituted Int passed by value",
			gate: "TestDifferential",
			old: "\tg0box := [1]uintptr{uintptr(a)}\n" +
				"\tpinner.Pin(&g0box)\n" +
				"\targs = append(args, swiftcall.Int(uintptr(unsafe.Pointer(&g0box))))\n" +
				"\targs = append(args, swiftcall.Int(uintptr(b.value.Pointer())))",
			new: "\tg0box := [1]uintptr{uintptr(a)}\n" +
				"\tpinner.Pin(&g0box)\n" +
				"\targs = append(args, swiftcall.Int(g0box[0]))\n" +
				"\targs = append(args, swiftcall.Int(uintptr(b.value.Pointer())))",
		},
		{
			// One type's metadata used for both parameters. The two
			// hidden words are in the right registers and one of
			// them describes the wrong type, which is the mistake a
			// gate that only counted the words would miss.
			name: "one type's metadata passed twice",
			gate: "TestDifferential",
			old:  "\thidden := []uintptr{m0.R1, m1.R1}\n\targs := make([]swiftcall.Arg, 0, 2)\n\tg0box := [1]uintptr{uintptr(a)}",
			new:  "\thidden := []uintptr{m0.R1, m0.R1}\n\t_ = m1\n\targs := make([]swiftcall.Arg, 0, 2)\n\tg0box := [1]uintptr{uintptr(a)}",
		},
	}

	// Null control for the generated half.
	_, cleanDir := generate(t)
	if ok, out := runDifferential(t, cleanDir); !ok {
		t.Fatalf("null control RED: the unmutated generated package does not pass its differential, so no mutation below proves anything:\n%s", out)
	}

	for _, c := range generated {
		t.Run(c.name, func(t *testing.T) {
			_, outDir := generate(t)
			path := filepath.Join(outDir, "swiftfixture.gen.go")
			src, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(src), c.old) {
				t.Fatalf("the generated package does not contain\n%s\nso this mutation never applied and proves nothing", c.old)
			}
			if err := os.WriteFile(path, []byte(strings.Replace(string(src), c.old, c.new, 1)), 0o644); err != nil {
				t.Fatal(err)
			}
			check, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(check), c.new) {
				t.Fatal("the mutation is not in the file on disk")
			}
			ok, out := runDifferential(t, outDir)
			if ok {
				t.Fatalf("the differential passed against %s, so it has no teeth:\n%s", c.name, out)
			}
			if differentialNeverRan(out) {
				t.Fatalf("the mutated package failed before the differential ran, so this is a build error rather than a caught mutation:\n%s", out)
			}
			if !strings.Contains(out, "=== RUN   "+c.gate) {
				t.Fatalf("%s never ran under this mutation:\n%s", c.gate, out)
			}
		})
	}
}

// TestT1bHiddenValidationTeeth proves the three refusals T1b added to swiftcall
// discriminate: two in [swiftcall.Plan.Validate] and one in
// [swiftcall.Plan.Execute].
//
// Each models a call that the parent commit made with a register holding the
// wrong value or nothing at all. They mutate a scratch copy of the swiftcall
// package rather than generated code, because that is where the refusal each
// one models lives.
func TestT1bHiddenValidationTeeth(t *testing.T) {
	cases := []struct{ name, gate, file, old, new string }{
		{
			// The collision check removed. A hidden word and an
			// explicit argument both naming x0 is the mechanical
			// form of generics.md section 4's "getting the count
			// wrong shifts every argument", and that exact plan
			// validated clean at the parent commit.
			name: "hidden and explicit arguments may claim one register",
			gate: "TestPlanValidateRejectsHiddenPlacements",
			file: "plan.go",
			old:  "\tif err := validatePlacements(p); err != nil {\n\t\treturn err\n\t}\n",
			new:  "\t_ = validatePlacements\n",
		},
		{
			// The shape check removed. A hidden word on the stack is
			// a placement nothing has measured, and Execute writes
			// hidden values only to registers, so a stacked hidden
			// placement is a word that is never delivered.
			name: "a hidden word may be placed anywhere an argument may",
			gate: "TestPlanValidateRejectsHiddenPlacements",
			file: "plan.go",
			old:  "\t\tif err := validateHidden(p.Symbol, i, h); err != nil {\n\t\t\treturn err\n\t\t}\n",
			new:  "\t\t_ = validateHidden\n",
		},
		{
			// Execute accepting a value count that does not match
			// the plan. Before T1b a populated Hidden was silently
			// dropped; a lenient count would let that behaviour back
			// in under the name of a caller that forgot the slice.
			name: "Execute accepts a hidden value count the plan does not place",
			gate: "TestExecuteRefusesAMismatchedHiddenCount",
			file: "plan_execute_darwin_arm64.go",
			old: "\tif len(hidden) != len(p.Hidden) {\n" +
				"\t\treturn Result{}, fmt.Errorf(\"plan %s: %d hidden values for %d hidden placements\",\n" +
				"\t\t\tp.Symbol, len(hidden), len(p.Hidden))\n\t}\n",
			new: "\tif len(hidden) > len(p.Hidden) {\n" +
				"\t\treturn Result{}, fmt.Errorf(\"plan %s: %d hidden values for %d hidden placements\",\n" +
				"\t\t\tp.Symbol, len(hidden), len(p.Hidden))\n\t}\n",
		},
	}

	// Null control. Each distinct gate must pass in an unmutated copy of the
	// same package in the same place before any mutation below is read as
	// evidence.
	clean := copySwiftcall(t)
	controlled := map[string]bool{}
	for _, c := range cases {
		if controlled[c.gate] {
			continue
		}
		controlled[c.gate] = true
		ok, out := runPackageTest(t, clean, c.gate)
		if !ok || !strings.Contains(out, "--- PASS: "+c.gate) {
			t.Fatalf("null control RED: %s does not pass in an unmutated copy, so the mutations prove nothing:\n%s", c.gate, out)
		}
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := copySwiftcall(t)
			path := filepath.Join(dir, c.file)
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(data), c.old) {
				t.Fatalf("%s does not contain %q, so this mutation never applied and proves nothing", c.file, c.old)
			}
			if err := os.WriteFile(path, []byte(strings.Replace(string(data), c.old, c.new, 1)), 0o644); err != nil {
				t.Fatal(err)
			}
			check, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(check), c.new) || strings.Contains(string(check), c.old) {
				t.Fatal("the mutation is not in the file on disk")
			}

			ok, out := runPackageTest(t, dir, c.gate)
			if ok {
				t.Fatalf("the copy still passes with %s mutated, so %s has no teeth:\n%s", c.name, c.gate, out)
			}
			for _, marker := range []string{"[build failed]", "[setup failed]", "build constraints exclude", "typecheck"} {
				if strings.Contains(out, marker) {
					t.Fatalf("%s: this is a build error rather than a caught mutation:\n%s", marker, out)
				}
			}
			if !strings.Contains(out, "=== RUN   "+c.gate) {
				t.Fatalf("%s never ran under this mutation:\n%s", c.gate, out)
			}
			if !strings.Contains(out, "--- FAIL: "+c.gate) {
				t.Fatalf("%s passed under this mutation; something else failed instead:\n%s", c.gate, out)
			}
		})
	}
}

// copySwiftcall copies the swiftcall package into a fresh directory under this
// package's testdata, which is inside the module and so resolves the same
// imports, and returns the copy's directory. It is a copy: nothing under
// swiftcall/ is written.
//
// The copy sits one level below a scratch root that also carries
// internal/fixture/fixture.swift, because swiftcall's own TestMain compiles the
// fixture from a path relative to the package directory. Without that the
// copied package fails to build its fixture, and a null control that cannot run
// makes every mutation below prove nothing.
func copySwiftcall(t *testing.T) string {
	t.Helper()
	if err := os.MkdirAll("testdata", 0o755); err != nil {
		t.Fatal(err)
	}
	root, err := os.MkdirTemp("testdata", "swiftcallcopy")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	copyTree(t, filepath.Join("..", "swiftcall"), filepath.Join(root, "swiftcall"))
	copyTree(t, filepath.Join("..", "internal", "fixture"), filepath.Join(root, "internal", "fixture"))
	return filepath.Join(root, "swiftcall")
}

// copyTree copies a directory tree.
func copyTree(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.Walk(from, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		if info.IsDir() {
			return os.MkdirAll(filepath.Join(to, rel), 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(to, rel), data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}
