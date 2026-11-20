package fixture

import "runtime"

// A Reporter is the subset of testing.TB used by [Balance].
type Reporter interface {
	Helper()
	Errorf(format string, args ...any)
	Fatalf(format string, args ...any)
	Skipf(format string, args ...any)
}

// Balance runs a loop that owns nothing when it finishes and a deliberately
// leaking control of the same size, and requires the first to leave far fewer
// malloc blocks behind than the second.
//
// Each loop is measured across consecutive windows and judged on the smallest
// window growth so ambient allocator chunk growth does not masquerade as a
// per-cycle leak.
func Balance(r Reporter, n int, balanced, leaking func(n int)) {
	r.Helper()
	if n < balanceWindows {
		r.Fatalf("balance loop of %d cycles measures nothing in %d windows", n, balanceWindows)
		return
	}
	if _, err := LiveBlocks(); err != nil {
		r.Skipf("live block count unavailable: %v", err)
		return
	}
	window := n / balanceWindows
	// Warm whatever the allocator and Swift runtime grow on first use.
	balanced(window)
	balancedGrowth, balancedPer := floorGrowth(r, window, balanced)
	leakedGrowth, leakedPer := floorGrowth(r, window, leaking)

	if leakedGrowth-balancedGrowth < window/2 {
		r.Fatalf("leaking %d values grew the heap by %d blocks against %d balanced, "+
			"over %d windows: leaking=%v balanced=%v; "+
			"the measurement cannot see a leak it was handed, so it cannot see one it was not",
			window, leakedGrowth, balancedGrowth, balanceWindows, leakedPer, balancedPer)
		return
	}
	if balancedGrowth > footprintBound(window) {
		r.Errorf("balanced loop grew the heap by %d blocks in every one of %d windows of %d cycles, "+
			"want under %d; per-window growth was %v, and deliberately leaking grew it by %d",
			balancedGrowth, balanceWindows, window, footprintBound(window), balancedPer, leakedGrowth)
	}
}

func footprintBound(window int) int { return window / 20 }

const balanceWindows = 8

func floorGrowth(r Reporter, window int, loop func(n int)) (int, []int) {
	r.Helper()
	per := make([]int, 0, balanceWindows)
	floor := 0
	for w := 0; w < balanceWindows; w++ {
		g := blockGrowth(r, func() { loop(window) })
		per = append(per, g)
		if w == 0 || g < floor {
			floor = g
		}
	}
	return floor, per
}

func blockGrowth(r Reporter, f func()) int {
	r.Helper()
	runtime.GC()
	before, err := LiveBlocks()
	if err != nil {
		r.Fatalf("live blocks: %v", err)
		return 0
	}
	f()
	runtime.GC()
	after, err := LiveBlocks()
	if err != nil {
		r.Fatalf("live blocks: %v", err)
		return 0
	}
	return after - before
}
