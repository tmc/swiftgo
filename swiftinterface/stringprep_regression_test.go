package swiftinterface

import (
	"strings"
	"testing"
)

func TestParseInlineNeverEscapingStringFunctions(t *testing.T) {
	f, err := Parse(strings.NewReader(`@inline(never) public func installA(_ f: @escaping () -> Swift.String)
@inline(never) public func readA() -> Swift.String
@inline(never) public func clearA()
`), "stringprep")
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Decls) != 3 {
		t.Fatalf("decls=%d, want 3", len(f.Decls))
	}
	for i, want := range []string{"installA", "readA", "clearA"} {
		if got := f.Decls[i].Name; got != want {
			t.Errorf("decl %d name=%q, want %q; decl=%+v", i, got, want, f.Decls[i])
		}
	}
}
