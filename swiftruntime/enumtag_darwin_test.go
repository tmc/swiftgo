//go:build darwin

package swiftruntime_test

import (
	"testing"

	"github.com/tmc/swiftgo/swiftruntime"
)

// TestEnumCaseTagRoundTrip builds each empty case of a generic enum declared in
// Foundation by the path a binding takes -- the case number read from the WC
// symbol, injected by the enum's own witness -- and reads it back through
// getEnumTag. The payload case's number is pinned too, since the numbering
// (payload cases first) is what places defaultValue at 0 ahead of the two
// cases declared before it.
func TestEnumCaseTagRoundTrip(t *testing.T) {
	rt, err := swiftruntime.Open()
	if err != nil {
		t.Skipf("no Swift runtime: %v", err)
	}
	defer rt.Close()
	if err := rt.Load("/usr/lib/swift/libswiftFoundation.dylib"); err != nil {
		t.Skipf("no Foundation overlay: %v", err)
	}
	const prefix = "$s10Foundation3URLV13ParseStrategyV09ComponentcD0O"
	for _, arg := range []string{"SS", "Si"} {
		typ, err := rt.TypeByMangledName("10Foundation3URLV13ParseStrategyV09ComponentcD0Oy__" + arg + "G")
		if err != nil {
			t.Fatalf("ComponentParseStrategy<%s>: %v", arg, err)
		}
		cases := []struct {
			symbol string
			want   uint32
			empty  bool
		}{
			{prefix + "12defaultValueyAGy__xGxcAImSeRzSERzSHRzs8SendableRzlFWC", 0, false},
			{prefix + "8requiredyAGy__xGAImSeRzSERzSHRzs8SendableRzlFWC", 1, true},
			{prefix + "8optionalyAGy__xGAImSeRzSERzSHRzs8SendableRzlFWC", 2, true},
		}
		for _, c := range cases {
			addr, err := rt.Symbol(c.symbol)
			if err != nil {
				t.Fatal(err)
			}
			tag, err := swiftruntime.EnumCaseTag(addr)
			if err != nil {
				t.Fatalf("EnumCaseTag %s: %v", c.symbol, err)
			}
			if tag != c.want {
				t.Errorf("%s: case number %d, want %d", c.symbol, tag, c.want)
			}
			if !c.empty {
				continue
			}
			v, err := swiftruntime.NewManagedValue(typ)
			if err != nil {
				t.Fatal(err)
			}
			if err := typ.InjectEnumTag(v.Pointer(), tag); err != nil {
				t.Fatal(err)
			}
			v.SetInitialized()
			got, err := typ.EnumTag(v.Pointer())
			if err != nil {
				t.Fatal(err)
			}
			if got != tag {
				t.Errorf("%s<%s>: injected %d, read back %d", c.symbol, arg, tag, got)
			}
			if err := v.Destroy(); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := mustType(t, rt, "Si").EnumTag(nil); err == nil {
		t.Error("EnumTag on Int succeeded; want no enum witnesses")
	}
}

func mustType(t *testing.T, rt *swiftruntime.Runtime, mangled string) swiftruntime.Type {
	t.Helper()
	typ, err := rt.TypeByMangledName(mangled)
	if err != nil {
		t.Fatal(err)
	}
	return typ
}
