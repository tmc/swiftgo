package swiftgen

import (
	"bytes"
	"fmt"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
)

const bookmarkCreationIdentity = "Foundation.URL.bookmarkData:options=Foundation.URL.BookmarkCreationOptions#false:includingResourceValuesForKeys=Swift.Set<Foundation.URLResourceKey>?#false:relativeTo=Foundation.URL?#false->Foundation.Data"

const bookmarkCreationSymbol = "$s10Foundation3URLV12bookmarkData7options30includingResourceValuesForKeys10relativeToAA0D0VSo28NSURLBookmarkCreationOptionsV_ShySo16NSURLResourceKeyaGSgACSgtKF"

// bookmarkCreationBinding is the native-measured three-argument URL method.
func (g *Generator) bookmarkCreationBinding(d *swiftinterface.Decl, gr *receiverGroup, name string) (MethodBinding, bool) {
	if g.Module != "Foundation" || g.manglingModuleOf(d) != "Foundation" || gr.name != "URL" || d.ParentType != "URL" || d.Kind != swiftinterface.KindFunc || d.Name != "bookmarkData" || d.IsStatic || d.IsMutating || d.IsAsync || !d.IsThrows || d.ParentFrozen || d.ParentGeneric || d.GenericParamsUnread || d.GenericContextUnread || len(d.GenericParams) > 0 || len(d.Params) != 3 || len(d.Results) != 1 || d.Results[0] != "Foundation.Data" {
		return MethodBinding{}, false
	}
	types := []string{"Foundation.URL.BookmarkCreationOptions", urlResourceKeySet + "?", "Foundation.URL?"}
	labels := []string{"options", "includingResourceValuesForKeys", "relativeTo"}
	for i, p := range d.Params {
		if p.Type != types[i] || p.Label != labels[i] || p.InOut || p.Escaping || p.Ownership != "" {
			return MethodBinding{}, false
		}
	}
	if ok, _ := d.MacOSAvailability(g.MinimumMacOS); !ok {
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
	if _, ok := g.cachedFoundationDataBinding(); !ok || g.Probe(bookmarkCreationSymbol) != nil {
		return MethodBinding{}, false
	}
	return MethodBinding{GoName: name, SwiftName: d.Name, Symbol: bookmarkCreationSymbol, Params: []string{"uint64", "[]string", "*URL"}, Labels: labels, Result: "*Data", Throws: true, ManglingModule: "Foundation", bookmarkCreation: true, Plan: swiftcall.Plan{Symbol: bookmarkCreationSymbol, Self: swiftcall.SelfPointer, Throws: true, Args: []swiftcall.ArgSpec{{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1}, {Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1}, {Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 2, Stack: -1}}, Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Count: 2}}}, true
}

func emitBookmarkCreation(b *bytes.Buffer, r ReceiverBinding, m MethodBinding) {
	fmt.Fprintf(b, `// %s creates bookmark data. Options are NSURL.BookmarkCreationOptions raw bits.
// A nil keys slice omits resource keys; an empty slice passes an empty set.
// The caller owns the returned Data and must Close it.
func (v *%s) %s(options uint64, keys []string, base *URL) (*Data,error) {
 if err:=v.check(nil); err!=nil {return nil,err}
 if base!=nil {if err:=base.check(v.lib);err!=nil {return nil,err}}
 var out *Data
 err:=swiftruntime.WithAutoreleasePool(func() error {
 set,err:=swifthashed.NewOptionalURLResourceKeySet(keys)
 if err!=nil {return err}; defer set.Close()
 typ:=v.value.Type()
 var optional *swiftruntime.ManagedValue
 if base==nil {optional,err=v.lib.runtime.NewOptionalNone(typ)} else {
 if err:=base.check(v.lib); err!=nil {return err}
 optional,err=v.lib.runtime.NewOptionalSome(base.value)
 }
 if err!=nil {return err}; defer func(){_ = optional.Destroy()}()
 meta,err:=planDataMetadata.Execute(v.lib.symDataMetadata,0,0,nil)
 if err!=nil {return err}
 dataType,err:=v.lib.runtime.TypeFromPointer(meta.R1)
 if err!=nil {return err}
`, m.GoName, r.GoName, m.GoName)
	b.WriteString(`if layout:=dataType.Layout(); layout.Size!=16 || layout.Alignment>8 {return fmt.Errorf("bookmark data result: unexpected layout %v",layout)}
`)
	b.WriteString(`value,err:=swiftruntime.NewManagedValue(dataType)
 if err!=nil {return err}
 args:=[]swiftcall.Arg{swiftcall.Int(uintptr(options)),swiftcall.Int(set.Word()),swiftcall.Int(uintptr(optional.Pointer()))}
`)
	fmt.Fprintf(b, "result,err:=%s.Execute(v.lib.%s,uintptr(v.value.Pointer()),0,args)\n", planVar(r.GoName+m.GoName), symbolVar(r.GoName+m.GoName))
	b.WriteString(`runtime.KeepAlive(v); runtime.KeepAlive(base)
 if err!=nil {value.Discard();return err}
 if result.Err!=0 {value.Discard(); thrown:=swiftruntime.ExtractError(result.Err);v.lib.runtime.ErrorRelease(result.Err);return fmt.Errorf("create bookmark data: %w",thrown)}
`)
	emitDirectResultStore(b, 2, "value", "result")
	b.WriteString(`value.SetInitialized()
 out=&Data{lib:v.lib,gen:v.lib.gen,value:value};return nil
 })
 return out,err
}

`)
}

func bookmarkCreationDecl(d *swiftinterface.Decl) bool {
	if d.Module != "Foundation" || declIdentity(d) != bookmarkCreationIdentity || d.IsStatic || d.IsMutating || d.IsAsync || !d.IsThrows || d.ParentFrozen || d.ParentGeneric || d.GenericParamsUnread || d.GenericContextUnread || len(d.GenericParams) > 0 {
		return false
	}
	for _, p := range d.Params {
		if p.InOut || p.Escaping || p.Ownership != "" {
			return false
		}
	}
	return true
}
