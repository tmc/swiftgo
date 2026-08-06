package swiftstring

import (
	"testing"
	"unsafe"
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

func TestSmallStringDiscriminator(t *testing.T) {
	// Swift tags an all-ASCII small string 0xE0 and any other 0xA0, both
	// carrying the count in the low nibble. Tagging a non-ASCII payload
	// ASCII misinforms Swift's fast paths; reading only the 0xE0 form sends
	// a non-ASCII small string down the large path, where the inline text
	// is dereferenced as a pointer.
	tests := []struct {
		name string
		s    string
		tag  byte
	}{
		{"ascii", "hello", 0xE5},
		{"nonASCII", "café", 0xA5}, // five bytes, four runes
		{"empty", "", 0xE0},
		{"fullASCII", "123456789012345", 0xEF},
		{"nonASCIIFull", "123456789012é", 0xAE},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v, err := FromUTF8(tt.s)
			if err != nil {
				t.Fatalf("FromUTF8(%q): %v", tt.s, err)
			}
			buf := *(*[16]byte)(unsafe.Pointer(&v))
			if buf[15] != tt.tag {
				t.Errorf("discriminator = %#x, want %#x", buf[15], tt.tag)
			}
			got, err := v.GoString()
			if err != nil {
				t.Fatalf("GoString: %v", err)
			}
			if got != tt.s {
				t.Errorf("GoString = %q, want %q", got, tt.s)
			}
		})
	}
}

func TestDecodeSwiftShapedSmallString(t *testing.T) {
	// A value laid out the way Swift lays one out, rather than one this
	// package produced, so the decoder is tested against the ABI and not
	// against its own encoder.
	var buf [16]byte
	copy(buf[:], "café")
	buf[15] = 0xA0 | 5

	s := *(*String)(unsafe.Pointer(&buf[0]))
	got, err := s.GoString()
	if err != nil {
		t.Fatalf("GoString: %v", err)
	}
	if got != "café" {
		t.Errorf("GoString = %q, want %q", got, "café")
	}
}

func TestGoStringRefusesLarge(t *testing.T) {
	// A large string's object word is a tagged pointer to storage, not the
	// address of the text. Reading it as one returned a plausible wrong
	// answer instead of an error, which is the failure this package exists
	// to avoid. Point it at real memory so that a decoder which does
	// dereference it comes back with something rather than faulting.
	text := []byte("the quick brown fox jumps over the lazy dog")
	s := String{
		CountAndFlags: uint64(len(text)),
		Object:        uintptr(unsafe.Pointer(&text[0])),
	}
	if got, err := s.GoString(); err == nil {
		t.Errorf("GoString = %q, want an error refusing the large form", got)
	}
}

func TestFromUTF8RefusesLarge(t *testing.T) {
	// Construction past the inline capacity is equally unmeasured.
	if _, err := FromUTF8("this string is longer than fifteen bytes"); err == nil {
		t.Error("FromUTF8 accepted a large string, want an error")
	}
}
