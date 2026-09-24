// This file is carried beside the generated package rather than emitted with
// it, because what it measures is a property of THIS pair of receivers --
// Foundation.URL answering a Foundation.Data -- and swiftgen cannot know it
// for an arbitrary module.
//
// The generated differential beside it compares URL.dataRepresentation.count
// against the same expression compiled by Swift. A count is a real witness:
// every wrong-register arm measured for this getter answers an EMPTY Data, so
// the count goes to 0 and the comparison says so. What a count cannot see is
// a Data whose length survived but whose bytes did not, and it cannot see
// what became of the +1 answer afterwards.
//
// So this gate is the other two halves. TestDataRepresentationBytes compares
// every BYTE against Swift's own hex rendering of the same expression, read
// back through Data's subscript -- which the generated rows cannot reach,
// because ownedPropertyWitnesses walks properties and At is a subscript. And
// TestDataRepresentationOwnershipBalances is a COUNT in both directions: n
// answers read and closed leave the live malloc block count where it started,
// and the same n read and not closed leave it higher by at least n. Without
// the second direction the first would be consistent with a getter that
// allocated nothing, and with an answer that was never owned.

package foundation

import (
	"fmt"
	"testing"

	"github.com/tmc/swiftgo/swiftgen"
)

// dataResultReporter prefixes a differential failure the way the generated
// Data differential's does, so a parent screening a child run can tell an
// ordinary compared-value mismatch from a crash or a build failure.
type dataResultReporter struct{ *testing.T }

func (r dataResultReporter) Errorf(format string, args ...any) {
	r.T.Errorf("semantic mismatch: "+format, args...)
}

// dataResultPaths are the paths both sides build a URL from. The last is
// comfortably past the small-string limit, so its String is heap-backed and
// the Data its dataRepresentation answers is not held inline either.
var dataResultPaths = []string{
	"/tmp/swiftgo-v1",
	"/private/var/tmp",
	"/usr/share/a long component name/file.txt",
	"/private/var/tmp/swiftgo-data-result-a-path-comfortably-past-the-small-string-limit/leaf.dat",
}

// readDataRepresentation renders the bytes of one URL's dataRepresentation
// the way Swift's own map over Data does. An error from the binding is
// rendered rather than fatal, so a mutation that makes the call refuse is a
// compared value that differs from Swift's hex rather than an abort a parent
// cannot distinguish from a broken build.
func readDataRepresentation(path string) string {
	v, err := lib.NewURL(path)
	if err != nil {
		return "error: " + err.Error()
	}
	defer func() { _ = v.Close() }()
	d, err := v.DataRepresentation()
	if err != nil {
		return "error: " + err.Error()
	}
	defer func() { _ = d.Close() }()
	count, err := d.Count()
	if err != nil {
		return "error: " + err.Error()
	}
	out := ""
	for i := 0; i < count; i++ {
		b, err := d.At(i)
		if err != nil {
			return "error: " + err.Error()
		}
		out += fmt.Sprintf("%02x", b)
	}
	return out
}

// TestDataRepresentationBytes compares the bytes, not the length.
//
// Swift renders the same expression as hex through Data's own map; Go reads
// the answer back through the generated Data wrapper's Count and At, which
// take the two returned words as their direct self. A mutation that placed
// the words in the wrong order, or read one register where two were
// returned, answers an empty Data and fails the count too; a mutation that
// kept the length and lost the bytes is visible only here.
func TestDataRepresentationBytes(t *testing.T) {
	requireImage(t)
	comparisons := 0
	var cases []swiftgen.Case
	for _, path := range dataResultPaths {
		path := path
		cases = append(cases, swiftgen.Case{
			Name:  "URL.dataRepresentation.bytes:" + path,
			Swift: fmt.Sprintf("URL(fileURLWithPath: %q).dataRepresentation.map { String(format: \"%%02x\", $0) }.joined()", path),
			Go:    func() string { comparisons++; return readDataRepresentation(path) },
		})
	}
	swiftgen.Verify(dataResultReporter{t}, swiftgen.Config{Module: "Foundation"}, cases)
	if comparisons != len(dataResultPaths) {
		t.Errorf("semantic mismatch: compared %d rows, want %d; a row that never called the binding compares nothing", comparisons, len(dataResultPaths))
	}
	t.Logf("DATA-RESULT-BYTES work: comparisons=%d", comparisons)
}

// TestDataRepresentationNonEmpty states the number the rows rest on. Every
// wrong-register arm measured for this getter answers an empty Data, so a
// differential whose rows were all "" would be green while comparing
// nothing. The expectation is read independently: the URL's own
// absoluteString, which travels in the String file and not in these two
// registers.
func TestDataRepresentationNonEmpty(t *testing.T) {
	requireImage(t)
	// The work line is deferred and fixed, so it is emitted on the
	// error path and the compared path alike: a parent screens on it to
	// tell a test that reached its comparison from one that returned
	// before it, and a suffix that carried the count could not be
	// matched without knowing the count in advance.
	defer t.Logf("DATA-RESULT-NONEMPTY work: compared=1")
	v, err := lib.NewURL(dataResultPaths[3])
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = v.Close() }()
	d, err := v.DataRepresentation()
	if err != nil {
		t.Errorf("semantic mismatch: DataRepresentation: %v", err)
		return
	}
	defer func() { _ = d.Close() }()
	count, err := d.Count()
	if err != nil {
		t.Fatal(err)
	}
	abs, err := v.AbsoluteString()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("dataRepresentation.count=%d absoluteString=%q len=%d", count, abs, len(abs))
	if count != len(abs) {
		t.Errorf("semantic mismatch: dataRepresentation.count = %d, and the URL's own absoluteString is %d bytes", count, len(abs))
	}
}

// TestDataRepresentationOwnershipBalances is the two-directional ownership
// gate on the answer. The getter returns at +1: the two words it hands back
// are an owned Data the caller must destroy through Data's own value witness
// table. Direction one, BALANCED: n answers read and closed leave the live
// malloc block count where it started. Direction two, LEAKED: the same n read
// and NOT closed leave it higher by at least n. The second is what makes the
// first mean something -- without it, "the count did not move" would be
// consistent with a getter whose answer was never owned in the first place.
func TestDataRepresentationOwnershipBalances(t *testing.T) {
	requireImage(t)
	const n = 256
	blocks := func() int {
		got, err := swiftgen.LiveBlocks()
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	get := func() *Data {
		v, err := lib.NewURL(dataResultPaths[3])
		if err != nil {
			t.Fatal(err)
		}
		d, err := v.DataRepresentation()
		if err != nil {
			t.Fatal(err)
		}
		if err := v.Close(); err != nil {
			t.Fatal(err)
		}
		return d
	}
	// Warm every lazy allocation the first calls make, so the counts below
	// measure the loops and not Foundation's own one-time setup.
	for i := 0; i < 32; i++ {
		if err := get().Close(); err != nil {
			t.Fatal(err)
		}
	}

	// The balanced direction is judged on the floor over eight windows:
	// one window measures the allocator's own chunked growth as often as
	// it measures a leak, and a leak is paid for in every window.
	const cycles = 2048
	failed := t.Failed()
	floor, per := swiftgen.Footprint(t, cycles, func(cycles int) {
		for i := 0; i < cycles; i++ {
			if err := get().Close(); err != nil {
				t.Fatal(err)
			}
		}
	})
	balancedRed := !failed && t.Failed()

	held := make([]*Data, 0, n)
	before := blocks()
	for i := 0; i < n; i++ {
		held = append(held, get())
	}
	leaked := blocks() - before
	t.Logf("live block delta: closed floor=%+d windows=%v leaked=%+d over n=%d", floor, per, leaked, n)
	for _, d := range held {
		if err := d.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if leaked < n {
		t.Errorf("semantic mismatch: %d answers never closed moved the live block count by %+d, want at least %d; the count cannot tell a destroyed answer from a leaked one, so the balance says nothing", n, leaked, n)
	}
	if balancedRed {
		t.Errorf("semantic mismatch: answers read and closed moved the live block count by a floor of %+d in every window %v; the getter's +1 answer is not being destroyed", floor, per)
	}
	t.Logf("DATA-RESULT-OWNERSHIP work: iterations=%d", n)
}
