//go:build darwin && arm64

package swiftstring_test

import (
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftstring"
)

// TestUTF8BoundaryRoundTrip exercises valid multibyte boundaries that the
// ASCII, café and emoji cases do not cover. Every input needs native storage.
func TestUTF8BoundaryRoundTrip(t *testing.T) {
	tests := []struct{ name, text string }{
		{"e0", strings.Repeat("\u0800", 6)},
		{"ed", strings.Repeat("\ud7ff", 6)},
		{"f0", strings.Repeat("\U00010000", 5)},
		{"f4", strings.Repeat("\U0010ffff", 5)},
		{"embedded-nul", "prefix-long-enough\x00\u0800\ud7ff\U00010000\U0010ffff\x00suffix"},
	}
	count := fixture(t, utf8CountSym)
	sum := fixture(t, checksumSym)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			value, err := swiftstring.FromUTF8(tt.text)
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := value.Release(); err != nil {
					t.Error(err)
				}
			}()
			if got := callWithString(t, count, value); got != uintptr(len(tt.text)) {
				t.Errorf("Swift UTF8 count = %d, want %d", got, len(tt.text))
			}
			if got := callWithString(t, sum, value); got != checksum(tt.text) {
				t.Errorf("Swift checksum = %d, want %d", got, checksum(tt.text))
			}
			copied, err := value.GoString()
			if err != nil {
				t.Fatal(err)
			}
			if err := value.Release(); err != nil {
				t.Fatal(err)
			}
			value = swiftstring.String{}
			if copied != tt.text {
				t.Errorf("copied text after release = %q, want %q", copied, tt.text)
			}
		})
	}
}
