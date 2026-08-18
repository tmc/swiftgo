//go:build darwin && arm64

package swiftcall

import (
	"runtime"
	"testing"
	"unsafe"
)

// The F2 gates: the two async placements A1 refused by name and this slice
// measured by running them.
//
//   - an indirect result travels in x0 as a LEADING argument, so every
//     declared argument shifts up one register. Not the x8 of the synchronous
//     path.
//   - a receiver travels in x20 at ENTRY, which is the same register a
//     throwing callee's error comes back in on RESUME. One register, two
//     phases.
//
// Read TestF2AsyncIndirectResultSizesVary and TestF2AsyncIndirectResultWritten
// first. The first is the control that says the buffer size cannot be
// hardcoded on this image; the second is the control that says a call through
// this machinery writes the caller's buffer at all. Nothing else here is
// evidence without them.

// f2ValueWitnessSize is the result type's size, read the way the compiler's
// own caller reads it: call the type's metadata accessor, take the value
// witness table from the word before the metadata, and read Size from the
// table. Nothing here knows F2xPoint's layout, which is the point — the
// fixture is built with library evolution and its size is not part of its ABI.
func f2ValueWitnessSize(t *testing.T, accessor string) (metadata uintptr, size uint64) {
	t.Helper()
	var a [7]uintptr
	a[0] = 0 // MetadataRequest: complete, non-blocking
	md, _, _, _, err := Call(getSymbol(t, libPath, accessor), 0, &a, 1)
	if err != nil {
		t.Fatalf("%s: %v", accessor, err)
	}
	if md == 0 {
		t.Fatalf("%s returned null metadata", accessor)
	}
	vwt := *(*uintptr)(unsafe.Pointer(md - 8))
	if vwt == 0 {
		t.Fatalf("%s: null value witness table", accessor)
	}
	return md, uint64(*(*uintptr)(unsafe.Pointer(vwt + 0x40)))
}

// f2Buffer is a poisoned, pinned buffer of at least n bytes, with 64 guard
// bytes past it. The guard is checked by the caller: a callee that wrote past
// the size its own value witness table declares would otherwise be invisible.
type f2Buffer struct {
	mem    []byte
	pinner runtime.Pinner
	ptr    unsafe.Pointer
	n      int
}

func newF2Buffer(n int) *f2Buffer {
	const guard = 64
	b := &f2Buffer{mem: make([]byte, n+guard), n: n}
	for i := range b.mem {
		b.mem[i] = 0xAA
	}
	b.ptr = unsafe.Pointer(&b.mem[0])
	b.pinner.Pin(b.ptr)
	return b
}

func (b *f2Buffer) addr() uintptr { return uintptr(b.ptr) }

func (b *f2Buffer) poisoned() bool {
	for i := 0; i < b.n; i++ {
		if b.mem[i] != 0xAA {
			return false
		}
	}
	return true
}

func (b *f2Buffer) guardIntact() bool {
	for i := b.n; i < len(b.mem); i++ {
		if b.mem[i] != 0xAA {
			return false
		}
	}
	return true
}

func (b *f2Buffer) free() { b.pinner.Unpin() }

// f2PointCode asks Swift what the value in the buffer is, through F2xPoint's
// own computed property. Go decodes nothing: a resilient struct's field
// offsets are not part of its ABI, and a test that read the bytes at offsets 0
// and 8 would be asserting a layout the compiler is free to change.
func f2PointCode(t *testing.T, buf uintptr) int {
	t.Helper()
	var a [7]uintptr
	r1, _, _, _, err := Call(getSymbol(t, libPath, "$s12swiftfixture8F2xPointV4codeSivg"), buf, &a, 0)
	if err != nil {
		t.Fatalf("F2xPoint.code: %v", err)
	}
	return int(r1)
}

// TestF2AsyncIndirectResultSizesVary is the first control. Four declarations
// returning the same resilient struct declare four context sizes on this
// image, so a caller that hardcoded one would be wrong for the others — and
// the buffer itself is sized from the value witness table, not from either.
func TestF2AsyncIndirectResultSizesVary(t *testing.T) {
	sizes := map[uint32]int{}
	for _, tc := range []struct{ direct, afp string }{
		{"$s12swiftfixture8f2xPointyAA03F2xC0VSi_SitYaF", "$s12swiftfixture8f2xPointyAA03F2xC0VSi_SitYaFTu"},
		{"$s12swiftfixture13f2xPointYieldyAA03F2xC0VSi_SitYaF", "$s12swiftfixture13f2xPointYieldyAA03F2xC0VSi_SitYaFTu"},
		{"$s12swiftfixture14f2xPointThrowsyAA03F2xC0VSi_SitYaKF", "$s12swiftfixture14f2xPointThrowsyAA03F2xC0VSi_SitYaKFTu"},
		{"$s12swiftfixture6F2xBoxC4stepyS2iYaF", "$s12swiftfixture6F2xBoxC4stepyS2iYaFTu"},
		{"$s12swiftfixture6F2xBoxC9stepGatedyS2iYaF", "$s12swiftfixture6F2xBoxC9stepGatedyS2iYaFTu"},
		{"$s12swiftfixture8F2xModelV10specialize4seed5scaleACSi_SitYaKFZ", "$s12swiftfixture8F2xModelV10specialize4seed5scaleACSi_SitYaKFZTu"},
	} {
		direct := getSymbol(t, libPath, tc.direct)
		fn := asyncFn(t, tc.afp)
		if fn.Entry != direct {
			t.Errorf("%s: entry %#x, dlsym of the direct symbol %#x", tc.afp, fn.Entry, direct)
		}
		sizes[fn.ContextSize]++
		t.Logf("%s entry=%#x contextSize=%d", tc.direct, fn.Entry, fn.ContextSize)
	}
	if len(sizes) < 2 {
		t.Fatalf("every F2 fixture declares the same context size %v; nothing here can tell a read size from a hardcoded one", sizes)
	}
	md, size := f2ValueWitnessSize(t, "$s12swiftfixture8F2xPointVMa")
	t.Logf("F2xPoint metadata=%#x value witness Size=%d", md, size)
	if size == 0 {
		t.Fatal("F2xPoint declares a zero size; the word read is not a Size")
	}
}

// TestF2AsyncIndirectResultWritten is the second control and the first
// measurement: the callee writes the CALLER's buffer, the buffer arrives in x0
// ahead of the declared arguments, and the arguments still arrive intact.
//
// Three things make it a measurement rather than an observation. The buffer is
// poisoned, so "the callee wrote it" is distinguishable from "it was already
// zero". A decoy buffer, also poisoned, is passed in the register after the
// last declared argument and must come back untouched, so the write is known
// to have gone through x0 and not through some other register this harness
// set. And 64 guard bytes past the value witness Size must survive, so a
// callee writing past what it declared is not silently tolerated.
func TestF2AsyncIndirectResultWritten(t *testing.T) {
	rt := asyncRuntime(t)
	_, size := f2ValueWitnessSize(t, "$s12swiftfixture8F2xPointVMa")

	for _, tc := range []struct {
		name     string
		sym, afp string
		x, y     int
		wantX    int
		wantY    int
		suspends bool
	}{
		{"noSuspension", "$s12swiftfixture8f2xPointyAA03F2xC0VSi_SitYaF", "$s12swiftfixture8f2xPointyAA03F2xC0VSi_SitYaFTu", 7, 11, 7, 11, false},
		{"acrossSuspension", "$s12swiftfixture13f2xPointYieldyAA03F2xC0VSi_SitYaF", "$s12swiftfixture13f2xPointYieldyAA03F2xC0VSi_SitYaFTu", 100, 200, 101, 201, true},
		{"negative", "$s12swiftfixture8f2xPointyAA03F2xC0VSi_SitYaF", "$s12swiftfixture8f2xPointyAA03F2xC0VSi_SitYaFTu", -3, 0, -3, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			buf := newF2Buffer(int(size))
			defer buf.free()
			decoy := newF2Buffer(int(size))
			defer decoy.free()

			p := AsyncPlan{Symbol: tc.sym, Args: 3, Result: AsyncResultIndirect}
			c, err := p.StartWith(rt, asyncFn(t, tc.afp), 0, buf.addr(),
				[]uintptr{uintptr(tc.x), uintptr(tc.y), decoy.addr()})
			if err != nil {
				t.Fatalf("StartWith: %v", err)
			}
			defer c.Release()
			if err := c.Enqueue(); err != nil {
				t.Fatalf("Enqueue: %v", err)
			}
			out := c.Wait()

			if buf.poisoned() {
				t.Fatalf("the result buffer is untouched poison; the callee wrote nothing into it")
			}
			if !decoy.poisoned() {
				t.Fatalf("the decoy buffer, passed in a register the callee does not declare, was written; the write did not go through x0 specifically")
			}
			if !buf.guardIntact() {
				t.Fatalf("the callee wrote past the %d bytes its own value witness table declares", size)
			}
			want := tc.wantX*1000 + tc.wantY
			if got := f2PointCode(t, buf.addr()); got != want {
				t.Fatalf("Swift reads the buffer back as code %d, want %d", got, want)
			}
			if out.Value != 0 {
				// Not a failure: x0 on resume is not the result
				// for an indirect callee, and this records what
				// it in fact held.
				t.Logf("x0 on resume was %#x; an indirect callee's result is the buffer and not this register", out.Value)
			}
		})
	}
}

// TestF2AsyncIndirectResultThrownPathWritesNothing is the hazard, stated as a
// number rather than as an argument.
//
// The success direction runs FIRST on the same callee, so the buffer is known
// to be written at all before anything is concluded from it not being written.
// On the thrown path the callee writes NOTHING: all bytes come back as poison
// and x20 holds a non-zero error box. A binding that read the buffer before
// checking x20 would decode poison and report it as a value.
func TestF2AsyncIndirectResultThrownPathWritesNothing(t *testing.T) {
	rt := asyncRuntime(t)
	_, size := f2ValueWitnessSize(t, "$s12swiftfixture8F2xPointVMa")
	const (
		sym = "$s12swiftfixture14f2xPointThrowsyAA03F2xC0VSi_SitYaKF"
		afp = "$s12swiftfixture14f2xPointThrowsyAA03F2xC0VSi_SitYaKFTu"
	)
	p := AsyncPlan{Symbol: sym, Args: 2, Result: AsyncResultIndirect, Throws: true}

	// The success direction, first.
	ok := newF2Buffer(int(size))
	defer ok.free()
	c, err := p.StartWith(rt, asyncFn(t, afp), 0, ok.addr(), []uintptr{6, 8})
	if err != nil {
		t.Fatalf("StartWith: %v", err)
	}
	defer c.Release()
	if err := c.Enqueue(); err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	if out := c.Wait(); out.Err != 0 {
		t.Fatalf("f2xPointThrows(6, 8) threw %#x; the success direction must not throw or the thrown one proves nothing", out.Err)
	}
	if ok.poisoned() {
		t.Fatal("the success path left the buffer untouched; this callee cannot show the difference")
	}
	if got, want := f2PointCode(t, ok.addr()), 12*1000+16; got != want {
		t.Fatalf("success path code %d, want %d", got, want)
	}

	// The thrown direction, over the same poison.
	bad := newF2Buffer(int(size))
	defer bad.free()
	c2, err := p.StartWith(rt, asyncFn(t, afp), 0, bad.addr(), []uintptr{^uintptr(0) /* -1 */, 8})
	if err != nil {
		t.Fatalf("StartWith: %v", err)
	}
	defer c2.Release()
	if err := c2.Enqueue(); err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	out := c2.Wait()
	if out.Err == 0 {
		t.Fatal("f2xPointThrows(-1, 8) reported no error in x20")
	}
	if !bad.poisoned() {
		t.Fatalf("the thrown path wrote into the result buffer; the ordering rule this slice landed rests on it not doing that")
	}
	releaseSwiftError(t, out.Err)
}

// TestF2AsyncSelfInX20 drives an async method of a final class to completion
// from Go, with the receiver in x20, and compares against Swift's own awaited
// answer for the same receiver and argument.
//
// Swift's answer is computed by Swift: f2xBoxStepBySwift creates a receiver,
// awaits the member itself and returns what it got. Go arrives at the same
// number through a task it created, a frame it allocated from the callee's own
// async function pointer, a receiver it put in x20 and a resume funclet it
// wrote.
func TestF2AsyncSelfInX20(t *testing.T) {
	rt := asyncRuntime(t)
	box := newF2xBox(t, 5)
	defer releaseObject(t, box)

	p := AsyncPlan{
		Symbol: "$s12swiftfixture6F2xBoxC4stepyS2iYaF",
		Args:   1, Result: AsyncResultInt, Self: true,
	}
	c, err := p.StartWith(rt, asyncFn(t, "$s12swiftfixture6F2xBoxC4stepyS2iYaFTu"), box, 0, []uintptr{3})
	if err != nil {
		t.Fatalf("StartWith: %v", err)
	}
	defer c.Release()
	if err := c.Enqueue(); err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	out := c.Wait()
	runtime.KeepAlive(box)

	var a [7]uintptr
	a[0], a[1] = 5, 3
	swift, _, _, _, err := Call(getSymbol(t, libPath, "$s12swiftfixture17f2xBoxStepBySwiftyS2i_SitF"), 0, &a, 2)
	if err != nil {
		t.Fatalf("f2xBoxStepBySwift: %v", err)
	}
	if out.Value != swift {
		t.Fatalf("Go's call answered %d, Swift's own awaited answer is %d", int(out.Value), int(swift))
	}
	if int(out.Value) != 53 {
		t.Fatalf("both sides answered %d, which is not 5*10+3; the two agree on something wrong", int(out.Value))
	}
}

// TestF2AsyncSelfIsNotSpeculative is the negative half of the placement: a
// plan that declares no receiver refuses one, and a plan that declares one
// refuses a null.
//
// Neither is a style rule. x20 is the error register on resume, so a package
// that wrote it speculatively for a callee that does not read it would be
// writing the register it later reads an error out of; and a null receiver
// reaches the callee's first load after the suspension, where the fault has
// nothing left to name.
func TestF2AsyncSelfIsNotSpeculative(t *testing.T) {
	rt := asyncRuntime(t)
	fn := asyncFn(t, "$s12swiftfixture6F2xBoxC4stepyS2iYaFTu")

	withSelf := AsyncPlan{Symbol: "step", Args: 1, Result: AsyncResultInt, Self: true}
	if _, err := withSelf.StartWith(rt, fn, 0, 0, []uintptr{3}); err == nil {
		t.Fatal("a plan declaring a receiver started with a null one")
	}
	noSelf := AsyncPlan{Symbol: "step", Args: 1, Result: AsyncResultInt}
	if _, err := noSelf.StartWith(rt, fn, 0x1234, 0, []uintptr{3}); err == nil {
		t.Fatal("a plan declaring no receiver accepted one")
	}
	indirect := AsyncPlan{Symbol: "p", Args: 1, Result: AsyncResultIndirect}
	if _, err := indirect.StartWith(rt, fn, 0, 0, []uintptr{3}); err == nil {
		t.Fatal("a plan returning indirectly started with no result buffer")
	}
	direct := AsyncPlan{Symbol: "p", Args: 1, Result: AsyncResultInt}
	if _, err := direct.StartWith(rt, fn, 0, 0x1234, []uintptr{3}); err == nil {
		t.Fatal("a plan returning in registers accepted a result buffer")
	}
	// Eight arguments and an indirect result need nine registers.
	wide := AsyncPlan{Symbol: "p", Args: 8, Result: AsyncResultIndirect}
	if err := wide.Validate(); err == nil {
		t.Fatal("eight arguments plus an indirect result validated; the result consumes x0")
	}
}

// TestF2AsyncStaticMemberNeedsNoSelf is specialize's shape: a static async
// throws method of an extension of a resilient struct, returning that struct.
//
// A static member of a struct is called with NO metatype and no self register
// at all — measured against the compiler's own caller — so this plan declares
// no receiver, and the call still delivers. Both directions run: the thrown
// one leaves the result buffer as poison.
func TestF2AsyncStaticMemberNeedsNoSelf(t *testing.T) {
	rt := asyncRuntime(t)
	_, size := f2ValueWitnessSize(t, "$s12swiftfixture8F2xModelVMa")
	const (
		sym = "$s12swiftfixture8F2xModelV10specialize4seed5scaleACSi_SitYaKFZ"
		afp = "$s12swiftfixture8F2xModelV10specialize4seed5scaleACSi_SitYaKFZTu"
	)
	p := AsyncPlan{Symbol: sym, Args: 2, Result: AsyncResultIndirect, Throws: true}

	buf := newF2Buffer(int(size))
	defer buf.free()
	c, err := p.StartWith(rt, asyncFn(t, afp), 0, buf.addr(), []uintptr{6, 7})
	if err != nil {
		t.Fatalf("StartWith: %v", err)
	}
	defer c.Release()
	if err := c.Enqueue(); err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	if out := c.Wait(); out.Err != 0 {
		t.Fatalf("specialize(6, 7) threw %#x", out.Err)
	}
	var a [7]uintptr
	code, _, _, _, err := Call(getSymbol(t, libPath, "$s12swiftfixture8F2xModelV4codeSivg"), buf.addr(), &a, 0)
	if err != nil {
		t.Fatalf("F2xModel.code: %v", err)
	}
	if code != 42 {
		t.Fatalf("specialize(6, 7).code = %d, want 42", int(code))
	}

	bad := newF2Buffer(int(size))
	defer bad.free()
	c2, err := p.StartWith(rt, asyncFn(t, afp), 0, bad.addr(), []uintptr{^uintptr(0), 7})
	if err != nil {
		t.Fatalf("StartWith: %v", err)
	}
	defer c2.Release()
	if err := c2.Enqueue(); err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	out := c2.Wait()
	if out.Err == 0 {
		t.Fatal("specialize(-1, 7) reported no error")
	}
	if !bad.poisoned() {
		t.Fatal("the thrown path wrote into the result buffer")
	}
	releaseSwiftError(t, out.Err)
}

// newF2xBox constructs one F2xBox and returns the +1 reference the caller now
// owns.
func newF2xBox(t *testing.T, v int) uintptr {
	t.Helper()
	var a [7]uintptr
	a[0] = 0
	meta, _, _, _, err := Call(getSymbol(t, libPath, "$s12swiftfixture6F2xBoxCMa"), 0, &a, 1)
	if err != nil {
		t.Fatalf("F2xBox metadata: %v", err)
	}
	a[0] = uintptr(v)
	obj, _, _, _, err := Call(getSymbol(t, libPath, "$s12swiftfixture6F2xBoxC1vACSi_tcfC"), meta, &a, 1)
	if err != nil {
		t.Fatalf("F2xBox.init: %v", err)
	}
	if obj == 0 {
		t.Fatal("F2xBox.init returned nil")
	}
	return obj
}

func releaseObject(t *testing.T, obj uintptr) {
	t.Helper()
	h := getSymbol(t, "/usr/lib/swift/libswiftCore.dylib", "swift_release")
	var a [7]uintptr
	a[0] = obj
	if _, _, _, _, err := Call(h, 0, &a, 1); err != nil {
		t.Fatalf("swift_release: %v", err)
	}
}

func releaseSwiftError(t *testing.T, box uintptr) {
	t.Helper()
	h := getSymbol(t, "/usr/lib/swift/libswiftCore.dylib", "swift_errorRelease")
	var a [7]uintptr
	a[0] = box
	if _, _, _, _, err := Call(h, 0, &a, 1); err != nil {
		t.Fatalf("swift_errorRelease: %v", err)
	}
}
