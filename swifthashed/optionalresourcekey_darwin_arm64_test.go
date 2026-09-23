//go:build darwin && arm64

package swifthashed_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftgen"
	"github.com/tmc/swiftgo/swifthashed"
	"github.com/tmc/swiftgo/swiftstring"
)

func TestOptionalURLResourceKeySet(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "optionalkeys.swift")
	const swift = `import Foundation
public func facts(_ keys: Set<URLResourceKey>?) -> String {
 guard let keys else { return "nil" }
 return "some:" + keys.map { $0.rawValue }.sorted().joined(separator:"|")
}
@inline(never) public func create(_ u: URL,_ options: URL.BookmarkCreationOptions,_ keys: Set<URLResourceKey>?,_ base: URL?) throws -> Data {
 try u.bookmarkData(options: options, includingResourceValuesForKeys: keys, relativeTo: base)
}
`
	if err := os.WriteFile(source, []byte(swift), 0600); err != nil {
		t.Fatal(err)
	}
	for _, check := range []struct{ flag, want string }{
		{"-emit-sil", "(@guaranteed Optional<Set<URLResourceKey>>) -> @owned String"},
		{"-emit-ir", `define swiftcc { i64, ptr } @"$s12optionalkeys5factsySSShySo16NSURLResourceKeyaGSgF"(i64 %0)`},
		{"-emit-ir", `declare swiftcc { i64, i64 } @"$s10Foundation3URLV12bookmarkData7options30includingResourceValuesForKeys10relativeToAA0D0VSo28NSURLBookmarkCreationOptionsV_ShySo16NSURLResourceKeyaGSgACSgtKF"(i64, i64, ptr noalias, ptr noalias swiftself, ptr noalias swifterror`},
	} {
		out, err := exec.Command("swiftc", "-O", check.flag, "-module-name", "optionalkeys", source).CombinedOutput()
		if err != nil || !strings.Contains(string(out), check.want) {
			t.Fatalf("optional Set ABI %s: %v\n%s", check.flag, err, out)
		}
	}
	library := filepath.Join(dir, "liboptionalkeys.dylib")
	if out, err := exec.Command("swiftc", "-emit-library", "-module-name", "optionalkeys", source, "-o", library).CombinedOutput(); err != nil {
		t.Fatalf("compile fixture: %v\n%s", err, out)
	}
	h, err := dl.Dlopen(library, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	defer dl.Dlclose(h)
	fn, err := dl.Dlsym(h, "$s12optionalkeys5factsySSShySo16NSURLResourceKeyaGSgF")
	if err != nil {
		t.Fatal(err)
	}
	facts := func(word uintptr) string {
		t.Helper()
		args := [7]uintptr{word}
		lo, hi, _, _, err := swiftcall.Call(fn, 0, &args, 1)
		if err != nil {
			t.Fatal(err)
		}
		text := swiftstring.String{CountAndFlags: uint64(lo), Object: hi}
		defer text.Release()
		s, err := text.GoString()
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	keys := []string{"unknown-世界-\x00-resource-key-long-string", "", "NSURLFileSizeKey", "NSURLFileSizeKey"}
	for _, input := range [][]string{nil, {}, {"NSURLFileSizeKey"}, keys} {
		v, err := swifthashed.NewOptionalURLResourceKeySet(input)
		if err != nil {
			t.Fatal(err)
		}
		got := facts(v.Word())
		if err := v.Close(); err != nil {
			t.Fatal(err)
		}
		want := "nil"
		if input != nil {
			sorted := append([]string(nil), input...)
			slices.Sort(sorted)
			want = "some:" + strings.Join(slices.Compact(sorted), "|")
		}
		if got != want {
			t.Fatalf("optional key semantics: got %q want %q", got, want)
		}
	}
	// These native wrong-argument controls must disagree with the correct arm.
	none, err := swifthashed.NewOptionalURLResourceKeySet(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer none.Close()
	empty, err := swifthashed.NewOptionalURLResourceKeySet([]string{})
	if err != nil {
		t.Fatal(err)
	}
	defer empty.Close()
	some, err := swifthashed.NewOptionalURLResourceKeySet(keys)
	if err != nil {
		t.Fatal(err)
	}
	defer some.Close()
	if facts(none.Word()) == facts(empty.Word()) {
		t.Fatal("none-for-empty mutant survived")
	}
	if facts(empty.Word()) == facts(some.Word()) {
		t.Fatal("empty-for-keys mutant survived")
	}

	malloc, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	defer purego.Dlclose(malloc)
	type statistics struct {
		blocks               uint32
		padding              uint32
		size, max, allocated uint64
	}
	var stats func(uintptr, *statistics)
	purego.RegisterLibFunc(&stats, malloc, "malloc_zone_statistics")
	live := func() int { runtime.GC(); var s statistics; stats(0, &s); return int(s.blocks) }
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// The count is what the floor discriminator needs to window, not what
	// the loop needs to exercise: eight windows of 250 give the bound a
	// twentieth of 250 to work with, where a single window of 256 had to
	// carry a fixed 64 -- a bound an allocator chunk clears eight times
	// over without anything having leaked.
	const n = 2000
	cycle := func(cycles int) {
		for range cycles {
			for _, input := range [][]string{nil, {}, keys, {keys[0], string([]byte{0xff})}} {
				v, err := swifthashed.NewOptionalURLResourceKeySet(input)
				if len(input) == 2 {
					if err == nil {
						v.Close()
						t.Fatal("invalid UTF-8 accepted")
					}
					continue
				}
				if err != nil {
					t.Fatal(err)
				}
				if err := v.Close(); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	// A fixed bound on one window reports the host's allocator, not this
	// Set's ownership: ambient growth arrives in chunks of 512 or 1536
	// blocks, measured up to 5634 in a single window. swiftgen.Footprint
	// judges the floor over eight windows instead, which a leak cannot
	// escape and a chunk misses.
	balancedFloor, balancedWindows := swiftgen.Footprint(t, n, cycle)
	t.Logf("optional Set all-zone balanced floor: %d windows: %v", balancedFloor, balancedWindows)
	before := live()
	held := make([]swifthashed.Value, 0, n)
	for range n {
		v, err := swifthashed.NewOptionalURLResourceKeySet(keys)
		if err != nil {
			t.Fatal(err)
		}
		held = append(held, v)
	}
	grown := live() - before
	if grown < n {
		t.Fatalf("held optional Set did not amplify ownership: %d", grown)
	}
	for i := range held {
		if err := held[i].Close(); err != nil {
			t.Fatal(err)
		}
	}
	// Whether closing the held Sets gave their storage back is a footprint
	// question too, and one window after the close cannot tell a Set that
	// stayed alive from a chunk the allocator grew meanwhile. Holding then
	// closing is a cycle whose floor is zero when Close releases.
	recoveredFloor, recoveredWindows := swiftgen.Footprint(t, n, func(cycles int) {
		held := make([]swifthashed.Value, 0, cycles)
		for range cycles {
			v, err := swifthashed.NewOptionalURLResourceKeySet(keys)
			if err != nil {
				t.Fatal(err)
			}
			held = append(held, v)
		}
		for i := range held {
			if err := held[i].Close(); err != nil {
				t.Fatal(err)
			}
		}
	})
	t.Logf("optional Set held delta %d, hold-then-close floor %d windows %v", grown, recoveredFloor, recoveredWindows)
}

func ExampleNewOptionalURLResourceKeySet() {
	none, err := swifthashed.NewOptionalURLResourceKeySet(nil)
	if err != nil {
		panic(err)
	}
	defer none.Close()
	fmt.Println(none.String())
	// Output: Swift.Optional<Swift.Set<Foundation.URLResourceKey>>
}
