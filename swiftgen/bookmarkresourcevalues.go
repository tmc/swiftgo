package swiftgen

import (
	"bytes"
	_ "embed"
	"fmt"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

const bookmarkResourceValuesSymbol = "$s10Foundation3URLV14resourceValues7forKeys16fromBookmarkDataAA011URLResourceD0VSgShySo16NSURLResourceKeyaG_AA0I0VtFZ"

// bindBookmarkResourceValues admits this exact static borrowed Set/Data call.
// Live IR has no self or error parameter: the thin metatype in SIL is erased.
// The result is owned Optional storage, whose payload is projected by witnesses.
func (g *Generator) bindBookmarkResourceValues(d *swiftinterface.Decl, c *staticContext) (Binding, string, bool) {
	if g.Selection != nil || g.Module != "Foundation" || !d.IsPublic || d.Kind != swiftinterface.KindFunc || d.Name != "resourceValues" || d.ParentType != "URL" || g.manglingModuleOf(d) != "Foundation" || !d.IsStatic || d.IsAsync || d.IsThrows || d.IsMutating || d.ParentFrozen || d.ParentGeneric || d.GenericParamsUnread || d.GenericContextUnread || len(d.GenericParams) > 0 || c.module != "Foundation" || c.nominalModule != "Foundation" || c.nominal != "URL" || c.kind != swiftmangle.Struct || len(d.Params) != 2 || len(d.Results) != 1 || d.Results[0] != "Foundation.URLResourceValues?" {
		return Binding{}, "", false
	}
	for i, p := range d.Params {
		if p.Type != []string{urlResourceKeySet, "Foundation.Data"}[i] || p.Label != []string{"forKeys", "fromBookmarkData"}[i] || p.InOut || p.Escaping || p.Ownership != "" {
			return Binding{}, "", false
		}
	}
	if _, ok := g.cachedFoundationDataBinding(); !ok {
		return Binding{}, "", false
	}
	if receivers, _ := g.receiverBindings(); urlFileURLWithPathConstructor(receivers) == "" || !receiverNamed(receivers, "URLResourceValues") {
		return Binding{}, "", false
	}
	owned, ok := g.ownedValueFor("Foundation.URLResourceValues")
	if !ok {
		return Binding{}, "", false
	}
	if ok, why := d.MacOSAvailability(g.MinimumMacOS); !ok {
		return Binding{}, "unavailable: " + why, true
	}
	if err := g.Probe(bookmarkResourceValuesSymbol); err != nil {
		return Binding{}, "symbol " + bookmarkResourceValuesSymbol + " does not resolve: " + err.Error(), true
	}
	plan := swiftcall.Plan{Symbol: bookmarkResourceValuesSymbol, IndirectResult: true, Args: []swiftcall.ArgSpec{{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1}, {Kind: swiftcall.KindInt, Width: 8, Count: 2, Align: 8, Reg: 1, Stack: -1}}}
	if err := plan.Validate(); err != nil {
		return Binding{}, fmt.Sprintf("no executable call plan: %v", err), true
	}
	return Binding{GoName: "URLResourceValuesForKeysFromBookmarkData", SwiftName: d.Name, SwiftReceiver: "Foundation.URL", StaticMethod: true, Symbol: bookmarkResourceValuesSymbol, Params: []string{"[]string", "*Data"}, Labels: []string{"forKeys", "fromBookmarkData"}, Result: "*" + owned.GoName, ValueResult: owned.TypeName, ValueResultGo: owned.GoName, OwnedValue: owned, OptionalValue: true, Plan: plan, bookmarkResourceValues: true}, "", true
}

func emitBookmarkResourceValues(b *bytes.Buffer, bind Binding) {
	out := bind.ValueResultGo
	fmt.Fprintf(b, `// %s reads bookmarked resource values for raw resource keys.
// The result is nil if Foundation returns none. The caller owns a non-nil result
// and must Close it. Input Data is borrowed and remains the caller's.
func (lib *Handle) %s(keys []string, data *Data) (*%s,error) {
 if err:=lib.check();err!=nil{return nil,err}
 if err:=data.check(lib);err!=nil{return nil,err}
 var out *%s
 err:=swiftruntime.WithAutoreleasePool(func() error {
  var err error
  out,err=lib.bookmarkResourceValues(keys,data)
  return err
 })
 return out,err
}

func (lib *Handle) bookmarkResourceValues(keys []string, data *Data) (*%s,error) {
 set,err:=swifthashed.NewURLResourceKeySet(keys)
 if err!=nil{return nil,err};defer set.Close()
 args:=[]swiftcall.Arg{swiftcall.Int(set.Word())}
`, bind.GoName, bind.GoName, out, out, out)
	emitDataArg(b, "data", "lib", 1, "return nil,err")
	fmt.Fprintf(b, `meta,err:=%s.Execute(lib.%s,0,0,nil)
 if err!=nil{return nil,err}
 typ,err:=lib.runtime.TypeFromPointer(meta.R1)
 if err!=nil{return nil,err}
 optType,err:=lib.runtime.OptionalType(typ)
 if err!=nil{return nil,err}
 optVal,err:=swiftruntime.NewManagedValue(optType)
 if err!=nil{return nil,err}
 _,err=%s.Execute(lib.%s,0,uintptr(optVal.Pointer()),args)
 runtime.KeepAlive(data)
 if err!=nil{optVal.Discard();return nil,err}
 optVal.SetInitialized()
`, planVar("OwnedMetadata"+out), symbolVar("OwnedMetadata"+out), planVar(bind.GoName), symbolVar(bind.GoName))
	emitOptionalOwnedResultTail(b, out, "lib")
	b.WriteString("}\n\n")
}

//go:embed bookmarkresourcevalues_gate_test.go.txt
var bookmarkResourceValuesGate string

func packageUsesBookmarkResourceValues(res *Result) bool {
	for _, b := range res.Bound {
		if b.bookmarkResourceValues {
			return true
		}
	}
	return false
}
