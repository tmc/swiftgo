package swiftinterface

import (
	"strings"
	"testing"
)

// t3SubscriptInterface is the shape a .swiftinterface prints for a subscript,
// copied from what swiftc emitted for internal/fixture/fixture.swift: the
// keyword, the index list, the arrow and the value, then one accessor per line
// inside the braces.
//
// The coroutine declaration is the one that matters. Its braces hold _read and
// _modify and no get or set, and that is the whole of the evidence: the export
// table cannot answer the question, because swiftc emits working ordinary
// getter and setter thunks around a coroutine-only subscript. See
// TestT3CoroutineSubscriptIsNotRefusedByItsSymbols in swiftgen.
const t3SubscriptInterface = `// swift-interface-format-version: 1.0
// swift-compiler-version: Apple Swift version 6.3.3
// swift-module-flags: -target arm64-apple-macosx26.0 -enable-library-evolution -module-name m
import Swift
public struct Ordinary {
  public var base: Swift.Int
  public init(base: Swift.Int)
  public subscript(i: Swift.Int) -> Swift.Int {
    get
    set
  }
  public subscript(at i: Swift.Int) -> Swift.Int {
    get
    set
  }
  public subscript(i: Swift.Int, j: Swift.Int) -> Swift.Int {
    get
    set
  }
}
public struct Coro {
  public var storage: Swift.Int
  public subscript(i: Swift.Int) -> Swift.Int {
    _read
    _modify
  }
}
public struct Variadic {
  public subscript(xs: Swift.Int...) -> Swift.Int {
    get
  }
}
public struct Gen<T> {
  public subscript(i: Swift.Int) -> T {
    get
  }
}
public class Open {
  public subscript(i: Swift.Int) -> Swift.Int {
    get
    set
  }
}
`

// TestT3SubscriptsAreParsed is the hole T3 closed first.
//
// Before this, "subscript" named no keyword the declaration scan read: the
// declaration and every accessor line inside its braces were swallowed, so a
// public subscript produced no Decl at all. An invisible declaration is neither
// accepted nor refused — it cannot be counted, cannot be named in a refusal and
// cannot be disclosed.
//
// The accessor lists are asserted here as well as the shapes, because they are
// what the coroutine refusal rests on, and because the swallowed lines used to
// be at risk of landing on the preceding property instead.
func TestT3SubscriptsAreParsed(t *testing.T) {
	f, err := Parse(strings.NewReader(t3SubscriptInterface), "m")
	if err != nil {
		t.Fatal(err)
	}
	var subs []Decl
	for _, d := range f.Decls {
		if d.Kind == KindSubscript {
			subs = append(subs, d)
		}
	}
	want := []struct {
		parent    string
		labels    []string
		indices   []string
		value     string
		accessors []string
	}{
		{"Ordinary", []string{""}, []string{"Swift.Int"}, "Swift.Int", []string{"get", "set"}},
		{"Ordinary", []string{"at"}, []string{"Swift.Int"}, "Swift.Int", []string{"get", "set"}},
		{"Ordinary", []string{"", ""}, []string{"Swift.Int", "Swift.Int"}, "Swift.Int", []string{"get", "set"}},
		{"Coro", []string{""}, []string{"Swift.Int"}, "Swift.Int", []string{"_read", "_modify"}},
		{"Variadic", []string{""}, []string{"Swift.Int..."}, "Swift.Int", []string{"get"}},
		{"Gen", []string{""}, []string{"Swift.Int"}, "T", []string{"get"}},
		{"Open", []string{""}, []string{"Swift.Int"}, "Swift.Int", []string{"get", "set"}},
	}
	if len(subs) != len(want) {
		t.Fatalf("parsed %d subscripts, want %d", len(subs), len(want))
	}
	for i, w := range want {
		d := subs[i]
		if d.ParentType != w.parent {
			t.Errorf("subscript %d parent = %q, want %q", i, d.ParentType, w.parent)
		}
		if d.Name != "" {
			t.Errorf("subscript %d has name %q; a subscript has none", i, d.Name)
		}
		if len(d.Params) != len(w.indices) {
			t.Fatalf("subscript %d has %d indices, want %d", i, len(d.Params), len(w.indices))
		}
		for j, p := range d.Params {
			if p.Type != w.indices[j] {
				t.Errorf("subscript %d index %d type = %q, want %q", i, j, p.Type, w.indices[j])
			}
			if p.Label != w.labels[j] {
				t.Errorf("subscript %d index %d label = %q, want %q", i, j, p.Label, w.labels[j])
			}
		}
		if len(d.Results) != 1 || d.Results[0] != w.value {
			t.Errorf("subscript %d value = %v, want %q", i, d.Results, w.value)
		}
		if strings.Join(d.Accessors, ",") != strings.Join(w.accessors, ",") {
			t.Errorf("subscript %d accessors = %v, want %v", i, d.Accessors, w.accessors)
		}
	}

	// The accessor lines belong to the subscript, not to the property above
	// it. A stored property with no braces of its own must come out with an
	// empty accessor list.
	for _, d := range f.Decls {
		if d.Kind == KindVar && len(d.Accessors) != 0 {
			t.Errorf("%s.%s picked up accessors %v from a subscript's block", d.ParentType, d.Name, d.Accessors)
		}
	}
}

// TestT3SubscriptsAreClassified is the coroutine gate.
//
// Every row's verdict is a different blocker, and the coroutine row is driven
// by the interface's own accessor lines and by nothing else: Decl.Accessors
// holds _read and _modify and holds no get or set, so there is no ordinary
// accessor declared to bind. No name is matched, no symbol is consulted, and
// the export table would give the opposite answer.
func TestT3SubscriptsAreClassified(t *testing.T) {
	f, err := Parse(strings.NewReader(t3SubscriptInterface), "m")
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		parent  string
		verdict Verdict
		reason  string
	}{
		{"Ordinary", VerdictSubscript, "subscript; its accessors are mangled and called, but no receiver is obtained"},
		{"Ordinary", VerdictSubscript, "subscript; its accessors are mangled and called, but no receiver is obtained"},
		{"Ordinary", VerdictSubscript, "subscript; its accessors are mangled and called, but no receiver is obtained"},
		{"Coro", VerdictAccessorCoroutine, "coroutine accessor _read; the yield-once convention is unmeasured"},
		{"Variadic", VerdictSubscript, "variadic subscript index; the callee takes one Array, not a word per index"},
		{"Gen", VerdictSubscript, "subscript of a generic type; the nominal's metadata is a hidden argument that is not supplied"},
		{"Open", VerdictSubscript, "non-final class subscript; only the dispatch thunk is exported"},
	}
	var i int
	for _, d := range f.Decls {
		if d.Kind != KindSubscript {
			continue
		}
		if i >= len(want) {
			t.Fatalf("more subscripts than expectations")
		}
		w := want[i]
		i++
		Classify(&d, 0)
		if d.ParentType != w.parent {
			t.Errorf("subscript %d parent = %q, want %q", i-1, d.ParentType, w.parent)
		}
		if d.Verdict != w.verdict {
			t.Errorf("%s subscript verdict = %q, want %q (reason %q)", w.parent, d.Verdict, w.verdict, d.Reason)
		}
		if d.Reason != w.reason {
			t.Errorf("%s subscript reason = %q, want %q", w.parent, d.Reason, w.reason)
		}
	}
	if i != len(want) {
		t.Fatalf("classified %d subscripts, want %d", i, len(want))
	}
}

// TestT3KeyPathReasonsAreSeparate holds the three key path refusals apart.
//
// They are three different blockers and the ledger must say so. Every spelling
// below is one a declaration of internal/fixture/fixture.swift produces; the
// spellings are asserted here so the mapping is checked without building the
// fixture.
func TestT3KeyPathReasonsAreSeparate(t *testing.T) {
	cases := []struct {
		typ  string
		role string
		want string
	}{
		{"Swift.KeyPath<swiftfixture.AccS1, Swift.Int>", "parameter",
			"key path parameter; the value is a runtime-built class instance no binding constructs"},
		{"Swift.WritableKeyPath<swiftfixture.AccS5, Swift.Int>", "result",
			"key path result; the value is a runtime-built class instance no binding constructs"},
		{"Swift.PartialKeyPath<swiftfixture.AccS1>", "parameter",
			"erased key path parameter; the root and value types are not in the type"},
		{"Swift.AnyKeyPath", "parameter",
			"erased key path parameter; the root and value types are not in the type"},
		{"Swift.ReferenceWritableKeyPath<swiftfixture.T3xBox, Swift.Int>", "parameter",
			"reference-writable key path parameter; the class-root setter is unmeasured"},
	}
	for _, tc := range cases {
		t.Run(tc.typ, func(t *testing.T) {
			if !isKeyPath(tc.typ) {
				t.Fatalf("%q does not read as a key path", tc.typ)
			}
			if got := keyPathReason(tc.typ, tc.role); got != tc.want {
				t.Errorf("reason = %q, want %q", got, tc.want)
			}
		})
	}
}
