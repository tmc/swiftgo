package swiftmangle

import "testing"

func TestLightweightCodeRequirementsNestedValueSet(t *testing.T) {
	// Expected symbols are copied from:
	// /Applications/Xcode.app/Contents/Developer/Platforms/MacOSX.platform/Developer/SDKs/MacOSX.sdk/System/Library/Frameworks/LightweightCodeRequirements.framework/Versions/A/LightweightCodeRequirements.tbd
	const (
		module  = "LightweightCodeRequirements"
		nominal = "ProcessCodeSigningFlags.ValueSet"
	)
	kinds := map[string]Nominal{
		module + ".ProcessCodeSigningFlags": Struct,
	}
	tests := []struct {
		name string
		call func() (string, error)
		want string
	}{
		{
			name: "metadata accessor",
			call: func() (string, error) {
				return MangleMetadataAccessor(module, nominal, Struct, kinds)
			},
			want: "$s27LightweightCodeRequirements07ProcessB12SigningFlagsV8ValueSetVMa",
		},
		{
			name: "initializer",
			call: func() (string, error) {
				return MangleInitializer(Init{
					Module: module, Nominal: nominal, NominalKind: Struct,
					Labels: []string{"rawValue"}, Params: []string{"Swift.Int64"},
					TypeKinds: kinds,
				})
			},
			want: "$s27LightweightCodeRequirements07ProcessB12SigningFlagsV8ValueSetV03rawG0AEs5Int64V_tcfC",
		},
		{
			name: "rawValue getter",
			call: func() (string, error) {
				return MangleAccessor(Property{
					Module: module, Nominal: nominal, NominalKind: Struct,
					Name: "rawValue", Type: "Swift.Int64", TypeKinds: kinds,
				}, Get)
			},
			want: "$s27LightweightCodeRequirements07ProcessB12SigningFlagsV8ValueSetV03rawG0s5Int64Vvg",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.call()
			if err != nil {
				t.Fatalf("mangle: %v", err)
			}
			if got != tt.want {
				t.Errorf("symbol = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestNestedStandardLibraryNominal(t *testing.T) {
	got, err := encodeNominal("Swift", "String.Index", Struct, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Swift.String is the standard substitution SS; the compiler writes its
	// nested Index struct as SS5IndexV.
	if want := "SS5IndexV"; got != want {
		t.Errorf("nested nominal = %q, want %q", got, want)
	}
}
