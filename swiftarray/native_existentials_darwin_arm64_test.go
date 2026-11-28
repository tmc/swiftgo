//go:build darwin && arm64

package swiftarray

import (
	"errors"
	"path/filepath"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftexistential"
	"github.com/tmc/swiftgo/swiftruntime"
)

func TestBuildNativeExistentials(t *testing.T) {
	src, err := filepath.Abs("testdata/nativeexistentials.swift")
	if err != nil {
		t.Fatal(err)
	}
	dir, err := fixture.BuildAs("existarray", src)
	if err != nil {
		t.Fatal(err)
	}
	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { rt.Close() })
	if err := rt.Load(filepath.Join(dir, "libexistarray.dylib")); err != nil {
		t.Fatal(err)
	}
	const mangled = "10existarray9ArrayCode_p"
	containers, err := swiftexistential.NewBuilder(rt, mangled)
	if err != nil {
		t.Fatal(err)
	}
	arrays, err := NewBuilderWithRuntime(rt, mangled)
	if err != nil {
		t.Fatal(err)
	}
	symbol := func(name string) uintptr {
		t.Helper()
		fn, err := rt.Symbol(name)
		if err != nil {
			t.Fatal(err)
		}
		return fn
	}
	call := func(fn uintptr, args ...uintptr) uintptr {
		t.Helper()
		var words [7]uintptr
		copy(words[:], args)
		result, _, _, _, err := swiftcall.Call(fn, 0, &words, len(args))
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	makeValue := func(b *swiftexistential.Builder) *swiftexistential.Value {
		t.Helper()
		v, err := b.New()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := v.Destroy(); err != nil {
				t.Error(err)
			}
		})
		return v
	}
	inline, boxed := makeValue(containers), makeValue(containers)
	init := symbol("native_existential_initialize")
	call(init, uintptr(inline.Pointer()), 3, 0)
	inline.SetInitialized()
	call(init, uintptr(boxed.Pointer()), 7, 1)
	boxed.SetInitialized()
	for _, tc := range []struct {
		v    *swiftexistential.Value
		want bool
	}{{inline, false}, {boxed, true}} {
		if got, err := tc.v.Boxed(); got != tc.want || err != nil {
			t.Fatalf("Boxed = (%t, %v), want %t", got, err, tc.want)
		}
	}

	empty, err := arrays.BuildNativeExistentials(nil)
	if err != nil {
		t.Fatal(err)
	}
	fold := symbol("$s10existarray4foldySiSayAA9ArrayCode_pGF")
	if got := call(fold, empty.Word()); got != 0 {
		t.Errorf("empty fold = %d", got)
	}
	if err := empty.Close(); err != nil {
		t.Fatal(err)
	}

	other, err := swiftexistential.NewBuilder(rt, "10existarray9OtherCode_p")
	if err != nil {
		t.Fatal(err)
	}
	wrong := makeValue(other)
	call(symbol("native_existential_initialize_other"), uintptr(wrong.Pointer()))
	wrong.SetInitialized()
	for _, inputs := range [][]*swiftexistential.Value{
		{inline, nil}, {inline, makeValue(containers)}, {inline, wrong},
	} {
		if v, err := arrays.BuildNativeExistentials(inputs); v.Word() != 0 || err == nil {
			t.Fatalf("invalid inputs produced array %#x and error %v", v.Word(), err)
		}
	}
	ints, err := NewBuilderWithRuntime(rt, "Si")
	if err != nil {
		t.Fatal(err)
	}
	if v, err := ints.BuildNativeExistentials(nil); v.Word() != 0 || err == nil {
		t.Fatalf("scalar builder accepted an existential array")
	}

	words := (*[5]uintptr)(boxed.Pointer())
	box := words[0]
	for _, i := range []int{0, 3, 4} {
		before := words[i]
		words[i] = 0
		bad, err := arrays.BuildNativeExistentials([]*swiftexistential.Value{inline, boxed})
		words[i] = before
		if bad.Word() != 0 || err == nil {
			t.Fatalf("accepted a zero existential word %d", i)
		}
	}
	retains := func() uint64 {
		t.Helper()
		n, err := rt.RetainCount(box)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	baseline := retains()
	fail := errors.New("injected pre-entry copy error")
	failed, err := arrays.buildCopies(2, func(dst unsafe.Pointer, i int) error {
		if i == 1 {
			if got := retains(); got != baseline+1 {
				t.Errorf("first copy retained box %d times, want %d", got, baseline+1)
			}
			return fail
		}
		return containers.Type().Copy(dst, boxed.Pointer())
	})
	if failed.Word() != 0 || !errors.Is(err, fail) || retains() != baseline {
		t.Fatalf("prefix rollback = (%#x, %v), box retains %d, want %d", failed.Word(), err, retains(), baseline)
	}

	a, err := arrays.BuildNativeExistentials([]*swiftexistential.Value{inline, boxed, inline, boxed})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if a.Word() != 0 {
			a.Close()
		}
	}()
	if got := retains(); got != baseline+2 {
		t.Errorf("duplicate boxes count = %d, want %d", got, baseline+2)
	}
	if err := inline.Destroy(); err != nil {
		t.Fatal(err)
	}
	if err := boxed.Destroy(); err != nil {
		t.Fatal(err)
	}
	destroyed := symbol("native_existential_destroyed")
	if got := call(destroyed); got != 0 {
		t.Fatalf("source destruction destroyed %d payloads still in the array", got)
	}
	if got := call(fold, a.Word()); got != 3737 {
		t.Errorf("native Swift fold = %d, want 3737", got)
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	if got := call(destroyed); got != 2 {
		t.Errorf("array destruction destroyed %d payloads, want 2", got)
	}
}
