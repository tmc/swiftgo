//go:build darwin

package swiftmangle

import (
	"testing"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/internal/fixture"
)

// TestModuleBoundGeneric pins the bound form of a generic type declared outside
// the standard library, nested two levels inside non-generic types. Every want
// is read from Foundation.tbd and each is asked of the shipped image; the
// initializer row repeats the bound type with a different argument, so it also
// pins that the unbound declaration and the bound type are separate entities.
func TestModuleBoundGeneric(t *testing.T) {
	const image = "/System/Library/Frameworks/Foundation.framework/Foundation"
	kinds := map[string]Nominal{
		"Foundation.URL":                                      Struct,
		"Foundation.URL.ParseStrategy":                        Struct,
		"Foundation.URL.ParseStrategy.ComponentParseStrategy": Enum,
	}
	const (
		str = "Foundation.URL.ParseStrategy.ComponentParseStrategy<Swift.String>"
		num = "Foundation.URL.ParseStrategy.ComponentParseStrategy<Swift.Int>"
	)
	builder := func(name, param string) Func {
		return Func{Module: "Foundation", Nominal: "URL.ParseStrategy", NominalKind: Struct, Name: name,
			Params: []string{param}, Result: "Foundation.URL.ParseStrategy", TypeKinds: kinds}
	}
	tests := []struct {
		name string
		fn   Func
		want string
	}{
		{"scheme", builder("scheme", str), "$s10Foundation3URLV13ParseStrategyV6schemeyA2E09ComponentcD0Oy__SSGF"},
		{"user", builder("user", str), "$s10Foundation3URLV13ParseStrategyV4useryA2E09ComponentcD0Oy__SSGF"},
		{"password", builder("password", str), "$s10Foundation3URLV13ParseStrategyV8passwordyA2E09ComponentcD0Oy__SSGF"},
		{"host", builder("host", str), "$s10Foundation3URLV13ParseStrategyV4hostyA2E09ComponentcD0Oy__SSGF"},
		{"port", builder("port", num), "$s10Foundation3URLV13ParseStrategyV4portyA2E09ComponentcD0Oy__SiGF"},
		{"path", builder("path", str), "$s10Foundation3URLV13ParseStrategyV4pathyA2E09ComponentcD0Oy__SSGF"},
		{"query", builder("query", str), "$s10Foundation3URLV13ParseStrategyV5queryyA2E09ComponentcD0Oy__SSGF"},
		{"fragment", builder("fragment", str), "$s10Foundation3URLV13ParseStrategyV8fragmentyA2E09ComponentcD0Oy__SSGF"},
	}
	var got []string
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sym, err := MangleFunc(tt.fn)
			if err != nil {
				t.Fatalf("MangleFunc: %v", err)
			}
			if sym != tt.want {
				t.Fatalf("MangleFunc = %s, want %s", sym, tt.want)
			}
			got = append(got, sym)
		})
	}
	t.Run("init", func(t *testing.T) {
		sym, err := MangleInitializer(Init{Module: "Foundation", Nominal: "URL.ParseStrategy", NominalKind: Struct,
			Labels: []string{"scheme", "user", "password", "host", "port", "path", "query", "fragment"},
			Params: []string{str, str, str, str, num, str, str, str}, TypeKinds: kinds})
		if err != nil {
			t.Fatalf("MangleInitializer: %v", err)
		}
		const want = "$s10Foundation3URLV13ParseStrategyV6scheme4user8password4host4port4path5query8fragmentA2E09ComponentcD0Oy__SSG_A3pOy__SiGA3PtcfC"
		if sym != want {
			t.Fatalf("MangleInitializer = %s, want %s", sym, want)
		}
		got = append(got, sym)
	})
	// The runtime's name for the bound type, which the demangler and
	// swift_getTypeByMangledNameInContext both accept (measured with
	// swift-demangle and in swiftruntime's TestEnumCaseTagRoundTrip).
	for spelling, want := range map[string]string{
		str: "10Foundation3URLV13ParseStrategyV09ComponentcD0Oy__SSG",
		num: "10Foundation3URLV13ParseStrategyV09ComponentcD0Oy__SiG",
	} {
		got, err := MangleTypeName(spelling, kinds)
		if err != nil || got != want {
			t.Errorf("MangleTypeName(%s) = %q, %v; want %q", spelling, got, err, want)
		}
	}
	// Foundation lives only in the shared cache, so there is no file to
	// stat; dlopen resolves the path there.
	h, err := dl.Dlopen(image, dl.RTLD_LAZY)
	if err != nil {
		fixture.Foreign(t, "%s did not open on this host: %v", image, err)
	}
	defer dl.Dlclose(h)
	for _, sym := range got {
		if _, err := dl.Dlsym(h, sym); err != nil {
			t.Errorf("dlsym %s: %v", sym, err)
		}
	}
}
