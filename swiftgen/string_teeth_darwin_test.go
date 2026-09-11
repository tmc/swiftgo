//go:build darwin && swiftgenmutation

package swiftgen

import "testing"

// TestB3bStringMutationTeeth is roadmap B3b's mutation gate. String is the
// first shape whose correctness is not entirely a question of which register a
// value travels in: it is reference counted, so a binding can compute the
// right answer and still be wrong. The first two mutations are exactly that
// case — the text they produce is correct and only the footprint says
// otherwise — and they are the reason the generated package carries an
// ownership balance test at all.
//
// The rest move the value itself: the storage form, the scalar boundaries, and
// the two registers the value occupies.
func TestB3bStringMutationTeeth(t *testing.T) {
	runMutationTeeth(t, []mutation{
		{
			// The parameter is +0 guaranteed: Swift borrows the
			// storage and releases nothing, so the frame that
			// built it owes the release. Dropping it returns the
			// right text and leaks one heap String per call.
			name: "release of the parameter's storage dropped",
			old: `	defer func() { _ = swiftString0.Release() }()
	args := make([]swiftcall.Arg, 0, 1)
	args = append(args, swiftcall.Arg{Lo: uintptr(swiftString0.CountAndFlags), Hi: swiftString0.Object, Kind: swiftcall.KindInt})
	result, err := planB3bxWrap.Execute`,
			new: `	args := make([]swiftcall.Arg, 0, 1)
	args = append(args, swiftcall.Arg{Lo: uintptr(swiftString0.CountAndFlags), Hi: swiftString0.Object, Kind: swiftcall.KindInt})
	result, err := planB3bxWrap.Execute`,
		},
		{
			// The result is +1: the callee retains the object word
			// before returning it, so the caller owes one release.
			// Dropping it is the same silence in the other
			// direction.
			name: "release of the +1 result dropped",
			old: `	if err := ret.Release(); err != nil {
		return "", fmt.Errorf("swiftfixture: B3bxWrap: release result: %w", err)
	}
`,
			new: "",
		},
		{
			// A String of at most fifteen bytes carries its text
			// inline and its object word is text, not a pointer.
			// Clearing the small tag sends it down the heap path,
			// where those bytes are dereferenced.
			name: "small-form String read as a heap-buffer String",
			old: `	ret := swiftstring.String{CountAndFlags: uint64(result.R1), Object: result.R2}
	text, err := ret.GoString()
	if err != nil {
		return "", fmt.Errorf("swiftfixture: B3bxEcho: result: %w", err)`,
			new: `	ret := swiftstring.String{CountAndFlags: uint64(result.R1), Object: result.R2 &^ (0xa0 << 56)}
	text, err := ret.GoString()
	if err != nil {
		return "", fmt.Errorf("swiftfixture: B3bxEcho: result: %w", err)`,
		},
		{
			// Removing the second-to-last byte cuts the trailing
			// combining acute and the astral scalar of rows 3 and 4
			// in half, leaving a continuation byte with no lead.
			// A round trip of ASCII would not notice.
			name: "round trip truncated inside a multi-byte scalar",
			old: `	return text, nil
}

// B3bxWrap calls`,
			new: `	if len(text) > 1 {
		text = text[:len(text)-2] + text[len(text)-1:]
	}
	return text, nil
}

// B3bxWrap calls`,
		},
		{
			// A String is two consecutive integer registers, so the
			// Int after it starts at x3. Moving it to x2 lands it
			// on the object word.
			name: "the String's second word not counted against the register file",
			old: `	Symbol: "$s12swiftfixture13b3bxMixStringyS2i_SSSitF",
	Args: []swiftcall.ArgSpec{
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1, Count: 2},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 3, Stack: -1},`,
			new: `	Symbol: "$s12swiftfixture13b3bxMixStringyS2i_SSSitF",
	Args: []swiftcall.ArgSpec{
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1, Count: 2},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 2, Stack: -1},`,
		},
		{
			// The count-and-flags word comes first and the object
			// word second. Swapping them hands Swift a String whose
			// discriminator is a count.
			name: "the two String words swapped on the way in",
			old: `	args = append(args, swiftcall.Arg{Lo: uintptr(swiftString0.CountAndFlags), Hi: swiftString0.Object, Kind: swiftcall.KindInt})
	result, err := planB3bxScalarCount.Execute`,
			new: `	args = append(args, swiftcall.Arg{Lo: swiftString0.Object, Hi: uintptr(swiftString0.CountAndFlags), Kind: swiftcall.KindInt})
	result, err := planB3bxScalarCount.Execute`,
		},
	})
}
