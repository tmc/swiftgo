//go:build darwin && arm64

package swiftstring_test

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	fixturebuild "github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftstring"
)

func FuzzFromUTF8RoundTrip(f *testing.F) {
	seeds := []struct {
		raw      []byte
		limit    int
		fail     bool
		negative bool
	}{
		{[]byte(""), 0, false, false},
		{[]byte("a"), 1, false, false},
		{[]byte("12345678901234"), 14, false, false},  // 14B inline
		{[]byte("123456789012345"), 15, false, false}, // 15B inline max
		{[]byte("1234567890123456"), 16, false, false}, // 16B heap min
		{[]byte("12345678901234567"), 5, false, false}, // 17B heap short write
		{[]byte("12345678901234567"), 5, true, false},  // 17B heap failing write
		{[]byte("12345678901234567"), 0, false, true},  // 17B heap negative write
		{[]byte("123456789012é"), 14, false, false},    // 14B non-ASCII inline
		{[]byte("1234567890123é"), 15, false, false},   // 15B non-ASCII inline max
		{[]byte("12345678901234é"), 16, false, false},  // 16B non-ASCII heap min
		{[]byte("\x00"), 1, false, false},
		{[]byte("\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00"), 15, false, false},
		{[]byte("\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00"), 16, false, false},
		{[]byte("prefix\x00middle-long-enough\x00suffix\x00"), 10, false, false},
		{[]byte("café😀e\u0301🇺🇸日本語한국어"), 100, false, false},
		{[]byte(strings.Repeat("café😀\x00", 64)), 1000, false, false},
		{[]byte{0xff, 0xfe, 0xfd}, 0, false, false},
		{append([]byte("valid-prefix-long-enough-"), 0xff, 0x80), 0, false, false},
		{append([]byte("valid-prefix-long-enough-"), 0xed, 0xa0, 0x80), 0, false, false}, // surrogate in heap len
		{[]byte{0xc0, 0xaf, 'a', 'b', 'c', 'd', 'e', 'f', 'g', 'h', 'i', 'j', 'k', 'l', 'm', 'n'}, 0, false, false},
	}
	for _, s := range seeds {
		f.Add(s.raw, s.limit, s.fail, s.negative)
	}

	var (
		symOnce  sync.Once
		countSym uintptr
		sumSym   uintptr
	)
	sentinel := errors.New("fuzz darwin write error")

	f.Fuzz(func(t *testing.T, raw []byte, limit int, fail, negative bool) {
		symOnce.Do(func() {
			countSym = fixture(t, utf8CountSym)
			sumSym = fixture(t, checksumSym)
		})
		// Cap length so fuzzer iterations stay fast while still covering large allocations.
		if len(raw) > 65536 {
			raw = raw[:65536]
		}
		input := string(raw)
		valid := utf8.ValidString(input)

		ss, err := swiftstring.FromUTF8(input)
		if !valid {
			if err == nil {
				t.Fatalf("FromUTF8 accepted invalid UTF-8 (len=%d)", len(raw))
			}
			if ss != (swiftstring.String{}) {
				t.Fatalf("FromUTF8 returned non-zero String on error: %+v", ss)
			}
			return
		}
		if err != nil {
			t.Fatalf("FromUTF8(len=%d): %v", len(input), err)
		}

		// Verify Swift itself sees exact UTF-8 byte length and byte checksum.
		if got := callWithString(t, countSym, ss); got != uintptr(len(input)) {
			_ = ss.Release()
			t.Fatalf("Swift utf8.count = %d, want %d", got, len(input))
		}
		if got := callWithString(t, sumSym, ss); got != checksum(input) {
			_ = ss.Release()
			t.Fatalf("Swift checksum = %d, want %d", got, checksum(input))
		}

		gotGo, err := ss.GoString()
		if err != nil {
			_ = ss.Release()
			t.Fatalf("GoString: %v", err)
		}
		gotStr := ss.String()
		gotText, err := ss.MarshalText()
		if err != nil {
			_ = ss.Release()
			t.Fatalf("MarshalText: %v", err)
		}

		var full bytes.Buffer
		wn, err := ss.WriteTo(&full)
		if err != nil {
			_ = ss.Release()
			t.Fatalf("WriteTo(full): %v", err)
		}

		if n, err := ss.WriteTo(nil); err == nil || n != 0 {
			_ = ss.Release()
			t.Fatalf("WriteTo(nil) = (%d, %v), want (0, error)", n, err)
		}

		// Exercise short / failing / negative writers on both inline and heap paths.
		clamped := limit
		if clamped < -1 {
			clamped = -1
		}
		if clamped > len(input)+8 {
			clamped = len(input) + 8
		}
		fw := &fuzzWriter{limit: clamped, fail: fail, negative: negative, sentinel: sentinel}
		fn, ferr := ss.WriteTo(fw)

		// Release BEFORE comparing Go outputs to catch any aliasing into Swift memory.
		if err := ss.Release(); err != nil {
			t.Fatalf("Release: %v", err)
		}

		if gotGo != input {
			t.Fatalf("GoString mismatch: got len %d, want len %d", len(gotGo), len(input))
		}
		if gotStr != input {
			t.Fatalf("String mismatch: got len %d, want len %d", len(gotStr), len(input))
		}
		if string(gotText) != input {
			t.Fatalf("MarshalText mismatch: got len %d, want len %d", len(gotText), len(input))
		}
		if wn != int64(len(input)) || full.String() != input {
			t.Fatalf("WriteTo(full) = (%d, len=%d), want (%d, len=%d)", wn, full.Len(), len(input), len(input))
		}

		if len(input) == 0 {
			if fn != 0 || ferr != nil || fw.writeSeen != 0 {
				t.Fatalf("empty WriteTo = (%d, %v, calls=%d), want (0, nil, 0)", fn, ferr, fw.writeSeen)
			}
		} else if negative {
			if fn != 0 || ferr == nil {
				t.Fatalf("negative writer WriteTo = (%d, %v), want (0, error)", fn, ferr)
			}
			if fail && !errors.Is(ferr, sentinel) {
				t.Fatalf("negative failing writer err = %v, want %v", ferr, sentinel)
			}
		} else if fail {
			if !errors.Is(ferr, sentinel) {
				t.Fatalf("failing writer err = %v, want %v", ferr, sentinel)
			}
		} else if clamped >= 0 && clamped < len(input) {
			if !errors.Is(ferr, io.ErrShortWrite) || fn != int64(clamped) {
				t.Fatalf("short writer WriteTo = (%d, %v), want (%d, io.ErrShortWrite)", fn, ferr, clamped)
			}
		} else {
			if ferr != nil || fn != int64(len(input)) || fw.buf.String() != input {
				t.Fatalf("fuzzWriter WriteTo = (%d, %v), want (%d, nil)", fn, ferr, len(input))
			}
		}
	})
}

// TestFromUTF8MixedEdgeBalance verifies zero ARC/malloc leaks across inline,
// 15/16B cutover, embedded-NUL, multi-byte Unicode, invalid UTF-8, MarshalText,
// and failing/short WriteTo paths.
func TestFromUTF8MixedEdgeBalance(t *testing.T) {
	if testing.Short() {
		t.Skip("allocation loop")
	}
	corpus := []string{
		"",
		"123456789012345",
		"1234567890123456",
		"prefix-past-15\x00mid\x00suffix",
		"café😀e\u0301-long-enough-for-heap-storage",
	}
	invalidHeap := "long-enough-invalid-utf8-\xff\xfe"
	boom := errors.New("boom")

	balanced := func(n int) {
		var buf bytes.Buffer
		for i := range n {
			// Invalid UTF-8 must fail cleanly without allocating Swift storage.
			if _, err := swiftstring.FromUTF8(invalidHeap); err == nil {
				t.Fatal("FromUTF8 accepted invalid UTF-8")
			}

			text := corpus[i%len(corpus)]
			s, err := swiftstring.FromUTF8(text)
			if err != nil {
				t.Fatalf("FromUTF8: %v", err)
			}
			switch i % 4 {
			case 0:
				got, err := s.GoString()
				if err != nil || got != text {
					t.Fatalf("GoString = (%q, %v), want %q", got, err, text)
				}
			case 1:
				got, err := s.MarshalText()
				if err != nil || string(got) != text {
					t.Fatalf("MarshalText = (%q, %v), want %q", got, err, text)
				}
			case 2:
				buf.Reset()
				wn, err := s.WriteTo(&buf)
				if err != nil || wn != int64(len(text)) || buf.String() != text {
					t.Fatalf("WriteTo = (%d, %v)", wn, err)
				}
			case 3:
				if len(text) > 0 {
					fw := &fuzzWriter{limit: 3, fail: true, sentinel: boom}
					if _, err := s.WriteTo(fw); !errors.Is(err, boom) {
						t.Fatalf("WriteTo(err) = %v, want %v", err, boom)
					}
				}
			}
			if err := s.Release(); err != nil {
				t.Fatalf("Release: %v", err)
			}
		}
	}

	leaking := func(n int) {
		for i := range n {
			// Always allocate a heap-backed String and intentionally leak it.
			text := corpus[2+(i%3)]
			s, err := swiftstring.FromUTF8(text)
			if err != nil {
				t.Fatalf("FromUTF8: %v", err)
			}
			_ = s.String()
		}
	}

	fixturebuild.Balance(t, 4000, balanced, leaking)
}
