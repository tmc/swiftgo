package swiftgen

import (
	"fmt"
	"strings"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

// bind decides whether a declaration can be called, and returns the reason it
// cannot when it cannot. Every path that is not a full understanding of the
// declaration returns a refusal: the failure this package is designed against
// is emitting a plausible call, not omitting a real one.
func (g *Generator) bind(d *swiftinterface.Decl) (Binding, string) {
	return g.bindFunction(d, nil)
}

func (g *Generator) voidAdmitted(d *swiftinterface.Decl) bool {
	for _, name := range g.VoidFuncs {
		if name == d.Name {
			return true
		}
	}
	return false
}

// bindFunction binds a top-level function, or, when static is not nil, a
// static method of the type static names: the same argument and result
// lowering, with the nominal context added to the symbol and the type's
// metadata placed in the self register.
func (g *Generator) bindFunction(d *swiftinterface.Decl, static *staticContext) (Binding, string) {
	if d.Verdict == "" {
		return Binding{}, "declaration has no classification"
	}
	if d.Kind != swiftinterface.KindFunc {
		if nominalKind(d.Kind) {
			return Binding{}, "not a function; only functions are bound"
		}
		if blockingVerdict(d.Verdict) {
			return Binding{}, verdictReason(d)
		}
		switch d.Kind {
		case swiftinterface.KindInit:
			return Binding{}, "initializer is ambiguous or unsupported"
		case swiftinterface.KindVar:
			return Binding{}, "property is not callable as a top-level function"
		case swiftinterface.KindSubscript:
			return Binding{}, "subscript is unsupported"
		case swiftinterface.KindDeinit:
			return Binding{}, "deinitializer is not callable from Go"
		default:
			return Binding{}, "not a function; only functions are bound"
		}
	}
	// An async declaration reaches a binding only by being named in
	// AsyncFuncs, and even then only if its shape is one A1 measured.
	// Every other async declaration keeps the classifier's refusal.
	if d.IsAsync {
		if !g.asyncAdmitted(d) {
			return Binding{}, verdictReason(d)
		}
		return g.bindAsync(d)
	}
	if static == nil && d.Verdict != swiftinterface.VerdictDirect && !objcBlockOwned(d) {
		return Binding{}, verdictReason(d)
	}
	// A verdict of direct is about the declaration's shape, not about where
	// it lives. A method still needs its receiver in x20, and nothing here
	// obtains one, so anything with an enclosing type is refused whatever
	// its verdict says. A static method is the exception, and only when
	// bindStaticMethod has read its type: it has no receiver value, and
	// the word its self register carries is the metadata static holds.
	if static == nil && (d.ParentType != "" || d.ScopeName != "") {
		return Binding{}, "not a top-level function; self is unmeasured"
	}
	equality := g.equalityReceiver(d, static)
	if !goIdentifier(d.Name) && equality == nil {
		return Binding{}, "name is not spellable as a Go identifier"
	}

	labels := make([]string, len(d.Params))
	params := make([]string, len(d.Params))
	goParams := make([]string, len(d.Params))
	paramShapes := make([]shape, len(d.Params))
	inOut := make([]bool, len(d.Params))
	anyInOut := false
	for i, p := range d.Params {
		labels[i] = p.Label
		params[i] = p.Type
		if p.InOut {
			// The modifier is a parameter convention and belongs on
			// the spelling the mangler reads, the way @escaping
			// does: the symbol carries z after the parameter's own
			// type, and a symbol assembled without it names a
			// declaration that does not exist.
			inOut[i], anyInOut = true, true
			params[i] = "inout " + p.Type
		}
		if p.Escaping {
			// The escape kind is part of the mangled type: swiftc
			// writes an escaping thick function c and a nonescaping
			// one XE, so a symbol assembled without it names a
			// declaration that does not exist. The spelling carries
			// it to the mangler; the shape and the identity keep the
			// interface's own spelling.
			params[i] = "@escaping " + p.Type
		}
		if why := paramOwnershipReason(i, p); why != "" {
			return Binding{}, why
		}
		if p.Ownership == "__shared" {
			// __shared carries h after the parameter's own type,
			// where inout carries z. Measured against the compiler:
			// ownShared(_ v: __shared OwnRes) is
			// $s5v1own9ownSharedySiAA6OwnResVhF and the h-less
			// spelling is exported by nothing. borrowing is the same
			// CONVENTION and carries NO marker, so it is deliberately
			// not passed on here: emitting h for it would name
			// nothing.
			params[i] = "__shared " + p.Type
		}
		s, reason := g.paramShapeOf(p)
		if reason != "" {
			return Binding{}, fmt.Sprintf("parameter %d has type %q: %s", i, p.Type, reason)
		}
		if s.kind == shapeStruct && !s.frozen {
			// A resilient struct value exists only as storage Swift
			// initialized. The differential constructs it through the
			// receiver's bound initializer and observes an inout through
			// matching accessors; its stored fields are private layout and
			// are not an input to either operation.
			profile, reason := s, ""
			if equality == nil && s.ownedEnum == "" {
				profile, reason = g.resilientParamShape(s)
			}
			if reason != "" {
				if reason == unboundInitializerReason {
					return Binding{}, fmt.Sprintf("parameter %d type %s %s", i, s.structName, reason)
				}
				return Binding{}, fmt.Sprintf("parameter %d type %s: %s", i, s.structName, reason)
			}
			s = profile
		}
		paramShapes[i] = s
		goParams[i] = s.goType
		if p.InOut {
			if s.goType == "bool" && (static != nil || d.Scope != swiftinterface.ScopeTopLevel || len(d.Results) != 0) {
				return Binding{}, "Bool inout requires a synchronous top-level Void function"
			}
			// swiftinterface admits a whole-word integer pointee and
			// any nominal type of this module, so this is the second
			// guard rather than the first; it stands because the two
			// packages answer separately and a shape that reached
			// here unadmitted would be bound as a pointer to the
			// wrong thing.
			//
			// Two pointees are lowered, differently, because they are
			// owned differently.
			switch {
			case s.kind == shapeScalar && s.words == 1 && s.file == swiftcall.KindInt && s.width == 8:
				// A scalar this frame copies in and back out. Bool
				// uses one byte of pointee storage; an integer uses a word. The
				// value owns nothing, so duplicating its bits
				// owes no destroy.
				goParams[i] = "*" + s.goType
			case s.kind == shapeStruct && !s.frozen:
				// A resilient struct is handed over IN PLACE, and
				// its Go type is already the handle, so goParams
				// stands as the shape left it. The handle owns
				// storage Swift initialized; there is no copy in
				// and no writeback. Copying in would duplicate a
				// value that owns a reference -- two owners, one
				// destroy -- and copying out would overwrite the
				// old value without destroying it, a dropped
				// destroy that is invisible for a word. The callee
				// destroys the old value and leaves a new
				// initialized one at the same address, which the
				// handle's Close destroys exactly once.
			default:
				return Binding{}, fmt.Sprintf("parameter %d is inout of %s, whose storage is neither one whole integer word nor a resilient struct this handle owns", i, p.Type)
			}
		}
	}
	if equality != nil {
		// Resilient nested operands use the receiver wrapper's flattened Go
		// name. The general shape classifier keeps the leaf Swift spelling
		// for ordinary refused rows; equality is the measured route that
		// passes those operands as managed receiver pointers.
		for i := range goParams {
			goParams[i] = "*" + equality.GoName
			paramShapes[i].goType = goParams[i]
			paramShapes[i].structName = equality.GoName
		}
	}
	// A value of protocol type has to come from somewhere. The container
	// carries the payload's metadata and its witness table, and nothing on
	// the Go side has a payload to put in one, so the argument is obtained
	// by calling something in this module that returns one.
	var producers [][]ExistentialProducer
	for i, s := range paramShapes {
		if s.kind != shapeExistential {
			continue
		}
		made := g.existentialProducers(s.protoName)
		if len(made) == 0 {
			return Binding{}, fmt.Sprintf("parameter %d has type %q and this module declares nothing that returns one; a container is a value only Swift can build",
				i, d.Params[i].Type)
		}
		if producers == nil {
			producers = make([][]ExistentialProducer, len(paramShapes))
		}
		producers[i] = made
	}

	var result, goResult string
	var resultShape shape
	var ownedResult OwnedValue
	switch len(d.Results) {
	case 0:
		// A function returning Void has no value to compare against
		// Swift, and this package binds nothing it cannot verify: an
		// emitted call whose only evidence is that it did not crash is
		// the specification's section 3.2 hazard with extra steps.
		//
		// Two Void shapes do have something to compare. A throwing call
		// answers threw or did not throw, and that answer lives in x21
		// and nowhere else — measured, the success path of a
		// Void-returning throwing function never writes x0 at all, so
		// x0 is the incoming argument and reading it would look right
		// by accident. An inout call answers with what the callee wrote
		// through the address. Either one is a value Swift can be asked
		// for and Go can be checked against; neither is "it did not
		// crash".
		if !d.IsThrows && !anyInOut && !g.voidAdmitted(d) {
			return Binding{}, "returns Void; there is no result to compare against Swift"
		}
	case 1:
		result = d.Results[0]
		shapeFn := g.shapeOf
		if swiftmangle.OpaqueResult(result) {
			// An opaque result is classified on its own path. It is
			// not a type reference, so shapeOf has nothing to look
			// up, and the same spelling in argument position is a
			// generic parameter rather than this.
			shapeFn = g.opaqueResultShape
		}
		optionalOwned := g.optionalOwnedFunctionResult(d)
		shapeResult := result
		if optionalOwned {
			shapeResult, _ = optionalPayload(result)
		}
		s, reason := shapeFn(shapeResult)
		if reason != "" {
			return Binding{}, fmt.Sprintf("result type %q: %s", result, reason)
		}
		if s.kind == shapeDictionary || s.kind == shapeSet {
			// The word itself is the same one word a parameter is, but a
			// result has to be read, and reading a hashed collection means
			// decoding Swift's native storage: a bitmap of occupied buckets
			// and the keys laid out in bucket order. Which bucket a key
			// lands in comes from the per-process hash seed, so a reader
			// built against one run's layout is not built against the next
			// one's. Refused rather than guessed at.
			return Binding{}, fmt.Sprintf("result type %s is a hashed collection; reading one back means decoding native storage whose bucket order comes from the per-process hash seed", result)
		}
		if s.kind == shapeStruct && !s.frozen {
			var ok bool
			ownedResult, ok = g.ownedValueFor(shapeResult)
			if !ok {
				return Binding{}, fmt.Sprintf("result type %s is resilient but its metadata accessor is unavailable", s.structName)
			}
			goResult = "*" + ownedResult.GoName
		}
		resultShape = s
		if goResult == "" {
			goResult = s.goType
		}
	default:
		// A tuple result arrives from the parser as its elements. The
		// mangler needs the tuple spelling back, and the shape is derived
		// from the same elements.
		result = "(" + strings.Join(d.Results, ", ") + ")"
		for i, r := range d.Results {
			if swiftmangle.OpaqueResult(r) {
				// One descriptor describes both results, at
				// index 0 and index 1, and the tuple's own
				// lowering — where each opaque element sits in
				// the buffer the indirect result addresses — is
				// a separate measurement.
				return Binding{}, fmt.Sprintf("result element %d is the opaque type %q; a tuple of opaque results shares one descriptor and its element placement is unmeasured", i, r)
			}
		}
		s, reason := g.shapeOf(result)
		if reason != "" {
			return Binding{}, fmt.Sprintf("result type %q: %s", result, reason)
		}
		resultShape = s
		goResult = s.goType
	}

	// The module the symbol names, which is not the module of the file this
	// declaration was parsed from whenever @_originallyDefinedIn moved it.
	// The attribute sits on a top-level function as readily as on an
	// extension block — of the 2,160 blocks carrying it in MacOSX27.0.sdk
	// only 1,216 are extensions — so it is honored here, on the path every
	// top-level function takes, and not inside an extension-member special
	// case that would leave the other 944 emitting a symbol resolving to
	// nothing.
	module := g.manglingModuleOf(d)
	if module == "" {
		return Binding{}, "@_originallyDefinedIn names more than one module; which one the symbol uses was not read"
	}
	fn := swiftmangle.Func{
		Module: module,
		Name:   d.Name,
		Params: params,
		Labels: labels,
		Result: result,
		// K closes the function signature. Measured on the fixture:
		// swifterrorxVoid(_ code: Int) throws is
		// $s12swiftfixture15swifterrorxVoidyySiKF, and the same symbol
		// without the K resolves to nothing.
		Throws:    d.IsThrows,
		TypeKinds: g.typeKinds(append(append([]string{}, params...), d.Results...)),
	}
	if static != nil {
		// The symbol of a static method carries its type and ends in
		// Z after the F; see [swiftmangle.Func.Static]. The module is
		// the one the extension block or the type's body mangles in.
		fn.Module = static.module
		fn.Nominal = static.nominal
		fn.NominalKind = static.kind
		fn.NominalModule = static.nominalModule
		fn.Static = true
		// A nested static nominal writes every enclosing declaration in its
		// context. The first qualified route is deliberately opt-in: a
		// mangling fix must not admit the other census rows before they have
		// their own symbol and semantic controls.
		if static.module == "Foundation" && ((static.nominal == "URL.FormatStyle.HostDisplayOption" && d.Name == "omitSpecificSubdomains" && len(d.Params) == 2) || g.componentDisplayCondition(static.nominal, d) || (static.nominal == "URL.Template.VariableName" && d.Name == "==" && len(d.Params) == 2) || (static.nominal == "URL.Template.Value" && d.Name == "text" && len(d.Params) == 1)) {
			fn.TypeKinds = g.manglingTypeKinds(static.nominalModule, static.nominal, append(append([]string{}, params...), d.Results...))
		}
	}
	sym, err := swiftmangle.MangleFunc(fn)
	if err != nil {
		return Binding{}, "cannot be mangled: " + err.Error()
	}
	// Availability is checked last of the source facts, so a declaration
	// refused here is one that is otherwise bindable and is out of reach
	// only because of the target. A shape swiftgo cannot call keeps the
	// reason that says so.
	if ok, why := d.MacOSAvailability(g.MinimumMacOS); !ok {
		return Binding{}, "unavailable: " + why
	}
	// The gate of record.
	if err := g.Probe(sym); err != nil {
		return Binding{}, "symbol " + sym + " does not resolve: " + err.Error()
	}

	plan := swiftcall.Plan{Symbol: sym}
	if static != nil && equality == nil {
		plan.Self = swiftcall.SelfMetatype
	}
	alloc := &alloc{}
	plan.Args = make([]swiftcall.ArgSpec, len(paramShapes))
	for i, s := range paramShapes {
		if inOut[i] {
			// Measured under controlled variation: an inout
			// parameter occupies one integer register whatever the
			// pointee's own lowering would be, in the slot an
			// ordinary word-sized scalar would take. mixed(Int,
			// inout S2, Int, inout Int) is x0=a, x1=&b, x2=c,
			// x3=&d, where S2 by value would have taken two.
			plan.Args[i] = alloc.placeInOut()
			continue
		}
		plan.Args[i] = alloc.place(s)
	}
	// x21 is read only where the callee's convention puts an error there.
	plan.Throws = d.IsThrows
	plan.Result = planResultShape(resultShape)
	if len(d.Results) == 0 {
		// Void. The shape of a declaration with no result is the zero
		// shape, which planResultShape reads as one integer register,
		// and a plan that named x0 as a result would say the callee
		// returns something. Measured, the success path of a
		// Void-returning throwing function never writes x0 at all: what
		// is in it is the incoming argument.
		plan.Result = swiftcall.ResultSpec{Kind: swiftcall.ResultNone}
	}
	if plan.Result.Kind == swiftcall.ResultNone &&
		(resultShape.kind == shapeStruct || resultShape.kind == shapeExistential ||
			resultShape.kind == shapeOpaque) {
		// A struct value wider than four words, an existential
		// container of any protocol, and an opaque result of any
		// underlying size: written through x8.
		plan.IndirectResult = true
	}
	// Where each value travels is decided here rather than by an argument
	// count, so a declaration whose values do not fit the register files
	// and the packed stack area is refused by the plan that could not be
	// built.
	if err := plan.Validate(); err != nil {
		return Binding{}, "no executable call plan: " + err.Error()
	}

	binding := Binding{
		GoName:      exportedName(d.Name),
		SwiftName:   d.Name,
		Symbol:      sym,
		Params:      goParams,
		Labels:      labels,
		InOut:       inOut,
		Throws:      d.IsThrows,
		Result:      goResult,
		ParamShapes: paramShapes,
		ResultShape: resultShape,
		Plan:        plan,
		Producers:   producers,
		OwnedValue:  ownedResult,
	}
	if resultShape.kind == shapeStruct && !resultShape.frozen {
		binding.ValueResult = binding.OwnedValue.TypeName
		binding.ValueResultGo = binding.OwnedValue.GoName
		binding.OptionalValue = g.optionalOwnedFunctionResult(d)
	}
	if static != nil {
		binding.GoName = receiverGoName(static.nominal) + exportedName(d.Name)
		if binding.OptionalValue {
			binding.GoName += overloadSuffix(d.Params)
		}
		binding.SwiftReceiver = static.nominalModule + "." + static.nominal
		binding.SelfMetatype = true
		binding.StaticMethod = true
		binding.Metadata = []MetadataBinding{static.metadata}
	}
	if equality != nil {
		binding.GoName = equality.GoName + "Equals"
		binding.SelfMetatype = false
		binding.Metadata = nil
		binding.equalityReceiver = equality
	}
	return binding, ""
}

const unboundInitializerReason = "cannot be constructed; its initializer is not bound"

// resilientParamShape derives the values a differential may name for a
// resilient struct parameter. Every initializer argument must have a readable
// integer property of the same name and type. That conjunction gives both
// sides an independent construction and observation path without treating a
// stored-property list as public layout.
func (g *Generator) resilientParamShape(s shape) (shape, string) {
	receivers, _ := g.receiverBindings()
	var receiver *ReceiverBinding
	for i := range receivers {
		if receivers[i].TypeName == s.structName && !receivers[i].IsClass {
			receiver = &receivers[i]
			break
		}
	}
	if receiver == nil {
		return shape{}, unboundInitializerReason
	}
	properties := make(map[string]PropertyBinding, len(receiver.Properties))
	for _, property := range receiver.Properties {
		properties[property.Name] = property
	}
	fields := make([]structField, len(receiver.InitParams))
	for i, goType := range receiver.InitParams {
		label := receiver.InitLabels[i]
		property, ok := properties[label]
		if label == "" || !ok || property.Type != goType || goType != "int" {
			return shape{}, fmt.Sprintf("initializer parameter %q has no matching readable integer property", label)
		}
		fields[i] = structField{name: label, width: 8, offset: 8 * i, goType: goType}
	}
	if len(fields) == 0 {
		return shape{}, "bound initializer has no values for a differential"
	}
	s.fields = fields
	return s, ""
}

// existentialProducers lists the declarations of this module that return a
// container of the named protocol, in the order the interface prints them.
//
// The predicate is the one bind applies to the producer itself: a top-level
// function, direct, spellable, available at the target, taking one Swift.Int
// and returning that protocol's existential, whose symbol resolves. So a
// producer named here is a producer this generator binds, and the generated
// differential can call it by name. TestT2aProducersAreBound holds the two
// halves together.
func (g *Generator) existentialProducers(proto string) []ExistentialProducer {
	var out []ExistentialProducer
	for i := range g.Decls {
		d := &g.Decls[i]
		if d.Kind != swiftinterface.KindFunc || d.Scope != swiftinterface.ScopeTopLevel ||
			d.Verdict != swiftinterface.VerdictDirect || !goIdentifier(d.Name) {
			continue
		}
		if len(d.Params) != 1 || d.Params[0].Type != "Swift.Int" || d.Params[0].InOut {
			continue
		}
		if len(d.Results) != 1 || strings.TrimSpace(d.Results[0]) != "any "+proto {
			continue
		}
		if ok, _ := d.MacOSAvailability(g.MinimumMacOS); !ok {
			continue
		}
		module := g.manglingModuleOf(d)
		if module == "" {
			continue
		}
		sym, err := swiftmangle.MangleFunc(swiftmangle.Func{
			Module: module, Name: d.Name,
			Params: []string{d.Params[0].Type}, Labels: []string{d.Params[0].Label},
			Result: d.Results[0],
		})
		if err != nil || g.Probe(sym) != nil {
			continue
		}
		out = append(out, ExistentialProducer{Protocol: proto, SwiftName: d.Name, GoName: exportedName(d.Name)})
	}
	return out
}

// typeKinds is the nominal kind of every type of this module named in the
// given spellings. The mangler needs a kind to encode a module type, and a
// spelling does not carry one; a type the module does not declare is left out
// so that the mangler refuses it.
func (g *Generator) typeKinds(spellings []string) map[string]swiftmangle.Nominal {
	var kinds map[string]swiftmangle.Nominal
	for _, spelling := range spellings {
		for _, typ := range typeNames(spelling) {
			if !strings.HasPrefix(typ, g.Module+".") {
				continue
			}
			kind, ok := g.nominalKind(strings.TrimPrefix(typ, g.Module+"."))
			if !ok {
				continue
			}
			if kinds == nil {
				kinds = make(map[string]swiftmangle.Nominal)
			}
			kinds[typ] = kind
		}
	}
	return kinds
}

// manglingTypeKinds adds the kinds of nominal and each of its enclosing
// types to the kinds named by spellings. The mangler keys both tables by the
// fully-qualified Swift name.
func (g *Generator) manglingTypeKinds(module, nominal string, spellings []string) map[string]swiftmangle.Nominal {
	kinds := g.typeKinds(spellings)
	parts := strings.Split(nominal, ".")
	for i := 1; i <= len(parts); i++ {
		name := strings.Join(parts[:i], ".")
		kind, ok := g.nominalKind(name)
		if !ok {
			continue
		}
		if kinds == nil {
			kinds = make(map[string]swiftmangle.Nominal)
		}
		kinds[module+"."+name] = kind
	}
	return kinds
}

// typeNames splits a type spelling into the types it names: a tuple names its
// elements, an optional names its payload, anything else names itself.
//
// The optional case is not cosmetic. The mangler asks for the nominal kind of
// every module type a symbol mentions, and it reaches the payload of an
// optional; without unwrapping here, "swiftfixture.SimpleEnum?" named no type
// the map held and the whole declaration was refused as unmangleable.
func typeNames(spelling string) []string {
	s := strings.TrimSpace(spelling)
	// An inout parameter's spelling carries the modifier, and the kind
	// belongs to the pointee. The mangler strips it on its side and asks
	// for the bare type's kind, so a spelling left unstripped here builds
	// a map the mangler cannot find its type in, and the declaration is
	// refused for needing a kind the module does declare. Unreachable
	// until B4, because no inout of a module type was admitted before it.
	if rest, ok := strings.CutPrefix(s, "inout "); ok {
		return typeNames(rest)
	}
	if inner, ok := optionalPayload(s); ok {
		return append(typeNames(inner), s)
	}
	if isTupleType(s) {
		var out []string
		for _, e := range splitTuple(s) {
			out = append(out, typeNames(e)...)
		}
		return out
	}
	if elem, ok := arrayElement(s); ok {
		// The Array itself is a standard library type the mangler
		// knows; what it needs a kind for is the element.
		return append(typeNames(elem), s)
	}
	return []string{s}
}

// nominalKind reports the kind of a type this module declares.
// A generic type is printed with its parameter list, "T1cxBox<T>", and is named
// by the part before it: the kind belongs to the nominal, not to a binding of
// it, and it is the unbound nominal whose metadata accessor is mangled.
func (g *Generator) nominalKind(name string) (swiftmangle.Nominal, bool) {
	for i := range g.Decls {
		d := &g.Decls[i]
		declName := nominalBaseName(d.Name)
		if d.Scope == swiftinterface.ScopeType && d.ParentType != "" {
			declName = d.ParentType + "." + declName
		}
		if declName != name {
			continue
		}
		switch d.Kind {
		case swiftinterface.KindStruct:
			return swiftmangle.Struct, true
		case swiftinterface.KindClass:
			return swiftmangle.Class, true
		case swiftinterface.KindEnum:
			return swiftmangle.Enum, true
		}
	}
	return "", false
}

func (g *Generator) isClassNominal(name string) bool {
	kind, ok := g.nominalKind(name)
	return ok && kind == swiftmangle.Class
}

// receiverBound reports whether the generator emits a receiver wrapper for
// the named type. A resilient struct value can only be passed by pointer to
// storage Swift initialized, so a caller can produce one only when the type's
// initializer is bound.
func (g *Generator) receiverBound(name string) bool {
	receivers, _ := g.receiverBindings()
	for _, r := range receivers {
		if r.TypeName == name && !r.IsClass {
			return true
		}
	}
	return false
}

// optionalOwnedFunctionResult admits the static URL lookup whose optional
// indirect result has a native some/none ownership witness. Other methods,
// free functions and throwing results retain their existing refusals.
func (g *Generator) optionalOwnedFunctionResult(d *swiftinterface.Decl) bool {
	return g.Module == "Foundation" && g.manglingModuleOf(d) == "Foundation" &&
		d.Kind == swiftinterface.KindFunc &&
		d.IsStatic && !d.IsThrows && !d.IsAsync &&
		strings.TrimPrefix(d.ParentType, "Foundation.") == "URL" &&
		d.Name == "homeDirectory" && len(d.Params) == 1 &&
		d.Params[0].Label == "forUser" && d.Params[0].Type == "Swift.String" &&
		!d.Params[0].InOut && paramOwnershipReason(0, d.Params[0]) == "" &&
		len(d.Results) == 1 && d.Results[0] == "Foundation.URL?"
}
