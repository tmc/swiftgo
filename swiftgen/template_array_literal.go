package swiftgen

import (
	"bytes"
	"fmt"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
)

const templateArrayLiteralIdentity = "Foundation.ext:URL.Template.Value.init(arrayLiteral: Swift.String...)"
const templateArrayLiteralSymbol = "$s10Foundation3URLV8TemplateV5ValueV12arrayLiteralAGSSd_tcfC"

func templateArrayLiteralDecl(d *swiftinterface.Decl) bool {
	if !d.IsPublic || d.Module != "Foundation" || declIdentity(d) != templateArrayLiteralIdentity || d.Kind != swiftinterface.KindInit || d.ParentType != "Foundation.URL.Template.Value" || d.ExtensionGeneric || d.ExtensionWhere || d.Scope != swiftinterface.ScopeExtension || !d.ExtensionConformance || d.ExtensionRawTarget != "Foundation.URL.Template.Value : Swift.ExpressibleByArrayLiteral" || d.ExtensionNominal != "URL.Template.Value" || d.ExtensionModule != "Foundation" || d.IsStatic || d.IsMutating || d.IsAsync || d.IsThrows || d.ParentFrozen || d.ParentGeneric || d.GenericParamsUnread || d.GenericContextUnread || len(d.GenericParams) != 0 || len(d.GenericRequirements) != 0 || len(d.ExtensionRequirements) != 0 || len(d.Params) != 1 || len(d.Results) != 0 || d.InitFailability != swiftinterface.FailableNone {
		return false
	}
	p := d.Params[0]
	return p.Type == "Swift.String..." && p.Label == "arrayLiteral" && p.Ownership == "" && !p.InOut && !p.Escaping
}

// addTemplateArrayLiteral adds the measured constructor after ordinary naming,
// preserving the existing scalar constructor's name and plan.
func (g *Generator) addTemplateArrayLiteral(r *ReceiverBinding) {
	if g.Module != "Foundation" || g.Selection != nil || r.TypeName != "URL.Template.Value" || r.GoName != "URLTemplateValue" || len(r.Initializers) == 0 {
		return
	}
	scalar := false
	for _, in := range r.initializers() {
		if in.GoName == "NewURLTemplateValue" {
			scalar = true
		}
	}
	if !scalar {
		return
	}
	for i := range g.Decls {
		d := &g.Decls[i]
		if !templateArrayLiteralDecl(d) || g.manglingModuleOf(d) != "Foundation" {
			continue
		}
		if ok, _ := d.MacOSAvailability(g.MinimumMacOS); !ok || g.Probe(templateArrayLiteralSymbol) != nil {
			continue
		}
		array, why := g.arrayShape("Swift.Array<Swift.String>", "Swift.String")
		if why != "" {
			continue
		}
		r.Initializers = append(r.Initializers, InitializerBinding{GoName: "NewURLTemplateValueArrayLiteral", PlanName: "URLTemplateValueArrayLiteralInit", InitIdentity: templateArrayLiteralIdentity, Symbol: templateArrayLiteralSymbol, Params: []string{"[]string"}, Labels: []string{"arrayLiteral"}, CallerDestroys: []bool{false}, templateArrayShape: array, Plan: swiftcall.Plan{Symbol: templateArrayLiteralSymbol, IndirectResult: true, Args: []swiftcall.ArgSpec{{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1}}}})
	}
}

func emitTemplateArrayLiteral(b *bytes.Buffer, in InitializerBinding, metadataName string) {
	b.WriteString("// NewURLTemplateValueArrayLiteral constructs a list value, including an empty list.\n// The caller owns the returned value and must Close it.\nfunc (lib *Handle) NewURLTemplateValueArrayLiteral(elements []string) (*URLTemplateValue,error) {\nif err:=lib.check();err!=nil{return nil,err}\nvar out *URLTemplateValue\nerr:=swiftruntime.WithAutoreleasePool(func() error {\n")
	fmt.Fprintf(b, "meta,err:=%s.Execute(lib.%s,0,0,nil);if err!=nil{return err}\n", planVar(metadataName), symbolVar(metadataName))
	b.WriteString(`typ,err:=lib.runtime.TypeFromPointer(meta.R1);if err!=nil{return err}
 values:=make([]swiftstring.String,len(elements))
 defer func(){for _,s:=range values{s.Release()}}()
 for i,text:=range elements{values[i],err=swiftstring.FromUTF8(text);if err!=nil{return err}}
`)
	fmt.Fprintf(b, "builder:=lib.%s\n", arrayBuilderVar(in.templateArrayShape))
	b.WriteString(`array,err:=builder.Build(len(values),func(p unsafe.Pointer){for i,s:=range values{*(*swiftstring.String)(swiftarray.ElementPointer(p,i,builder.Stride()))=s}});if err!=nil{return err}
 values=nil
 consumed:=false
 defer func(){if !consumed{array.Release()}}()
 value,err:=swiftruntime.NewManagedValue(typ);if err!=nil{return err}
`)
	fmt.Fprintf(b, "_,err=%s.Execute(lib.%s,0,uintptr(value.Pointer()),[]swiftcall.Arg{swiftcall.Int(array.Word())})\n", planVar(in.PlanName), symbolVar(in.PlanName))
	b.WriteString("runtime.KeepAlive(elements);runtime.KeepAlive(lib);runtime.KeepAlive(array)\nif err!=nil{value.Discard();return err}\nconsumed=true\nvalue.SetInitialized();out=&URLTemplateValue{lib:lib,gen:lib.gen,value:value};return nil\n})\nreturn out,err\n}\n\n")
}
