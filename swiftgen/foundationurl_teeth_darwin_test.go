//go:build darwin && swiftgenmutation

package swiftgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestV1URLMutationTeeth is V1's gate over the Foundation.URL binding: a
// resilient aggregate this package allocates from a FOREIGN module's type
// metadata, initializes with a String argument, reads properties back from,
// and destroys through the type's own witness.
//
// Each case is a way V1 could be wrong while every symbol still resolves,
// every plan still validates, and the package still compiles.
//
// The runner is [runFoundationURLMutationTeeth]: null control first, generation into a
// fresh throwaway directory, the artifact re-read off disk, [build failed] and
// --- SKIP rejected, "=== RUN <gate>" required, and the live tree digested
// before and after.
//
// Which caught each case — an assertion with a number, or a fault — is LOGGED
// per case rather than assumed. Three of the four are arranged so that a
// number moves, because the fourth kind of mistake this slice is about, an
// over-release, is measured to present as a crash and never as a count.
func TestV1URLMutationTeeth(t *testing.T) {
	runFoundationURLMutationTeeth(t, []foundationURLMutation{
		{
			// V1-1. THE AGGREGATE ARGUMENT DESTROYED TWICE.
			//
			// The measured contract is @in_guaranteed: the caller
			// allocates the buffer, the callee only borrows it, and
			// the caller destroys it exactly once. This runs the
			// type's own destroy witness over the value after each
			// property read, so Close's destroy is a SECOND one over
			// storage whose contents were already released.
			//
			// The case can show the mistake, and the reason it can
			// is TestV1URLIsNotPOD, which runs first in the same
			// package and requires URL's value witness flags to say
			// non-POD. Over a POD value both destroys would be
			// no-ops and this mutation would be invisible.
			//
			// It is caught by a FAULT rather than by an assertion,
			// and that is the honest expectation: the deinitializer
			// counter of an over-released object never reaches two,
			// because the object is already gone. The gate named is
			// therefore TestDifferential, which is the first thing
			// in the package to read a property and so the first
			// thing the over-release reaches; naming a later gate
			// would be naming a test that never ran.
			name: "the aggregate argument destroyed twice",
			gate: "TestDifferential",
			old: `	ret := swiftstring.String{CountAndFlags: uint64(result.R1), Object: result.R2}
	text, err := ret.GoString()
	if err != nil {
		return "", err
	}
	if err := ret.Release(); err != nil {
		return "", err
	}
	return text, nil
}

func (v *URL) RelativePath() (string, error) {`,
			new: `	ret := swiftstring.String{CountAndFlags: uint64(result.R1), Object: result.R2}
	text, err := ret.GoString()
	if err != nil {
		return "", err
	}
	if err := ret.Release(); err != nil {
		return "", err
	}
	_ = v.value.Type().Destroy(v.value.Pointer())
	return text, nil
}

func (v *URL) RelativePath() (string, error) {`,
		},
		{
			// V1-2. THE FOREIGN TYPE'S METADATA TAKEN FROM THE WRONG
			// MODULE.
			//
			// Everything this binding knows about URL's storage —
			// how many bytes it is, how to destroy it — comes at run
			// time from URL's metadata accessor, reached by name.
			// The name carries the MODULE, and a name rooted in the
			// wrong one is well formed and resolves: Swift.String's
			// accessor is $sSSMa and Foundation.URL's is
			// $s10Foundation3URLVMa, and both are in the process.
			//
			// So the mistake is silent at the point it is made. The
			// buffer is then sized from String's witness rather than
			// URL's, the initializer writes a URL into it, and the
			// destroy at Close runs STRING's witness over URL bytes.
			//
			// This is the case that says a metadata accessor must be
			// mangled in the type's own module and not in the module
			// whose interface happens to declare the member — which
			// for both CoreAI routes are different modules.
			// The gate named is TestDifferential and not
			// TestV1URLIsNotPOD, for the reason F2's second case
			// names TestDifferential: run, the differential reaches
			// the binding first and the process dies inside Close
			// with SIGBUS, so the later gate never executes. Naming
			// it would be naming a test that never ran.
			name: "a foreign type's metadata taken from the wrong module",
			gate: "TestDifferential",
			old:  `{"$s10Foundation3URLVMa", &lib.symURLMetadata},`,
			new:  `{"$sSSMa", &lib.symURLMetadata},`,
		},
		{
			// V1-3. THE AGGREGATE NEVER DESTROYED.
			//
			// The leak direction, and the one this slice can assert
			// with a NUMBER: Close drops the storage without running
			// the destroy witness. Every property still answers
			// correctly and the differential stays green, because a
			// leaked URL and a destroyed one produce the same
			// string; what moves is the process's live malloc block
			// count, by one block per value that was not destroyed.
			//
			// TestV1URLOwnershipBalances measures both directions
			// off that count, so this mutation makes its BALANCED
			// direction read what its LEAKED direction reads.
			//
			// The dropped value is parked rather than abandoned. It
			// is still pinned, and the gate forces a collection
			// around every window; an unreachable pinned value is
			// "runtime.Pinner: found leaking pinned pointer", which
			// kills the child before the gate reports and scores
			// the arm as a fault. Parked, it leaks the Swift
			// allocation alone, and the assertion catches it.
			name: "the resilient aggregate never destroyed",
			gate: "TestV1URLOwnershipBalances",
			old: `	err := v.value.Destroy()
	v.value = nil
	return err`,
			new: `	retainedV1URLValues = append(retainedV1URLValues, v.value)
	v.value = nil
	return nil`,
		},
		{
			// V1-4. THE STRING RESULT'S ONE RELEASE SKIPPED, IN A
			// RECEIVER PROPERTY GETTER.
			//
			// Measured, and unchanged from the shape-driven path: a
			// String result arrives at +1, so the getter copies the
			// bytes into Go memory and then owes exactly one
			// release. V1 is the first slice to answer a String out
			// of a RECEIVER property, and the release is the half
			// the differential cannot see — a leaked String and a
			// released one are the same string.
			//
			// It is caught by an assertion with a number:
			// TestV1URLOwnershipBalances reads a property inside its
			// balanced loop, so one skipped release per call moves
			// the live block count by the loop's count.
			//
			// It stands in for the brief's "storage sized from
			// stride where size differs", which NO admitted type in
			// reach can show: URL is size 16 stride 16, and the
			// fixture's one receiver whose size and stride differ,
			// T3xPacked at 10 and 16, has roundUp16(size) == stride,
			// so the two sizings agree there too. A case that cannot
			// show the mistake must not gate, so that one is
			// reported as not landed rather than written as a tooth
			// that passes vacuously.
			name: "the String result's one release skipped in a receiver getter",
			gate: "TestV1URLOwnershipBalances",
			old: `	ret := swiftstring.String{CountAndFlags: uint64(result.R1), Object: result.R2}
	text, err := ret.GoString()
	if err != nil {
		return "", err
	}
	if err := ret.Release(); err != nil {
		return "", err
	}
	return text, nil
}

func (v *URL) RelativePath() (string, error) {`,
			new: `	ret := swiftstring.String{CountAndFlags: uint64(result.R1), Object: result.R2}
	text, err := ret.GoString()
	if err != nil {
		return "", err
	}
	return text, nil
}

func (v *URL) RelativePath() (string, error) {`,
		},
	})
}

// A foundationURLMutation is one way the URL binding could be wrong.
type foundationURLMutation struct {
	name string
	gate string
	old  string
	new  string
}

// runFoundationURLMutationTeeth applies each mutation to a freshly generated copy of
// the URL package and requires the named gate to go red.
func runFoundationURLMutationTeeth(t *testing.T, mutations []foundationURLMutation) {
	t.Helper()
	// Null control, first and always: every case below reads a red gate as
	// evidence, and that reading is valid only if a green one was
	// reachable from the same generated package.
	_, control := generateFoundationURLPackage(t)
	ok, out := runFoundationURLPackage(t, control)
	if !ok {
		t.Fatalf("null control RED: the unmutated generated package does not pass its own tests, so no mutation below proves anything:\n%s", out)
	}
	for _, m := range mutations {
		if !strings.Contains(out, "--- PASS: "+m.gate) {
			t.Fatalf("null control: %s did not pass in the unmutated package, so a red one after the mutation would prove nothing:\n%s", m.gate, out)
		}
	}

	before := liveTreeDigest(t)
	for _, m := range mutations {
		t.Run(m.name, func(t *testing.T) {
			_, dir := generateFoundationURLPackage(t)
			path := filepath.Join(dir, "foundation.gen.go")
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
			ok, out := runFoundationURLPackage(t, dir)
			if ok {
				t.Fatalf("the generated package still passed against a mutated binding, so %s has no teeth:\n%s", m.gate, out)
			}
			if why := foundationURLRunNotAResult(out); why != "" {
				t.Fatalf("the mutated package produced no result (%s), so this is a build error or a skip rather than a caught mutation:\n%s", why, out)
			}
			if !strings.Contains(out, "=== RUN   "+m.gate) {
				t.Fatalf("the mutated package failed before %s ran:\n%s", m.gate, out)
			}
			if strings.Contains(out, "--- SKIP: "+m.gate) {
				t.Fatalf("%s skipped in the mutated package, and a skip is not a pass:\n%s", m.gate, out)
			}
			if strings.Contains(out, "--- FAIL: "+m.gate) {
				t.Logf("caught by an assertion in %s", m.gate)
			} else {
				t.Logf("caught by a fault during %s, not by an assertion", m.gate)
			}
		})
	}
	// The mutation is supposed to have landed in a throwaway package under
	// testdata and nowhere else.
	if after := liveTreeDigest(t); after != before {
		t.Fatalf("the live tree changed while the teeth ran; a mutation escaped its throwaway directory")
	}
}
