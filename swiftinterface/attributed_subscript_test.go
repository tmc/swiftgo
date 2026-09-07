package swiftinterface

import (
	"strings"
	"testing"
)

func TestAttributedSubscript(t *testing.T) {
	for _, attr := range []string{"", "@inlinable ", "@_alwaysEmitIntoClient "} {
		t.Run(strings.TrimSpace(attr), func(t *testing.T) {
			source := `public struct Bytes {
  ` + attr + `public subscript(index: Swift.Int) -> Swift.UInt8 {
    get {
      let byte: Swift.UInt8 = 7
      return byte
    }
    set(newValue) {
      consume(newValue)
    }
  }
  public func next() -> Swift.Int
}
`
			f, err := Parse(strings.NewReader(source), "m")
			if err != nil {
				t.Fatal(err)
			}
			subs, next := 0, 0
			for _, d := range f.Decls {
				switch d.Kind {
				case KindSubscript:
					subs++
					if d.ParentType != "Bytes" || len(d.Params) != 1 || d.Params[0].Type != "Swift.Int" || len(d.Results) != 1 || d.Results[0] != "Swift.UInt8" || strings.Join(d.Accessors, ",") != "get,set" {
						t.Errorf("subscript lost its declaration: %+v", d)
					}
				case KindFunc:
					if d.Name == "next" {
						next++
						if len(d.Attributes) != 0 {
							t.Errorf("subscript attributes leaked to next: %v", d.Attributes)
						}
					} else {
						t.Errorf("accessor body became a function: %+v", d)
					}
				case KindVar:
					t.Errorf("accessor local became a property: %+v", d)
				}
			}
			if subs != 1 || next != 1 {
				t.Fatalf("parsed %d subscripts, %d next methods; want one each", subs, next)
			}
		})
	}
}
