//go:build darwin && arm64

package swiftruntime_test

import (
	"errors"
	"runtime"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/swiftruntime"
)

func TestSinglePayloadTagBoundsAndKind(t *testing.T) {
	rt := open(t)

	int8T, err := rt.TypeByMangledName("s4Int8V")
	if err != nil {
		t.Fatal(err)
	}
	intT, err := rt.TypeByMangledName("Si")
	if err != nil {
		t.Fatal(err)
	}
	optInt8T, err := rt.OptionalType(int8T)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("rejects non-enum ManagedValue", func(t *testing.T) {
		mv, err := swiftruntime.NewManagedValue(intT)
		if err != nil {
			t.Fatal(err)
		}
		defer mv.Discard()

		if err := mv.StoreSinglePayloadTag(int8T, 1, 1); err == nil {
			t.Fatal("StoreSinglePayloadTag on non-enum Int succeeded, want error")
		}
		*(*int64)(mv.Pointer()) = 7
		mv.SetInitialized()
		if _, err := mv.SinglePayloadTag(int8T, 1); err == nil {
			t.Fatal("SinglePayloadTag on non-enum Int succeeded, want error")
		}
	})

	t.Run("rejects whichCase exceeding emptyCases", func(t *testing.T) {
		mv, err := swiftruntime.NewManagedValue(optInt8T)
		if err != nil {
			t.Fatal(err)
		}
		defer mv.Discard()

		if err := mv.StoreSinglePayloadTag(int8T, 2, 1); err == nil {
			t.Fatal("ManagedValue.StoreSinglePayloadTag(whichCase=2, emptyCases=1) succeeded, want error")
		}
		if err := int8T.StoreSinglePayloadTag(mv.Pointer(), 2, 1); err == nil {
			t.Fatal("Type.StoreSinglePayloadTag(whichCase=2, emptyCases=1) succeeded, want error")
		}
	})

	t.Run("rejects oversized emptyCases without heap corruption", func(t *testing.T) {
		type canary struct{ b [2]byte }
		var mvs []*swiftruntime.ManagedValue
		var canaries []*canary
		for range 64 {
			canaries = append(canaries, &canary{b: [2]byte{0xAA, 0xAA}})
			mv, err := swiftruntime.NewManagedValue(optInt8T)
			if err != nil {
				t.Fatal(err)
			}
			mvs = append(mvs, mv)
		}
		defer func() {
			for _, mv := range mvs {
				mv.Discard()
			}
		}()

		for _, mv := range mvs {
			if err := mv.StoreSinglePayloadTag(int8T, 0x04030201, 0x10000000); err == nil {
				t.Fatal("StoreSinglePayloadTag accepted oversized emptyCases=0x10000000 on 2-byte Optional<Int8>")
			}
			if err := mv.StoreSinglePayloadTag(int8T, 1, 255*256+1); err == nil {
				t.Fatal("StoreSinglePayloadTag accepted emptyCases requiring 2 tag bytes on 2-byte Optional<Int8>")
			}
		}

		for i, c := range canaries {
			if c.b != [2]byte{0xAA, 0xAA} {
				t.Fatalf("canary %d corrupted: got %#x, want 0xaaaa", i, c.b)
			}
		}

		// Valid store followed by oversized SinglePayloadTag read must also be rejected.
		if err := mvs[0].StoreSinglePayloadTag(int8T, 1, 1); err != nil {
			t.Fatalf("valid StoreSinglePayloadTag(.none): %v", err)
		}
		if tag, err := mvs[0].SinglePayloadTag(int8T, 1); err != nil || tag != 1 {
			t.Fatalf("SinglePayloadTag(1) = (%d, %v), want (1, nil)", tag, err)
		}
		if _, err := mvs[0].SinglePayloadTag(int8T, 0x10000000); err == nil {
			t.Fatal("SinglePayloadTag accepted oversized emptyCases=0x10000000 on 2-byte Optional<Int8>")
		}
	})
}

func TestTypeWitnessesRejectClosedRuntime(t *testing.T) {
	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatal(err)
	}
	if err := rt.Load(fixtureLib); err != nil {
		rt.Close()
		t.Fatalf("Load fixture: %v", err)
	}

	intT, err := rt.TypeByMangledName("Si")
	if err != nil {
		rt.Close()
		t.Fatal(err)
	}
	optIntT, err := rt.OptionalType(intT)
	if err != nil {
		rt.Close()
		t.Fatal(err)
	}
	pointT, err := rt.TypeByMangledName("12swiftfixture14ResilientPointV")
	if err != nil {
		rt.Close()
		t.Fatal(err)
	}
	rt.Close()

	var dst, src int64 = 10, 20
	var optBuf [16]byte
	var pin runtime.Pinner
	pin.Pin(&dst)
	pin.Pin(&src)
	pin.Pin(&optBuf[0])
	defer pin.Unpin()

	checkClosed := func(name string, err error) {
		t.Helper()
		if !errors.Is(err, swiftruntime.ErrClosed) {
			t.Errorf("%s on closed runtime err = %v, want ErrClosed", name, err)
		}
	}

	checkClosed("Type.Copy", intT.Copy(unsafe.Pointer(&dst), unsafe.Pointer(&src)))
	checkClosed("Type.Assign", intT.Assign(unsafe.Pointer(&dst), unsafe.Pointer(&src)))
	checkClosed("Type.Destroy", intT.Destroy(unsafe.Pointer(&dst)))
	checkClosed("Type.Take", intT.Take(unsafe.Pointer(&dst), unsafe.Pointer(&src)))
	if dst != 10 {
		t.Fatalf("closed runtime Type.Copy/Assign/Take mutated dst from 10 to %d", dst)
	}

	_, err = intT.SinglePayloadTag(unsafe.Pointer(&optBuf[0]), 1)
	checkClosed("Type.SinglePayloadTag", err)
	checkClosed("Type.StoreSinglePayloadTag", intT.StoreSinglePayloadTag(unsafe.Pointer(&optBuf[0]), 1, 1))

	_, err = optIntT.EnumTag(unsafe.Pointer(&optBuf[0]))
	checkClosed("Type.EnumTag", err)
	checkClosed("Type.ProjectEnumData", optIntT.ProjectEnumData(unsafe.Pointer(&optBuf[0])))
	checkClosed("Type.InjectEnumTag", optIntT.InjectEnumTag(unsafe.Pointer(&optBuf[0]), 1))

	_, err = pointT.FieldOffsets()
	checkClosed("Type.FieldOffsets", err)
}
