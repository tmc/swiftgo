package swiftstring_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"testing"

	"github.com/tmc/swiftgo/swiftstring"
)

type errWriter struct {
	n   int
	err error
}

func (w errWriter) Write(p []byte) (int, error) {
	if w.n <= len(p) {
		return w.n, w.err
	}
	return len(p), w.err
}

func TestStdlibInterfacesInline(t *testing.T) {
	tests := []struct {
		name string
		text string
	}{
		{"empty", ""},
		{"single", "a"},
		{"ascii", "hello"},
		{"utf8", "café"},
		{"emoji", "😀🎉"},
		{"max-ascii", "123456789012345"},
		{"max-utf8", "123456789012é"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, err := swiftstring.FromUTF8(tt.text)
			if err != nil {
				t.Fatalf("FromUTF8(%q): %v", tt.text, err)
			}
			defer func() {
				if err := s.Release(); err != nil {
					t.Errorf("Release: %v", err)
				}
			}()

			// fmt.Stringer
			if got := s.String(); got != tt.text {
				t.Errorf("String() = %q, want %q", got, tt.text)
			}
			if got := fmt.Sprint(s); got != tt.text {
				t.Errorf("fmt.Sprint(s) = %q, want %q", got, tt.text)
			}

			// encoding.TextMarshaler
			textBytes, err := s.MarshalText()
			if err != nil {
				t.Fatalf("MarshalText(): %v", err)
			}
			if string(textBytes) != tt.text {
				t.Errorf("MarshalText() = %q, want %q", textBytes, tt.text)
			}
			gotJSON, err := json.Marshal(s)
			if err != nil {
				t.Fatalf("json.Marshal(s): %v", err)
			}
			wantJSON, err := json.Marshal(tt.text)
			if err != nil {
				t.Fatalf("json.Marshal(want): %v", err)
			}
			if !bytes.Equal(gotJSON, wantJSON) {
				t.Errorf("json.Marshal(s) = %s, want %s", gotJSON, wantJSON)
			}

			// io.WriterTo
			var buf bytes.Buffer
			n, err := s.WriteTo(&buf)
			if err != nil {
				t.Fatalf("WriteTo: %v", err)
			}
			if n != int64(len(tt.text)) {
				t.Errorf("WriteTo n = %d, want %d", n, len(tt.text))
			}
			if buf.String() != tt.text {
				t.Errorf("WriteTo wrote %q, want %q", buf.String(), tt.text)
			}
		})
	}
}

func TestStdlibInterfacesZeroString(t *testing.T) {
	var zero swiftstring.String

	if _, err := zero.GoString(); err == nil {
		t.Error("zero.GoString() = nil error, want error")
	}
	if got := zero.String(); got != "" {
		t.Errorf("zero.String() = %q, want \"\"", got)
	}
	if got := fmt.Sprint(zero); got != "" {
		t.Errorf("fmt.Sprint(zero) = %q, want \"\"", got)
	}
	if _, err := zero.MarshalText(); err == nil {
		t.Error("zero.MarshalText() = nil error, want error")
	}
	var buf bytes.Buffer
	if n, err := zero.WriteTo(&buf); err == nil || n != 0 {
		t.Errorf("zero.WriteTo() = (%d, %v), want (0, non-nil error)", n, err)
	}
}

func TestWriteToErrors(t *testing.T) {
	s, err := swiftstring.FromUTF8("hello")
	if err != nil {
		t.Fatalf("FromUTF8: %v", err)
	}
	defer s.Release()

	if n, err := s.WriteTo(nil); err == nil || n != 0 {
		t.Errorf("WriteTo(nil) = (%d, %v), want (0, error)", n, err)
	}

	boom := errors.New("write failed")
	if n, err := s.WriteTo(errWriter{n: 2, err: boom}); !errors.Is(err, boom) || n != 2 {
		t.Errorf("WriteTo(errWriter) = (%d, %v), want (2, %v)", n, err, boom)
	}

	if n, err := s.WriteTo(errWriter{n: 2, err: nil}); !errors.Is(err, io.ErrShortWrite) || n != 2 {
		t.Errorf("WriteTo(short) = (%d, %v), want (2, io.ErrShortWrite)", n, err)
	}
}

func ExampleString_String() {
	s, err := swiftstring.FromUTF8("hello café")
	if err != nil {
		panic(err)
	}
	defer s.Release()

	fmt.Println(s)
	// Output:
	// hello café
}

func ExampleString_MarshalText() {
	s, err := swiftstring.FromUTF8("swiftgo")
	if err != nil {
		panic(err)
	}
	defer s.Release()

	data, err := json.Marshal(s)
	if err != nil {
		panic(err)
	}
	fmt.Println(string(data))
	// Output:
	// "swiftgo"
}

func ExampleString_WriteTo() {
	s, err := swiftstring.FromUTF8("streamed")
	if err != nil {
		panic(err)
	}
	defer s.Release()

	var buf bytes.Buffer
	n, err := s.WriteTo(&buf)
	if err != nil {
		panic(err)
	}
	fmt.Printf("%d %s\n", n, buf.String())
	// Output:
	// 8 streamed
}
