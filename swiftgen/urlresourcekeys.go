package swiftgen

import (
	"bytes"
	"fmt"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
)

const urlResourceKeySet = "Swift.Set<Foundation.URLResourceKey>"

// urlResourceValuesMethodBinding admits the measured throwing lookup. The key
// is a Clang-imported NSString newtype, absent from Foundation.swiftinterface;
// its So...a mangling is pinned by the native fixture rather than guessed from
// a Swift nominal declaration that does not exist.
func (g *Generator) urlResourceValuesMethodBinding(d *swiftinterface.Decl, gr *receiverGroup, goName string) (MethodBinding, bool) {
	if g.Module != "Foundation" || g.manglingModuleOf(d) != "Foundation" ||
		gr.name != "URL" || d.ParentType != "URL" || d.Kind != swiftinterface.KindFunc ||
		d.IsStatic || d.IsMutating || d.IsAsync || !d.IsThrows {
		return MethodBinding{}, false
	}
	if len(d.Params) != 1 || d.Params[0].Type != urlResourceKeySet ||
		d.Params[0].Label != "forKeys" || d.Params[0].InOut ||
		paramOwnershipReason(0, d.Params[0]) != "" ||
		len(d.Results) != 1 || d.Results[0] != "Foundation.URLResourceValues" {
		return MethodBinding{}, false
	}
	if available, _ := d.MacOSAvailability(g.MinimumMacOS); !available {
		return MethodBinding{}, false
	}
	var symbol string
	switch d.Name {
	case "resourceValues":
		symbol = "$s10Foundation3URLV14resourceValues7forKeysAA011URLResourceD0VShySo16NSURLResourceKeyaG_tKF"
	case "promisedItemResourceValues":
		// The same shape, read from the SDK's Foundation.tbd: the
		// word substitution for URLResourceValues moves from D to F
		// because the longer method name puts more words ahead of it.
		symbol = "$s10Foundation3URLV26promisedItemResourceValues7forKeysAA011URLResourceF0VShySo16NSURLResourceKeyaG_tKF"
	default:
		return MethodBinding{}, false
	}
	owned, ok := g.ownedValueFor("Foundation.URLResourceValues")
	if !ok || g.Probe(symbol) != nil {
		return MethodBinding{}, false
	}
	return MethodBinding{
		GoName: goName, SwiftName: d.Name, Symbol: symbol,
		Params: []string{"[]string"}, Labels: []string{"forKeys"},
		Result: "*" + owned.GoName, Throws: true, URLResourceKeys: true,
		ManglingModule: "Foundation", ValueResult: owned.TypeName,
		ValueResultGo: owned.GoName, OwnedValue: owned,
		Plan: swiftcall.Plan{
			Symbol: symbol, Self: swiftcall.SelfPointer, Throws: true,
			IndirectResult: true, Args: valueChainPlacements([]string{"[]string"}),
		},
	}, true
}

func (g *Generator) emitURLResourceValuesMethod(b *bytes.Buffer, receiver ReceiverBinding, method MethodBinding, self string) {
	fmt.Fprintf(b, "// %s reads raw resource keys. The caller owns the result and must Close it.\n", method.GoName)
	b.WriteString("// Unknown keys are passed through to Foundation.\n")
	fmt.Fprintf(b, "func (v *%s) %s(keys []string) (*%s, error) {\n", receiver.GoName, method.GoName, method.ValueResultGo)
	b.WriteString("\tif err := v.check(nil); err != nil { return nil, err }\n")
	fmt.Fprintf(b, "\tvar out *%s\n", method.ValueResultGo)
	b.WriteString("\terr := swiftruntime.WithAutoreleasePool(func() error {\n")
	b.WriteString("\tset, err := swifthashed.NewURLResourceKeySet(keys)\n\tif err != nil { return err }\n\tdefer set.Close()\n")
	out := method.ValueResultGo
	fmt.Fprintf(b, "\tmeta, err := %s.Execute(v.lib.%s, 0, 0, nil)\n", planVar("OwnedMetadata"+out), symbolVar("OwnedMetadata"+out))
	b.WriteString("\tif err != nil { return err }\n\ttyp, err := v.lib.runtime.TypeFromPointer(meta.R1)\n\tif err != nil { return err }\n\tvalue, err := swiftruntime.NewManagedValue(typ)\n\tif err != nil { return err }\n")
	fmt.Fprintf(b, "\tresult, err := %s.Execute(v.lib.%s, %s, uintptr(value.Pointer()), []swiftcall.Arg{swiftcall.Int(set.Word())})\n", planVar(receiver.GoName+method.GoName), symbolVar(receiver.GoName+method.GoName), self)
	b.WriteString("\truntime.KeepAlive(v)\n\tif err != nil { value.Discard(); return err }\n\tif result.Err != 0 {\n\t\tvalue.Discard()\n\t\tthrown := swiftruntime.ExtractError(result.Err)\n\t\tv.lib.runtime.ErrorRelease(result.Err)\n\t\treturn thrown\n\t}\n\tvalue.SetInitialized()\n")
	fmt.Fprintf(b, "\tout = &%s{lib:v.lib, gen:v.lib.gen, value:value}\n\treturn nil\n\t})\n\treturn out, err\n}\n\n", out)
}
