package swiftstring_test

import (
	"bytes"
	"errors"
	"io"
	"testing"
	"unicode/utf8"
	"unsafe"

	"github.com/tmc/swiftgo/swiftstring"
)

type fuzzWriter struct {
	buf       bytes.Buffer
	limit     int
	fail      bool
	negative  bool
	sentinel  error
	writeSeen int
}

func (w *fuzzWriter) Write(p []byte) (int, error) {
	w.writeSeen++
	if w.negative {
		if w.fail {
			return -1, w.sentinel
		}
		return -1, nil
	}
	n := len(p)
	if w.limit >= 0 && w.limit < n {
		n = w.limit
	}
	w.buf.Write(p[:n])
	if w.fail {
		return n, w.sentinel
	}
	return n, nil
}

func FuzzInlineAndWriteTo(f *testing.F) {
	seeds := []struct {
		raw      []byte
		limit    int
		fail     bool
		negative bool
	}{
		{[]byte(""), 0, false, false},
		{[]byte("a"), 0, false, false},
		{[]byte("hello"), 2, false, false},
		{[]byte("hello"), 2, true, false},
		{[]byte("hello"), 0, false, true},
		{[]byte("hello"), 0, true, true},
		{[]byte("café"), 3, false, false},
		{[]byte("123456789012345"), 15, false, false},
		{[]byte("123456789012345"), 7, false, false},
		{[]byte("123456789012é"), 14, false, false},
		{[]byte("a\x00b\x00c"), 5, false, false},
		{[]byte("\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00"), 15, false, false},
		{[]byte("😀🎉🚀"), 12, false, false},
		{[]byte{0xff, 0xfe, 0xfd}, 0, false, false},
		{[]byte{'a', 0x80, 'b'}, 0, false, false},
		{[]byte{0xed, 0xa0, 0x80}, 0, false, false}, // UTF-8 surrogate
	}
	for _, s := range seeds {
		f.Add(s.raw, s.limit, s.fail, s.negative)
	}

	sentinel := errors.New("fuzz write error")

	f.Fuzz(func(t *testing.T, raw []byte, limit int, fail, negative bool) {
		// Constrain to inline range so this portable fuzz target runs on all GOOS.
		if len(raw) > 15 {
			raw = raw[:15]
		}
		input := string(raw)
		valid := utf8.ValidString(input)

		ss, err := swiftstring.FromUTF8(input)
		if !valid {
			if err == nil {
				t.Fatalf("FromUTF8 accepted invalid UTF-8 %x", raw)
			}
			if ss != (swiftstring.String{}) {
				t.Fatalf("FromUTF8 returned non-zero String on error: %+v", ss)
			}
			return
		}
		if err != nil {
			t.Fatalf("FromUTF8(%q) failed: %v", input, err)
		}

		// Verify inline discriminator byte.
		b := *(*[16]byte)(unsafe.Pointer(&ss))
		wantTag := byte(0xE0 | len(input))
		for i := 0; i < len(input); i++ {
			if input[i] >= utf8.RuneSelf {
				wantTag = byte(0xA0 | len(input))
				break
			}
		}
		if b[15] != wantTag {
			t.Fatalf("inline discriminator for %q = %#x, want %#x", input, b[15], wantTag)
		}

		got, err := ss.GoString()
		if err != nil {
			t.Fatalf("GoString(%q): %v", input, err)
		}
		if got != input {
			t.Fatalf("GoString = %q, want %q", got, input)
		}
		if ss.String() != input {
			t.Fatalf("String = %q, want %q", ss.String(), input)
		}
		marshaled, err := ss.MarshalText()
		if err != nil {
			t.Fatalf("MarshalText(%q): %v", input, err)
		}
		if string(marshaled) != input {
			t.Fatalf("MarshalText = %q, want %q", marshaled, input)
		}

		var full bytes.Buffer
		n, err := ss.WriteTo(&full)
		if err != nil || n != int64(len(input)) || full.String() != input {
			t.Fatalf("WriteTo(full) = (%d, %v, %q), want (%d, nil, %q)", n, err, full.String(), len(input), input)
		}

		if n, err := ss.WriteTo(nil); err == nil || n != 0 {
			t.Fatalf("WriteTo(nil) = (%d, %v), want (0, error)", n, err)
		}

		// Exercise short / failing / negative-count writers.
		clamped := limit
		if clamped < -1 {
			clamped = -1
		}
		if clamped > 32 {
			clamped = 32
		}
		fw := &fuzzWriter{limit: clamped, fail: fail, negative: negative, sentinel: sentinel}
		wn, werr := ss.WriteTo(fw)
		if len(input) == 0 {
			if wn != 0 || werr != nil || fw.writeSeen != 0 {
				t.Fatalf("empty WriteTo = (%d, %v, calls=%d), want (0, nil, 0)", wn, werr, fw.writeSeen)
			}
		} else if negative {
			if wn != 0 || werr == nil {
				t.Fatalf("negative writer WriteTo = (%d, %v), want (0, error)", wn, werr)
			}
			if fail && !errors.Is(werr, sentinel) {
				t.Fatalf("negative failing writer err = %v, want %v", werr, sentinel)
			}
		} else if fail {
			if !errors.Is(werr, sentinel) {
				t.Fatalf("failing writer err = %v, want %v", werr, sentinel)
			}
		} else if clamped >= 0 && clamped < len(input) {
			if !errors.Is(werr, io.ErrShortWrite) || wn != int64(clamped) {
				t.Fatalf("short writer WriteTo = (%d, %v), want (%d, io.ErrShortWrite)", wn, werr, clamped)
			}
		} else {
			if werr != nil || wn != int64(len(input)) || fw.buf.String() != input {
				t.Fatalf("fuzzWriter WriteTo = (%d, %v, %q), want (%d, nil, %q)", wn, werr, fw.buf.String(), len(input), input)
			}
		}

		if err := ss.Release(); err != nil {
			t.Fatalf("Release(%q): %v", input, err)
		}
	})
}

func TestNilObjectWordSafety(t *testing.T) {
	// A String whose Object word is 0 is never a valid Swift String.
	cases := []struct {
		name      string
		s         swiftstring.String
		relErr    bool
	}{
		{"zero", swiftstring.String{}, false},
		{"nonzero-count-nil-object", swiftstring.String{CountAndFlags: 42, Object: 0}, true},
		{"high-flags-nil-object", swiftstring.String{CountAndFlags: ^uint64(0), Object: 0}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := tc.s.GoString(); err == nil {
				t.Error("GoString() = nil error, want error")
			}
			if got := tc.s.String(); got != "" {
				t.Errorf("String() = %q, want empty", got)
			}
			if _, err := tc.s.MarshalText(); err == nil {
				t.Error("MarshalText() = nil error, want error")
			}
			var buf bytes.Buffer
			if n, err := tc.s.WriteTo(&buf); err == nil || n != 0 {
				t.Errorf("WriteTo() = (%d, %v), want (0, error)", n, err)
			}
			err := tc.s.Release()
			if tc.relErr && err == nil {
				t.Error("Release() = nil error, want error")
			}
			if !tc.relErr && err != nil {
				t.Errorf("Release() = %v, want nil", err)
			}
		})
	}
}
