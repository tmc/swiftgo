package swiftgen

import (
	"strings"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftdispatch"
	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

// receiverParamType is the Go type of one initializer or method parameter
// of a receiver: [receiverGoType] plus Swift.Int?, which lowers to the
// generated OptionalInt.
//
// The two additions this slice made are placed exactly as the top-level
// shape path places them, and by the same measurements: a Float is the low
// 32 bits of the next s register (mixIntDoubleFloat, abiReturnFloat), and
// an Int? is two consecutive integer words, the payload first and a tag
// second that is 0 for .some and 1 for .none (g1mxOptionalInt, optionalShape
// in shape.go). What this path adds is expressing them on a receiver, whose
// initializer additionally carries the metatype in x20 and, for a resilient
// struct, the result buffer in x8; neither moves an argument register.
func receiverParamType(spelling string) (string, bool) {
	if t, ok := receiverGoType(spelling); ok {
		return t, true
	}
	switch strings.TrimSpace(spelling) {
	case "Swift.Int?", "Int?":
		return "OptionalInt", true
	}
	return "", false
}

// receiverGoType is [goType] plus String, which a wrapper's initializer,
// method or property may carry where a top-level binding always could.
//
// The wider set is the receiver path's alone. String is two consecutive
// integer words at +0 guaranteed — the caller builds the value, the callee
// neither retains nor releases it, and the caller releases after the call —
// and a String RESULT arrives at +1, so the reader copies the bytes out and
// then releases exactly once. Both conventions are the shape-driven path's,
// measured in B3b; what V1 adds is expressing them on a receiver, which is
// what a Foundation.URL built from a path and read back through .path needs.
func receiverGoType(spelling string) (string, bool) {
	if t, ok := goType(spelling); ok {
		return t, true
	}
	switch strings.TrimSpace(spelling) {
	case "Swift.Int64", "Int64":
		return "int64", true
	case "Swift.Int32", "Int32":
		return "int32", true
	case "Swift.Int16", "Int16":
		return "int16", true
	case "Swift.Int8", "Int8":
		return "int8", true
	case "Swift.UInt", "UInt":
		return "uint", true
	case "Swift.UInt64", "UInt64":
		return "uint64", true
	case "Swift.UInt32", "UInt32":
		return "uint32", true
	case "Swift.UInt16", "UInt16":
		return "uint16", true
	case "Swift.UInt8", "UInt8":
		return "uint8", true
	case "CoreFoundation.CGFloat", "CGFloat", "Foundation.TimeInterval", "TimeInterval":
		return "float64", true
	case "Swift.Float", "Float":
		return "float32", true
	case "Swift.String", "String":
		return "string", true
	}
	return "", false
}

// propertyGoType is receiverGoType plus the lowerings only a getter's result
// has: types that come back in the result registers but are not taken as an
// initializer or method parameter. Both the admission in propertyBinding and
// the reason receiverRefusalKind names read this one table, so a type cannot
// be admitted under one name and refused under another.
//
// The optional lowerings name the generated Go type rather than a Go scalar,
// and the ABI for each is recorded where it was measured:
//
//   - OptionalInt is Swift.Int?: a tag-word optional. The payload fills x0
//     and a tag in x1 is 1 for .none, 0 for .some (the same placement the
//     shape path reads for a top-level Int? result).
//   - OptionalString is Swift.String?: a spare-bit optional inside the
//     String's own two words. .some answers count-and-flags in x0 and the
//     object word in x1, which is never zero for a live String (a small or
//     empty String carries its discriminator there); .none answers x0 = 0,
//     x1 = 0. Measured with swiftc -O -emit-assembly, whose test for nil is
//     cmp x1, #0, and on the fixture in TestTypeLowerProperties.
//   - OptionalBool is Swift.Bool?: a spare-bit optional in ONE word. A Bool
//     takes only 0 and 1 in its byte, so .none is the byte 2, the first value
//     the payload cannot take (the placement optionalShape records for a
//     top-level Bool? and b3axOptionalBool measured). The getter answers it
//     in the low byte of x0 and nothing travels in x1.
//   - OptionalFloat64 is Swift.Double? (and CGFloat?, TimeInterval?): a
//     tag-word optional whose payload word is the Double's BITS. The getter
//     answers `fmov x0, d0; mov w1, #0` for .some and `mov x0, #0; mov w1,
//     #1` for .none; d0 carries nothing. Measured with swiftc -O
//     -emit-assembly on TlxOptFloat and in TestTypeLowerProperties; the
//     prediction it refuted (payload in d0, tag in x0) is the mutation arm
//     TL-10.
//   - OptionalFloat32 is Swift.Float?: five bytes packed in ONE word, the
//     Float's bits in the low four and the tag in byte 4 (.none is
//     0x1_0000_0000). Same measurement.
//   - []string is [Swift.String]: ONE integer word in x0 addressing the
//     reference-counted buffer, with no indirect result, the element count
//     inside that buffer at +16, and the element stride read from String's own
//     value witness table (16). The getter answers it at +1, so the caller
//     owes one release. Measured with swiftc -O -emit-assembly on
//     `u.pathComponents.count`, which compiles to `bl
//     _$s10Foundation3URLV14pathComponentsSaySSGvg; ldr x19, [x0, #16]; bl
//     _swift_bridgeObjectRelease`, and read back through swiftarray in both
//     the released and the deliberately-leaking arm. See
//     [Generator.arrayShape]; an Array-of-String PARAMETER stays refused.
func propertyGoType(spelling string) (string, bool) {
	if t, ok := receiverGoType(spelling); ok {
		return t, true
	}
	switch strings.TrimSpace(spelling) {
	case "Swift.Int?", "Int?":
		return "OptionalInt", true
	case "Swift.Int64?", "Int64?":
		return "OptionalInt64", true
	case "Swift.UInt64?", "UInt64?":
		return "OptionalUint64", true
	case "Swift.String?", "String?":
		return "OptionalString", true
	case "Swift.Bool?", "Bool?":
		return "OptionalBool", true
	case "Swift.Double?", "Double?", "CoreFoundation.CGFloat?", "CoreGraphics.CGFloat?", "CGFloat?", "Foundation.TimeInterval?", "TimeInterval?":
		return "OptionalFloat64", true
	case "Swift.Float?", "Float?":
		return "OptionalFloat32", true
	case "[Swift.String]", "[String]":
		return "[]string", true
	}
	return "", false
}

// propertyEnumShape is the one property lowering propertyGoType cannot name
// from the spelling alone: a frozen no-payload enum declared at the top level
// of the bound module, or its optional. The shape is the one enumShape and
// optionalShape already measured for a top-level result — one word whose low
// byte is the case's declaration index, with the first index the enum does
// not use standing for .none — and the getter answers it in x0 with nothing
// in x1. Measured on the fixture (swiftc -O: `mov w0, #1` for EpxEnum.fixed
// = .beta, `mov w0, #3` for EpxEnum.never = nil) and read in both directions
// by TestEnumPropProperties.
//
// The spelling must be the module's own: enumShape matches by base name, and
// a property of SwiftUI typed SwiftUICore.Axis names a declaration this
// generator has not parsed, whose case order it therefore cannot know.
func (g *Generator) propertyEnumShape(spelling string) (shape, bool) {
	typ := strings.TrimSpace(spelling)
	base := strings.TrimSuffix(typ, "?")
	if i := strings.LastIndex(base, "."); i >= 0 {
		if base[:i] != g.Module {
			return shape{}, false
		}
	}
	s, reason := g.shapeOf(typ)
	if reason != "" {
		return shape{}, false
	}
	switch {
	case s.kind == shapeEnum:
		return s, true
	case s.kind == shapeOptional && s.spare && s.elems[0].kind == shapeEnum:
		return s, true
	}
	return shape{}, false
}

// propertyArrayShape is the second property lowering propertyGoType names
// from the spelling but the emitter cannot emit from the name alone: an Array
// whose element is a String. The shape carries the element's mangled name,
// which is what resolves the Array metadata and the element's value witness
// table at Open, and the emitters key the generated Builder and reader off it.
//
// It answers only for a String element. An Array of Int or Double reaches a
// receiver property nowhere in the SDK this measured, and admitting one here
// would emit a reader whose element decode nothing observed on that path.
func (g *Generator) propertyArrayShape(spelling string) (shape, bool) {
	s, reason := g.shapeOf(strings.TrimSpace(spelling))
	if reason != "" || s.kind != shapeArray || s.elems[0].kind != shapeString {
		return shape{}, false
	}
	return s, true
}

// settableGoType reports whether a property setter taking this Go type has a
// measured argument placement: one integer word in x0 for an Int, a Bool or a
// Bool?, s0 for a Float and d0 for a Double. Every other spelling's setter is
// refused; see propertyBindingRefusal for the two reasons, register count and
// ownership.
func settableGoType(goResult string) bool {
	switch goResult {
	case "int", "bool", "float64", "float32", "OptionalBool":
		return true
	}
	return false
}

// urlSetter reports the two-word setter shapes measured against Foundation.
// String setters consume their argument; scalar optionals carry a separate tag.
// Keep admission within the URL family until other receivers have witnesses.
func urlSetter(module, nominal, typ string) bool {
	if module == "Foundation" && nominal == "URLQueryItem" {
		return typ == "string" || typ == "OptionalString"
	}
	if module != "Foundation" || (nominal != "URLComponents" && nominal != "URLResourceValues") {
		return false
	}
	return typ == "string" || typ == "OptionalString" || typ == "OptionalInt"
}

// propertyGoTypeSupported reports whether the property result has a lowering.
func propertyGoTypeSupported(goResult string) bool {
	switch goResult {
	case "int", "int64", "int32", "int16", "int8",
		"uint", "uint64", "uint32", "uint16", "uint8",
		"string", "bool", "float64", "float32",
		"OptionalInt", "OptionalInt64", "OptionalUint64",
		"OptionalString", "OptionalBool",
		"OptionalFloat64", "OptionalFloat32", "[]string":
		return true
	default:
		return false
	}
}

// noreturnResultReason is the refusal for a getter whose result type is
// Swift.Never. cmd/sdkcensus marks the prefix unreachable.
const noreturnResultReason = "noreturn result: a Never-typed getter does not return; no call plan can read a result"

// The reasons the extension arm of [Generator.propertyBindingRefusal]
// refuses with. They were one string, "the accessor mangler carries one
// module", which is a fact about a foreign or retargeted extension and is
// false of the other two: an unresolved extension has no extended type to
// name a second module with, and a local extension of a local type needs
// only the one module the accessor mangler already carries. What refuses
// that last shape is that only one getter on it has a measured lowering.
// TestExtensionPropertyRefusalNamesItsOwnBlocker holds the split.
const (
	extensionModuleUnread    = "property of an unresolved extension; the extended type's module is unread"
	extensionTwoModules      = "property of an extension; the accessor mangler carries one module"
	extensionUnmeasuredShape = "property of a local extension; only a get-only description or debugDescription String getter is measured on one"
)

func (g *Generator) propertyBinding(d *swiftinterface.Decl, kind swiftmangle.Nominal, isClass bool) (PropertyBinding, bool) {
	pb, why := g.propertyBindingRefusal(d, kind, isClass)
	return pb, why == ""
}

// propertyBindingRefusal is [Generator.propertyBinding] with the reason it
// did not bind: "" when it did. The owned-value accounting reports the
// reason, because "the getter did not bind" named nothing a reader could
// act on.
func (g *Generator) propertyBindingRefusal(d *swiftinterface.Decl, kind swiftmangle.Nominal, isClass bool) (PropertyBinding, string) {
	if !isClass {
		if p, ok := g.urlResourceNominalProperty(d); ok {
			return p, ""
		}
		if p, ok := g.urlResourceOptionalBoolProperty(d); ok {
			return p, ""
		}
	}
	if p, ok := g.urlResourceDateProperty(d); ok {
		return p, ""
	}
	if p, ok := g.queryItemsProperty(d); ok {
		return p, ""
	}
	if p, ok := g.urlResourceTagNamesProperty(d); ok {
		return p, ""
	}
	if d.Name == "" || d.IsStatic || len(d.Results) != 1 {
		return PropertyBinding{}, "not an instance property with one result"
	}
	goResult, ok := propertyGoType(d.Results[0])
	enumResult, isEnum := g.propertyEnumShape(d.Results[0])
	if isEnum {
		goResult, ok = enumResult.goType, true
	}
	if !ok || (!isEnum && !propertyGoTypeSupported(goResult)) {
		// Not a scalar, a String, or a lowered Optional. The one other
		// shape with a measured lowering is a same-module resilient
		// struct read from a value-chain receiver, which comes back
		// through the indirect-result register the way a value-chain
		// method's result does.
		return g.ownedValuePropertyBinding(d, kind, isClass)
	}
	module := g.manglingModuleOf(d)
	nominal := d.ParentType
	if d.Scope == swiftinterface.ScopeExtension {
		// A local extension uses the nominal's accessor spelling. A foreign
		// or retargeted extension still needs two mangling modules.
		module = g.extensionManglingModuleOf(d)
		switch {
		case !d.ExtensionResolved:
			return PropertyBinding{}, extensionModuleUnread
		case module != g.Module || d.ExtensionModule != module:
			return PropertyBinding{}, extensionTwoModules
		case (d.Name != "description" && d.Name != "debugDescription") || goResult != "string" ||
			len(d.Accessors) != 1 || d.Accessors[0] != "get":
			return PropertyBinding{}, extensionUnmeasuredShape
		}
		nominal = d.ExtensionNominal
	}
	if module == "" {
		return PropertyBinding{}, "no mangling module for the parent type"
	}
	for _, accessor := range d.Accessors {
		if accessor == "_read" || accessor == "_modify" || accessor == "unsafeAddress" || accessor == "unsafeMutableAddress" {
			return PropertyBinding{}, "coroutine or addressor accessor " + accessor
		}
	}
	if g.propertyBindingVisit != nil {
		g.propertyBindingVisit(d)
	}
	hasGetter := len(d.Accessors) == 0
	hasSetter := len(d.Accessors) == 0 && (!d.IsLet || g.measureStoredLetAsSettable)
	for _, accessor := range d.Accessors {
		if accessor == "get" {
			hasGetter = true
		}
		if accessor == "set" {
			hasSetter = true
		}
	}
	// This slice measures an Int64 stored let: one constructor argument and
	// one getter result. A mutable Int64 property would also need its setter
	// parameter rendered as int64; keep that distinct shape refused. A
	// Float setter is measured (TestTypeLowerProperties) and admitted, and
	// so is a Bool? setter. URL-family String and Int? setters have
	// separate ownership and two-word placement witnesses.
	measuredURLSetter := urlSetter(module, nominal, goResult) && !isClass && !isEnum
	if !settableGoType(goResult) && !measuredURLSetter && hasSetter {
		return PropertyBinding{}, "a setter on a " + goResult + " property is unmeasured"
	}
	if !hasGetter {
		return PropertyBinding{}, "no getter accessor"
	}
	kinds := g.manglingTypeKinds(module, nominal, d.Results)
	getter, err := swiftmangle.MangleAccessor(swiftmangle.Property{Module: module, Nominal: nominal, NominalKind: kind, Name: d.Name, Type: d.Results[0], TypeKinds: kinds}, swiftmangle.Get)
	if err != nil {
		return PropertyBinding{}, "getter mangler: " + err.Error()
	}
	if isClass && !d.IsFinal && !d.ParentFinal {
		getter = swiftdispatch.ThunkSymbol(getter)
	}
	if err := g.Probe(getter); err != nil && !(isClass && !d.IsFinal && !d.ParentFinal) {
		return PropertyBinding{}, "getter symbol " + getter + " did not probe: " + err.Error()
	}
	var setter string
	if hasSetter {
		setter, err = swiftmangle.MangleAccessor(swiftmangle.Property{Module: module, Nominal: nominal, NominalKind: kind, Name: d.Name, Type: d.Results[0], TypeKinds: kinds}, swiftmangle.Set)
		if err != nil {
			return PropertyBinding{}, "setter mangler: " + err.Error()
		}
		if isClass && !d.IsFinal && !d.ParentFinal {
			setter = swiftdispatch.ThunkSymbol(setter)
		}
		if err := g.Probe(setter); err != nil && !(isClass && !d.IsFinal && !d.ParentFinal) {
			return PropertyBinding{}, "setter symbol " + setter + " did not probe: " + err.Error()
		}
	}
	// A String getter answers in TWO registers: the count-and-flags word in
	// x0 and the object word in x1. A plan that declared one would read
	// x0 alone and hand the reader a nil object.
	resultSpec := swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0, Count: 1}
	if goResult == "string" || goResult == "OptionalInt" || goResult == "OptionalInt64" || goResult == "OptionalUint64" || goResult == "OptionalString" || goResult == "OptionalFloat64" {
		// An Int? getter answers in two registers as well: the payload
		// in x0 and, because an Int has no spare bits to hold it, a
		// tag in x1 that is 1 for .none. Measured on the fixture in
		// TestTypeLowerProperties, both directions. A Double? is the
		// same two integer words with the Double's bits in x0; a
		// Float? is one word and keeps Count 1.
		resultSpec.Count = 2
	} else if goResult == "float64" || goResult == "float32" {
		resultSpec.Kind = swiftcall.ResultFloat
	}
	pb := PropertyBinding{Identity: declIdentity(d), Name: d.Name, GoName: exportedName(d.Name), Getter: getter, Setter: setter, Type: goResult, SwiftType: strings.TrimSpace(d.Results[0]), HasSetter: hasSetter, IsComputed: len(d.Accessors) > 0,
		GetterPlan: swiftcall.Plan{
			Symbol: getter,
			Self:   swiftcall.SelfPointer,
			Result: resultSpec,
		},
	}
	// The Array shape travels on the binding rather than being recomputed
	// from the spelling in each emitter: the package-level Builder walk has
	// no Generator in hand, and two answers to the same question are two
	// places for them to differ. SubscriptBinding.boundsCount is the same
	// arrangement.
	if s, ok := g.propertyArrayShape(d.Results[0]); ok {
		pb.arrayShape = s
	}
	if !settableGoType(goResult) && !measuredURLSetter {
		pb.HasSetter, pb.Setter, hasSetter = false, "", false
	}

	if hasSetter {
		setterArg := swiftcall.ArgSpec{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1}
		switch goResult {
		case "string", "OptionalString", "OptionalInt":
			setterArg.Count = 2
		case "float64":
			setterArg.Kind = swiftcall.KindFloat
		case "float32":
			// A Float travels in s0, the low 32 bits of v0, as the
			// getter answers it; the setter takes the same
			// placement. Measured on the fixture in
			// TestTypeLowerProperties, both directions, against a
			// widened Double in the same register (reads 0) and an
			// Int in x0 (reads the stale s0).
			setterArg.Kind, setterArg.Width, setterArg.Align = swiftcall.KindFloat, 4, 4
		}
		pb.SetterPlan = swiftcall.Plan{
			Symbol: setter,
			Self:   swiftcall.SelfPointer,
			Args:   []swiftcall.ArgSpec{setterArg},
		}
	}
	return pb, ""
}

func (g *Generator) subscriptBinding(d *swiftinterface.Decl, kind swiftmangle.Nominal, isClass bool) (SubscriptBinding, bool) {
	if len(d.Results) != 1 || strings.TrimSpace(d.Results[0]) != "Swift.Int" || d.Scope == swiftinterface.ScopeExtension {
		return SubscriptBinding{}, false
	}
	indices := make([]string, len(d.Params))
	labels := make([]string, len(d.Params))
	for i, p := range d.Params {
		t, ok := receiverGoType(p.Type)
		if !ok || (t != "int" && t != "bool") || p.InOut {
			return SubscriptBinding{}, false
		}
		indices[i], labels[i] = t, p.Label
	}
	module := g.manglingModuleOf(d)
	if module == "" {
		return SubscriptBinding{}, false
	}
	sub := swiftmangle.Subscript{Module: module, Nominal: d.ParentType, NominalKind: kind, Indices: swiftParamTypes(d.Params), Labels: labels, Value: d.Results[0]}
	getter, err := swiftmangle.MangleSubscript(sub, swiftmangle.Get)
	if err != nil {
		return SubscriptBinding{}, false
	}
	if isClass && !d.IsFinal && !d.ParentFinal {
		getter = swiftdispatch.ThunkSymbol(getter)
	}
	if g.Probe(getter) != nil && !(isClass && !d.IsFinal && !d.ParentFinal) {
		return SubscriptBinding{}, false
	}
	setter := ""
	hasSetter := len(d.Accessors) == 0
	for _, a := range d.Accessors {
		if a == "set" {
			hasSetter = true
		}
		if a == "_read" || a == "_modify" {
			return SubscriptBinding{}, false
		}
	}
	if hasSetter {
		setter, err = swiftmangle.MangleSubscript(sub, swiftmangle.Set)
		if err != nil {
			return SubscriptBinding{}, false
		}
		if isClass && !d.IsFinal && !d.ParentFinal {
			setter = swiftdispatch.ThunkSymbol(setter)
		}
		if g.Probe(setter) != nil && !(isClass && !d.IsFinal && !d.ParentFinal) {
			return SubscriptBinding{}, false
		}
	}
	return SubscriptBinding{GoName: "At", Indices: indices, Getter: getter, Setter: setter, Type: "int", HasSetter: hasSetter,
		GetterPlan: swiftcall.Plan{Symbol: getter, Self: swiftcall.SelfPointer, Args: planPlacements(indices), Result: planResult("int")},
		SetterPlan: swiftcall.Plan{Symbol: setter, Self: swiftcall.SelfPointer, Args: append([]swiftcall.ArgSpec{{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1}}, shiftPlanPlacements(planPlacements(indices))...)}}, true
}

// swiftParamTypes is the spelling the mangler reads for each parameter: the
// interface's type with the ownership modifier put back in front of it.
//
// The modifier is trimmed from Param.Type at parse time and recorded in
// Param.Ownership, and the mangler needs it: __shared carries h and __owned
// and consuming carry n, after the parameter's own type and before the tuple
// separator, where inout carries z. borrowing carries nothing and is
// deliberately not passed on. Measured against the compiler in
// TestV1OwnershipMarkerAgainstTheCompiler.
//
// This is the difference between naming Foundation.URL's file-path
// initializer and naming nothing: the h-carrying spelling resolves in
// Foundation and the h-less one resolves to nothing.
func swiftParamTypes(params []swiftinterface.Param) []string {
	out := make([]string, len(params))
	for i, p := range params {
		out[i] = p.Type
		if p.Escaping {
			out[i] = "@escaping " + out[i]
		}
		switch p.Ownership {
		case "__shared", "__owned", "consuming":
			out[i] = p.Ownership + " " + p.Type
		}
	}
	return out
}

// goType maps a Swift type spelling to the Go type a binding uses for it.
//
// The map is short on purpose. Int and Bool are the two types that travel in a
// general-purpose register with no construction, no destruction and no witness
// table, which is the whole of what the direct path has measured.
func goType(spelling string) (string, bool) {
	switch strings.TrimSpace(spelling) {
	case "Swift.Int", "Int":
		return "int", true
	case "Swift.Bool", "Bool":
		return "bool", true
	case "Swift.Double", "Double":
		return "float64", true
	}
	return "", false
}

// receiverSelfOptionalParamType is the Go type of an initializer parameter
// carrying an Optional of the receiver's OWN type: the one nominal-typed
// parameter the receiver path admits, and a bound value handed back to a
// binding rather than a scalar.
//
// Measured with swiftc on Foundation.URL, in SIL and in assembly. The SIL:
//
//	URL.init(fileURLWithPath:relativeTo:)
//	  (@guaranteed String, @in_guaranteed Optional<URL>, @thin URL.Type) -> @out URL
//
// @in_guaranteed is ONE integer register holding the ADDRESS of a buffer the
// caller allocates, and the assembly for a Swift caller says what goes in it:
// the payload copied with URL's own initializeWithCopy, then a tag written by
// URL's own storeEnumTagSinglePayload with whichCase 0 for .some and 1 for
// .none and emptyCases 1 -- the sequence swiftruntime's NewOptionalSome and
// NewOptionalNone already perform. The caller destroys that buffer after the
// call, so the argument is +0 guaranteed. @thin URL.Type costs no register.
//
// So the argument is one integer word placed exactly as an Int is, and the Go
// type is a pointer to the generated wrapper: a nil pointer is .none.
//
// The admission is the receiver's own type and no wider. .none carries no
// value to read a payload type from, and the only payload metadata in scope is
// the receiver's own metadata plan, which exists precisely because the
// parameter's type is the type being generated. An Optional of some OTHER
// nominal has no metadata to reach here and stays refused.
//
// This initializer route admits only Optional. Plain resilient arguments on
// the function route retain shapeStruct and reject nil handles; they never
// infer optionality from the generated Go pointer spelling.
func receiverSelfOptionalParamType(module, nominal, spelling string) (string, bool) {
	if module == "" || nominal == "" {
		return "", false
	}
	base, ok := strings.CutSuffix(strings.TrimSpace(spelling), "?")
	if !ok {
		return "", false
	}
	// A foreign nominal can have the same basename and different metadata.
	if base != nominal && base != module+"."+nominal {
		return "", false
	}
	return "*" + receiverGoName(nominal), true
}
