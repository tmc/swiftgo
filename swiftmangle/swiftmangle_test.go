package swiftmangle

import (
	"strings"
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
	tests[0].got, tests[0].err = MangleMetadataAccessor("CryptoKit", "SymmetricKeySize", Struct, nil)
	tests[1].got, tests[1].err = MangleMetadataAccessor("CreateML", "MLJob", Class, nil)
	tests[2].got, tests[2].err = MangleMetadataAccessor("Algorithms", "EitherSequence", Enum, nil)
	tests[3].got, tests[3].err = MangleMetadataSymbol("CoreML", "MLModel", Class, nil)
	tests[4].got, tests[4].err = MangleMetadataSymbol("Swift", "Int", Struct, nil)
	tests[5].got, tests[5].err = MangleMetadataAccessor("Swift", "String", Struct, nil)
	tests[6].got, tests[6].err = MangleMetadataAccessor("Swift", "Duration", Struct, nil)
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
		got, err := MangleMetadataAccessor("CoreML", "MLModel", kind, nil)
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		if got != w {
			t.Errorf("kind %s: got %q, want %q", kind, got, w)
		}
	}
}

func TestMangleInitializer(t *testing.T) {
	for _, tt := range []struct {
		module   string
		nominal  string
		kind     Nominal
		labels   []string
		params   []string
		throws   bool
		failable bool
		want     string
	}{
		{"swiftfixture", "AccS1", Struct, []string{"a"}, []string{"Swift.Int"}, false, false, "$s12swiftfixture5AccS1V1aACSi_tcfC"},
		{"swiftfixture", "AccS5", Struct, []string{"a", "b", "c", "d", "e"},
			[]string{"Swift.Int", "Swift.Int", "Swift.Int", "Swift.Int", "Swift.Int"},
			false, false, "$s12swiftfixture5AccS5V1a1b1c1d1eACSi_S4itcfC"},
		{"m", "S", Struct, []string{"base"}, []string{"Swift.Int"}, true, false, "$s1m1SV4baseACSi_tKcfC"},
		{"m", "C", Class, []string{"base"}, []string{"Swift.Int"}, true, false, "$s1m1CC4baseACSi_tKcfC"},
		{"Foundation", "URL", Struct, []string{"string"}, []string{"__shared Swift.String"}, false, true, "$s10Foundation3URLV6stringACSgSSh_tcfC"},
		{"Foundation", "URL", Struct, []string{"fileURLWithPath"}, []string{"__shared Swift.String"}, false, false, "$s10Foundation3URLV15fileURLWithPathACSSh_tcfC"},
	} {
		got, err := MangleInitializer(Init{Module: tt.module, Nominal: tt.nominal, NominalKind: tt.kind, Labels: tt.labels, Params: tt.params, Throws: tt.throws, Failable: tt.failable})
		if err != nil {
			t.Fatal(err)
		}
		if got != tt.want {
			t.Errorf("MangleInitializer(%s) = %q, want %q", tt.nominal, got, tt.want)
		}
	}
}

func TestInvalidKind(t *testing.T) {
	if _, err := MangleMetadataAccessor("CoreML", "MLModel", Nominal(""), nil); err == nil {
		t.Error("empty kind: got nil error")
	}
	if _, err := MangleMetadataSymbol("CoreML", "MLModel", Nominal("P"), nil); err == nil {
		t.Error("kind \"P\": got nil error")
	}
}

// TestNonASCIIPunycoded checks that a non-ASCII name is punycoded, in either
// position. The expected symbols were checked with swift-demangle.
func TestNonASCIIPunycoded(t *testing.T) {
	cases := []struct{ module, name, accessor, proto string }{
		{"CoreML", "Modèle", "$s6CoreML009Modle_GraVMa", "$s6CoreML009Modle_GraMp"},
		{"Café", "Model", "$s007Caf_dma5ModelVMa", "$s007Caf_dma5ModelMp"},
	}
	for _, c := range cases {
		s, err := MangleMetadataAccessor(c.module, c.name, Struct, nil)
		if err != nil || s != c.accessor {
			t.Errorf("MangleMetadataAccessor(%q, %q, Struct) = %q, %v; want %q", c.module, c.name, s, err, c.accessor)
		}
		s, err = MangleProtocolDescriptor(c.module, c.name)
		if err != nil || s != c.proto {
			t.Errorf("MangleProtocolDescriptor(%q, %q) = %q, %v; want %q", c.module, c.name, s, err, c.proto)
		}
	}
}

// TestInvalidUTF8Refused checks that a name that is not valid UTF-8 is refused
// rather than mangled byte for byte.
func TestInvalidUTF8Refused(t *testing.T) {
	if s, err := MangleMetadataAccessor("M", "T\xffX", Struct, nil); err == nil {
		t.Errorf("got %q, want error", s)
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

// TestMangleVariadicIsNotArray pins the difference the B3e slice turns on. A
// Swift variadic parameter and an Array parameter of the same element have the
// same calling convention — the callee takes one Array — and different symbols.
// A binding that mangled one as the other would resolve to nothing, or, worse,
// to another declaration.
func TestMangleVariadicIsNotArray(t *testing.T) {
	variadic, err := MangleFunc(Func{Module: "mp", Name: "f",
		Params: []string{"Swift.Int..."}, Result: "Swift.Int"})
	if err != nil {
		t.Fatalf("variadic: %v", err)
	}
	array, err := MangleFunc(Func{Module: "mp", Name: "f",
		Params: []string{"[Swift.Int]"}, Result: "Swift.Int"})
	if err != nil {
		t.Fatalf("array: %v", err)
	}
	if variadic == array {
		t.Fatalf("Int... and [Int] mangle alike as %q", variadic)
	}
	if want := "$s2mp1fyS2id_tF"; variadic != want {
		t.Errorf("variadic = %q, want %q", variadic, want)
	}
	if want := "$s2mp1fySiSaySiGF"; array != want {
		t.Errorf("array = %q, want %q", array, want)
	}
}

// TestMangleVariadicElementIsChecked requires an element the type encoder
// cannot write to be an error rather than a symbol. UInt8 is such an element
// today, which is why the CoreMIDI variadic stays refused; see the B3e brief.
func TestMangleVariadicElementIsChecked(t *testing.T) {
	if got, err := MangleFunc(Func{Module: "mp", Name: "f",
		Params: []string{"Swift.UInt8..."}, Result: "Swift.Int"}); err == nil {
		t.Fatalf("MangleFunc = %q, want an error naming the element", got)
	} else if !strings.Contains(err.Error(), "Swift.UInt8") {
		t.Errorf("error %q does not name the element", err)
	}
}
