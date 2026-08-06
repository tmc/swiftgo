package swiftmangle

import (
	"testing"
)

func TestGoldenSymbols(t *testing.T) {
	tests := []struct {
		name     string
		got      string
		expected string
	}{
		{
			name:     "CryptoKit.SymmetricKeySize metadata accessor",
			got:      MangleMetadataAccessor("CryptoKit", "SymmetricKeySize"),
			expected: "$s9CryptoKit16SymmetricKeySizeVMa",
		},
		{
			name:     "Swift.Int metadata symbol",
			got:      MangleMetadataSymbol("Swift", "Int"),
			expected: "$sSiN",
		},
		{
			name:     "Swift.String metadata accessor",
			got:      MangleMetadataAccessor("Swift", "String"),
			expected: "$sSSMa",
		},
		{
			name:     "Swift.Hashable protocol descriptor",
			got:      MangleProtocolDescriptor("Swift", "Hashable"),
			expected: "$sSHMp",
		},
		{
			name:     "Swift.Equatable protocol descriptor",
			got:      MangleProtocolDescriptor("Swift", "Equatable"),
			expected: "$sSQMp",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.expected {
				t.Errorf("got %q, want %q", tt.got, tt.expected)
			}
		})
	}
}

func TestRoundTripDemangle(t *testing.T) {
	corpus := []string{
		"$s9CryptoKit16SymmetricKeySizeVMa",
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

func TestMangleFunction(t *testing.T) {
	// Simple test for the MangleFunction stub.
	got := MangleFunction("MyModule", "MyStruct", "myFunc", nil)
	expected := "$s8MyModule8MyStructV6myFuncyyF"
	if got != expected {
		t.Errorf("got %q, want %q", got, expected)
	}
}
