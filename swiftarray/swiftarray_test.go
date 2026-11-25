package swiftarray

import (
	"testing"
	"unsafe"
)

func TestElementPointer(t *testing.T) {
	data := []int64{10, 20, 30, 40}
	dataPtr := unsafe.Pointer(&data[0])
	stride := unsafe.Sizeof(int64(0))

	p2 := ElementPointer(dataPtr, 2, stride)
	val := *(*int64)(p2)
	if val != 30 {
		t.Errorf("ElementPointer index 2 = %v, want 30", val)
	}

	// A stride other than a word proves the argument is used. Every Swift
	// type this package has been exercised against strides 8 bytes, so a
	// hardcoded 8 would pass all of them.
	narrow := []int32{1, 2, 3, 4}
	p3 := ElementPointer(unsafe.Pointer(&narrow[0]), 3, unsafe.Sizeof(int32(0)))
	if got := *(*int32)(p3); got != 4 {
		t.Errorf("ElementPointer index 3 at stride 4 = %v, want 4", got)
	}

	// Index zero must not move the pointer at all.
	if got := ElementPointer(dataPtr, 0, stride); got != dataPtr {
		t.Errorf("ElementPointer index 0 = %p, want %p", got, dataPtr)
	}
}

func TestReadHeader(t *testing.T) {
	// Lay the buffer out by hand rather than through Header, so the test
	// fails if Header stops matching Swift's: metadata, refcounts, count,
	// then capacity shifted left one bit over the bridging flag.
	var buf [4]uintptr
	buf[0] = 0x12345678 // metadata
	buf[1] = 0x2        // refcounts
	buf[2] = 5          // count
	buf[3] = 8<<1 | 1   // capacity 8, bridged verbatim

	parsed, err := ReadHeader(unsafe.Pointer(&buf[0]))
	if err != nil {
		t.Fatalf("ReadHeader: %v", err)
	}
	if parsed.Count != 5 {
		t.Errorf("Count = %d, want 5", parsed.Count)
	}
	if got := parsed.Capacity(); got != 8 {
		t.Errorf("Capacity() = %d, want 8", got)
	}
	if !parsed.BridgedVerbatim() {
		t.Error("BridgedVerbatim() = false, want true")
	}
}

func TestHeaderSize(t *testing.T) {
	// Swift's array buffer header is two HeapObject words plus count and
	// capacity. A Header that is not 32 bytes is reading the wrong fields.
	if got := unsafe.Sizeof(Header{}); got != 32 {
		t.Errorf("sizeof(Header) = %d, want 32", got)
	}
}

func TestReadHeaderNil(t *testing.T) {
	if _, err := ReadHeader(nil); err == nil {
		t.Error("ReadHeader(nil) = nil error, want one")
	}
}

func TestReadHeaderRejectsTaggedBridgeObject(t *testing.T) {
	var buf [4]uintptr
	buf[2] = 99
	base := uintptr(unsafe.Pointer(&buf[0]))
	for _, tag := range []uint64{
		0x4000_0000_0000_0000, // Cocoa bridged NSArray (bit 62)
		0x8000_0000_0000_0000, // ObjC tagged pointer (bit 63)
		0x0100_0000_0000_0000, // non-zero top tag byte
	} {
		tagged := testRawPointer(base | uintptr(tag))
		if _, err := ReadHeader(tagged); err == nil {
			t.Errorf("ReadHeader(tag=%#x) = nil error, want non-native bridged rejection", tag)
		}
	}
}

func testRawPointer(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}

func TestCapacityFlagIndependence(t *testing.T) {
	// Capacity and BridgedVerbatim share one word. Each must read only its
	// own part of it: a Capacity that forgot the shift would return an odd
	// number whenever the flag is set, and a BridgedVerbatim that masked
	// the wrong bit would follow the capacity's parity.
	for _, tt := range []struct {
		capacity int
		bridged  bool
	}{
		{0, false}, {0, true}, {1, false}, {1, true}, {7, true}, {8, false},
	} {
		var word uint = uint(tt.capacity) << 1
		if tt.bridged {
			word |= 1
		}
		h := Header{CapacityAndFlags: word}
		if got := h.Capacity(); got != tt.capacity {
			t.Errorf("word %#x: Capacity() = %d, want %d", word, got, tt.capacity)
		}
		if got := h.BridgedVerbatim(); got != tt.bridged {
			t.Errorf("word %#x: BridgedVerbatim() = %v, want %v", word, got, tt.bridged)
		}
	}
}
