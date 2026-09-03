// Copied into the generated fixture package by the swiftgen tests. These are
// the measurements behind the receiver property lowerings of
// docs/specs/type-lowering-long-tail-2026-09-03.md: for each admitted type
// the getter is read in both directions against a value the fixture fixes,
// so the differential's agreement with Swift is known to be agreement about
// the value and not about two sides reading the same wrong registers.

package swiftfixture

import "testing"

func TestTypeLowerProperties(t *testing.T) {
	t.Run("Bool? spare bit", func(t *testing.T) {
		// One word: the low byte is the Bool (0 or 1) for .some and 2,
		// the first value a Bool cannot take, for .none. falsy is the
		// row that separates .some(false) (byte 0) from .none (byte 2).
		pos, err := lib.NewTlxOptBool(3)
		if err != nil {
			t.Fatal(err)
		}
		defer pos.Close()
		neg, err := lib.NewTlxOptBool(-3)
		if err != nil {
			t.Fatal(err)
		}
		defer neg.Close()
		tests := []struct {
			name string
			read func() (OptionalBool, error)
			want OptionalBool
		}{
			{"always.some(true) on 3", pos.Always, OptionalBool{Value: true, Some: true}},
			{"always.some(false) on -3", neg.Always, OptionalBool{Value: false, Some: true}},
			{"never.none on 3", pos.Never, OptionalBool{}},
			{"never.none on -3", neg.Never, OptionalBool{}},
			{"falsy.some(false) on 3", pos.Falsy, OptionalBool{Value: false, Some: true}},
			{"falsy.some(false) on -3", neg.Falsy, OptionalBool{Value: false, Some: true}},
			{"signed.some(true) on 3", pos.Signed, OptionalBool{Value: true, Some: true}},
			{"signed.none on -3", neg.Signed, OptionalBool{}},
		}
		for _, tt := range tests {
			got, err := tt.read()
			if err != nil {
				t.Fatalf("%s: %v", tt.name, err)
			}
			if got != tt.want {
				t.Errorf("%s: got %+v, want %+v", tt.name, got, tt.want)
			}
		}
	})
	t.Run("Double? bits in x0, tag in x1", func(t *testing.T) {
		// Two integer words: the Double's bits in x0 and a tag in x1
		// that is 1 for .none; d0 carries nothing. zero is the row
		// that separates .some(0.0) (x0 = 0, x1 = 0) from .none
		// (x0 = 0, x1 = 1). CGFloat? and TimeInterval? are the same
		// optional under other names.
		pos, err := lib.NewTlxOptFloat(3)
		if err != nil {
			t.Fatal(err)
		}
		defer pos.Close()
		neg, err := lib.NewTlxOptFloat(-3)
		if err != nil {
			t.Fatal(err)
		}
		defer neg.Close()
		tests := []struct {
			name string
			read func() (OptionalFloat64, error)
			want OptionalFloat64
		}{
			{"always.some on 3", pos.Always, OptionalFloat64{Value: 4.5, Some: true}},
			{"always.some on -3", neg.Always, OptionalFloat64{Value: -4.5, Some: true}},
			{"never.none on 3", pos.Never, OptionalFloat64{}},
			{"never.none on -3", neg.Never, OptionalFloat64{}},
			{"zero.some(0) on 3", pos.Zero, OptionalFloat64{Value: 0, Some: true}},
			{"signed.some on 3", pos.Signed, OptionalFloat64{Value: 4.5, Some: true}},
			{"signed.none on -3", neg.Signed, OptionalFloat64{}},
			{"interval.some on 3", pos.Interval, OptionalFloat64{Value: 3, Some: true}},
			{"interval.none on -3", neg.Interval, OptionalFloat64{}},
			{"cg.some on 3", pos.Cg, OptionalFloat64{Value: 3, Some: true}},
			{"cg.none on -3", neg.Cg, OptionalFloat64{}},
		}
		for _, tt := range tests {
			got, err := tt.read()
			if err != nil {
				t.Fatalf("%s: %v", tt.name, err)
			}
			if got != tt.want {
				t.Errorf("%s: got %+v, want %+v", tt.name, got, tt.want)
			}
		}
	})
	t.Run("Float? packed word", func(t *testing.T) {
		// One integer word: the Float's bits in the low four bytes and
		// the tag in byte 4, so .none is 0x1_0000_0000. halfZero
		// separates .some(0.0) (x0 = 0) from .none (x0 = 1<<32).
		pos, err := lib.NewTlxOptFloat(3)
		if err != nil {
			t.Fatal(err)
		}
		defer pos.Close()
		neg, err := lib.NewTlxOptFloat(-3)
		if err != nil {
			t.Fatal(err)
		}
		defer neg.Close()
		tests := []struct {
			name string
			read func() (OptionalFloat32, error)
			want OptionalFloat32
		}{
			{"halfAlways.some on 3", pos.HalfAlways, OptionalFloat32{Value: 1.5, Some: true}},
			{"halfAlways.some on -3", neg.HalfAlways, OptionalFloat32{Value: -1.5, Some: true}},
			{"halfNever.none on 3", pos.HalfNever, OptionalFloat32{}},
			{"halfZero.some(0) on 3", pos.HalfZero, OptionalFloat32{Value: 0, Some: true}},
			{"halfSigned.some on 3", pos.HalfSigned, OptionalFloat32{Value: 1.5, Some: true}},
			{"halfSigned.none on -3", neg.HalfSigned, OptionalFloat32{}},
		}
		for _, tt := range tests {
			got, err := tt.read()
			if err != nil {
				t.Fatalf("%s: %v", tt.name, err)
			}
			if got != tt.want {
				t.Errorf("%s: got %+v, want %+v", tt.name, got, tt.want)
			}
		}
	})
	t.Run("Double? and Float? parameters round-trip", func(t *testing.T) {
		// The argument builder is exercised through the static-member
		// path (top-level Double?/Float? functions are refused by the
		// swiftinterface float guard). Each echo hands the optional back
		// through the measured result layout, and each tag reads the
		// argument's tag on the Swift side, so a word built with the
		// tag in the wrong place answers wrong in both directions.
		dtests := []struct {
			name string
			in   OptionalFloat64
			tag  int
		}{
			{"some(1.5)", OptionalFloat64{Value: 1.5, Some: true}, 1},
			{"some(-2.25)", OptionalFloat64{Value: -2.25, Some: true}, 1},
			{"some(0)", OptionalFloat64{Value: 0, Some: true}, 1},
			{"none", OptionalFloat64{}, -1},
		}
		for _, tt := range dtests {
			got, err := lib.TlxOptFloatStaticEchoDouble(tt.in)
			if err != nil {
				t.Fatalf("echoDouble %s: %v", tt.name, err)
			}
			if got != tt.in {
				t.Errorf("echoDouble %s: got %+v, want %+v", tt.name, got, tt.in)
			}
			tag, err := lib.TlxOptFloatStaticTagDouble(tt.in)
			if err != nil {
				t.Fatalf("tagDouble %s: %v", tt.name, err)
			}
			if tag != tt.tag {
				t.Errorf("tagDouble %s: got %d, want %d", tt.name, tag, tt.tag)
			}
		}
		ftests := []struct {
			name string
			in   OptionalFloat32
			tag  int
		}{
			{"some(1.5)", OptionalFloat32{Value: 1.5, Some: true}, 1},
			{"some(-2.25)", OptionalFloat32{Value: -2.25, Some: true}, 1},
			{"some(0)", OptionalFloat32{Value: 0, Some: true}, 1},
			{"none", OptionalFloat32{}, -1},
		}
		for _, tt := range ftests {
			got, err := lib.TlxOptFloatStaticEchoFloat(tt.in)
			if err != nil {
				t.Fatalf("echoFloat %s: %v", tt.name, err)
			}
			if got != tt.in {
				t.Errorf("echoFloat %s: got %+v, want %+v", tt.name, got, tt.in)
			}
			tag, err := lib.TlxOptFloatStaticTagFloat(tt.in)
			if err != nil {
				t.Fatalf("tagFloat %s: %v", tt.name, err)
			}
			if tag != tt.tag {
				t.Errorf("tagFloat %s: got %d, want %d", tt.name, tag, tt.tag)
			}
		}
	})
	t.Run("Int? tag word", func(t *testing.T) {
		pos, err := lib.NewTlxOptInt(3)
		if err != nil {
			t.Fatal(err)
		}
		defer pos.Close()
		neg, err := lib.NewTlxOptInt(-3)
		if err != nil {
			t.Fatal(err)
		}
		defer neg.Close()
		tests := []struct {
			name string
			read func() (OptionalInt, error)
			want OptionalInt
		}{
			{"always.some on 3", pos.Always, OptionalInt{Value: 21, Some: true}},
			{"always.some on -3", neg.Always, OptionalInt{Value: -21, Some: true}},
			{"never.none on 3", pos.Never, OptionalInt{}},
			{"signed.some on 3", pos.Signed, OptionalInt{Value: 21, Some: true}},
			{"signed.none on -3", neg.Signed, OptionalInt{}},
		}
		for _, tt := range tests {
			got, err := tt.read()
			if err != nil {
				t.Fatalf("%s: %v", tt.name, err)
			}
			if got != tt.want {
				t.Errorf("%s: got %+v, want %+v", tt.name, got, tt.want)
			}
		}
	})
	t.Run("String? object word", func(t *testing.T) {
		pos, err := lib.NewTlxOptString(3)
		if err != nil {
			t.Fatal(err)
		}
		defer pos.Close()
		neg, err := lib.NewTlxOptString(-3)
		if err != nil {
			t.Fatal(err)
		}
		defer neg.Close()
		tests := []struct {
			name string
			read func() (OptionalString, error)
			want OptionalString
		}{
			{"always.some on 3", pos.Always, OptionalString{Value: "n3", Some: true}},
			{"always.some on -3", neg.Always, OptionalString{Value: "n-3", Some: true}},
			{"never.none on 3", pos.Never, OptionalString{}},
			{"signed.some on 3", pos.Signed, OptionalString{Value: "p3", Some: true}},
			{"signed.none on -3", neg.Signed, OptionalString{}},
			{"empty.some is not none", pos.Empty, OptionalString{Value: "", Some: true}},
			{"long.some heap string", pos.Long, OptionalString{Value: "xxxxxxxxxxxxxxxxxxxx3", Some: true}},
		}
		for _, tt := range tests {
			got, err := tt.read()
			if err != nil {
				t.Fatalf("%s: %v", tt.name, err)
			}
			if got != tt.want {
				t.Errorf("%s: got %+v, want %+v", tt.name, got, tt.want)
			}
		}
	})
	t.Run("Float s0 both directions", func(t *testing.T) {
		v, err := lib.NewTlxFloat(3)
		if err != nil {
			t.Fatal(err)
		}
		defer v.Close()
		got, err := v.Ratio()
		if err != nil || got != 0.75 {
			t.Fatalf("ratio after init(3) = %v, %v; want 0.75", got, err)
		}
		for _, x := range []float32{2.5, -1.25} {
			if err := v.SetRatio(x); err != nil {
				t.Fatal(err)
			}
			got, err := v.Ratio()
			if err != nil || got != x {
				t.Fatalf("ratio after SetRatio(%v) = %v, %v; want %v", x, got, err, x)
			}
			// The Swift side reads the stored Float back: a setter
			// that put the bits in x0 or a Double in d0 leaves it
			// with something else.
			w, err := v.RatioTimes4()
			if err != nil || w != int(x*4) {
				t.Fatalf("ratioTimes4 after SetRatio(%v) = %d, %v; want %d", x, w, err, int(x*4))
			}
		}
	})
}
