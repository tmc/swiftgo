package swiftgen

import (
	"github.com/tmc/swiftgo/swiftinterface"
	"testing"
)

// TestReceiverSelfOptionalParamType pins the one nominal-typed parameter the
// receiver path admits. The bound matters more than the admission: the
// emitted .none arm builds its buffer out of the RECEIVER's metadata, which is
// the right metadata only for the receiver's own type, so every spelling that
// is not that type has to be refused rather than approximated.
func TestReceiverSelfOptionalParamType(t *testing.T) {
	tests := []struct {
		nominal  string
		spelling string
		want     string
	}{
		// The receiver's own type, as the interface prints it and bare.
		{"URL", "Foundation.URL?", "*URL"},
		{"URL", "URL?", "*URL"},
		{"URL", " Foundation.URL? ", "*URL"},

		// Not an Optional: a plain resilient struct is the same one
		// address word, but Go spells it *URL too, so admitting it
		// here would make the two indistinguishable downstream.
		{"URL", "Foundation.URL", ""},

		// Another nominal, however close the spelling.
		{"URL", "Foundation.URLResourceValues?", ""},
		{"URL", "Foundation.Data?", ""},
		{"URL", "OtherModule.URL?", ""},

		// A NESTED type whose last component is the receiver's name.
		// Foo.URL is not URL, and its metadata is not URL's.
		{"URL", "Foundation.Foo.URL?", ""},

		// No receiver in scope: the method path, which admits none.
		{"", "Foundation.URL?", ""},
		{"", "URL?", ""},

		// A scalar the narrow chain answers for is not this shape's
		// business.
		{"URL", "Swift.Int?", ""},
	}
	for _, tt := range tests {
		got, ok := receiverSelfOptionalParamType("Foundation", tt.nominal, tt.spelling)
		if tt.want == "" {
			if ok {
				t.Errorf("receiverSelfOptionalParamType(%q, %q) = %q, true; want refused", tt.nominal, tt.spelling, got)
			}
			continue
		}
		if !ok || got != tt.want {
			t.Errorf("receiverSelfOptionalParamType(%q, %q) = %q, %v; want %q, true", tt.nominal, tt.spelling, got, ok, tt.want)
		}
	}
}

func TestReceiverSelfOptionalStorage(t *testing.T) {
	for _, tt := range []struct {
		name   string
		kind   swiftinterface.DeclKind
		frozen bool
		want   bool
	}{
		{"resilient struct", swiftinterface.KindStruct, false, true},
		{"frozen struct", swiftinterface.KindStruct, true, false},
		{"class", swiftinterface.KindClass, false, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			g := Generator{Module: "Foundation", Decls: []swiftinterface.Decl{{
				Scope: swiftinterface.ScopeType, ScopeName: "URL", ParentType: "URL",
				ParentKind: tt.kind, ParentFrozen: tt.frozen,
			}}}
			_, _, _, ok := g.receiverParamShapesOf("URL", []swiftinterface.Param{{Type: "Foundation.URL?", Ownership: "__shared"}})
			if ok != tt.want {
				t.Fatalf("admitted=%v, want %v", ok, tt.want)
			}
		})
	}
}
