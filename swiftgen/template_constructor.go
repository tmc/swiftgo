package swiftgen

import (
	"bytes"
	"fmt"
	"slices"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

const templateConstructorIdentity = "Foundation.ext:URL.Template.init?(_: Swift.String)"
const templateConstructorSymbol = "$s10Foundation3URLV8TemplateVyAESgSScfC"

func templateConstructorDecl(d *swiftinterface.Decl) bool {
	if !d.IsPublic || d.Module != "Foundation" || d.ManglingModuleUnread || (d.ManglingModule != "" && d.ManglingModule != "Foundation") || (d.ExtensionManglingModule != "" && d.ExtensionManglingModule != "Foundation") || declIdentity(d) != templateConstructorIdentity || d.Kind != swiftinterface.KindInit || d.Scope != swiftinterface.ScopeExtension || d.ParentType != "Foundation.URL.Template" || d.ExtensionRawTarget != "Foundation.URL.Template" || d.ExtensionModule != "Foundation" || d.ExtensionNominal != "URL.Template" || !d.ExtensionQualified || d.ExtensionNested || d.ExtensionConformance || d.ExtensionGeneric || d.ExtensionWhere || d.IsStatic || d.IsMutating || d.IsThrows || d.IsAsync || d.ParentFrozen || d.ParentGeneric || d.GenericParamsUnread || d.GenericContextUnread || len(d.GenericParams) != 0 || len(d.GenericRequirements) != 0 || len(d.ExtensionRequirements) != 0 || len(d.Params) != 1 || len(d.Results) != 0 || d.InitFailability != swiftinterface.FailableOptional {
		return false
	}
	p := d.Params[0]
	return p.Type == "Swift.String" && p.Label == "" && p.Ownership == "" && !p.InOut && !p.Escaping
}

func templateDescriptionDecl(d *swiftinterface.Decl) bool {
	return declIdentity(d) == "Foundation.ext:URL.Template.description.getter" && d.Module == "Foundation" && !d.ManglingModuleUnread && (d.ManglingModule == "" || d.ManglingModule == "Foundation") && (d.ExtensionManglingModule == "" || d.ExtensionManglingModule == "Foundation") && d.ExtensionModule == "Foundation" && d.ExtensionQualified && !d.ParentGeneric && !d.ParentFrozen && len(d.Params) == 0 && len(d.GenericParams) == 0 && len(d.GenericRequirements) == 0 && len(d.ExtensionRequirements) == 0 && d.IsPublic && d.Kind == swiftinterface.KindVar && d.Scope == swiftinterface.ScopeExtension && d.ExtensionResolved && d.ExtensionNominal == "URL.Template" && d.ExtensionRawTarget == "Foundation.URL.Template : Swift.CustomStringConvertible" && !d.IsStatic && !d.IsMutating && !d.IsAsync && !d.IsThrows && !d.ExtensionWhere && !d.ExtensionGeneric && !d.GenericParamsUnread && !d.GenericContextUnread && len(d.Results) == 1 && d.Results[0] == "Swift.String" && len(d.Accessors) == 1 && d.Accessors[0] == "get" && d.ParentType == "Foundation.URL.Template" && d.ExtensionNominalKind == swiftinterface.KindStruct && !d.ExtensionNested && !d.IsLet
}

// foundationTemplateBinding recovers only the measured constructor and its
// observer. It does not resolve other members of the unresolved extension.
func (g *Generator) foundationTemplateBinding() (ReceiverBinding, bool) {
	if g.Module != "Foundation" || g.Selection != nil {
		return ReceiverBinding{}, false
	}
	var nominal, init, description *swiftinterface.Decl
	for i := range g.Decls {
		d := &g.Decls[i]
		if !slices.Contains(d.Attributes, "@frozen") && d.Module == "Foundation" && !d.ManglingModuleUnread && len(d.GenericRequirements) == 0 && d.Kind == swiftinterface.KindStruct && d.Name == "Template" && d.ParentType == "URL" && d.Scope == swiftinterface.ScopeType && d.NestedInExtension && d.IsPublic && !d.ParentFrozen && !d.ParentGeneric && !d.GenericParamsUnread && !d.GenericContextUnread && len(d.GenericParams) == 0 && g.manglingModuleOf(d) == "Foundation" {
			if nominal != nil {
				return ReceiverBinding{}, false
			}
			nominal = d
		}
		if templateConstructorDecl(d) && g.manglingModuleOf(d) == "Foundation" {
			if init != nil {
				return ReceiverBinding{}, false
			}
			init = d
		}
		if templateDescriptionDecl(d) {
			if description != nil {
				return ReceiverBinding{}, false
			}
			description = d
		}
	}
	if labels, ok := g.ReceiverInitializers["URL.Template"]; ok && !slices.Equal(labels, []string{""}) {
		return ReceiverBinding{}, false
	}
	if nominal == nil || init == nil || description == nil {
		return ReceiverBinding{}, false
	}
	for _, d := range []*swiftinterface.Decl{nominal, init, description} {
		if ok, _ := d.MacOSAvailability(g.MinimumMacOS); !ok {
			return ReceiverBinding{}, false
		}
	}
	metadata := "$s10Foundation3URLV8TemplateVMa"
	for _, s := range []string{metadata, templateConstructorSymbol, "$s10Foundation3URLV8TemplateV11descriptionSSvg"} {
		if g.Probe(s) != nil {
			return ReceiverBinding{}, false
		}
	}
	property, ok := g.propertyBinding(description, swiftmangle.Struct, false)
	if !ok {
		return ReceiverBinding{}, false
	}
	names, _ := receiverConstructorGoNames("URL.Template", []*swiftinterface.Decl{init})
	if names[init] != "NewURLTemplate" {
		return ReceiverBinding{}, false
	}
	in := InitializerBinding{GoName: names[init], PlanName: "URLTemplateInit", InitIdentity: templateConstructorIdentity, Symbol: templateConstructorSymbol, Params: []string{"string"}, Labels: []string{""}, CallerDestroys: []bool{false}, Failable: true, Plan: swiftcall.Plan{Symbol: templateConstructorSymbol, IndirectResult: true, Args: planPlacements([]string{"string"})}}
	return ReceiverBinding{TypeName: "URL.Template", GoName: "URLTemplate", Kind: swiftmangle.Struct, InitIdentity: in.InitIdentity, Metadata: metadata, Initializer: in.Symbol, InitParams: in.Params, InitLabels: in.Labels, InitCallerDestroys: in.CallerDestroys, Initializers: []InitializerBinding{in}, InitPlan: in.Plan, MetadataPlan: swiftcall.Plan{Symbol: metadata, Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0}}, Properties: []PropertyBinding{property}}, true
}

func emitTemplateConstructor(b *bytes.Buffer, in InitializerBinding, metadata string) {
	b.WriteString("// NewURLTemplate parses a URL template. A rejected template returns nil, nil.\n// The caller owns the returned value and must Close it.\nfunc (lib *Handle) NewURLTemplate(a0 string) (out *URLTemplate,err error) {\nif err:=lib.check();err!=nil{return nil,err}\n")
	fmt.Fprintf(b, "meta,err:=%s.Execute(lib.%s,0,0,nil);if err!=nil{return nil,err}\n", planVar(metadata), symbolVar(metadata))
	b.WriteString("typ,err:=lib.runtime.TypeFromPointer(meta.R1);if err!=nil{return nil,err}\noptType,err:=lib.runtime.OptionalType(typ);if err!=nil{return nil,err}\ninput,err:=swiftstring.FromUTF8(a0);if err!=nil{return nil,err}\nconsumed:=false\ndefer func(){if !consumed{input.Release()}}()\noptVal,err:=swiftruntime.NewManagedValue(optType);if err!=nil{return nil,err}\n")
	fmt.Fprintf(b, "_,err=%s.Execute(lib.%s,0,uintptr(optVal.Pointer()),[]swiftcall.Arg{{Lo:uintptr(input.CountAndFlags),Hi:input.Object,Kind:swiftcall.KindInt}})\n", planVar(in.PlanName), symbolVar(in.PlanName))
	b.WriteString("runtime.KeepAlive(a0);runtime.KeepAlive(lib)\nif err!=nil{optVal.Discard();return nil,err}\nconsumed=true\noptVal.SetInitialized()\ndefer func(){err=errors.Join(err,optVal.Destroy())}()\ntag,err:=typ.SinglePayloadTag(optVal.Pointer(),1);if err!=nil{return nil,err}\nif tag==1{return nil,nil}\nif tag!=0{return nil,fmt.Errorf(\"invalid optional tag %d\",tag)}\nvalue,err:=swiftruntime.NewManagedValue(typ);if err!=nil{return nil,err}\nif err=typ.Take(value.Pointer(),optVal.Pointer());err!=nil{value.Discard();return nil,err}\nvalue.SetInitialized();optVal.Discard()\nreturn &URLTemplate{lib:lib,gen:lib.gen,value:value},nil\n}\n\n")
}
