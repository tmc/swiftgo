//go:build darwin

package fixture

import (
	"fmt"
	"sync"

	"github.com/ebitengine/purego"
)

// mallocStatistics mirrors malloc_statistics_t from <malloc/malloc.h>. The
// leading unsigned is followed by three size_t, so the compiler inserts four
// bytes of padding to align them.
type mallocStatistics struct {
	BlocksInUse   uint32
	_             uint32
	SizeInUse     uint64
	MaxSizeInUse  uint64
	SizeAllocated uint64
}

var malloc struct {
	once       sync.Once
	err        error
	zone       func() uintptr
	statistics func(zone uintptr, stats *mallocStatistics)
}

// LiveBlocks reports the number of blocks currently allocated in the process's
// default malloc zone.
//
// A Swift value a binding forgets to release is not on the Go heap, so
// runtime.MemStats cannot see it, and the resident set moves for too many
// unrelated reasons to be a measurement. A block count is what the leak is:
// each unreleased heap-backed Swift value leaves live blocks behind, so a
// leak of n moves this by O(n).
func LiveBlocks() (int, error) {
	malloc.once.Do(func() {
		lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			malloc.err = fmt.Errorf("dlopen libSystem: %w", err)
			return
		}
		purego.RegisterLibFunc(&malloc.zone, lib, "malloc_default_zone")
		purego.RegisterLibFunc(&malloc.statistics, lib, "malloc_zone_statistics")
	})
	if malloc.err != nil {
		return 0, malloc.err
	}
	var stats mallocStatistics
	// Passing 0 (NULL) aggregates statistics across all malloc zones in the
	// process, including xzone/nanozone allocations on macOS 15+.
	malloc.statistics(0, &stats)
	return int(stats.BlocksInUse), nil
}
