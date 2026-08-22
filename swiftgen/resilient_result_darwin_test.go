//go:build darwin

package swiftgen

import (
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
)

func TestResilientResultsOwnRuntimeSizedStorage(t *testing.T) {
	res, _ := generate(t)
	want := map[string]string{
		"MakeResilientLargeStruct": "ResilientLargeStruct",
		"MakeNonTrivialValue":      "NonTrivialValue",
	}
	for _, bind := range res.Bound {
		typeName, ok := want[bind.GoName]
		if !ok {
			continue
		}
		delete(want, bind.GoName)
		if !bind.Plan.IndirectResult || bind.Plan.Result.Kind != swiftcall.ResultNone {
			t.Errorf("%s plan = indirect %t, result %v; want x8 and no result register", bind.GoName, bind.Plan.IndirectResult, bind.Plan.Result.Kind)
		}
		if bind.ValueResult != typeName || bind.OwnedValue.Metadata == "" {
			t.Errorf("%s owned result = %q, metadata %q; want %q and metadata", bind.GoName, bind.ValueResult, bind.OwnedValue.Metadata, typeName)
		}
	}
	if len(want) != 0 {
		t.Fatalf("resilient result bindings missing: %v", want)
	}
	src := string(res.Files["swiftfixture.gen.go"])
	for _, fragment := range []string{
		"func (lib *Handle) MakeResilientLargeStruct(",
		"func (lib *Handle) MakeNonTrivialValue(",
		"swiftruntime.NewManagedValue(typ)",
		"uintptr(value.Pointer())",
		"value.SetInitialized()",
	} {
		if !strings.Contains(src, fragment) {
			t.Errorf("generated binding lacks %q", fragment)
		}
	}
}
