//go:build darwin && cgo

package objcblock

import (
	"testing"
	"unsafe"
)

// newSynthBlock allocates a block literal and returns it as both the raw
// pointer the runtime will be handed and the Go view of its header.
func newSynthBlock(t *testing.T, flags uint32, capture uintptr) (unsafe.Pointer, *block) {
	t.Helper()
	p := synthNew(flags, capture)
	if p == nil {
		t.Fatal("synthNew returned null: _NSConcreteMallocBlock did not resolve, or malloc failed")
	}
	return p, (*block)(p)
}

// TestSynthesizedBlockLayout checks that a block built by hand carries exactly
// the words the runtime will read, before any runtime call touches it. Every
// later test depends on this one: if the literal is wrong, the runtime's
// behaviour on it says nothing about the tier.
func TestSynthesizedBlockLayout(t *testing.T) {
	const capture = 0xC0FFEE
	p, b := newSynthBlock(t, blockHasCopyDispose|blockHasSignature, capture)
	defer synthFree(p)

	if want := isa(t, "_NSConcreteMallocBlock"); b.isa != want {
		t.Errorf("isa = %#x, want _NSConcreteMallocBlock at %#x", b.isa, want)
	}
	if want := synthMallocBlockISA(); b.isa != want {
		t.Errorf("isa = %#x, want %#x, the address C's dlsym returned", b.isa, want)
	}
	// The whole word, not a mask: BLOCK_NEEDS_FREE sits one bit below
	// BLOCK_HAS_COPY_DISPOSE, and a mask check cannot tell them apart.
	if want := uint32(blockHasCopyDispose | blockHasSignature); b.flags != want {
		t.Errorf("flags = %#08x, want exactly %#08x", b.flags, want)
	}
	if b.reserved != 0 {
		t.Errorf("reserved = %#x, want 0", b.reserved)
	}
	if b.invoke == 0 {
		t.Error("invoke is null")
	}

	// The descriptor is five words with the helpers third and fourth.
	words := unsafe.Slice((*uintptr)(unsafe.Add(nil, b.descriptor)), 5)
	if words[0] != 0 {
		t.Errorf("descriptor.reserved = %#x, want 0", words[0])
	}
	if want := uintptr(captureOffset + 8); words[1] != want {
		t.Errorf("descriptor.size = %d, want %d: header plus one capture word", words[1], want)
	}
	if words[2] == 0 || words[3] == 0 {
		t.Errorf("copy helper = %#x, dispose helper = %#x, want both non-null", words[2], words[3])
	}
	if words[4] == 0 {
		t.Error("descriptor.signature is null")
	}

	if got := *(*uintptr)(unsafe.Add(p, captureOffset)); got != capture {
		t.Errorf("capture at offset %d = %#x, want %#x", captureOffset, got, capture)
	}
}

// TestSynthesizedBlockInvoke establishes the property the whole block tier
// rests on: invoke receives the block as argument zero, so a Go callback
// reached through it can recover its own context from offset 32. The call goes
// out through C and back in through the block's own invoke slot, and the
// return value is computed from the capture the callee read for itself rather
// than from one the test already held.
func TestSynthesizedBlockInvoke(t *testing.T) {
	tests := []struct {
		name    string
		capture uintptr
		arg     int64
	}{
		{"small", 7, 3},
		{"handle-shaped", 0x1234_5678, 1},
		{"zero argument", 0xABCD, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			log := resetHelpers()
			p, _ := newSynthBlock(t, blockHasCopyDispose|blockHasSignature, tt.capture)
			defer synthFree(p)

			got := synthInvoke(p, tt.arg)
			if want := int64(tt.capture) + tt.arg; got != want {
				t.Errorf("invoke = %d, want %d: the callee did not read capture %#x at offset %d",
					got, want, tt.capture, captureOffset)
			}
			calls := log()
			if n := countKind(calls, "invoke"); n != 1 {
				t.Fatalf("invoke helper ran %d times, want 1", n)
			}
			for _, c := range calls {
				if c.kind != "invoke" {
					continue
				}
				if c.a != uintptr(p) {
					t.Errorf("invoke argument 0 = %#x, want the block at %#x", c.a, uintptr(p))
				}
				if c.b != uintptr(tt.arg) {
					t.Errorf("invoke argument 1 = %#x, want %#x", c.b, uintptr(tt.arg))
				}
			}
		})
	}
}

// TestBlockCopyRunsOurCopyHelper measures what _Block_copy does to a
// hand-built block. The two rows differ only in BLOCK_NEEDS_FREE, and that one
// bit decides whether the runtime treats the block as already heap-resident —
// in which case it bumps the retain count in place and never consults the
// descriptor — or as needing promotion, in which case it allocates a fresh
// block, copies the literal into it, and calls our copy helper.
//
// The distinction is the lifetime contract. A synthesised block that does not
// declare BLOCK_NEEDS_FREE will be duplicated behind Go's back, so the handle
// it carries must be duplicated in the copy helper. One that does declare it is
// never duplicated, so its copy helper is unreachable and its handle is
// released only by dispose.
func TestBlockCopyRunsOurCopyHelper(t *testing.T) {
	tests := []struct {
		name        string
		flags       uint32
		wantSamePtr bool
		wantCopies  int
	}{
		{
			name:        "promotion shape (no BLOCK_NEEDS_FREE)",
			flags:       blockHasCopyDispose | blockHasSignature,
			wantSamePtr: false,
			wantCopies:  1,
		},
		{
			name:        "heap shape (BLOCK_NEEDS_FREE set)",
			flags:       blockNeedsFree | blockHasCopyDispose | blockHasSignature,
			wantSamePtr: true,
			wantCopies:  0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			const capture = 0xFEED
			log := resetHelpers()
			p, _ := newSynthBlock(t, tt.flags, capture)
			defer synthFree(p)

			c := synthCopy(p)
			if c == nil {
				t.Fatal("_Block_copy returned null")
			}
			if same := c == p; same != tt.wantSamePtr {
				t.Errorf("_Block_copy returned the same pointer = %v, want %v (orig %#x, copy %#x)",
					same, tt.wantSamePtr, uintptr(p), uintptr(c))
			}
			calls := log()
			if n := countKind(calls, "copy"); n != tt.wantCopies {
				t.Errorf("copy helper ran %d times, want %d", n, tt.wantCopies)
			}
			if n := countKind(calls, "dispose"); n != 0 {
				t.Errorf("dispose helper ran %d times during copy, want 0", n)
			}
			for _, hc := range calls {
				if hc.kind != "copy" {
					continue
				}
				if hc.b != uintptr(p) {
					t.Errorf("copy helper src = %#x, want the original block %#x", hc.b, uintptr(p))
				}
				if hc.a != uintptr(c) {
					t.Errorf("copy helper dst = %#x, want the new block %#x", hc.a, uintptr(c))
				}
				// The runtime copies the literal before calling the
				// helper, so the capture is already present in dst.
				// A handle-duplicating helper depends on that.
				if got := *(*uintptr)(unsafe.Add(nil, hc.a+captureOffset)); got != capture {
					t.Errorf("dst capture at helper time = %#x, want %#x already copied in",
						got, capture)
				}
			}
			if c != p {
				synthRelease(c)
			}
		})
	}
}

// TestBlockRetainReleaseHelperCounts is the retain-count question stated
// directly: with a block that has been promoted once, do further copies run
// the copy helper again, and does each release run dispose? The counts and the
// runtime's own retain count are taken after every step rather than only at the
// end, so a helper that fires at the wrong moment is visible even when the
// totals happen to match.
func TestBlockRetainReleaseHelperCounts(t *testing.T) {
	const capture = 0xBEEF
	log := resetHelpers()
	p, _ := newSynthBlock(t, blockHasCopyDispose|blockHasSignature, capture)
	defer synthFree(p)

	type step struct {
		name     string
		copies   int
		disposes int
		refCount uint32
	}
	var steps []step
	note := func(name string, live unsafe.Pointer) {
		calls := log()
		s := step{name: name, copies: countKind(calls, "copy"), disposes: countKind(calls, "dispose")}
		if live != nil {
			s.refCount = (*block)(live).flags & blockRefCountMask
		}
		steps = append(steps, s)
	}

	// First copy promotes: a fresh heap block appears.
	h1 := synthCopy(p)
	if h1 == p {
		t.Fatalf("_Block_copy returned the original %#x; the promotion shape did not promote", uintptr(p))
	}
	note("after copy #1 (promotion)", h1)

	// Second copy retains the promoted block.
	h2 := synthCopy(h1)
	if h2 != h1 {
		t.Fatalf("second _Block_copy returned %#x, want the same heap block %#x", uintptr(h2), uintptr(h1))
	}
	note("after copy #2 (retain)", h1)

	synthRelease(h2)
	note("after release #1", h1)

	// The last release frees the block, so its flags word must not be read
	// after this point.
	synthRelease(h1)
	note("after release #2 (final)", nil)

	// The retain counts below are measured, not derived. A freshly promoted
	// block reads 2, one retain takes it to 4, and one release returns it to
	// 2: the runtime steps the low half-word by two, because its bottom bit
	// is a deallocating flag rather than part of the count. A test that
	// expected 1, 2, 1 fails here, which is how that was found. The
	// specification's "0xffff is a retain count" is therefore true of the
	// field but not of the units.
	want := []struct {
		copies   int
		disposes int
		refCount uint32
	}{
		{1, 0, 2}, // promotion runs the copy helper once
		{1, 0, 4}, // a retain does not, and steps the count by two
		{1, 0, 2}, // a non-final release does not dispose
		{1, 1, 0}, // the final release does; the block is gone, so no count
	}
	if len(steps) != len(want) {
		t.Fatalf("recorded %d steps, want %d", len(steps), len(want))
	}
	for i, s := range steps {
		if s.copies != want[i].copies || s.disposes != want[i].disposes || s.refCount != want[i].refCount {
			t.Errorf("%s: copies = %d, disposes = %d, retain count = %d; want %d, %d and %d",
				s.name, s.copies, s.disposes, s.refCount,
				want[i].copies, want[i].disposes, want[i].refCount)
		}
	}
}

// TestBlockHelpersOnForeignThread is the reason these helpers go through cgo's
// //export rather than a hand-written transition. A block can be copied and
// released by any holder, and the holder is frequently a thread the Go runtime
// has never seen. This runs a copy/release pair on such a thread and checks
// that both helpers arrived in Go, on that thread and not on the test's.
func TestBlockHelpersOnForeignThread(t *testing.T) {
	const capture = 0x5150
	log := resetHelpers()
	p, _ := newSynthBlock(t, blockHasCopyDispose|blockHasSignature, capture)
	defer synthFree(p)

	foreign := synthCopyReleaseOnForeignThread(p)
	if foreign == 0 {
		t.Fatal("pthread_create failed")
	}
	if here := currentThread(); foreign == here {
		t.Fatalf("the worker ran on the test's own thread %#x; nothing foreign was exercised", here)
	}

	calls := log()
	if n := countKind(calls, "copy"); n != 1 {
		t.Errorf("copy helper ran %d times on the foreign thread, want 1", n)
	}
	if n := countKind(calls, "dispose"); n != 1 {
		t.Errorf("dispose helper ran %d times on the foreign thread, want 1", n)
	}
	if len(calls) == 0 {
		t.Fatal("no helper reached Go from the foreign thread")
	}
	for _, c := range calls {
		if c.thread != foreign {
			t.Errorf("%s helper ran on thread %#x, want the foreign thread %#x",
				c.kind, c.thread, foreign)
		}
	}
}
