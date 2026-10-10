package swiftgen

import (
	"bytes"
	"fmt"

	"github.com/tmc/swiftgo/swiftinterface"
)

// urlBookmarkResolutionSymbol is measured from live Swift SIL and IR. The
// imported options alias is NSURL.BookmarkResolutionOptions in the symbol;
// Data is two borrowed direct words, URL? borrowed indirect, and Bool inout.
const urlBookmarkResolutionSymbol = "$s10Foundation3URLV21resolvingBookmarkData7options10relativeTo08bookmarkE7IsStaleAcA0E0Vh_So30NSURLBookmarkResolutionOptionsVACSghSbztKcfC"

func (g *Generator) urlBookmarkResolutionInitializer(d *swiftinterface.Decl) bool {
	if g.Module != "Foundation" || g.Selection != nil || d.Kind != swiftinterface.KindInit || !d.IsPublic || d.ParentType != "URL" || d.ParentKind != swiftinterface.KindStruct || d.ParentFrozen || d.ParentGeneric || d.GenericParamsUnread || d.GenericContextUnread || len(d.GenericParams) != 0 || d.InitFailability != swiftinterface.FailableNone || !d.IsThrows || d.IsAsync || len(d.Params) != 4 || g.manglingModuleOf(d) != "Foundation" {
		return false
	}
	labels := []string{"resolvingBookmarkData", "options", "relativeTo", "bookmarkDataIsStale"}
	types := []string{"Foundation.Data", "Foundation.URL.BookmarkResolutionOptions", "Foundation.URL?", "Swift.Bool"}
	ownership := []string{"__shared", "", "__shared", ""}
	for i, p := range d.Params {
		if p.Label != labels[i] || p.Type != types[i] || p.InOut != (i == 3) || p.Escaping || p.Ownership != ownership[i] {
			return false
		}
	}
	if ok, _ := d.MacOSAvailability(g.MinimumMacOS); !ok {
		return false
	}
	_, ok := g.cachedFoundationDataBinding()
	return ok
}

func emitURLBookmarkResolution(b *bytes.Buffer, in InitializerBinding, metadataName string) {
	fmt.Fprintf(b, `// %s resolves bookmark data. options carries the SDK's UInt option bits.
// relativeTo may be nil. stale must be non-nil and is updated even on a Swift
// throw, mirroring the inout argument. The caller owns the returned URL.
func (lib *Handle) %s(a0 *Data, a1 uint64, a2 *URL, a3 *bool) (*URL, error) {
 if err := lib.check(); err != nil { return nil,err }
 if a3 == nil { return nil,fmt.Errorf("bookmark resolution: nil stale output") }
 var output *URL
 err := swiftruntime.WithAutoreleasePool(func() error {
  var err error
  output,err = lib.resolveBookmarkData(a0,a1,a2,a3)
  return err
 })
 return output,err
}

func (lib *Handle) resolveBookmarkData(a0 *Data, a1 uint64, a2 *URL, a3 *bool) (*URL,error) {
 meta,err := %s.Execute(lib.%s,0,0,nil)
 if err!=nil{return nil,err}
 args:=make([]swiftcall.Arg,0,4)
`, in.GoName, in.GoName, planVar(metadataName), symbolVar(metadataName))
	emitDataArg(b, "a0", "lib", 0, "return nil,err")
	b.WriteString("args=append(args,swiftcall.Int(uintptr(a1)))\n")
	// Reuse the measured borrowed Optional<Self> witness storage.
	b.WriteString("base0:=a2\n")
	emitReceiverArgs(b, []string{"*URL"}, "base", "nil", []bool{true}, "URL", "lib")
	fmt.Fprintf(b, `stale:=byte(0)
 if *a3 { stale=1 }
 var stalePin runtime.Pinner
 stalePin.Pin(&stale)
 defer stalePin.Unpin()
 args=append(args,swiftcall.Int(uintptr(unsafe.Pointer(&stale))))
 typ,err:=lib.runtime.TypeFromPointer(meta.R1)
 if err!=nil{return nil,err}
 value,err:=swiftruntime.NewManagedValue(typ)
 if err!=nil{return nil,err}
 result,err:=%s.Execute(lib.%s,meta.R1,uintptr(value.Pointer()),args)
 runtime.KeepAlive(a0);runtime.KeepAlive(a2);runtime.KeepAlive(&stale)
 if err!=nil{value.Discard();return nil,err}
 *a3=stale!=0
 if result.Err!=0 {
  value.Discard()
  thrown:=swiftruntime.ExtractError(result.Err)
  lib.runtime.ErrorRelease(result.Err)
  return nil,fmt.Errorf("bookmark resolution: %%w",thrown)
 }
 value.SetInitialized()
 return &URL{lib:lib,gen:lib.gen,value:value},nil
}

`, planVar(in.PlanName), symbolVar(in.PlanName))
}
