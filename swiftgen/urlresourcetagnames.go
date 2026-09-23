package swiftgen

import (
	"bytes"
	"fmt"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
)

const (
	urlResourceTagNamesGetter = "$s10Foundation17URLResourceValuesV8tagNamesSaySSGSgvg"
	urlResourceTagNamesSetter = "$s10Foundation17URLResourceValuesV8tagNamesSaySSGSgvs"
)

// urlResourceTagNamesProperty binds the one Optional<Array<String>> property
// selected for the URL family. The array word is nullable: zero is .none and
// a nonzero word is an owned Array<String> result. The setter consumes the
// owned array, so the generated helper builds it with String copy witnesses.
func (g *Generator) urlResourceTagNamesProperty(d *swiftinterface.Decl) (PropertyBinding, bool) {
	if g.Module != "Foundation" || g.manglingModuleOf(d) != "Foundation" ||
		d.Scope != swiftinterface.ScopeType || d.ParentType != "URLResourceValues" ||
		d.Kind != swiftinterface.KindVar || d.ParentKind != swiftinterface.KindStruct ||
		d.ParentFrozen || d.ParentGeneric || d.IsStatic || d.IsAsync || d.IsThrows ||
		len(d.Results) != 1 || d.Results[0] != "[Swift.String]?" ||
		len(d.Accessors) != 2 || !hasAccessor(d, "get") || !hasAccessor(d, "set") ||
		d.Name != "tagNames" {
		return PropertyBinding{}, false
	}
	if g.Probe(urlResourceTagNamesGetter) != nil || g.Probe(urlResourceTagNamesSetter) != nil {
		return PropertyBinding{}, false
	}
	if available, _ := d.MacOSAvailability(g.MinimumMacOS); !available {
		return PropertyBinding{}, false
	}
	array, ok := g.propertyArrayShape("[Swift.String]")
	if !ok {
		return PropertyBinding{}, false
	}
	return PropertyBinding{
		Identity: declIdentity(d), Name: d.Name, GoName: exportedName(d.Name),
		Type: "[]string", SwiftType: d.Results[0], Getter: urlResourceTagNamesGetter,
		Setter: urlResourceTagNamesSetter, HasSetter: true, IsComputed: true,
		resourceTagNames: true, arrayShape: array,
		GetterPlan: swiftcall.Plan{Symbol: urlResourceTagNamesGetter, Self: swiftcall.SelfPointer,
			Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0}},
		SetterPlan: swiftcall.Plan{Symbol: urlResourceTagNamesSetter, Self: swiftcall.SelfPointer,
			Args: []swiftcall.ArgSpec{{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1}}},
	}, true
}

func packageUsesResourceTagNames(res *Result) bool {
	for _, receiver := range res.Receivers {
		for _, property := range receiver.Properties {
			if property.resourceTagNames {
				return true
			}
		}
	}
	return false
}

func emitURLResourceTagNamesProperty(b *bytes.Buffer, receiver ReceiverBinding, p PropertyBinding, self string) {
	fmt.Fprintf(b, "// %s reads URLResourceValues.tagNames. A nil slice means Swift .none; an empty nonnil slice means .some([]).\n", p.GoName)
	fmt.Fprintf(b, "func (v *%s) %s() ([]string, error) {\n", receiver.GoName, p.GoName)
	b.WriteString("\tif err := v.check(nil); err != nil { return nil, err }\n")
	fmt.Fprintf(b, "\tresult, err := %s.Execute(v.lib.%s, %s, 0, nil)\n\truntime.KeepAlive(v)\n", planVar(receiver.GoName+p.GoName+"Getter"), symbolVar(receiver.GoName+p.GoName+"Getter"), self)
	b.WriteString("\tif err != nil { return nil, err }\n")
	fmt.Fprintf(b, "\treturn v.lib.readURLResourceTagNames(result.R1)\n}\n\n")
	fmt.Fprintf(b, "// Set%s copies values into Swift. A nil slice stores .none.\n", p.GoName)
	fmt.Fprintf(b, "func (v *%s) Set%s(values []string) error {\n", receiver.GoName, p.GoName)
	b.WriteString("\tif err := v.check(nil); err != nil { return err }\n")
	b.WriteString("\tvar array swiftarray.Value\n\tvar err error\n\tif values != nil { array, err = v.lib.makeURLResourceTagNames(values); if err != nil { return err } }\n")
	fmt.Fprintf(b, "\t_, err = %s.Execute(v.lib.%s, %s, 0, []swiftcall.Arg{swiftcall.Int(array.Word())})\n\truntime.KeepAlive(v)\n", planVar(receiver.GoName+p.GoName+"Setter"), symbolVar(receiver.GoName+p.GoName+"Setter"), self)
	b.WriteString("\tif err != nil { return errors.Join(err, array.Release()) }\n\treturn nil\n}\n\n")
}

func emitURLResourceTagNamesHelpers(b *bytes.Buffer) {
	b.WriteString(`
func (lib *Handle) makeURLResourceTagNames(values []string) (swiftarray.Value, error) {
 if err := lib.check(); err != nil { return swiftarray.Value{}, err }
 owned := make([]swiftstring.String, len(values))
 defer func() { for i := range owned { _ = owned[i].Release() } }()
 for i, value := range values {
  text, err := swiftstring.FromUTF8(value)
  if err != nil { return swiftarray.Value{}, err }
  owned[i] = text
 }
 array, err := lib.arrayBuilderString.Build(len(owned), func(p unsafe.Pointer) {
  for i, value := range owned { *(*swiftstring.String)(swiftarray.ElementPointer(p, i, lib.arrayBuilderString.Stride())) = value }
 })
 if err != nil { return swiftarray.Value{}, err }
 owned = nil
 return array, nil
}

func (lib *Handle) readURLResourceTagNames(word uintptr) ([]string, error) {
 if word == 0 { return nil, nil }
 array := lib.arrayBuilderString.Wrap(word)
 out, err := arrayReadString(array)
 if err != nil { return nil, errors.Join(err, array.Release()) }
 if err := array.Release(); err != nil { return nil, err }
 return out, nil
}

// swiftOptionalArrayString renders a [String]? the way Swift's print does:
// nil for a nil slice, which is .none, and Optional([...]) for any other.
func swiftOptionalArrayString(v []string) string {
 if v == nil { return "nil" }
 return "Optional(" + swiftArrayString(v) + ")"
}
`)
}
