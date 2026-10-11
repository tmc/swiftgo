package swiftgen

import (
	"bytes"
	"fmt"
	"slices"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
)

const fileSystemRepresentationIdentity = "Foundation.URL.init(fileURLWithFileSystemRepresentation: Swift.UnsafePointer<Swift.Int8>, isDirectory: Swift.Bool, relativeTo: Foundation.URL?)"
const fileSystemRepresentationSymbol = "$s10Foundation3URLV35fileURLWithFileSystemRepresentation11isDirectory10relativeToACSPys4Int8VG_SbACSghtcfC"

func fileSystemRepresentationDecl(d *swiftinterface.Decl) bool {
	if !d.IsPublic || d.Module != "Foundation" || declIdentity(d) != fileSystemRepresentationIdentity || d.Kind != swiftinterface.KindInit || d.Scope != swiftinterface.ScopeType || d.ParentType != "URL" || d.ParentKind != swiftinterface.KindStruct || d.ParentGeneric || d.ParentFrozen || d.IsThrows || d.IsAsync || d.IsStatic || d.IsMutating || d.InitFailability != swiftinterface.FailableNone || d.GenericParamsUnread || d.GenericContextUnread || len(d.GenericParams) != 0 || len(d.GenericRequirements) != 0 || len(d.Results) != 0 || len(d.Params) != 3 {
		return false
	}
	for i, p := range d.Params {
		if p.InOut || p.Escaping {
			return false
		}
		if i < 2 && p.Ownership != "" {
			return false
		}
	}
	return d.Params[0].Type == "Swift.UnsafePointer<Swift.Int8>" && d.Params[1].Type == "Swift.Bool" && d.Params[2].Type == "Foundation.URL?" && d.Params[2].Ownership == "__shared"
}

func (g *Generator) addFileSystemRepresentation(r *ReceiverBinding) {
	if g.Module != "Foundation" || g.Selection != nil || r.TypeName != "URL" || r.IsClass || len(r.Initializers) == 0 {
		return
	}
	if labels := g.ReceiverInitializers["URL"]; labels != nil && !slices.Equal(labels, []string{"fileURLWithFileSystemRepresentation", "isDirectory", "relativeTo"}) {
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
		if !fileSystemRepresentationDecl(d) || g.manglingModuleOf(d) != "Foundation" {
			continue
		}
		if ok, _ := d.MacOSAvailability(g.MinimumMacOS); !ok || g.Probe(fileSystemRepresentationSymbol) != nil {
			continue
		}
		names, _ := receiverConstructorGoNames("URL", []*swiftinterface.Decl{seed, d})
		name := names[d]
		if name == "" {
			continue
		}
		r.Initializers = append(r.Initializers, InitializerBinding{fileSystemRepresentation: true, GoName: name, PlanName: name, InitIdentity: fileSystemRepresentationIdentity, Symbol: fileSystemRepresentationSymbol, Params: []string{"[]byte", "bool", "*URL"}, Labels: []string{"fileURLWithFileSystemRepresentation", "isDirectory", "relativeTo"}, CallerDestroys: []bool{false, false, true}, Plan: swiftcall.Plan{Symbol: fileSystemRepresentationSymbol, IndirectResult: true, Args: []swiftcall.ArgSpec{{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1}, {Kind: swiftcall.KindInt, Width: 1, Align: 1, Reg: 1, Stack: -1}, {Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 2, Stack: -1}}}})
	}
}

func emitFileSystemRepresentation(b *bytes.Buffer, in InitializerBinding, metadataName string) {
	fmt.Fprintf(b, "// %s constructs a file URL from filesystem bytes.\n// The first NUL byte terminates path; a terminator is appended if needed.\n// Nil and empty path use the native empty path. Foundation may replace invalid UTF-8.\n// The caller owns the returned URL and must Close it.\nfunc (lib *Handle) %s(path []byte,isDirectory bool,base *URL) (*URL,error) {\nif err:=lib.check();err!=nil{return nil,err}\nif base!=nil{if err:=base.check(lib);err!=nil{return nil,err}}\nvar out *URL\nerr:=swiftruntime.WithAutoreleasePool(func()error{\n", in.GoName, in.GoName)
	fmt.Fprintf(b, "meta,err:=%s.Execute(lib.%s,0,0,nil);if err!=nil{return err}\n", planVar(metadataName), symbolVar(metadataName))
	b.WriteString(`typ,err:=lib.runtime.TypeFromPointer(meta.R1);if err!=nil{return err}
 var optional *swiftruntime.ManagedValue
 if base==nil{optional,err=lib.runtime.NewOptionalNone(typ)}else{optional,err=lib.runtime.NewOptionalSome(base.value)}
 if err!=nil{return err}
 defer func(){_ = optional.Destroy()}()
 buffer:=append(append([]byte{},path...),0)
 var pin runtime.Pinner
 pin.Pin(&buffer[0]);defer pin.Unpin()
 directory:=uintptr(0);if isDirectory{directory=1}
 value,err:=swiftruntime.NewManagedValue(typ);if err!=nil{return err}
`)
	fmt.Fprintf(b, "_,err=%s.Execute(lib.%s,0,uintptr(value.Pointer()),[]swiftcall.Arg{swiftcall.Int(uintptr(unsafe.Pointer(&buffer[0]))),swiftcall.Int(directory),swiftcall.Int(uintptr(optional.Pointer()))})\n", planVar(in.PlanName), symbolVar(in.PlanName))
	b.WriteString("runtime.KeepAlive(buffer);runtime.KeepAlive(base);runtime.KeepAlive(optional);runtime.KeepAlive(lib)\nif err!=nil{value.Discard();return err};value.SetInitialized();out=&URL{lib:lib,gen:lib.gen,value:value};return nil\n})\nreturn out,err\n}\n\n")
}
