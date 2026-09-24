package swiftgen

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

// foundationDataBinding is the measured Foundation.Data recipe for the
// macOS arm64 caller. Data is frozen, but its initializer parameters do not
// describe its two-word result. Caller IR in TestDirectReceiverInitializer
// checks both constructors; TestFoundationDataSDKRoundTrip checks direct self.
// No other frozen type, overload or inlinable declaration inherits this rule.
func (g *Generator) foundationDataBinding() (ReceiverBinding, bool) {
	if g.Module != "Foundation" || g.Header.Module != "Foundation" || (g.Header.Platform != "macos" && g.Header.Platform != "macosx") ||
		(g.Header.Architecture != "arm64" && g.Header.Architecture != "arm64e") {
		return ReceiverBinding{}, false
	}
	var selected [5]*swiftinterface.Decl
	members := make(map[string][]string)
	symbols := []string{
		"$s10Foundation4DataV5countACSi_tcfC",
		"$s10Foundation4DataV9repeating5countACs5UInt8V_SitcfC",
		"$s10Foundation4DataV5countSivg",
		"$s10Foundation4DataVys5UInt8VSicig",
		"$s10Foundation4DataV6appendyyACF",
	}
	for i := range g.Decls {
		d := &g.Decls[i]
		if d.Scope != swiftinterface.ScopeType || d.ParentType != "Data" || d.ParentKind != swiftinterface.KindStruct || !d.ParentFrozen || d.ParentGeneric || !d.IsPublic || !d.ParentPublic ||
			g.manglingModuleOf(d) != "Foundation" || d.IsStatic || d.IsThrows || d.IsAsync || len(d.GenericParams) != 0 || d.GenericParamsUnread || d.GenericContextUnread {
			continue
		}
		if ok, _ := d.MacOSAvailability(g.MinimumMacOS); !ok {
			continue
		}
		// The initializers and getters are printed @inlinable; append
		// carries a mutating-self verdict. Their public entry points and
		// distinct conventions are measured by compiler probes.
		if d.Verdict != swiftinterface.VerdictInlinable && d.Verdict != swiftinterface.VerdictMutatingSelf {
			continue
		}
		params := func(labels, types []string) bool {
			if len(d.Params) != len(types) {
				return false
			}
			for j, p := range d.Params {
				if p.Label != labels[j] || g.resolveAlias(p.Type) != types[j] || p.InOut || p.Ownership != "" {
					return false
				}
			}
			return true
		}
		n := -1
		switch {
		case d.Kind == swiftinterface.KindInit && params([]string{"count"}, []string{"Swift.Int"}):
			n = 0
		case d.Kind == swiftinterface.KindInit && params([]string{"repeating", "count"}, []string{"Swift.UInt8", "Swift.Int"}):
			n = 1
		case d.Kind == swiftinterface.KindVar && d.Name == "count" && len(d.Results) == 1 && d.Results[0] == "Swift.Int":
			n = 2
		case d.Kind == swiftinterface.KindSubscript && params([]string{""}, []string{"Swift.Int"}) && len(d.Results) == 1 && d.Results[0] == "Swift.UInt8":
			n = 3
		}
		if d.Kind == swiftinterface.KindFunc && d.Name == "append" && d.IsMutating && d.Verdict == swiftinterface.VerdictMutatingSelf && len(d.Results) == 0 && params([]string{""}, []string{"Foundation.Data"}) {
			n = 4
		}
		if n < 0 || (n != 4 && (d.IsMutating || d.Verdict != swiftinterface.VerdictInlinable)) {
			continue
		}
		if (n == 2 || n == 3) && strings.Join(d.Accessors, ",") != "get,set" {
			continue
		}
		selected[n] = d
		members[declIdentity(d)] = []string{symbols[n]}
	}
	for i, d := range selected {
		if d == nil || g.Probe(symbols[i]) != nil {
			return ReceiverBinding{}, false
		}
	}
	metadata := "$s10Foundation4DataVMa"
	if g.Probe(metadata) != nil {
		return ReceiverBinding{}, false
	}
	word := func(reg, width int) swiftcall.ArgSpec {
		return swiftcall.ArgSpec{Kind: swiftcall.KindInt, Reg: reg, Stack: -1, Width: width, Align: width}
	}
	owned := swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Count: 2}
	integer := swiftcall.ResultSpec{Kind: swiftcall.ResultInt}
	inits := []InitializerBinding{
		{GoName: "NewDataWithCount", PlanName: "DataCountInit", InitIdentity: declIdentity(selected[0]), Symbol: symbols[0], Params: []string{"int"}, Labels: []string{"count"}, nonnegative: []int{0},
			Plan: swiftcall.Plan{Symbol: symbols[0], Args: []swiftcall.ArgSpec{word(0, 8)}, Result: owned}},
		{GoName: "NewDataWithRepeatingCount", PlanName: "DataRepeatInit", InitIdentity: declIdentity(selected[1]), Symbol: symbols[1], Params: []string{"uint8", "int"}, Labels: []string{"repeating", "count"}, nonnegative: []int{1},
			Plan: swiftcall.Plan{Symbol: symbols[1], Args: []swiftcall.ArgSpec{word(0, 1), word(1, 8)}, Result: owned}},
	}
	return ReceiverBinding{
		TypeName: "Data", GoName: "Data", Kind: swiftmangle.Struct, Metadata: metadata,
		MetadataPlan: swiftcall.Plan{Symbol: metadata, Result: integer},
		InitIdentity: inits[0].InitIdentity, Initializer: inits[0].Symbol, InitParams: inits[0].Params, InitLabels: inits[0].Labels, InitPlan: inits[0].Plan, Initializers: inits,
		Properties:      []PropertyBinding{{Identity: declIdentity(selected[2]), Name: "count", GoName: "Count", Type: "int", Getter: symbols[2], GetterPlan: swiftcall.Plan{Symbol: symbols[2], Args: []swiftcall.ArgSpec{word(0, 8), word(1, 8)}, Result: integer}}},
		Subscripts:      []SubscriptBinding{{GoName: "At", Indices: []string{"int"}, Type: "uint8", Getter: symbols[3], boundsCount: "Count", GetterPlan: swiftcall.Plan{Symbol: symbols[3], Args: []swiftcall.ArgSpec{word(0, 8), word(1, 8), word(2, 8)}, Result: integer}}},
		Methods:         []MethodBinding{{GoName: "Append", SwiftName: "append", Params: []string{"*Data"}, Labels: []string{""}, Symbol: symbols[4], Mutating: true, ManglingModule: "Foundation", Plan: swiftcall.Plan{Symbol: symbols[4], Self: swiftcall.SelfPointer, Args: []swiftcall.ArgSpec{word(0, 8), word(1, 8)}}}},
		directSelfWords: 2, qualifiedMembers: members, foundationData: true,
	}, true
}

// cachedFoundationDataBinding is [Generator.foundationDataBinding] asked at
// most once per generation. The walk is over every declaration, and the
// result-direction admission asks about it once per candidate property.
//
// A [Selection] never emits the Data wrapper: receiverBindings appends it
// only on the unselected path. So under one there is no Data for a bookmark
// call or a Data-valued result to name, and the answer is no.
func (g *Generator) cachedFoundationDataBinding() (ReceiverBinding, bool) {
	if g.Selection != nil {
		return ReceiverBinding{}, false
	}
	if !g.dataBindingDone {
		g.dataBindingDone = true
		if r, ok := g.foundationDataBinding(); ok {
			g.dataBinding = &r
		}
	}
	if g.dataBinding == nil {
		return ReceiverBinding{}, false
	}
	return *g.dataBinding, true
}

// foundationDataResult is the measured Foundation.Data recipe for a member
// that ANSWERS a Data, and the word count its result occupies.
//
// What is measured is Foundation.Data on macOS arm64 at two integer result
// registers, not "a frozen struct comes back directly". Foundation prints
//
//	@inline(never) public func rep(_ u: URL) -> Data { u.dataRepresentation }
//
// and swiftc -Onone -emit-ir declares the callee
//
//	declare swiftcc { i64, i64 } @"$s10Foundation3URLV18dataRepresentationAA4DataVvg"(ptr noalias swiftself)
//
// with no sret parameter: two integer results returned directly, and one
// swiftself pointer. That is the same class of compiler fact
// TestDirectReceiverInitializer already reads for Data's own constructors,
// whose plans carry the same two-word result, and the same two words
// [ReceiverBinding.directSelfWords] hands back to Data's count getter.
// docs/specs/foundation-data-direct-result-2026-09-12.md records the runtime
// arms: reading the pair in the other order, or through the indirect-result
// register, answers an empty Data rather than crashing.
//
// The admission is gated on foundationDataBinding, so it inherits that
// recipe's Foundation/macos/arm64(e) header conditions and its five-symbol
// probe, and it fires only when the *Data wrapper is emitted into the same
// package -- without which the answer would have no Count to read and the
// generated differential would compare nothing.
func (g *Generator) foundationDataResult(spelling string) (OwnedValue, int, bool) {
	if g.resolveAlias(spelling) != "Foundation.Data" {
		return OwnedValue{}, 0, false
	}
	data, ok := g.cachedFoundationDataBinding()
	if !ok {
		return OwnedValue{}, 0, false
	}
	return OwnedValue{
		TypeName:     data.TypeName,
		GoName:       data.GoName,
		Metadata:     data.Metadata,
		MetadataPlan: data.MetadataPlan,
	}, data.directSelfWords, true
}

// emitDirectResultGuard writes the check that the storage the answer's own
// value witness table sized is the size the plan's word count claims. It
// runs BEFORE the call, so a layout that disagrees is a refusal rather than
// a call whose +1 answer is then dropped on the floor.
func emitDirectResultGuard(b *bytes.Buffer, words int, typeVar, failure string) {
	fmt.Fprintf(b, "\tif layout := %s.Layout(); layout.Size != %d || layout.Alignment > 8 { return nil, fmt.Errorf(%q, layout) }\n", typeVar, words*8, failure)
}

// emitDirectResultStore writes the words the call returned into the storage
// the guard admitted. Both sites that read a value out of the result
// registers -- an initializer and an owned-value property getter -- share
// these two emitters, so the guard and the store cannot drift apart.
func emitDirectResultStore(b *bytes.Buffer, words int, valueVar, resultVar string) {
	fmt.Fprintf(b, "\t*(*[%d]uintptr)(%s.Pointer()) = [%d]uintptr{", words, valueVar, words)
	for i := 1; i <= words; i++ {
		fmt.Fprintf(b, "%s.R%d,", resultVar, i)
	}
	b.WriteString("}\n")
}

// emitDirectSelf appends the explicitly measured direct-self operands after
// the explicit parameters. The plan places them; storage size does not.
func emitDirectSelf(b *bytes.Buffer, words int) {
	fmt.Fprintf(b, "\tselfWords := *(*[%d]uintptr)(v.value.Pointer())\n", words)
	for i := 0; i < words; i++ {
		fmt.Fprintf(b, "\targs = append(args, swiftcall.Int(selfWords[%d]))\n", i)
	}
}

func emitDataVerifyHelper(b *bytes.Buffer) {
	emitDataExamples(b)
	b.WriteString(`type dataReporter struct { *testing.T }
func (r dataReporter) Errorf(format string, args ...any) { r.T.Errorf("semantic mismatch: "+format,args...) }
func TestDataDifferential(t *testing.T) {
    requireImage(t)
    cases := []swiftgen.Case{
`)
	emitDataVerifyCases(b)
	b.WriteString(`
    }
    comparisons := 0
    for i := range cases {
        read := cases[i].Go
        cases[i].Go = func() string { got := read(); comparisons++; return got }
    }
    swiftgen.Verify(dataReporter{t},swiftgen.Config{Module:"Foundation"},cases)
    t.Logf("DATA-WORK comparisons=%d",comparisons)
}

func swiftVerifyDataBytes(n int, value uint8, repeating bool) string {
    var v *Data
    var err error
    if repeating { v, err = lib.NewDataWithRepeatingCount(value,n) } else { v, err = lib.NewDataWithCount(n) }
    if err != nil { panic(err) }
    out := swiftReadData(v)
    if err := v.Close(); err != nil { panic(err) }
    return out
}

func swiftReadData(v *Data) string {
    count, err := v.Count()
    if err != nil { panic(err) }
    out := fmt.Sprint(count)+":"
    for i:=0; i<count; i++ {
        byte, err := v.At(i)
        if err != nil { panic(err) }
        out += fmt.Sprintf("%02x",byte)
    }
    return out
}

func swiftVerifyDataAppend(n,m int,self,receiverFirst bool) string {
    a,err := lib.NewDataWithRepeatingCount(7,n)
    if err != nil { panic(err) }
    defer a.Close()
    if self {
        if err := a.Append(a); err != nil { panic(err) }
        return swiftReadData(a)
    }
    b,err := lib.NewDataWithRepeatingCount(255,m)
    if err != nil { panic(err) }
    defer b.Close()
    if err := a.Append(b); err != nil { panic(err) }
    out := swiftReadData(a)+"|"+swiftReadData(b)
    if receiverFirst {
        if err := a.Close(); err != nil { panic(err) }
        out += "|"+swiftReadData(b)
    } else {
        if err := b.Close(); err != nil { panic(err) }
        out += "|"+swiftReadData(a)
    }
    return out
}

func TestDataReleaseBalance(t *testing.T) {
    requireImage(t)
    blocks := func() int { n,err:=swiftgen.LiveBlocks(); if err!=nil {t.Fatal(err)}; return n }
    makePair := func() *Data {
        a,err:=lib.NewDataWithRepeatingCount(7,256);if err!=nil {t.Fatal(err)}
        b,err:=lib.NewDataWithRepeatingCount(255,256);if err!=nil {a.Close();t.Fatal(err)}
        if err:=a.Append(b);err!=nil {a.Close();b.Close();t.Fatal(err)}
        if err:=b.Close();err!=nil {a.Close();t.Fatal(err)}
        return a
    }
    _ = blocks()
    for i:=0;i<32;i++ {v:=makePair();if err:=v.Close();err!=nil {t.Fatal(err)}}
    // n is the window: the balanced and recovered loops are judged on the
    // floor over eight windows of n, because one window against a fixed
    // bound measures the allocator's own chunked growth as often as a leak.
    const n=256
    balanced,heldCount,closed:=0,0,0
    failed:=t.Failed()
    balancedFloor,balancedWindows:=swiftgen.Footprint(t,8*n,func(balancedCycles int) {
        for i:=0;i<balancedCycles;i++ {v:=makePair();if err:=v.Close();err!=nil {t.Fatal(err)};balanced++}
    })
    held:=make([]*Data,0,n)
    heldBefore:=blocks()
    for i:=0;i<n;i++ {held=append(held,makePair());heldCount++}
    heldAfter:=blocks()
    for _,v:=range held {if err:=v.Close();err!=nil {t.Fatal(err)};closed++}
    recoveredFloor,recoveredWindows:=swiftgen.Footprint(t,8*n,func(cycles int) {
        held:=make([]*Data,0,cycles)
        for i:=0;i<cycles;i++ {held=append(held,makePair())}
        for _,v:=range held {if err:=v.Close();err!=nil {t.Fatal(err)}}
    })
    t.Logf("DATA-BLOCKS balanced_floor=%d balanced_windows=%v held=%d recovered_floor=%d recovered_windows=%v",balancedFloor,balancedWindows,heldAfter-heldBefore,recoveredFloor,recoveredWindows)
    if !failed&&t.Failed() {t.Errorf("semantic mismatch: Data footprint balanced_floor=%d recovered_floor=%d",balancedFloor,recoveredFloor)}
    // An over-release is paid for in every window too, so it is a ceiling
    // below zero rather than a floor above it.
    shrank:=func(windows []int) bool {for _,g:=range windows {if g >= -n/20 {return false}};return len(windows) > 0}
    if shrank(balancedWindows)||shrank(recoveredWindows) {t.Errorf("semantic mismatch: Data footprint shrank in every window: balanced=%v recovered=%v",balancedWindows,recoveredWindows)}
    if heldAfter-heldBefore < n {t.Errorf("semantic mismatch: held Data did not amplify allocation: %d",heldAfter-heldBefore)}
    t.Logf("DATA-RELEASE balanced=%d held=%d closed=%d",balanced,heldCount,closed)
}

func TestDataInputGuards(t *testing.T) {
    requireImage(t)
    checks := 0
    for _, n := range []int{-1,-256} {
        if v, err := lib.NewDataWithCount(n); err == nil { v.Close(); t.Fatal("negative count accepted") }; checks++
        if v, err := lib.NewDataWithRepeatingCount(7,n); err == nil { v.Close(); t.Fatal("negative repeating count accepted") }; checks++
    }
    for _, n := range []int{0,1,16,256} {
        v, err := lib.NewDataWithCount(n)
        if err != nil { t.Fatal(err) }
        for _, index := range []int{-1,n,n+1} {
            if _, err := v.At(index); err == nil { v.Close(); t.Fatal("invalid index accepted") }; checks++
        }
        if err := v.Close(); err != nil { t.Fatal(err) }
        if _, err := v.Count(); !errors.Is(err,swiftcall.ErrClosed) { t.Fatalf("closed Count: %v",err) }; checks++
        if _, err := v.At(0); !errors.Is(err,swiftcall.ErrClosed) { t.Fatalf("closed At: %v",err) }; checks++
    }
    a,err := lib.NewDataWithCount(1)
    if err != nil { t.Fatal(err) }
    defer a.Close()
    if err := a.Append(nil); !errors.Is(err,swiftcall.ErrClosed) { t.Fatalf("nil source: %v",err) }; checks++
    other,err := Open(libraryPath)
    if err != nil { t.Fatal(err) }
    defer other.Close()
    foreign,err := other.NewDataWithCount(1)
    if err != nil { t.Fatal(err) }
    defer foreign.Close()
    if err := a.Append(foreign); !errors.Is(err,swiftcall.ErrForeignHandle) { t.Fatalf("foreign source: %v",err) }; checks++
    if err := foreign.Close(); err != nil { t.Fatal(err) }
    if err := a.Append(foreign); !errors.Is(err,swiftcall.ErrClosed) { t.Fatalf("closed source: %v",err) }; checks++
    if err := a.Close(); err != nil { t.Fatal(err) }
    if err := a.Append(a); !errors.Is(err,swiftcall.ErrClosed) { t.Fatalf("closed receiver: %v",err) }; checks++
    t.Logf("DATA-GUARDS checks=%d",checks)
}

`)
}

func emitDataVerifyCases(b *bytes.Buffer) {
	counts := []int{0, 1, 14, 15, 16, 31, 256}
	for _, n := range counts {
		for _, value := range []int{-1, 0, 7, 255} {
			ctor := fmt.Sprintf("Data(repeating: %d, count: %d)", value, n)
			if value == -1 {
				ctor = fmt.Sprintf("Data(count: %d)", n)
			}
			expr := "{ () -> String in let v = " + ctor + `; return String(v.count)+":"+v.map { String(format: "%02x", $0) }.joined() }()`
			fmt.Fprintf(b, "{Name: %q, Swift: %q, Go: func() string { return swiftVerifyDataBytes(%d,%d,%t) }},\n", fmt.Sprintf("Data.bytes/%d/%d", n, value), expr, n, max(0, value), value >= 0)
		}
		snapshot := `let read: (Data) -> String = { String($0.count)+":"+$0.map { String(format: "%02x", $0) }.joined() }; `
		expr := fmt.Sprintf("{ () -> String in %s var a = Data(repeating: 7,count: %d); a.append(a); return read(a) }()", snapshot, n)
		fmt.Fprintf(b, "{Name: %q, Swift: %q, Go: func() string { return swiftVerifyDataAppend(%d,0,true,false) }},\n", fmt.Sprintf("Data.selfAppend/%d", n), expr, n)
		for _, m := range counts {
			for _, first := range []bool{false, true} {
				survivor := "a"
				if first {
					survivor = "b"
				}
				expr := fmt.Sprintf(`{ () -> String in %s var a = Data(repeating: 7,count: %d); let b = Data(repeating: 255,count: %d); a.append(b); return read(a)+"|"+read(b)+"|"+read(%s) }()`, snapshot, n, m, survivor)
				fmt.Fprintf(b, "{Name: %q, Swift: %q, Go: func() string { return swiftVerifyDataAppend(%d,%d,false,%t) }},\n", fmt.Sprintf("Data.append/%d/%d/%t", n, m, first), expr, n, m, first)
			}
		}
	}
}

// emitDataAppend borrows an independently copied source so self-append never
// overlaps a guaranteed argument with inout self. The VWT copy keeps the
// representation alive while Swift may replace the receiver's storage.
func emitDataAppend(b *bytes.Buffer) {
	b.WriteString(`// Append appends other to v, preserving other. Appending v to itself is supported.
func (v *Data) Append(other *Data) error {
    if err := v.check(nil); err != nil { return err }
    if err := other.check(v.lib); err != nil { return err }
    typ := other.value.Type()
    copy, err := swiftruntime.NewManagedValue(typ)
    if err != nil { return err }
    if err := typ.Copy(copy.Pointer(),other.value.Pointer()); err != nil { copy.Discard(); return err }
    runtime.KeepAlive(other)
    copy.SetInitialized()
    words := *(*[2]uintptr)(copy.Pointer())
    args := []swiftcall.Arg{swiftcall.Int(words[0]),swiftcall.Int(words[1])}
    _, err = planDataAppend.Execute(v.lib.symDataAppend,uintptr(v.value.Pointer()),0,args)
    runtime.KeepAlive(v)
    closeErr := copy.Destroy()
    if err != nil { return err }
    return closeErr
}

`)
}

func emitDataExamples(b *bytes.Buffer) {
	for _, example := range []struct{ name, body, output string }{
		{"Handle_NewDataWithCount", `v, err := h.NewDataWithCount(4)
if err != nil { panic(err) }
defer v.Close()
fmt.Println(v.Count())`, "4 <nil>"},
		{"Handle_NewDataWithRepeatingCount", `v, err := h.NewDataWithRepeatingCount(7,4)
if err != nil { panic(err) }
defer v.Close()
fmt.Println(v.At(0))`, "7 <nil>"},
		{"Data_Count", `v, err := h.NewDataWithCount(16)
if err != nil { panic(err) }
defer v.Close()
fmt.Println(v.Count())`, "16 <nil>"},
		{"Data_At", `v, err := h.NewDataWithRepeatingCount(255,16)
if err != nil { panic(err) }
defer v.Close()
fmt.Println(v.At(15))`, "255 <nil>"},
		{"Data_Append", `a, err := h.NewDataWithRepeatingCount(7,1)
if err != nil { panic(err) }
defer a.Close()
b, err := h.NewDataWithRepeatingCount(255,1)
if err != nil { panic(err) }
defer b.Close()
if err := a.Append(b); err != nil { panic(err) }
fmt.Println(a.At(1))`, "255 <nil>"},
		{"Data_Close", `v, err := h.NewDataWithCount(16)
if err != nil { panic(err) }
fmt.Println(v.Close())
fmt.Println(v.Close())`, "<nil>\n<nil>"},
	} {
		fmt.Fprintf(b, "func Example%s() {\nh, err := Open(\"/System/Library/Frameworks/Foundation.framework/Foundation\")\nif err != nil { panic(err) }\ndefer h.Close()\n%s\n// Output:\n", example.name, example.body)
		for _, line := range strings.Split(example.output, "\n") {
			fmt.Fprintf(b, "// %s\n", line)
		}
		b.WriteString("}\n\n")
	}
}
