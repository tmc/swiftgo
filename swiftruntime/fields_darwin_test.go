package swiftruntime_test

import (
	"testing"

	"github.com/tmc/swiftgo/swiftruntime"
)

// TestFieldOffsetsAreTheStructLayout reads the field-offset vector of the
// standard library's own structs and of a resilient fixture struct, and holds
// it to the layout the value witness table reports.
//
// The point of reading the vector at all is that a resilient struct's layout is
// not knowable from its declaration. The assertion here is therefore structural
// rather than a table of constants: the offsets must be ascending, distinct and
// inside the type's size, and the count must be the count the descriptor
// claims. A type whose vector this arithmetic reached wrongly would fail all
// three at once, because the words on either side of a field-offset vector are
// metadata pointers, which are far larger than any struct.
func TestFieldOffsetsAreTheStructLayout(t *testing.T) {
	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer rt.Close()

	cases := []struct {
		mangled string
		fields  int
	}{
		{"Si", 1},        // Swift.Int wraps one builtin word
		{"SS", 1},        // Swift.String wraps one guts value
		{"SaySiG", 1},    // Swift.Array wraps one buffer
		{"SS5IndexV", 1}, // a nested struct, to prove the parent is not read
		{"SDySiSiG", 1},  // Swift.Dictionary<Int, Int> wraps one native storage
	}
	for _, tc := range cases {
		t.Run(tc.mangled, func(t *testing.T) {
			typ, err := rt.TypeByMangledName(tc.mangled)
			if err != nil {
				t.Fatalf("no metadata for %s: %v", tc.mangled, err)
			}
			offsets, err := typ.FieldOffsets()
			if err != nil {
				t.Fatalf("FieldOffsets: %v", err)
			}
			if len(offsets) != tc.fields {
				t.Fatalf("%s has %d field offsets %v, want %d", typ.Name(), len(offsets), offsets, tc.fields)
			}
			size := typ.Layout().Size
			last := -1
			for i, off := range offsets {
				if int(off) <= last {
					t.Errorf("%s offsets %v are not ascending at index %d", typ.Name(), offsets, i)
				}
				if off >= size && size != 0 {
					t.Errorf("%s field %d is at offset %d, outside its %d bytes", typ.Name(), i, off, size)
				}
				last = int(off)
			}
		})
	}
}

// TestFieldOffsetsRefusesNonStructs holds the refusal to its exact string. A
// class puts the same two numbers elsewhere in its descriptor and an enum has
// no field-offset vector at all, so answering for either would be arithmetic
// over the wrong bytes with no fault to show for it.
func TestFieldOffsetsRefusesNonStructs(t *testing.T) {
	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer rt.Close()

	if _, err := (swiftruntime.Type{}).FieldOffsets(); err == nil {
		t.Error("the zero Type answered with field offsets")
	} else if err.Error() != "invalid type" {
		t.Errorf("error = %q, want %q", err.Error(), "invalid type")
	}

	// Swift.Optional is an enum and AnyKeyPath is a class; both are
	// reachable with no fixture.
	for _, tc := range []struct {
		mangled string
		want    string
	}{
		{"SiSg", "field offsets of Swift.Optional<Swift.Int>: a optional has no struct field-offset vector"},
		{"s10AnyKeyPathC", "field offsets of Swift.AnyKeyPath: a class has no struct field-offset vector"},
	} {
		typ, err := rt.TypeByMangledName(tc.mangled)
		if err != nil {
			t.Fatalf("metadata %s: %v", tc.mangled, err)
		}
		if _, err := typ.FieldOffsets(); err == nil {
			t.Errorf("%s answered with field offsets", tc.mangled)
		} else if err.Error() != tc.want {
			t.Errorf("error = %q, want %q", err.Error(), tc.want)
		}
	}
}
