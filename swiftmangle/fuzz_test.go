package swiftmangle

import (
	"strings"
	"testing"
)

// FuzzMangleMetadataAccessor checks that mangling either refuses a name or
// produces a symbol in the Swift mangling's namespace. A symbol that escapes
// without the "$s" prefix would be looked up as a C name and either miss or,
// worse, find something else.
func FuzzMangleMetadataAccessor(f *testing.F) {
	f.Add("Swift", "String")
	f.Add("Swift", "Int")
	f.Add("System", "FilePath")
	f.Add("", "")
	f.Add("M", strings.Repeat("A", 300))
	f.Add("Ünicode", "T")
	f.Add("M", "T\x00")
	f.Add("12", "34")

	f.Fuzz(func(t *testing.T, module, typeName string) {
		for _, kind := range []Nominal{Struct, Class, Enum, Nominal("X")} {
			s, err := MangleMetadataAccessor(module, typeName, kind)
			if err != nil {
				if s != "" {
					t.Fatalf("MangleMetadataAccessor(%q, %q, %q) = %q with error %v, want \"\"", module, typeName, kind, s, err)
				}
				continue
			}
			if !kind.valid() {
				t.Fatalf("invalid kind %q accepted, giving %q", kind, s)
			}
			if !strings.HasPrefix(s, "$s") {
				t.Fatalf("MangleMetadataAccessor(%q, %q, %q) = %q, want a $s prefix", module, typeName, kind, s)
			}
			// encodeIdentifier documents that punycode is not
			// implemented, so a non-ASCII name must have been
			// refused above rather than mangled as bytes.
			for _, name := range []string{module, typeName} {
				for _, r := range name {
					if r >= 0x80 {
						t.Fatalf("non-ASCII %q mangled to %q instead of being refused", name, s)
					}
				}
			}
		}
	})
}
