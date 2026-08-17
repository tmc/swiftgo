package swiftmangle

import "testing"

// TestB4InOutAndThrowsSymbols pins the two markers B4 threaded against the
// symbols swiftc actually emitted for internal/fixture/fixture.swift.
//
// Every want below is a line of `nm -gU libswiftfixture.dylib`, not a symbol
// this package produced and then agreed with. The two markers sit in different
// places and the pair that carries both is what says so: z follows the
// parameter's own type and precedes the tuple separator, inside the parameter
// list, while K closes the whole function type and stands outside it.
func TestB4InOutAndThrowsSymbols(t *testing.T) {
	for _, tc := range []struct {
		name string
		f    Func
		want string
	}{
		{
			// A lone inout parameter with a wildcard label stays
			// bare: Siz, not Siz_t. The marker does not force the
			// one-element tuple form the way a variadic marker does.
			name: "inout, one parameter, void result",
			f:    Func{Module: "swiftfixture", Name: "incrementScalarInout", Params: []string{"inout Swift.Int"}, Labels: []string{""}},
			want: "$s12swiftfixture20incrementScalarInoutyySizF",
		},
		{
			// z sits inside the tuple, before the separator.
			name: "inout beside an ordinary parameter",
			f: Func{Module: "swiftfixture", Name: "swiftinoutxAddTo",
				Params: []string{"inout Swift.Int", "Swift.Int"}, Labels: []string{"", "amount"}},
			want: "$s12swiftfixture16swiftinoutxAddTo_6amountySiz_SitF",
		},
		{
			name: "inout of a nominal type",
			f: Func{Module: "swiftfixture", Name: "updatePointInout",
				Params: []string{"inout swiftfixture.ResilientPoint", "Swift.Int", "Swift.Int"},
				Labels: []string{"", "dx", "dy"},
				TypeKinds: map[string]Nominal{
					"swiftfixture.ResilientPoint": Struct,
				}},
			want: "$s12swiftfixture16updatePointInout_2dx2dyyAA09ResilientC0Vz_S2itF",
		},
		{
			name: "inout of a non-trivial nominal type",
			f: Func{Module: "swiftfixture", Name: "swiftinoutxReplaceTracker",
				Params: []string{"inout swiftfixture.NonTrivialValue", "Swift.Int"},
				Labels: []string{"", "val"},
				TypeKinds: map[string]Nominal{
					"swiftfixture.NonTrivialValue": Struct,
				}},
			want: "$s12swiftfixture25swiftinoutxReplaceTracker_3valyAA15NonTrivialValueVz_SitF",
		},
		{
			// K with no result at all. The y before it is Void in
			// result position, not an empty parameter list.
			name: "throws, void result",
			f:    Func{Module: "swiftfixture", Name: "swifterrorxVoid", Params: []string{"Swift.Int"}, Labels: []string{""}, Throws: true},
			want: "$s12swiftfixture15swifterrorxVoidyySiKF",
		},
		{
			name: "throws, value result",
			f: Func{Module: "swiftfixture", Name: "swifterrorxNative", Params: []string{"Swift.Int"},
				Labels: []string{""}, Result: "Swift.Int", Throws: true},
			want: "$s12swiftfixture17swifterrorxNativeyS2iKF",
		},
		{
			name: "throws, class payload",
			f: Func{Module: "swiftfixture", Name: "swifterrorxBoxed", Params: []string{"Swift.Int"},
				Labels: []string{""}, Result: "Swift.Int", Throws: true},
			want: "$s12swiftfixture16swifterrorxBoxedyS2iKF",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := MangleFunc(tc.f)
			if err != nil {
				t.Fatalf("MangleFunc: %v", err)
			}
			if got != tc.want {
				t.Errorf("MangleFunc =\n %s\nwant\n %s", got, tc.want)
			}
		})
	}
}

// TestB4InOutIsNotPartOfTheType requires the modifier to stay a parameter
// convention.
//
// EncodeType is the type-only entry point, and inout is not a type: a value of
// "inout Int" does not exist. Accepting the spelling there would put the
// marker in every position a type appears, including a tuple element and a
// result, where the compiler never writes it.
func TestB4InOutIsNotPartOfTheType(t *testing.T) {
	if _, err := EncodeType("inout Swift.Int"); err == nil {
		t.Error("EncodeType accepted an inout spelling")
	}
	// And a variadic cannot be one, so the composition is refused rather
	// than emitted in an order no fixture measured.
	_, err := MangleFunc(Func{Module: "m", Name: "f", Params: []string{"inout Swift.Int..."}, Labels: []string{""}})
	if err == nil {
		t.Error("MangleFunc accepted an inout variadic")
	}
}
