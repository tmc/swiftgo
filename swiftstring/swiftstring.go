// Package swiftstring converts between a Go string and Swift's 16-byte String.
//
// A String of at most 15 UTF-8 bytes is stored inline in those 16 bytes, and
// this package builds and reads that form itself. A longer one, and a String
// bridged from an NSString, is storage this package does not own the layout
// of, so it asks the Swift standard library instead: [FromUTF8] calls
// String._tryFromUTF8 and [String.GoString] calls String.utf8CString. Both are
// measured on macOS arm64; on any other platform the two forms are refused.
//
// The storage is reference counted, so ownership is explicit. A String from
// [FromUTF8], or one Swift returned at +1, must be released exactly once with
// [String.Release]. Release on the inline form does nothing, so a caller need
// not know which form it holds. Text obtained from [String.GoString] is a copy
// and outlives the release.
package swiftstring

import (
	"fmt"
	"unicode/utf8"
	"unsafe"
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

// String mirrors the Swift 16-byte String layout.
// On 64-bit systems, a Swift String consists of two 8-byte words.
type String struct {
	CountAndFlags uint64
	Object        uintptr
}

// FromUTF8 creates a Swift String value from a Go UTF-8 string.
// If the input is not valid UTF-8, it returns an error as required by the specification.
//
// A string of at most 15 bytes is stored inline and owns nothing. A longer one
// is built by the Swift standard library and returned at +1: the caller holds
// the only reference and must release it with [String.Release]. Calling
// Release on an inline String is allowed and does nothing, so a caller need
// not know which form it got.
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
	buf := (*[16]byte)(unsafe.Pointer(&s))
	if buf[15]&smallTag == smallTag {
		return nil
	}
	return largeRelease(s)
}

// Valid UTF-8 check helper for Go string input.
func ValidateUTF8(b []byte) bool {
	return utf8.Valid(b)
}

// GoString copies the UTF-8 text of a Swift String into Go memory. The copy
// is independent of the Swift value, so it stays valid after [String.Release].
//
// s must be a String Swift produced or one [FromUTF8] returned. Any other
// sixteen bytes are not a String: a value whose object word is a fabricated
// pointer sends the standard library through it, which faults or worse.
// GoString cannot check this, and does not pretend to.
func (s String) GoString() (string, error) {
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
	// alike. See docs/specs/stdlib-types.md, question 4.
	return largeGoString(s)
}
