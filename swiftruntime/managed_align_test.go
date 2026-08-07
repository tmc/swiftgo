//go:build darwin

package swiftruntime

import (
	"testing"
	"unsafe"
)

// TestNewManagedValueOverAllocates checks the invariant that makes
// NewManagedValue's buffer alignment independent of Go's allocator: the slice
// is stride+align-1 bytes long, and the value pointer is the first aligned
// address inside it.
//
// It is deliberately a white-box test, in package swiftruntime rather than
// swiftruntime_test, because the obvious black-box assertion -- allocate a
// value and check Pointer()%align == 0 -- has no teeth and cannot be given
// any. Go's allocator rounds an allocation up to a size class and hands out
// objects at multiples of that class's size from a page-aligned span, so an
// allocation of n bytes is aligned to gcd(pagesize, sizeclass(n)). Every
// power-of-two alignment a Swift type can ask for divides the size class its
// stride lands in, so a plain make([]byte, stride) is already aligned by
// construction, not by luck we could defeat with more rounds or a wider type.
// Deleting the over-allocation from NewManagedValue leaves every such
// assertion passing on arm64 -- that was measured, not assumed.
//
// Nor can a wider or hand-aligned type escape that. Sixteen is the ceiling:
// every stdlib SIMD type reports alignment 16 however large (SIMD16, SIMD32
// and SIMD64 of UInt8 have strides 16, 32 and 64 and alignment 16 apiece), and
// swiftc rejects a bigger one outright -- "@_alignment cannot increase
// alignment above maximum alignment of 16". A statistical loop fares no
// better: stride is by definition a multiple of alignment, and every Go size
// class a multiple-of-16 request rounds up to is itself a multiple of 16, so
// no type's stride lands on a 8-mod-16 address to catch.
//
// So the test asserts the mechanism instead of its usually-invisible effect.
// Do not "simplify" it into a modulo check on Pointer(): that is exactly the
// assertion that proves nothing.
func TestNewManagedValueOverAllocates(t *testing.T) {
	rt, err := Open()
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer rt.Close()

	tests := []struct {
		name    string
		mangled string
	}{
		{"simd16 uint8", "s6SIMD16Vys5UInt8VG"}, // alignment 16, above Go's guarantee
		{"simd64 uint8", "s6SIMD64Vys5UInt8VG"},
		{"string", "SS"},
		{"int", "Si"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			typ, err := rt.TypeByMangledName(tt.mangled)
			if err != nil {
				t.Fatalf("TypeByMangledName(%q): %v", tt.mangled, err)
			}
			layout := typ.Layout()
			align := layout.Alignment
			if align == 0 {
				align = 1
			}

			mv, err := NewManagedValue(typ)
			if err != nil {
				t.Fatalf("NewManagedValue: %v", err)
			}
			defer mv.Destroy()

			// Over-allocation: without the extra align-1 bytes there is
			// no room to slide the value pointer up to an aligned
			// address, whatever the allocator happens to return.
			if want := layout.Stride + align - 1; uintptr(len(mv.buf)) != want {
				t.Errorf("len(buf) = %d, want stride+align-1 = %d (stride %d, align %d)",
					len(mv.buf), want, layout.Stride, align)
			}

			// The value pointer is the first aligned address at or
			// after the start of the buffer, and a whole stride fits
			// between it and the end.
			base := uintptr(unsafe.Pointer(&mv.buf[0]))
			off := uintptr(mv.ptr) - base
			wantOff := (align - base%align) % align
			if off != wantOff {
				t.Errorf("value offset = %d, want %d (buffer at %#x, align %d)",
					off, wantOff, base, align)
			}
			if off+layout.Stride > uintptr(len(mv.buf)) {
				t.Errorf("value at offset %d overruns %d-byte buffer (stride %d)",
					off, len(mv.buf), layout.Stride)
			}
			if uintptr(mv.ptr)%align != 0 {
				t.Errorf("pointer %#x is %d past a %d-byte boundary",
					uintptr(mv.ptr), uintptr(mv.ptr)%align, align)
			}
		})
	}
}
