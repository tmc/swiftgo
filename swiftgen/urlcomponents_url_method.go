package swiftgen

import (
	"bytes"
	"fmt"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
)

// urlComponentsURLMethod admits the URLComponents.url(relativeTo:) method:
// a resilient URLComponents receiver in x20, an @in_guaranteed Optional<URL>
// address in x0, and an @out Optional<URL> written through indirect-result
// pointer in x8.
func urlComponentsURLMethod(d *swiftinterface.Decl) bool {
	if d.Module != "Foundation" || d.ParentType != "URLComponents" ||
		d.Kind != swiftinterface.KindFunc || d.Scope == swiftinterface.ScopeExtension ||
		d.ParentKind != swiftinterface.KindStruct || d.ParentGeneric || d.ParentFrozen ||
		d.IsStatic || d.IsMutating || d.IsThrows || d.IsAsync || len(d.GenericParams) != 0 ||
		len(d.Params) != 1 || len(d.Results) != 1 {
		return false
	}
	p := d.Params[0]
	if p.Label != "relativeTo" || (p.Type != "Foundation.URL?" && p.Type != "URL?") ||
		p.InOut || p.Escaping || (p.Ownership != "" && p.Ownership != "__shared" && p.Ownership != "borrowing") {
		return false
	}
	if d.Results[0] != "Foundation.URL?" && d.Results[0] != "URL?" {
		return false
	}
	return d.Name == "url"
}

func (g *Generator) urlComponentsURLMethodBinding(d *swiftinterface.Decl, gr *receiverGroup, goName string) (MethodBinding, bool) {
	if !urlComponentsURLMethod(d) {
		return MethodBinding{}, false
	}
	symbol := "$s10Foundation13URLComponentsV3url10relativeToAA3URLVSgAH_tF"
	if g.Probe(symbol) != nil {
		return MethodBinding{}, false
	}
	owned, ok := g.ownedValueFor("Foundation.URL")
	if !ok {
		return MethodBinding{}, false
	}
	return MethodBinding{
		GoName:           goName,
		SwiftName:        d.Name,
		Symbol:           symbol,
		Params:           []string{"*URL"},
		Labels:           []string{"relativeTo"},
		Result:           "*" + owned.GoName,
		URLComponentsURL: true,
		ManglingModule:   "Foundation",
		ValueResult:      owned.TypeName,
		ValueResultGo:    owned.GoName,
		OwnedValue:       owned,
		Plan: swiftcall.Plan{
			Symbol:         symbol,
			Self:           swiftcall.SelfPointer,
			IndirectResult: true,
			Args:           []swiftcall.ArgSpec{{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1}},
		},
	}, true
}

func (g *Generator) emitURLComponentsURLMethod(b *bytes.Buffer, receiver ReceiverBinding, method MethodBinding, self string) {
	fmt.Fprintf(b, "// %s calls %s.%s(%s).\n", method.GoName, receiver.TypeName, method.SwiftName, swiftSelector(method.Labels))
	b.WriteString("// It answers an Optional<Foundation.URL> through the indirect-result register.\n")
	fmt.Fprintf(b, "func (v *%s) %s(base *URL) (*URL, error) {\n", receiver.GoName, method.GoName)
	b.WriteString("\tif err := v.check(nil); err != nil { return nil, err }\n")
	b.WriteString("\tvar out *URL\n")
	b.WriteString("\terr := swiftruntime.WithAutoreleasePool(func() error {\n")
	b.WriteString("\t\tmeta, err := planOwnedMetadataURL.Execute(v.lib.symOwnedMetadataURL, 0, 0, nil)\n")
	b.WriteString("\t\tif err != nil { return err }\n")
	b.WriteString("\t\ttyp, err := v.lib.runtime.TypeFromPointer(meta.R1)\n\tif err != nil { return err }\n")
	b.WriteString("\t\toptType, err := v.lib.runtime.OptionalType(typ)\n\tif err != nil { return err }\n")
	b.WriteString("\t\tvar optArg *swiftruntime.ManagedValue\n")
	b.WriteString("\t\tif base == nil {\n\t\t\toptArg, err = v.lib.runtime.NewOptionalNone(typ)\n\t\t} else {\n")
	b.WriteString("\t\t\tif err := base.check(v.lib); err != nil { return err }\n")
	b.WriteString("\t\t\toptArg, err = v.lib.runtime.NewOptionalSome(base.value)\n\t\t}\n")
	b.WriteString("\t\tif err != nil { return err }\n")
	b.WriteString("\t\tdefer func() { _ = optArg.Destroy() }()\n")
	b.WriteString("\t\tdefer runtime.KeepAlive(base)\n")
	b.WriteString("\t\toptVal, err := swiftruntime.NewManagedValue(optType)\n\tif err != nil { return err }\n")
	b.WriteString("\t\targs := []swiftcall.Arg{swiftcall.Int(uintptr(optArg.Pointer()))}\n")
	fmt.Fprintf(b, "\t\t_, err = %s.Execute(v.lib.%s, %s, uintptr(optVal.Pointer()), args)\n", planVar(receiver.GoName+method.GoName), symbolVar(receiver.GoName+method.GoName), self)
	b.WriteString("\t\truntime.KeepAlive(v)\n")
	b.WriteString("\t\tif err != nil { optVal.Discard(); return err }\n")
	b.WriteString("\t\toptVal.SetInitialized()\n")
	b.WriteString("\t\ttag, err := typ.SinglePayloadTag(optVal.Pointer(), 1)\n")
	b.WriteString("\t\tif err != nil {\n\t\t\tif dErr := optVal.Destroy(); dErr != nil { err = errors.Join(err, dErr) }\n\t\t\treturn err\n\t\t}\n")
	b.WriteString("\t\tif tag > 1 {\n\t\t\terr := fmt.Errorf(\"invalid optional tag %d\", tag)\n\t\t\tif dErr := optVal.Destroy(); dErr != nil { err = errors.Join(err, dErr) }\n\t\t\treturn err\n\t\t}\n")
	b.WriteString("\t\tif tag == 1 {\n\t\t\tif err := optVal.Destroy(); err != nil { return err }\n\t\t\treturn nil\n\t\t}\n")
	b.WriteString("\t\tvalue, err := swiftruntime.NewManagedValue(typ)\n\tif err != nil {\n\t\t\tif dErr := optVal.Destroy(); dErr != nil { err = errors.Join(err, dErr) }\n\t\t\treturn err\n\t\t}\n")
	b.WriteString("\t\tif err := value.InitializeCopy(optVal.Pointer()); err != nil {\n")
	b.WriteString("\t\t\tvalue.Discard()\n\t\t\tif dErr := optVal.Destroy(); dErr != nil { err = errors.Join(err, dErr) }\n\t\t\treturn err\n\t\t}\n")
	b.WriteString("\t\tif err := optVal.Destroy(); err != nil {\n\t\t\tif dErr := value.Destroy(); dErr != nil { err = errors.Join(err, dErr) }\n\t\t\treturn err\n\t\t}\n")
	b.WriteString("\t\tout = &URL{lib: v.lib, gen: v.lib.gen, value: value}\n")
	b.WriteString("\t\treturn nil\n")
	b.WriteString("\t})\n")
	b.WriteString("\treturn out, err\n")
	b.WriteString("}\n\n")
}
