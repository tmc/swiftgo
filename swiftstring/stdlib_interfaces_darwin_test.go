//go:build darwin && arm64

package swiftstring_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	fixturebuild "github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftstring"
)

func TestStdlibInterfacesHeap(t *testing.T) {
	tests := []struct {
		name string
		text string
	}{
		{"sixteen-ascii", "1234567890123456"},
		{"utf8-long", strings.Repeat("café😀;", 10)},
		{"embedded-nul", "prefix-long-enough\x00middle\x00suffix"},
		{"large-100k", strings.Repeat("a", 100000)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, err := swiftstring.FromUTF8(tt.text)
			if err != nil {
				t.Fatalf("FromUTF8: %v", err)
			}

			gotStr := s.String()
			gotFmt := fmt.Sprint(s)
			gotText, err := s.MarshalText()
			if err != nil {
				s.Release()
				t.Fatalf("MarshalText: %v", err)
			}
			gotJSON, err := json.Marshal(s)
			if err != nil {
				s.Release()
				t.Fatalf("json.Marshal: %v", err)
			}
			var buf bytes.Buffer
			n, err := s.WriteTo(&buf)
			if err != nil {
				s.Release()
				t.Fatalf("WriteTo: %v", err)
			}

			// Verify error propagation on heap WriteTo before releasing.
			boom := errors.New("heap write failed")
			if wn, werr := s.WriteTo(errWriter{n: 3, err: boom}); !errors.Is(werr, boom) || wn != 3 {
				t.Errorf("WriteTo(errWriter) = (%d, %v), want (3, %v)", wn, werr, boom)
			}
			if wn, werr := s.WriteTo(errWriter{n: 3, err: nil}); !errors.Is(werr, io.ErrShortWrite) || wn != 3 {
				t.Errorf("WriteTo(short) = (%d, %v), want (3, io.ErrShortWrite)", wn, werr)
			}

			// Release before comparing to prove every output owns Go memory.
			if err := s.Release(); err != nil {
				t.Fatalf("Release: %v", err)
			}

			if gotStr != tt.text {
				t.Errorf("String() len=%d, want len=%d", len(gotStr), len(tt.text))
			}
			if gotFmt != tt.text {
				t.Errorf("fmt.Sprint(s) mismatch")
			}
			if string(gotText) != tt.text {
				t.Errorf("MarshalText() mismatch")
			}
			wantJSON, err := json.Marshal(tt.text)
			if err != nil {
				t.Fatalf("json.Marshal(want): %v", err)
			}
			if !bytes.Equal(gotJSON, wantJSON) {
				t.Errorf("json.Marshal(s) mismatch")
			}
			if n != int64(len(tt.text)) {
				t.Errorf("WriteTo n = %d, want %d", n, len(tt.text))
			}
			if buf.String() != tt.text {
				t.Errorf("WriteTo output mismatch")
			}
		})
	}
}

func TestStdlibInterfacesNativeSwift(t *testing.T) {
	tests := []struct {
		name string
		sym  string
		args int
		arg  uintptr
		want string
	}{
		{"native", makeLongSym, 1, 20, expectedLong(20)},
		{"bridged", makeBridgedSym, 0, 0, "bridged-café😀-string-long-enough"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sym := fixture(t, tt.sym)
			args := [7]uintptr{tt.arg}
			r1, r2, _, _, err := swiftcall.Call(sym, 0, &args, tt.args)
			if err != nil {
				t.Fatalf("Call: %v", err)
			}
			s := swiftstring.String{CountAndFlags: uint64(r1), Object: r2}

			gotStr := s.String()
			gotText, err := s.MarshalText()
			if err != nil {
				s.Release()
				t.Fatalf("MarshalText: %v", err)
			}
			var buf bytes.Buffer
			n, err := s.WriteTo(&buf)
			if err != nil {
				s.Release()
				t.Fatalf("WriteTo: %v", err)
			}

			if err := s.Release(); err != nil {
				t.Fatalf("Release: %v", err)
			}

			if gotStr != tt.want {
				t.Errorf("String() = %q, want %q", gotStr, tt.want)
			}
			if string(gotText) != tt.want {
				t.Errorf("MarshalText() = %q, want %q", gotText, tt.want)
			}
			if n != int64(len(tt.want)) || buf.String() != tt.want {
				t.Errorf("WriteTo() = (%d, %q), want (%d, %q)", n, buf.String(), len(tt.want), tt.want)
			}
		})
	}
}

// TestStdlibInterfacesBalance exercises String, MarshalText, and WriteTo over
// heap-backed Strings from Swift and checks the allocator footprint via
// fixturebuild.Balance against a deliberately leaking control loop.
func TestStdlibInterfacesBalance(t *testing.T) {
	sym := fixture(t, makeLongSym)
	want := expectedLong(4)

	balanced := func(n int) {
		var buf bytes.Buffer
		for i := range n {
			args := [7]uintptr{4}
			r1, r2, _, _, err := swiftcall.Call(sym, 0, &args, 1)
			if err != nil {
				t.Fatalf("Call: %v", err)
			}
			s := swiftstring.String{CountAndFlags: uint64(r1), Object: r2}
			switch i % 3 {
			case 0:
				if got := s.String(); got != want {
					t.Fatalf("iteration %d: String() = %q", i, got)
				}
			case 1:
				b, err := s.MarshalText()
				if err != nil {
					t.Fatalf("iteration %d: MarshalText: %v", i, err)
				}
				if string(b) != want {
					t.Fatalf("iteration %d: MarshalText = %q", i, b)
				}
			case 2:
				buf.Reset()
				written, err := s.WriteTo(&buf)
				if err != nil {
					t.Fatalf("iteration %d: WriteTo: %v", i, err)
				}
				if written != int64(len(want)) || buf.String() != want {
					t.Fatalf("iteration %d: WriteTo = (%d, %q)", i, written, buf.String())
				}
			}
			if err := s.Release(); err != nil {
				t.Fatalf("Release: %v", err)
			}
		}
	}

	leaking := func(n int) {
		var buf bytes.Buffer
		for i := range n {
			args := [7]uintptr{4}
			r1, r2, _, _, err := swiftcall.Call(sym, 0, &args, 1)
			if err != nil {
				t.Fatalf("Call: %v", err)
			}
			s := swiftstring.String{CountAndFlags: uint64(r1), Object: r2}
			switch i % 3 {
			case 0:
				_ = s.String()
			case 1:
				if _, err := s.MarshalText(); err != nil {
					t.Fatalf("MarshalText: %v", err)
				}
			case 2:
				buf.Reset()
				if _, err := s.WriteTo(&buf); err != nil {
					t.Fatalf("WriteTo: %v", err)
				}
			}
		}
	}

	const n = 20000
	fixturebuild.Balance(t, n, balanced, leaking)
}
