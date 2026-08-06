// Package swiftstring provides bidirectional conversion helpers between Go string
// and Swift 16-byte String memory layout.
package swiftstring

import (
	"errors"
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

	return String{}, errors.New("large string construction: no known stdlib entry point; unmeasured")
}

// Valid UTF-8 check helper for Go string input.
func ValidateUTF8(b []byte) bool {
	return utf8.Valid(b)
}

// GoString extracts UTF-8 string content from a Swift 16-byte String layout.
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

	// Anything else is heap-backed or bridged, and is refused.
	//
	// The object word is not the address of the text. It is a tagged
	// pointer to a __StringStorage instance or to a bridged NSString,
	// carrying discriminator bits in its high byte, and the UTF-8 bytes
	// live at an offset inside that object rather than at its start.
	// Reading it as a byte pointer walks an object header as though it
	// were text: the count comes out plausible, the bytes are sometimes
	// valid UTF-8, and the result is wrong without being an error.
	//
	// Reaching these means calling the stdlib's own accessors under
	// Swift's calling convention, and holding the storage alive across
	// the call. Neither is measured, so refusing is the honest answer.
	// See docs/specs/stdlib-types.md, question 4.
	return "", errors.New("large or bridged string: heap extraction unmeasured")
}
