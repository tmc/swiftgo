//go:build darwin

package swiftgen

import (
	"sort"
	"strings"
	"testing"
)

// TestK8OwnedValueBindsItsGetters pins the K8 mechanism on the fixture:
// OvxReport has no public initializer, so it is an OwnedValue rather than a
// receiver, and its scalar and String getters are bound as getter-only
// methods on that value. Each getter's identity moves from the blanket
// accessor refusal to the accepted set, and nothing about the type gains a
// setter.
func TestK8OwnedValueBindsItsGetters(t *testing.T) {
	res, _ := generate(t)

	var owned *OwnedValue
	for i := range res.OwnedValues {
		if res.OwnedValues[i].TypeName == "OvxReport" {
			owned = &res.OwnedValues[i]
		}
	}
	if owned == nil {
		t.Fatalf("OvxReport is not an owned value; owned values are %v", ownedTypeNames(res))
	}
	for _, r := range res.Receivers {
		if r.TypeName == "OvxReport" {
			t.Fatalf("OvxReport has no public init and must not be a receiver binding")
		}
	}

	var got []string
	for _, p := range owned.Properties {
		got = append(got, p.Name+":"+p.Type)
		if p.HasSetter || p.Setter != "" {
			t.Errorf("owned value property %s carries a setter %q; K8 binds getters only", p.Name, p.Setter)
		}
		if p.Getter == "" || p.GetterPlan.Symbol == "" {
			t.Errorf("owned value property %s has no getter symbol", p.Name)
		}
	}
	want := []string{"label:string", "odd:bool", "scaled:float64", "total:int"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("OvxReport properties = %v, want %v", got, want)
	}

	accepted := map[string]bool{}
	for _, a := range res.Accepted {
		accepted[a.Identity] = true
	}
	for _, name := range []string{"total", "label", "odd", "scaled"} {
		id := "swiftfixture.OvxReport." + name + ".getter"
		if !accepted[id] {
			t.Errorf("%s is not in the accepted set", id)
		}
	}
	for _, r := range res.Refused {
		if strings.HasPrefix(r.Identity, "swiftfixture.OvxReport.") {
			t.Errorf("%s is refused: %s", r.Identity, r.Reason)
		}
	}
	t.Logf("OvxReport: owned value with getters %v", got)
}

func ownedTypeNames(res *Result) []string {
	var names []string
	for _, v := range res.OwnedValues {
		names = append(names, v.TypeName)
	}
	sort.Strings(names)
	return names
}
