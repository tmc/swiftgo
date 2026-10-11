package swiftinterface

import (
	"strings"
	"testing"
)

func TestTemplateValueLiteralResolution(t *testing.T) {
	for _, arm := range []struct {
		name, member string
		want         bool
	}{
		{"measured", "public init(stringLiteral value: Swift.String)", true},
		{"array", "public init(arrayLiteral value: Swift.String...)", false},
		{"throws", "public init(stringLiteral value: Swift.String) throws", false},
		{"borrowed", "public init(stringLiteral value: borrowing Swift.String)", false},
		{"wrong label", "public init(value: Swift.String)", false},
	} {
		t.Run(arm.name, func(t *testing.T) {
			text := "public struct URL {\n public struct Template {\n public struct Value {}\n }\n}\nextension Foundation.URL.Template.Value : Swift.ExpressibleByStringLiteral {\n " + arm.member + "\n}\n"
			parsed, err := Parse(strings.NewReader(text), "Foundation")
			if err != nil {
				t.Fatal(err)
			}
			fired := 0
			for i := range parsed.Decls {
				d := &parsed.Decls[i]
				if d.Kind != KindInit {
					continue
				}
				fired++
				if d.ExtensionResolved != arm.want {
					t.Fatalf("resolved=%v want%v why=%s", d.ExtensionResolved, arm.want, d.ExtensionResolutionWhy)
				}
			}
			if fired != 1 {
				t.Fatalf("init guard%d", fired)
			}
		})
	}
}

func TestTemplateValueLiteralGenericReadGuard(t *testing.T) {
	d := Decl{Kind: KindInit, IsPublic: true, ExtensionModule: "Foundation", ExtensionNominal: "URL.Template.Value", Params: []Param{{Label: "stringLiteral", Type: "Swift.String"}}}
	if !nestedValueStringLiteralInit(&d) {
		t.Fatal("control shape refused")
	}
	d.GenericParamsUnread = true
	if nestedValueStringLiteralInit(&d) {
		t.Fatal("unread generic parameters admitted")
	}
	d.GenericParamsUnread = false
	d.GenericContextUnread = true
	if nestedValueStringLiteralInit(&d) {
		t.Fatal("unread generic context admitted")
	}
}
