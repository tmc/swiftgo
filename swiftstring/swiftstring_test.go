package swiftstring

import (
	"testing"
)

func TestSmallString(t *testing.T) {
	tests := []string{
		"",
		"a",
		"hello",
		"123456789012345", // 15 bytes
	}

	for _, input := range tests {
		ss, err := FromUTF8(input)
		if err != nil {
			t.Fatalf("FromUTF8(%q): %v", input, err)
		}
		got, err := ss.GoString()
		if err != nil {
			t.Fatalf("GoString(%q): %v", input, err)
		}
		if got != input {
			t.Errorf("got %q, want %q", got, input)
		}
	}
}

func TestInvalidUTF8(t *testing.T) {
	invalid := string([]byte{0xff, 0xfe, 0xfd})
	_, err := FromUTF8(invalid)
	if err == nil {
		t.Error("expected error for invalid UTF-8 input, got nil")
	}
}

func TestLargeStringRejection(t *testing.T) {
	largeInput := "1234567890123456" // 16 bytes
	_, err := FromUTF8(largeInput)
	if err == nil {
		t.Error("expected error for large string construction without stdlib binding, got nil")
	}
}
