// Package swiftstring provides bidirectional conversion helpers between Go string
// and Swift 16-byte String memory layout.
package swiftstring

import (
	"errors"
	"fmt"
	"unicode/utf8"
	"unsafe"
)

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
	// Small string representation optimization (up to 15 UTF-8 bytes stored inline):
	// Byte 15 (highest byte of Object) contains count and small string flag bit (0xe0).
	if length <= 15 {
		var buf [16]byte
		copy(buf[:], s)
		// Small string flag tag in byte 15: 0xE0 | length
		buf[15] = 0xE0 | byte(length)
		return *(*String)(unsafe.Pointer(&buf[0])), nil
	}

	return String{}, errors.New("large string construction requires swift_stringFromUTF8 stdlib binding")
}

// Valid UTF-8 check helper for Go string input.
func ValidateUTF8(b []byte) bool {
	return utf8.Valid(b)
}

// GoString extracts UTF-8 string content from a Swift 16-byte String layout.
func (s String) GoString() (string, error) {
	buf := (*[16]byte)(unsafe.Pointer(&s))

	// Check if this is a small string (discriminator byte at index 15 has 0xE0 set)
	if (buf[15] & 0xE0) == 0xE0 {
		count := int(buf[15] & 0x0F)
		if count > 15 {
			return "", errors.New("corrupt small string count")
		}
		return string(buf[:count]), nil
	}

	// Large or heap-backed string representation
	if s.Object == 0 {
		return "", errors.New("nil string buffer pointer")
	}

	// If object points directly to ASCII/UTF-8 buffer
	ptr := (*byte)(unsafe.Add(nil, s.Object))
	count := int(s.CountAndFlags & 0x00FFFFFF_FFFFFFFF)
	if count < 0 || count > 100_000_000 {
		return "", errors.New("implausible string count")
	}

	bytes := unsafe.Slice(ptr, count)
	if !utf8.Valid(bytes) {
		return "", errors.New("extracted string is not valid UTF-8")
	}

	return string(bytes), nil
}
