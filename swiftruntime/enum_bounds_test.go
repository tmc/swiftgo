//go:build darwin || linux

package swiftruntime

import "testing"

func TestSinglePayloadExtraTagBytes(t *testing.T) {
	tests := []struct {
		name             string
		payloadSize      uintptr
		emptyCases       uint32
		extraInhabitants uint32
		want             uintptr
	}{
		{name: "zero empty cases", payloadSize: 0, emptyCases: 0, extraInhabitants: 0, want: 0},
		{name: "fits in extra inhabitants", payloadSize: 8, emptyCases: 1, extraInhabitants: 1, want: 0},
		{name: "fits in many extra inhabitants", payloadSize: 8, emptyCases: 100, extraInhabitants: 1000, want: 0},
		{name: "void payload 1 empty", payloadSize: 0, emptyCases: 1, extraInhabitants: 0, want: 1},
		{name: "void payload 255 empty", payloadSize: 0, emptyCases: 255, extraInhabitants: 0, want: 1},
		{name: "void payload 256 empty", payloadSize: 0, emptyCases: 256, extraInhabitants: 0, want: 2},
		{name: "void payload 65535 empty", payloadSize: 0, emptyCases: 65535, extraInhabitants: 0, want: 2},
		{name: "void payload 65536 empty", payloadSize: 0, emptyCases: 65536, extraInhabitants: 0, want: 4},
		{name: "int8 payload 1 empty", payloadSize: 1, emptyCases: 1, extraInhabitants: 0, want: 1},
		{name: "int8 payload max 1 tag byte", payloadSize: 1, emptyCases: 255 * 256, extraInhabitants: 0, want: 1},
		{name: "int8 payload needs 2 tag bytes", payloadSize: 1, emptyCases: 255*256 + 1, extraInhabitants: 0, want: 2},
		{name: "int8 payload needs 4 tag bytes", payloadSize: 1, emptyCases: 0x10000000, extraInhabitants: 0, want: 4},
		{name: "bool payload 254 xi 254 empty", payloadSize: 1, emptyCases: 254, extraInhabitants: 254, want: 0},
		{name: "bool payload 254 xi 255 empty", payloadSize: 1, emptyCases: 255, extraInhabitants: 254, want: 1},
		{name: "2-byte payload max 1 tag byte", payloadSize: 2, emptyCases: 255 * 65536, extraInhabitants: 0, want: 1},
		{name: "2-byte payload needs 2 tag bytes", payloadSize: 2, emptyCases: 255*65536 + 1, extraInhabitants: 0, want: 2},
		{name: "3-byte payload uint32 max empty", payloadSize: 3, emptyCases: 0xffffffff, extraInhabitants: 0, want: 2},
		{name: "4-byte payload 1 extra", payloadSize: 4, emptyCases: 1, extraInhabitants: 0, want: 1},
		{name: "4-byte payload uint32 max empty", payloadSize: 4, emptyCases: 0xffffffff, extraInhabitants: 0, want: 1},
		{name: "8-byte payload uint32 max empty", payloadSize: 8, emptyCases: 0xffffffff, extraInhabitants: 0, want: 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := singlePayloadExtraTagBytes(tc.payloadSize, tc.emptyCases, tc.extraInhabitants)
			if got != tc.want {
				t.Fatalf("singlePayloadExtraTagBytes(size=%d, empty=%d, xi=%d) = %d, want %d",
					tc.payloadSize, tc.emptyCases, tc.extraInhabitants, got, tc.want)
			}
		})
	}
}
