//go:build darwin && ownershipprobe

package coreaidelegates

// This file is a diagnostic probe, not a gate. It exists to answer one
// question left open by the ownership diagnosis: WHAT allocates the 512-block
// chunks that TestStringOwnershipBalance counts. That the growth is not a leak
// is settled by three independent measurements. That it is "allocator arena
// behaviour" is an inference from 512-alignment and a plateau, and an inference
// repeated is still an inference.
//
// It asserts nothing. A probe that fails cannot be read, and every number here
// is wanted whatever it is.
//
// The probe deliberately does NOT call swiftgen.LiveBlocks. LiveBlocks returns
// one field of a four-field struct from one of the process's several malloc
// zones, and both of those choices are candidate explanations. Reading the
// struct independently here means a disagreement with swiftgen's numbers is
// visible rather than inherited.

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"runtime/pprof"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/swiftstring"
)

const attrText = "a string comfortably past the fifteen-byte inline limit"

// mallocStatistics mirrors malloc_statistics_t from <malloc/malloc.h>: an
// unsigned followed by three size_t, so four bytes of padding align them.
//
// swiftgen/balance_darwin.go:15 declares the same shape and reads only
// BlocksInUse. The other three fields are the attribution: 512 blocks of real
// allocation move SizeInUse by 512 times a block size, and 512 blocks of
// bookkeeping do not.
type mallocStatistics struct {
	BlocksInUse   uint32
	_             uint32
	SizeInUse     uint64
	MaxSizeInUse  uint64
	SizeAllocated uint64
}

var libc struct {
	once        sync.Once
	err         error
	defaultZone func() uintptr
	statistics  func(zone uintptr, stats *mallocStatistics)
	allZones    func(task uint32, reader uintptr, addresses **uintptr, count *uint32) int32
	zoneName    func(zone uintptr) string
	mallocSize  func(size uint64) uintptr
	free        func(p uintptr)
	relief      func(zone uintptr, goal uint64) uint64
	zonePrint   func(zone uintptr, verbose int32)
	getpid      func() int32
}

func loadLibc(t *testing.T) {
	t.Helper()
	libc.once.Do(func() {
		lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			libc.err = fmt.Errorf("dlopen libSystem: %w", err)
			return
		}
		purego.RegisterLibFunc(&libc.defaultZone, lib, "malloc_default_zone")
		purego.RegisterLibFunc(&libc.statistics, lib, "malloc_zone_statistics")
		purego.RegisterLibFunc(&libc.allZones, lib, "malloc_get_all_zones")
		purego.RegisterLibFunc(&libc.zoneName, lib, "malloc_get_zone_name")
		purego.RegisterLibFunc(&libc.mallocSize, lib, "malloc")
		purego.RegisterLibFunc(&libc.free, lib, "free")
		purego.RegisterLibFunc(&libc.relief, lib, "malloc_zone_pressure_relief")
		purego.RegisterLibFunc(&libc.zonePrint, lib, "malloc_zone_print")
		purego.RegisterLibFunc(&libc.getpid, lib, "getpid")
	})
	if libc.err != nil {
		t.Fatalf("load libSystem: %v", libc.err)
	}
}

// zones returns every malloc zone in the process, in the order the allocator
// reports them, with its name. The first is the default zone: malloc_get_all_zones
// documents index 0 as the default, which is checked against
// malloc_default_zone below rather than assumed.
func zones(t *testing.T) []uintptr {
	t.Helper()
	var arr *uintptr
	var count uint32
	if kr := libc.allZones(0, 0, &arr, &count); kr != 0 {
		t.Fatalf("malloc_get_all_zones: kern_return %d", kr)
	}
	if arr == nil || count == 0 {
		t.Fatalf("malloc_get_all_zones returned %d zones", count)
	}
	return append([]uintptr(nil), unsafe.Slice(arr, count)...)
}

// snapshot is every zone's full statistics at one instant, keyed by the zone
// pointer so a zone that appears or disappears between snapshots is visible as
// such rather than as a shifted index.
type snapshot struct {
	order []uintptr
	name  map[uintptr]string
	stat  map[uintptr]mallocStatistics
}

func takeSnapshot(t *testing.T) snapshot {
	t.Helper()
	s := snapshot{name: map[uintptr]string{}, stat: map[uintptr]mallocStatistics{}}
	for _, z := range zones(t) {
		var st mallocStatistics
		libc.statistics(z, &st)
		s.order = append(s.order, z)
		s.name[z] = libc.zoneName(z)
		s.stat[z] = st
	}
	return s
}

// measure runs f between two snapshots, with a GC on either side exactly as
// swiftgen.Balance does, and reports every zone's deltas.
func measure(t *testing.T, f func()) (before, after snapshot) {
	t.Helper()
	runtime.GC()
	before = takeSnapshot(t)
	f()
	runtime.GC()
	after = takeSnapshot(t)
	return before, after
}

func report(t *testing.T, label string, before, after snapshot) {
	t.Helper()
	seen := map[uintptr]bool{}
	for _, z := range after.order {
		seen[z] = true
		b, existed := before.stat[z]
		a := after.stat[z]
		blocks := int64(a.BlocksInUse) - int64(b.BlocksInUse)
		size := int64(a.SizeInUse) - int64(b.SizeInUse)
		alloc := int64(a.SizeAllocated) - int64(b.SizeAllocated)
		note := ""
		if !existed {
			note = " ZONE IS NEW"
		}
		if blocks != 0 || size != 0 || alloc != 0 || !existed {
			per := "n/a"
			if blocks != 0 {
				per = fmt.Sprintf("%.1f", float64(size)/float64(blocks))
			}
			t.Logf("%-34s zone=%-24s blocks%+8d sizeInUse%+12d sizeAllocated%+12d bytes/block=%s%s",
				label, after.name[z], blocks, size, alloc, per, note)
		}
	}
	for _, z := range before.order {
		if !seen[z] {
			t.Logf("%-34s zone=%-24s ZONE DISAPPEARED", label, before.name[z])
		}
	}
}

// attrLoops are the loops measured. The last two are the discriminators that
// the earlier probe did not have: a loop that touches no Swift at all but
// churns the same allocator, and one that churns nothing but the Go heap.
//
// If plain C malloc/free churn produces the same 512-block chunks, the
// mechanism is the allocator's and has nothing to do with the bindings, the
// generator, or Swift.
func attrLoops(t *testing.T) []struct {
	name string
	run  func(n int)
} {
	return []struct {
		name string
		run  func(n int)
	}{
		{"nothing", func(n int) {
			for i := 0; i < n; i++ {
				runtime.KeepAlive(i)
			}
		}},
		{"deviceArchitectureName", func(n int) {
			for i := 0; i < n; i++ {
				if _, err := lib.AIModelDeviceArchitectureName(); err != nil {
					t.Fatal(err)
				}
			}
		}},
		{"FromUTF8 never released (leak)", func(n int) {
			for i := 0; i < n; i++ {
				if _, err := swiftstring.FromUTF8(attrText); err != nil {
					t.Fatal(err)
				}
			}
		}},
		{"C malloc/free, no Swift", func(n int) {
			for i := 0; i < n; i++ {
				libc.free(libc.mallocSize(64))
			}
		}},
		{"Go heap only", func(n int) {
			for i := 0; i < n; i++ {
				_ = make([]byte, 64)
			}
		}},
	}
}

// TestProbeZoneAttribution asks which zone the growth is in and whether real
// memory came with it.
//
// Three distinguishable answers, and they are not variations on one story:
//
//   - Blocks grow in the default zone and SizeInUse grows by a plausible block
//     size times the block count. Then 512 real allocations are live, and the
//     question becomes who holds them -- a cache, not bookkeeping.
//   - Blocks grow and SizeInUse does not move with them. Then the count is not
//     counting live user allocations, and no bound on it describes ownership.
//   - The growth is in a zone that is not malloc_default_zone. Then the gate is
//     reading a number that does not contain what it is trying to bound, and
//     the arena inference is wrong about even the location.
func TestProbeZoneAttribution(t *testing.T) {
	requireImage(t)
	loadLibc(t)

	dz := libc.defaultZone()
	all := zones(t)
	for i, z := range all {
		mark := ""
		if z == dz {
			mark = "  <- malloc_default_zone, the one the gate reads"
		}
		t.Logf("zone[%d] %#x %q%s", i, z, libc.zoneName(z), mark)
	}
	if len(all) > 0 && all[0] != dz {
		t.Logf("NOTE: zone[0] is not the default zone; index-based reasoning about zones is unsafe here")
	}

	for _, loop := range attrLoops(t) {
		loop.run(20000) // warm, as Balance does
		for rep := 0; rep < 4; rep++ {
			before, after := measure(t, func() { loop.run(20000) })
			report(t, fmt.Sprintf("%s rep=%d", loop.name, rep), before, after)
		}
	}
}

// TestProbeChunkBoundary catches a chunk as it appears and reports the full
// statistics on either side of it, rather than a difference.
//
// A difference cannot distinguish 512 new live allocations from a count that
// jumped. The absolute numbers can: if SizeAllocated steps by a round mapping
// size in the same window that BlocksInUse steps by 512, the step is the
// allocator taking a new region, and the 512 is how many blocks that region is
// carved into -- which would name the mechanism.
func TestProbeChunkBoundary(t *testing.T) {
	requireImage(t)
	loadLibc(t)
	call := attrLoops(t)[1]

	// NOT libc.defaultZone(): malloc_get_all_zones does not report the pointer
	// malloc_default_zone returns, so keying by it silently reads a zero value
	// out of the map and prints a table of zeroes. The zone whose statistics
	// actually move is the enumerated DefaultMallocZone, and the difference
	// between those two pointers is the subject of TestProbeZoneIdentity.
	dz := zones(t)[0]

	call.run(20000)
	for w := 0; w < 24; w++ {
		before, after := measure(t, func() { call.run(20000) })
		b, a := before.stat[dz], after.stat[dz]
		d := int64(a.BlocksInUse) - int64(b.BlocksInUse)
		flag := ""
		if d >= 512 {
			flag = "  <- CHUNK"
		}
		t.Logf("window=%2d blocks %8d -> %8d (%+6d)  sizeInUse %12d -> %12d (%+9d)  sizeAllocated %12d -> %12d (%+9d)%s",
			w, b.BlocksInUse, a.BlocksInUse, d,
			b.SizeInUse, a.SizeInUse, int64(a.SizeInUse)-int64(b.SizeInUse),
			b.SizeAllocated, a.SizeAllocated, int64(a.SizeAllocated)-int64(b.SizeAllocated), flag)
	}
}

// TestProbeZoneIdentity asks what the gate is actually reading.
//
// malloc_get_all_zones did not report the pointer malloc_default_zone returns,
// which means the two are not trivially the same object. If their statistics
// disagree, then swiftgen.LiveBlocks and the enumerated DefaultMallocZone are
// counting different populations, and every number in the gate is about
// whichever one this test names.
func TestProbeZoneIdentity(t *testing.T) {
	requireImage(t)
	loadLibc(t)

	dz := libc.defaultZone()
	var dstat mallocStatistics
	libc.statistics(dz, &dstat)
	t.Logf("malloc_default_zone()      = %#x %q", dz, libc.zoneName(dz))
	t.Logf("  blocks=%d sizeInUse=%d maxSizeInUse=%d sizeAllocated=%d",
		dstat.BlocksInUse, dstat.SizeInUse, dstat.MaxSizeInUse, dstat.SizeAllocated)

	for i, z := range zones(t) {
		var st mallocStatistics
		libc.statistics(z, &st)
		t.Logf("malloc_get_all_zones()[%d] = %#x %q  same-pointer=%v", i, z, libc.zoneName(z), z == dz)
		t.Logf("  blocks=%d sizeInUse=%d maxSizeInUse=%d sizeAllocated=%d",
			st.BlocksInUse, st.SizeInUse, st.MaxSizeInUse, st.SizeAllocated)
	}
}

// TestProbeTimeVersusWork is the control that decides the mechanism, and it is
// the one every earlier measurement lacked.
//
// The zone statistics are process-wide, so a window's growth is whatever the
// WHOLE PROCESS netted while the window ran -- every Go runtime thread, every
// libdispatch or ObjC background thread, not only the loop. If that is the
// mechanism, growth is a function of the window's DURATION and not of its work,
// and a loop that does nothing but take the same amount of wall clock will show
// the same chunks.
//
// A wrong answer is unambiguous and visible in the same table: if sleeping
// grows nothing while the call loop grows chunks at equal duration, the growth
// is caused by the calls after all and background threads are exonerated.
func TestProbeTimeVersusWork(t *testing.T) {
	requireImage(t)
	loadLibc(t)
	dz := zones(t)[0]
	call := attrLoops(t)[1]

	// Time the work loop first so the sleeping control can be given the same
	// duration rather than a guessed one.
	call.run(20000)
	start := time.Now()
	call.run(20000)
	dur := time.Since(start)
	t.Logf("20000 calls take %v; the sleeping control sleeps exactly that long", dur)

	grow := func(f func()) int64 {
		runtime.GC()
		var b mallocStatistics
		libc.statistics(dz, &b)
		f()
		runtime.GC()
		var a mallocStatistics
		libc.statistics(dz, &a)
		return int64(a.BlocksInUse) - int64(b.BlocksInUse)
	}

	var work, idle, longIdle []int64
	for rep := 0; rep < 12; rep++ {
		work = append(work, grow(func() { call.run(20000) }))
		idle = append(idle, grow(func() { time.Sleep(dur) }))
		longIdle = append(longIdle, grow(func() { time.Sleep(20 * dur) }))
	}
	t.Logf("20000 calls          growth=%v", work)
	t.Logf("sleep(%v) growth=%v", dur, idle)
	t.Logf("sleep(%v) growth=%v", 20*dur, longIdle)
}

// TestProbeReclaim is the direct test of the one hypothesis the other numbers
// point at, and it needs no story about allocator internals.
//
// Every measurement so far says the residual is REAL memory (SizeInUse moves
// with it), caused by the LOOP (sleeping twenty times longer grows nothing),
// and of exactly the size the loop transiently allocated and released: 64.0
// bytes per block for a loop that mallocs and frees 64 bytes, 24 for the
// binding. That is the signature of blocks the loop already freed which the
// counter has not yet reconciled -- not of blocks anyone still owns.
//
// malloc_zone_pressure_relief forces the zone to reconcile and return free
// memory. So:
//
//   - If the growth disappears after pressure relief, the blocks were already
//     freed when the gate counted them. The gate is counting deferred
//     reclamation, nothing owns the memory, and no bound on this number can
//     describe ownership at all.
//   - If the growth survives pressure relief, it is genuinely live and someone
//     holds it. That is a different finding and a much more serious one, and it
//     would refute everything above.
//
// The leak control is measured the same way in the same run: a real leak must
// SURVIVE relief, or the test cannot tell the two apart and proves nothing.
func TestProbeReclaim(t *testing.T) {
	requireImage(t)
	loadLibc(t)
	dz := zones(t)[0]

	blocks := func() int64 {
		var st mallocStatistics
		libc.statistics(dz, &st)
		return int64(st.BlocksInUse)
	}

	for _, loop := range attrLoops(t) {
		loop.run(20000)
		var before, after []int64
		for rep := 0; rep < 8; rep++ {
			runtime.GC()
			b := blocks()
			loop.run(20000)
			runtime.GC()
			raw := blocks() - b
			libc.relief(dz, 0)
			runtime.GC()
			net := blocks() - b
			before = append(before, raw)
			after = append(after, net)
		}
		t.Logf("%-32s growth as the gate measures it   = %v", loop.name, before)
		t.Logf("%-32s growth after pressure relief     = %v", loop.name, after)
	}
}

// TestProbeThreads tests the last hypothesis that survives.
//
// The residual is live memory that pressure relief will not reclaim, caused by
// running the loop and not by elapsed time. One thing fits that shape without
// anyone leaking: making foreign calls makes the Go runtime create OS threads,
// and pthread_create allocates in the default zone and keeps it for the
// thread's life. Threads plateau -- a runtime stops needing new ones -- which
// is the plateau, and they are created in bursts, which is the quantum.
//
// A wrong answer is visible in the same two rows: if the thread count is flat
// across a window that grew a chunk, threads are not the mechanism and I have
// not named it.
func TestProbeThreads(t *testing.T) {
	requireImage(t)
	loadLibc(t)
	dz := zones(t)[0]

	blocks := func() int64 {
		var st mallocStatistics
		libc.statistics(dz, &st)
		return int64(st.BlocksInUse)
	}
	threads := func() int { return pprof.Lookup("threadcreate").Count() }

	call := attrLoops(t)[1]
	call.run(20000)
	for w := 0; w < 16; w++ {
		runtime.GC()
		b, tb := blocks(), threads()
		call.run(20000)
		runtime.GC()
		a, ta := blocks(), threads()
		flag := ""
		if a-b >= 512 {
			flag = "  <- CHUNK"
		}
		if ta != tb {
			flag += "  <- THREADS CHANGED"
		}
		t.Logf("window=%2d blocks%+7d  threads %d -> %d (%+d)%s", w, a-b, tb, ta, ta-tb, flag)
	}
}

// TestProbeZonePrint asks the allocator to describe itself, rather than asking
// it for one number and inferring the rest.
//
// malloc_zone_print writes a per-size-class and per-region breakdown to the
// process's stderr: how many regions the zone holds, and in each size class how
// many blocks are in use and how many are free. That is the attribution the
// statistics struct cannot give. Printed before and after a window that grows,
// so the difference names the size class the residual lands in.
func TestProbeZonePrint(t *testing.T) {
	requireImage(t)
	loadLibc(t)
	dz := zones(t)[0]
	call := attrLoops(t)[1]

	call.run(20000)
	runtime.GC()
	var b mallocStatistics
	libc.statistics(dz, &b)
	fmt.Fprintf(os.Stderr, "\n===== BEFORE: blocks=%d sizeInUse=%d =====\n", b.BlocksInUse, b.SizeInUse)
	libc.zonePrint(dz, 1)

	for w := 0; w < 8; w++ {
		call.run(20000)
	}
	runtime.GC()
	var a mallocStatistics
	libc.statistics(dz, &a)
	fmt.Fprintf(os.Stderr, "\n===== AFTER 8 windows: blocks=%d (%+d) sizeInUse=%d (%+d) =====\n",
		a.BlocksInUse, int64(a.BlocksInUse)-int64(b.BlocksInUse),
		a.SizeInUse, int64(a.SizeInUse)-int64(b.SizeInUse))
	libc.zonePrint(dz, 1)
}

// TestProbeFFIOnly names the mechanism, if the earlier tables are read across
// rather than down.
//
// Every loop that grew chunks makes foreign calls through purego:
// deviceArchitectureName, FromUTF8, and the C malloc/free loop, which contains
// no Swift whatsoever. Every loop that grew nothing makes none: "nothing" and
// "Go heap only". The common factor of the growing loops is not Swift, not
// strings, and not ownership -- it is crossing the FFI boundary.
//
// getpid is the discriminator, because it is the cheapest possible test of that
// claim: a libSystem call that allocates NOTHING, takes no arguments, and
// returns an integer. syscall.Getpid is the same question asked without purego,
// so the pair separates "crossing into C" from "crossing through purego".
//
// If neither grows, the FFI reading is wrong and the growth needs something
// only the allocating calls do. If getpid grows and syscall.Getpid does not,
// the residual belongs to the call machinery and the gate is measuring its own
// instrument.
func TestProbeFFIOnly(t *testing.T) {
	requireImage(t)
	loadLibc(t)
	dz := zones(t)[0]

	blocks := func() int64 {
		var st mallocStatistics
		libc.statistics(dz, &st)
		return int64(st.BlocksInUse)
	}
	grow := func(f func()) int64 {
		runtime.GC()
		b := blocks()
		f()
		runtime.GC()
		return blocks() - b
	}

	loops := []struct {
		name string
		run  func(n int)
	}{
		{"purego getpid (allocates nothing)", func(n int) {
			for i := 0; i < n; i++ {
				_ = libc.getpid()
			}
		}},
		{"syscall.Getpid (no purego)", func(n int) {
			for i := 0; i < n; i++ {
				_ = syscall.Getpid()
			}
		}},
		{"pure Go call", func(n int) {
			for i := 0; i < n; i++ {
				_ = identity(i)
			}
		}},
	}
	for _, loop := range loops {
		loop.run(20000)
		var got []int64
		for rep := 0; rep < 12; rep++ {
			got = append(got, grow(func() { loop.run(20000) }))
		}
		t.Logf("%-36s growth=%v", loop.name, got)
	}
}

//go:noinline
func identity(i int) int { return i }

// TestProbeFreeListCounted is the last discriminator, and unlike the others it
// needs no story about allocator internals at all -- only arithmetic.
//
// Everything measured says the residual is live memory, of exactly the size the
// loop transiently allocated and released, that pressure relief will not
// reclaim. There are two remaining readings and they make opposite predictions:
//
//   - The residual blocks are OCCUPIED. Then allocating k more blocks of that
//     size must raise BlocksInUse by k, because the new blocks need new room.
//   - The residual blocks are FREE but counted as in use. Then allocating k
//     more blocks of that size raises BlocksInUse by roughly ZERO, because the
//     allocator satisfies them from exactly the blocks already counted.
//
// The k blocks are kept, not freed, so a zero here cannot be the measurement
// missing them: the same counter reports 20000 for 20000 kept strings.
func TestProbeFreeListCounted(t *testing.T) {
	requireImage(t)
	loadLibc(t)
	dz := zones(t)[0]

	blocks := func() int64 {
		var st mallocStatistics
		libc.statistics(dz, &st)
		return int64(st.BlocksInUse)
	}

	const k = 512
	churn := func(n int) {
		for i := 0; i < n; i++ {
			libc.free(libc.mallocSize(64))
		}
	}

	// Build a residual first, and say how big it is, so a zero below is read
	// against a residual that exists rather than against nothing.
	churn(20000)
	runtime.GC()
	base := blocks()
	churn(20000)
	runtime.GC()
	residual := blocks() - base
	t.Logf("residual after a churn window: %+d blocks", residual)

	// Now take k blocks of the same size and KEEP them.
	runtime.GC()
	b := blocks()
	kept := make([]uintptr, 0, k)
	for i := 0; i < k; i++ {
		kept = append(kept, libc.mallocSize(64))
	}
	runtime.GC()
	a := blocks()
	t.Logf("kept %d fresh 64-byte blocks: BlocksInUse %+d (occupied predicts %+d, free-but-counted predicts ~0)",
		k, a-b, k)

	// And the calibration that makes the number above readable: the same k
	// blocks taken at a size no loop here has ever touched cannot be served
	// from anyone's free list, so it must cost k.
	runtime.GC()
	b2 := blocks()
	var odd []uintptr
	for i := 0; i < k; i++ {
		odd = append(odd, libc.mallocSize(1040))
	}
	runtime.GC()
	a2 := blocks()
	t.Logf("kept %d fresh 1040-byte blocks (a size no loop touched): BlocksInUse %+d, must be %+d",
		k, a2-b2, k)

	for _, p := range kept {
		libc.free(p)
	}
	for _, p := range odd {
		libc.free(p)
	}
}

// TestProbeFreeListCountedGated is TestProbeFreeListCounted with the hole
// closed. That run measured a residual of 0 and then asked what allocating into
// the residual costs, which is a question about nothing: the chunks are
// intermittent, so a test that assumes one appeared can report a confident
// number about an empty heap.
//
// Here the residual is EARNED before it is interrogated -- windows run until
// one grows a chunk, and if none does the test says so instead of measuring.
func TestProbeFreeListCountedGated(t *testing.T) {
	requireImage(t)
	loadLibc(t)
	dz := zones(t)[0]

	blocks := func() int64 {
		var st mallocStatistics
		libc.statistics(dz, &st)
		return int64(st.BlocksInUse)
	}
	call := attrLoops(t)[1]
	call.run(20000)

	residual := int64(0)
	attempts := 0
	for ; attempts < 40 && residual < 512; attempts++ {
		runtime.GC()
		b := blocks()
		call.run(20000)
		runtime.GC()
		residual = blocks() - b
	}
	if residual < 512 {
		t.Logf("NO CHUNK in %d windows; this run cannot answer the question and is not reporting a number", attempts)
		return
	}
	t.Logf("earned a residual of %+d blocks in window %d", residual, attempts)

	// The residual's blocks averaged about 24 bytes, so 24 is the size asked
	// for. If those blocks are free and merely counted as in use, these come
	// out of them and cost nothing.
	const k = 512
	runtime.GC()
	b := blocks()
	kept := make([]uintptr, 0, k)
	for i := 0; i < k; i++ {
		kept = append(kept, libc.mallocSize(24))
	}
	runtime.GC()
	a := blocks()
	t.Logf("kept %d fresh 24-byte blocks against a residual of %d: BlocksInUse %+d", k, residual, a-b)
	t.Logf("  occupied predicts %+d; free-but-counted predicts ~0", k)
	for _, p := range kept {
		libc.free(p)
	}
}

// TestProbeStepTrace stops asking what the residual IS and watches it arrive.
//
// Every hypothesis about a mechanism has been refuted from outside: not another
// zone, not bookkeeping without bytes, not background threads, not deferred
// reclamation, not the FFI crossing, not free blocks counted as in use. What is
// left is to sample the counter DURING a window instead of across it, which no
// earlier measurement did -- they all read it twice and subtracted, and a
// difference cannot show whether the change arrived smoothly or in one step.
//
// A per-cycle leak accumulates smoothly: every sample is a little higher than
// the last. A quantum arrives as a single step of a fixed size at one moment
// with flat samples on both sides. Those are not two descriptions of one curve;
// they are visibly different traces, and the trace decides between them without
// any appeal to allocator internals.
func TestProbeStepTrace(t *testing.T) {
	requireImage(t)
	loadLibc(t)
	dz := zones(t)[0]

	blocks := func() int64 {
		var st mallocStatistics
		libc.statistics(dz, &st)
		return int64(st.BlocksInUse)
	}

	const samples = 200
	const per = 100 // 200 * 100 = the 20000-cycle window the gate uses

	for attempt := 0; attempt < 8; attempt++ {
		runtime.GC()
		start := blocks()
		prev := start
		var steps []string
		for s := 0; s < samples; s++ {
			for i := 0; i < per; i++ {
				if _, err := lib.AIModelDeviceArchitectureName(); err != nil {
					t.Fatal(err)
				}
			}
			now := blocks()
			if now != prev {
				steps = append(steps, fmt.Sprintf("cycle=%d %+d", (s+1)*per, now-prev))
				prev = now
			}
		}
		runtime.GC()
		end := blocks()
		t.Logf("attempt=%d total%+d over %d cycles, in %d steps: %v",
			attempt, end-start, samples*per, len(steps), steps)
	}
}

// TestProbeHeapAttribution is the one attributor left that does not depend on
// reasoning about the allocator from outside it: ask the system's own heap
// inspector what the live allocations ARE, by class and size, before and after
// a window that grows a chunk.
//
// heap(1) reports live blocks grouped by size and by Objective-C or Swift class.
// If a class or size bucket gains 512 entries across a window whose counter
// gained 512, that names the owner outright. If nothing gains 512, the chunk is
// not attributable to any class heap knows about, and that negative is worth
// as much: it would mean the residual is allocator-internal and no measurement
// from inside this process is going to name it.
func TestProbeHeapAttribution(t *testing.T) {
	requireImage(t)
	loadLibc(t)
	dz := zones(t)[0]

	blocks := func() int64 {
		var st mallocStatistics
		libc.statistics(dz, &st)
		return int64(st.BlocksInUse)
	}
	heap := func(tag string) string {
		out, err := exec.Command("heap", "--guessNonObjects", strconv.Itoa(os.Getpid())).CombinedOutput()
		if err != nil {
			t.Logf("heap %s: %v (this host may not permit self-inspection)", tag, err)
		}
		return string(out)
	}

	call := attrLoops(t)[1]
	call.run(20000)

	before := heap("before")
	residual := int64(0)
	for attempt := 0; attempt < 40 && residual < 512; attempt++ {
		runtime.GC()
		b := blocks()
		call.run(20000)
		runtime.GC()
		residual = blocks() - b
	}
	if residual < 512 {
		t.Logf("NO CHUNK earned; not reporting a heap diff about a window that did not grow")
		return
	}
	after := heap("after")
	t.Logf("earned a residual of %+d blocks; diffing heap by count", residual)

	// The raw totals, before any parsing of mine. A parser that silently drops
	// heap's lines would report "heap does not see the growth" when what
	// happened is that I could not read heap's output, and those two conclusions
	// are opposite.
	for _, ln := range strings.Split(before, "\n") {
		if strings.Contains(ln, "Total") || strings.Contains(ln, "All zones") || strings.Contains(ln, "DefaultMallocZone") {
			t.Logf("heap BEFORE raw: %s", strings.TrimSpace(ln))
		}
	}
	for _, ln := range strings.Split(after, "\n") {
		if strings.Contains(ln, "Total") || strings.Contains(ln, "All zones") || strings.Contains(ln, "DefaultMallocZone") {
			t.Logf("heap AFTER  raw: %s", strings.TrimSpace(ln))
		}
	}

	// Parse "COUNT BYTES ... NAME" lines and report only buckets that moved,
	// largest movement first, so a 512-entry gain is impossible to miss and a
	// table of noise is not printed as if it were evidence.
	counts := func(s string) map[string]int {
		m := map[string]int{}
		for _, line := range strings.Split(s, "\n") {
			f := strings.Fields(line)
			if len(f) < 3 {
				continue
			}
			n, err := strconv.Atoi(strings.ReplaceAll(f[0], ",", ""))
			if err != nil {
				continue
			}
			m[strings.Join(f[2:], " ")] += n
		}
		return m
	}
	b, a := counts(before), counts(after)
	type mv struct {
		name string
		d    int
	}
	var moved []mv
	for k, v := range a {
		if d := v - b[k]; d != 0 {
			moved = append(moved, mv{k, d})
		}
	}
	sort.Slice(moved, func(i, j int) bool { return moved[i].d > moved[j].d })
	if len(moved) == 0 {
		t.Logf("heap reports NO bucket moved across a window the counter says grew %+d", residual)
	}
	for i, m := range moved {
		if i >= 15 {
			break
		}
		t.Logf("  %+7d  %s", m.d, m.name)
	}
}

// TestProbeHeapSeesALeak is the control without which TestProbeHeapAttribution
// proves nothing, and it is the same discipline swiftgen.Balance already applies
// to itself at verify.go:286: a measurement that cannot see a leak it was
// handed cannot vouch for the absence of one it was not.
//
// heap reported 2 new live nodes across a window in which BlocksInUse reported
// 2050 new blocks. Read alone that is ambiguous: either the 2050 are not live
// allocations, or heap cannot see this process's allocations at all. So heap is
// handed 20000 deliberately leaked Swift strings and asked to count them.
//
// If heap gains about 20000 nodes, it sees leaks, and its blindness to the
// chunks is a fact about the chunks. If it gains nothing, heap is the blind
// instrument and the earlier result must be thrown away rather than reported.
func TestProbeHeapSeesALeak(t *testing.T) {
	requireImage(t)
	loadLibc(t)
	dz := zones(t)[0]

	blocks := func() int64 {
		var st mallocStatistics
		libc.statistics(dz, &st)
		return int64(st.BlocksInUse)
	}
	nodes := func() (int, int) {
		out, err := exec.Command("heap", "--guessNonObjects", strconv.Itoa(os.Getpid())).CombinedOutput()
		if err != nil {
			t.Logf("heap: %v", err)
		}
		re := regexp.MustCompile(`All zones: ([0-9,]+) nodes \(([0-9,]+) bytes\)`)
		m := re.FindStringSubmatch(string(out))
		if m == nil {
			t.Fatalf("could not read heap's total line; the parse, not the heap, would be the finding")
		}
		n, _ := strconv.Atoi(strings.ReplaceAll(m[1], ",", ""))
		b, _ := strconv.Atoi(strings.ReplaceAll(m[2], ",", ""))
		return n, b
	}

	// Keep the strings reachable from Go, so that what is measured is a leak of
	// Swift storage and not a Go value the collector is entitled to reclaim.
	var held []any
	runtime.GC()
	n0, b0 := nodes()
	c0 := blocks()
	for i := 0; i < 20000; i++ {
		s, err := swiftstring.FromUTF8(attrText)
		if err != nil {
			t.Fatal(err)
		}
		held = append(held, s)
	}
	runtime.GC()
	n1, b1 := nodes()
	c1 := blocks()
	runtime.KeepAlive(held)

	t.Logf("20000 deliberately leaked Swift strings:")
	t.Logf("  heap          %d -> %d nodes (%+d), %d -> %d bytes (%+d)", n0, n1, n1-n0, b0, b1, b1-b0)
	t.Logf("  BlocksInUse   %d -> %d (%+d)", c0, c1, c1-c0)
	t.Logf("  heap sees the leak: %v", n1-n0 > 15000)
}
