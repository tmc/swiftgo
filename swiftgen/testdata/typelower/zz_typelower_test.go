// Copied into the generated fixture package by the swiftgen tests. These are
// the measurements behind the receiver property lowerings of
// docs/specs/type-lowering-long-tail-2026-09-02.md: for each admitted type
// the getter is read in both directions against a value the fixture fixes,
// so the differential's agreement with Swift is known to be agreement about
// the value and not about two sides reading the same wrong registers.

package swiftfixture

import "testing"

func TestTypeLowerProperties(t *testing.T) {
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
}
