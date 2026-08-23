//go:build darwin && arm64

package swiftruntime_test

import (
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

func TestOptionalConstructorsUsePayloadWitnesses(t *testing.T) {
	rt := open(t)
	if err := rt.Load(fixtureLib); err != nil {
		t.Fatalf("load fixture: %v", err)
	}

	for _, mangled := range []string{"12swiftfixture14ResilientPointV"} {
		t.Run(mangled, func(t *testing.T) {
			payload, err := rt.TypeByMangledName(mangled)
			if err != nil {
				t.Fatalf("payload metadata: %v", err)
			}
			somePayload, err := swiftruntime.NewManagedValue(payload)
			if err != nil {
				t.Fatalf("payload storage: %v", err)
			}
			defer somePayload.Discard()
			for i := range unsafe.Slice((*byte)(somePayload.Pointer()), payload.Layout().Size) {
				unsafe.Slice((*byte)(somePayload.Pointer()), payload.Layout().Size)[i] = byte(i + 1)
			}
			somePayload.SetInitialized()

			some, err := rt.NewOptionalSome(somePayload)
			if err != nil {
				t.Fatalf("NewOptionalSome: %v", err)
			}
			defer some.Destroy()
			if want := mangled + "Sg"; some.Type().MangledName() != want {
				t.Fatalf("optional mangling = %q, want %q", some.Type().MangledName(), want)
			}
			if tag, err := payload.SinglePayloadTag(some.Pointer(), 1); err != nil || tag != 0 {
				t.Fatalf("some tag = %d, %v; want 0", tag, err)
			}

			none, err := rt.NewOptionalNone(payload)
			if err != nil {
				t.Fatalf("NewOptionalNone: %v", err)
			}
			defer none.Destroy()
			if tag, err := payload.SinglePayloadTag(none.Pointer(), 1); err != nil || tag != 1 {
				t.Fatalf("none tag = %d, %v; want 1", tag, err)
			}
		})
	}
}

func TestOptionalCopyAndTakeBalanceOwnership(t *testing.T) {
	rt := open(t)
	if err := rt.Load(fixtureLib); err != nil {
		t.Fatalf("load fixture: %v", err)
	}
	makeTracker := fixtureSymbol(t, "$s12swiftfixture11makeTrackerAA07DestroyC0CyF")
	getCount := fixtureSymbol(t, "$s12swiftfixture15getDestroyCountSiyF")
	payload, err := rt.TypeByMangledName("12swiftfixture14DestroyTrackerC")
	if err != nil {
		t.Fatalf("payload metadata: %v", err)
	}
	count := func() int {
		var args [7]uintptr
		r1, _, _, _, err := swiftcall.Call(getCount, 0, &args, 0)
		if err != nil {
			t.Fatalf("getDestroyCount: %v", err)
		}
		return int(r1)
	}
	newPayload := func() *swiftruntime.ManagedValue {
		mv, err := swiftruntime.NewManagedValue(payload)
		if err != nil {
			t.Fatalf("payload storage: %v", err)
		}
		var args [7]uintptr
		obj, _, _, _, err := swiftcall.Call(makeTracker, 0, &args, 0)
		if err != nil || obj == 0 {
			t.Fatalf("makeTracker = %#x, %v", obj, err)
		}
		*(*uintptr)(mv.Pointer()) = obj
		mv.SetInitialized()
		return mv
	}

	t.Run("copy", func(t *testing.T) {
		before := count()
		src := newPayload()
		optional, err := rt.NewOptionalSome(src)
		if err != nil {
			t.Fatalf("NewOptionalSome: %v", err)
		}
		if err := src.Destroy(); err != nil {
			t.Fatalf("destroy source: %v", err)
		}
		if got := count(); got != before {
			t.Fatalf("destroy count after source = %d, want %d; Optional did not retain its copy", got, before)
		}
		if err := optional.Destroy(); err != nil {
			t.Fatalf("destroy optional: %v", err)
		}
		if got := count(); got != before+1 {
			t.Fatalf("destroy count = %d, want %d", got, before+1)
		}
	})

	t.Run("take", func(t *testing.T) {
		before := count()
		src := newPayload()
		optional, err := rt.NewOptionalSomeTake(src)
		if err != nil {
			t.Fatalf("NewOptionalSomeTake: %v", err)
		}
		if src.Pointer() != nil || src.Initialized() {
			t.Fatal("taken source remains live")
		}
		if err := optional.Destroy(); err != nil {
			t.Fatalf("destroy optional: %v", err)
		}
		if got := count(); got != before+1 {
			t.Fatalf("destroy count = %d, want %d", got, before+1)
		}
	})

	t.Run("none", func(t *testing.T) {
		before := count()
		optional, err := rt.NewOptionalNone(payload)
		if err != nil {
			t.Fatalf("NewOptionalNone: %v", err)
		}
		if err := optional.Destroy(); err != nil {
			t.Fatalf("destroy optional: %v", err)
		}
		if got := count(); got != before {
			t.Fatalf("destroy count = %d, want %d; none destroyed a payload", got, before)
		}
	})
}
