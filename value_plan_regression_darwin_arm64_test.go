//go:build darwin && arm64

package swiftgo_test

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/tmc/swiftgo"
	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

const throwKindSource = `
public final class ErrTracker {
	public nonisolated(unsafe) static var liveCount: Int = 0
	public init() { ErrTracker.liveCount += 1 }
	deinit { ErrTracker.liveCount -= 1 }
}

@_cdecl("tk_tracker_live")
public func tkTrackerLive() -> Int { ErrTracker.liveCount }

@_cdecl("tk_tracker_reset")
public func tkTrackerReset() { ErrTracker.liveCount = 0 }

public struct TrackedErr: Error {
	public let t: ErrTracker
	public init() { self.t = ErrTracker() }
}

public enum SmallTypedErr: Int, Error {
	case negative = 7
}

@_silgen_name("tk_throws_untyped")
public func tkThrowsUntyped(_ x: Int) throws -> Int {
	if x < 0 {
		throw TrackedErr()
	}
	return x + 1
}

@_silgen_name("tk_throws_direct")
public func tkThrowsDirect(_ x: Int) throws(SmallTypedErr) -> Int {
	if x < 0 {
		throw .negative
	}
	return x + 1
}
`

var (
	throwKindOnce sync.Once
	throwKindLib  string
	throwKindErr  error
)

func buildThrowKindFixture(t *testing.T) string {
	t.Helper()
	throwKindOnce.Do(func() {
		dir, err := os.MkdirTemp("", "swiftgo-throwkind-")
		if err != nil {
			throwKindErr = err
			return
		}
		defer os.RemoveAll(dir)
		src := filepath.Join(dir, "ThrowKindMod.swift")
		if err := os.WriteFile(src, []byte(throwKindSource), 0o644); err != nil {
			throwKindErr = err
			return
		}
		built, err := fixture.BuildAs("ThrowKindMod", src)
		if err != nil {
			throwKindErr = err
			return
		}
		throwKindLib = filepath.Join(built, "libThrowKindMod.dylib")
	})
	if throwKindErr != nil {
		fixture.SkipOrFail(t, "build ThrowKindMod: %v", throwKindErr)
	}
	return throwKindLib
}

func TestBoundPlanThrowKind(t *testing.T) {
	lib, err := swiftgo.Open(buildThrowKindFixture(t))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer lib.Close()

	bpReset, err := lib.Bind(swiftcall.Plan{Symbol: "tk_tracker_reset"})
	if err != nil {
		t.Fatal(err)
	}
	bpLive, err := lib.Bind(swiftcall.Plan{
		Symbol: "tk_tracker_live",
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0, Count: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	live := func() int64 {
		res, err := bpLive.Execute(0, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		return int64(res.R1)
	}

	negOne := int64(-1)

	t.Run("ThrowUntypedWithThrowsFalseExtractsAndReleasesError", func(t *testing.T) {
		if _, err := bpReset.Execute(0, 0, nil); err != nil {
			t.Fatal(err)
		}
		bp, err := lib.Bind(swiftcall.Plan{
			Symbol:    "tk_throws_untyped",
			Args:      []swiftcall.ArgSpec{{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1}},
			Result:    swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0, Count: 1},
			Throws:    false,
			ThrowKind: swiftcall.ThrowUntyped,
		})
		if err != nil {
			t.Fatalf("Bind: %v", err)
		}
		_, err = bp.Execute(0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(negOne))})
		var se *swiftruntime.SwiftError
		if !errors.As(err, &se) {
			t.Fatalf("Execute err = %v, want *swiftruntime.SwiftError", err)
		}
		if got := live(); got != 0 {
			t.Fatalf("ErrTracker liveCount = %d after untyped throw, want 0 (error box leaked)", got)
		}
	})

	t.Run("ThrowTypedDirectDoesNotCallExtractError", func(t *testing.T) {
		for _, throwsFlag := range []bool{false, true} {
			bp, err := lib.Bind(swiftcall.Plan{
				Symbol:    "tk_throws_direct",
				Args:      []swiftcall.ArgSpec{{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1}},
				Result:    swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0, Count: 1},
				Throws:    throwsFlag,
				ThrowKind: swiftcall.ThrowTypedDirect,
			})
			if err != nil {
				t.Fatalf("Bind(Throws=%v): %v", throwsFlag, err)
			}
			// Throwing path: x21 == 1 is a boolean flag, not an error box pointer.
			res, err := bp.Execute(0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(negOne))})
			if err != nil {
				t.Fatalf("Execute(Throws=%v, -1) unexpected err: %v", throwsFlag, err)
			}
			if res.Err != 1 {
				t.Fatalf("Execute(Throws=%v, -1) res.Err = %#x, want 1", throwsFlag, res.Err)
			}
			// Non-throwing path.
			okRes, err := bp.Execute(0, 0, []swiftcall.Arg{swiftcall.Int(5)})
			if err != nil || okRes.Err != 0 || okRes.R1 != 6 {
				t.Fatalf("Execute(Throws=%v, 5) = (%+v, %v), want R1=6 Err=0 nil", throwsFlag, okRes, err)
			}
		}
	})

	t.Run("ThrowTypedIndirectRefusedCleanly", func(t *testing.T) {
		bp, err := lib.Bind(swiftcall.Plan{
			Symbol:    "tk_throws_direct",
			Args:      []swiftcall.ArgSpec{{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1}},
			Result:    swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0, Count: 1},
			Throws:    true,
			ThrowKind: swiftcall.ThrowTypedIndirect,
			ErrorSlot: &swiftcall.ArgSpec{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1},
		})
		if err != nil {
			t.Fatalf("Bind(ThrowTypedIndirect): %v", err)
		}
		if _, err := bp.Execute(0, 0, []swiftcall.Arg{swiftcall.Int(1)}); err == nil {
			t.Fatal("Execute on ThrowTypedIndirect succeeded, want error")
		}
	})
}
