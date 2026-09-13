//go:build !(darwin && arm64)

package swifthashed

import "errors"

// errUnsupported is what every construction path reports off darwin/arm64. The
// initializers this package calls were measured there and nowhere else.
var errUnsupported = errors.New("swifthashed: building a Swift Dictionary or Set is measured on darwin/arm64 only")

// NewDictionary reports that construction is unsupported on this platform.
func NewDictionary(key, value ElemType, keys, values []any) (Value, error) {
	return Value{}, errUnsupported
}

// NewSet reports that construction is unsupported on this platform.
func NewSet(elem ElemType, elements []any) (Value, error) { return Value{}, errUnsupported }

// NewURLResourceKeySet reports that construction is unsupported on this platform.
func NewURLResourceKeySet(keys []string) (Value, error) { return Value{}, errUnsupported }

// NewOptionalURLResourceKeySet reports that construction is unsupported on this platform.
func NewOptionalURLResourceKeySet(keys []string) (Value, error) { return Value{}, errUnsupported }
