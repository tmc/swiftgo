//go:build darwin && arm64

package b3release

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/swiftarray"
	"github.com/tmc/swiftgo/swifthashed"
	"github.com/tmc/swiftgo/swiftstring"
)

// childEnv names the case the child process runs. Its presence is what tells
// a process it is the child; the parent never sets it for itself.
const childEnv = "SWIFTGO_B3_OVERRELEASE"

// reached is printed on stdout AFTER the correct first release and BEFORE the
// second one.
//
// It is the whole reason this gate can tell a verdict from a corpse. A dead
// child on its own passes for a build failure, an allocation failure, a fault
// in setup, or a panic anywhere earlier; the marker is what says the child got
// as far as the over-release before it died.
const reached = "REACHED-THE-OVER-RELEASE"

// shapes are the four B3 value shapes that exist. Each has its own destroy
// witness, so each is measured separately rather than derived from another.
//
// A fifth shape, the indirect enum, is named by B3's row and has NO REFERENT
// IN THE FIXTURE: internal/fixture/fixture.swift declares no "indirect enum"
// and no "indirect case", so its payload is never boxed and there is nothing
// to over-release. That is a fixture gap, not an evidence gap -- the shape was
// not measured and found sound, it does not exist to measure.
var shapes = []string{"string", "array", "dictionary", "set"}

// TestB3OverReleaseFaults is B3's over-release direction: destroying a B3 value
// one time too many.
//
// The measurement, taken before this gate was written: all four shapes fault,
// five runs out of five, with the marker present every time. Nothing is
// invisible and nothing merely moves a refcount, so a fault is the instrument.
//
// The stack is the same on all four shapes and it is worth naming, because
// anyone who later goes looking for a Swift diagnostic here will not find one:
//
//	runtime.cgocall -> swiftcall.do -> swiftcall.CallIndirect -> Type.Destroy
//
// This is OUR code reading the value witness table off freed and poisoned
// storage, before any refcount is touched. It is not the Swift runtime's
// over-release diagnostic. There is no error to match and no message to test.
//
// The fault ADDRESS is deliberately not asserted. It is poison, not a
// contract, and it was measured moving across sessions, across shapes, and
// across two runs of the same case: 0xe7f2ab4bf5f987ee, 0xfffffffffffffff0
// (String, Array and Set), and 0x7cac1f19e2bea75b and 0xd71e77e23844af00 on
// two runs of the Dictionary case alone.
func TestB3OverReleaseFaults(t *testing.T) {
	if which := os.Getenv(childEnv); which != "" {
		runChild(t, which)
		return
	}
	for _, shape := range shapes {
		t.Run(shape, func(t *testing.T) {
			// The null control runs first and must survive. Without it a
			// dead process in the over case cannot be told from one that
			// died on the way to the second release.
			stdout, stderr, code := runCase(t, shape+"-balanced")
			if code != 0 {
				t.Fatalf("the balanced null control exited %d, so this shape dies without an over-release "+
					"and the over case below would prove nothing\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
			}
			if !strings.Contains(stdout, reached) {
				t.Fatalf("the balanced null control exited 0 without printing %q, so it never reached "+
					"the point the over case dies at\nstdout:\n%s", reached, stdout)
			}
			if strings.Contains(stderr, "SIGSEGV") {
				t.Fatalf("the balanced null control faulted, so a fault here says nothing about an "+
					"over-release\nstderr:\n%s", stderr)
			}

			stdout, stderr, code = runCase(t, shape+"-over")
			assertOverReleaseFault(t, stdout, stderr, code)
		})
	}
}

// assertOverReleaseFault is what an over-release must look like.
//
// All four assertions, as a conjunction. Never any two, never "or": a gate
// that accepts a disjunction is a gate that can pass on a path nobody meant,
// and it can fire a different member each run while looking stable.
//
// It is a function rather than four copies because the fifth shape asserts the
// same thing. Two copies of a load-bearing conjunction drift, and the drift is
// invisible: each copy goes on passing.
func assertOverReleaseFault(t *testing.T, stdout, stderr string, code int) {
	t.Helper()
	if !strings.Contains(stdout, reached) {
		t.Fatalf("the over case never printed %q, so it died before the second release and this "+
			"is not a measurement of an over-release\nstdout:\n%s\nstderr:\n%s", reached, stdout, stderr)
	}
	// Exit 2 alone would be no gate at all. Go exits 2 for an unrecovered
	// panic too, so on its own the exit code cannot tell a fault from a
	// panic in setup. Do not simplify these four assertions down to this one.
	if code != 2 {
		t.Fatalf("the over case exited %d, want 2\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	// The child is NOT signalled, which is why this reads the traceback
	// rather than the wait status. Go's runtime installs its own SIGSEGV
	// handler, prints the traceback and calls exit(2), so
	// WaitStatus.Signaled() is false and Signal() is not SIGSEGV. An
	// assertion on the wait status could never pass here, on any shape.
	first, _, _ := strings.Cut(stderr, "\n")
	if strings.TrimSpace(first) != "SIGSEGV: segmentation violation" {
		t.Fatalf("the over case's first stderr line is %q, want exactly "+
			"\"SIGSEGV: segmentation violation\"\nstderr:\n%s", first, stderr)
	}
	if !strings.Contains(stderr, "sigcode=2") {
		t.Fatalf("the over case did not report sigcode=2, so this is not an address-not-mapped "+
			"fault\nstderr:\n%s", stderr)
	}
}

// runCase runs one child case and returns its stdout, its stderr and its exit
// status. A child that could not be started at all is a fatal error rather
// than a nonzero status, so a harness failure cannot read as a fault.
func runCase(t *testing.T, which string) (stdout, stderr string, code int) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestB3OverReleaseFaults$")
	cmd.Env = append(os.Environ(), childEnv+"="+which)
	var out, errb strings.Builder
	cmd.Stdout = &out
	cmd.Stderr = &errb
	err := cmd.Run()
	stdout, stderr = out.String(), errb.String()
	if err != nil {
		exit, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("could not run the %s child: %v", which, err)
		}
		code = exit.ExitCode()
		if code < 0 {
			t.Fatalf("the %s child was killed by a signal rather than exiting: %v\nstderr:\n%s",
				which, exit.ProcessState, stderr)
		}
	}
	if strings.Contains(stdout, "--- SKIP") || strings.Contains(stdout, "no tests to run") {
		t.Fatalf("the %s child skipped rather than running, and a skip is not evidence:\n%s", which, stdout)
	}
	return stdout, stderr, code
}

// runChild is the child half. Each case builds its shape, releases it once --
// which is correct and must survive -- prints the marker, and then, in the
// "-over" cases only, releases it a second time.
//
// The "-over" cases print a survival line after the second release. Reaching
// that line is a measurement too: it would say this shape does not fault, and
// the parent's assertions would then fail on the exit code with the survival
// text in hand.
func runChild(t *testing.T, which string) {
	switch which {
	case "string-balanced":
		s := heapString(t)
		must(t, s.Release())
		fmt.Println(reached)
	case "string-over":
		s := heapString(t)
		must(t, s.Release())
		fmt.Println(reached)
		fmt.Println("second release returned", s.Release(), "-- survived")

	case "array-balanced":
		v := array(t)
		must(t, v.Release())
		fmt.Println(reached)
	case "array-over":
		v := array(t)
		must(t, v.Release())
		fmt.Println(reached)
		fmt.Println("second release returned", v.Release(), "-- survived")

	case "dictionary-balanced":
		v, _ := dictionary(t)
		must(t, v.Close())
		fmt.Println(reached)
	case "dictionary-over":
		v, dup := dictionary(t)
		must(t, v.Close())
		fmt.Println(reached)
		fmt.Println("second close returned", dup.Close(), "-- survived")

	case "set-balanced":
		v, _ := set(t)
		must(t, v.Close())
		fmt.Println(reached)
	case "set-over":
		v, dup := set(t)
		must(t, v.Close())
		fmt.Println(reached)
		fmt.Println("second close returned", dup.Close(), "-- survived")

	default:
		// The fifth shape's cases live beside the shape, because it is
		// the only one that needs the fixture built. It reports whether
		// it recognised the name, so an unknown case is still fatal
		// rather than a child that silently does nothing and exits 0 --
		// which the parent would read as a balanced control surviving.
		if !b3fRunChild(t, which) {
			t.Fatalf("unknown child case %q", which)
		}
	}
}

// heapString returns a String in the heap form. The inline form holds no
// storage and Release does nothing to it, so an inline String would measure
// an over-release of nothing.
func heapString(t *testing.T) swiftstring.String {
	s, err := swiftstring.FromUTF8("a string long enough to need heap storage, well past fifteen bytes")
	must(t, err)
	if s.Object == 0 {
		t.Fatal("inline form: nothing to over-release")
	}
	return s
}

// array returns a four-element [Int] Array. The elements are written rather
// than left as whatever the allocator handed back, so destroy runs over
// defined storage.
func array(t *testing.T) swiftarray.Value {
	b, err := swiftarray.NewBuilder("Si")
	must(t, err)
	v, err := b.Build(4, func(elements unsafe.Pointer) {
		for i := range 4 {
			*(*int)(unsafe.Add(elements, uintptr(i)*b.Stride())) = i
		}
	})
	must(t, err)
	if v.Word() == 0 {
		t.Fatal("empty singleton: nothing to over-release")
	}
	return v
}

// dictionary returns one Value and a COPY of it.
//
// Close has a pointer receiver and zeroes what it closed, so a second Close
// through the same variable returns "close of a zero Value" and measures
// nothing at all. The copy is what B3's row calls double-destroying a copy,
// and it is the shape a generated caller produces.
func dictionary(t *testing.T) (swifthashed.Value, swifthashed.Value) {
	v, err := swifthashed.NewDictionary(swifthashed.Int, swifthashed.Int,
		[]any{1, 2, 3}, []any{10, 20, 30})
	must(t, err)
	return v, v
}

// set returns one Value and a COPY of it, for the reason dictionary gives.
func set(t *testing.T) (swifthashed.Value, swifthashed.Value) {
	v, err := swifthashed.NewSet(swifthashed.Int, []any{1, 2, 3})
	must(t, err)
	return v, v
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
}
