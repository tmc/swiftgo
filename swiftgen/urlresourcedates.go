package swiftgen

import (
	"bytes"
	"fmt"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

// urlResourceDateProperty admits the three measured consuming Date? setters.
func (g *Generator) urlResourceDateProperty(d *swiftinterface.Decl) (PropertyBinding, bool) {
	if g.Module != "Foundation" || g.manglingModuleOf(d) != "Foundation" || d.Scope != swiftinterface.ScopeType || d.ParentType != "URLResourceValues" || d.ParentKind != swiftinterface.KindStruct || d.ParentFrozen || d.ParentGeneric || d.Kind != swiftinterface.KindVar || d.IsStatic || d.IsThrows || d.IsAsync || len(d.Results) != 1 || d.Results[0] != "Foundation.Date?" || len(d.Accessors) != 2 || !hasAccessor(d, "get") || !hasAccessor(d, "set") {
		return PropertyBinding{}, false
	}
	switch d.Name {
	case "creationDate", "contentAccessDate", "contentModificationDate":
	default:
		return PropertyBinding{}, false
	}
	if d.Verdict != swiftinterface.VerdictUnmeasured && d.Verdict != swiftinterface.VerdictDirect {
		return PropertyBinding{}, false
	}
	getter := *d
	getter.Accessors = []string{"get"}
	p, why := g.ownedValuePropertyBinding(&getter, swiftmangle.Struct, false)
	if why != "" || !p.OptionalValue || p.ValueResult != "Date" {
		return PropertyBinding{}, false
	}
	setter, err := swiftmangle.MangleAccessor(swiftmangle.Property{Module: "Foundation", Nominal: "URLResourceValues", NominalKind: swiftmangle.Struct, Name: d.Name, Type: d.Results[0], TypeKinds: g.manglingTypeKinds("Foundation", "URLResourceValues", d.Results)}, swiftmangle.Set)
	if err != nil || g.Probe(setter) != nil {
		return PropertyBinding{}, false
	}
	p.Identity = declIdentity(d)
	p.HasSetter, p.Setter, p.resourceDateSetter = true, setter, true
	p.SetterPlan = swiftcall.Plan{Symbol: setter, Self: swiftcall.SelfPointer, Args: []swiftcall.ArgSpec{{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1}}}
	return p, true
}

func emitResourceDateSetter(b *bytes.Buffer, receiver ReceiverBinding, p PropertyBinding) {
	fmt.Fprintf(b, "// Set%s copies the optional Date. Nil clears it; the caller retains date.\n", p.GoName)
	fmt.Fprintf(b, "func(v *%s) Set%s(date *Date) error {\n if err:=v.check(nil);err!=nil {return err}\n if date!=nil {if err:=date.check(v.lib);err!=nil {return err}}\n", receiver.GoName, p.GoName)
	fmt.Fprintf(b, " meta,err:=%s.Execute(v.lib.%s,0,0,nil)\n if err!=nil {return err}\n typ,err:=v.lib.runtime.TypeFromPointer(meta.R1)\n if err!=nil {return err}\n", planVar("OwnedMetadataDate"), symbolVar("OwnedMetadataDate"))
	b.WriteString(" if date!=nil && date.value.Type().Pointer()!=typ.Pointer() {return fmt.Errorf(\"date metadata mismatch\")}\n var optional *swiftruntime.ManagedValue\n if date==nil {optional,err=v.lib.runtime.NewOptionalNone(typ)} else {optional,err=v.lib.runtime.NewOptionalSome(date.value)}\n if err!=nil {return err}\n")
	fmt.Fprintf(b, " _,err=%s.Execute(v.lib.%s,uintptr(v.value.Pointer()),0,[]swiftcall.Arg{swiftcall.Int(uintptr(optional.Pointer()))})\n runtime.KeepAlive(v)\n runtime.KeepAlive(date)\n if err!=nil {return errors.Join(err,optional.Destroy())}\n optional.Discard()\n return nil\n}\n", planVar(receiver.GoName+p.GoName+"Setter"), symbolVar(receiver.GoName+p.GoName+"Setter"))
}
