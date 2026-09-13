package swiftgen

import (
	"bytes"
	"fmt"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

// queryItemsProperty binds the two measured Optional<Array<URLQueryItem>> properties.
// The element wrapper must be constructible and observable in this recipe.
func (g *Generator) queryItemsProperty(d *swiftinterface.Decl) (PropertyBinding, bool) {
	if d.Verdict != swiftinterface.VerdictUnmeasured && d.Verdict != swiftinterface.VerdictDirect {
		return PropertyBinding{}, false
	}
	if g.Module != "Foundation" || g.manglingModuleOf(d) != "Foundation" || g.Selection != nil || d.Scope != swiftinterface.ScopeType || d.ParentType != "URLComponents" || d.ParentKind != swiftinterface.KindStruct || d.ParentFrozen || d.ParentGeneric || d.IsStatic || d.IsThrows || d.IsAsync || d.Kind != swiftinterface.KindVar || (d.Name != "queryItems" && d.Name != "percentEncodedQueryItems") || len(d.Results) != 1 || d.Results[0] != "[Foundation.URLQueryItem]?" || len(d.Accessors) != 2 || !hasAccessor(d, "get") || !hasAccessor(d, "set") {
		return PropertyBinding{}, false
	}
	if labels, ok := g.ReceiverInitializers["URLQueryItem"]; ok && (len(labels) != 2 || labels[0] != "name" || labels[1] != "value") {
		return PropertyBinding{}, false
	}
	if labels, ok := g.ReceiverInitializers["URLComponents"]; ok && len(labels) != 0 {
		return PropertyBinding{}, false
	}
	components := false
	for i := range g.Decls {
		q := &g.Decls[i]
		components = components || q.ParentType == "URLComponents" && q.Scope == swiftinterface.ScopeType && q.Kind == swiftinterface.KindInit && len(q.Params) == 0 && !q.IsThrows && !q.IsAsync && q.InitFailability == swiftinterface.FailableNone && q.Verdict == swiftinterface.VerdictDirect
	}
	if !components || !g.queryItemBindingAvailable() {
		return PropertyBinding{}, false
	}
	property := swiftmangle.Property{Module: "Foundation", Nominal: "URLComponents", NominalKind: swiftmangle.Struct, Name: d.Name, Type: d.Results[0], TypeKinds: g.manglingTypeKinds("Foundation", "URLComponents", d.Results)}
	getter, err := swiftmangle.MangleAccessor(property, swiftmangle.Get)
	if err != nil {
		return PropertyBinding{}, false
	}
	setter, err := swiftmangle.MangleAccessor(property, swiftmangle.Set)
	if err != nil {
		return PropertyBinding{}, false
	}
	if g.Probe(getter) != nil || g.Probe(setter) != nil {
		return PropertyBinding{}, false
	}
	return PropertyBinding{Identity: declIdentity(d), Name: d.Name, GoName: exportedName(d.Name), Getter: getter, Setter: setter, Type: "[]*URLQueryItem", SwiftType: d.Results[0], HasSetter: true, IsComputed: true, queryItems: true,
		GetterPlan: swiftcall.Plan{Symbol: getter, Self: swiftcall.SelfPointer, Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0, Count: 1}},
		SetterPlan: swiftcall.Plan{Symbol: setter, Self: swiftcall.SelfPointer, Args: []swiftcall.ArgSpec{{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1}}}}, true
}

func packageUsesQueryItems(res *Result) bool {
	for _, r := range res.Receivers {
		for _, m := range r.Methods {
			for _, p := range m.Params {
				if p == "[]*URLQueryItem" {
					return true
				}
			}
		}
		for _, p := range r.Properties {
			if p.queryItems {
				return true
			}
		}
	}
	return false
}

func emitQueryItemsProperty(b *bytes.Buffer, receiver ReceiverBinding, p PropertyBinding) {
	fmt.Fprintf(b, "// %s returns owned query items. A nil slice means no query; a nonnil\n// empty slice means an empty query. Close every returned item.\n", p.GoName)
	fmt.Fprintf(b, "func(v *%s) %s() ([]*URLQueryItem,error) {\n if err:=v.check(nil);err!=nil {return nil,err}\n result,err:=%s.Execute(v.lib.%s,uintptr(v.value.Pointer()),0,nil)\n runtime.KeepAlive(v)\n if err!=nil {return nil,err}\n return v.lib.readQueryItems(result.R1)\n}\n", receiver.GoName, p.GoName, planVar(receiver.GoName+p.GoName+"Getter"), symbolVar(receiver.GoName+p.GoName+"Getter"))
	fmt.Fprintf(b, "// Set%s copies its items. The caller keeps ownership of them.\n// A nil slice removes the query; a nonnil empty slice sets an empty query.\n", p.GoName)
	fmt.Fprintf(b, "func(v *%s) Set%s(items []*URLQueryItem) error {\n if err:=v.check(nil);err!=nil {return err}\n var array swiftarray.Value\n var err error\n if items!=nil {array,err=v.lib.makeQueryItems(items);if err!=nil {return err}}\n _,err=%s.Execute(v.lib.%s,uintptr(v.value.Pointer()),0,[]swiftcall.Arg{swiftcall.Int(array.Word())})\n runtime.KeepAlive(v)\n if err!=nil {return errors.Join(err,array.Release())}\n return nil\n}\n", receiver.GoName, p.GoName, planVar(receiver.GoName+p.GoName+"Setter"), symbolVar(receiver.GoName+p.GoName+"Setter"))
}

func emitQueryItemsHelpers(b *bytes.Buffer) {
	b.WriteString(`
// makeQueryItems initializes every native element with its copy witness.
// Validate the call and all sources before allocating uninitialized storage.
func(lib *Handle) makeQueryItems(items []*URLQueryItem) (swiftarray.Value,error) {
 if err:=lib.check();err!=nil {return swiftarray.Value{},err}
 for _,item:=range items {
  if err:=item.check(lib);err!=nil {return swiftarray.Value{},err}
  if item.value.Type().Pointer()!=lib.queryItemType.Pointer() {return swiftarray.Value{},fmt.Errorf("query item metadata mismatch")}
 }
 witness,ok:=lib.queryItemType.VWT()
 if !ok || witness.InitializeWithCopy==0 {return swiftarray.Value{},fmt.Errorf("query item copy witness unavailable")}
 array,err:=lib.queryItemsBuilder.Build(len(items),func(p unsafe.Pointer) {
  for i,item:=range items {
   // Type.Copy can refuse only a missing VWT or copy entry, checked above.
   // Its native copy witness is nonthrowing and initializes one element.
   _ = lib.queryItemType.Copy(swiftarray.ElementPointer(p,i,lib.queryItemsBuilder.Stride()),item.value.Pointer())
  }
 })
 runtime.KeepAlive(items)
 return array,err
}

func(lib *Handle) readQueryItems(word uintptr) (items []*URLQueryItem,err error) {
 if word==0 {return nil,nil}
 array:=lib.queryItemsBuilder.Wrap(word)
 defer func() {
  err=errors.Join(err,array.Release())
  if err!=nil {for _,item:=range items {err=errors.Join(err,item.Close())};items=nil}
 }()
 count,err:=array.Count();if err!=nil {return nil,err}
 items=make([]*URLQueryItem,0,count)
 for i:=0;i<count;i++ {
  p,e:=array.Element(i);if e!=nil {return items,e}
  value,e:=swiftruntime.NewManagedValue(lib.queryItemType);if e!=nil {return items,e}
  if e:=value.InitializeCopy(p);e!=nil {value.Discard();return items,e}
  items=append(items,&URLQueryItem{lib:lib,gen:lib.gen,value:value})
 }
 return items,nil
}
`)
}

func emitQueryItemsVerifyHelper(b *bytes.Buffer, receiver ReceiverBinding, p PropertyBinding) {
	fmt.Fprintf(b, "func swiftVerify%s%s() string {\n v,err:=lib.%s();if err!=nil {panic(err)}\n items,err:=v.%s();if err!=nil {panic(err)}\n if err:=v.Close();err!=nil {panic(err)}\n if items==nil {return \"nil\"}\n for _,item:=range items {if err:=item.Close();err!=nil {panic(err)}}\n return fmt.Sprint(len(items))\n}\n", receiver.GoName, p.GoName, receiver.primaryConstructor(), p.GoName)
}

func (g *Generator) queryItemBindingAvailable() bool {
	constructor, nominal := false, false
	queryGroup := receiverGroup{kind: swiftmangle.Struct, name: "URLQueryItem", manglingModule: "Foundation"}
	for i := range g.Decls {
		q := &g.Decls[i]
		if g.urlQueryItemInitializer(q) {
			constructor = true
			queryGroup.inits = append(queryGroup.inits, q)
		}
		nominal = nominal || q.Kind == swiftinterface.KindStruct && q.Name == "URLQueryItem" && q.IsPublic && g.manglingModuleOf(q) == "Foundation"
		if q.ParentType == "URLQueryItem" && q.Scope == swiftinterface.ScopeType && q.Kind == swiftinterface.KindVar && len(q.Results) == 1 {
			if g.manglingModuleOf(q) == "Foundation" && (q.Name == "name" && q.Results[0] == "Swift.String" || q.Name == "value" && q.Results[0] == "Swift.String?") {
				queryGroup.properties = append(queryGroup.properties, q)
			}
		}
	}
	if !constructor || !nominal {
		return false
	}
	query, _, ok := g.buildReceiverBinding(&queryGroup)
	if !ok {
		return false
	}
	name, value := false, false
	for _, p := range query.Properties {
		name = name || p.Name == "name"
		value = value || p.Name == "value"
	}
	return name && value
}
