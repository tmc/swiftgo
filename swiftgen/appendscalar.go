package swiftgen

import (
	"bytes"
	"fmt"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
)

const appendPathIdentity = "Foundation.ext:URL.append:path=S#false:directoryHint=Foundation.URL.DirectoryHint#false"
const appendComponentIdentity = "Foundation.ext:URL.append:component=S#false:directoryHint=Foundation.URL.DirectoryHint#false"
const appendPathSymbol = "$s10Foundation3URLV6append4path13directoryHintyx_AC09DirectoryF0OtSyRzlF"
const appendComponentSymbol = "$s10Foundation3URLV6append9component13directoryHintyx_AC09DirectoryF0OtSyRzlF"

func appendScalarDecl(d *swiftinterface.Decl) bool {
	return (stringAppendDecl(d, appendPathIdentity, true) || stringAppendDecl(d, appendComponentIdentity, true)) && len(d.Results) == 0
}

func (g *Generator) appendScalarBinding(d *swiftinterface.Decl, gr *receiverGroup, name string) (MethodBinding, bool) {
	if !appendScalarDecl(d) || g.Module != "Foundation" || g.Selection != nil || gr.name != "URL" || g.manglingModuleOf(d) != "Foundation" || !g.valueChain(gr.name) {
		return MethodBinding{}, false
	}
	label, symbol := "path", appendPathSymbol
	if declIdentity(d) == appendComponentIdentity {
		label, symbol = "component", appendComponentSymbol
	}
	if ok, _ := d.MacOSAvailability(g.MinimumMacOS); !ok || g.Probe(symbol) != nil {
		return MethodBinding{}, false
	}
	if _, ok := g.ownedValueFor("Foundation.URL"); !ok {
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
	plan := swiftcall.Plan{Symbol: symbol, Self: swiftcall.SelfPointer}
	for i := 0; i < 4; i++ {
		plan.Args = append(plan.Args, swiftcall.ArgSpec{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: i, Stack: -1})
	}
	return MethodBinding{GoName: name, SwiftName: d.Name, Symbol: symbol, Params: []string{"string", "*" + hint.GoName}, Labels: []string{label, "directoryHint"}, Mutating: true, FromExtension: true, ManglingModule: "Foundation", appendScalar: true, Plan: plan}, true
}

func emitStringAppendMutation(b *bytes.Buffer, r ReceiverBinding, m MethodBinding) {
	label := m.Labels[0]
	fmt.Fprintf(b, `// %s appends a Swift.String %s to the URL in place.
func (v *URL) %s(%s string,hint *URLDirectoryHint) error {
 if err:=v.check(nil);err!=nil{return err}
 if err:=hint.check(v.lib);err!=nil{return err}
 return swiftruntime.WithAutoreleasePool(func() error {
 meta,err:=v.lib.runtime.Symbol("$sSSN");if err!=nil{return err}
 descriptor,err:=v.lib.runtime.Symbol("$sSSSysMc");if err!=nil{return err}
 getWitness,err:=v.lib.runtime.Symbol("swift_getWitnessTable");if err!=nil{return err}
 witnessArgs:=[7]uintptr{descriptor,meta,0}
 witness,_,_,_,err:=swiftcall.Call(getWitness,0,&witnessArgs,3)
 if err!=nil{return err}
 if witness==0{return fmt.Errorf("String.StringProtocol witness is nil")}
 text,err:=swiftstring.FromUTF8(%s);if err!=nil{return err};defer text.Release()
 var pin runtime.Pinner;pin.Pin(&text);defer pin.Unpin()
 args:=[]swiftcall.Arg{swiftcall.Int(uintptr(unsafe.Pointer(&text))),swiftcall.Int(uintptr(hint.value.Pointer())),swiftcall.Int(meta),swiftcall.Int(witness)}
`, m.GoName, label, m.GoName, label, label)
	fmt.Fprintf(b, "_,err=%s.Execute(v.lib.%s,uintptr(v.value.Pointer()),0,args)\n", planVar(r.GoName+m.GoName), symbolVar(r.GoName+m.GoName))
	b.WriteString(`runtime.KeepAlive(v);runtime.KeepAlive(hint);runtime.KeepAlive(text)
 return err
 })
}

`)
}
