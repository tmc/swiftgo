//go:build darwin && swiftgenmutation

package swiftgen

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestB4InOutAndThrowsMutationTeeth is B4's gate over the generated inout and
// throwing bindings.
//
// Each case is one of the five ways the slice could be wrong while every
// symbol still resolves and every plan still validates. Value comparisons
// catch the placement decisions; fixture counters catch ownership decisions
// that leave the same visible value.
//
// The runner names the generated test each case must redden, rather than
// crediting any non-zero exit. A mutation that stops the package compiling is
// rejected, and so is one whose gate skipped: neither is evidence.
func TestB4InOutAndThrowsMutationTeeth(t *testing.T) {
	runB4MutationTeeth(t, []b4Mutation{
		{
			// M1. The whole difference between inout and by-value at
			// the call site. Measured under controlled variation:
			// inoutInt(inout Int) does ldr/add/str through x0 where
			// byValInt(Int) reads x0, so handing it the value makes
			// it dereference an integer. The differential is the
			// gate because it is the first thing to make the call.
			name: "the inout argument passed as the value instead of its address",
			gate: "TestDifferential",
			old: `	args = append(args, swiftcall.Int(uintptr(unsafe.Pointer(&p0io))))
	_, err := planIncrementScalarInout.Execute(lib.symIncrementScalarInout, 0, 0, args)`,
			new: `	args = append(args, swiftcall.Int(p0io[0]))
	_, err := planIncrementScalarInout.Execute(lib.symIncrementScalarInout, 0, 0, args)`,
		},
		{
			// M2. The error register suppressed, at the place B4
			// threaded it: the plan is what says x21 carries an
			// error for this callee. The trampoline still zeroes and
			// reads the register, and the call still returns; the
			// binding simply stops being told. swifterrorxVoid has
			// no result at all, so threw-or-not is its entire
			// answer and Swift's own answer is the expectation.
			name: "the throwing plan's error register suppressed",
			gate: "TestB4VoidThrowDiscriminator",
			old: `	Symbol: "$s12swiftfixture15swifterrorxVoidyySiKF",
	Args: []swiftcall.ArgSpec{
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
	},
	Result: swiftcall.ResultSpec{Kind: swiftcall.ResultNone},
	Throws: true,
}`,
			new: `	Symbol: "$s12swiftfixture15swifterrorxVoidyySiKF",
	Args: []swiftcall.ArgSpec{
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
	},
	Result: swiftcall.ResultSpec{Kind: swiftcall.ResultNone},
}`,
		},
		{
			// M3. The writeback skipped. The call still happens and
			// the callee still writes through the address; what is
			// dropped is the one statement that makes the write the
			// caller's. Nothing faults, every symbol resolves, and
			// the caller's variable simply never changes.
			name: "the inout writeback skipped",
			gate: "TestB4InOutWritebackHappensOncePerCall",
			old: `		panic(fmt.Sprintf("swiftfixture: IncrementScalarInout: %v", err))
	}
	*a = int(p0io[0])`,
			new: `		panic(fmt.Sprintf("swiftfixture: IncrementScalarInout: %v", err))
	}
	_ = p0io`,
		},
		{
			// M5. Repeat the non-trivial inout with the same replacement.
			// The final Val is still right, so the ordinary differential
			// agrees with Swift; the destroy counter moves twice and is the
			// only observable that distinguishes the duplicate call.
			name: "the non-trivial inout binding called twice",
			gate: "TestB4NonTrivialInOutDestroysOnce",
			old: `	_, err := planSwiftinoutxReplaceTracker.Execute(lib.symSwiftinoutxReplaceTracker, 0, 0, args)
	if err != nil {`,
			new: `	_, err := planSwiftinoutxReplaceTracker.Execute(lib.symSwiftinoutxReplaceTracker, 0, 0, args)
	if err == nil {
		_, err = planSwiftinoutxReplaceTracker.Execute(lib.symSwiftinoutxReplaceTracker, 0, 0, args)
	}
	if err != nil {`,
		},
		{
			// M4. The error box released twice. Measured directly:
			// with an instrumented error class, one release runs the
			// deinit and a second segfaults. Every value the package
			// returns is still right, and the differential still
			// agrees with Swift about which calls threw, up to the
			// point where the process dies.
			name: "the thrown error released twice",
			gate: "TestDifferential",
			old: `	if result.Err != 0 {
		thrown := swiftruntime.ExtractError(result.Err)
		lib.runtime.ErrorRelease(result.Err)
		var zero int
		return zero, fmt.Errorf("swiftfixture: SwifterrorxBoxed: %w", thrown)`,
			new: `	if result.Err != 0 {
		thrown := swiftruntime.ExtractError(result.Err)
		lib.runtime.ErrorRelease(result.Err)
		lib.runtime.ErrorRelease(result.Err)
		var zero int
		return zero, fmt.Errorf("swiftfixture: SwifterrorxBoxed: %w", thrown)`,
		},
	})
}

// A b4Mutation rewrites one span of the generated package and names the
// generated test that must go red for it.
type b4Mutation struct {
	name string
	gate string
	old  string
	new  string
}

// runB4MutationTeeth generates the package once per case, rewrites the named
// span, reads the file back, and requires the named gate to have run and
// failed.
//
// It differs from [runMutationTeeth] in requiring a named gate rather than the
// differential. Ownership mutations can leave the printed result unchanged,
// so crediting "the package failed somewhere" would credit a build error and
// would not say which gate has the teeth.
func runB4MutationTeeth(t *testing.T, mutations []b4Mutation) {
	t.Helper()
	// Null control. Every case below reads a red gate as evidence, and that
	// reading is valid only if a green one was reachable from the same
	// generated package.
	_, control := generate(t)
	if ok, out := runDifferential(t, control); !ok {
		t.Fatalf("null control RED: the unmutated generated package does not pass its own "+
			"tests, so no mutation below proves anything:\n%s", out)
	} else {
		for _, m := range mutations {
			if !strings.Contains(out, "--- PASS: "+m.gate) {
				t.Fatalf("null control: %s did not pass in the unmutated package, so a red "+
					"one after the mutation would prove nothing:\n%s", m.gate, out)
			}
		}
	}

	before := liveTreeDigest(t)
	for _, m := range mutations {
		t.Run(m.name, func(t *testing.T) {
			_, outDir := generate(t)
			path := filepath.Join(outDir, "swiftfixture.gen.go")
			src, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if n := strings.Count(string(src), m.old); n != 1 {
				t.Fatalf("the generated package contains the mutated span %d times, want exactly 1: "+
					"a span that is not unique rewrites something this case does not name", n)
			}
			if err := os.WriteFile(path, []byte(strings.Replace(string(src), m.old, m.new, 1)), 0o644); err != nil {
				t.Fatal(err)
			}
			// Read the artifact back before believing a survivor: a
			// rewrite that never landed makes an untested binding
			// look tested.
			check, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(check), m.new) {
				t.Fatalf("mutation %q is not in the file on disk", m.new)
			}
			ok, out := runDifferential(t, outDir)
			if ok {
				t.Fatalf("the generated package still passed against a mutated binding, "+
					"so %s has no teeth:\n%s", m.gate, out)
			}
			if b4GateNeverRan(out, m.gate) {
				t.Fatalf("the mutated package failed before %s ran, so this is a build error "+
					"or a skip rather than a caught mutation:\n%s", m.gate, out)
			}
			if strings.Contains(out, "--- FAIL: "+m.gate) {
				t.Logf("caught by an assertion in %s", m.gate)
			} else {
				t.Logf("caught by a fault during %s, not by an assertion", m.gate)
			}
			// The mutation is supposed to have landed in a throwaway
			// package under testdata and nowhere else. Checking says
			// so rather than assuming it: a runner that rewrote a
			// tracked source would leave every later case measuring
			// a tree nobody meant to change, and the damage would
			// outlive the run.
			if after := liveTreeDigest(t); after != before {
				t.Fatalf("the live tree changed during this mutation: %s -> %s", before, after)
			}
			if os.Getenv("SWIFTGO_B4_TEETH_EVIDENCE") != "" {
				t.Logf("EVIDENCE %s\n%s", m.gate, b4Evidence(out, m.gate))
			}
		})
	}
}

// b4Evidence is the excerpt of a mutated run that shows the named gate
// running and the run failing. It is printed only when
// SWIFTGO_B4_TEETH_EVIDENCE is set, because the whole output of a faulted run
// is thousands of lines.
func b4Evidence(out, gate string) string {
	lines := strings.Split(out, "\n")
	var keep []string
	for i, l := range lines {
		switch {
		case strings.Contains(l, "=== RUN   "+gate),
			strings.Contains(l, "--- FAIL: "+gate),
			strings.HasPrefix(l, "FAIL"),
			strings.HasPrefix(l, "SIGSEGV"),
			strings.Contains(l, "signal SIGSEGV"),
			strings.Contains(l, "fatal error:"):
			keep = append(keep, l)
			if strings.Contains(l, "=== RUN   "+gate) {
				for _, n := range lines[i+1:] {
					if strings.HasPrefix(n, "=== ") || strings.HasPrefix(n, "--- ") {
						break
					}
					keep = append(keep, n)
				}
			}
		}
	}
	return strings.Join(keep, "\n")
}

// b4GateNeverRan reports whether the run never reached the named gate: a build
// failure, a vet failure, a package the constraints excluded, or a gate that
// skipped. Each of those exits non-zero or reports nothing, so a tooth that
// credited them would credit a mutation that was never executed.
func b4GateNeverRan(out, gate string) bool {
	for _, marker := range []string{"[build failed]", "[setup failed]", "build constraints exclude", "typecheck"} {
		if strings.Contains(out, marker) {
			return true
		}
	}
	if strings.Contains(out, "--- SKIP: "+gate) {
		return true
	}
	return !strings.Contains(out, "=== RUN   "+gate)
}

// liveTreeDigest is a content digest of the sources a mutation must not touch:
// this package's own Go files and the Swift fixture. testdata is excluded
// because that is where each case's throwaway package is generated and
// rewritten.
func liveTreeDigest(t *testing.T) string {
	t.Helper()
	h := sha256.New()
	for _, root := range []string{".", filepath.Join("..", "internal", "fixture")} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == "testdata" {
					return fs.SkipDir
				}
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			fmt.Fprintf(h, "%s %x\n", path, sha256.Sum256(data))
			return nil
		})
		if err != nil {
			t.Fatalf("digest %s: %v", root, err)
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}
