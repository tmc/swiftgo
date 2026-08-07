package swiftmangle

import (
	"testing"
)

func TestGoldenSymbols(t *testing.T) {
	tests := []struct {
		name string
		got  string
		err  error
		want string
	}{
		{name: "CryptoKit.SymmetricKeySize metadata accessor (struct)", want: "$s9CryptoKit16SymmetricKeySizeVMa"},
		{name: "CreateML.MLJob metadata accessor (class)", want: "$s8CreateML5MLJobCMa"},
		{name: "Algorithms.EitherSequence metadata accessor (enum)", want: "$s10Algorithms14EitherSequenceOMa"},
		{name: "CoreML.MLModel metadata symbol (class)", want: "$s6CoreML7MLModelCN"},
		{name: "Swift.Int metadata symbol", want: "$sSiN"},
		{name: "Swift.String metadata accessor", want: "$sSSMa"},
		{name: "Swift.Duration metadata accessor", want: "$ss8DurationVMa"},
		{name: "Swift.Hashable protocol descriptor", want: "$sSHMp"},
		{name: "Swift.Equatable protocol descriptor", want: "$sSQMp"},
	}
	tests[0].got, tests[0].err = MangleMetadataAccessor("CryptoKit", "SymmetricKeySize", Struct)
	tests[1].got, tests[1].err = MangleMetadataAccessor("CreateML", "MLJob", Class)
	tests[2].got, tests[2].err = MangleMetadataAccessor("Algorithms", "EitherSequence", Enum)
	tests[3].got, tests[3].err = MangleMetadataSymbol("CoreML", "MLModel", Class)
	tests[4].got, tests[4].err = MangleMetadataSymbol("Swift", "Int", Struct)
	tests[5].got, tests[5].err = MangleMetadataAccessor("Swift", "String", Struct)
	tests[6].got, tests[6].err = MangleMetadataAccessor("Swift", "Duration", Struct)
	tests[7].got, tests[7].err = MangleProtocolDescriptor("Swift", "Hashable")
	tests[8].got, tests[8].err = MangleProtocolDescriptor("Swift", "Equatable")

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.err != nil {
				t.Fatalf("unexpected error: %v", tt.err)
			}
			if tt.got != tt.want {
				t.Errorf("got %q, want %q", tt.got, tt.want)
			}
		})
	}
}

func TestNominalKindChangesSymbol(t *testing.T) {
	want := map[Nominal]string{
		Struct: "$s6CoreML7MLModelVMa",
		Class:  "$s6CoreML7MLModelCMa",
		Enum:   "$s6CoreML7MLModelOMa",
	}
	for kind, w := range want {
		got, err := MangleMetadataAccessor("CoreML", "MLModel", kind)
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		if got != w {
			t.Errorf("kind %s: got %q, want %q", kind, got, w)
		}
	}
}

func TestInvalidKind(t *testing.T) {
	if _, err := MangleMetadataAccessor("CoreML", "MLModel", Nominal("")); err == nil {
		t.Error("empty kind: got nil error")
	}
	if _, err := MangleMetadataSymbol("CoreML", "MLModel", Nominal("P")); err == nil {
		t.Error("kind \"P\": got nil error")
	}
}

func TestNonASCIIRefused(t *testing.T) {
	cases := []struct{ module, name string }{
		{"CoreML", "Modèle"},
		{"Café", "Model"},
	}
	for _, c := range cases {
		if s, err := MangleMetadataAccessor(c.module, c.name, Struct); err == nil {
			t.Errorf("%s.%s: got %q, want error", c.module, c.name, s)
		}
		if s, err := MangleProtocolDescriptor(c.module, c.name); err == nil {
			t.Errorf("%s.%s: got %q, want error", c.module, c.name, s)
		}
	}
}

// TestRoundTripDemangle checks that manglings are syntactically valid. It cannot
// check the nominal kind: the demangler drops it, so the struct, class and enum
// manglings of one name all demangle to the same string. See TestDlsymResolves.
func TestRoundTripDemangle(t *testing.T) {
	corpus := []string{
		"$s9CryptoKit16SymmetricKeySizeVMa",
		"$s8CreateML5MLJobCMa",
		"$s10Algorithms14EitherSequenceOMa",
		"$sSiN",
		"$sSSMa",
		"$sSHMp",
		"$sSQMp",
	}

	for _, symbol := range corpus {
		t.Run(symbol, func(t *testing.T) {
			demangled, err := Demangle(symbol)
			if err != nil {
				t.Fatalf("failed to demangle %q: %v", symbol, err)
			}
			if demangled == "" {
				t.Errorf("demangled string is empty for %q", symbol)
			}
			t.Logf("%q -> %q", symbol, demangled)
		})
	}
}

// TestDemangleDropsNominalKind records why the round trip has no teeth here.
func TestDemangleDropsNominalKind(t *testing.T) {
	a, err := Demangle("$s6CoreML7MLModelVMa")
	if err != nil {
		t.Skipf("demangler unavailable: %v", err)
	}
	b, err := Demangle("$s6CoreML7MLModelCMa")
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatalf("demangler now distinguishes nominal kind: %q vs %q", a, b)
	}
	t.Logf("both demangle to %q", a)
}
