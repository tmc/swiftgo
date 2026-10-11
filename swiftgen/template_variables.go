package swiftgen

import (
	"bytes"
	"fmt"
	"slices"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
)

const templateVariablesIdentity = "Foundation.ext:URL.init?(template: Foundation.URL.Template, variables: [Foundation.URL.Template.VariableName : Foundation.URL.Template.Value])"
const templateVariablesSymbol = "$s10Foundation3URLV8template9variablesACSgAC8TemplateV_SDyAH12VariableNameVAH5ValueVGtcfC"

func templateVariablesDecl(d *swiftinterface.Decl) bool {
	if !d.IsPublic || d.Module != "Foundation" || d.ManglingModuleUnread || (d.ManglingModule != "" && d.ManglingModule != "Foundation") || (d.ExtensionManglingModule != "" && d.ExtensionManglingModule != "Foundation") || declIdentity(d) != templateVariablesIdentity || d.Kind != swiftinterface.KindInit || d.Scope != swiftinterface.ScopeExtension || d.ParentType != "Foundation.URL" || d.ExtensionRawTarget != "Foundation.URL" || d.ExtensionModule != "Foundation" || d.ExtensionNominal != "URL" || !d.ExtensionQualified || d.ExtensionNested || d.ExtensionConformance || d.ExtensionGeneric || d.ExtensionWhere || d.IsStatic || d.IsMutating || d.IsThrows || d.IsAsync || d.ParentFrozen || d.ParentGeneric || d.GenericParamsUnread || d.GenericContextUnread || len(d.GenericParams) != 0 || len(d.GenericRequirements) != 0 || len(d.ExtensionRequirements) != 0 || len(d.Params) != 2 || len(d.Results) != 0 || d.InitFailability != swiftinterface.FailableOptional {
		return false
	}
	for _, p := range d.Params {
		if p.Ownership != "" || p.InOut || p.Escaping {
			return false
		}
	}
	return d.Params[0].Label == "template" && d.Params[0].Type == "Foundation.URL.Template" && d.Params[1].Label == "variables" && d.Params[1].Type == "[Foundation.URL.Template.VariableName : Foundation.URL.Template.Value]"
}

func (g *Generator) addTemplateVariables(r *ReceiverBinding) {
	if g.Module != "Foundation" || g.Selection != nil || r.TypeName != "URL" || r.IsClass || len(r.Initializers) == 0 {
		return
	}
	if labels := g.ReceiverInitializers["URL"]; labels != nil && !slices.Equal(labels, []string{"template", "variables"}) {
		return
	}
	if _, ok := g.foundationTemplateBinding(); !ok {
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
		if !templateVariablesDecl(d) || g.manglingModuleOf(d) != "Foundation" {
			continue
		}
		if ok, _ := d.MacOSAvailability(g.MinimumMacOS); !ok || g.Probe(templateVariablesSymbol) != nil {
			continue
		}
		names, _ := receiverConstructorGoNames("URL", []*swiftinterface.Decl{seed, d})
		name := names[d]
		if name == "" {
			continue
		}
		r.Initializers = append(r.Initializers, InitializerBinding{templateVariables: true, GoName: name, PlanName: name, InitIdentity: templateVariablesIdentity, Symbol: templateVariablesSymbol, Params: []string{"*URLTemplate", "[]URLTemplateVariable"}, Labels: []string{"template", "variables"}, CallerDestroys: []bool{false, false}, Failable: true, Plan: swiftcall.Plan{Symbol: templateVariablesSymbol, IndirectResult: true, Args: []swiftcall.ArgSpec{{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1}, {Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1}}}})
	}
}

func packageUsesTemplateVariables(r *Result) bool {
	for _, receiver := range r.Receivers {
		for _, in := range receiver.initializers() {
			if in.templateVariables {
				return true
			}
		}
	}
	return false
}

func emitTemplateVariables(b *bytes.Buffer, in InitializerBinding, metadata string) {
	b.WriteString(`// URLTemplateVariable is one template dictionary entry. Name and Value must
// be live values from the Handle constructing the URL.
type URLTemplateVariable struct {
 Name *URLTemplateVariableName
 Value *URLTemplateValue
}
`)
	fmt.Fprintf(b, "// %s expands template with variables. Swift-equal duplicate names return an error.\n// A rejected URL returns nil, nil. The caller must Close the returned URL.\nfunc (lib *Handle) %s(template *URLTemplate,variables []URLTemplateVariable)(out *URL,err error){\n", in.GoName, in.GoName)
	b.WriteString(`if err=lib.check();err!=nil{return nil,err}
if err=template.check(lib);err!=nil{return nil,err}
for i,entry:=range variables{
 if err=entry.Name.check(lib);err!=nil{return nil,fmt.Errorf("variable %d name: %w",i,err)}
 if err=entry.Value.check(lib);err!=nil{return nil,fmt.Errorf("variable %d value: %w",i,err)}
}
for i,entry:=range variables{for j:=0;j<i;j++{
 equal,e:=lib.URLTemplateVariableNameEquals(entry.Name,variables[j].Name);if e!=nil{return nil,e}
 if equal{return nil,fmt.Errorf("duplicate variable names at %d and %d",j,i)}
}}
const keyName="10Foundation3URLV8TemplateV12VariableNameV"
const valueName="10Foundation3URLV8TemplateV5ValueV"
key,err:=lib.runtime.TypeByMangledName(keyName);if err!=nil{return nil,err}
valueType,err:=lib.runtime.TypeByMangledName(valueName);if err!=nil{return nil,err}
pair,err:=lib.runtime.TypeByMangledName(keyName+"_"+valueName+"t");if err!=nil{return nil,err}
arrayType,err:=lib.runtime.TypeByMangledName("Say"+keyName+"_"+valueName+"tG");if err!=nil{return nil,err}
dictType,err:=lib.runtime.TypeByMangledName("SDy"+keyName+valueName+"G");if err!=nil{return nil,err}
protocol,err:=lib.runtime.ProtocolBySymbol("$sSHMp");if err!=nil{return nil,err}
witness,ok:=key.Conformance(protocol);if !ok||witness==0{return nil,fmt.Errorf("missing VariableName Hashable conformance")}
// The arm64 tuple metadata header and records were measured with swiftc IR.
// Validate both actual element identities, offsets, and VWT layout before use.
p:=unsafe.Add(nil,pair.Pointer())
if pair.Kind()!=swiftruntime.KindTuple||*(*uint64)(unsafe.Add(p,8))!=2{return nil,fmt.Errorf("invalid dictionary pair metadata")}
var offsets [2]uintptr
for i,t:=range []swiftruntime.Type{key,valueType}{
 record:=unsafe.Add(p,24+16*i)
 if *(*uintptr)(record)!=t.Pointer(){return nil,fmt.Errorf("dictionary pair element %d metadata mismatch",i)}
 offsets[i]=uintptr(*(*uint32)(unsafe.Add(record,8)))
 if offsets[i]+t.Layout().Size>pair.Layout().Size||offsets[i]%t.Layout().Alignment!=0{return nil,fmt.Errorf("dictionary pair element %d layout mismatch",i)}
}
if pair.Layout().Alignment!=8||pair.Layout().Stride!=40||offsets[0]+key.Layout().Size>offsets[1]||offsets[0]!=0||offsets[1]!=16||pair.Layout().Size!=40||key.Layout().Size!=16||valueType.Layout().Size!=24{return nil,fmt.Errorf("unmeasured dictionary pair layout")}
for _,t:=range []swiftruntime.Type{key,valueType,pair,arrayType,dictType,template.value.Type()}{
 w,ok:=t.VWT();if !ok||w.InitializeWithCopy==0||w.Destroy==0{return nil,fmt.Errorf("missing dictionary input value witnesses")}
}
if dictType.Layout().Size!=8||arrayType.Layout().Size!=8{return nil,fmt.Errorf("unmeasured dictionary register layout")}
dictInit,err:=lib.runtime.Symbol("$sSD17dictionaryLiteralSDyxq_Gx_q_td_tcfC");if err!=nil{return nil,err}
allocator,err:=swiftarray.NewAllocator();if err!=nil{return nil,err}
`)
	fmt.Fprintf(b, "meta,err:=%s.Execute(lib.%s,0,0,nil);if err!=nil{return nil,err}\n", planVar(metadata), symbolVar(metadata))
	b.WriteString(`urlType,err:=lib.runtime.TypeFromPointer(meta.R1);if err!=nil{return nil,err}
optionalType,err:=lib.runtime.OptionalType(urlType);if err!=nil{return nil,err}
optional,err:=swiftruntime.NewManagedValue(optionalType);if err!=nil{return nil,err}
defer func(){err=errors.Join(err,optional.Destroy())}()
templateCopy,err:=swiftruntime.NewManagedValue(template.value.Type());if err!=nil{return nil,err}
defer func(){err=errors.Join(err,templateCopy.Destroy())}()
if err=templateCopy.InitializeCopy(template.value.Pointer());err!=nil{return nil,err}
// Scratch pairs are individually initialized and destroyed before array allocation.
pairs:=make([]*swiftruntime.ManagedValue,0,len(variables))
defer func(){for _,p:=range pairs{err=errors.Join(err,p.Destroy())}}()
for _,entry:=range variables{
 pairValue,e:=swiftruntime.NewManagedValue(pair);if e!=nil{return nil,e}
 if e=key.Copy(unsafe.Add(pairValue.Pointer(),offsets[0]),entry.Name.value.Pointer());e!=nil{pairValue.Discard();return nil,e}
 if e=valueType.Copy(unsafe.Add(pairValue.Pointer(),offsets[1]),entry.Value.value.Pointer());e!=nil{key.Destroy(unsafe.Add(pairValue.Pointer(),offsets[0]));pairValue.Discard();return nil,e}
 pairValue.SetInitialized();pairs=append(pairs,pairValue)
}
array,slots,err:=allocator.Allocate(pair,len(pairs));if err!=nil{return nil,err}
// Copy cannot fail after the immutable VWT checks above. No fallible operation
// occurs until all Array elements have been initialized.
for i,p:=range pairs{_ = pair.Copy(unsafe.Add(slots,uintptr(i)*pair.Layout().Stride),p.Pointer())}
var pin runtime.Pinner
pin.Pin(&array);defer pin.Unpin()
a:=[7]uintptr{array,key.Pointer(),valueType.Pointer(),witness}
dictionary,_,_,_,err:=swiftcall.Call(dictInit,0,&a,4)
if err!=nil{err=errors.Join(err,arrayType.Destroy(unsafe.Pointer(&array)));return nil,err}
// dictionaryLiteral consumes the completed Array; URL consumes the dictionary.
pin.Pin(&dictionary)
consumed:=false
defer func(){if !consumed{err=errors.Join(err,dictType.Destroy(unsafe.Pointer(&dictionary)))}}()
`)
	fmt.Fprintf(b, "_,err=%s.Execute(lib.%s,0,uintptr(optional.Pointer()),[]swiftcall.Arg{swiftcall.Int(uintptr(templateCopy.Pointer())),swiftcall.Int(dictionary)})\n", planVar(in.PlanName), symbolVar(in.PlanName))
	b.WriteString(`runtime.KeepAlive(variables);runtime.KeepAlive(template);runtime.KeepAlive(lib)
if err!=nil{optional.Discard();return nil,err}
consumed=true;templateCopy.Discard();optional.SetInitialized()
tag,err:=urlType.SinglePayloadTag(optional.Pointer(),1);if err!=nil{return nil,err}
if tag==1{return nil,nil};if tag!=0{return nil,fmt.Errorf("invalid optional URL tag %d",tag)}
result,err:=swiftruntime.NewManagedValue(urlType);if err!=nil{return nil,err}
if err=result.InitializeCopy(optional.Pointer());err!=nil{result.Discard();return nil,err}
return &URL{lib:lib,gen:lib.gen,value:result},nil
}

`)
}
