package swiftgen

import (
	"bytes"
	"fmt"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
)

const appendingComponentsIdentity = "Foundation.ext:URL.appending:components=S...#false:directoryHint=Foundation.URL.DirectoryHint#false->Foundation.URL"
const appendComponentsIdentity = "Foundation.ext:URL.append:components=S...#false:directoryHint=Foundation.URL.DirectoryHint#false"
const appendingComponentsSymbol = "$s10Foundation3URLV9appending10components13directoryHintACxd_AC09DirectoryF0OtSyRzlF"
const appendComponentsSymbol = "$s10Foundation3URLV6append10components13directoryHintyxd_AC09DirectoryF0OtSyRzlF"

func appendComponentsDecl(d *swiftinterface.Decl) bool {
	return stringAppendDecl(d, appendingComponentsIdentity, false) || stringAppendDecl(d, appendComponentsIdentity, true) && len(d.Results) == 0
}
func (g *Generator) appendComponentsBinding(d *swiftinterface.Decl, gr *receiverGroup, name string) (MethodBinding, bool) {
	if !appendComponentsDecl(d) || g.Module != "Foundation" || g.Selection != nil || gr.name != "URL" || g.manglingModuleOf(d) != "Foundation" || !g.valueChain(gr.name) {
		return MethodBinding{}, false
	}
	symbol := appendingComponentsSymbol
	if d.IsMutating {
		symbol = appendComponentsSymbol
	}
	if ok, _ := d.MacOSAvailability(g.MinimumMacOS); !ok || g.Probe(symbol) != nil {
		return MethodBinding{}, false
	}
	owned, ok := g.ownedValueFor("Foundation.URL")
	if !ok {
		return MethodBinding{}, false
	}
	hint, ok := g.ownedEnumFor("Foundation.URL.DirectoryHint")
	if !ok {
		return MethodBinding{}, false
	}
	constructor := false
	for _, in := range selectInitializer(gr.inits, g.ReceiverInitializers["URL"]) {
		if len(in.Params) == 1 && in.Params[0].Label == "fileURLWithPath" && in.Params[0].Type == "Swift.String" {
			constructor = true
		}
	}
	if !constructor {
		return MethodBinding{}, false
	}
	array, why := g.arrayShape("Swift.Array<Swift.String>", "Swift.String")
	if why != "" {
		return MethodBinding{}, false
	}
	plan := swiftcall.Plan{Symbol: symbol, Self: swiftcall.SelfPointer, IndirectResult: !d.IsMutating}
	for i := 0; i < 4; i++ {
		plan.Args = append(plan.Args, swiftcall.ArgSpec{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: i, Stack: -1})
	}
	m := MethodBinding{GoName: name, SwiftName: d.Name, Symbol: symbol, Params: []string{"[]string", "*" + hint.GoName}, Labels: []string{"components", "directoryHint"}, ParamShapes: []shape{array, {}}, Mutating: d.IsMutating, FromExtension: true, ManglingModule: "Foundation", appendComponents: true, Plan: plan}
	if !d.IsMutating {
		m.Result = "*URL"
		m.ValueResult = "URL"
		m.ValueResultGo = "URL"
		m.OwnedValue = owned
	}
	return m, true
}
func emitAppendComponents(b *bytes.Buffer, r ReceiverBinding, m MethodBinding) {
	ret, guard := "(*URL,error)", "return nil,err"
	if m.Mutating {
		ret, guard = "error", "return err"
	}
	fmt.Fprintf(b, "// %s appends components with the given directory hint.\n// Components must contain at least one element.\n", m.GoName)
	if !m.Mutating {
		b.WriteString("// The caller owns the returned URL and must Close it.\n")
	}
	fmt.Fprintf(b, "func (v *URL) %s(components []string,hint *URLDirectoryHint) %s {\n if err:=v.check(nil);err!=nil{%s}\n if err:=hint.check(v.lib);err!=nil{%s}\n if len(components)==0{err:=fmt.Errorf(\"components must contain at least one element\");%s}\n", m.GoName, ret, guard, guard, guard)
	if m.Mutating {
		b.WriteString("return swiftruntime.WithAutoreleasePool(func() error {\n")
	} else {
		b.WriteString("var out *URL\nerr:=swiftruntime.WithAutoreleasePool(func() error {\n")
	}
	b.WriteString(`meta,err:=v.lib.runtime.Symbol("$sSSN");if err!=nil{return err}
 descriptor,err:=v.lib.runtime.Symbol("$sSSSysMc");if err!=nil{return err}
 getWitness,err:=v.lib.runtime.Symbol("swift_getWitnessTable");if err!=nil{return err}
 witnessArgs:=[7]uintptr{descriptor,meta,0}
 witness,_,_,_,err:=swiftcall.Call(getWitness,0,&witnessArgs,3);if err!=nil{return err}
 if witness==0{return fmt.Errorf("String.StringProtocol witness is nil")}
 values:=make([]swiftstring.String,len(components))
 defer func(){for _,value:=range values{value.Release()}}()
 for i,component:=range components{values[i],err=swiftstring.FromUTF8(component);if err!=nil{return err}}
`)
	fmt.Fprintf(b, "builder:=v.lib.%s\n", arrayBuilderVar(m.ParamShapes[0]))
	b.WriteString(`array,err:=builder.Build(len(values),func(p unsafe.Pointer){for i,value:=range values{*(*swiftstring.String)(swiftarray.ElementPointer(p,i,builder.Stride()))=value}})
 if err!=nil{return err}
 values=nil
 defer array.Release()
 args:=[]swiftcall.Arg{swiftcall.Int(array.Word()),swiftcall.Int(uintptr(hint.value.Pointer())),swiftcall.Int(meta),swiftcall.Int(witness)}
`)
	if m.Mutating {
		fmt.Fprintf(b, "_,err=%s.Execute(v.lib.%s,uintptr(v.value.Pointer()),0,args)\n", planVar(r.GoName+m.GoName), symbolVar(r.GoName+m.GoName))
		b.WriteString("runtime.KeepAlive(v);runtime.KeepAlive(hint);runtime.KeepAlive(array)\nreturn err\n})\n}\n\n")
	} else {
		b.WriteString("value,err:=swiftruntime.NewManagedValue(v.value.Type());if err!=nil{return err}\n")
		fmt.Fprintf(b, "_,err=%s.Execute(v.lib.%s,uintptr(v.value.Pointer()),uintptr(value.Pointer()),args)\n", planVar(r.GoName+m.GoName), symbolVar(r.GoName+m.GoName))
		b.WriteString("runtime.KeepAlive(v);runtime.KeepAlive(hint);runtime.KeepAlive(array)\nif err!=nil{value.Discard();return err};value.SetInitialized();out=&URL{lib:v.lib,gen:v.lib.gen,value:value};return nil\n})\nreturn out,err\n}\n\n")
	}
}
