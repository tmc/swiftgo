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
	hdr := Header{
		ObjectHeader: 0x12345678,
		Count:        5,
		Capacity:     8,
	}
	parsed, err := ReadHeader(unsafe.Pointer(&hdr))
	if err != nil {
		t.Fatalf("ReadHeader: %v", err)
	}
	if parsed.Count != 5 || parsed.Capacity != 8 {
		t.Errorf("ReadHeader = %+v, want count 5 cap 8", parsed)
	}
}
