//go:build darwin && arm64

package swiftarray_test

import (
	"errors"
	"fmt"
	"math"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/swiftarray"
)

func TestValueLenAndElement(t *testing.T) {
	var nilVal *swiftarray.Value
	if got := nilVal.Len(); got != 0 {
		t.Errorf("(*Value)(nil).Len() = %d, want 0", got)
	}
	if _, err := nilVal.Element(0); err == nil {
		t.Error("(*Value)(nil).Element(0) = nil error, want error")
	}

	var zero swiftarray.Value
	if got := zero.Len(); got != 0 {
		t.Errorf("zero.Len() = %d, want 0", got)
	}
	if _, err := zero.Element(0); err == nil {
		t.Error("zero.Element(0) = nil error, want error")
	}

	builder, err := swiftarray.NewBuilder("Si")
	if err != nil {
		t.Fatalf("NewBuilder(Int): %v", err)
	}

	arr, err := builder.Build(3, func(p unsafe.Pointer) {
		for i := range 3 {
			*(*int)(swiftarray.ElementPointer(p, i, builder.Stride())) = (i + 1) * 100
		}
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	defer func() {
		if err := arr.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	}()

	if got := arr.Len(); got != 3 {
		t.Fatalf("arr.Len() = %d, want 3", got)
	}
	for i := range 3 {
		p, err := arr.Element(i)
		if err != nil {
			t.Fatalf("arr.Element(%d): %v", i, err)
		}
		if got, want := *(*int)(p), (i+1)*100; got != want {
			t.Errorf("arr.Element(%d) = %d, want %d", i, got, want)
		}
	}
	for _, bad := range []int{-1, 3, 100} {
		if _, err := arr.Element(bad); err == nil {
			t.Errorf("arr.Element(%d) = nil error, want out-of-range error", bad)
		}
	}

	moved, err := arr.Take()
	if err != nil {
		t.Fatalf("Take: %v", err)
	}
	defer func() {
		if err := moved.Close(); err != nil {
			t.Errorf("moved.Close: %v", err)
		}
	}()
	if got := arr.Len(); got != 0 {
		t.Errorf("taken arr.Len() = %d, want 0", got)
	}
	if _, err := arr.Element(0); err == nil {
		t.Error("taken arr.Element(0) = nil error, want error")
	}
}

func TestValueAll(t *testing.T) {
	builder, err := swiftarray.NewBuilder("Si")
	if err != nil {
		t.Fatalf("NewBuilder(Int): %v", err)
	}

	t.Run("nil-zero-released", func(t *testing.T) {
		var nilVal *swiftarray.Value
		for range nilVal.All() {
			t.Fatal("nil *Value yielded an element")
		}

		var zero swiftarray.Value
		for range zero.All() {
			t.Fatal("zero Value yielded an element")
		}

		arr, err := builder.Build(2, func(p unsafe.Pointer) {
			*(*int)(swiftarray.ElementPointer(p, 0, builder.Stride())) = 1
			*(*int)(swiftarray.ElementPointer(p, 1, builder.Stride())) = 2
		})
		if err != nil {
			t.Fatalf("Build: %v", err)
		}
		moved, err := arr.Take()
		if err != nil {
			t.Fatalf("Take: %v", err)
		}
		// arr is now taken/closed (word == 0).
		for range arr.All() {
			t.Fatal("taken Value yielded an element")
		}
		if err := moved.Close(); err != nil {
			t.Fatalf("Close: %v", err)
		}
		for range moved.All() {
			t.Fatal("closed Value yielded an element")
		}
	})

	tests := []struct {
		name      string
		count     int
		breakAt   int // -1 means do not break early
		wantElems []int
	}{
		{name: "empty", count: 0, breakAt: -1, wantElems: nil},
		{name: "single", count: 1, breakAt: -1, wantElems: []int{10}},
		{name: "seven", count: 7, breakAt: -1, wantElems: []int{10, 20, 30, 40, 50, 60, 70}},
		{name: "break-at-0", count: 5, breakAt: 0, wantElems: []int{10}},
		{name: "break-at-2", count: 5, breakAt: 2, wantElems: []int{10, 20, 30}},
		{name: "break-at-last", count: 4, breakAt: 3, wantElems: []int{10, 20, 30, 40}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			arr, err := builder.Build(tt.count, func(p unsafe.Pointer) {
				for i := range tt.count {
					*(*int)(swiftarray.ElementPointer(p, i, builder.Stride())) = (i + 1) * 10
				}
			})
			if err != nil {
				t.Fatalf("Build(%d): %v", tt.count, err)
			}
			defer func() {
				if err := arr.Close(); err != nil {
					t.Errorf("Release: %v", err)
				}
			}()

			if got := arr.Len(); got != tt.count {
				t.Fatalf("Len() = %d, want %d", got, tt.count)
			}

			var got []int
			for i, ptr := range arr.All() {
				if i != len(got) {
					t.Fatalf("yielded index %d, want %d", i, len(got))
				}
				elemPtr, err := arr.Element(i)
				if err != nil {
					t.Fatalf("Element(%d): %v", i, err)
				}
				if ptr != elemPtr {
					t.Fatalf("All() pointer %p != Element(%d) pointer %p", ptr, i, elemPtr)
				}
				got = append(got, *(*int)(ptr))
				if tt.breakAt >= 0 && i == tt.breakAt {
					break
				}
			}

			if len(got) != len(tt.wantElems) {
				t.Fatalf("visited %v (len %d), want %v (len %d)", got, len(got), tt.wantElems, len(tt.wantElems))
			}
			for i := range got {
				if got[i] != tt.wantElems[i] {
					t.Errorf("elem[%d] = %d, want %d", i, got[i], tt.wantElems[i])
				}
			}
		})
	}
}

func TestValueAllFloatStride(t *testing.T) {
	builder, err := swiftarray.NewBuilder("Sf")
	if err != nil {
		t.Fatalf("NewBuilder(Float): %v", err)
	}
	if got := builder.Stride(); got != 4 {
		t.Fatalf("Float stride = %d, want 4", got)
	}

	want := []float32{1.25, -2.5, 3.75, 4.0, 5.5}
	arr, err := builder.Build(len(want), func(p unsafe.Pointer) {
		for i, v := range want {
			*(*float32)(swiftarray.ElementPointer(p, i, builder.Stride())) = v
		}
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	defer func() {
		if err := arr.Close(); err != nil {
			t.Errorf("Release: %v", err)
		}
	}()

	visited := 0
	for i, ptr := range arr.All() {
		got := *(*float32)(ptr)
		if math.Float32bits(got) != math.Float32bits(want[i]) {
			t.Errorf("elem[%d] = %v, want %v", i, got, want[i])
		}
		visited++
	}
	if visited != len(want) {
		t.Errorf("visited %d elements, want %d", visited, len(want))
	}
}

func TestValueAllNativeFixture(t *testing.T) {
	builder, err := swiftarray.NewBuilder("Si")
	if err != nil {
		t.Fatalf("NewBuilder(Int): %v", err)
	}
	makeIntArray := fixture(t, "$s12swiftfixture12makeIntArrayySaySiGSiF")

	for _, count := range []int{0, 1, 7} {
		t.Run(fmt.Sprintf("count-%d", count), func(t *testing.T) {
			word, _ := call1(t, makeIntArray, uintptr(count))
			arr := builder.Wrap(word)
			defer func() {
				if err := arr.Close(); err != nil {
					t.Errorf("Release: %v", err)
				}
			}()

			if got := arr.Len(); got != count {
				t.Fatalf("Len() = %d, want %d", got, count)
			}
			visited := 0
			for i, ptr := range arr.All() {
				if got, want := *(*int)(ptr), i*10; got != want {
					t.Errorf("elem[%d] = %d, want %d", i, got, want)
				}
				visited++
			}
			if visited != count {
				t.Errorf("visited %d elements, want %d", visited, count)
			}
		})
	}
}

func TestValueAllZeroAlloc(t *testing.T) {
	builder, err := swiftarray.NewBuilder("Si")
	if err != nil {
		t.Fatalf("NewBuilder(Int): %v", err)
	}
	arr, err := builder.Build(8, func(p unsafe.Pointer) {
		for i := range 8 {
			*(*int)(swiftarray.ElementPointer(p, i, builder.Stride())) = i + 1
		}
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	defer func() {
		if err := arr.Close(); err != nil {
			t.Errorf("Release: %v", err)
		}
	}()

	var sink int
	allocs := testing.AllocsPerRun(1000, func() {
		sum := 0
		for _, ptr := range arr.All() {
			sum += *(*int)(ptr)
		}
		sink = sum
	})
	if sink != 36 {
		t.Fatalf("sum = %d, want 36", sink)
	}
	if allocs != 0 {
		t.Errorf("All() allocated %.2f times per run, want 0", allocs)
	}
}

func ExampleValue_All() {
	builder, err := swiftarray.NewBuilder("Si")
	if err != nil {
		panic(err)
	}
	arr, err := builder.Build(3, func(p unsafe.Pointer) {
		for i := range 3 {
			*(*int)(swiftarray.ElementPointer(p, i, builder.Stride())) = (i + 1) * 10
		}
	})
	if err != nil {
		panic(err)
	}
	defer arr.Close()

	for i, ptr := range arr.All() {
		fmt.Printf("%d:%d\n", i, *(*int)(ptr))
	}
	// Output:
	// 0:10
	// 1:20
	// 2:30
}

func TestValueEach(t *testing.T) {
	builder, err := swiftarray.NewBuilder("Si")
	if err != nil {
		t.Fatalf("NewBuilder(Int): %v", err)
	}

	decodeInt := func(p unsafe.Pointer) (int, error) {
		return *(*int)(p), nil
	}

	t.Run("nil-zero-released-empty", func(t *testing.T) {
		var nilVal *swiftarray.Value
		for v, err := range nilVal.Each(decodeInt) {
			t.Fatalf("nil *Value yielded (%v, %v)", v, err)
		}

		var zero swiftarray.Value
		for v, err := range zero.Each(decodeInt) {
			t.Fatalf("zero Value yielded (%v, %v)", v, err)
		}

		empty, err := builder.Build(0, nil)
		if err != nil {
			t.Fatalf("Build(0): %v", err)
		}
		defer empty.Close()
		for v, err := range empty.Each(decodeInt) {
			t.Fatalf("empty Value yielded (%v, %v)", v, err)
		}

		arr, err := builder.Build(2, func(p unsafe.Pointer) {
			*(*int)(swiftarray.ElementPointer(p, 0, builder.Stride())) = 1
			*(*int)(swiftarray.ElementPointer(p, 1, builder.Stride())) = 2
		})
		if err != nil {
			t.Fatalf("Build(2): %v", err)
		}
		moved, err := arr.Take()
		if err != nil {
			t.Fatalf("Take: %v", err)
		}
		defer moved.Close()
		for v, err := range arr.Each(decodeInt) {
			t.Fatalf("taken Value yielded (%v, %v)", v, err)
		}
	})

	arr, err := builder.Build(4, func(p unsafe.Pointer) {
		for i := range 4 {
			*(*int)(swiftarray.ElementPointer(p, i, builder.Stride())) = (i + 1) * 10
		}
	})
	if err != nil {
		t.Fatalf("Build(4): %v", err)
	}
	defer func() {
		if err := arr.Close(); err != nil {
			t.Errorf("Release: %v", err)
		}
	}()

	t.Run("decode-all", func(t *testing.T) {
		var got []string
		for s, err := range arr.Each(func(p unsafe.Pointer) (string, error) {
			return fmt.Sprintf("n=%d", *(*int)(p)), nil
		}) {
			if err != nil {
				t.Fatalf("Each error: %v", err)
			}
			got = append(got, s)
		}
		want := []string{"n=10", "n=20", "n=30", "n=40"}
		if len(got) != len(want) {
			t.Fatalf("got %v, want %v", got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("got[%d] = %q, want %q", i, got[i], want[i])
			}
		}
	})

	t.Run("early-break", func(t *testing.T) {
		calls := 0
		var got []int
		for v, err := range arr.Each(func(p unsafe.Pointer) (int, error) {
			calls++
			return *(*int)(p), nil
		}) {
			if err != nil {
				t.Fatalf("Each error: %v", err)
			}
			got = append(got, v)
			if len(got) == 2 {
				break
			}
		}
		if calls != 2 || len(got) != 2 || got[0] != 10 || got[1] != 20 {
			t.Fatalf("early break: calls=%d got=%v, want calls=2 got=[10 20]", calls, got)
		}
	})

	t.Run("stop-on-decode-error", func(t *testing.T) {
		wantErr := errors.New("bad element")
		calls := 0
		var got []int
		var gotErr error
		for v, err := range arr.Each(func(p unsafe.Pointer) (int, error) {
			calls++
			n := *(*int)(p)
			if n == 30 {
				return 0, wantErr
			}
			return n, nil
		}) {
			if err != nil {
				gotErr = err
				continue // verify iterator stops even if loop body does not break
			}
			got = append(got, v)
		}
		if !errors.Is(gotErr, wantErr) {
			t.Fatalf("err = %v, want %v", gotErr, wantErr)
		}
		if calls != 3 {
			t.Fatalf("decode calls = %d, want 3 (must stop on error)", calls)
		}
		if len(got) != 2 || got[0] != 10 || got[1] != 20 {
			t.Fatalf("got = %v, want [10 20]", got)
		}
	})

	t.Run("nil-decode", func(t *testing.T) {
		var gotErr error
		count := 0
		for _, err := range arr.Each[int](nil) {
			count++
			gotErr = err
		}
		if count != 1 || gotErr == nil {
			t.Fatalf("nil decode: count=%d err=%v, want count=1 non-nil err", count, gotErr)
		}
	})
}
