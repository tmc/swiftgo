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
