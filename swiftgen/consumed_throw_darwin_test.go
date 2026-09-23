//go:build darwin

package swiftgen

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
)

// consumedThrowLib is a resilient module whose callees take one generic
// argument @in (__owned, consuming, an initializer's plain parameter) or
// @in_guaranteed (__shared), and throw on request.
const consumedThrowLib = `
public final class Tracked {
    public init() {}
}

public struct Box {
    public var obj: Tracked
    public init(_ obj: Tracked) { self.obj = obj }
}

public enum ProbeError: Error { case boom }

@inline(never)
public func ownedThrow<T>(_ x: __owned T, fail: Bool) throws {
    if fail { throw ProbeError.boom }
}

@inline(never)
public func consumingThrow<T>(_ x: consuming T, fail: Bool) throws {
    if fail { throw ProbeError.boom }
}

@inline(never)
public func sharedThrow<T>(_ x: __shared T, fail: Bool) throws {
    if fail { throw ProbeError.boom }
}

public struct Made {
    public var n: Int
    @inline(never)
    public init<T>(_ x: T, fail: Bool) throws {
        if fail { throw ProbeError.boom }
        n = 1
    }
}
`

// consumedThrowMain calls each callee by its symbol through an alias that
// spells the argument __shared, so the caller passes its own storage and
// keeps it, as a Go caller does. What the callee destroys shows as a
// retain-count drop on an object the caller still holds; one extra retain is
// leaked so a callee destroy never frees it under the probe.
const consumedThrowMain = `
import Lib

@_silgen_name("swift_retainCount")
func retainCount(_ p: UnsafeMutableRawPointer) -> Int

@_silgen_name("$s3Lib10ownedThrow_4failyxn_SbtKlF")
func ownedThrowAlias<T>(_ x: __shared T, fail: Bool) throws

@_silgen_name("$s3Lib14consumingThrow_4failyxn_SbtKlF")
func consumingThrowAlias<T>(_ x: __shared T, fail: Bool) throws

@_silgen_name("$s3Lib11sharedThrow_4failyxh_SbtKlF")
func sharedThrowAlias<T>(_ x: __shared T, fail: Bool) throws

@_silgen_name("$s3Lib4MadeV_4failACx_SbtKclufC")
func madeInitAlias<T>(_ x: __shared T, fail: Bool) throws -> Made

func probe(_ name: String, fail: Bool, _ call: (Box) throws -> Void) {
    let keep = Tracked()
    let box = Box(keep)
    _ = Unmanaged.passRetained(keep)
    let p = Unmanaged.passUnretained(keep).toOpaque()
    let before = retainCount(p)
    var threw = false
    do { try call(box) } catch { threw = true }
    print("\(name) \(fail) \(threw) \(retainCount(p) - before)")
    withExtendedLifetime(box) {}
}

for fail in [false, true] {
    probe("owned", fail: fail) { try ownedThrowAlias($0, fail: fail) }
    probe("consuming", fail: fail) { try consumingThrowAlias($0, fail: fail) }
    probe("shared", fail: fail) { try sharedThrowAlias($0, fail: fail) }
    probe("init", fail: fail) { _ = try madeInitAlias($0, fail: fail) }
}
`

// TestOwnedArgumentConsumedOnThrow measures the fact the constructors'
// consumed flags rest on: a callee that takes an argument @in destroys it on
// a throw exactly as on a return, so after a call that was made the copy is
// the callee's whatever x21 holds. See TestConsumedMarkedBeforeThrowCheck.
//
// The __shared rows are the control: the same caller, the same count, and a
// callee that does not destroy, so a delta of 0 is a reading the instrument
// can give.
func TestOwnedArgumentConsumedOnThrow(t *testing.T) {
	if _, err := exec.LookPath("swiftc"); err != nil {
		fixture.SkipOrFail(t, "swiftc not installed")
	}
	dir := t.TempDir()
	lib, main := filepath.Join(dir, "Lib.swift"), filepath.Join(dir, "main.swift")
	if err := os.WriteFile(lib, []byte(consumedThrowLib), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(main, []byte(consumedThrowMain), 0o644); err != nil {
		t.Fatal(err)
	}
	dylib := filepath.Join(dir, "libLib.dylib")
	build := exec.Command("swiftc", "-emit-library", "-enable-library-evolution",
		"-module-name", "Lib", "-emit-module", "-emit-module-path", filepath.Join(dir, "Lib.swiftmodule"),
		"-o", dylib, lib, "-Xlinker", "-install_name", "-Xlinker", dylib)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("swiftc Lib: %v\n%s", err, out)
	}
	bin := filepath.Join(dir, "probe")
	build = exec.Command("swiftc", "-I", dir, "-L", dir, "-lLib", "-o", bin, main)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("swiftc probe: %v\n%s", err, out)
	}
	out, err := exec.Command(bin).Output()
	if err != nil {
		t.Fatalf("probe: %v\n%s", err, out)
	}

	want := map[string]int{"owned": -1, "consuming": -1, "init": -1, "shared": 0}
	seen := 0
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		var name string
		var fail, threw bool
		var delta int
		if _, err := fmt.Sscan(line, &name, &fail, &threw, &delta); err != nil {
			t.Fatalf("probe line %q: %v", line, err)
		}
		d, ok := want[name]
		if !ok {
			t.Fatalf("probe line %q names no callee", line)
		}
		seen++
		if threw != fail {
			t.Errorf("%s fail=%v: threw=%v", name, fail, threw)
		}
		if delta != d {
			t.Errorf("%s fail=%v: callee changed the retain count by %d, want %d", name, fail, delta, d)
		}
	}
	if seen != 2*len(want) {
		t.Fatalf("probe printed %d rows, want %d:\n%s", seen, 2*len(want), out)
	}
}
