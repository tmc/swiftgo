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
	f.Add("PunyMod", "Café")
	f.Add("M", "has space.and-dots")
	f.Add("M", "\xff\xfe")

	f.Fuzz(func(t *testing.T, module, typeName string) {
		for _, kind := range []Nominal{Struct, Class, Enum, Nominal("X")} {
			s, err := MangleMetadataAccessor(module, typeName, kind, nil)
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
			// Names that cannot be spelled in a symbol are
			// punycoded, so the result must be spellable: every
			// byte a valid symbol character, and no raw input
			// byte carried through.
			for i := 0; i < len(s); i++ {
				if !isSymbolChar(s[i]) {
					t.Fatalf("MangleMetadataAccessor(%q, %q, %q) = %q, byte %d is %q, not a symbol character", module, typeName, kind, s, i, s[i])
				}
			}
		}
	})
}
