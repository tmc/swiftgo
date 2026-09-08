// Copied into the generated fixture package by the swiftgen tests. This is
// the measurement behind the enum-typed receiver property lowering of
// docs/specs/enum-prop-2026-09-03.md: a frozen no-payload enum of the module
// and its optional are each read in both directions against the case the
// fixture fixes, so the differential's agreement with Swift is known to be
// agreement about the case and not about two sides reading the same wrong
// byte.

package swiftfixture

import "testing"

func TestEnumPropProperties(t *testing.T) {
	pos, err := lib.NewEpxEnum(3)
	if err != nil {
		t.Fatal(err)
	}
	defer pos.Close()
	neg, err := lib.NewEpxEnum(-3)
	if err != nil {
		t.Fatal(err)
	}
	defer neg.Close()
	t.Run("enum case index", func(t *testing.T) {
		// The word is the case's declaration index, not its raw
		// value: SimpleEnum's raw values are 10, 20 and 30, and the
		// getter answers 0, 1 and 2. A reader that took the raw value
		// would name no case, and one offset by one would name the
		// wrong one on every row.
		tests := []struct {
			name string
			read func() (SimpleEnum, error)
			want SimpleEnum
		}{
			{"kind.gamma on 3", pos.Kind, SimpleEnumGamma},
			{"kind.alpha on -3", neg.Kind, SimpleEnumAlpha},
			{"fixed.beta on 3", pos.Fixed, SimpleEnumBeta},
			{"fixed.beta on -3", neg.Fixed, SimpleEnumBeta},
		}
		for _, tt := range tests {
			got, err := tt.read()
			if err != nil {
				t.Fatalf("%s: %v", tt.name, err)
			}
			if got != tt.want {
				t.Errorf("%s: got %v (%d), want %v (%d)", tt.name, got, uint8(got), tt.want, uint8(tt.want))
			}
		}
		if SimpleEnumGamma != 2 {
			t.Errorf("SimpleEnumGamma = %d, want the declaration index 2 (its raw value is 30)", uint8(SimpleEnumGamma))
		}
	})
	t.Run("enum? spare bit", func(t *testing.T) {
		// One word: the low byte is the case index for .some and 3,
		// the first index SimpleEnum does not use, for .none. Nothing
		// travels in x1.
		tests := []struct {
			name string
			read func() (OptionalSimpleEnum, error)
			want OptionalSimpleEnum
		}{
			{"maybe.some(gamma) on 3", pos.Maybe, OptionalSimpleEnum{Value: SimpleEnumGamma, Some: true}},
			{"maybe.none on -3", neg.Maybe, OptionalSimpleEnum{}},
			{"never.none on 3", pos.Never, OptionalSimpleEnum{}},
			{"never.none on -3", neg.Never, OptionalSimpleEnum{}},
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
