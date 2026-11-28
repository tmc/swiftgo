//go:build darwin && arm64

package swiftarray_test

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"unsafe"

	fixturebuild "github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftarray"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

const bridgedArraySource = `
import Foundation

public final class PlainObj: NSObject {
	public override init() { super.init() }
}

@_silgen_name("swiftarray_make_bridged_nsarray_heap")
public func makeBridgedNSArrayHeap() -> [AnyObject] {
	let a = PlainObj()
	let b = PlainObj()
	let ns = NSArray(objects: a, b)
	return ns as [AnyObject]
}

@_silgen_name("swiftarray_make_bridged_nsarray_tagged")
public func makeBridgedNSArrayTagged() -> [AnyObject] {
	let ns = NSArray(objects: NSString(string: "one"), NSString(string: "two"))
	return ns as [AnyObject]
}
`

var (
	bridgedOnce sync.Once
	bridgedImg  *swiftcall.Image
	bridgedErr  error
)

func openBridgedFixture(t *testing.T) *swiftcall.Image {
	t.Helper()
	bridgedOnce.Do(func() {
		dir, err := os.MkdirTemp("", "swiftgo-bridged-arr-")
		if err != nil {
			bridgedErr = err
			return
		}
		defer os.RemoveAll(dir)
		src := filepath.Join(dir, "BridgedArrMod.swift")
		if err := os.WriteFile(src, []byte(bridgedArraySource), 0o644); err != nil {
			bridgedErr = err
			return
		}
		built, err := fixturebuild.BuildAs("BridgedArrMod", src)
		if err != nil {
			bridgedErr = err
			return
		}
		img, err := swiftcall.Open(filepath.Join(built, "libBridgedArrMod.dylib"))
		if err != nil {
			bridgedErr = err
			return
		}
		bridgedImg = img
	})
	if bridgedErr != nil {
		fixturebuild.SkipOrFail(t, "build BridgedArrMod: %v", bridgedErr)
	}
	return bridgedImg
}

func TestBridgedNSArrayRejectedCleanly(t *testing.T) {
	img := openBridgedFixture(t)
	ab, err := swiftarray.NewBuilder("yXl")
	if err != nil {
		t.Fatalf("NewBuilder(yXl): %v", err)
	}

	for _, sym := range []string{
		"swiftarray_make_bridged_nsarray_heap",
		"swiftarray_make_bridged_nsarray_tagged",
	} {
		t.Run(sym, func(t *testing.T) {
			fn, err := img.Symbol(sym)
			if err != nil {
				t.Fatalf("Symbol(%s): %v", sym, err)
			}
			res, err := swiftcall.Invoke(fn, 0, 0, nil)
			if err != nil {
				t.Fatalf("Invoke(%s): %v", sym, err)
			}
			av := ab.Wrap(res.R1)
			defer func() {
				if err := av.Close(); err != nil {
					t.Errorf("Close bridged NSArray: %v", err)
				}
			}()

			if _, err := av.Header(); err == nil {
				t.Errorf("Header() on bridged NSArray (word=%#x) succeeded, want error", av.Word())
			}
			if _, err := av.Element(0); err == nil {
				t.Errorf("Element(0) on bridged NSArray succeeded, want error")
			}
			if got := av.Len(); got != 0 {
				t.Errorf("Len() on bridged NSArray = %d, want 0", got)
			}
			yielded := 0
			for range av.All() {
				yielded++
			}
			if yielded != 0 {
				t.Errorf("All() on bridged NSArray yielded %d elements, want 0", yielded)
			}
			for _, err := range av.Each(func(p unsafe.Pointer) (uintptr, error) { return *(*uintptr)(p), nil }) {
				t.Errorf("Each() on bridged NSArray yielded unexpected element (err=%v)", err)
			}
		})
	}
}

func TestNewBuilderAcceptsSymbolFormNames(t *testing.T) {
	for _, form := range []string{"Si", "$sSiN", "_$sSiN", "$sSiMa", "SiN"} {
		t.Run(form, func(t *testing.T) {
			b, err := swiftarray.NewBuilder(form)
			if err != nil {
				t.Fatalf("NewBuilder(%q): %v", form, err)
			}
			defer func() {
				if err := b.Close(); err != nil {
					t.Errorf("Builder.Close: %v", err)
				}
			}()
			if b.Stride() != 8 {
				t.Fatalf("NewBuilder(%q).Stride() = %d, want 8", form, b.Stride())
			}
			arr, err := b.Build(2, func(elems unsafe.Pointer) {
				*(*int64)(elems) = 11
				*(*int64)(unsafe.Add(elems, 8)) = 22
			})
			if err != nil {
				t.Fatalf("Build: %v", err)
			}
			defer func() {
				if err := arr.Close(); err != nil {
					t.Errorf("Close: %v", err)
				}
			}()
			if got := arr.Len(); got != 2 {
				t.Fatalf("Len() = %d, want 2", got)
			}
		})
	}
}

func TestNewBuilderWithRuntimeAndCloseIdempotent(t *testing.T) {
	if _, err := swiftarray.NewBuilderWithRuntime(nil, "Si"); err == nil {
		t.Fatal("NewBuilderWithRuntime(nil, Si) = nil error, want error")
	}
	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatalf("swiftruntime.Open: %v", err)
	}
	defer rt.Close()

	b, err := swiftarray.NewBuilderWithRuntime(rt, "Si")
	if err != nil {
		t.Fatalf("NewBuilderWithRuntime: %v", err)
	}
	// Closing a Builder backed by a shared Runtime must not close rt.
	if err := b.Close(); err != nil {
		t.Fatalf("Builder.Close (shared): %v", err)
	}
	if err := b.Close(); err != nil {
		t.Fatalf("second Builder.Close (shared): %v", err)
	}
	if _, err := rt.TypeByMangledName("Si"); err != nil {
		t.Fatalf("shared runtime broken after Builder.Close: %v", err)
	}

	owned, err := swiftarray.NewBuilder("Si")
	if err != nil {
		t.Fatalf("NewBuilder: %v", err)
	}
	arr, err := owned.Build(1, func(p unsafe.Pointer) { *(*int64)(p) = 42 })
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if err := arr.Close(); err != nil {
		t.Fatalf("first Value.Close: %v", err)
	}
	if arr.Word() != 0 {
		t.Fatalf("Word() after Close = %#x, want 0", arr.Word())
	}
	if err := arr.Close(); err != nil {
		t.Fatalf("second Value.Close: %v", err)
	}
	if err := owned.Close(); err != nil {
		t.Fatalf("first Builder.Close (owned): %v", err)
	}
	if err := owned.Close(); err != nil {
		t.Fatalf("second Builder.Close (owned): %v", err)
	}
	var nilBuilder *swiftarray.Builder
	if err := nilBuilder.Close(); err != nil {
		t.Fatalf("nil Builder.Close: %v", err)
	}
}
