package swiftobjc

import (
	"strings"
	"testing"
)

// FuzzSelectorAndNames fuzzes platform-independent Objective-C name derivation
// and Method.Encoding validation on arbitrary strings, empty labels, Unicode,
// embedded NULs, colons, and out-of-range argument counts.
func FuzzSelectorAndNames(f *testing.F) {
	f.Add("objcPing", "", "", "", 1, true)
	f.Add("d2bxAdd", "to", "by", "", 2, true)
	f.Add("", "", "", "", 0, false)
	f.Add("foo\x00bar", "a\x00b", "c", "", 2, true)
	f.Add("foo:bar", "a:b", "c:d", "", 1, false)
	f.Add("unicode", "über", "日本語", "🚀", 3, true)
	f.Add("invalid", "\xff\xfe", "\x80", "", -1, false)
	f.Add("many", "a", "b", "c", 7, true)
	f.Add("zero", "", "second", "", 2, false)
	f.Add("turkish", "i", "ı", "İ", 3, true)

	f.Fuzz(func(t *testing.T, base, l0, l1, l2 string, argc int, result bool) {
		// SwiftClassName and ObjCProtocolName must never panic and must keep
		// their structural framing.
		cls := SwiftClassName(base, l0)
		if !strings.HasPrefix(cls, "_TtC") {
			t.Fatalf("SwiftClassName(%q, %q) = %q, missing _TtC prefix", base, l0, cls)
		}
		proto := ObjCProtocolName(base, l0)
		if !strings.HasPrefix(proto, "_TtP") || !strings.HasSuffix(proto, "_") {
			t.Fatalf("ObjCProtocolName(%q, %q) = %q, bad framing", base, l0, proto)
		}

		// Test SelectorName across 0, 1, 2, and 3 labels.
		labelSets := [][]string{
			nil,
			{l0},
			{l0, l1},
			{l0, l1, l2},
		}
		for _, labels := range labelSets {
			sel, err := SelectorName(base, labels)
			if err != nil {
				continue
			}
			// A valid derived selector must be non-empty, contain no NUL bytes,
			// and carry exactly one colon per argument label.
			if sel == "" {
				t.Fatalf("SelectorName(%q, %q) returned empty selector without error", base, labels)
			}
			if strings.ContainsRune(sel, 0) {
				t.Fatalf("SelectorName(%q, %q) = %q contains NUL byte", base, labels, sel)
			}
			if got := strings.Count(sel, ":"); got != len(labels) {
				t.Fatalf("SelectorName(%q, %q) = %q has %d colons, want %d", base, labels, sel, got, len(labels))
			}

			// A valid selector with matching Args in [0..maxArgs] must encode cleanly.
			if len(labels) <= maxArgs {
				enc, err := (Method{Selector: sel, Args: len(labels), Result: result}).Encoding()
				if err != nil {
					t.Fatalf("Method{Selector: %q, Args: %d}.Encoding() failed: %v", sel, len(labels), err)
				}
				if !strings.Contains(enc, "@0:8") {
					t.Fatalf("Encoding(%q) = %q missing @0:8", sel, enc)
				}
			}
		}

		// Fuzz Method.Encoding directly with arbitrary selector and argc.
		enc, err := (Method{Selector: base, Args: argc, Result: result}).Encoding()
		if err == nil {
			if base == "" {
				t.Fatalf("Method{Selector: \"\", Args: %d}.Encoding() succeeded (%q), want error", argc, enc)
			}
			if strings.ContainsRune(base, 0) {
				t.Fatalf("Method{Selector: %q, Args: %d}.Encoding() accepted NUL byte", base, argc)
			}
			if argc < 0 || argc > maxArgs {
				t.Fatalf("Method.Encoding accepted out-of-range Args=%d", argc)
			}
			if strings.Count(base, ":") != argc {
				t.Fatalf("Method.Encoding accepted colon mismatch: sel=%q argc=%d", base, argc)
			}
		}
	})
}
