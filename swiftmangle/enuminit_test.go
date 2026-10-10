package swiftmangle

import "testing"

func TestNestedEnumFailableInitializer(t *testing.T) {
	got, err := MangleInitializer(Init{Module: "Foundation", Nominal: "URL.FormatStyle.Component", NominalKind: Enum, Labels: []string{"rawValue"}, Params: []string{"Swift.Int"}, Failable: true, TypeKinds: map[string]Nominal{"Foundation.URL": Struct, "Foundation.URL.FormatStyle": Struct, "Foundation.URL.FormatStyle.Component": Enum}})
	if err != nil {
		t.Fatal(err)
	}
	const want = "$s10Foundation3URLV11FormatStyleV9ComponentO8rawValueAGSgSi_tcfC"
	if got != want {
		t.Fatalf("got %s want %s", got, want)
	}
}
