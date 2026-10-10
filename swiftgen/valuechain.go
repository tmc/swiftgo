package swiftgen

// A VALUE CHAIN is the shape K2 measured on CryptoKit's incremental SHA-256:
// a resilient struct constructed into storage this package owns, mutated in
// place by a call that answers nothing, and finally answering a second
// resilient struct by value. Three facts make it a shape rather than three
// unrelated widenings, and each was read out of a disassembly or a run before
// anything here was written.
//
// The receiver's storage is the CALLER's. A mutating method's self register
// holds the ADDRESS of it — measured caller-side against the shipped
// framework, `mov x20, x0 ; ... ; bl ...update...` — and the callee stores
// through that address. A wrapper that owns a value witness sized buffer and
// hands over its address is therefore already the right caller; there is
// nothing to copy back, and a binding that copied the receiver out and in
// would lose every update but the last.
//
// The buffer argument is (start, END), not (base, count). Nothing in the
// declaration, the demangled name or the mangled `SW` says so. Measured two
// ways: the compiler lowers UnsafeRawBufferPointer(start:count:) to
// `add x1, x1, x2`, and holding the base fixed while varying the second word
// by one byte yields exactly SHA256("a"), SHA256("ab"), SHA256("abc"). Passing
// a count faults inside CryptoKit.
//
// The result comes back through the indirect-result register whatever its
// size. SHA256 is one word at run time and its initializer still writes it
// through x8, because a caller across a resilience boundary cannot know the
// size at compile time. So both the receiver and the answer are storage sized
// from the value witness table at run time and never from a constant.
//
// What this file does NOT claim is what the bytes of such a value MEAN. See
// [OwnedValue] and the generated StorageBytes doc comment.

import (
	"bytes"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

// swiftRawBufferPointer is the one pointer-shaped parameter type the value
// chain admits.
const swiftRawBufferPointer = "Swift.UnsafeRawBufferPointer"

// An OwnedValue is a resilient struct this package hands back by value: the
// answer of a value chain's last call.
//
// It is not a [ReceiverBinding]. A receiver is a type this package can
// CONSTRUCT, which needs an initializer; CryptoKit.SHA256Digest declares none
// and is only ever produced by a call. So an owned value has a metadata
// accessor, storage and a destructor. Measured owned enums may also have
// case factories and initializers.
type OwnedValue struct {
	// TypeName is the bare Swift nominal, as a member's signature spells
	// it after typealiases are resolved.
	TypeName string
	// GoName is the generated Go type.
	GoName string
	// Metadata is the type's metadata accessor, which resolved at
	// generation time.
	Metadata string
	// MetadataPlan calls Metadata and reads the metadata pointer out of
	// the first result register.
	MetadataPlan swiftcall.Plan
	// Properties are the scalar and String getters bound on this value,
	// ordered by Go name. They exist only for a value no receiver wrapper
	// stands for: a type that declares no direct initializer, whose
	// members [Generator.receiverBindings] could otherwise only refuse.
	// The storage this package owns for the value is what the getter's
	// self register takes, exactly as a receiver property's does, so a
	// getter here is the same call with the same plan. Every one is
	// getter-only: see [Generator.ownedValueProperties].
	Properties []PropertyBinding
	// Methods are the methods bound on this value; see
	// [OwnedValueMethod].
	Methods []OwnedValueMethod
	// Cases are set for an owned enum, a resilient enum a Go caller builds
	// case by case: see [Generator.ownedEnumFor]. Nil for a struct.
	Cases []OwnedEnumCase
	// Initializers are measured constructors on an owned enum.
	Initializers []InitializerBinding
}

// valueChainParamType maps a Swift parameter spelling to the Go type a value
// chain binding uses for it.
//
// It is goType plus exactly two entries, each measured on this path alone and
// so not added to goType, which answers for every binding in the generator.
// UnsafeRawBufferPointer has been measured in one place: the second argument
// register of a mutating method of an opted-in type. A String is two
// consecutive integer words beside an indirect result, which is the shape
// docs/specs/value-chain-string-parameters-2026-09-12.md measured on
// Foundation.URL.appendingPathComponent(_:).
func valueChainParamType(spelling string) (string, bool) {
	switch strings.TrimSpace(spelling) {
	case swiftRawBufferPointer:
		return "[]byte", true
	case "Swift.String", "String":
		return "string", true
	case "Swift.Int", "Int":
		return "int", true
	case "Swift.Bool", "Bool":
		return "bool", true
	}
	// Not goType, which also answers for Swift.Double. A Double travels in
	// the float file and [valueChainPlacements] spends integer registers
	// only, so admitting one here would place it in x0 and call that a
	// measurement. Every type this function answers for is one whose words
	// are integer words.
	return "", false
}

// valueChainStructParam answers the Go parameter type for a resilient struct
// of this module passed BY ADDRESS, or reports that this generation will not
// pass one.
//
// The word is the address of the value's own storage, and the argument is
// @in_guaranteed: the CALLER destroys it after the call and the callee does
// not consume it. Measured caller-side against the shipped Foundation, on
// Foundation.URL.setResourceValues(_:) — `mov x0, <values storage> ;
// mov x20, <url storage> ; mov x21, #0 ; bl ...` and then, after the branch,
// `ldr x8, [<values VWT>, #8] ; blr x8` on that same storage. So the emitter
// passes the pointer the wrapper already owns and releases nothing.
//
// Three conditions, and the third is about the differential rather than the
// call. The type must be a value chain by shape, it must have a metadata
// accessor and storage this package can own ([Generator.ownedValueFor]), and
// it must declare BOTH a no-argument direct initializer and a settable
// property whose setter placement is measured. The third is
// [Generator.resilientParamShape]'s rule restated for this path: a
// differential has to construct the argument and observe what it holds
// independently on both sides, and a type this package can only default-
// construct and never name a field of gives a differential nothing that
// distinguishes a correct call from a skipped one.
func (g *Generator) valueChainStructParam(spelling string) (string, bool) {
	name := strings.TrimPrefix(strings.TrimSpace(spelling), g.Module+".")
	if name == "" || strings.ContainsAny(name, "<>()[]?,") {
		return "", false
	}
	if g.valueChainStructParams == nil {
		g.valueChainStructParams = map[string]string{}
	}
	if goType, seen := g.valueChainStructParams[name]; seen {
		return goType, goType != ""
	}
	goType := ""
	defer func() { g.valueChainStructParams[name] = goType }()
	if !g.valueChain(name) {
		return "", false
	}
	if _, ok := g.ownedValueFor(name); !ok {
		return "", false
	}
	constructible, nameable := false, false
	for i := range g.Decls {
		d := &g.Decls[i]
		if d.Scope != swiftinterface.ScopeType || d.ParentType != name || d.ScopeName != name {
			continue
		}
		switch d.Kind {
		case swiftinterface.KindInit:
			if d.Verdict == swiftinterface.VerdictDirect && d.InitFailability == swiftinterface.FailableNone && len(d.Params) == 0 {
				constructible = true
			}
		case swiftinterface.KindVar:
			if len(d.Results) != 1 {
				continue
			}
			t, ok := propertyGoType(d.Results[0])
			if ok && settableGoType(t) && hasAccessor(d, "get") && hasAccessor(d, "set") {
				nameable = true
			}
		}
	}
	if !constructible || !nameable {
		return "", false
	}
	goType = "*" + receiverGoName(name)
	return goType, true
}

// hasAccessor reports whether a property declaration prints this accessor.
func hasAccessor(d *swiftinterface.Decl, want string) bool {
	for _, accessor := range d.Accessors {
		if accessor == want {
			return true
		}
	}
	return false
}

// valueChainParams renders a member's parameter list as Go types and labels.
func (g *Generator) valueChainParams(params []swiftinterface.Param) ([]string, []string, bool) {
	types := make([]string, len(params))
	labels := make([]string, len(params))
	for i, p := range params {
		t, ok := valueChainParamType(p.Type)
		if !ok {
			if paramOwnershipReason(i, p) != "" {
				return nil, nil, false
			}
			t, ok = g.valueChainStructParam(p.Type)
		}
		if !ok || p.InOut {
			return nil, nil, false
		}
		types[i], labels[i] = t, p.Label
	}
	return types, labels, true
}

// valueChainPlacements assigns argument registers for a value chain call.
//
// It differs from [planPlacements] in one way, and the difference is the whole
// of the buffer measurement: a []byte occupies TWO integer words, the start
// pointer and the end pointer, and it consumes two registers. It spends them
// as two specs rather than one of Count 2 because the emitter hands those two
// words over as two Args; a String spends the same two registers as a single
// spec of Count 2, because its two words travel in one Arg. That is the
// distinction, and it is about how the words are supplied, not where they land.
func valueChainPlacements(params []string) []swiftcall.ArgSpec {
	var ints, stack int
	var out []swiftcall.ArgSpec
	// words takes the registers for one spec covering n consecutive integer
	// words: a value spills whole, never half into the register file, so
	// the pair either fits or goes to the stack together.
	words := func(n int) swiftcall.ArgSpec {
		spec := swiftcall.ArgSpec{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: -1, Stack: -1}
		if n > 1 {
			spec.Count = n
		}
		if ints+n <= 8 {
			spec.Reg = ints
			ints += n
		} else {
			spec.Stack = stack
			stack += n
		}
		return spec
	}
	for _, t := range params {
		switch t {
		case "[]byte":
			out = append(out, words(1), words(1))
		case "string":
			// The two words planPlacements gives a String on the
			// ordinary receiver path, count-and-flags then object.
			out = append(out, words(2))
		default:
			out = append(out, words(1))
		}
	}
	return out
}

// valueChainMethodBinding builds one method of an opted-in value chain, or
// reports that it could not.
//
// It is reached only for a type [Generator.valueChain] admits by shape, and it
// refuses every shape K2 did not measure: a parameter that is neither a whole
// integer word nor an UnsafeRawBufferPointer, a result that is neither Void
// nor a resilient struct of this module, and any declaration whose symbol does
// not resolve.
func (g *Generator) valueChainMethodBinding(d *swiftinterface.Decl, gr *receiverGroup, typeName, goName string) (MethodBinding, bool) {
	mb, why := g.valueChainMethodWhy(d, gr, typeName, goName)
	return mb, why == ""
}

// valueChainMethodWhy is [Generator.valueChainMethodBinding] with the refusal
// spelled out: "" where that reports true, and otherwise the check that
// stopped the method.
func (g *Generator) valueChainMethodWhy(d *swiftinterface.Decl, gr *receiverGroup, typeName, goName string) (MethodBinding, string) {
	if m, ok := g.urlResourceValuesMethodBinding(d, gr, goName); ok {
		return m, ""
	}
	if m, ok := g.urlResourceKeySingleMethodBinding(d, gr, goName); ok {
		return m, ""
	}
	if m, ok := g.urlComponentsURLMethodBinding(d, gr, goName); ok {
		return m, ""
	}
	params, labels, ok := g.valueChainParams(d.Params)
	queryItems := g.urlQueryMethod(d)
	if queryItems {
		params, labels, ok = []string{"[]*URLQueryItem"}, []string{"queryItems"}, true
	}
	if !ok {
		return MethodBinding{}, g.valueChainParamIndexedWhy(d.Params)
	}
	// A throwing method is admitted on the same terms as a non-throwing
	// one, and the terms are what the caller does differently: nothing but
	// x21. Measured caller-side against the shipped Foundation on
	// URL.setResourceValues(_:), a mutating throwing Void method — self
	// stays in x20, the one argument stays in x0, and the caller zeroes x21
	// before the branch and reads it after. [swiftcall.Plan.Throws] is the
	// field that spends that register, so admitting the shape is setting
	// that flag and changing no placement.
	// The struct-argument witness applies a throwing mutation with no result.
	// Other methods need their own argument samples and execution witness.
	for _, typ := range params {
		if strings.HasPrefix(typ, "*") && (!d.IsMutating || !d.IsThrows || len(d.Results) != 0) {
			return MethodBinding{}, "struct argument; measured only on a throwing mutation with no result"
		}
	}
	if d.IsAsync || d.IsStatic || (d.Scope != swiftinterface.ScopeType && !queryItems) {
		return MethodBinding{}, valueChainScopeWhy(d)
	}
	// Throwing is admitted on the Void path ONLY. A throwing call that also
	// answers a resilient struct spends x8 and x21 on the same call, and
	// whether the callee leaves the indirect-result storage untouched on
	// the thrown path decides whether this package may destroy it; neither
	// half was measured here. So that pairing stays refused, and the
	// refusal is narrower than the one it replaces rather than wider.
	if d.IsThrows && len(d.Results) != 0 {
		return MethodBinding{}, "throwing method that answers a value; x8 and x21 on one call are unmeasured"
	}
	var goResult, swiftResult string
	var owned *OwnedValue
	switch len(d.Results) {
	case 0:
		// Void. Admitted only for a mutating method, where what the
		// call did is what it wrote through the self register. A
		// non-mutating Void call's only evidence would be that it did
		// not crash, which is the same rule [Generator.bind] applies to
		// a top-level one.
		if !d.IsMutating {
			return MethodBinding{}, "non-mutating Void method; its only evidence would be that it did not crash"
		}
		// A Void result is the empty spelling, which the mangler
		// writes as the bare y before the argument tuple. Measured on
		// the target symbol: ...update13bufferPointerySW_tF.
	case 1:
		if d.IsMutating {
			// A mutating method that also answers a value was not
			// measured: the write through x20 and the answer in
			// the result register are two effects and only the
			// first was gated.
			return MethodBinding{}, "mutating method that answers a value; only a Void mutation is measured"
		}
		swiftResult = g.resolveAlias(d.Results[0])
		v, ok := g.ownedValueFor(swiftResult)
		if !ok {
			return MethodBinding{}, fmt.Sprintf("result type %q is not an owned value this hands back", swiftResult)
		}
		owned = &v
		goResult = "*" + v.GoName
	default:
		return MethodBinding{}, "method answers more than one result"
	}
	// The kind map has to name every module type the SYMBOL mentions, and
	// with a resilient-struct parameter admitted that is no longer the
	// result alone: the mangler asks for the nominal kind of each
	// parameter's type and refuses the whole declaration without it.
	kinds := g.manglingTypeKinds(gr.manglingModule, typeName, append([]string{swiftResult}, swiftParamTypes(d.Params)...))

	module := g.manglingModuleOf(d)
	if module == "" {
		return MethodBinding{}, "method; the module its symbol mangles in is unread"
	}
	symbol, err := swiftmangle.MangleFunc(swiftmangle.Func{
		Module:        module,
		NominalModule: gr.manglingModule,
		Name:          d.Name,
		Nominal:       typeName,
		NominalKind:   gr.kind,
		Params:        swiftParamTypes(d.Params),
		Labels:        labels,
		Result:        swiftResult,
		TypeKinds:     kinds,
		Throws:        d.IsThrows,
	})
	if err != nil {
		return MethodBinding{}, "method symbol not mangled: " + err.Error()
	}
	if g.Probe(symbol) != nil {
		return MethodBinding{}, "method symbol does not resolve in the image"
	}
	mb := MethodBinding{
		GoName: goName, SwiftName: d.Name, Symbol: symbol,
		Params: params, Labels: labels, Result: goResult,
		ManglingModule: module,
		Mutating:       d.IsMutating,
		FromExtension:  d.Scope == swiftinterface.ScopeExtension,
		Throws:         d.IsThrows,
		Plan: swiftcall.Plan{
			Symbol: symbol,
			Self:   swiftcall.SelfPointer,
			Args:   valueChainPlacements(params),
			Throws: d.IsThrows,
		},
	}
	if owned != nil {
		mb.ValueResult = owned.TypeName
		mb.ValueResultGo = owned.GoName
		mb.OwnedValue = *owned
		mb.Plan.IndirectResult = true
	}
	return mb, ""
}

// valueChainScopeWhy names the clause of the value chain's scope test a
// method failed, asked in the order the test is written.
func valueChainScopeWhy(d *swiftinterface.Decl) string {
	switch {
	case d.IsAsync:
		return "async method"
	case d.IsStatic:
		return "static method"
	}
	return "extension member; only a member of the type's own body, or the query-item append, is measured"
}

// valueChainParamIndexedWhy names the first parameter [Generator.valueChainParams]
// refuses, in its terms.
func (g *Generator) valueChainParamIndexedWhy(params []swiftinterface.Param) string {
	for i, p := range params {
		if _, ok := valueChainParamType(p.Type); !ok {
			if why := paramOwnershipReason(i, p); why != "" {
				return fmt.Sprintf("parameter %d has type %q: ownership: %s", i, p.Type, why)
			}
			if _, ok := g.valueChainStructParam(p.Type); !ok {
				return fmt.Sprintf("parameter %d has type %q: no value-chain lowering", i, p.Type)
			}
		}
		if p.InOut {
			return fmt.Sprintf("parameter %d has type %q: inout", i, p.Type)
		}
	}
	return "parameter list has no value-chain lowering"
}

// ownedValueFor answers the owned-value description for a Swift type
// spelling, or reports that this generator will not hand that type back.
//
// The type must be a non-frozen, non-generic STRUCT declared at the top level
// of this module, and its metadata accessor must resolve. Frozen is refused
// because a frozen type's layout is exported and its value travels in
// registers rather than through the indirect-result register — a different
// convention, not a smaller one.
func (g *Generator) ownedValueFor(spelling string) (OwnedValue, bool) {
	name := strings.TrimPrefix(strings.TrimSpace(spelling), g.Module+".")
	if name == "" || strings.ContainsAny(name, "<>()[]?") {
		return OwnedValue{}, false
	}
	// The type's own facts are read off a member written in its body,
	// which is where the parser records them and where the receiver
	// grouping reads the same three. A type with no member in its body is
	// refused rather than assumed resilient: nothing in the file would
	// then have said it is a non-frozen, non-generic struct.
	var member *swiftinterface.Decl
	for i := range g.Decls {
		d := &g.Decls[i]
		if d.Scope == swiftinterface.ScopeType && d.ParentType == name && d.ScopeName == name {
			member = d
			break
		}
	}
	if member == nil || member.ParentKind != swiftinterface.KindStruct ||
		member.ParentFrozen || member.ParentGeneric {
		return OwnedValue{}, false
	}
	module := g.nominalManglingModules()[name]
	if module == "" {
		return OwnedValue{}, false
	}
	metadata, err := swiftmangle.MangleMetadataAccessor(module, name, swiftmangle.Struct, g.manglingTypeKinds(module, name, nil))
	if err != nil || g.Probe(metadata) != nil {
		return OwnedValue{}, false
	}
	return OwnedValue{
		TypeName: name,
		GoName:   receiverGoName(name),
		Metadata: metadata,
		MetadataPlan: swiftcall.Plan{
			Symbol: metadata,
			Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
		},
	}, true
}

// resolveAlias follows the interface's typealiases. CryptoKit prints
// "finalize() -> CryptoKit.SHA256.Digest", and no image exports a symbol
// mangled from that spelling.
//
// It is [swiftinterface.File.ResolveAlias] over the map alone: a Generator is
// given the table rather than the File, so that a caller assembling one by
// hand -- which every test in this package does -- states the aliases it means
// and never inherits a file's.
func (g *Generator) resolveAlias(spelling string) string {
	name := strings.TrimSpace(spelling)
	for i := 0; i < 8; i++ {
		next, ok := g.Typealiases[name]
		if !ok {
			return name
		}
		name = next
	}
	return name
}

// ownedValues collects the owned value types a result set needs, ordered by Go
// name so that regenerating an unchanged module produces an unchanged file,
// and attaches to each value that no receiver wrapper stands for the
// properties [Generator.ownedValueProperties] binds on it.
func (g *Generator) ownedValues(bound []Binding, receivers []ReceiverBinding) []OwnedValue {
	out := collectOwnedValues(bound, receivers)
	for i := range out {
		if receiverNamed(receivers, out[i].GoName) {
			continue
		}
		out[i].Properties = g.ownedValueProperties(out[i])
	}
	enums := g.ownedEnumValues(bound, receivers)
	for _, name := range measuredOwnedEnums[g.Module] {
		v, ok := g.ownedEnumFor(name)
		if !ok || len(g.ownedEnumInitializers(v)) == 0 || ownedValueNamed(enums, v.GoName) {
			continue
		}
		enums = append(enums, v)
	}
	for _, v := range enums {
		v.Properties = g.ownedEnumProperties(v)
		v.Initializers = g.ownedEnumInitializers(v)
		out = append(out, v)
	}

	sort.Slice(out, func(i, j int) bool { return out[i].GoName < out[j].GoName })
	return g.ownedValueMethods(out, receivers)
}

// receiverNamed reports whether a receiver wrapper of that Go name exists.
func receiverNamed(receivers []ReceiverBinding, goName string) bool {
	for _, r := range receivers {
		if r.GoName == goName {
			return true
		}
	}
	return false
}

// collectOwnedValues is the collection alone, with no properties attached.
func collectOwnedValues(bound []Binding, receivers []ReceiverBinding) []OwnedValue {
	seen := make(map[string]bool)
	var out []OwnedValue
	for _, b := range bound {
		if b.ValueResult == "" || seen[b.ValueResultGo] {
			continue
		}
		seen[b.ValueResultGo] = true
		out = append(out, b.OwnedValue)
	}
	for _, r := range receivers {
		for _, m := range r.Methods {
			if m.ValueResult == "" || seen[m.ValueResultGo] {
				continue
			}
			seen[m.ValueResultGo] = true
			out = append(out, m.OwnedValue)
		}
		for _, p := range r.Properties {
			if p.ValueResult == "" || seen[p.ValueResultGo] {
				continue
			}
			seen[p.ValueResultGo] = true
			out = append(out, p.OwnedValue)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].GoName < out[j].GoName })
	return out
}

// ownedValueReservedNames are the methods every owned value type declares,
// which a property getter of the same Go name would redeclare.
var ownedValueReservedNames = map[string]bool{"Size": true, "StorageBytes": true, "Close": true, "check": true}

// ownedValueProperties binds the scalar and String getters of an owned value
// whose type declares no direct initializer.
//
// The candidates are the type's own body members, filed by
// [Generator.receiverBindings] under initlessGroups when the group it formed
// had no initializer to build a receiver from. Each is bound by
// [Generator.propertyBinding] with the struct kind the group recorded, which
// is the call a receiver property makes: the address of the storage in the
// self register, the getter symbol from swiftmangle.MangleAccessor, the
// answer in x0 (and x1 for a String). What is refused here, by name:
//
//   - a property whose type is another resilient struct: that is a
//     value-chain admission and this is not one;
//   - a Go name the owned value type already declares.
//
// Every binding is getter-only. A setter on storage this package owns is
// the same call a receiver setter makes, but no differential here writes
// through one, so HasSetter is cleared rather than trusted.
func (g *Generator) ownedValueProperties(v OwnedValue) []PropertyBinding {
	gr, initless := g.initlessGroups[v.TypeName], true
	if gr == nil {
		// A receiver does not have to come from an initializer. A group
		// whose initializers the receiver path REFUSED holds the same
		// members as an init-less one, and the call a getter makes on
		// this value is the same either way: the address of storage
		// this package owns in the self register, the getter symbol
		// from swiftmangle.MangleAccessor, the answer in x0 (and x1 for
		// a String). None of the six refusals that leave a group
		// unwrapped -- refused initializer parameters, an unread
		// mangling module, an unmangled or unresolved initializer
		// symbol, a refused initializer result, an unresolved metadata
		// accessor -- says anything about a getter, and the two the
		// type itself could fail, the mangling module and the metadata
		// accessor, [Generator.ownedValueFor] recomputes and refuses on
		// its own before this is reached.
		//
		// This was a two-name allowlist. What replaces it is not a
		// wider allowlist but [ownedValueResultMeasured], below: the
		// bound that was found to matter is on the RESULT TYPE, not on
		// the group.
		gr, initless = g.unwrappedGroups[v.TypeName], false
	}
	if gr == nil {
		return nil
	}
	var out []PropertyBinding
	seen := make(map[string]bool)
	for _, d := range gr.properties {
		if g.ownedValuePropertyRefusal(d) != "" {
			continue
		}
		if !initless && len(d.Results) == 1 && !g.ownedValueResultMeasured(d.Results[0]) {
			continue
		}
		pb, ok := g.propertyBinding(d, gr.kind, gr.isClass)
		if !ok || pb.ValueResult != "" || seen[pb.GoName] {
			continue
		}
		seen[pb.GoName] = true
		pb.HasSetter, pb.Setter, pb.SetterPlan = false, "", swiftcall.Plan{}
		out = append(out, pb)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].GoName < out[j].GoName })
	return out
}

// ownedValueResultMeasured reports whether a getter result type is one that
// BOTH routes deciding this declaration admit: [propertyGoTypeSupported],
// which binds the getter, and the property arm of the refusal walk, which
// names the row when nothing binds it.
//
// The two sets are not the same, and the gap is the one thing found to make
// an unwrapped group unsafe to reach. propertyGoTypeSupported admits every
// integer width -- int8 through uint -- while the refusal walk admits int,
// int64, the two floats, string, bool, the lowered Optionals, [Swift.String]
// and an enum. Three SDK rows sit in the gap: DataDetector.MatchType.rawValue
// and AnchoringComponent.Target.Classification.rawValue answer Swift.UInt64,
// AnimationFillMode.rawValue answers Swift.Int8. Reaching their groups emits
// a getter symbol into the generated file AND leaves the declaration in the
// refusal ledger saying no accessor symbol is mangled or called, because
// [Generator.acceptOwnedValueProperties] promotes only a row the refusal walk
// left under one of its two blanket strings, and "unsupported property type"
// is neither. [TestOwnedValueGetterNotReportedRefused] is the gate; it was
// observed failing with exactly those three rows before this predicate.
//
// The narrow set is stated here rather than shared with the refusal walk
// because that walk's strings and structure are not this file's to change.
// Nothing here keys on a refusal string: the predicate is a type set and the
// gate that holds it compares emitted symbols against the ledger, whatever
// the ledger says.
//
// It is asked only on the unwrapped path. An init-less group's getters are
// the population this path was built for and no row of it is in the gap;
// asking there could only take a binding away.
func (g *Generator) ownedValueResultMeasured(spelling string) bool {
	if _, isEnum := g.propertyEnumShape(spelling); isEnum {
		return true
	}
	goResult, ok := propertyGoType(spelling)
	if !ok {
		return false
	}
	switch goResult {
	case "int", "int64", "string", "bool", "float64", "float32",
		"OptionalInt", "OptionalInt64", "OptionalUint64",
		"OptionalString", "OptionalBool",
		"OptionalFloat64", "OptionalFloat32", "[]string":
		return true
	}
	return false
}

// ownedValuePropertyRefusal names why a member of an init-less struct is not
// bound as an owned-value property before propertyBinding is asked, or
// answers "" when propertyBinding decides.
func (g *Generator) ownedValuePropertyRefusal(d *swiftinterface.Decl) string {
	if ownedValueReservedNames[exportedName(d.Name)] {
		return "owned value property: Go name " + exportedName(d.Name) + " is a method every owned value type declares"
	}
	return ""
}

// ownedValueRefusal names why one refused property of an emitted owned
// value type is still refused after [Generator.ownedValueProperties] ran.
func (g *Generator) ownedValueRefusal(d *swiftinterface.Decl) string {
	if why := g.ownedValuePropertyRefusal(d); why != "" {
		return why
	}
	hasSetter := len(d.Accessors) == 0 && !d.IsLet
	for _, a := range d.Accessors {
		if a == "set" {
			hasSetter = true
		}
	}
	if hasSetter {
		return "owned value property: a setter on a String or Optional property is unmeasured, and propertyBinding refuses the pair before it could drop the setter"
	}
	// The parent's group is looked up on both paths [Generator.ownedValueProperties]
	// reads: init-less first, then unwrapped. What stood here answered a
	// blanket string for the unwrapped half, under a sentence saying the
	// parent "declares N initializer(s) the receiver path refused, and only
	// an init-less struct's getters are read on an owned value". Its second
	// clause is false now -- an unwrapped group's getters ARE read -- so a
	// refused initializer is not why any of these rows failed to bind, and
	// the sentence named the wrong cause on every row it printed.
	//
	// propertyBindingRefusal does know the cause, and it is the same routine
	// the init-less half already answers from. Asking it on both halves was
	// measured: SDK-wide it moves 23 rows off the blanket string, 21 whose
	// parent is a local extension on which only a get-only description or
	// debugDescription String getter is measured and 2 whose property is
	// typed Spatial.Angle2D.
	gr := g.initlessGroups[receiverMemberOf(d)]
	if gr == nil {
		gr = g.unwrappedGroups[receiverMemberOf(d)]
	}
	if gr == nil {
		return "owned value property: the getter did not bind"
	}
	pb, why := g.propertyBindingRefusal(d, gr.kind, gr.isClass)
	switch {
	case why != "":
		return "owned value property: " + why
	case pb.ValueResult != "":
		return "owned value property: result " + pb.ValueResult + " is a resilient struct; an owned value carries no value-chain property"
	}
	return "owned value property: Go name " + pb.GoName + " is already bound by another property"
}

// acceptOwnedValueProperties is the accounting pass for owned-value
// properties. It runs after res.OwnedValues is computed, because the refusal
// loop in Generate names a member of an init-less struct before the owned
// value that carries its getter exists: a refused KindVar whose parent is an
// emitted owned value with a getter of the same identity moves to Accepted,
// and one whose parent is such a value but which stayed unbound gets the
// reason [Generator.ownedValueRefusal] names instead of the blanket string.
//
// There are two blanket strings, not one, and keying on either is the whole
// point of the pass. A member written in the type's own body reaches the
// refusal loop carrying "property accessor is unresolved or unsupported"; one
// written in an extension of the same type reaches it carrying
// [swiftinterface.Classify]'s default for a non-static var, which is written
// before a nominal or a module has been looked at. The two describe the same
// unbound state and the pass has no reason to tell them apart -- but while it
// matched only the first, an extension getter this generator had already
// emitted stayed in the ledger as refused, under a sentence saying its symbol
// is neither mangled nor called. Foundation's TimeZone.description is one:
// the binding reads it through $s10Foundation8TimeZoneV11descriptionSSvg and
// the emitted differential compares that read against Swift's own
// TimeZone.current.description.
//
// [TestOwnedValueGetterNotReportedRefused] holds the invariant the missing
// string broke: no declaration whose getter this generator emitted may appear
// in res.Refused.
func (g *Generator) acceptOwnedValueProperties(res *Result) {
	blanket := map[string]bool{
		"property accessor is unresolved or unsupported": true,
		swiftinterface.UnmeasuredPropertyDefault:         true,
	}
	getters := make(map[string]string)
	owned := make(map[string]bool)
	for _, v := range res.OwnedValues {
		if receiverNamed(res.Receivers, v.GoName) {
			continue
		}
		owned[v.TypeName] = true
		for _, p := range v.Properties {
			getters[p.Identity] = p.Getter
		}
	}
	if len(owned) == 0 {
		return
	}
	kept := res.Refused[:0]
	for _, r := range res.Refused {
		d := &g.Decls[r.Index]
		if !blanket[r.Reason] || d.Kind != swiftinterface.KindVar || d.IsStatic || !owned[receiverMemberOf(d)] {
			kept = append(kept, r)
			continue
		}
		if sym, ok := getters[declIdentity(d)]; ok {
			res.Accepted = append(res.Accepted, acceptedDeclaration(r.Index, d, sym))
			continue
		}
		r.Reason = g.ownedValueRefusal(d)
		kept = append(kept, r)
	}
	res.Refused = kept
}

// relabelReceiverlessScalarProperties is the arm of the Slice D sole
// counterfactual, which asks what a scalar property of a value-chain
// reachable parent would be refused for once the receiver construction
// requirement is lifted. It renames, it never accepts: the counterfactual
// measures a next blocker, not a widening.
//
// It runs after [Generator.acceptOwnedValueProperties] because that pass
// keys on the blanket string, and armed inside
// [Generator.receiverRefusalKind] this replaced the string before the pass
// could read it. That withheld the 27 SwiftUI hashValue getters the pass
// promotes since the hashValue routing landed, so the counterfactual
// measured its own interference -- lost 27 -- rather than its subject.
// Here a promoted row is already out of res.Refused and cannot be renamed.
func (g *Generator) relabelReceiverlessScalarProperties(res *Result) {
	if !g.measureReceiverlessScalarProperty {
		return
	}
	const blanket = "property accessor is unresolved or unsupported"
	for i := range res.Refused {
		r := &res.Refused[i]
		d := &g.Decls[r.Index]
		if r.Reason != blanket || d.Kind != swiftinterface.KindVar || d.IsStatic {
			continue
		}
		// InterfaceOrientation.id is the one row of this family whose
		// parent IS built as a receiver, so the arm's sentence would be
		// false of it; it keeps the blanket string.
		if !g.valueChain(d.ParentType) || declIdentity(d) == "SwiftUI.InterfaceOrientation.id.getter" {
			continue
		}
		if _, ok := g.propertyBinding(d, swiftmangle.Struct, false); !ok {
			continue
		}
		r.Reason = "receiverless scalar property: parent was not built as receiver"
	}
}

// emitOwnedValues writes the Go type for each value a chain hands back.
func (g *Generator) emitOwnedValues(b *bytes.Buffer, pkg string, res *Result) {
	for _, v := range res.OwnedValues {
		// A result nominal that already has a receiver wrapper uses that
		// wrapper: both own the same metadata-sized ManagedValue storage.
		if ownedValueUsesReceiver(res, v) {
			continue
		}
		g.emitOwnedValue(b, pkg, v)
	}
	g.emitParseComponents(b, pkg, res)
}

// ownedValueUsesReceiver reports whether v uses an existing receiver wrapper
// instead of emitting a second wrapper for the same Swift nominal.
func ownedValueUsesReceiver(res *Result, v OwnedValue) bool {
	for _, r := range res.Receivers {
		if r.GoName == v.GoName {
			return true
		}
	}
	return false
}

func (g *Generator) emitOwnedValue(b *bytes.Buffer, pkg string, v OwnedValue) {
	name := v.GoName
	closed := pkg + ": " + name + ": %w"

	if len(v.Cases) > 0 {
		fmt.Fprintf(b, "// %s owns one %s.%s, a resilient enum. Its storage is sized and\n", name, g.Module, v.TypeName)
		fmt.Fprintf(b, "// aligned from the type's own value witness table at run time, and\n")
		fmt.Fprintf(b, "// [%s.Close] destroys it through the same table.\n//\n", name)
		fmt.Fprintf(b, "// There is one factory per case, [Handle.%s%s] among them; a value\n", name, v.Cases[0].GoName)
		fmt.Fprintf(b, "// is passed to a call by the address of its storage.\n")
	} else {
		fmt.Fprintf(b, "// %s owns one %s.%s a call answered. Its storage is sized and\n", name, g.Module, v.TypeName)
		fmt.Fprintf(b, "// aligned from the type's own value witness table at run time, and\n")
		fmt.Fprintf(b, "// [%s.Close] destroys it through the same table.\n//\n", name)
		fmt.Fprintf(b, "// The type declares no initializer this package can call, so there is no\n")
		fmt.Fprintf(b, "// constructor for it: a value of this type exists only because a call\n")
		fmt.Fprintf(b, "// produced one.\n")
	}
	fmt.Fprintf(b, "type %s struct {\n\tlib *Handle\n\tgen uint64\n\tvalue *swiftruntime.ManagedValue\n}\n\n", name)

	fmt.Fprintf(b, "func (v *%s) check(lib *Handle) error {\n", name)
	b.WriteString("\tif v == nil || v.lib == nil || v.value == nil {\n")
	fmt.Fprintf(b, "\t\treturn fmt.Errorf(%q, swiftcall.ErrClosed)\n\t}\n", closed)
	b.WriteString("\tif lib != nil && v.lib != lib {\n")
	fmt.Fprintf(b, "\t\treturn fmt.Errorf(%q, swiftcall.ErrForeignHandle)\n\t}\n", closed)
	b.WriteString("\tif v.lib.gen == 0 || v.gen != v.lib.gen {\n")
	fmt.Fprintf(b, "\t\treturn fmt.Errorf(%q, swiftcall.ErrClosed)\n\t}\n", closed)
	b.WriteString("\treturn nil\n}\n\n")

	// The doc comment is the disclosure. It says what the bytes ARE — the
	// value's own storage — and refuses to say what they MEAN, because the
	// interface does not say and this generator did not measure it.
	fmt.Fprintf(b, "// Size reports the byte count the type's value witness table declares for\n")
	fmt.Fprintf(b, "// this value on this host, read at run time and never a constant.\n")
	fmt.Fprintf(b, "func (v *%s) Size() (int, error) {\n", name)
	b.WriteString("\tif err := v.check(nil); err != nil { return 0, err }\n")
	b.WriteString("\treturn int(v.value.Type().Layout().Size), nil\n}\n\n")

	fmt.Fprintf(b, "// StorageBytes copies this value's own storage — the Size bytes at its\n")
	fmt.Fprintf(b, "// address — and returns the copy.\n//\n")
	fmt.Fprintf(b, "// IT IS NOT A LAYOUT GUARANTEE. %s is a resilient type in a module built\n", v.TypeName)
	fmt.Fprintf(b, "// with library evolution, so the interface promises nothing about what is\n")
	fmt.Fprintf(b, "// at which offset inside those bytes, and a later build of the framework\n")
	fmt.Fprintf(b, "// may put something else there. What this method promises is exactly two\n")
	fmt.Fprintf(b, "// things: the byte count is the one the value witness table reports on\n")
	fmt.Fprintf(b, "// this host at this moment, and copying the storage is sound, which is\n")
	fmt.Fprintf(b, "// why it is refused for a non-trivial type — a value holding a reference\n")
	fmt.Fprintf(b, "// cannot be copied by reading its bytes.\n//\n")
	fmt.Fprintf(b, "// A caller that needs the value's MEANING must check these bytes against\n")
	fmt.Fprintf(b, "// something outside this package. The K2 gate does: it checks them\n")
	fmt.Fprintf(b, "// against a published NIST vector and against a Swift program run on the\n")
	fmt.Fprintf(b, "// same host.\n")
	fmt.Fprintf(b, "func (v *%s) StorageBytes() ([]byte, error) {\n", name)
	b.WriteString("\tif err := v.check(nil); err != nil { return nil, err }\n")
	b.WriteString("\tlayout := v.value.Type().Layout()\n")
	b.WriteString("\tif !layout.Trivial {\n")
	fmt.Fprintf(b, "\t\treturn nil, fmt.Errorf(%q)\n\t}\n",
		pkg+": "+name+": StorageBytes is refused for a non-trivial type: its storage holds a reference, not bytes")
	b.WriteString("\tif layout.Size == 0 {\n")
	fmt.Fprintf(b, "\t\treturn nil, fmt.Errorf(%q)\n\t}\n", pkg+": "+name+": the value witness table reports size 0")
	b.WriteString("\tout := make([]byte, layout.Size)\n")
	b.WriteString("\tcopy(out, unsafe.Slice((*byte)(v.value.Pointer()), layout.Size))\n")
	b.WriteString("\truntime.KeepAlive(v)\n\treturn out, nil\n}\n\n")

	g.emitOwnedEnumFactories(b, v)
	if len(v.Initializers) != 0 {
		writeWrappedComment(b, fmt.Sprintf("%s calls %s.%s.init?(rawValue:). An invalid raw value returns nil, nil. The caller owns a returned value and must Close it.", v.Initializers[0].GoName, g.Module, v.TypeName))
		g.emitReceiverInitializers(b, pkg, ReceiverBinding{GoName: v.GoName, Initializers: v.Initializers}, "OwnedMetadata"+v.GoName)
	}
	for _, property := range v.Properties {
		g.emitOwnedValueGetter(b, v, property)
	}
	for _, m := range v.Methods {
		if m.Component != nil {
			g.emitParseStrategyBuilder(b, v, m)
			continue
		}
		g.emitOwnedValueMethod(b, pkg, v, m)
	}

	fmt.Fprintf(b, "// Close ends this value's life, exactly once, through the type's own\n")
	fmt.Fprintf(b, "// destroy witness. A value that holds nothing reports nothing.\n")
	fmt.Fprintf(b, "func (v *%s) Close() error {\n", name)
	b.WriteString("\tif v == nil || v.lib == nil || v.value == nil { return nil }\n")
	b.WriteString("\terr := v.value.Destroy()\n\tv.value = nil\n\treturn err\n}\n\n")
}

// emitOwnedValueGetter writes one scalar or String getter of an owned value.
// It is the body [Generator.emitReceiver] writes for a receiver property:
// the value's own storage address in the self register, no arguments, and
// the answer read out of the result registers by receiverResultExpr.
func (g *Generator) emitOwnedValueGetter(b *bytes.Buffer, v OwnedValue, property PropertyBinding) {
	if property.ImportedRawType != "" {
		emitImportedRawProperty(b, ReceiverBinding{TypeName: v.TypeName, GoName: v.GoName}, property, "uintptr(v.value.Pointer())")
		return
	}
	name := v.GoName
	typ := property.Type
	zero := zeroValue(typ)
	fmt.Fprintf(b, "// %s reads %s.%s from this value's own storage.\n", property.GoName, v.TypeName, property.Name)
	fmt.Fprintf(b, "func (v *%s) %s() (%s, error) {\n", name, property.GoName, typ)
	fmt.Fprintf(b, "\tif err := v.check(nil); err != nil { return %s, err }\n", zero)
	fmt.Fprintf(b, "\tresult, err := %s.Execute(v.lib.%s, uintptr(v.value.Pointer()), 0, nil)\n\truntime.KeepAlive(v)\n", planVar(name+property.GoName+"Getter"), symbolVar(name+property.GoName+"Getter"))
	fmt.Fprintf(b, "\tif err != nil { return %s, err }\n", zero)
	b.WriteString(receiverResultExpr(typ))
}

// ownedPropertiesUse reports whether any owned value binds a property of
// one of the given Go types, which decides the imports the getters need.
func ownedPropertiesUse(res *Result, types ...string) bool {
	for _, v := range res.OwnedValues {
		if receiverNamed(res.Receivers, v.GoName) {
			continue
		}
		for _, p := range v.Properties {
			for _, t := range types {
				if p.Type == t {
					return true
				}
			}
		}
	}
	return false
}

// emitValueChainMethod writes one method of an opted-in chain: a mutating
// call that answers nothing, or a call that answers another resilient struct.
//
// Three things in here are decisions rather than mechanics.
//
// The receiver is passed as the ADDRESS OF THE WRAPPER'S OWN BUFFER and never
// as a copy of it. That is what makes the mutation land where the next call
// will read it; a binding that copied the receiver's words into a local, or
// that re-created the buffer per call, would lose every update but the last
// and would still return a well-formed digest of the last chunk alone.
//
// The buffer's second word is the END POINTER.
//
// The answer's storage is sized from the ANSWER's value witness table, not the
// receiver's, and is marked initialized only after the call returned without
// error. A buffer of zeroes is not a value, and destroying one hands the
// witness a null reference.
func (g *Generator) emitValueChainMethod(b *bytes.Buffer, pkg string, receiver ReceiverBinding, method MethodBinding, self string) {
	if method.URLResourceKeys {
		g.emitURLResourceValuesMethod(b, receiver, method, self)
		return
	}
	if method.URLResourceKey {
		g.emitURLResourceKeySingleMethod(b, receiver, method, self)
		return
	}
	if method.URLComponentsURL {
		g.emitURLComponentsURLMethod(b, receiver, method, self)
		return
	}
	typeName := receiver.GoName
	fmt.Fprintf(b, "// %s calls %s.%s(%s).\n", method.GoName, receiver.TypeName, method.SwiftName, swiftSelector(method.Labels))
	if method.Mutating {
		fmt.Fprintf(b, "// It is a MUTATING method: the self register carries the address of\n")
		fmt.Fprintf(b, "// this value's own storage and the callee writes through it, so the\n")
		fmt.Fprintf(b, "// effect of the call is on this value and there is nothing to read\n")
		fmt.Fprintf(b, "// back. Two calls accumulate; the second sees the first.\n")
	}
	if method.ValueResult != "" {
		fmt.Fprintf(b, "// It answers a %s.%s by value, through the indirect-result register,\n", g.Module, method.ValueResult)
		fmt.Fprintf(b, "// into storage sized from that type's own value witness table. The\n")
		fmt.Fprintf(b, "// caller owns the answer and must Close it.\n")
	}
	for _, param := range method.Params {
		if param == "[]*URLQueryItem" {
			b.WriteString("// It copies and borrows the query-item array for the call. The caller keeps\n// ownership of every input item. A nil slice is an empty array.\n")
		}
	}
	fmt.Fprintf(b, "// Its symbol is mangled in module %s.\n", method.ManglingModule)

	fmt.Fprintf(b, "func (v *%s) %s(", typeName, method.GoName)
	for i, typ := range method.Params {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(b, "a%d %s", i, typ)
	}
	fail := "return "
	if method.Result != "" {
		fmt.Fprintf(b, ") (%s, error) {\n", method.Result)
		fail = "return nil, "
	} else {
		b.WriteString(") error {\n")
	}
	fmt.Fprintf(b, "\tif err := v.check(nil); err != nil { %serr }\n", fail)
	if valueChainPins(method.Params) {
		b.WriteString("\tvar pinner runtime.Pinner\n\tdefer pinner.Unpin()\n")
	}
	fmt.Fprintf(b, "\targs := make([]swiftcall.Arg, 0, %s)\n", valueChainMethodArgCount(method.Params))
	var keepAlive []string
	for i, typ := range method.Params {
		name := fmt.Sprintf("a%d", i)
		switch typ {
		case "[]*URLQueryItem":
			fmt.Fprintf(b, "\tqueryArray, err := v.lib.makeQueryItems(%s)\n\tif err != nil {%serr}\n\tdefer func(){_ = queryArray.Release()}()\n\targs=append(args,swiftcall.Int(queryArray.Word()))\n", name, fail)
		case "[]byte":
			emitRawBufferArg(b, name)
		case "string":
			// The two String words in one Arg, count-and-flags
			// first, and the temporary released after the call: a
			// method argument is +0 guaranteed, so the callee does
			// not consume it. This is what emitReceiverArgs writes
			// for a String on the ordinary receiver path.
			fmt.Fprintf(b, "\t%s, err := swiftstring.FromUTF8(%s)\n", stringVar(i), name)
			fmt.Fprintf(b, "\tif err != nil { %serr }\n", fail)
			fmt.Fprintf(b, "\tdefer func() { _ = %s.Release() }()\n", stringVar(i))
			fmt.Fprintf(b, "\targs = append(args, swiftcall.Arg{Lo: uintptr(%s.CountAndFlags), Hi: %s.Object, Kind: swiftcall.KindInt})\n",
				stringVar(i), stringVar(i))
		case "int":
			fmt.Fprintf(b, "\targs = append(args, swiftcall.Int(uintptr(%s)))\n", name)
		case "bool":
			fmt.Fprintf(b, "\tif %s { args = append(args, swiftcall.Int(1)) } else { args = append(args, swiftcall.Int(0)) }\n", name)
		default:
			// A resilient struct of this module, passed BY ADDRESS:
			// one word holding the address of the storage that
			// wrapper already owns. The handle check is the
			// cross-handle refusal every other binding handed a
			// wrapped value makes, and nothing here releases the
			// argument: it is @in_guaranteed, so this caller
			// destroys it when the wrapper is closed and the callee
			// destroys nothing.
			fmt.Fprintf(b, "\tif err := %s.check(v.lib); err != nil { %serr }\n", name, fail)
			fmt.Fprintf(b, "\targs = append(args, swiftcall.Int(uintptr(%s.value.Pointer())))\n", name)
			keepAlive = append(keepAlive, name)
		}
	}
	plan := planVar(typeName + method.GoName)
	sym := symbolVar(typeName + method.GoName)
	if method.ValueResult == "" {
		// A String parameter has already declared err, and ":=" with
		// only a blank on its left declares nothing.
		assign := ":="
		for _, t := range method.Params {
			if t == "string" || t == "[]*URLQueryItem" {
				assign = "="
				break
			}
		}
		result := "_"
		if method.Throws {
			result = "result"
		}
		fmt.Fprintf(b, "\t%s, err %s %s.Execute(v.lib.%s, %s, 0, args)\n", result, assign, plan, sym, self)
		b.WriteString("\truntime.KeepAlive(v)\n")
		for _, name := range keepAlive {
			fmt.Fprintf(b, "\truntime.KeepAlive(%s)\n", name)
		}
		if method.Throws {
			// Execute carries x21 in Result.Err and returns a Go
			// error only for its own refusals, so a binding that
			// returned that error alone reported success on every
			// throw. The box is the caller's at +1 and exactly one
			// release destroys it, which is the contract
			// emitThrowCheck writes for a top-level function.
			b.WriteString("\tif err != nil { return err }\n")
			b.WriteString("\tif result.Err != 0 {\n")
			b.WriteString("\t\tthrown := swiftruntime.ExtractError(result.Err)\n")
			b.WriteString("\t\tv.lib.runtime.ErrorRelease(result.Err)\n")
			fmt.Fprintf(b, "\t\treturn fmt.Errorf(%q, thrown)\n\t}\n", pkg+": "+typeName+"."+method.GoName+": %w")
			b.WriteString("\treturn nil\n}\n\n")
			return
		}
		b.WriteString("\treturn err\n}\n\n")
		return
	}
	out := method.ValueResultGo
	fmt.Fprintf(b, "\tmeta, err := %s.Execute(v.lib.%s, 0, 0, nil)\n", planVar("OwnedMetadata"+out), symbolVar("OwnedMetadata"+out))
	b.WriteString("\tif err != nil { return nil, err }\n")
	b.WriteString("\ttyp, err := v.lib.runtime.TypeFromPointer(meta.R1)\n\tif err != nil { return nil, err }\n")
	b.WriteString("\tresult, err := swiftruntime.NewManagedValue(typ)\n\tif err != nil { return nil, err }\n")
	fmt.Fprintf(b, "\t_, err = %s.Execute(v.lib.%s, %s, uintptr(result.Pointer()), args)\n", plan, sym, self)
	b.WriteString("\truntime.KeepAlive(v)\n")
	for _, name := range keepAlive {
		fmt.Fprintf(b, "\truntime.KeepAlive(%s)\n", name)
	}
	b.WriteString("\tif err != nil { result.Discard(); return nil, err }\n")
	b.WriteString("\tresult.SetInitialized()\n")
	fmt.Fprintf(b, "\treturn &%s{lib: v.lib, gen: v.lib.gen, value: result}, nil\n}\n\n", out)
}

// valueChainUndifferentiated reports that the generated differential emits no
// case for a method, and it is a disclosure rather than a convenience.
//
// The differential compares one Go string against one Swift string, and a
// value chain has neither at its call sites. A mutating call answers Void, so
// Swift's own expression for it is `v.update(bufferPointer: …)` with nothing
// to print; and the answer of the last call is a resilient struct whose
// rendering would be exactly the layout claim this generator refuses to make.
// Emitting a row that compared "ok" against "ok" would be a case that passes
// whatever the binding does, which is the failure the differential exists
// against.
//
// So these two shapes are gated OUTSIDE the generated test, by a gate that
// names a published constant: see the K2 gate in internal/cryptokit. This
// function exists so that "the differential does not cover it" is a fact in
// the generator's source rather than something a reader has to notice.
func valueChainUndifferentiated(method MethodBinding) bool {
	return method.bookmarkCreation || method.Mutating || method.ValueResult != ""
}

// valueChainPins reports whether a method's arguments need a pinner: a Go
// slice handed to Swift must not move while the callee reads it.
func valueChainPins(params []string) bool {
	for _, t := range params {
		if t == "[]byte" {
			return true
		}
	}
	return false
}

// emitRawBufferArg writes the two words an UnsafeRawBufferPointer travels in.
//
// The second word is the END POINTER. This is the single fact in K2 that a
// plausible-looking binding gets wrong in silence: passing the count instead
// makes CryptoKit read from the buffer's address to that address as an offset,
// which faulted two megabytes past a three-byte message when it was measured.
//
// An empty slice is (0, 0), which is what the compiler emits for
// UnsafeRawBufferPointer(start: nil, count: 0) and what SHA256 of the empty
// message was produced with.
func emitRawBufferArg(b *bytes.Buffer, name string) {
	fmt.Fprintf(b, "\tif len(%s) == 0 {\n", name)
	b.WriteString("\t\targs = append(args, swiftcall.Int(0), swiftcall.Int(0))\n")
	b.WriteString("\t} else {\n")
	fmt.Fprintf(b, "\t\tpinner.Pin(&%s[0])\n", name)
	fmt.Fprintf(b, "\t\tstart := uintptr(unsafe.Pointer(&%s[0]))\n", name)
	fmt.Fprintf(b, "\t\targs = append(args, swiftcall.Int(start), swiftcall.Int(start+uintptr(len(%s))))\n", name)
	b.WriteString("\t}\n")
}

// valueChainMethodArgCount is the capacity the generated args slice is made
// with: one word per parameter, two for a buffer.
func valueChainMethodArgCount(params []string) string {
	n := 0
	for _, t := range params {
		if t == "[]byte" {
			n += 2
			continue
		}
		n++
	}
	return strconv.Itoa(n)
}

// ownedValuePropertyBinding builds a getter-only property of a value-chain
// receiver whose type is a same-module resilient struct, or reports that it
// could not. It is reached from [Generator.propertyBinding] only after
// [receiverGoType] has answered that the type is neither a scalar nor a
// String.
//
// The getter is the value-chain method shape with no parameters: self is the
// address of the receiver's own storage in the self register, and the answer
// comes back through the indirect-result register into storage sized from
// the answer's own value witness table. That is the convention
// docs/specs/owned-value-property-getters-2026-09-02.md measured on
// Foundation.URL.absoluteURL and .standardizedFileURL and on the fixture;
// what it did not measure is refused here by shape: a class receiver, a
// property of an extension, a stored var or a computed property with a
// setter (the setter's parameter convention is a separate measurement), a
// coroutine accessor, and any type neither
// [Generator.foundationDataResult] nor [Generator.ownedValueFor] will hand
// back.
//
// The two arms differ only in where the answer arrives. ownedValueFor
// answers for a resilient struct, whose value travels through the
// indirect-result register; foundationDataResult answers only for
// Foundation.Data, whose two words were measured in the result registers
// themselves. A type admitted by neither is refused, and a frozen type is
// not admitted by the second merely for being frozen: see
// docs/specs/foundation-data-direct-result-2026-09-12.md.
//
// The second result is the reason it did not bind, "" when it did.
func (g *Generator) ownedValuePropertyBinding(d *swiftinterface.Decl, kind swiftmangle.Nominal, isClass bool) (PropertyBinding, string) {
	if isClass {
		return PropertyBinding{}, "unsupported property type " + strings.TrimSpace(d.Results[0]) + " on a class receiver"
	}
	if g.urlParseStrategyGetter(d) {
		return g.urlParseStrategyGetterBinding(d, kind)
	}
	if d.Scope != swiftinterface.ScopeType || !g.valueChain(d.ParentType) {
		return PropertyBinding{}, "unsupported property type " + strings.TrimSpace(d.Results[0])
	}
	for _, accessor := range d.Accessors {
		if accessor != "get" {
			return PropertyBinding{}, "resilient struct property with accessor " + accessor + "; only a getter is measured"
		}
	}
	// A stored property prints no accessor block. A stored let is
	// getter-only; a stored var has a setter, and nothing here calls one.
	if len(d.Accessors) == 0 && !d.IsLet {
		return PropertyBinding{}, "resilient struct stored var; its setter is unmeasured"
	}
	spelling := g.resolveAlias(d.Results[0])
	// The direct arm first: a type whose result convention has been
	// measured in the result registers is not reached by ownedValueFor,
	// which refuses a frozen type by shape. If nothing admits the
	// spelling directly, control falls through and the refusal string is
	// the one it always was.
	if owned, words, ok := g.foundationDataResult(spelling); ok {
		getter, reason := g.ownedGetterSymbol(d, kind, spelling)
		if reason != "" {
			return PropertyBinding{}, reason
		}
		return PropertyBinding{
			Identity: declIdentity(d), Name: d.Name, GoName: exportedName(d.Name),
			Getter: getter, Type: "*" + owned.GoName, IsComputed: len(d.Accessors) > 0,
			ValueResult: owned.TypeName, ValueResultGo: owned.GoName, OwnedValue: owned,
			DirectResultWords: words,
			GetterPlan: swiftcall.Plan{
				Symbol: getter,
				Self:   swiftcall.SelfPointer,
				Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0, Count: words},
			},
		}, ""
	}
	// An Optional of an owned value is the same call with one more read
	// on the answer. The payload spelling is what names the type whose
	// metadata sizes the payload box; the FULL spelling, question mark
	// included, is what the mangler needs -- it writes the Sg the getter
	// symbol carries, and the payload spelling mangles a different name
	// that resolves to nothing. The question mark is stripped here and
	// not in [Generator.ownedValueFor], which is shared with the
	// value-chain method result and static getter. Static function results
	// have their own exact admission gate in optionalOwnedFunctionResult.
	payload := spelling
	optional := false
	if inner, ok := optionalPayload(spelling); ok {
		payload, optional = inner, true
	}
	owned, ok := g.ownedValueFor(payload)
	if !ok {
		return PropertyBinding{}, "unsupported property type " + spelling + "; no owned value is emitted for it"
	}
	getter, reason := g.ownedGetterSymbol(d, kind, spelling)
	if reason != "" {
		return PropertyBinding{}, reason
	}
	return PropertyBinding{
		Identity: declIdentity(d), Name: d.Name, GoName: exportedName(d.Name),
		Getter: getter, Type: "*" + owned.GoName, IsComputed: len(d.Accessors) > 0,
		ValueResult: owned.TypeName, ValueResultGo: owned.GoName, OwnedValue: owned,
		OptionalValue: optional,
		GetterPlan: swiftcall.Plan{
			Symbol:         getter,
			Self:           swiftcall.SelfPointer,
			IndirectResult: true,
		},
	}, ""
}

// ownedGetterSymbol mangles and probes the getter of an owned-value
// property. Both arms of [Generator.ownedValuePropertyBinding] call it, so
// the direct-result arm and the indirect one cannot mangle a member two
// different ways. The second result is the reason it did not resolve, ""
// when it did.
func (g *Generator) ownedGetterSymbol(d *swiftinterface.Decl, kind swiftmangle.Nominal, spelling string) (string, string) {
	module := g.manglingModuleOf(d)
	if module == "" {
		return "", "no mangling module for the parent type"
	}
	if g.propertyBindingVisit != nil {
		g.propertyBindingVisit(d)
	}
	kinds := g.manglingTypeKinds(module, d.ParentType, []string{spelling})
	getter, err := swiftmangle.MangleAccessor(swiftmangle.Property{Module: module, Nominal: d.ParentType, NominalKind: kind, Name: d.Name, Type: spelling, TypeKinds: kinds}, swiftmangle.Get)
	if err != nil {
		return "", "getter mangler: " + err.Error()
	}
	if err := g.Probe(getter); err != nil {
		return "", "getter symbol " + getter + " did not probe: " + err.Error()
	}
	return getter, ""
}

// commentWidth is the column a generated doc comment wraps at, counting the
// "// " that starts the line. Hard-coded line breaks in a format string do
// not know how long the name substituted into them is: the owned-value
// property comment wrote its own breaks and reached 107 columns in
// RealityFoundation, whose module and type names are the longest of the
// frameworks that admit one.
const commentWidth = 72

// writeWrappedComment writes text as a "// " doc comment filled to
// [commentWidth]. A single word longer than the budget goes on a line of its
// own rather than being split, because a Swift type name broken across lines
// is no longer a name anything can search for.
func writeWrappedComment(b *bytes.Buffer, text string) {
	words := strings.Fields(text)
	line := "//"
	for _, w := range words {
		if len(line)+1+len(w) > commentWidth && line != "//" {
			b.WriteString(line + "\n")
			line = "//"
		}
		line += " " + w
	}
	if line != "//" {
		b.WriteString(line + "\n")
	}
}

// emitOwnedValueProperty writes the getter of an owned-value property. It is
// [Generator.emitValueChainMethod]'s owned-result tail with no arguments:
// the answer's storage is sized from the ANSWER's value witness table and
// marked initialized only after the call returned without error.
//
// A property whose DirectResultWords is positive reads the answer out of
// the result registers instead, and the storage it is written into is the
// same storage, sized the same way and destroyed by the same Close. The
// layout guard runs before the call, so a runtime layout that disagrees
// with the plan's word count refuses rather than mis-sizing the store or
// dropping a +1 answer.
func (g *Generator) emitOwnedValueProperty(b *bytes.Buffer, pkg string, receiver ReceiverBinding, property PropertyBinding, self string) {
	if property.OptionalValue {
		g.emitOptionalOwnedValueProperty(b, receiver, property, self)
		if property.resourceDateSetter {
			emitResourceDateSetter(b, receiver, property)
		}
		return
	}
	typeName := receiver.GoName
	out := property.ValueResultGo
	words := property.DirectResultWords
	where := "through the indirect-result register"
	if words > 0 {
		where = fmt.Sprintf("in %d integer result registers", words)
	}
	writeWrappedComment(b, fmt.Sprintf(
		"%s reads %s.%s. It answers a %s.%s by value, %s, "+
			"into storage sized from that type's own value witness table. The caller owns "+
			"the answer and must Close it.",
		property.GoName, receiver.TypeName, property.Name, g.Module, property.ValueResult, where))
	fmt.Fprintf(b, "func (v *%s) %s() (*%s, error) {\n", typeName, property.GoName, out)
	b.WriteString("\tif err := v.check(nil); err != nil { return nil, err }\n")
	fmt.Fprintf(b, "\tmeta, err := %s.Execute(v.lib.%s, 0, 0, nil)\n", planVar("OwnedMetadata"+out), symbolVar("OwnedMetadata"+out))
	b.WriteString("\tif err != nil { return nil, err }\n")
	b.WriteString("\ttyp, err := v.lib.runtime.TypeFromPointer(meta.R1)\n\tif err != nil { return nil, err }\n")
	if words > 0 {
		emitDirectResultGuard(b, words, "typ", pkg+": "+typeName+"."+property.GoName+": direct result layout mismatch: %v")
	}
	b.WriteString("\tresult, err := swiftruntime.NewManagedValue(typ)\n\tif err != nil { return nil, err }\n")
	got := "_, err ="
	if words > 0 {
		got = "r, err :="
	}
	indirect := "uintptr(result.Pointer())"
	if words > 0 {
		// The answer is in the result registers, so there is no
		// buffer for the callee to write through.
		indirect = "0"
	}
	fmt.Fprintf(b, "\t%s %s.Execute(v.lib.%s, %s, %s, nil)\n", got, planVar(typeName+property.GoName+"Getter"), symbolVar(typeName+property.GoName+"Getter"), self, indirect)
	b.WriteString("\truntime.KeepAlive(v)\n")
	b.WriteString("\tif err != nil { result.Discard(); return nil, err }\n")
	if words > 0 {
		emitDirectResultStore(b, words, "result", "r")
	}
	b.WriteString("\tresult.SetInitialized()\n")
	if words > 0 {
		b.WriteString("\truntime.KeepAlive(result)\n")
	}
	fmt.Fprintf(b, "\treturn &%s{lib: v.lib, gen: v.lib.gen, value: result}, nil\n}\n\n", out)
}

// emitOptionalOwnedValueProperty reads an indirect Optional result using runtime
// metadata. The payload value witness table distinguishes none from some;
// copying the payload lets the returned wrapper outlive the optional buffer.
func (g *Generator) emitOptionalOwnedValueProperty(b *bytes.Buffer, receiver ReceiverBinding, property PropertyBinding, self string) {
	typeName := receiver.GoName
	out := property.ValueResultGo
	writeWrappedComment(b, fmt.Sprintf(
		"%s reads %s.%s. It answers an Optional<%s.%s> through the indirect-result "+
			"register and reads the tag off it: a nil first result with a nil error is "+
			"Swift's .none and nothing else is. A non-nil answer is owned by the caller "+
			"and must be Closed.",
		property.GoName, receiver.TypeName, property.Name, g.Module, property.ValueResult))
	fmt.Fprintf(b, "func (v *%s) %s() (*%s, error) {\n", typeName, property.GoName, out)
	b.WriteString("\tif err := v.check(nil); err != nil { return nil, err }\n")
	fmt.Fprintf(b, "\tmeta, err := %s.Execute(v.lib.%s, 0, 0, nil)\n", planVar("OwnedMetadata"+out), symbolVar("OwnedMetadata"+out))
	b.WriteString("\tif err != nil { return nil, err }\n")
	b.WriteString("\ttyp, err := v.lib.runtime.TypeFromPointer(meta.R1)\n\tif err != nil { return nil, err }\n")
	b.WriteString("\toptType, err := v.lib.runtime.OptionalType(typ)\n\tif err != nil { return nil, err }\n")
	b.WriteString("\toptVal, err := swiftruntime.NewManagedValue(optType)\n\tif err != nil { return nil, err }\n")
	fmt.Fprintf(b, "\t_, err = %s.Execute(v.lib.%s, %s, uintptr(optVal.Pointer()), nil)\n", planVar(typeName+property.GoName+"Getter"), symbolVar(typeName+property.GoName+"Getter"), self)
	b.WriteString("\truntime.KeepAlive(v)\n")
	b.WriteString("\tif err != nil { optVal.Discard(); return nil, err }\n")
	b.WriteString("\toptVal.SetInitialized()\n")
	emitOptionalOwnedResultTail(b, out, "v.lib")
	b.WriteString("}\n\n")
}

// packageUsesOptionalOwnedResult reports whether a binding or property joins
// Optional cleanup errors, requiring the generated errors import.
func packageUsesOptionalOwnedResult(res *Result) bool {
	for _, b := range res.Bound {
		if b.OptionalValue {
			return true
		}
	}
	for _, r := range res.Receivers {
		for _, p := range r.Properties {
			if p.OptionalValue {
				return true
			}
		}
		for _, m := range r.Methods {
			if m.URLComponentsURL {
				return true
			}
		}
	}
	return false
}

// ownedPropertyWitnesses lists the scalar and String properties of the value
// an owned-value property answers, which are what its differential rows
// compare: Swift prints value.prop.witness and Go reads the witness through
// the owned value. A resilient struct has no layout Go may decode, so the
// value itself is never compared.
//
// An owned-value property whose answer has no such witness gets no row at
// all, and that is a disclosure rather than a convenience: a row comparing
// "ok" against "ok" would pass whatever the binding does.
//
// CORRECTED 2026-09-03. This comment used to say that the fixture and
// Foundation.URL both answer types with witnesses, "so every owned-value
// property this generator has bound so far is differentiated". That was
// false, and the sentence was the kind nothing could refute: it named no
// population and no count. Measured instead, on this host's SDK:
//
//	framework           admitted  differentiated
//	Foundation                35              28
//	Symbols                   68               0
//	CryptoKit                 12               6
//	RealityFoundation          4               0
//	SwiftData                  2               0
//	SwiftUI                    2               0
//	total                    123              34
//
// Foundation's 35 include the two Foundation.Data answers --
// URL.dataRepresentation and CharacterSet.bitmapRepresentation -- and both
// are differentiated, because the Data receiver generated beside them
// carries a scalar count for the row to compare. Its seven undifferentiated
// are IndexSet.RangeView, .StartIndex and .EndIndex, Locale.Calendar,
// .Language and .TimeZone, and URL.FormatStyle.parseStrategy, whose rows
// compare it through URL.ParseStrategy.parse(_:) rather than a witness. CryptoKit's six differentiated are the NIST
// publicKey getters, whose answer type carries a pemRepresentation witness.
//
// So 89 of the 123 owned-value property getters this generator admits from
// the SDK carry no differential row of their own. They rest on the
// mechanism measured on the fixture (swiftfixture.AccS2.point/.swapped)
// and on Foundation.URL, and on nothing else.
// TestOwnedValuePropertyDifferentiationIsDisclosed pins that pair per
// framework, which is what makes this paragraph refutable: the table above
// is that test's `want` map, and the totals are the pair it asserts.
func (g *Generator) ownedPropertyWitnesses(receivers []ReceiverBinding, property PropertyBinding) []PropertyBinding {
	receiver, ok := receiverForValueResult(receivers, property.ValueResult)
	if !ok {
		return nil
	}
	var out []PropertyBinding
	for _, w := range receiver.Properties {
		if w.ValueResult != "" || w.Name == "hashValue" || g.hasExternalPropertyOracle(w) {
			continue
		}
		out = append(out, w)
	}
	return out
}

// ownedPropertyVerifyName is the name of the differential helper for one
// witness of one owned-value property. The two sites that write it -- the
// helper's declaration and the row that calls it -- read it from here so
// they cannot drift.
//
// The prefix is not "swiftVerify". A scalar property of the receiver the
// owned value has is already emitted as
// swiftVerify<owned receiver><witness>, and Foundation has three pairs that
// collide under that spelling: Locale.collation and the LocaleCollation
// receiver's own debugDescription both spell
// swiftVerifyLocaleCollationDebugDescription, and so do
// measurementSystem and numberingSystem. The generated package did not
// compile.
func ownedPropertyVerifyName(receiver ReceiverBinding, property, witness PropertyBinding) string {
	return "swiftVerifyOwnedProperty" + receiver.GoName + receiver.arm + property.GoName + witness.GoName
}

// emitOwnedPropertyVerifyHelper writes the Go side of one witness row: build
// the receiver, read the owned value, read the witness through it, close
// both, and render the witness the way the scalar helpers do.
//
// The render goes through [verifyRender] and not fmt.Sprint, so that a
// witness whose Go spelling differs from Swift's print is rendered once and
// in one place. A [Swift.String] witness is the shape that made this matter:
// fmt.Sprint of a []string writes [a b c] where Swift writes ["a", "b", "c"],
// so a hardcoded fmt.Sprint here compared two spellings of the same value and
// reported a lowering that agrees as one that does not.
//
// Two shapes answer "nil" rather than a witness, and the Swift side spells
// both the same way: a failable initializer that answered .none, so there is
// no receiver to read through, and an optional property that answered .none,
// so there is no value. A nil first result from an optional getter is .none
// and only .none -- an error is returned as an error -- so the nil branch
// here is a measurement of the tag and not a swallowed failure.
func emitOwnedPropertyVerifyHelper(b *bytes.Buffer, receiver ReceiverBinding, property, witness PropertyBinding) {
	fmt.Fprintf(b, "func %s(", ownedPropertyVerifyName(receiver, property, witness))
	for i, typ := range receiver.InitParams {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(b, "a%d %s", i, typ)
	}
	fmt.Fprintf(b, ") string {\n\tv, err := lib.%s(", receiver.primaryConstructor())
	for i := range receiver.InitParams {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(b, "a%d", i)
	}
	b.WriteString(")\n\tif err != nil { panic(err) }\n")
	// The receiver-typed arguments are storage the caller built and
	// nothing else releases; the initializer borrowed it, so it is dead
	// as soon as the receiver exists. This closes them before the nil
	// branch below rather than after, because a failable initializer
	// that answered .none returns from here and would otherwise leave a
	// pinned ManagedValue for the collector to panic on. No receiver
	// reached this helper with such an argument until the differential
	// began building one per constructor: URL's primary takes a String,
	// and init?(string:relativeTo:) is the first arm that takes a URL.
	emitCloseValueArgs(b, receiver, receiver.InitParams, "a")
	if receiver.differentialInitializer().Failable {
		b.WriteString("\tif v == nil { return \"nil\" }\n")
	}
	fmt.Fprintf(b, "\tp, err := v.%s()\n\tif err != nil { panic(err) }\n", property.GoName)
	if property.OptionalValue {
		b.WriteString("\tif p == nil {\n\t\tif err := v.Close(); err != nil { panic(err) }\n\t\treturn \"nil\"\n\t}\n")
	}
	fmt.Fprintf(b, "\tgot, err := p.%s()\n\tif err != nil { panic(err) }\n", witness.GoName)
	b.WriteString("\tif err := p.Close(); err != nil { panic(err) }\n")
	b.WriteString("\tif err := v.Close(); err != nil { panic(err) }\n")
	fmt.Fprintf(b, "\treturn %s\n}\n\n", propertyRender(witness, "got"))
}

// emitOptionalOwnedResultTail copies a present payload and destroys the temporary.
func emitOptionalOwnedResultTail(b *bytes.Buffer, out, lib string) {
	b.WriteString("\ttag, err := typ.SinglePayloadTag(optVal.Pointer(), 1)\n")
	b.WriteString("\tif err != nil {\n\t\tif dErr := optVal.Destroy(); dErr != nil { err = errors.Join(err, dErr) }\n\t\treturn nil, err\n\t}\n")
	b.WriteString("\tif tag > 1 {\n\t\terr := fmt.Errorf(\"invalid optional tag %d\", tag)\n\t\tif dErr := optVal.Destroy(); dErr != nil { err = errors.Join(err, dErr) }\n\t\treturn nil, err\n\t}\n")
	b.WriteString("\tif tag == 1 {\n\t\tif err := optVal.Destroy(); err != nil { return nil, err }\n\t\treturn nil, nil\n\t}\n")
	b.WriteString("\tvalue, err := swiftruntime.NewManagedValue(typ)\n\tif err != nil {\n\t\tif dErr := optVal.Destroy(); dErr != nil { err = errors.Join(err, dErr) }\n\t\treturn nil, err\n\t}\n")
	b.WriteString("\tif err := value.InitializeCopy(optVal.Pointer()); err != nil {\n")
	b.WriteString("\t\tvalue.Discard()\n\t\tif dErr := optVal.Destroy(); dErr != nil { err = errors.Join(err, dErr) }\n\t\treturn nil, err\n\t}\n")
	b.WriteString("\tif err := optVal.Destroy(); err != nil {\n\t\tif dErr := value.Destroy(); dErr != nil { err = errors.Join(err, dErr) }\n\t\treturn nil, err\n\t}\n")
	fmt.Fprintf(b, "\treturn &%s{lib: %s, gen: %s.gen, value: value}, nil\n", out, lib, lib)
}

func ownedValueNamed(values []OwnedValue, name string) bool {
	for _, v := range values {
		if v.GoName == name {
			return true
		}
	}
	return false
}
