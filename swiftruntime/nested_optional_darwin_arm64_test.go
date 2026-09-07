//go:build darwin && arm64

package swiftruntime_test

import (
	"path/filepath"
	"runtime"
	"testing"

	"github.com/tmc/swiftgo/internal/dl"
	fixturebuild "github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

// TestNestedOptionalStates passes Go-constructed storage to native observers.
// It qualifies Optional construction and witnesses, not a by-value Optional ABI.
func TestNestedOptionalStates(t *testing.T) {
	dir, err := fixturebuild.BuildAs("optionalprobe", filepath.Join("testdata", "optional.swift"))
	if err != nil {
		fixturebuild.SkipOrFail(t, "optional fixture: %v", err)
		return
	}
	lib := filepath.Join(dir, "liboptionalprobe.dylib")
	handle, err := dl.Dlopen(lib, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	rt := open(t)
	if err := rt.Load(lib); err != nil {
		t.Fatal(err)
	}
	call := func(t testing.TB, name string, value *swiftruntime.ManagedValue) (uintptr, uintptr) {
		t.Helper()
		fn, err := dl.Dlsym(handle, name)
		if err != nil {
			t.Fatal(err)
		}
		var args [7]uintptr
		n := 0
		if value != nil {
			args[0] = uintptr(value.Pointer())
			n = 1
		}
		a, b, _, _, err := swiftcall.Call(fn, 0, &args, n)
		runtime.KeepAlive(value)
		if err != nil {
			t.Fatal(err)
		}
		return a, b
	}
	const countSymbol = "$s13optionalprobe12destroyCountSiyF"
	type payloadCase struct {
		mangled, observer string
		reference         bool
	}
	// Full demangled signatures, checked with the fixture's Swift demangler:
	// observeInt(UnsafePointer<Int??>) -> (Int, Int)
	// observeRef(UnsafePointer<Tracker??>) -> Int
	integer := payloadCase{"Si", "$s13optionalprobe10observeIntySi_SitSPySiSgSgGF", false}
	reference := payloadCase{"13optionalprobe7TrackerC", "$s13optionalprobe10observeRefySiSPyAA7TrackerCSgSgGF", true}
	tests := []struct {
		name    string
		payload payloadCase
		state   int
		take    bool
	}{
		{"Int/none/copy", integer, 0, false},
		{"Int/some-none/copy", integer, 1, false},
		{"Int/some-some/copy", integer, 2, false},
		{"Int/none/take", integer, 0, true},
		{"Int/some-none/take", integer, 1, true},
		{"Int/some-some/take", integer, 2, true},
		{"Tracker/none/copy", reference, 0, false},
		{"Tracker/some-none/copy", reference, 1, false},
		{"Tracker/some-some/copy", reference, 2, false},
		{"Tracker/none/take", reference, 0, true},
		{"Tracker/some-none/take", reference, 1, true},
		{"Tracker/some-some/take", reference, 2, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before, _ := call(t, countSymbol, nil)
			own := func(v *swiftruntime.ManagedValue, err error) *swiftruntime.ManagedValue {
				t.Helper()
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
			payload, err := rt.TypeByMangledName(tt.payload.mangled)
			if err != nil {
				t.Fatal(err)
			}
			inner := own(rt.NewOptionalNone(payload))
			if tt.state == 2 {
				base := own(swiftruntime.NewManagedValue(payload))
				if tt.payload.reference {
					object, _ := call(t, "$s13optionalprobe11makeTrackerAA0C0CyF", nil)
					*(*uintptr)(base.Pointer()) = object
				} else {
					*(*int64)(base.Pointer()) = 42
				}
				base.SetInitialized()
				inner = own(rt.NewOptionalSome(base))
				if err := base.Destroy(); err != nil {
					t.Fatal(err)
				}
			}
			var outer *swiftruntime.ManagedValue
			if tt.state == 0 {
				outer = own(rt.NewOptionalNone(inner.Type()))
			} else if tt.take {
				outer = own(rt.NewOptionalSomeTake(inner))
				if inner.Pointer() != nil || inner.Initialized() {
					t.Fatal("taken inner optional remains live")
				}
			} else {
				outer = own(rt.NewOptionalSome(inner))
			}
			if err := inner.Destroy(); err != nil {
				t.Fatal(err)
			}
			got, number := call(t, tt.payload.observer, outer)
			if got != uintptr(tt.state) || (!tt.payload.reference && tt.state == 2 && number != 42) {
				t.Errorf("native observation = (%d, %d), want state %d and payload 42 when present", got, number, tt.state)
			}
			if count, _ := call(t, countSymbol, nil); count != before {
				t.Errorf("premature destruction: %d, want %d", count, before)
			}
			if err := outer.Destroy(); err != nil {
				t.Fatal(err)
			}
			want := before
			if tt.payload.reference && tt.state == 2 {
				want++
			}
			if count, _ := call(t, countSymbol, nil); count != want {
				t.Errorf("destroy count = %d, want %d", count, want)
			}
		})
	}
}
