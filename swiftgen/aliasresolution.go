package swiftgen

import (
	"bytes"
	"fmt"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
)

const aliasResolutionIdentity = "Foundation.URL.init(resolvingAliasFileAt: Foundation.URL, options: Foundation.URL.BookmarkResolutionOptions)"
const aliasResolutionSymbol = "$s10Foundation3URLV20resolvingAliasFileAt7optionsA2Ch_So30NSURLBookmarkResolutionOptionsVtKcfC"

func aliasResolutionDecl(d *swiftinterface.Decl) bool {
	if !d.IsPublic || d.Module != "Foundation" || declIdentity(d) != aliasResolutionIdentity || d.Kind != swiftinterface.KindInit || d.InitFailability != swiftinterface.FailableNone || !d.IsThrows || d.IsAsync || d.ParentFrozen || d.ParentGeneric || d.GenericParamsUnread || d.GenericContextUnread || len(d.GenericParams) > 0 || len(d.Params) != 2 {
		return false
	}
	return d.Params[0].Ownership == "__shared" && d.Params[1].Ownership == "" && !d.Params[0].InOut && !d.Params[1].InOut && !d.Params[0].Escaping && !d.Params[1].Escaping
}

func (g *Generator) aliasResolutionInitializer(d *swiftinterface.Decl, gr *receiverGroup) ([]string, []string, swiftcall.Plan, bool) {
	if g.Module != "Foundation" || g.Selection != nil || gr.name != "URL" || g.manglingModuleOf(d) != "Foundation" || !aliasResolutionDecl(d) {
		return nil, nil, swiftcall.Plan{}, false
	}
	if ok, _ := d.MacOSAvailability(g.MinimumMacOS); !ok || g.Probe(aliasResolutionSymbol) != nil {
		return nil, nil, swiftcall.Plan{}, false
	}
	constructor := false
	for _, in := range selectInitializer(gr.inits, g.ReceiverInitializers["URL"]) {
		if len(in.Params) == 1 && in.Params[0].Label == "fileURLWithPath" {
			constructor = true
		}
	}
	if !constructor {
		return nil, nil, swiftcall.Plan{}, false
	}
	return []string{"*URL", "uint64"}, []string{"resolvingAliasFileAt", "options"}, swiftcall.Plan{Symbol: aliasResolutionSymbol, Self: swiftcall.SelfMetatype, Throws: true, IndirectResult: true, Args: []swiftcall.ArgSpec{{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1}, {Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1}}}, true
}

func emitAliasResolutionInitializer(b *bytes.Buffer, r ReceiverBinding, in InitializerBinding) {
	fmt.Fprintf(b, `// %s resolves a Finder alias. Options are NSURL.BookmarkResolutionOptions raw bits.
// The caller owns the returned URL and must Close it.
func (lib *Handle) %s(url *URL,options uint64)(*URL,error) {
 if err:=lib.check();err!=nil {return nil,err}
 if err:=url.check(lib);err!=nil {return nil,err}
 var out *URL
 err:=swiftruntime.WithAutoreleasePool(func() error {
`, in.GoName, in.GoName)
	fmt.Fprintf(b, "meta,err:=%s.Execute(lib.%s,0,0,nil)\n", planVar(r.GoName+"Metadata"), symbolVar(r.GoName+"Metadata"))
	b.WriteString(`if err!=nil {return err}
 typ,err:=lib.runtime.TypeFromPointer(meta.R1);if err!=nil {return err}
 value,err:=swiftruntime.NewManagedValue(typ);if err!=nil {return err}
 args:=[]swiftcall.Arg{swiftcall.Int(uintptr(url.value.Pointer())),swiftcall.Int(uintptr(options))}
`)
	fmt.Fprintf(b, "result,err:=%s.Execute(lib.%s,meta.R1,uintptr(value.Pointer()),args)\n", planVar(in.PlanName), symbolVar(in.PlanName))
	b.WriteString(`runtime.KeepAlive(url)
 if err!=nil {value.Discard();return err}
 if result.Err!=0 {value.Discard();thrown:=swiftruntime.ExtractError(result.Err);lib.runtime.ErrorRelease(result.Err);return fmt.Errorf("resolve alias file: %w",thrown)}
 value.SetInitialized();out=&URL{lib:lib,gen:lib.gen,value:value};return nil
 })
 return out,err
}

`)
}
