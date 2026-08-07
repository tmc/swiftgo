//go:build darwin && arm64

// noescape_probe_darwin_test.go is the soundness probe behind the claim in
// doc.go that a caller passing the address of Go memory must PIN it, and that
// [runtime.KeepAlive] alone is not enough. The claim is about movement, not
// liveness, so a test has to show a buffer moving out from under a laundered
// uintptr while the Swift write is in flight.
//
//   - PINNED (sound): the caller pins buf with a [runtime.Pinner] across the
//     call. Pin forces the object to the heap and holds it there, so the
//     laundered uintptr stays valid for the synchronous Swift write. This must
//     be corruption-free under aggressive GC and under forced stack growth.
//
//   - KEEPALIVE-ONLY (unsound): laundering in-frame with only a trailing
//     KeepAlive keeps the object from being FREED but not from MOVING. A
//     uintptr conversion is not a reference and KeepAlive does not force
//     escape, so escape analysis may leave buf on the goroutine stack; any
//     stack growth copies the stack, the laundered word goes stale, and the
//     Swift write lands at the old address.
//
// A note on writing these probes: escape analysis is static. A Pinner.Pin(buf)
// anywhere in a function forces buf to the heap on EVERY path of that function,
// so the sound and unsound variants must live in separate functions, and the
// unsound variant must be called directly — passing it as a func value would
// make buf escape at the indirect call site and quietly neutralize the
// demonstration.

package swiftcall

import (
	"runtime"
	"testing"
	"unsafe"
)

// incrementScalarInoutSym is Swift's incrementScalarInout(_ val: inout Int),
// the canonical "Swift writes into a Go-owned buffer" shape: it reads and
// writes through a caller-supplied pointer, so a stale address is observable
// as a buffer that never changed.
const incrementScalarInoutSym = "$s12swiftfixture20incrementScalarInoutyySizF"

// growStack recurses to force the goroutine stack to grow, and therefore to be
// copied, which is what relocates a stack-resident buffer.
//
//go:noinline
func growStack(n int) int64 {
	if n == 0 {
		return 0
	}
	var pad [512]byte
	pad[0] = byte(n)
	return int64(pad[0]) + growStack(n-1)
}

// gcSpin forces GC repeatedly until stopped, so any window in which a buffer
// is unreachable or movable is likely to be hit.
func gcSpin() (stop func()) {
	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-done:
				return
			default:
				runtime.GC()
				_ = make([]byte, 1<<16)
			}
		}
	}()
	return func() { close(done) }
}

// callIncrementPinned is the sound caller: pin, launder, call, unpin.
func callIncrementPinned(fn uintptr, buf *int) {
	var p runtime.Pinner
	p.Pin(buf)
	defer p.Unpin()
	var args [maxArguments]uintptr
	args[0] = uintptr(unsafe.Pointer(buf))
	Call(fn, 0, &args, 1)
}

// TestNoescapeProbePinnedStable asserts the sound path never corrupts: across
// many iterations under aggressive GC, the Swift write always lands.
func TestNoescapeProbePinnedStable(t *testing.T) {
	fn := getSymbol(t, libPath, incrementScalarInoutSym)
	stop := gcSpin()
	defer stop()
	for i := 0; i < 100000; i++ {
		buf := new(int)
		*buf = i
		callIncrementPinned(fn, buf)
		if got := *buf; got != i+1 {
			t.Fatalf("iter %d: pinned path corrupted: got %d want %d", i, got, i+1)
		}
	}
}

// TestNoescapeProbeKeepAliveOnlyUnsound proves why doc.go rejects the
// KeepAlive-only pattern. Each iteration runs on a fresh goroutine, so the
// stack starts small; the buffer is laundered, then the stack is forced to
// grow before the Swift call. The stack copy relocates buf, the laundered
// uintptr goes stale, and the write lands at the old address. Movement must
// predict corruption exactly. The pinned control, under identical stress, must
// neither move nor corrupt: Pin forces heap residence.
func TestNoescapeProbeKeepAliveOnlyUnsound(t *testing.T) {
	fn := getSymbol(t, libPath, incrementScalarInoutSym)

	const iters = 200

	moved, corrupted := 0, 0
	for i := 0; i < iters; i++ {
		done := make(chan struct{})
		go func(val int) {
			defer close(done)
			buf := new(int) // must stay stack-resident: no Pin, no indirect calls
			*buf = val
			var args [maxArguments]uintptr
			args[0] = uintptr(unsafe.Pointer(buf)) // launder: the window opens here
			before := uintptr(unsafe.Pointer(buf))
			growStack(64) // the stack copy relocates buf; args[0] is now stale
			if uintptr(unsafe.Pointer(buf)) != before {
				moved++
			}
			Call(fn, 0, &args, 1)  // Swift writes through the stale address
			runtime.KeepAlive(buf) // liveness only: it cannot repair a stale word
			if *buf != val+1 {
				corrupted++
			}
		}(i)
		<-done
	}
	t.Logf("KeepAlive-only: moved=%d/%d corrupted=%d/%d", moved, iters, corrupted, iters)
	if moved == 0 {
		t.Fatalf("probe inconclusive: the stack never moved, so the mechanism was never exercised")
	}
	if corrupted != moved {
		t.Errorf("KeepAlive-only: moved (%d) != corrupted (%d); movement should predict stale writes exactly", moved, corrupted)
	}

	movedPinned, corruptedPinned := 0, 0
	for i := 0; i < iters; i++ {
		done := make(chan struct{})
		go func(val int) {
			defer close(done)
			buf := new(int) // escapes: callIncrementPinned pins its parameter
			*buf = val
			before := uintptr(unsafe.Pointer(buf))
			growStack(64)
			if uintptr(unsafe.Pointer(buf)) != before {
				movedPinned++
			}
			callIncrementPinned(fn, buf)
			if *buf != val+1 {
				corruptedPinned++
			}
		}(i)
		<-done
	}
	t.Logf("pinned control: moved=%d/%d corrupted=%d/%d", movedPinned, iters, corruptedPinned, iters)
	if corruptedPinned != 0 {
		t.Errorf("pinned control corrupted %d/%d times; Pinner must make the launder sound", corruptedPinned, iters)
	}
	if movedPinned != 0 {
		t.Errorf("pinned control moved %d/%d times; Pin must force heap residence", movedPinned, iters)
	}
}
