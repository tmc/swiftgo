package swiftgen

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

// This file binds a generic function at an explicit substitution.
//
// A .swiftinterface has no call site, so nothing in it says which types a
// generic declaration should be instantiated at. The substitution is therefore
// an input rather than something derived: [Generator.Substitutions] is empty by
// default, an empty one admits no generic declaration at all, and each entry
// becomes one Go method whose name spells the types it was bound at. The
// admitted set is then auditable from the generated package and the ledger
// instead of from the generator's code.
//
// What a generic call adds over an ordinary one is the trailing words. A
// generic function takes one type-metadata pointer per type parameter and then
// one witness table per conformance requirement, after every explicit
// argument, continuing the same integer-register counter: measured on this
// host, twoParams<A, B> is x0 = &a, x1 = &b, x2 = metadata(A), x3 =
// metadata(B), and t1cxHeldUnit<H> is x0 = the metatype, x1 = metadata(H), x2 =
// the witness for H : T1cxHolder, x3 = the witness for H.Element : T1cxUnit.
// All metadata comes before any witness table, the witnesses follow the
// canonical requirement order the interface prints, and an unspecialized
// generic parameter is passed indirectly whatever its size, Int included. See
// docs/specs/t1b-generic-execution-2026-08-16.md and
// docs/specs/t1c-generic-metadata-2026-08-16.md.
//
// Getting that order wrong does not fault. It returns the other substitution's
// plausible integer, which is the specification's section 3.2 and the reason
// the order swap is this family's gate of record.

// A Substitution binds one generic declaration's type parameters to concrete
// types. It is one Go method: a declaration listed twice is bound twice, and is
// still one accepted declaration.
type Substitution struct {
	// Name is the declaration's base name, as the interface spells it.
	Name string `json:"name"`
	// Types are the concrete type spellings, module-qualified, one per type
	// parameter in declaration order.
	Types []string `json:"types"`
	// Members binds a dependent member of one of those type parameters to a
	// concrete type, keyed by the path as the interface spells it:
	// "H.Element". A requirement written on a dependent member needs a
	// witness table for the member's own conformance, and the only place
	// the interface says which type H.Element is, is the typealias inside
	// the conformance that declares it, which this parser does not read.
	//
	// So the caller names it and Swift checks the answer. The differential
	// compares against a Swift call that resolves H.Element itself, so an
	// entry naming the wrong type is a witness table for the wrong type and
	// a wrong integer, not a silently accepted claim.
	Members map[string]string `json:"members,omitempty"`
	// Values asks for the managed-value form of this substitution. It is
	// required when a generic result is returned, because its storage is sized
	// by the substituted type's value witness table and remains owned by Go.
	// A neighboring generic declaration can set it too to accept that managed
	// value as an argument.
	Values bool `json:"values,omitempty"`
}

// substitutionsFor returns the substitutions requested for d, in the order they
// were given. Only a top-level function can have one: a member's signature
// carries its enclosing type's parameters as well, which is not encodable.
func (g *Generator) substitutionsFor(d *swiftinterface.Decl) []Substitution {
	if d.Kind != swiftinterface.KindFunc || d.ParentType != "" || d.ScopeName != "" {
		return nil
	}
	var out []Substitution
	for _, s := range g.Substitutions {
		if s.Name == d.Name {
			out = append(out, s)
		}
	}
	return out
}

// bindSubstitutions binds d once per substitution. The whole declaration is
// refused or none of it is: a half-bindable list would admit the declaration
// under a name saying which types it took, while a sibling name saying the
// same thing did not exist.
func (g *Generator) bindSubstitutions(d *swiftinterface.Decl, subs []Substitution) ([]Binding, string) {
	sig, why := g.genericSignature(d)
	if why != "" {
		return nil, why
	}
	var out []Binding
	names := make(map[string]bool, len(subs))
	for _, sub := range subs {
		bind, why := g.bindSubstitution(d, sig, sub)
		if why != "" {
			return nil, why
		}
		if names[bind.GoName] {
			return nil, fmt.Sprintf("two substitutions of %s are both named %s; the substituted types must be distinguishable in the method name",
				d.Name, bind.GoName)
		}
		names[bind.GoName] = true
		out = append(out, bind)
	}
	return out, ""
}

// A genericShape is the part of a generic declaration's signature that does not
// depend on the substitution.
type genericShape struct {
	// paramIndex gives, for each formal parameter, the index of the type
	// parameter it is spelled with.
	paramIndex []int
	// metatypes records that every formal parameter is spelled P.Type
	// rather than P. The two forms are not mixed: a declaration taking one
	// of each is refused, because nothing here has measured a call that
	// carries both a value and a metatype.
	metatypes bool
	// result is the shape of the concrete result.
	result shape
	// resultIndex is the type parameter returned directly by the declaration,
	// or -1 for an ordinary concrete result.
	resultIndex int
	// reqs are the conformance requirements, in the order the interface
	// prints them, which is the order their witness tables travel in.
	reqs []conformanceRequirement
}

// A conformanceRequirement is one requirement a substitution must satisfy and
// one witness table the call carries.
type conformanceRequirement struct {
	// subject is the constrained type as the interface spells it: a type
	// parameter of the declaration.
	subject string
	// index is that type parameter's index.
	index int
	// proto is the protocol, module-qualified.
	proto string
	// member records that subject is a dependent member of the type
	// parameter at index rather than the parameter itself, so the
	// conforming type comes from the substitution's Members rather than
	// from its Types.
	member bool
}

// dependentMemberInSignature reports whether m is written in a parameter's type
// or in the result, as opposed to appearing only in a requirement.
func dependentMemberInSignature(d *swiftinterface.Decl, m swiftinterface.DependentMember) bool {
	text := m.String()
	for _, p := range d.Params {
		if strings.Contains(p.Type, text) {
			return true
		}
	}
	for _, r := range d.Results {
		if strings.Contains(r, text) {
			return true
		}
	}
	return false
}

// genericSignature checks that d has the one generic shape this admits.
//
// The shape is narrow on purpose, and every widening needs its own
// measurement. Each is refused by name so a caller learns which limit it hit
// rather than being told the declaration is generic.
func (g *Generator) genericSignature(d *swiftinterface.Decl) (genericShape, string) {
	switch d.Verdict {
	case swiftinterface.VerdictGeneric:
	case swiftinterface.VerdictGenericRuntime:
		// T1c acquires a witness table for a conformance requirement.
		// Every other requirement kind keeps the answer T1a gave it: a
		// substitution says nothing about a same-type, layout or
		// superclass requirement, so naming one here widens nothing.
		for _, r := range d.GenericRequirements {
			if r.Kind != swiftinterface.RequirementConformance {
				return genericShape{}, verdictReason(d)
			}
		}
	default:
		return genericShape{}, verdictReason(d)
	}
	if !goIdentifier(d.Name) {
		return genericShape{}, "name is not spellable as a Go identifier"
	}
	if d.GenericParamsUnread {
		return genericShape{}, "generic parameter list was not read; a substitution cannot be matched to parameters that were not enumerated"
	}
	// A dependent member in a parameter or the result is unresolvable: the
	// call would have to produce or receive a value whose type nothing
	// names. One in a requirement is a different thing — it names a witness
	// table, and the substitution can bind it — so it falls through to the
	// requirement loop below.
	for _, m := range d.DependentMembers {
		if !dependentMemberInSignature(d, m) {
			continue
		}
		return genericShape{}, "dependent member " + m.String() +
			"; no associated type is resolved, so no metadata for it can be passed"
	}
	declared := make(map[string]int, len(d.GenericParams))
	for _, p := range d.GenericParams {
		declared[p.Name] = p.Index
	}
	used := make([]bool, len(d.GenericParams))
	sig := genericShape{paramIndex: make([]int, len(d.Params)), resultIndex: -1}
	values, metatypes := 0, 0
	for i, p := range d.Params {
		spelling := strings.TrimSpace(p.Type)
		instance, isMetatype := strings.CutSuffix(spelling, ".Type")
		index, ok := declared[strings.TrimSpace(instance)]
		if !ok {
			return genericShape{}, fmt.Sprintf("parameter %d has type %q, which is not one of the declaration's type parameters; a call mixing concrete and substituted parameters is unmeasured", i, p.Type)
		}
		if isMetatype {
			metatypes++
		} else {
			values++
		}
		used[index] = true
		sig.paramIndex[i] = index
	}
	if values > 0 && metatypes > 0 {
		return genericShape{}, "some parameters carry a value and some carry a metatype; a call carrying both is unmeasured"
	}
	sig.metatypes = metatypes > 0
	for i, u := range used {
		if !u {
			return genericShape{}, "type parameter " + d.GenericParams[i].Name +
				" is no parameter's type; its metadata would describe a value the call never receives"
		}
	}
	if len(d.Results) != 1 {
		return genericShape{}, "returns Void or a tuple; a substituted call is compared against Swift by its single result"
	}
	for _, p := range d.GenericParams {
		if strings.TrimSpace(d.Results[0]) == p.Name {
			if len(d.GenericParams) != 1 || metatypes > 0 {
				return genericShape{}, "generic result has more than one type parameter or a metatype argument; only one value type parameter is measured"
			}
			sig.resultIndex = p.Index
			break
		}
		if strings.Contains(d.Results[0], p.Name) {
			return genericShape{}, "result type " + d.Results[0] +
				" embeds a type parameter; only a direct type-parameter result is measured"
		}
	}
	if sig.resultIndex < 0 {
		s, reason := g.shapeOf(d.Results[0])
		if reason != "" {
			return genericShape{}, fmt.Sprintf("result type %q: %s", d.Results[0], reason)
		}
		if planResultShape(s).Kind == swiftcall.ResultNone {
			return genericShape{}, "result type " + d.Results[0] +
				" is returned indirectly; an indirect result beside hidden arguments is unmeasured"
		}
		sig.result = s
	}
	for _, r := range d.GenericRequirements {
		subject := strings.TrimSpace(r.Subject)
		base, member, isMember := strings.Cut(subject, ".")
		index, ok := declared[base]
		if !ok {
			return genericShape{}, "requirement " + r.Subject + " : " + r.Object +
				" constrains a type that is not one of the declaration's type parameters; only a requirement on a type parameter, or on one associated type of one, is honoured here"
		}
		if isMember && strings.Contains(member, ".") {
			return genericShape{}, "requirement " + r.Subject + " : " + r.Object +
				" constrains a member of a member; a path of more than one component is unmeasured"
		}
		sig.reqs = append(sig.reqs, conformanceRequirement{subject: subject, index: index, proto: r.Object, member: isMember})
	}
	if ok, whyNot := d.MacOSAvailability(g.MinimumMacOS); !ok {
		return genericShape{}, "unavailable: " + whyNot
	}
	return sig, ""
}

// verdictReason is the answer a declaration already had, which every shape this
// file does not widen keeps.
//
// The verdict is not prepended twice. Some reasons are written with the verdict
// already spelled at their front -- "unmeasured: property; no accessor symbol
// is mangled or called" -- and joining them produced "unmeasured: unmeasured:
// property; ...", which is what the shipped ledger and several checked-in
// expectations recorded. The duplicate is stripped here rather than at the six
// sites that write the prefix, because a reason is also read on its own, where
// the prefix is the only thing naming the verdict.
func verdictReason(d *swiftinterface.Decl) string {
	verdict := string(d.Verdict)
	if d.Reason == "" {
		return verdict
	}
	if strings.HasPrefix(d.Reason, verdict+": ") {
		return d.Reason
	}
	return verdict + ": " + d.Reason
}

// A HiddenKind says what one trailing word of a substituted call carries.
type HiddenKind int

const (
	// HiddenMetatype is a formal parameter spelled P.Type. Its runtime
	// value is the type's metadata pointer, so it is acquired with the
	// metadata even though it is an argument and not a hidden word.
	HiddenMetatype HiddenKind = iota
	// HiddenMetadata is one type parameter's metadata.
	HiddenMetadata
	// HiddenWitness is one conformance requirement's witness table.
	HiddenWitness
)

// A HiddenWord is one word of [swiftcall.Plan.Hidden] and where its value comes
// from: an index into [Binding.Metadata] for a metatype or a metadata word, and
// into [Binding.Witnesses] for a witness word.
type HiddenWord struct {
	Kind  HiddenKind
	Index int
}

// bindSubstitution binds one substitution of d.
func (g *Generator) bindSubstitution(d *swiftinterface.Decl, sig genericShape, sub Substitution) (Binding, string) {
	if len(sub.Types) != len(d.GenericParams) {
		return Binding{}, fmt.Sprintf("substitution names %d types for %d type parameters",
			len(sub.Types), len(d.GenericParams))
	}
	if sig.resultIndex >= 0 && !sub.Values {
		return Binding{}, "generic result requires a managed-value substitution"
	}
	if sub.Values && sig.metatypes {
		return Binding{}, "managed generic values cannot supply a metatype parameter"
	}
	// Every value travels in an integer register: the formal arguments as
	// addresses or metatypes, the metadata as words and each witness table
	// as a word. A hidden word that spilled to the stack is unmeasured, so
	// the three together are bounded here rather than placed and then found
	// to be unplaceable.
	if len(d.Params)+len(sub.Types)+len(sig.reqs) > numArgumentRegisters {
		return Binding{}, fmt.Sprintf("%d arguments, %d metadata words and %d witness tables need more than the %d integer argument registers; spilling a hidden word is unmeasured",
			len(d.Params), len(sub.Types), len(sig.reqs), numArgumentRegisters)
	}

	// The metadata comes first and in dependency order: md(Box<Int>) is the
	// answer Box's accessor gives when handed md(Int), so md(Int) has to
	// exist before it is asked for.
	ms := &metaSet{}
	mdIndex := make([]int, len(sub.Types))
	for i, typ := range sub.Types {
		j, why := g.resolveMetadata(ms, typ)
		if why != "" {
			return Binding{}, fmt.Sprintf("substituted type %q: %s", typ, why)
		}
		mdIndex[i] = j
	}

	// A metatype argument carries no value, so only a call that passes
	// values needs a lowering for what it passes.
	var shapes []shape
	var ctors []Constructor
	if !sig.metatypes && !sub.Values {
		shapes = make([]shape, len(sub.Types))
		ctors = make([]Constructor, len(sub.Types))
		for i, typ := range sub.Types {
			s, c, why := g.substitutedValue(typ)
			if why != "" {
				return Binding{}, fmt.Sprintf("substituted type %q: %s", typ, why)
			}
			shapes[i], ctors[i] = s, c
		}
	}
	if sub.Values {
		if len(sub.Types) != 1 {
			return Binding{}, "managed generic values require one substituted type"
		}
		if _, why := g.genericValueShape(sub.Types[0]); why != "" {
			return Binding{}, fmt.Sprintf("substituted type %q: %s", sub.Types[0], why)
		}
	}

	// The witness tables. A conditional conformance has no symbol, so this
	// decides from the interface that the runtime query will have an answer
	// and refuses the substitution by name when it will not.
	witnesses := make([]WitnessBinding, len(sig.reqs))
	for i, r := range sig.reqs {
		typ, md := sub.Types[r.index], mdIndex[r.index]
		if r.member {
			bound, ok := sub.Members[r.subject]
			if !ok {
				return Binding{}, "requirement " + r.subject + " : " + r.proto +
					" constrains a dependent member the substitution does not bind; the interface does not say which type " + r.subject + " is, so the caller names it"
			}
			j, why := g.resolveMetadata(ms, bound)
			if why != "" {
				return Binding{}, fmt.Sprintf("dependent member %s bound to %q: %s", r.subject, bound, why)
			}
			typ, md = bound, j
		}
		descriptor, why := g.protocolDescriptor(r.proto)
		if why != "" {
			return Binding{}, "requirement " + r.subject + " : " + r.proto + ": " + why
		}
		ok, conditional, why := g.conforms(typ, r.proto)
		if why != "" {
			return Binding{}, "requirement " + r.subject + " : " + r.proto + ": " + why
		}
		if !ok {
			return Binding{}, fmt.Sprintf("substituted type %q does not conform to %s, which the declaration requires of %s; no witness table exists for this substitution",
				typ, r.proto, r.subject)
		}
		witnesses[i] = WitnessBinding{
			Type:        typ,
			Protocol:    r.proto,
			GoName:      protocolGoName(r.proto),
			Descriptor:  descriptor,
			Metadata:    md,
			Conditional: conditional,
		}
	}

	// The mangled signature spells each parameter as the type parameter it
	// is, not as the type it is substituted with: the symbol names the one
	// unspecialized entry point both substitutions call.
	typeParams := genericParamNames(d)
	params := make([]string, len(sig.paramIndex))
	labels := make([]string, len(sig.paramIndex))
	for i, index := range sig.paramIndex {
		params[i] = typeParams[index]
		if sig.metatypes {
			params[i] += ".Type"
		}
		labels[i] = d.Params[i].Label
	}
	reqs := make([]swiftmangle.Requirement, len(sig.reqs))
	for i, r := range sig.reqs {
		reqs[i] = swiftmangle.Requirement{Subject: r.subject, Protocol: r.proto}
	}
	// The mangling module, which is the declaring one unless
	// @_originallyDefinedIn moved this declaration.
	module := g.manglingModuleOf(d)
	if module == "" {
		return Binding{}, "@_originallyDefinedIn names more than one module; which one the symbol uses was not read"
	}
	sym, err := swiftmangle.MangleFunc(swiftmangle.Func{
		Module:        module,
		Name:          d.Name,
		Params:        params,
		Labels:        labels,
		Result:        d.Results[0],
		GenericParams: typeParams,
		Requirements:  reqs,
		TypeKinds:     g.typeKinds(d.Results),
	})
	if err != nil {
		return Binding{}, "cannot be mangled: " + err.Error()
	}
	// The gate of record. The symbol is the unspecialized entry point, the
	// one that takes the metadata; a specialization is a different symbol
	// and nothing here names one.
	if err := g.Probe(sym); err != nil {
		return Binding{}, "symbol " + sym + " does not resolve: " + err.Error()
	}

	// One placement per formal argument, then one per metadata word, then
	// one per witness table, continuing the same counter. That the trailing
	// words trail in that order is the ABI fact this family carries, and it
	// is expressed here as the single allocator that is not restarted.
	alloc := &alloc{}
	plan := swiftcall.Plan{Symbol: sym}
	var hidden []HiddenWord
	if sig.metatypes {
		for _, index := range sig.paramIndex {
			plan.Hidden = append(plan.Hidden, alloc.place(indirectWord()))
			hidden = append(hidden, HiddenWord{Kind: HiddenMetatype, Index: mdIndex[index]})
		}
	} else {
		plan.Args = make([]swiftcall.ArgSpec, len(d.Params))
		for i := range d.Params {
			plan.Args[i] = alloc.place(indirectWord())
		}
	}
	for i := range sub.Types {
		plan.Hidden = append(plan.Hidden, alloc.place(indirectWord()))
		hidden = append(hidden, HiddenWord{Kind: HiddenMetadata, Index: mdIndex[i]})
	}
	for i := range witnesses {
		plan.Hidden = append(plan.Hidden, alloc.place(indirectWord()))
		hidden = append(hidden, HiddenWord{Kind: HiddenWitness, Index: i})
	}
	plan.Result = planResultShape(sig.result)
	if sig.resultIndex >= 0 {
		plan.Result = swiftcall.ResultSpec{Kind: swiftcall.ResultNone}
		plan.IndirectResult = true
	}
	if err := plan.Validate(); err != nil {
		return Binding{}, "no executable call plan: " + err.Error()
	}

	bind := Binding{
		GoName:       substitutedGoName(d.Name, sub.Types),
		SwiftName:    d.Name,
		Symbol:       sym,
		Labels:       labels,
		Result:       sig.result.goType,
		ResultShape:  sig.result,
		Plan:         plan,
		Substitution: sub.Types,
		Metadata:     ms.list,
		Witnesses:    witnesses,
		Hidden:       hidden,
	}
	if sub.Values {
		bind.GenericValue = genericValueGoName(sub.Types[0])
		bind.GenericValueType = sub.Types[0]
		bind.GenericValueMetadata = mdIndex[0]
		bind.Params = make([]string, len(sig.paramIndex))
		bind.ParamShapes = make([]shape, len(sig.paramIndex))
		for i := range bind.Params {
			bind.Params[i] = "*" + bind.GenericValue
			bind.ParamShapes[i] = indirectWord()
		}
	}
	if sig.resultIndex >= 0 {
		bind.Result = "*" + bind.GenericValue
		bind.GenericResult = true
	}
	if sig.metatypes {
		bind.Metatypes = make([]string, len(sig.paramIndex))
		for i, index := range sig.paramIndex {
			bind.Metatypes[i] = sub.Types[index]
		}
		return bind, ""
	}
	if sub.Values {
		return bind, ""
	}
	bind.Params = make([]string, len(sig.paramIndex))
	bind.ParamShapes = make([]shape, len(sig.paramIndex))
	bind.Constructors = make([]Constructor, len(sig.paramIndex))
	for i, index := range sig.paramIndex {
		bind.ParamShapes[i] = shapes[index]
		bind.Params[i] = shapes[index].goType
		bind.Constructors[i] = ctors[index]
	}
	return bind, ""
}

// genericValueShape is the deliberately small set of types a generated
// managed generic value can construct without guessing layout or ownership.
func (g *Generator) genericValueShape(typ string) (shape, string) {
	s, why := g.shapeOf(typ)
	if why != "" {
		return shape{}, why
	}
	if s.kind == shapeScalar && s.width == 8 && s.words == 1 && s.goType != "bool" {
		return s, ""
	}
	if s.kind == shapeString {
		return s, ""
	}
	if s.kind == shapeStruct && !s.frozen {
		return s, ""
	}
	return shape{}, "managed generic values support only a whole-word integer, Swift.String, or an owning resilient struct wrapper"
}

func genericValueGoName(typ string) string { return "GenericValueOf" + typeNameFragment(typ) }

// A Constructor is how the differential builds one substituted argument that is
// a resilient struct: the wrapper's Go name, whose constructor is New followed
// by it, and the Swift initializer's labels and Go parameter types.
type Constructor struct {
	GoName string
	Labels []string
	Params []string
}

// constructorFor is the receiver wrapper's constructor for a resilient struct,
// and reports whether one is bound. A resilient value exists only as storage
// Swift initialized, so a type with no bound initializer cannot be produced at
// all and is not a substitution this can honour.
func (g *Generator) constructorFor(name string) (Constructor, bool) {
	receivers, _ := g.receiverBindings()
	for _, r := range receivers {
		if r.TypeName == name && !r.IsClass {
			return Constructor{GoName: r.primaryConstructor(), Labels: r.InitLabels, Params: r.InitParams}, true
		}
	}
	return Constructor{}, false
}

// numArgumentRegisters is how many integer argument registers the carrier
// fills, which is the whole budget a substituted call has: every formal
// argument is one word, whether it is the address of a value or a metatype,
// and so is every metadata pointer and every witness table.
const numArgumentRegisters = 8

// indirectWord is the placement shape of one integer register: what an
// indirectly passed generic value and a metadata pointer each occupy.
func indirectWord() shape {
	return shape{kind: shapeScalar, width: 8, align: 8, words: 1, file: swiftcall.KindInt}
}

// genericParamNames is the declaration's own type parameter names, in order.
func genericParamNames(d *swiftinterface.Decl) []string {
	out := make([]string, len(d.GenericParams))
	for _, p := range d.GenericParams {
		out[p.Index] = p.Name
	}
	return out
}

// substitutedValue is the lowering of one concrete type standing in for a type
// parameter that carries a value, together with, when the type is a resilient
// struct, the constructor that produces its storage.
//
// The lowering is not the one that type has as an ordinary parameter: a
// substituted value is passed indirectly whatever its size, so what matters is
// that the generated package can produce storage holding the value. Two shapes
// can. A whole-word integer is laid out into a buffer the caller pins. A
// resilient struct exists only as storage Swift initialized, which its wrapper
// owns, so its pointer is the argument. The integer is Int or Int64 and no
// other: a UInt64 has the same word, but no sample renders one, so admitting it
// crashed the differential's emission rather than refusing the row.
//
// Everything else is refused: a Bool occupies one byte of its storage rather
// than a word, a Double and a Float have no measured indirect form here, and
// a String, an Array or a hashed collection would hand the callee a borrowed
// reference whose ownership across an indirect parameter nothing here has
// measured. A bound generic nominal is refused here too: its metadata
// instantiates, but a value of it can only come from its own initializer,
// which no generic nominal has bound.
func (g *Generator) substitutedValue(typ string) (shape, Constructor, string) {
	s, reason := g.shapeOf(typ)
	if reason != "" {
		return shape{}, Constructor{}, reason
	}
	switch {
	case s.kind == shapeScalar && (s.goType == "int" || s.goType == "int64"):
		return s, Constructor{}, ""
	case s.kind == shapeStruct && !s.frozen:
		c, ok := g.constructorFor(s.structName)
		if !ok {
			return shape{}, Constructor{}, "the storage a substituted value needs can only come from the type's own initializer, which is not bound"
		}
		return s, c, ""
	}
	return shape{}, Constructor{}, "no measured indirect form; a substituted value is passed as the address of storage holding it, and only a whole-word integer and a resilient struct have one"
}

// metadataGoName is the name fragment for one substituted type: every
// component of the spelling, exported and concatenated, so that two types with
// the same base name in different modules do not share a variable. A bound
// generic writes Of and then its arguments, because T1cxBox<Swift.Int> and
// T1cxBox<swiftfixture.T1cxElem> are two acquisitions of one accessor.
func metadataGoName(typ string) string {
	base, args, err := splitBoundGeneric(typ)
	if err != nil {
		base, args = typ, nil
	}
	var b strings.Builder
	for _, part := range strings.Split(base, ".") {
		b.WriteString(exportedName(part))
	}
	for i, a := range args {
		if i == 0 {
			b.WriteString("Of")
		}
		b.WriteString(metadataGoName(a))
	}
	return b.String()
}

// protocolGoName is the name fragment for one protocol: the same shape a
// metadata variable's name has, so a protocol and a type of the same base name
// in different modules do not collide.
func protocolGoName(proto string) string { return metadataGoName(proto) }

// typeNameFragment is the Go method-name fragment for one substituted type: the
// nominal's base name, and for a bound generic Of and each argument's fragment.
func typeNameFragment(typ string) string {
	base, args, err := splitBoundGeneric(typ)
	if err != nil {
		return exportedName(typeBaseName(typ))
	}
	var b strings.Builder
	b.WriteString(exportedName(typeBaseName(base)))
	for i, a := range args {
		if i == 0 {
			b.WriteString("Of")
		}
		b.WriteString(typeNameFragment(a))
	}
	return b.String()
}

// substitutedGoName is the Go method name for one substitution: the
// declaration's name, Of, and each substituted type's base name. The types are
// in the name because they are what tells two emitted methods apart, and
// because the admitted set should be readable from the generated package
// rather than inferred from the generator's inputs.
func substitutedGoName(name string, types []string) string {
	var b strings.Builder
	b.WriteString(exportedName(name))
	b.WriteString("Of")
	for _, t := range types {
		b.WriteString(typeNameFragment(t))
	}
	return b.String()
}

// substitutedCase renders one differential row for a substituted binding: the
// Swift expression whose printed value is the expectation, and the Go call on
// the binding's verify helper.
//
// The Swift side spells the substituted type on every argument, so the
// expectation is the declaration instantiated at the types the Go method name
// claims rather than at whatever Swift would infer.
func substitutedCase(bind Binding, row int) (swift, goCall string) {
	var swiftArgs, goArgs []string
	if len(bind.Metatypes) > 0 {
		// A metatype argument carries no value of its own: it is the
		// substituted type's metadata, so the Swift side spells the type
		// and the Go side passes nothing.
		for i, t := range bind.Metatypes {
			swiftArgs = append(swiftArgs, swiftLabel(bind, i)+t+".self")
		}
		return bind.SwiftName + "(" + strings.Join(swiftArgs, ", ") + ")",
			"swiftVerify" + bind.GoName + "()"
	}
	for i, s := range bind.ParamShapes {
		if c := bind.Constructors[i]; c.GoName != "" {
			var inner []string
			for j, label := range c.Labels {
				swiftLit, goLit := substitutedSample(c.Params[j], row, i*len(c.Params)+j)
				if label != "" {
					swiftLit = label + ": " + swiftLit
				}
				inner = append(inner, swiftLit)
				goArgs = append(goArgs, goLit)
			}
			swiftArgs = append(swiftArgs, swiftLabel(bind, i)+s.swift+"("+strings.Join(inner, ", ")+")")
			continue
		}
		swiftLit, goLit := substitutedSample(s.goType, row, i)
		swiftArgs = append(swiftArgs, swiftLabel(bind, i)+"("+swiftLit+" as "+s.swift+")")
		goArgs = append(goArgs, goLit)
	}
	return bind.SwiftName + "(" + strings.Join(swiftArgs, ", ") + ")",
		"swiftVerify" + bind.GoName + "(" + strings.Join(goArgs, ", ") + ")"
}

// swiftLabel is the Swift argument label of a binding's parameter i, with its
// colon, or the empty string for the wildcard label.
func swiftLabel(bind Binding, i int) string {
	if i >= len(bind.Labels) || bind.Labels[i] == "" {
		return ""
	}
	return bind.Labels[i] + ": "
}

// substitutedSample renders one differential value, spelled for Swift and for
// Go. The position is offset by the row so that every row carries a different
// value: two substitutions are told apart by the exact integer the callee
// computes, and six rows repeating one value compare one thing six times.
func substitutedSample(goType string, row, pos int) (swift, goLit string) {
	at := pos + row*13
	return receiverSampleSwift(goType, row, at), receiverSampleGo(goType, row, at)
}

// emitSubstitutedVerifyHelper writes the verify helper for a substituted
// binding. A resilient-struct argument is built from its initializer's
// arguments and closed afterwards, so the helper's parameters are the values a
// differential row can spell rather than a wrapper it cannot.
func emitSubstitutedVerifyHelper(b *bytes.Buffer, bind Binding) {
	if len(bind.Metatypes) > 0 {
		// A metatype argument is the substituted type's metadata, which
		// the binding acquires itself, so the helper takes nothing.
		fmt.Fprintf(b, "func swiftVerify%s() string {\n", bind.GoName)
		fmt.Fprintf(b, "\tgot, err := lib.%s()\n\tif err != nil { panic(err) }\n", bind.GoName)
		fmt.Fprintf(b, "\treturn %s\n}\n\n", resultRender(bind.ResultShape, "got"))
		return
	}
	fmt.Fprintf(b, "func swiftVerify%s(", bind.GoName)
	first := true
	comma := func() {
		if !first {
			b.WriteString(", ")
		}
		first = false
	}
	for i, s := range bind.ParamShapes {
		if c := bind.Constructors[i]; c.GoName != "" {
			for j, typ := range c.Params {
				comma()
				fmt.Fprintf(b, "a%d_%d %s", i, j, typ)
			}
			continue
		}
		comma()
		fmt.Fprintf(b, "a%d %s", i, s.goType)
	}
	b.WriteString(") string {\n")
	for i := range bind.ParamShapes {
		c := bind.Constructors[i]
		if c.GoName == "" {
			continue
		}
		fmt.Fprintf(b, "\tv%d, err := lib.%s(", i, c.GoName)
		for j := range c.Params {
			if j > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(b, "a%d_%d", i, j)
		}
		b.WriteString(")\n\tif err != nil { panic(err) }\n")
	}
	fmt.Fprintf(b, "\tgot, err := lib.%s(", bind.GoName)
	for i := range bind.ParamShapes {
		if i > 0 {
			b.WriteString(", ")
		}
		if bind.Constructors[i].GoName != "" {
			fmt.Fprintf(b, "v%d", i)
		} else {
			fmt.Fprintf(b, "a%d", i)
		}
	}
	b.WriteString(")\n\tif err != nil { panic(err) }\n")
	for i := range bind.ParamShapes {
		if bind.Constructors[i].GoName == "" {
			continue
		}
		fmt.Fprintf(b, "\tif err := v%d.Close(); err != nil { panic(err) }\n", i)
	}
	fmt.Fprintf(b, "\treturn %s\n}\n\n", resultRender(bind.ResultShape, "got"))
}

// metadataBindings is every distinct metadata acquisition the bindings need, in
// first-use order. Two substitutions naming the same type share one accessor
// call site.
func metadataBindings(bound []Binding) []MetadataBinding {
	var out []MetadataBinding
	seen := make(map[string]bool)
	for _, bind := range bound {
		for _, m := range bind.Metadata {
			if seen[m.GoName] {
				continue
			}
			seen[m.GoName] = true
			out = append(out, m)
		}
	}
	return out
}

// witnessBindings is every distinct protocol the bindings query a conformance
// to, in first-use order. Two bindings naming the same protocol share one
// descriptor.
func witnessBindings(bound []Binding) []WitnessBinding {
	var out []WitnessBinding
	seen := make(map[string]bool)
	for _, bind := range bound {
		for _, w := range bind.Witnesses {
			if seen[w.GoName] {
				continue
			}
			seen[w.GoName] = true
			out = append(out, w)
		}
	}
	return out
}
