//go:build darwin && arm64

package swiftclosure

import (
	"runtime"
	"sync"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/swiftarray"
	"github.com/tmc/swiftgo/swiftcall"
)

// invokePair calls a (C1bPair) -> C1bPair applier. C1bPair is address-only
// outside its module, so the argument travels as an address and the result
// through x8, which Invoke takes as resultPtr. Both buffers are Go memory and
// must not move while Swift holds their addresses.
func invokePair(fn uintptr, l *Loan, in, res *[16]byte) error {
	var pinner runtime.Pinner
	pinner.Pin(in)
	pinner.Pin(res)
	defer pinner.Unpin()
	_, err := swiftcall.Invoke(fn, 0, uintptr(unsafe.Pointer(res)), []swiftcall.Arg{
		swiftcall.Int(l.Function()),
		swiftcall.Int(l.Context()),
		swiftcall.Int(uintptr(unsafe.Pointer(in))),
	})
	runtime.KeepAlive(in)
	runtime.KeepAlive(res)
	return err
}

var (
	intArrayOnce    sync.Once
	intArrayBuilder *swiftarray.Builder
	intArrayErr     error
)

func intArray(t *testing.T) *swiftarray.Builder {
	t.Helper()
	intArrayOnce.Do(func() {
		intArrayBuilder, intArrayErr = swiftarray.NewBuilder("Si")
	})
	if intArrayErr != nil {
		t.Skipf("Array<Int> builder unavailable: %v", intArrayErr)
	}
	return intArrayBuilder
}

// buildIntArray makes an Array<Int> at +1 that the caller releases.
func buildIntArray(t *testing.T, v []int) swiftarray.Value {
	t.Helper()
	a, err := intArray(t).Build(len(v), func(elements unsafe.Pointer) {
		copy(unsafe.Slice((*int)(elements), len(v)), v)
	})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// readIntArrayValue reads the elements of the Array<Int> named by word
// without taking ownership of it.
func readIntArrayValue(t *testing.T, word uintptr) []int {
	t.Helper()
	v := intArray(t).Wrap(word)
	n, err := v.Count()
	if err != nil {
		t.Fatal(err)
	}
	out := make([]int, n)
	for i := range out {
		p, err := v.Element(i)
		if err != nil {
			t.Fatal(err)
		}
		out[i] = *(*int)(p)
	}
	return out
}

// readBackIntArray is readIntArrayValue under the name the result-side call
// sites read better with.
func readBackIntArray(t *testing.T, word uintptr) []int {
	t.Helper()
	return readIntArrayValue(t, word)
}

// releaseIntArray releases an Array<Int> Swift returned at +1.
func releaseIntArray(t *testing.T, word uintptr) {
	t.Helper()
	if err := intArray(t).Wrap(word).Release(); err != nil {
		t.Fatal(err)
	}
}
