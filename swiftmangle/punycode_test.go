package swiftmangle

import "testing"

// punycodeVectors are mangled identifiers taken from symbols the Swift
// compiler emitted for the corresponding declarations; see
// TestPunycodeAgainstSwiftc, which regenerates them.
var punycodeVectors = []struct {
	name string
	want string
}{
	{"Café", "007Caf_dma"},
	{"Ünicode", "0010nicode_osa"},
	{"日本語", "0010wgvHBaBBJe"},
	{"Emoji🚀", "0011Emoji_BpDEd"},
	{"Ünicode", "0010nicode_osa"},
	{"ascii", "5ascii"},
}

func TestEncodeIdentifierPunycode(t *testing.T) {
	for _, tt := range punycodeVectors {
		got, err := encodeIdentifier(tt.name)
		if err != nil {
			t.Errorf("encodeIdentifier(%q): %v", tt.name, err)
			continue
		}
		if got != tt.want {
			t.Errorf("encodeIdentifier(%q) = %q, want %q", tt.name, got, tt.want)
		}
	}
}

// TestPunycodeAlphabet checks the two ways Swift's variant differs from
// RFC 3492 in its output alphabet: the delimiter is '_' and the digits are
// letters. A digit or a '-' escaping into a symbol would not survive.
func TestPunycodeAlphabet(t *testing.T) {
	for _, tt := range punycodeVectors {
		got, err := encodeIdentifier(tt.name)
		if err != nil {
			t.Fatal(err)
		}
		if !needsPunycode(tt.name) {
			continue
		}
		body := got[len("00"):]
		for len(body) > 0 && body[0] >= '0' && body[0] <= '9' {
			body = body[1:]
		}
		if len(body) > 0 && body[0] == '_' {
			body = body[1:] // the separating underscore
		}
		for i := 0; i < len(body); i++ {
			c := body[i]
			ok := c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'J'
			if !ok {
				t.Errorf("encodeIdentifier(%q) = %q: byte %q outside Swift's punycode alphabet", tt.name, got, c)
			}
		}
	}
}

// TestNeedsPunycode covers the boundary: Swift punycodes anything outside
// [$_A-Za-z0-9], not just non-ASCII, and a leading digit is not a valid
// symbol start.
func TestNeedsPunycode(t *testing.T) {
	tests := []struct {
		name string
		want bool
	}{
		{"", false},
		{"Int", false},
		{"_private", false},
		{"$dollar", false},
		{"a0", false},
		{"0a", true},
		{"has space", true},
		{"has.dot", true},
		{"Café", true},
	}
	for _, tt := range tests {
		if got := needsPunycode(tt.name); got != tt.want {
			t.Errorf("needsPunycode(%q) = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestEncodeIdentifierInvalidUTF8(t *testing.T) {
	if _, err := encodeIdentifier("\xff\xfe"); err == nil {
		t.Error("encodeIdentifier of invalid UTF-8 succeeded, want error")
	}
}
