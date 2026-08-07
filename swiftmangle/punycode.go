package swiftmangle

import (
	"fmt"
	"math"
	"strconv"
	"unicode/utf8"
)

// Swift punycodes identifiers that cannot be spelled directly in a symbol.
// The algorithm is RFC 3492 with three changes, all of them required to keep
// the output inside the symbol alphabet [$_A-Za-z0-9]:
//
//   - The delimiter is '_', not '-'.
//   - Digit 0-25 is 'a'-'z' and digit 26-35 is 'A'-'J'; RFC 3492 uses
//     'a'-'z' then '0'-'9', and a digit in the output would collide with the
//     length prefix.
//   - ASCII characters outside the symbol alphabet are not basic code points.
//     They are biased by 0xD800 into the low surrogate-code-point range and
//     encoded as if they were non-ASCII, so the punycode output holds no
//     literal '.', '-' and so on. The decoder subtracts the bias back out.
//     Real surrogates, 0xD880 through 0xDFFF, are rejected.
//
// See lib/Demangling/Punycode.cpp and include/swift/Demangling/ManglingUtils.h
// in the Swift repository.
const (
	punyBase        = 36
	punyTMin        = 1
	punyTMax        = 26
	punySkew        = 38
	punyDamp        = 700
	punyInitialBias = 72
	punyInitialN    = 128
	punyDelimiter   = '_'

	// asciiBias offsets a non-symbol ASCII character out of the basic range.
	asciiBias = 0xD800
)

// punyDigit returns the character for a punycode digit value.
func punyDigit(digit int) byte {
	if digit < 26 {
		return byte('a' + digit)
	}
	return byte('A' - 26 + digit)
}

// punyAdapt is RFC 3492 section 6.1, the bias adaptation function.
func punyAdapt(delta, numPoints int, firstTime bool) int {
	if firstTime {
		delta /= punyDamp
	} else {
		delta /= 2
	}
	delta += delta / numPoints
	k := 0
	for delta > ((punyBase-punyTMin)*punyTMax)/2 {
		delta /= punyBase - punyTMin
		k += punyBase
	}
	return k + ((punyBase-punyTMin+1)*delta)/(delta+punySkew)
}

// isSymbolStart reports whether ch may begin a mangled symbol.
func isSymbolStart(ch byte) bool {
	return ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch == '_' || ch == '$'
}

// isSymbolChar reports whether ch may appear in a mangled symbol after the
// first character.
func isSymbolChar(ch byte) bool {
	return isSymbolStart(ch) || ch >= '0' && ch <= '9'
}

// needsPunycode reports whether name holds a character that cannot appear
// literally in a mangled symbol.
func needsPunycode(name string) bool {
	if name == "" {
		return false
	}
	if !isSymbolStart(name[0]) {
		return true
	}
	for i := 1; i < len(name); i++ {
		if !isSymbolChar(name[i]) {
			return true
		}
	}
	return false
}

// scalars converts name to Unicode scalars, biasing non-symbol ASCII
// characters into the 0xD800 range the way Swift's mangler does.
func scalars(name string) ([]rune, error) {
	out := make([]rune, 0, len(name))
	for i := 0; i < len(name); {
		r, size := utf8.DecodeRuneInString(name[i:])
		if r == utf8.RuneError && size <= 1 {
			return nil, fmt.Errorf("invalid UTF-8 at byte %d", i)
		}
		i += size
		if r < 0x80 && !isSymbolChar(byte(r)) {
			r += asciiBias
		}
		out = append(out, r)
	}
	return out, nil
}

// encodePunycode encodes scalars as Swift's punycode variant.
func encodePunycode(input []rune) (string, error) {
	var out []byte
	n := rune(punyInitialN)
	delta := 0
	bias := punyInitialBias

	// The basic code points pass through in order, followed by a
	// delimiter if there were any.
	h := 0
	for _, c := range input {
		if c < 0x80 {
			h++
			out = append(out, byte(c))
		}
	}
	b := h
	if b > 0 {
		out = append(out, punyDelimiter)
	}

	for h < len(input) {
		// m is the smallest scalar not yet handled.
		m := rune(0x10FFFF)
		for _, c := range input {
			if c >= n && c < m {
				m = c
			}
		}
		if int(m-n) > (math.MaxInt32-delta)/(h+1) {
			return "", fmt.Errorf("punycode delta overflow")
		}
		delta += int(m-n) * (h + 1)
		n = m
		for _, c := range input {
			if c < n {
				if delta == math.MaxInt32 {
					return "", fmt.Errorf("punycode delta overflow")
				}
				delta++
			}
			if c == n {
				q := delta
				for k := punyBase; ; k += punyBase {
					t := k - bias
					switch {
					case k <= bias:
						t = punyTMin
					case k >= bias+punyTMax:
						t = punyTMax
					}
					if q < t {
						break
					}
					out = append(out, punyDigit(t+(q-t)%(punyBase-t)))
					q = (q - t) / (punyBase - t)
				}
				out = append(out, punyDigit(q))
				bias = punyAdapt(delta, h+1, h == b)
				delta = 0
				h++
			}
		}
		delta++
		n++
	}
	return string(out), nil
}

// punycodeIdentifier encodes name as a punycoded mangled identifier: the "00"
// marker, the encoded length, and the encoded text. An underscore separates
// the length from text that would otherwise extend it or start with the
// delimiter.
func punycodeIdentifier(name string) (string, error) {
	scalars, err := scalars(name)
	if err != nil {
		return "", err
	}
	// Real surrogates cannot be spelled in well-formed UTF-8, so only the
	// ASCII bias can land a scalar in the surrogate range. Guard anyway:
	// the range above the bias window is not encodable.
	for _, c := range scalars {
		if c >= asciiBias+0x80 && c < 0xE000 {
			return "", fmt.Errorf("surrogate code point U+%04X", c)
		}
	}
	s, err := encodePunycode(scalars)
	if err != nil {
		return "", err
	}
	if s == "" {
		return "", fmt.Errorf("empty punycode encoding")
	}
	prefix := "00" + strconv.Itoa(len(s))
	if s[0] >= '0' && s[0] <= '9' || s[0] == '_' {
		prefix += "_"
	}
	return prefix + s, nil
}
