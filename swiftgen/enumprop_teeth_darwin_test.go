//go:build darwin && arm64 && swiftgenmutation

package swiftgen

import "testing"

// TestEnumPropMutationTeeth is the gate over the enum-typed receiver property
// lowering of docs/specs/enum-prop-2026-09-03.md. Each case is a way the
// lowering could read the wrong byte, or name the cases in the wrong order,
// while every symbol still resolves and the package still compiles, and each
// is caught by TestEnumPropProperties, the fixture gate that reads the enum
// and its optional in both directions against the case the fixture fixes.
//
// The runner is [runTypeLowerTeeth]: null control first, then one fresh
// generation per case, rewritten inside the one function the case names,
// re-read from disk, and its child go test required to reach the gate and
// fail it.
func TestEnumPropMutationTeeth(t *testing.T) {
	runTypeLowerTeeth(t, []typeLowerMutation{
		{
			// EP-1. THE CASES ARE NUMBERED IN A PERMUTED ORDER.
			//
			// The word is the case's declaration index, so a Go
			// type whose constants run in any other order names
			// the wrong case for the same word. Swapping alpha and
			// gamma makes kind read alpha on 3 where Swift answers
			// gamma; the falsifier of the declaration-order claim is
			// this arm staying GREEN.
			name:   "the enum cases are numbered in a permuted order",
			gate:   "TestEnumPropProperties",
			header: "const (\n\tSimpleEnumAlpha SimpleEnum = iota",
			old:    "SimpleEnumAlpha SimpleEnum = iota\n\tSimpleEnumBeta\n\tSimpleEnumGamma",
			new:    "SimpleEnumGamma SimpleEnum = iota\n\tSimpleEnumBeta\n\tSimpleEnumAlpha",
		},
		{
			// EP-2. THE ENUM WORD IS TAKEN FROM THE SECOND RESULT
			// REGISTER.
			//
			// A no-payload enum answers in x0 alone; x1 holds
			// whatever the callee last left there. Reading it
			// names a case the getter never answered, or none.
			name:   "the enum word is taken from the second result register",
			gate:   "TestEnumPropProperties",
			header: "func (v *EpxEnum) Kind() (SimpleEnum, error) {",
			old:    "return SimpleEnum(result.R1 & 0xff), nil",
			new:    "return SimpleEnum(result.R2 & 0xff), nil",
		},
		{
			// EP-3. THE ENUM? NONE IS READ FROM A TAG WORD.
			//
			// A SimpleEnum? is one word: .none is the byte 3 in x0
			// and x1 carries nothing. A reader treating it as a
			// tag-word optional takes .none from x1 and answers
			// .some(3) for never where Swift answers nil.
			name:   "the enum? none is read from a tag word",
			gate:   "TestEnumPropProperties",
			header: "func (v *EpxEnum) Never() (OptionalSimpleEnum, error) {",
			old:    "OptionalSimpleEnumFromSpare(result.R1), nil",
			new:    "OptionalSimpleEnum{Value: SimpleEnum(result.R1 & 0xff), Some: result.R2&0xff != 1}, nil",
		},
	})
}
