package swiftinterface

import (
	"reflect"
	"strings"
	"testing"
)

// Every clause below is copied out of an interface in the macOS 27.0 SDK. The
// parser is written against what swiftc prints, so the cases are quoted rather
// than invented: a message argument really does contain a comma, a colon, and
// a parenthesised selector.
func TestReadAvailability(t *testing.T) {
	tests := []struct {
		name string
		line string
		want []Availability
	}{
		{
			name: "short form",
			line: "@available(iOS 13.0, macOS 10.15, watchOS 6.0, tvOS 13.0, macCatalyst 13.0, *)",
			want: []Availability{
				{Platform: "iOS", Introduced: "13.0"},
				{Platform: "macOS", Introduced: "10.15"},
				{Platform: "watchOS", Introduced: "6.0"},
				{Platform: "tvOS", Introduced: "13.0"},
				{Platform: "macCatalyst", Introduced: "13.0"},
			},
		},
		{
			name: "one platform",
			line: "@available(macOS 26.0, *)",
			want: []Availability{{Platform: "macOS", Introduced: "26.0"}},
		},
		{
			name: "unavailable everywhere",
			line: "@available(*, unavailable)",
			want: []Availability{{Platform: "*", Unavailable: true}},
		},
		{
			name: "unavailable on one platform",
			line: "@available(macOS, unavailable)",
			want: []Availability{{Platform: "macOS", Unavailable: true}},
		},
		{
			name: "deprecated with a message holding punctuation",
			line: `@available(macOS, deprecated: 100000.0, message: "Use .dataPointer and withExtendedLifetime instead")`,
			want: []Availability{{Platform: "macOS", Deprecated: "100000.0"}},
		},
		{
			name: "message holding a selector in parentheses",
			line: `@available(*, deprecated, message: "Use withMultiArray(for:) instead")`,
			want: []Availability{{Platform: "*", Deprecated: "*"}},
		},
		{
			name: "introduced and obsoleted",
			line: "@available(macOS, introduced: 10.15, obsoleted: 26.0)",
			want: []Availability{{Platform: "macOS", Introduced: "10.15", Obsoleted: "26.0"}},
		},
		{
			name: "swift version",
			line: "@available(swift 5.0)",
			want: []Availability{{Platform: "swift", Introduced: "5.0"}},
		},
		{
			name: "no clause",
			line: "@objc @_transparent public func f()",
			want: nil,
		},
		{
			name: "an attribute that merely starts the same way",
			line: "@availableSomethingElse public func f()",
			want: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := readAvailability(tt.line); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("readAvailability(%s) =\n%+v\nwant\n%+v", tt.line, got, tt.want)
			}
		})
	}
}

// TestAvailabilityIsAttachedToTheDeclaration pins that a clause printed on its
// own line reaches the declaration below it, and does not leak to the next one.
func TestAvailabilityIsAttachedToTheDeclaration(t *testing.T) {
	src := `@available(macOS 26.0, *)
public func recent() -> Swift.Int
public func always() -> Swift.Int
`
	f, err := Parse(strings.NewReader(src), "M")
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Decls) != 2 {
		t.Fatalf("parsed %d declarations, want 2", len(f.Decls))
	}
	if got := f.Decls[0].Availability; !reflect.DeepEqual(got, []Availability{{Platform: "macOS", Introduced: "26.0"}}) {
		t.Errorf("recent: availability = %+v", got)
	}
	if got := f.Decls[1].Availability; got != nil {
		t.Errorf("always: availability = %+v, want none", got)
	}
}

func TestMacOSAvailability(t *testing.T) {
	const target = "26.0"
	tests := []struct {
		name  string
		line  string
		ok    bool
		wants string
	}{
		{"no clause", "public func f()", true, ""},
		{"introduced earlier", "@available(macOS 10.15, *) public func f()", true, ""},
		{"introduced at the target", "@available(macOS 26.0, *) public func f()", true, ""},
		{"introduced later", "@available(macOS 27.0, *) public func f()", false,
			"introduced in macOS 27.0; the target is macOS 26.0"},
		{"introduced later, minor version", "@available(macOS 26.1, *) public func f()", false,
			"introduced in macOS 26.1; the target is macOS 26.0"},
		{"other platforms only", "@available(iOS 27.0, watchOS 27.0, *) public func f()", true, ""},
		{"unavailable on macOS", "@available(macOS, unavailable) public func f()", false,
			"unavailable on macOS"},
		{"unavailable everywhere", "@available(*, unavailable) public func f()", false,
			"unavailable on every platform"},
		{"obsoleted before the target", "@available(macOS, introduced: 10.15, obsoleted: 13.0) public func f()", false,
			"obsoleted in macOS 13.0; the target is macOS 26.0"},
		{"obsoleted after the target", "@available(macOS, introduced: 10.15, obsoleted: 27.0) public func f()", true, ""},
		{"deprecated is still callable", `@available(macOS, deprecated: 13.0, message: "no") public func f()`, true, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, err := Parse(strings.NewReader(tt.line+"\n"), "M")
			if err != nil {
				t.Fatal(err)
			}
			if len(f.Decls) != 1 {
				t.Fatalf("parsed %d declarations, want 1", len(f.Decls))
			}
			ok, reason := f.Decls[0].MacOSAvailability(target)
			if ok != tt.ok {
				t.Fatalf("MacOSAvailability = %v, %q; want ok = %v", ok, reason, tt.ok)
			}
			if reason != tt.wants {
				t.Errorf("reason = %q, want %q", reason, tt.wants)
			}
		})
	}
}

func TestCompareVersions(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"26.0", "26.0", 0},
		{"26", "26.0", 0},
		{"26.1", "26.0", 1},
		{"10.15", "26.0", -1},
		{"100000.0", "26.0", 1},
		{"26.0.1", "26.0", 1},
	}
	for _, tt := range tests {
		if got := compareVersions(tt.a, tt.b); got != tt.want {
			t.Errorf("compareVersions(%q, %q) = %d, want %d", tt.a, tt.b, got, tt.want)
		}
	}
}

// TestF1EnclosingAvailabilityIsInherited is the parser half of F0's first
// recorded defect: an extension header's @available clause governs every member
// of the block, and a member that writes none of its own used to read as
// available everywhere.
//
// The two controls are what keep the fix from being "refuse everything in an
// extension": the member of the unclaused extension must stay available at
// every target, and a member with its own stricter clause must be governed by
// both — the block's and its own — because neither is derivable from the other.
func TestF1EnclosingAvailabilityIsInherited(t *testing.T) {
	const src = `public struct Host {}
@available(macOS 26.0, *)
extension M::Host {
  public static var fromTheHeader: Swift.Int {
    get
  }
  @available(macOS 27.0, *)
  public static var stricterOfItsOwn: Swift.Int {
    get
  }
}
extension M::Host {
  public static var unclaused: Swift.Int {
    get
  }
}
@available(macOS 26.0, *)
public struct Gated {
  public static var fromTheNominal: Swift.Int {
    get
  }
}
`
	f, err := Parse(strings.NewReader(src), "M")
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]*Decl{}
	for i := range f.Decls {
		byName[f.Decls[i].Name] = &f.Decls[i]
	}
	for _, tt := range []struct {
		name   string
		target string
		ok     bool
		why    string
	}{
		{"fromTheHeader", "15.0", false, "introduced in macOS 26.0; the target is macOS 15.0"},
		{"fromTheHeader", "26.0", true, ""},
		{"stricterOfItsOwn", "26.0", false, "introduced in macOS 27.0; the target is macOS 26.0"},
		{"stricterOfItsOwn", "27.0", true, ""},
		{"unclaused", "15.0", true, ""},
		{"fromTheNominal", "15.0", false, "introduced in macOS 26.0; the target is macOS 15.0"},
		{"fromTheNominal", "26.0", true, ""},
	} {
		d, found := byName[tt.name]
		if !found {
			t.Fatalf("no declaration named %q in %d parsed", tt.name, len(f.Decls))
		}
		ok, why := d.MacOSAvailability(tt.target)
		if ok != tt.ok {
			t.Errorf("%s at macOS %s: available = %v (%q), want %v", tt.name, tt.target, ok, why, tt.ok)
			continue
		}
		if !ok && why != tt.why {
			t.Errorf("%s at macOS %s: reason %q, want %q", tt.name, tt.target, why, tt.why)
		}
	}
}
