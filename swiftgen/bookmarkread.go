package swiftgen

import (
	"bytes"
	"fmt"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

// bindBookmarkRead admits the measured borrowed URL and owned Data result.
// Other static methods do not inherit this recipe.
func (g *Generator) bindBookmarkRead(d *swiftinterface.Decl, context *staticContext) (Binding, string, bool) {
	if d.Kind != swiftinterface.KindFunc || !d.IsStatic || d.IsAsync || d.ParentFrozen || d.ParentGeneric || context.module != "Foundation" || context.nominalModule != "Foundation" || context.nominal != "URL" || context.kind != swiftmangle.Struct || d.Name != "bookmarkData" || !d.IsThrows || len(d.Results) != 1 || d.Results[0] != "Foundation.Data" || len(d.Params) != 1 {
		return Binding{}, "", false
	}
	for i, p := range d.Params {
		if p.Type != []string{"Foundation.URL"}[i] || p.Label != []string{"withContentsOf"}[i] || p.InOut || p.Ownership != "" || p.Escaping {
			return Binding{}, "", false
		}
	}
	if _, ok := g.cachedFoundationDataBinding(); !ok {
		return Binding{}, "", false
	}
	receivers, _ := g.receiverBindings()
	found := false
	for _, r := range receivers {
		if r.TypeName == "URL" && !r.IsClass && len(r.InitParams) == 1 && r.InitParams[0] == "string" && r.InitLabels[0] == "fileURLWithPath" {
			found = true
		}
	}
	if !found {
		return Binding{}, "", false
	}
	symbol, err := swiftmangle.MangleFunc(swiftmangle.Func{Module: "Foundation", Nominal: "URL", NominalKind: swiftmangle.Struct, Name: d.Name, Static: true, Throws: true, Params: []string{"Foundation.URL"}, Labels: []string{"withContentsOf"}, Result: "Foundation.Data", TypeKinds: g.typeKinds([]string{"Foundation.Data", "Foundation.URL"})})
	if err != nil {
		return Binding{}, "cannot be mangled: " + err.Error(), true
	}
	if ok, why := d.MacOSAvailability(g.MinimumMacOS); !ok {
		return Binding{}, "unavailable: " + why, true
	}
	if err := g.Probe(symbol); err != nil {
		return Binding{}, "symbol " + symbol + " does not resolve: " + err.Error(), true
	}
	plan := swiftcall.Plan{Symbol: symbol, Args: []swiftcall.ArgSpec{{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1}}, Throws: true, Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Count: 2}}
	if err := plan.Validate(); err != nil {
		return Binding{}, fmt.Sprintf("no executable call plan: %v", err), true
	}
	return Binding{GoName: "URLBookmarkDataWithContentsOf", SwiftName: d.Name, SwiftReceiver: "Foundation.URL", StaticMethod: true, Symbol: symbol, Params: []string{"*URL"}, Labels: []string{"withContentsOf"}, Result: "*Data", Throws: true, Plan: plan, bookmarkRead: true}, "", true
}

func emitBookmarkRead(b *bytes.Buffer) {
	b.WriteString(`// URLBookmarkDataWithContentsOf reads the bookmark data stored at url.
// The caller owns the returned Data and must Close it.
func (lib *Handle) URLBookmarkDataWithContentsOf(url *URL) (*Data, error) {
 var data *Data
 err := swiftruntime.WithAutoreleasePool(func() error {
  var err error
  data, err = lib.readBookmarkData(url)
  return err
 })
 return data, err
}

func (lib *Handle) readBookmarkData(url *URL) (*Data, error) {
 if err := lib.check(); err != nil { return nil, err }
 if err := url.check(lib); err != nil { return nil, err }
 meta, err := planDataMetadata.Execute(lib.symDataMetadata,0,0,nil)
 if err != nil { return nil,err }
 typ, err := lib.runtime.TypeFromPointer(meta.R1)
 if err != nil { return nil,err }
`)
	emitDirectResultGuard(b, 2, "typ", "bookmark data result: unexpected layout %v")
	b.WriteString(`value, err := swiftruntime.NewManagedValue(typ)
 if err != nil { return nil,err }
 args := []swiftcall.Arg{swiftcall.Int(uintptr(url.value.Pointer()))}
 result, err := planURLBookmarkDataWithContentsOf.Execute(lib.symURLBookmarkDataWithContentsOf,0,0,args)
 runtime.KeepAlive(url)
 if err != nil { value.Discard(); return nil,err }
 if result.Err != 0 {
  value.Discard()
  thrown := swiftruntime.ExtractError(result.Err)
  lib.runtime.ErrorRelease(result.Err)
  return nil,fmt.Errorf("read bookmark data: %w",thrown)
 }
`)
	emitDirectResultStore(b, 2, "value", "result")
	b.WriteString(`value.SetInitialized()
 return &Data{lib:lib,gen:lib.gen,value:value},nil
}

`)
}
