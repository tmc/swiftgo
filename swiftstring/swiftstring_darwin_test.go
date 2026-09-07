//go:build darwin && arm64

// The tests here are the measurement behind the large-string paths. A test
// that builds a String in Go and reads it back in Go proves only that the Go
// code agrees with itself; every case below either hands the String to Swift
// or reads one Swift produced.

package swiftstring_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/internal/corecoverage"
	"github.com/tmc/swiftgo/internal/dl"
	fixturebuild "github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftstring"
)

var libPath string

func TestMain(m *testing.M) {
	if path := os.Getenv("SWIFTGO_CORE_FIXTURE"); path != "" {
		if os.Getenv("SWIFTGO_CORE_LIBRARY") == "" {
			fmt.Fprintln(os.Stderr, "SWIFTGO_CORE_FIXTURE requires SWIFTGO_CORE_LIBRARY")
			os.Exit(1)
		}
		libPath = path
		os.Exit(corecoverage.Run(m, libPath))
	}

	// Cached by the fixture's content and the compiler's version.
	// See internal/fixture: the mutation runner's children would
	// otherwise each rebuild an unchanged 3195-line file.
	dir, err := fixturebuild.Build()
	if err != nil {
		fmt.Fprintf(os.Stderr, "fixture: %v\n", err)
		os.Exit(1)
	}
	libPath = filepath.Join(dir, "libswiftfixture.dylib")
	os.Exit(corecoverage.Run(m, libPath))
}

// Fixture symbols. Each takes or returns a String under the ordinary
// convention: two words in x0 and x1, borrowed at +0 for a parameter and
// owned at +1 for a result.
const (
	utf8CountSym   = "$s12swiftfixture21swiftstringxUTF8CountySiSSF"
	checksumSym    = "$s12swiftfixture20swiftstringxChecksumySiSSF"
	makeLongSym    = "$s12swiftfixture20swiftstringxMakeLongySSSiF"
	makeBridgedSym = "$s12swiftfixture23swiftstringxMakeBridgedSSyF"
)

// fixture resolves a fixture symbol. The handle is deliberately not closed:
// a resolved symbol stays valid only while the library is mapped.
func fixture(t *testing.T, symbol string) uintptr {
	t.Helper()
	handle, err := dl.Dlopen(libPath, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatalf("Dlopen: %v", err)
	}
	sym, err := dl.Dlsym(handle, symbol)
	if err != nil {
		t.Fatalf("Dlsym %s: %v", symbol, err)
	}
	return sym
}

// callWithString passes s to a fixture function taking a String at +0 and
// returning an Int. Ownership does not transfer, so the caller still releases.
func callWithString(t *testing.T, sym uintptr, s swiftstring.String) uintptr {
	t.Helper()
	args := [7]uintptr{uintptr(s.CountAndFlags), s.Object}
	r1, _, _, _, err := swiftcall.Call(sym, 0, &args, 2)
	if err != nil {
		t.Fatalf("Call: %v", err)
	}
	return r1
}

func checksum(s string) uintptr {
	var total uintptr
	for i := 0; i < len(s); i++ {
		total += uintptr(s[i])
	}
	return total
}

// TestFromUTF8Native builds Strings in Go and lets Swift judge them. A count
// alone would pass for a String whose bytes are wrong, so the checksum runs
// too, and every case includes multi-byte text: a binding that truncates at a
// rune boundary produces a plausible count and a wrong sum.
func TestFromUTF8Native(t *testing.T) {
	countSym := fixture(t, utf8CountSym)
	sumSym := fixture(t, checksumSym)

	inputs := []string{
		"",
		"hello",
		"café",                       // five bytes, still inline
		"123456789012345",            // fifteen bytes, the inline maximum
		"1234567890123456",           // sixteen, the first heap-backed size
		strings.Repeat("café😀;", 40), // long, and multi-byte throughout
		strings.Repeat("a", 100000),  // long enough to exercise a real allocation
	}
	for _, in := range inputs {
		name := in
		if len(name) > 20 {
			name = fmt.Sprintf("len%d", len(in))
		}
		t.Run(name, func(t *testing.T) {
			s, err := swiftstring.FromUTF8(in)
			if err != nil {
				t.Fatalf("FromUTF8: %v", err)
			}
			defer func() {
				if err := s.Release(); err != nil {
					t.Errorf("Release: %v", err)
				}
			}()
			if got, want := callWithString(t, countSym, s), uintptr(len(in)); got != want {
				t.Errorf("Swift utf8.count = %d, want %d", got, want)
			}
			if got, want := callWithString(t, sumSym, s), checksum(in); got != want {
				t.Errorf("Swift checksum = %d, want %d", got, want)
			}
		})
	}
}

// TestGoStringNative reads Strings Swift built. The native case is heap-backed
// and the bridged case is an NSString wearing a String's clothes; their object
// words are tagged differently and neither points at its own text, so reading
// both is what separates asking the stdlib from dereferencing a word.
func TestGoStringNative(t *testing.T) {
	tests := []struct {
		name string
		sym  string
		args int
		arg  uintptr
		want string
	}{
		{"native", makeLongSym, 1, 30, expectedLong(30)},
		{"bridged", makeBridgedSym, 0, 0, "bridged-café😀-string-long-enough"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sym := fixture(t, tt.sym)
			args := [7]uintptr{tt.arg}
			r1, r2, _, _, err := swiftcall.Call(sym, 0, &args, tt.args)
			if err != nil {
				t.Fatalf("Call: %v", err)
			}
			s := swiftstring.String{CountAndFlags: uint64(r1), Object: r2}
			got, err := s.GoString()
			if err != nil {
				t.Fatalf("GoString: %v", err)
			}
			// The copy must outlive the Swift value. Releasing before
			// the comparison is what catches an extraction that
			// aliased the storage instead of copying out of it.
			if err := s.Release(); err != nil {
				t.Fatalf("Release: %v", err)
			}
			if got != tt.want {
				t.Errorf("GoString() = %q, want %q", got, tt.want)
			}
		})
	}
}

// expectedLong mirrors swiftstringxMakeLong. Spelling the expectation in Go
// rather than asking Swift for it means the test compares two independently
// produced strings.
func expectedLong(repeats int) string {
	var b strings.Builder
	for i := 0; i < repeats; i++ {
		fmt.Fprintf(&b, "swiftgo-%d-café😀;", i)
	}
	return b.String()
}

// TestRoundTripThroughSwift sends a Go string into Swift and reads back what
// Swift returns, so construction and extraction check each other.
func TestRoundTripThroughSwift(t *testing.T) {
	sym := fixture(t, makeLongSym)
	args := [7]uintptr{7}
	r1, r2, _, _, err := swiftcall.Call(sym, 0, &args, 1)
	if err != nil {
		t.Fatalf("Call: %v", err)
	}
	swiftMade := swiftstring.String{CountAndFlags: uint64(r1), Object: r2}
	text, err := swiftMade.GoString()
	if err != nil {
		t.Fatalf("GoString: %v", err)
	}
	if err := swiftMade.Release(); err != nil {
		t.Fatalf("Release: %v", err)
	}

	goMade, err := swiftstring.FromUTF8(text)
	if err != nil {
		t.Fatalf("FromUTF8: %v", err)
	}
	defer goMade.Release()
	if got, want := callWithString(t, fixture(t, checksumSym), goMade), checksum(text); got != want {
		t.Errorf("checksum of round-tripped String = %d, want %d", got, want)
	}
}

// TestExtractionBalance returns and reads many Strings Swift built. The
// extracted text is correct whether or not the returned String and the
// intermediate utf8CString buffer are released, so only the footprint sees the
// two releases this path owes.
func TestExtractionBalance(t *testing.T) {
	if testing.Short() {
		t.Skip("allocation loop")
	}
	sym := fixture(t, makeLongSym)
	want := expectedLong(4)

	read := func(n int) {
		for i := 0; i < n; i++ {
			args := [7]uintptr{4}
			r1, r2, _, _, err := swiftcall.Call(sym, 0, &args, 1)
			if err != nil {
				t.Fatalf("Call: %v", err)
			}
			s := swiftstring.String{CountAndFlags: uint64(r1), Object: r2}
			got, err := s.GoString()
			if err != nil {
				t.Fatalf("GoString: %v", err)
			}
			if got != want {
				t.Fatalf("iteration %d: GoString = %q", i, got)
			}
			if err := s.Release(); err != nil {
				t.Fatalf("Release: %v", err)
			}
		}
	}

	const n = 50000
	read(20000) // warm the allocator so the baseline is a steady state
	balanced := blockGrowth(t, func() { read(n) })
	leaked := blockGrowth(t, func() { readLeaking(t, sym, n) })

	// An absolute threshold does not work here. The process allocates for
	// its own reasons while the loop runs, and that ambient growth is
	// large enough to swamp a small leak and to fail a clean run. What is
	// stable is the comparison: leaking one String per cycle must cost
	// about one block per cycle, and a balanced loop must cost far less.
	if leaked-balanced < n/2 {
		t.Fatalf("leaking %d Strings grew the heap by %d blocks against %d balanced; "+
			"the measurement cannot see a leak it was handed, so it cannot see one it was not",
			n, leaked, balanced)
	}
	if balanced > n/10 {
		t.Errorf("balanced loop grew the heap by %d blocks over %d cycles, want under %d; "+
			"deliberately leaking the same count grew it by %d", balanced, n, n/10, leaked)
	}
}

// blockGrowth reports how many malloc blocks f leaves behind.
func blockGrowth(t *testing.T, f func()) int {
	t.Helper()
	runtime.GC()
	before := liveBlocks(t)
	f()
	runtime.GC()
	return liveBlocks(t) - before
}

// readLeaking returns n Strings from Swift and never releases them. It is the
// control: a measurement that cannot see this leak cannot vouch for its
// absence anywhere else.
func readLeaking(t *testing.T, sym uintptr, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		args := [7]uintptr{4}
		r1, r2, _, _, err := swiftcall.Call(sym, 0, &args, 1)
		if err != nil {
			t.Fatalf("Call: %v", err)
		}
		s := swiftstring.String{CountAndFlags: uint64(r1), Object: r2}
		if _, err := s.GoString(); err != nil {
			t.Fatalf("GoString: %v", err)
		}
	}
}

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

var mallocDefaultZone func() uintptr
var mallocZoneStatistics func(zone uintptr, stats *mallocStatistics)

// liveBlocks reports the number of blocks currently allocated in the default
// malloc zone.
//
// Swift allocates outside the Go heap, so runtime.MemStats cannot see a leaked
// String. The obvious alternative, the process resident set, cannot either: it
// moves with Go heap growth, malloc arena expansion and page-fault timing, and
// runtime.GC does not return pages to the operating system promptly because
// the scavenger decides that on its own schedule. Measuring it produced a test
// that failed roughly one run in eight at a 4 MB threshold without any leak.
//
// A block count is what the leak actually is. Every String that is not
// released leaves exactly one live block behind, so a leak of n Strings moves
// this by n regardless of their size, and releasing them all moves it back to
// where it started.
func liveBlocks(t *testing.T) int {
	t.Helper()
	if mallocDefaultZone == nil {
		lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			t.Fatalf("dlopen libSystem: %v", err)
		}
		purego.RegisterLibFunc(&mallocDefaultZone, lib, "malloc_default_zone")
		purego.RegisterLibFunc(&mallocZoneStatistics, lib, "malloc_zone_statistics")
	}
	var stats mallocStatistics
	mallocZoneStatistics(mallocDefaultZone(), &stats)
	return int(stats.BlocksInUse)
}

// TestLargeStringBalance builds and releases many large Strings and watches
// the footprint. A missing release is invisible in every other test here,
// since the text is correct either way; only the footprint shows it. Each
// String holds around sixty-four bytes of storage, so dropping the release
// would add several megabytes over the loop below, well past the slack.
func TestLargeStringBalance(t *testing.T) {
	if testing.Short() {
		t.Skip("allocation loop")
	}
	countSym := fixture(t, utf8CountSym)
	const text = "a string comfortably past the fifteen-byte inline limit"

	build := func(n int) {
		for i := 0; i < n; i++ {
			s, err := swiftstring.FromUTF8(text)
			if err != nil {
				t.Fatalf("FromUTF8: %v", err)
			}
			if got := callWithString(t, countSym, s); got != uintptr(len(text)) {
				t.Fatalf("iteration %d: count = %d", i, got)
			}
			if err := s.Release(); err != nil {
				t.Fatalf("Release: %v", err)
			}
		}
	}

	buildLeaking := func(n int) {
		for i := 0; i < n; i++ {
			s, err := swiftstring.FromUTF8(text)
			if err != nil {
				t.Fatalf("FromUTF8: %v", err)
			}
			if got := callWithString(t, countSym, s); got != uintptr(len(text)) {
				t.Fatalf("iteration %d: count = %d", i, got)
			}
		}
	}

	// The first pass warms whatever the allocator and the Go runtime grow
	// on the way in, so the baseline measures a steady state rather than
	// start-up. The comparison against a deliberately leaking loop is what
	// makes the result meaningful; see TestExtractionBalance.
	const n = 50000
	build(50000)
	balanced := blockGrowth(t, func() { build(n) })
	leaked := blockGrowth(t, func() { buildLeaking(n) })

	if leaked-balanced < n/2 {
		t.Fatalf("leaking %d Strings grew the heap by %d blocks against %d balanced; "+
			"the measurement cannot see a leak it was handed, so it cannot see one it was not",
			n, leaked, balanced)
	}
	if balanced > n/10 {
		t.Errorf("balanced loop grew the heap by %d blocks over %d cycles, want under %d; "+
			"deliberately leaking the same count grew it by %d", balanced, n, n/10, leaked)
	}
}
