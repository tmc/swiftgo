package swiftgen

import (
	"bytes"
	"fmt"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
)

const appendingPathIdentity = "Foundation.ext:URL.appending:path=S#false:directoryHint=Foundation.URL.DirectoryHint#false->Foundation.URL"
const appendingPathSymbol = "$s10Foundation3URLV9appending4path13directoryHintACx_AC09DirectoryF0OtSyRzlF"

// appendingPathDecl recognizes only the measured StringProtocol method. Its
// generated caller specializes S to Swift.String, with String's witness table.
func appendingPathDecl(d *swiftinterface.Decl) bool {
	return stringAppendingDecl(d, appendingPathIdentity)
}

func stringAppendingDecl(d *swiftinterface.Decl, identity string) bool {
	return stringAppendDecl(d, identity, false)
}

func stringAppendDecl(d *swiftinterface.Decl, identity string, mutating bool) bool {
	if !d.IsPublic || d.Module != "Foundation" || declIdentity(d) != identity || d.Kind != swiftinterface.KindFunc || d.ParentType != "Foundation.URL" || !d.ExtensionResolved || d.ExtensionNominal != "URL" || d.ExtensionModule != "Foundation" || d.IsStatic || d.IsMutating != mutating || d.IsAsync || d.IsThrows || d.ParentFrozen || d.ParentGeneric || d.GenericParamsUnread || d.GenericContextUnread || len(d.GenericParams) != 1 || len(d.GenericRequirements) != 1 || len(d.ExtensionRequirements) != 0 || len(d.Params) != 2 {
		return false
	}
	if d.GenericParams[0] != (swiftinterface.GenericParam{Name: "S", Depth: 0, Index: 0}) || d.GenericRequirements[0] != (swiftinterface.Requirement{Kind: swiftinterface.RequirementConformance, Subject: "S", Object: "Swift.StringProtocol"}) {
		return false
	}
	for _, p := range d.Params {
		if p.InOut || p.Escaping || p.Ownership != "" {
			return false
		}
	}
	return true
}

func (g *Generator) appendingPathBinding(d *swiftinterface.Decl, gr *receiverGroup, name string) (MethodBinding, bool) {
	if !appendingPathDecl(d) {
		return MethodBinding{}, false
	}
	return g.stringAppendingBinding(d, gr, name, appendingPathSymbol, "path")
}

// stringAppendingBinding lowers the two exact declarations checked by its callers.
func (g *Generator) stringAppendingBinding(d *swiftinterface.Decl, gr *receiverGroup, name, symbol, label string) (MethodBinding, bool) {
	if g.Module != "Foundation" || g.Selection != nil || gr.name != "URL" || g.manglingModuleOf(d) != "Foundation" {
		return MethodBinding{}, false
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
	plan := swiftcall.Plan{Symbol: symbol, Self: swiftcall.SelfPointer, IndirectResult: true}
	for i := 0; i < 4; i++ {
		plan.Args = append(plan.Args, swiftcall.ArgSpec{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: i, Stack: -1})
	}
	return MethodBinding{GoName: name, SwiftName: d.Name, Symbol: symbol, Params: []string{"string", "*" + hint.GoName}, Labels: []string{label, "directoryHint"}, Result: "*URL", ValueResult: "URL", ValueResultGo: "URL", OwnedValue: owned, FromExtension: true, ManglingModule: "Foundation", appendingPath: label == "path", appendingComponent: label == "component", Plan: plan}, true
}

func emitStringAppending(b *bytes.Buffer, r ReceiverBinding, m MethodBinding) {
	label := m.Labels[0]
	fmt.Fprintf(b, `// %s appends a Swift.String %s with the given directory hint.
// The caller owns the returned URL and must Close it.
func (v *URL) %s(%s string,hint *URLDirectoryHint)(*URL,error){
 if err:=v.check(nil);err!=nil{return nil,err}
 if err:=hint.check(v.lib);err!=nil{return nil,err}
 var out *URL
 err:=swiftruntime.WithAutoreleasePool(func() error {
 meta,err:=v.lib.runtime.Symbol("$sSSN");if err!=nil{return err}
 descriptor,err:=v.lib.runtime.Symbol("$sSSSysMc");if err!=nil{return err}
 getWitness,err:=v.lib.runtime.Symbol("swift_getWitnessTable");if err!=nil{return err}
 witnessArgs:=[7]uintptr{descriptor,meta,0}
 witness,_,_,_,err:=swiftcall.Call(getWitness,0,&witnessArgs,3)
 if err!=nil{return err}
 if witness==0{return fmt.Errorf("String.StringProtocol witness is nil")}
 text,err:=swiftstring.FromUTF8(%s);if err!=nil{return err};defer text.Release()
 var pin runtime.Pinner;pin.Pin(&text);defer pin.Unpin()
 value,err:=swiftruntime.NewManagedValue(v.value.Type());if err!=nil{return err}
 args:=[]swiftcall.Arg{swiftcall.Int(uintptr(unsafe.Pointer(&text))),swiftcall.Int(uintptr(hint.value.Pointer())),swiftcall.Int(meta),swiftcall.Int(witness)}
`, m.GoName, label, m.GoName, label, label)
	fmt.Fprintf(b, "_,err=%s.Execute(v.lib.%s,uintptr(v.value.Pointer()),uintptr(value.Pointer()),args)\n", planVar(r.GoName+m.GoName), symbolVar(r.GoName+m.GoName))
	b.WriteString(`runtime.KeepAlive(v);runtime.KeepAlive(hint);runtime.KeepAlive(text)
 if err!=nil{value.Discard();return err}
 value.SetInitialized();out=&URL{lib:v.lib,gen:v.lib.gen,value:value};return nil
 })
 return out,err
}

`)
}
