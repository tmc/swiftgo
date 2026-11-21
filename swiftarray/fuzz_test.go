package swiftarray

import (
	"encoding/binary"
	"math"
	"testing"
	"unsafe"
)

func FuzzReadHeaderAndElementPointer(f *testing.F) {
	makeHdrBytes := func(meta, ref uint64, count int64, capFlags uint64) []byte {
		b := make([]byte, 32)
		binary.LittleEndian.PutUint64(b[0:8], meta)
		binary.LittleEndian.PutUint64(b[8:16], ref)
		binary.LittleEndian.PutUint64(b[16:24], uint64(count))
		binary.LittleEndian.PutUint64(b[24:32], capFlags)
		return b
	}

	f.Add([]byte{}, 0, uint64(8), uint8(0))
	f.Add([]byte{1, 2, 3}, 1, uint64(4), uint8(1))
	f.Add(makeHdrBytes(0, 0, 0, 0), 0, uint64(8), uint8(0))
	f.Add(makeHdrBytes(0x1234, 0x2, 5, 8<<1|1), 2, uint64(8), uint8(0))
	f.Add(makeHdrBytes(^uint64(0), ^uint64(0), -1, ^uint64(0)), -1, uint64(8), uint8(3))
	f.Add(makeHdrBytes(0, 0, math.MinInt64, ^uint64(0)), math.MaxInt, uint64(16), uint8(7))
	f.Add(makeHdrBytes(0, 0, math.MaxInt64, 1), math.MinInt, uint64(1), uint8(0))
	f.Add(makeHdrBytes(0xdeadbeef, 0xcafe, 0, 0), 4, uint64(0), uint8(0))

	f.Fuzz(func(t *testing.T, raw []byte, index int, strideRaw uint64, misalign uint8) {
		// 1. ReadHeader on nil must always fail cleanly.
		if _, err := ReadHeader(nil); err == nil {
			t.Fatal("ReadHeader(nil) = nil error, want error")
		}

		// 2. Copy arbitrary/truncated/oversized bytes into an aligned 32-byte buffer.
		var aligned [4]uintptr
		dst := unsafe.Slice((*byte)(unsafe.Pointer(&aligned[0])), unsafe.Sizeof(aligned))
		copy(dst, raw)

		h, err := ReadHeader(unsafe.Pointer(&aligned[0]))
		if err != nil {
			t.Fatalf("ReadHeader(aligned): %v", err)
		}
		if h.Metadata != aligned[0] || h.RefCounts != aligned[1] ||
			h.Count != int(aligned[2]) || h.CapacityAndFlags != uint(aligned[3]) {
			t.Fatalf("ReadHeader mismatch: got %+v, raw %x", h, aligned)
		}
		// Capacity shifts right by 1, so it must always be non-negative.
		if capVal := h.Capacity(); capVal < 0 {
			t.Fatalf("Capacity() = %d, want >= 0", capVal)
		}
		if h.BridgedVerbatim() != (h.CapacityAndFlags&1 != 0) {
			t.Fatalf("BridgedVerbatim() mismatch for %#x", h.CapacityAndFlags)
		}

		// 3. Misaligned pointers inside an allocated 64-byte buffer must be rejected.
		if off := int(misalign % 8); off != 0 {
			var padded [8]uintptr
			p := unsafe.Add(unsafe.Pointer(&padded[0]), off)
			if _, err := ReadHeader(p); err == nil {
				t.Fatalf("ReadHeader(misaligned +%d) = nil error, want error", off)
			}
		}

		// 4. ElementPointer edge cases: nil base, negative index, overflow, and valid slice access.
		stride := uintptr(strideRaw)
		if got := ElementPointer(nil, index, stride); got != nil {
			t.Fatalf("ElementPointer(nil, %d, %d) = %p, want nil", index, stride, got)
		}

		var backing [64]byte
		base := unsafe.Pointer(&backing[0])

		if index < 0 {
			if got := ElementPointer(base, index, stride); got != nil {
				t.Fatalf("ElementPointer(base, %d, %d) = %p, want nil", index, stride, got)
			}
			return
		}
		if index == 0 || stride == 0 {
			if got := ElementPointer(base, index, stride); got != base {
				t.Fatalf("ElementPointer(base, %d, %d) = %p, want %p", index, stride, got, base)
			}
			return
		}

		idx := uintptr(index)
		if idx > ^uintptr(0)/stride {
			if got := ElementPointer(base, index, stride); got != nil {
				t.Fatalf("ElementPointer overflow (%d * %d) = %p, want nil", index, stride, got)
			}
			return
		}

		// Only call unsafe.Add inside backing's bounds so -race/checkptr is strictly satisfied.
		offset := idx * stride
		if offset < uintptr(len(backing)) {
			got := ElementPointer(base, index, stride)
			want := unsafe.Pointer(&backing[offset])
			if got != want {
				t.Fatalf("ElementPointer(base, %d, %d) = %p, want %p", index, stride, got, want)
			}
		}
	})
}

func TestElementPointerEdgeCases(t *testing.T) {
	var data [4]int64
	base := unsafe.Pointer(&data[0])

	if p := ElementPointer(nil, 0, 8); p != nil {
		t.Errorf("ElementPointer(nil, 0, 8) = %p, want nil", p)
	}
	if p := ElementPointer(nil, 3, 8); p != nil {
		t.Errorf("ElementPointer(nil, 3, 8) = %p, want nil", p)
	}
	if p := ElementPointer(base, -1, 8); p != nil {
		t.Errorf("ElementPointer(base, -1, 8) = %p, want nil", p)
	}
	if p := ElementPointer(base, math.MinInt, 8); p != nil {
		t.Errorf("ElementPointer(base, MinInt, 8) = %p, want nil", p)
	}
	if p := ElementPointer(base, math.MaxInt, 16); p != nil {
		t.Errorf("ElementPointer(base, MaxInt, 16) = %p, want nil", p)
	}
	if p := ElementPointer(base, 5, 0); p != base {
		t.Errorf("ElementPointer(base, 5, 0) = %p, want %p", p, base)
	}
}
