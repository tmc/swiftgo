//go:build darwin && swiftgenmutation

package swiftgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestT1cMetadataAndWitnessTeeth is T1c's gate of record.
//
// Three facts hold this slice up and none of them faults when it is wrong. A
// bound generic's metadata is the answer its accessor gives when it is handed
// its arguments, so a wrong argument yields the wrong instantiation's value
// witness table and a plausible size. A two-parameter accessor reads its
// arguments in register order, so exchanging them yields the other
// instantiation. And a witness table is another function of the same shape, so
// the wrong one returns the wrong integer with no fault at all — measured in
// TestT1cWrongWitnessIsObservable, which runs in the ordinary suite.
//
// Four of the five cases therefore require an exact wrong integer rather than a
// failure. Requiring only "the differential failed" would credit a build error
// or a fault; requiring only "it differs" would be satisfied by a wrong
// implementation, because these numbers are each other's wrong answers.
//
// The fifth, exchanging the two witness tables, is the exception and is marked
// as one: it dies inside the call rather than returning a number, so it is
// recorded as caught by the frame the crash names. A fault is a property of
// what happened to be at the address the callee jumped to, not of the ABI, so
// that case is not the gate of record and the four above it are.
func TestT1cMetadataAndWitnessTeeth(t *testing.T) {
	cases := []struct {
		// name is the case's name in the mutation manifest.
		name string
		// gate is the generated test that must go red.
		gate string
		// old and new are the exact text rewritten on disk.
		old, new string
		// red is the exact disagreement the mutation must produce.
		red string
		// green, when set, is a case prefix that must not appear in any
		// failure line: it is what says the mutation landed where it is
		// named rather than on the call machinery in general.
		green string
		// faultIn, when set, replaces red: the mutation dies inside the
		// call instead of returning a wrong number, and this is the
		// frame the crash must name.
		faultIn string
	}{
		{
			// The conformance queried for the element's metadata
			// rather than the box's. The query answers — T1cxElem
			// does conform to T1cxUnit — and the table it answers
			// with is the element's own, so the callee dispatches
			// T1cxElem.unit() and returns 41 where 41007 is right.
			// No nil, no fault: this is the specification's section
			// 3.2 in the conformance half.
			name: "the conformance queried for the element rather than for the box",
			gate: "TestDifferential",
			old:  `w0, err := lib.witness(m1.R1, lib.protoSwiftfixtureT1cxUnit, "swiftfixture.T1cxBox<swiftfixture.T1cxElem>", "swiftfixture.T1cxUnit")`,
			new:  `w0, err := lib.witness(m0.R1, lib.protoSwiftfixtureT1cxUnit, "swiftfixture.T1cxBox<swiftfixture.T1cxElem>", "swiftfixture.T1cxUnit")`,
			red:  "t1cxUnit<swiftfixture.T1cxBox<swiftfixture.T1cxElem>>/0: Go = 41, Swift = 41007",
		},
		{
			// The two generic arguments of a two-parameter accessor
			// exchanged. T1cxPair stores its first parameter twice,
			// so <Swift.Int, T1cxElem> is 8 + 24 + 8 = 40 and
			// <T1cxElem, Swift.Int> is 24 + 8 + 24 = 56. The
			// accessor answers either way; only the integer says
			// which instantiation came back.
			name: "the two generic arguments of a metadata accessor exchanged",
			gate: "TestDifferential",
			old: `var planMetadataSwiftfixtureT1cxPairOfSwiftIntSwiftfixtureT1cxElem = swiftcall.Plan{
	Symbol: "$s12swiftfixture8T1cxPairVMa",
	Hidden: []swiftcall.ArgSpec{
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 2, Stack: -1},
	},`,
			new: `var planMetadataSwiftfixtureT1cxPairOfSwiftIntSwiftfixtureT1cxElem = swiftcall.Plan{
	Symbol: "$s12swiftfixture8T1cxPairVMa",
	Hidden: []swiftcall.ArgSpec{
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 2, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1},
	},`,
			red:   "t1cxLayoutSize<swiftfixture.T1cxPair<Swift.Int, swiftfixture.T1cxElem>>/0: Go = 56, Swift = 40",
			green: "t1cxLayoutSize<swiftfixture.T1cxPair<swiftfixture.T1cxElem, Swift.Int>>/",
		},
		{
			// The dependency edge of a nested instantiation
			// rewired. T1cxBox<T1cxBox<Swift.Int>> is the accessor
			// handed md(T1cxBox<Swift.Int>); handed md(Swift.Int)
			// instead it answers with T1cxBox<Swift.Int>, whose
			// size is 16 where 24 is right. This is what makes the
			// acquisition list a dependency order rather than a
			// set.
			name: "a nested instantiation handed its grandchild's metadata",
			gate: "TestDifferential",
			old:  `	m2, err := planMetadataSwiftfixtureT1cxBoxOfSwiftfixtureT1cxBoxOfSwiftInt.Execute(lib.symMetadataSwiftfixtureT1cxBoxOfSwiftfixtureT1cxBoxOfSwiftInt, 0, 0, nil, m1.R1)`,
			new: `	_ = m1
	m2, err := planMetadataSwiftfixtureT1cxBoxOfSwiftfixtureT1cxBoxOfSwiftInt.Execute(lib.symMetadataSwiftfixtureT1cxBoxOfSwiftfixtureT1cxBoxOfSwiftInt, 0, 0, nil, m0.R1)`,
			red:   "t1cxLayoutSize<swiftfixture.T1cxBox<swiftfixture.T1cxBox<Swift.Int>>>/0: Go = 16, Swift = 24",
			green: "t1cxLayoutSize<swiftfixture.T1cxBox<Swift.Int>>/",
		},
		{
			// The dependent member's witness taken from the box
			// rather than from the element. Both conform to
			// T1cxUnit, so the query answers either way; the box's
			// table computes 41 * 1000 + 7 where the element's
			// computes 41, and the callee's answer moves from
			// 9 * 100000 + 41 to 9 * 100000 + 41007. This is the
			// case that says H.Element's witness is the element's
			// own and not the conforming type's.
			name: "the dependent member's witness taken from the box rather than the element",
			gate: "TestDifferential",
			old:  `w1, err := lib.witness(m0.R1, lib.protoSwiftfixtureT1cxUnit, "swiftfixture.T1cxElem", "swiftfixture.T1cxUnit")`,
			new:  `w1, err := lib.witness(m1.R1, lib.protoSwiftfixtureT1cxUnit, "swiftfixture.T1cxElem", "swiftfixture.T1cxUnit")`,
			red:  "t1cxHeldUnit<swiftfixture.T1cxBox<swiftfixture.T1cxElem>>/0: Go = 941007, Swift = 900041",
		},
		{
			// The two witness tables exchanged. This one is not an
			// exact integer and is not the gate of record: the
			// callee loads a function pointer out of a table that
			// is the wrong shape, so on this host it dies inside
			// the call rather than returning a plausible number.
			// It is recorded as caught by the frame the crash names,
			// not by a signal number, because which fault a wrong
			// function pointer produces is a property of what
			// happened to be at that address.
			name:    "the two witness tables exchanged",
			gate:    "TestDifferential",
			old:     `hidden := []uintptr{m1.R1, m1.R1, w0, w1}`,
			new:     `hidden := []uintptr{m1.R1, m1.R1, w1, w0}`,
			faultIn: "T1cxHeldUnitOfT1cxBoxOfT1cxElem",
		},
	}

	// Null control. A failing differential below is read as evidence only if
	// a passing one was reachable from the same generated package with
	// nothing mutated.
	_, cleanDir := generate(t)
	if ok, out := runDifferential(t, cleanDir); !ok {
		t.Fatalf("null control RED: the unmutated generated package does not pass its differential, so no mutation below proves anything:\n%s", out)
	}

	// Every green prefix must name a case the generator actually emits.
	// The assertion each one backs is an absence, and an absence is
	// satisfied by a prefix that matches nothing at all: emit_verify writes
	// these names as SwiftName<substitutions>/row, so a change to that
	// format would leave each green silently unmatchable and every
	// anchoring check below permanently satisfied. Requiring the prefix in
	// the clean package first is what makes the absence evidence.
	clean, err := os.ReadFile(filepath.Join(cleanDir, "swiftfixture.gen_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		if c.green == "" {
			continue
		}
		if !strings.Contains(string(clean), c.green) {
			t.Fatalf("the generated differential declares no case named %q, so the anchoring check for %q cannot fail", c.green, c.name)
		}
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out := mutateAndRun(t, c.old, c.new)
			if c.faultIn != "" {
				if !strings.Contains(out, "=== RUN   "+c.gate) {
					t.Fatalf("%s never ran under this mutation:\n%s", c.gate, out)
				}
				if !strings.Contains(out, c.faultIn) {
					t.Fatalf("the run died, but no frame names %s, so the death is not this mutation's:\n%s", c.faultIn, out)
				}
				return
			}
			if !strings.Contains(out, "--- FAIL: "+c.gate) {
				t.Fatalf("%s passed under this mutation; something else failed instead:\n%s", c.gate, out)
			}
			if !strings.Contains(out, c.red) {
				t.Fatalf("the differential failed, but not with the disagreement the mutation predicts.\nwant a line containing: %s\ngot:\n%s", c.red, out)
			}
			if c.green == "" {
				return
			}
			for _, line := range strings.Split(out, "\n") {
				if strings.Contains(line, "Go = ") && strings.Contains(line, c.green) {
					t.Fatalf("the mutation also broke %s, so it is not anchored where it is named: %s", c.green, line)
				}
			}
		})
	}
}

// TestT1cAbsenceGateTeeth is what makes the absence side of the
// presence-and-absence pair evidence rather than bookkeeping.
//
// The absence side asserts that a conformance query for a substitution whose
// condition does not hold is refused by name. That assertion is worth nothing
// unless a query that answered nil and said nothing would be caught, so this
// deletes exactly that refusal and requires the absence subtest to go red — and
// requires the presence subtest, which the deletion does not touch, to stay
// green.
func TestT1cAbsenceGateTeeth(t *testing.T) {
	cases := []struct {
		// name is the case's name in the mutation manifest.
		name string
		// gate is the subtest that must go red.
		gate string
		// green is the subtest that must stay green.
		green string
		// old and new are the exact text rewritten on disk.
		old, new string
	}{
		{
			name:  "an absent conformance answered with a nil table",
			gate:  "TestT1cConditionalConformanceBothSides/the_condition_does_not_hold",
			green: "TestT1cConditionalConformanceBothSides/the_condition_holds",
			old:   "\twt, ok := ty.Conformance(p)\n\tif !ok {\n",
			new:   "\twt, ok := ty.Conformance(p)\n\t_ = ok\n\tif false {\n",
		},
	}

	// Null control, on the gate itself rather than on the differential:
	// both subtests must pass in an unmutated generated package before a
	// red one below is read as evidence.
	_, cleanDir := generate(t)
	ok, out := runDifferential(t, cleanDir)
	if !ok {
		t.Fatalf("null control RED: the unmutated generated package is not green:\n%s", out)
	}
	for _, c := range cases {
		for _, want := range []string{"--- PASS: " + c.gate, "--- PASS: " + c.green} {
			if !strings.Contains(out, want) {
				t.Fatalf("null control RED: %q is absent from the unmutated run, so the mutation below proves nothing:\n%s", want, out)
			}
		}
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out := mutateAndRun(t, c.old, c.new)
			if !strings.Contains(out, "--- FAIL: "+c.gate) {
				t.Fatalf("%s passed with the refusal deleted, so it does not discriminate:\n%s", c.gate, out)
			}
			if !strings.Contains(out, "--- PASS: "+c.green) {
				t.Fatalf("%s did not stay green, so the mutation is not anchored on the absence side:\n%s", c.green, out)
			}
		})
	}
}

// mutateAndRun rewrites the generated package on disk, reads the file back
// before believing the rewrite landed, and runs the generated package's own
// tests. It fails the case rather than reporting a survivor when the mutation
// never applied, when the package stopped building, or when the run passed.
func mutateAndRun(t *testing.T, old, new string) string {
	t.Helper()
	_, outDir := generate(t)
	path := filepath.Join(outDir, "swiftfixture.gen.go")
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), old) {
		t.Fatalf("the generated package does not contain\n%s\nso this mutation never applied and proves nothing", old)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(src), old, new, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	check, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(check), new) {
		t.Fatal("the mutation is not in the file on disk")
	}
	ok, out := runDifferential(t, outDir)
	if ok {
		t.Fatalf("the generated package passed under this mutation, so nothing gates it:\n%s", out)
	}
	if differentialNeverRan(out) {
		t.Fatalf("the mutated package failed before its tests ran, so this is a build error rather than a caught mutation:\n%s", out)
	}
	return out
}
