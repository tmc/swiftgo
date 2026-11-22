package swiftstring

import (
	"encoding"
	"errors"
	"fmt"
	"io"
	"unicode/utf8"
	"unsafe"
)

var (
	_ fmt.Stringer           = String{}
	_ encoding.TextMarshaler = String{}
	_ io.WriterTo            = String{}
)

var (
	errZeroString      = errors.New("swiftstring: zero String")
	errNilObjectString = errors.New("swiftstring: invalid String with nil object word")
	errNegativeWrite   = errors.New("swiftstring: writer returned negative byte count")
)

// Discriminator bits in byte 15, the high byte of the object word. Swift spells
// the small tag as bit 61 of that word and the ASCII bit as the one above it,
// making the two documented tags 0xE0 for ASCII and 0xA0 for everything else.
const (
	smallTag   = 0xA0 // set in both small forms; _StringObject.isSmall tests this
	smallASCII = 0x40 // raises 0xA0 to 0xE0
	smallCount = 0x0F // element count, at most 15
)

// isASCII reports whether s is entirely ASCII, which decides the discriminator.
func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

// String mirrors Swift's 16-byte String ABI layout on 64-bit platforms
// (two 8-byte words). The zero String is not a valid Swift String; construct
// one with [FromUTF8] or receive one from a Swift call.
type String struct {
	CountAndFlags uint64
	Object        uintptr
}

// FromUTF8 creates a Swift [String] from a Go UTF-8 string. If s is not valid
// UTF-8, FromUTF8 returns an error.
//
// A string of at most 15 UTF-8 bytes is stored inline and owns no heap
// storage. A longer string is allocated by the Swift standard library and
// returned at +1; the caller holds the only reference and must release it once
// with [String.Release]. Calling Release on an inline String is a no-op, so a
// caller need not distinguish between inline and heap-backed strings.
func FromUTF8(s string) (String, error) {
	if !utf8.ValidString(s) {
		return String{}, fmt.Errorf("invalid UTF-8 string")
	}

	length := len(s)
	// Small strings hold up to 15 UTF-8 bytes inline, with the count and the
	// discriminator in byte 15. See _StringObject.Nibbles.small(isASCII:).
	if length <= 15 {
		var buf [16]byte
		copy(buf[:], s)
		buf[15] = smallTag | byte(length)
		if isASCII(s) {
			buf[15] |= smallASCII
		}
		return *(*String)(unsafe.Pointer(&buf[0])), nil
	}

	return largeFromUTF8(s)
}

// Release releases the storage a String holds. It does nothing for the inline
// form, which holds none. A String obtained from [FromUTF8] or returned by
// Swift at +1 must be released exactly once; using it afterwards is a
// use-after-free.
func (s String) Release() error {
	// The zero String is not a value Swift produced and holds nothing.
	// Handing it to the destroy witness would release a null reference.
	if s.CountAndFlags == 0 && s.Object == 0 {
		return nil
	}
	if s.Object == 0 {
		return errNilObjectString
	}
	buf := (*[16]byte)(unsafe.Pointer(&s))
	if buf[15]&smallTag == smallTag {
		return nil
	}
	return largeRelease(s)
}

// GoString copies the UTF-8 text of a Swift String into Go memory. The copy
// is independent of the Swift value, so it stays valid after [String.Release].
//
// s must be a String Swift produced or one [FromUTF8] returned. Any other
// sixteen bytes are not a String: a value whose object word is a fabricated
// pointer sends the standard library through it, which faults or worse.
// GoString cannot check this, and does not pretend to, except for the zero
// String (and any String with a zero object word) which returns an error.
func (s String) GoString() (string, error) {
	if s.Object == 0 {
		if s.CountAndFlags == 0 {
			return "", errZeroString
		}
		return "", errNilObjectString
	}
	buf := (*[16]byte)(unsafe.Pointer(&s))

	// A small string is discriminated by one bit, the one both the ASCII and
	// the non-ASCII tag share. Comparing the whole byte against 0xE0 would
	// send every non-ASCII small string, tagged 0xA0, down the large path,
	// where its inline text would be dereferenced as a pointer.
	if buf[15]&smallTag == smallTag {
		count := int(buf[15] & smallCount)
		return string(buf[:count]), nil
	}

	// Anything else is heap-backed or bridged, and cannot be read here.
	//
	// The object word is not the address of the text. It is a tagged
	// pointer to a __StringStorage instance or to a bridged NSString,
	// carrying discriminator bits in its high byte, and the UTF-8 bytes
	// live at an offset inside that object rather than at its start.
	// Reading it as a byte pointer walks an object header as though it
	// were text: the count comes out plausible, the bytes are sometimes
	// valid UTF-8, and the result is wrong without being an error.
	//
	// So the bytes are asked of the standard library instead, through
	// String.utf8CString, which handles the native and the bridged form
	// alike.
	return largeGoString(s)
}

// String returns the UTF-8 text of s, implementing [fmt.Stringer].
//
// String delegates to [String.GoString] and returns "" if conversion fails
// (for example, on the zero String or for a heap-backed String on an
// unsupported platform). Call [String.GoString] when errors must be observed.
func (s String) String() string {
	text, err := s.GoString()
	if err != nil {
		return ""
	}
	return text
}

// MarshalText encodes the UTF-8 text of s, implementing
// [encoding.TextMarshaler].
//
// For inline strings (at most 15 UTF-8 bytes), MarshalText copies directly
// from the 16-byte value without an intermediate Go string. For heap-backed
// or bridged strings, it extracts the text via [String.GoString].
func (s String) MarshalText() ([]byte, error) {
	if s.Object == 0 {
		if s.CountAndFlags == 0 {
			return nil, errZeroString
		}
		return nil, errNilObjectString
	}
	buf := (*[16]byte)(unsafe.Pointer(&s))
	if buf[15]&smallTag == smallTag {
		count := int(buf[15] & smallCount)
		out := make([]byte, count)
		copy(out, buf[:count])
		return out, nil
	}
	text, err := largeGoString(s)
	if err != nil {
		return nil, err
	}
	return []byte(text), nil
}

// WriteTo writes the UTF-8 bytes of s to w, implementing [io.WriterTo].
//
// For inline strings (at most 15 UTF-8 bytes), WriteTo writes directly from
// the inline buffer without allocating an intermediate Go string. For
// heap-backed or bridged strings, it extracts the text via [String.GoString]
// and writes it to w.
func (s String) WriteTo(w io.Writer) (int64, error) {
	if s.Object == 0 {
		if s.CountAndFlags == 0 {
			return 0, errZeroString
		}
		return 0, errNilObjectString
	}
	if w == nil {
		return 0, errors.New("swiftstring: nil writer")
	}
	buf := (*[16]byte)(unsafe.Pointer(&s))
	if buf[15]&smallTag == smallTag {
		count := int(buf[15] & smallCount)
		if count == 0 {
			return 0, nil
		}
		n, err := w.Write(buf[:count])
		if n < 0 {
			if err != nil {
				return 0, err
			}
			return 0, errNegativeWrite
		}
		if err != nil {
			return int64(n), err
		}
		if n != count {
			return int64(n), io.ErrShortWrite
		}
		return int64(n), nil
	}
	text, err := largeGoString(s)
	if err != nil {
		return 0, err
	}
	if len(text) == 0 {
		return 0, nil
	}
	n, err := io.WriteString(w, text)
	if n < 0 {
		if err != nil {
			return 0, err
		}
		return 0, errNegativeWrite
	}
	if err != nil {
		return int64(n), err
	}
	if n != len(text) {
		return int64(n), io.ErrShortWrite
	}
	return int64(n), nil
}
