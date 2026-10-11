package swiftgen

import (
	"bytes"
	"fmt"
	"slices"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
)

const searchPathIdentity = "Foundation.ext:URL.init(for: Foundation.FileManager.SearchPathDirectory, in: Foundation.FileManager.SearchPathDomainMask, appropriateFor: Foundation.URL?, create: Swift.Bool)"
const searchPathSymbol = "$s10Foundation3URLV3for2in14appropriateFor6createACSo21NSSearchPathDirectoryV_So0hI10DomainMaskVACSgSbtKcfC"

func searchPathDecl(d *swiftinterface.Decl) bool {
	if !d.IsPublic || d.Module != "Foundation" || declIdentity(d) != searchPathIdentity || d.Kind != swiftinterface.KindInit || d.Scope != swiftinterface.ScopeExtension || d.ParentType != "Foundation.URL" || d.ExtensionRawTarget != "Foundation.URL" || d.ExtensionNominal != "URL" || d.ExtensionModule != "Foundation" || d.ExtensionNominalKind != swiftinterface.KindStruct || d.ExtensionGeneric || d.ExtensionWhere || d.ExtensionConformance || d.ParentGeneric || d.ParentFrozen || !d.IsThrows || d.IsAsync || d.IsStatic || d.IsMutating || d.InitFailability != swiftinterface.FailableNone || d.GenericParamsUnread || d.GenericContextUnread || len(d.GenericParams) != 0 || len(d.GenericRequirements) != 0 || len(d.ExtensionRequirements) != 0 || len(d.Results) != 0 || len(d.Params) != 4 {
		return false
	}
	for _, p := range d.Params {
		if p.InOut || p.Escaping || p.Ownership != "" {
			return false
		}
	}
	return d.Params[0].Type == "Foundation.FileManager.SearchPathDirectory" && d.Params[1].Type == "Foundation.FileManager.SearchPathDomainMask" && d.Params[2].Type == "Foundation.URL?" && d.Params[3].Type == "Swift.Bool"
}

// addSearchPath adds the exact measured constructor after ordinary naming.
func (g *Generator) addSearchPath(r *ReceiverBinding) {
	if g.Module != "Foundation" || g.Selection != nil || r.TypeName != "URL" || r.IsClass || len(r.Initializers) == 0 {
		return
	}
	labels := []string{"for", "in", "appropriateFor", "create"}
	if selected := g.ReceiverInitializers["URL"]; selected != nil && !slices.Equal(selected, labels) {
		return
	}
	var seed *swiftinterface.Decl
	for i := range g.Decls {
		d := &g.Decls[i]
		if d.Kind == swiftinterface.KindInit && d.ParentType == "URL" && len(d.Params) == 1 && d.Params[0].Label == "fileURLWithPath" {
			seed = d
			break
		}
	}
	if seed == nil {
		return
	}
	for i := range g.Decls {
		d := &g.Decls[i]
		if !searchPathDecl(d) || g.manglingModuleOf(d) != "Foundation" {
			continue
		}
		if ok, _ := d.MacOSAvailability(g.MinimumMacOS); !ok || g.Probe(searchPathSymbol) != nil {
			continue
		}
		names, _ := receiverConstructorGoNames("URL", []*swiftinterface.Decl{seed, d})
		name := names[d]
		if name == "" {
			continue
		}
		r.Initializers = append(r.Initializers, InitializerBinding{searchPath: true, Throws: true, GoName: name, PlanName: name, InitIdentity: searchPathIdentity, Symbol: searchPathSymbol, Params: []string{"uint64", "uint64", "*URL", "bool"}, Labels: labels, CallerDestroys: []bool{false, false, false, false}, Plan: swiftcall.Plan{Symbol: searchPathSymbol, Self: swiftcall.SelfMetatype, Throws: true, IndirectResult: true, Args: []swiftcall.ArgSpec{{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1}, {Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1}, {Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 2, Stack: -1}, {Kind: swiftcall.KindInt, Width: 1, Align: 1, Reg: 3, Stack: -1}}}})
	}
}

func emitSearchPath(b *bytes.Buffer, in InitializerBinding, metadataName string) {
	fmt.Fprintf(b, `// %s finds a search directory, creating it when create is true.
// Directory and domain are the native FileManager search directory and domain raw bits.
// The caller owns the returned URL and must Close it.
func (lib *Handle) %s(directory,domain uint64,base *URL,create bool)(*URL,error) {
 if err:=lib.check();err!=nil{return nil,err}
 if base!=nil{if err:=base.check(lib);err!=nil{return nil,err}}
 var out *URL
 err:=swiftruntime.WithAutoreleasePool(func()error{
`, in.GoName, in.GoName)
	fmt.Fprintf(b, "meta,err:=%s.Execute(lib.%s,0,0,nil);if err!=nil{return err}\n", planVar(metadataName), symbolVar(metadataName))
	b.WriteString(`typ,err:=lib.runtime.TypeFromPointer(meta.R1);if err!=nil{return err}
 var optional *swiftruntime.ManagedValue
 if base==nil{optional,err=lib.runtime.NewOptionalNone(typ)}else{optional,err=lib.runtime.NewOptionalSome(base.value)}
 if err!=nil{return err}
 consumed:=false
 defer func(){if consumed{optional.Discard()}else{_ = optional.Destroy()}}()
 value,err:=swiftruntime.NewManagedValue(typ);if err!=nil{return err}
 creation:=uintptr(0);if create{creation=1}
`)
	fmt.Fprintf(b, "result,err:=%s.Execute(lib.%s,meta.R1,uintptr(value.Pointer()),[]swiftcall.Arg{swiftcall.Int(uintptr(directory)),swiftcall.Int(uintptr(domain)),swiftcall.Int(uintptr(optional.Pointer())),swiftcall.Int(creation)})\n", planVar(in.PlanName), symbolVar(in.PlanName))
	b.WriteString(`runtime.KeepAlive(base);runtime.KeepAlive(optional);runtime.KeepAlive(lib)
 if err!=nil{value.Discard();return err}
 consumed=true
 if result.Err!=0{value.Discard();thrown:=swiftruntime.ExtractError(result.Err);lib.runtime.ErrorRelease(result.Err);return fmt.Errorf("find search directory: %w",thrown)}
 value.SetInitialized();out=&URL{lib:lib,gen:lib.gen,value:value};return nil
 })
 return out,err
}

`)
}
