//go:build darwin && arm64

package swiftclosure

import (
	"errors"
	"runtime"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftstring"
)

// TestCheckptrGoHeapIndirectBuffers verifies that indirect-result and
// indirect-argument closures pass Go's -race checkptr instrumentation when
// Swift echoes a pinned Go heap address back through x8 (f.Ret) or x0 (f.X[0]).
func TestCheckptrGoHeapIndirectBuffers(t *testing.T) {
	env := openEVEnv(t)

	// Allocate Go-heap buffers aligned to 8 bytes (via []uint64) and pin them
	// for the duration of the Swift calls. Passing Go-heap addresses in x8/x0
	// directly triggers checkptr if any trampoline callback converts uintptr
	// via unsafe.Add(nil, addr).
	words := func(n uintptr) ([]uint64, unsafe.Pointer) {
		nWords := (int(n) + 7) / 8
		if nWords < 1 {
			nWords = 1
		}
		buf := make([]uint64, nWords)
		return buf, unsafe.Pointer(&buf[0])
	}

	itemLayout := env.itemType.Layout()

	t.Run("EscapingValueResult", func(t *testing.T) {
		esc, err := LendEscapingValueResultFunc(env.itemType, env.itemFallback(t), func(dst unsafe.Pointer) error {
			return env.makeItemInto(t, dst, "go-heap-result", 77)
		})
		if err != nil {
			t.Fatalf("LendEscapingValueResultFunc: %v", err)
		}
		defer esc.Close()

		env.installClosure(t, evInstallItemGetASym, esc)
		defer env.callVoid(t, evClearItemGetASym)

		dstBuf, dstPtr := words(itemLayout.Size)
		var pin runtime.Pinner
		pin.Pin(&dstBuf[0])
		defer pin.Unpin()

		if _, err := swiftcall.Invoke(env.sym(t, evCallItemGetASym), 0, uintptr(dstPtr), nil); err != nil {
			t.Fatalf("callItemGetA into Go heap: %v", err)
		}
		defer func() {
			if err := env.itemType.Destroy(dstPtr); err != nil {
				t.Errorf("Destroy(dstPtr): %v", err)
			}
		}()

		label, count := env.readItem(t, dstPtr)
		if label != "go-heap-result" || count != 77 {
			t.Fatalf("got (%q, %d), want (%q, 77)", label, count, "go-heap-result")
		}
	})

	t.Run("EscapingValueResultFallback", func(t *testing.T) {
		esc, err := LendEscapingValueResultFunc(env.itemType, env.itemFallback(t), func(dst unsafe.Pointer) error {
			return errors.New("force fallback")
		})
		if err != nil {
			t.Fatalf("LendEscapingValueResultFunc: %v", err)
		}
		defer esc.Close()

		dstBuf, dstPtr := words(itemLayout.Size)
		var pin runtime.Pinner
		pin.Pin(&dstBuf[0])
		defer pin.Unpin()

		// Invoke the closure trampoline directly with x8 pointing into the Go heap.
		if _, err := swiftcall.Invoke(esc.Function(), esc.Context(), uintptr(dstPtr), nil); err != nil {
			t.Fatalf("direct invoke into Go heap: %v", err)
		}
		defer func() {
			if err := env.itemType.Destroy(dstPtr); err != nil {
				t.Errorf("Destroy(dstPtr): %v", err)
			}
		}()

		label, count := env.readItem(t, dstPtr)
		if label != "" || count != 0 {
			t.Fatalf("fallback = (%q, %d), want (\"\", 0)", label, count)
		}
	})

	t.Run("EscapingValueArgAndMap", func(t *testing.T) {
		var sawLabel string
		argEsc, err := LendEscapingValueArgFunc(env.itemType, Borrow, func(arg unsafe.Pointer) error {
			sawLabel, _ = env.readItem(t, arg)
			return nil
		})
		if err != nil {
			t.Fatalf("LendEscapingValueArgFunc: %v", err)
		}
		defer argEsc.Close()

		mapEsc, err := LendEscapingValueFunc(env.itemType, env.itemType, Consume, env.itemFallback(t), func(dst, arg unsafe.Pointer) error {
			lbl, cnt := env.readItem(t, arg)
			return env.makeItemInto(t, dst, lbl+"!", cnt+1)
		})
		if err != nil {
			t.Fatalf("LendEscapingValueFunc: %v", err)
		}
		defer mapEsc.Close()

		inBuf, inPtr := words(itemLayout.Size)
		outBuf, outPtr := words(itemLayout.Size)
		var pin runtime.Pinner
		pin.Pin(&inBuf[0])
		pin.Pin(&outBuf[0])
		defer pin.Unpin()

		if err := env.makeItemInto(t, inPtr, "heap-in", 11); err != nil {
			t.Fatalf("makeItemInto Go heap: %v", err)
		}

		// Borrow arg from Go heap.
		if _, err := swiftcall.Invoke(argEsc.Function(), argEsc.Context(), 0, []swiftcall.Arg{
			swiftcall.Int(uintptr(inPtr)),
		}); err != nil {
			_ = env.itemType.Destroy(inPtr)
			t.Fatalf("direct invoke argEsc: %v", err)
		}
		if sawLabel != "heap-in" {
			_ = env.itemType.Destroy(inPtr)
			t.Fatalf("argEsc saw %q, want %q", sawLabel, "heap-in")
		}

		// Consume inPtr from Go heap and write result into outPtr in Go heap.
		if _, err := swiftcall.Invoke(mapEsc.Function(), mapEsc.Context(), uintptr(outPtr), []swiftcall.Arg{
			swiftcall.Int(uintptr(inPtr)),
		}); err != nil {
			t.Fatalf("direct invoke mapEsc: %v", err)
		}
		defer func() {
			if err := env.itemType.Destroy(outPtr); err != nil {
				t.Errorf("Destroy(outPtr): %v", err)
			}
		}()

		if gotLbl, gotCnt := env.readItem(t, outPtr); gotLbl != "heap-in!" || gotCnt != 12 {
			t.Fatalf("mapEsc produced (%q, %d), want (%q, 12)", gotLbl, gotCnt, "heap-in!")
		}
	})

	t.Run("EscapingIndirectString", func(t *testing.T) {
		getEsc, err := LendEscapingIndirectStringFunc(func() string { return "heap-str-hello-world-long" })
		if err != nil {
			t.Fatalf("LendEscapingIndirectStringFunc: %v", err)
		}
		defer getEsc.Close()

		var gotArg string
		setEsc, err := LendEscapingIndirectStringArgFunc(Consume, func(s string) { gotArg = s })
		if err != nil {
			t.Fatalf("LendEscapingIndirectStringArgFunc: %v", err)
		}
		defer setEsc.Close()

		strBuf := new(swiftstring.String)
		var pin runtime.Pinner
		pin.Pin(strBuf)
		defer pin.Unpin()

		if _, err := swiftcall.Invoke(getEsc.Function(), getEsc.Context(), uintptr(unsafe.Pointer(strBuf)), nil); err != nil {
			t.Fatalf("direct invoke getEsc: %v", err)
		}
		if _, err := swiftcall.Invoke(setEsc.Function(), setEsc.Context(), 0, []swiftcall.Arg{
			swiftcall.Int(uintptr(unsafe.Pointer(strBuf))),
		}); err != nil {
			t.Fatalf("direct invoke setEsc: %v", err)
		}
		if gotArg != "heap-str-hello-world-long" {
			t.Fatalf("setEsc saw %q, want %q", gotArg, "heap-str-hello-world-long")
		}
	})

	t.Run("EscapingThrowingValue", func(t *testing.T) {
		esc, err := LendEscapingThrowingValueFunc(env.itemType, env.itemType, Consume, func(dst, arg unsafe.Pointer) error {
			lbl, _ := env.readItem(t, arg)
			return env.makeItemInto(t, dst, lbl+"-ok", 9)
		})
		if err != nil {
			t.Fatalf("LendEscapingThrowingValueFunc: %v", err)
		}
		defer esc.Close()

		inBuf, inPtr := words(itemLayout.Size)
		outBuf, outPtr := words(itemLayout.Size)
		var pin runtime.Pinner
		pin.Pin(&inBuf[0])
		pin.Pin(&outBuf[0])
		defer pin.Unpin()

		if err := env.makeItemInto(t, inPtr, "throw-in", 3); err != nil {
			t.Fatalf("makeItemInto: %v", err)
		}

		if _, err := swiftcall.Invoke(esc.Function(), esc.Context(), uintptr(outPtr), []swiftcall.Arg{
			swiftcall.Int(uintptr(inPtr)),
		}); err != nil {
			t.Fatalf("direct invoke throwing value: %v", err)
		}
		defer func() {
			if err := env.itemType.Destroy(outPtr); err != nil {
				t.Errorf("Destroy(outPtr): %v", err)
			}
		}()
		if got, _ := env.readItem(t, outPtr); got != "throw-in-ok" {
			t.Fatalf("throwing value label = %q, want %q", got, "throw-in-ok")
		}
	})
}
