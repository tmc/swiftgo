package swiftgen

import (
	"bytes"
	"fmt"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

// urlFileURLWithPathConstructor answers the Go name of the bound
// URL.init(fileURLWithPath:), the constructor the bookmark gates build their
// URL arguments with, or "". It asks every initializer, not the first: which
// one sorts first is alphabetical on the Go name, and
// init(filePath:directoryHint:relativeTo:) sorts ahead of it.
func urlFileURLWithPathConstructor(receivers []ReceiverBinding) string {
	for _, r := range receivers {
		if r.TypeName != "URL" || r.IsClass {
			continue
		}
		for _, in := range r.initializers() {
			if len(in.Params) == 1 && in.Params[0] == "string" && in.Labels[0] == "fileURLWithPath" {
				return in.GoName
			}
		}
	}
	return ""
}

// bindBookmarkWrite admits the measured direct Data argument alongside an
// independently owned URL. Other Data parameters do not inherit this recipe.
func (g *Generator) bindBookmarkWrite(d *swiftinterface.Decl, context *staticContext) (Binding, string, bool) {
	if d.Kind != swiftinterface.KindFunc || !d.IsStatic || d.IsAsync || d.ParentFrozen || d.ParentGeneric || context.module != "Foundation" || context.nominalModule != "Foundation" || context.nominal != "URL" || context.kind != swiftmangle.Struct || d.Name != "writeBookmarkData" || !d.IsThrows || len(d.Results) != 0 || len(d.Params) != 2 {
		return Binding{}, "", false
	}
	for i, p := range d.Params {
		if p.Type != []string{"Foundation.Data", "Foundation.URL"}[i] || p.Label != []string{"", "to"}[i] || p.InOut || p.Ownership != "" || p.Escaping {
			return Binding{}, "", false
		}
	}
	if _, ok := g.cachedFoundationDataBinding(); !ok {
		return Binding{}, "", false
	}
	if receivers, _ := g.receiverBindings(); urlFileURLWithPathConstructor(receivers) == "" {
		return Binding{}, "", false
	}
	symbol, err := swiftmangle.MangleFunc(swiftmangle.Func{Module: "Foundation", Nominal: "URL", NominalKind: swiftmangle.Struct, Name: d.Name, Static: true, Throws: true, Params: []string{"Foundation.Data", "Foundation.URL"}, Labels: []string{"", "to"}, TypeKinds: g.typeKinds([]string{"Foundation.Data", "Foundation.URL"})})
	if err != nil {
		return Binding{}, "cannot be mangled: " + err.Error(), true
	}
	if ok, why := d.MacOSAvailability(g.MinimumMacOS); !ok {
		return Binding{}, "unavailable: " + why, true
	}
	if err := g.Probe(symbol); err != nil {
		return Binding{}, "symbol " + symbol + " does not resolve: " + err.Error(), true
	}
	plan := swiftcall.Plan{Symbol: symbol, Args: []swiftcall.ArgSpec{{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1, Count: 2}, {Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 2, Stack: -1}}, Throws: true, Result: swiftcall.ResultSpec{Kind: swiftcall.ResultNone}}
	if err := plan.Validate(); err != nil {
		return Binding{}, fmt.Sprintf("no executable call plan: %v", err), true
	}
	return Binding{GoName: "URLWriteBookmarkData", SwiftName: d.Name, SwiftReceiver: "Foundation.URL", StaticMethod: true, Symbol: symbol, Params: []string{"*Data", "*URL"}, Labels: []string{"", "to"}, Throws: true, Plan: plan, bookmarkWrite: true}, "", true
}

func emitBookmarkWrite(b *bytes.Buffer) {
	b.WriteString(`// URLWriteBookmarkData writes data as a bookmark file at url.
// Data is borrowed as two direct words; URL is borrowed by its storage address.
// Symbol: $s10Foundation3URLV17writeBookmarkData_2toyAA0E0V_ACtKFZ
func (lib *Handle) URLWriteBookmarkData(data *Data, url *URL) error {
 if err := lib.check(); err != nil { return err }
 if err := data.check(lib); err != nil { return err }
 if err := url.check(lib); err != nil { return err }
 copy, arg, err := lib.dataArgument(data)
 if err != nil { return err }
 defer func() { _ = copy.Destroy() }()
 args := []swiftcall.Arg{arg, swiftcall.Int(uintptr(url.value.Pointer()))}
 return swiftruntime.WithAutoreleasePool(func() error {
 result, err := planURLWriteBookmarkData.Execute(lib.symURLWriteBookmarkData,0,0,args)
 runtime.KeepAlive(url)
 if err != nil { return err }
 if result.Err != 0 {
  thrown := swiftruntime.ExtractError(result.Err)
  lib.runtime.ErrorRelease(result.Err)
  return fmt.Errorf("write bookmark data: %w",thrown)
 }
 return nil
 })
}

// dataArgument makes an independent VWT copy before exposing the two words
// this concrete Data convention passes. Metadata sizes the storage; the ABI
// measurement, not its size, establishes the two-word register convention.
func (lib *Handle) dataArgument(data *Data) (*swiftruntime.ManagedValue, swiftcall.Arg, error) {
 if err := lib.check(); err != nil { return nil, swiftcall.Arg{}, err }
 if err := data.check(lib); err != nil { return nil, swiftcall.Arg{}, err }
 typ := data.value.Type()
 if layout := typ.Layout(); layout.Size != 16 || layout.Alignment > 8 { return nil, swiftcall.Arg{}, fmt.Errorf("data argument: unexpected layout %+v",layout) }
 copy, err := swiftruntime.NewManagedValue(typ)
 if err != nil { return nil, swiftcall.Arg{}, err }
 if err := typ.Copy(copy.Pointer(),data.value.Pointer()); err != nil { copy.Discard(); return nil, swiftcall.Arg{}, err }
 runtime.KeepAlive(data)
 copy.SetInitialized()
 words := *(*[2]uintptr)(copy.Pointer())
 return copy, swiftcall.Arg{Lo:words[0],Hi:words[1],Kind:swiftcall.KindInt}, nil
}

`)
}
