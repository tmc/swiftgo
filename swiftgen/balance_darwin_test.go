//go:build darwin

package swiftgen

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/ebitengine/purego"
)

// fakeReporter records what Balance said instead of failing the test that
// called it.
type fakeReporter struct {
	fatal []string
	errs  []string
	skip  []string
}

func (f *fakeReporter) Helper() {}
func (f *fakeReporter) Errorf(format string, args ...any) {
	f.errs = append(f.errs, fmt.Sprintf(format, args...))
}
func (f *fakeReporter) Fatalf(format string, args ...any) {
	f.fatal = append(f.fatal, fmt.Sprintf(format, args...))
}
func (f *fakeReporter) Skipf(format string, args ...any) {
	f.skip = append(f.skip, fmt.Sprintf(format, args...))
}

// TestBalanceRequiresACalibration gives [Balance]'s control its teeth. A
// footprint measurement that cannot see a leak it was handed cannot report
// the absence of one, so a leaking loop that does not leak must stop the
// comparison rather than let the balanced loop pass against it.
func TestBalanceRequiresACalibration(t *testing.T) {
	nothing := func(int) {}
	var r fakeReporter
	Balance(&r, 1000, nothing, nothing)
	if len(r.skip) > 0 {
		t.Skipf("live block count unavailable: %s", r.skip[0])
	}
	if len(r.fatal) != 1 || !strings.Contains(r.fatal[0], "cannot see a leak it was handed") {
		t.Fatalf("Balance accepted a control that leaks nothing: fatal=%q errs=%q", r.fatal, r.errs)
	}
}

// testMalloc leaks one malloc block per call, so a loop built out of it moves
// the same counter [Balance] reads by exactly the number of times it ran.
//
// The teeth below need a leak they control the shape of. A Swift value would
// give them one, but the shape is the point and not the language: the question
// is whether [Balance] can tell growth the cycles paid for from growth that
// merely happened during them, and a C block that is never freed is the
// smallest thing that answers it. It also answers it on every darwin host,
// including the ones with no Swift image to bind.
var testMalloc struct {
	once   sync.Once
	err    error
	malloc func(size uint64) uintptr
	sink   uintptr
}

func leakBlocks(t *testing.T, count int) {
	t.Helper()
	testMalloc.once.Do(func() {
		lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			testMalloc.err = err
			return
		}
		purego.RegisterLibFunc(&testMalloc.malloc, lib, "malloc")
	})
	if testMalloc.err != nil {
		t.Skipf("dlopen libSystem: %v", testMalloc.err)
	}
	for i := 0; i < count; i++ {
		testMalloc.sink += testMalloc.malloc(64)
	}
}

// balanceTeeth is the cycle count the teeth run at. It is small because they
// are about the discrimination and not about any binding, and it divides by
// [balanceWindows] into a window whose twentieth is a number a partial leak
// clears by a factor of five.
const balanceTeeth = 8000

// TestBalanceRedensOnAFullLeak is the tooth that keeps every other one honest.
// A discriminator that cannot fail is what the one before this replaced, so
// the first thing to establish about the floor is that a loop leaking one
// block per cycle does not survive it.
func TestBalanceRedensOnAFullLeak(t *testing.T) {
	var r fakeReporter
	Balance(&r, balanceTeeth, func(n int) { leakBlocks(t, n) }, func(n int) { leakBlocks(t, n) })
	if len(r.skip) > 0 {
		t.Skipf("live block count unavailable: %s", r.skip[0])
	}
	// The calibration fires first here and correctly: a balanced loop that
	// leaks as hard as the control leaves nothing for the comparison to
	// separate. Either channel is a red; a green is the failure.
	if len(r.fatal) == 0 && len(r.errs) == 0 {
		t.Fatalf("Balance passed a loop leaking one block per cycle")
	}
}

// TestBalanceRedensOnAPartialLeak is the case that justifies the second bound
// existing at all. The differential above it already catches a loop that leaks
// on most of its cycles, because such a loop drives the balanced growth up to
// the control's and leaves the two indistinguishable. What only an absolute
// bound catches is a binding that drops a block on some fraction of cycles,
// and one cycle in ten is the fraction this gate is built to see.
func TestBalanceRedensOnAPartialLeak(t *testing.T) {
	var r fakeReporter
	Balance(&r, balanceTeeth, func(n int) {
		for i := 0; i < n; i++ {
			if i%10 == 0 {
				leakBlocks(t, 1)
			}
		}
	}, func(n int) { leakBlocks(t, n) })
	if len(r.skip) > 0 {
		t.Skipf("live block count unavailable: %s", r.skip[0])
	}
	if len(r.fatal) > 0 {
		t.Fatalf("the control could not calibrate against a tenth-rate leak: %q", r.fatal)
	}
	if len(r.errs) != 1 || !strings.Contains(r.errs[0], "in every one of") {
		t.Fatalf("Balance passed a loop leaking one block every ten cycles: errs=%q", r.errs)
	}
}

// chunkResiduals replays the growth that made the bound this replaces
// unreadable: blocks that appear in a few windows and not in the rest, in
// quantities that do not depend on the cycle count. The values are measured,
// from consecutive windows on the host whose allocator does this, and the
// largest is the largest that host was ever seen to produce.
//
// [Balance] runs the balanced loop once to warm before it measures, so the
// first entry is consumed by that pass and eight remain for the windows.
var chunkResiduals = []int{5634, 2048, 0, 3074, 0, 512, 0, 4612, 0}

// TestBalanceStaysGreenAcrossChunkedAmbientGrowth is the tooth the bound this
// replaces would have failed. Growth of thousands of blocks arriving in some
// windows and not others is not a leak — nothing owns those blocks, which is
// what a live-allocation enumerator disagreeing with the block count by three
// orders of magnitude established — and a gate that reddens on it is reporting
// the host's allocator, not the binding's ownership.
//
// This is what makes the change a change of shape rather than of number: the
// same residuals that clear the old n/10 by a factor of two clear the floor
// entirely, because they are absent from a window and a leak cannot be.
func TestBalanceStaysGreenAcrossChunkedAmbientGrowth(t *testing.T) {
	var r fakeReporter
	window := 0
	Balance(&r, balanceTeeth, func(n int) {
		if window < len(chunkResiduals) {
			leakBlocks(t, chunkResiduals[window])
		}
		window++
	}, func(n int) { leakBlocks(t, n) })
	if len(r.skip) > 0 {
		t.Skipf("live block count unavailable: %s", r.skip[0])
	}
	if len(r.fatal) > 0 || len(r.errs) > 0 {
		t.Fatalf("Balance reddened on measured ambient chunk growth: fatal=%q errs=%q", r.fatal, r.errs)
	}
}

// TestFootprintRedensOnAPartialLeak is [Footprint]'s equivalent of the tooth
// above, and the one that matters: the callers that use it are gates that
// build a deliberate leak of their own, so they already establish that the
// counter can see a leak. What they do not establish, and what this does, is
// that the floor separates a leak from the host.
//
// One cycle in ten is the rate the gates this replaced were built to see, and
// the rate the injected control measured on the real query-methods gate:
// eight windows of 375 cycles grew by 38 blocks each, against a bound of 18.
func TestFootprintRedensOnAPartialLeak(t *testing.T) {
	var r fakeReporter
	Footprint(&r, balanceTeeth, func(n int) {
		for i := 0; i < n; i++ {
			if i%10 == 0 {
				leakBlocks(t, 1)
			}
		}
	})
	if len(r.skip) > 0 {
		t.Skipf("live block count unavailable: %s", r.skip[0])
	}
	if len(r.errs) != 1 || !strings.Contains(r.errs[0], "in every one of") {
		t.Fatalf("Footprint passed a loop leaking one block every ten cycles: errs=%q fatal=%q", r.errs, r.fatal)
	}
}

// TestFootprintRedensOnAFullLeak states the easy case as something that can
// fail, because a discriminator that cannot fail is what this one replaced.
func TestFootprintRedensOnAFullLeak(t *testing.T) {
	var r fakeReporter
	Footprint(&r, balanceTeeth, func(n int) { leakBlocks(t, n) })
	if len(r.skip) > 0 {
		t.Skipf("live block count unavailable: %s", r.skip[0])
	}
	if len(r.errs) == 0 && len(r.fatal) == 0 {
		t.Fatal("Footprint passed a loop leaking one block per cycle")
	}
}

// TestFootprintStaysGreenAcrossChunkedAmbientGrowth is the tooth the six
// hand-rolled gates would have failed, and one of them did: under load the
// query-methods gate measured windows of [512 1301 512] against a bound of
// n/10 and called 512-block allocator chunks a semantic mismatch. The
// residuals here are the same measured ones [Balance] is tested against, and
// every one of them clears that gate's old bound while none survives a floor.
func TestFootprintStaysGreenAcrossChunkedAmbientGrowth(t *testing.T) {
	var r fakeReporter
	window := 0
	Footprint(&r, balanceTeeth, func(n int) {
		if window < len(chunkResiduals) {
			leakBlocks(t, chunkResiduals[window])
		}
		window++
	})
	if len(r.skip) > 0 {
		t.Skipf("live block count unavailable: %s", r.skip[0])
	}
	if len(r.fatal) > 0 || len(r.errs) > 0 {
		t.Fatalf("Footprint reddened on measured ambient chunk growth: fatal=%q errs=%q", r.fatal, r.errs)
	}
}

// TestFootprintRefusesALoopItCannotWindow keeps the shape honest at the small
// end: a cycle count that does not divide into [balanceWindows] measures
// nothing, and reporting nothing as a green is this repository's most common
// bug.
func TestFootprintRefusesALoopItCannotWindow(t *testing.T) {
	var r fakeReporter
	Footprint(&r, balanceWindows-1, func(int) {})
	if len(r.fatal) != 1 || !strings.Contains(r.fatal[0], "measures nothing") {
		t.Fatalf("Footprint accepted a loop too small to window: fatal=%q errs=%q", r.fatal, r.errs)
	}
}
