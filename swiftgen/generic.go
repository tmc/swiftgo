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
// What a generic call adds over an ordinary one is the hidden arguments. A
// generic function takes one type-metadata pointer per type parameter, after
// every explicit argument, continuing the same integer-register counter:
// measured on this host, twoParams<A, B> is x0 = &a, x1 = &b, x2 = metadata(A),
// x3 = metadata(B). All metadata comes before any witness table, and an
// unspecialized generic parameter is passed indirectly whatever its size, Int
// included. See docs/specs/t1b-generic-execution-2026-08-16.md.
//
// Getting that order wrong does not fault. It returns the other substitution's
// plausible integer, which is the specification's section 3.2 and the reason
// the order swap is this slice's gate of record.

// A Substitution binds one generic declaration's type parameters to concrete
// types. It is one Go method: a declaration listed twice is bound twice, and is
// still one accepted declaration.
type Substitution struct {
	// Name is the declaration's base name, as the interface spells it.
	Name string `json:"name"`
	// Types are the concrete type spellings, module-qualified, one per type
	// parameter in declaration order.
	Types []string `json:"types"`
}

// A MetadataBinding is one type-metadata acquisition. A resilient type's
// metadata pointer is not a link-time constant, so it is obtained by calling
// the type's accessor and reading the first result register. That is correct
// for a non-resilient type too, and measured here — $sSiMa returns exactly the
// address the data symbol $sSiN has — so there is one path rather than two.
type MetadataBinding struct {
	// Type is the concrete Swift type spelling.
	Type string
	// GoName is the fragment the generated plan and symbol variables are
	// named for: the spelling's components, exported and concatenated.
	GoName string
	// Symbol is the metadata accessor, which resolved at generation time.
	Symbol string
	// Plan calls Symbol and reads the metadata out of the first result
	// register.
	Plan swiftcall.Plan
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
	paramIndex, result, why := g.genericSignature(d)
	if why != "" {
		return nil, why
	}
	var out []Binding
	names := make(map[string]bool, len(subs))
	for _, sub := range subs {
		bind, why := g.bindSubstitution(d, paramIndex, result, sub)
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

// genericSignature checks that d has the one generic shape this admits. It
// returns, for each formal parameter, the index of the type parameter it is
// spelled with, and the shape of the concrete result.
//
// The shape is narrow on purpose, and every widening needs its own
// measurement. Each is refused by name so a caller learns which limit it hit
// rather than being told the declaration is generic.
func (g *Generator) genericSignature(d *swiftinterface.Decl) (paramIndex []int, result shape, why string) {
	if d.Verdict != swiftinterface.VerdictGeneric {
		// A requirement of any kind, and every other verdict, keeps the
		// answer it already had. T1a named those four; a substitution
		// says nothing about the witness table a requirement needs, so
		// naming one here widens nothing.
		reason := string(d.Verdict)
		if d.Reason != "" {
			reason += ": " + d.Reason
		}
		return nil, shape{}, reason
	}
	if !goIdentifier(d.Name) {
		return nil, shape{}, "name is not spellable as a Go identifier"
	}
	if d.GenericParamsUnread {
		return nil, shape{}, "generic parameter list was not read; a substitution cannot be matched to parameters that were not enumerated"
	}
	if len(d.DependentMembers) != 0 {
		return nil, shape{}, "dependent member " + d.DependentMembers[0].String() +
			"; no associated type is resolved, so no metadata for it can be passed"
	}
	declared := make(map[string]int, len(d.GenericParams))
	for _, p := range d.GenericParams {
		declared[p.Name] = p.Index
	}
	used := make([]bool, len(d.GenericParams))
	paramIndex = make([]int, len(d.Params))
	for i, p := range d.Params {
		index, ok := declared[strings.TrimSpace(p.Type)]
		if !ok {
			return nil, shape{}, fmt.Sprintf("parameter %d has type %q, which is not one of the declaration's type parameters; a call mixing concrete and substituted parameters is unmeasured", i, p.Type)
		}
		used[index] = true
		paramIndex[i] = index
	}
	for i, u := range used {
		if !u {
			return nil, shape{}, "type parameter " + d.GenericParams[i].Name +
				" is no parameter's type; its metadata would describe a value the call never receives"
		}
	}
	if len(d.Results) != 1 {
		return nil, shape{}, "returns Void or a tuple; a substituted call is compared against Swift by its single result"
	}
	for _, p := range d.GenericParams {
		if strings.Contains(d.Results[0], p.Name) {
			return nil, shape{}, "result type " + d.Results[0] +
				" names a type parameter; a generic result is written into a buffer whose size comes from the value witness table, which nothing here reads"
		}
	}
	s, reason := g.shapeOf(d.Results[0])
	if reason != "" {
		return nil, shape{}, fmt.Sprintf("result type %q: %s", d.Results[0], reason)
	}
	if planResultShape(s).Kind == swiftcall.ResultNone {
		return nil, shape{}, "result type " + d.Results[0] +
			" is returned indirectly; an indirect result beside hidden arguments is unmeasured"
	}
	if ok, whyNot := d.MacOSAvailability(g.MinimumMacOS); !ok {
		return nil, shape{}, "unavailable: " + whyNot
	}
	return paramIndex, s, ""
}

// bindSubstitution binds one substitution of d.
func (g *Generator) bindSubstitution(d *swiftinterface.Decl, paramIndex []int, result shape, sub Substitution) (Binding, string) {
	if len(sub.Types) != len(d.GenericParams) {
		return Binding{}, fmt.Sprintf("substitution names %d types for %d type parameters",
			len(sub.Types), len(d.GenericParams))
	}
	// Every value travels in an integer register: the formal arguments as
	// addresses and the metadata as words. A hidden word that spilled to
	// the stack is unmeasured, so the two together are bounded here rather
	// than placed and then found to be unplaceable.
	if len(d.Params)+len(sub.Types) > numArgumentRegisters {
		return Binding{}, fmt.Sprintf("%d arguments and %d metadata words need more than the %d integer argument registers; spilling a hidden word is unmeasured",
			len(d.Params), len(sub.Types), numArgumentRegisters)
	}

	shapes := make([]shape, len(sub.Types))
	metadata := make([]MetadataBinding, len(sub.Types))
	ctors := make([]Constructor, len(sub.Types))
	for i, typ := range sub.Types {
		s, m, c, why := g.substitutedType(typ)
		if why != "" {
			return Binding{}, fmt.Sprintf("substituted type %q: %s", typ, why)
		}
		shapes[i], metadata[i], ctors[i] = s, m, c
	}

	// The mangled signature spells each parameter as the type parameter it
	// is, not as the type it is substituted with: the symbol names the one
	// unspecialized entry point both substitutions call.
	typeParams := genericParamNames(d)
	params := make([]string, len(paramIndex))
	labels := make([]string, len(paramIndex))
	for i, index := range paramIndex {
		params[i] = typeParams[index]
		labels[i] = d.Params[i].Label
	}
	sym, err := swiftmangle.MangleFunc(swiftmangle.Func{
		Module:        g.Module,
		Name:          d.Name,
		Params:        params,
		Labels:        labels,
		Result:        d.Results[0],
		GenericParams: typeParams,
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

	// One placement per formal argument, then one per metadata word,
	// continuing the same counter. That the hidden words trail is the ABI
	// fact this slice carries, and it is expressed here as the single
	// allocator that is not restarted.
	alloc := &alloc{}
	plan := swiftcall.Plan{Symbol: sym}
	plan.Args = make([]swiftcall.ArgSpec, len(d.Params))
	for i := range d.Params {
		plan.Args[i] = alloc.place(indirectWord())
	}
	plan.Hidden = make([]swiftcall.ArgSpec, len(sub.Types))
	for i := range sub.Types {
		plan.Hidden[i] = alloc.place(indirectWord())
	}
	plan.Result = planResultShape(result)
	if err := plan.Validate(); err != nil {
		return Binding{}, "no executable call plan: " + err.Error()
	}

	goParams := make([]string, len(paramIndex))
	paramShapes := make([]shape, len(paramIndex))
	constructors := make([]Constructor, len(paramIndex))
	for i, index := range paramIndex {
		paramShapes[i] = shapes[index]
		goParams[i] = paramShapes[i].goType
		constructors[i] = ctors[index]
	}

	return Binding{
		GoName:       substitutedGoName(d.Name, sub.Types),
		SwiftName:    d.Name,
		Symbol:       sym,
		Params:       goParams,
		Labels:       labels,
		Result:       result.goType,
		ParamShapes:  paramShapes,
		ResultShape:  result,
		Plan:         plan,
		Substitution: sub.Types,
		Metadata:     metadata,
		Constructors: constructors,
	}, ""
}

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
	for _, r := range g.receiverBindings() {
		if r.TypeName == name && !r.IsClass {
			return Constructor{GoName: r.GoName, Labels: r.InitLabels, Params: r.InitParams}, true
		}
	}
	return Constructor{}, false
}

// numArgumentRegisters is how many integer argument registers the carrier
// fills, which is the whole budget a substituted call has: every formal
// argument is an address and every metadata word is a word.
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

// substitutedType is the lowering of one concrete type standing in for a type
// parameter, together with the accessor its metadata comes from and, when the
// type is a resilient struct, the constructor that produces its storage.
//
// The lowering is not the one that type has as an ordinary parameter: a
// substituted value is passed indirectly whatever its size, so what matters is
// that the generated package can produce storage holding the value. Two shapes
// can. A whole-word integer is laid out into a buffer the caller pins. A
// resilient struct exists only as storage Swift initialized, which its wrapper
// owns, so its pointer is the argument. Everything else is refused: a Bool
// occupies one byte of its storage rather than a word, a Double and a Float
// have no measured indirect form here, and a String, an Array or a hashed
// collection would hand the callee a borrowed reference whose ownership across
// an indirect parameter nothing here has measured.
func (g *Generator) substitutedType(typ string) (shape, MetadataBinding, Constructor, string) {
	module, name, qualified := strings.Cut(typ, ".")
	if !qualified {
		return shape{}, MetadataBinding{}, Constructor{}, "a substituted type is written module-qualified, so that the metadata accessor names the type the caller meant"
	}
	if strings.Contains(name, ".") {
		return shape{}, MetadataBinding{}, Constructor{}, "a nested type's metadata accessor is not mangled here"
	}
	kind := swiftmangle.Struct
	switch module {
	case "Swift":
	case g.Module:
		k, ok := g.nominalKind(name)
		if !ok {
			return shape{}, MetadataBinding{}, Constructor{}, "no top-level declaration of this module names it, so it has no nominal kind and no metadata accessor can be mangled"
		}
		kind = k
	default:
		return shape{}, MetadataBinding{}, Constructor{}, "a type of another module has no nominal kind on any line of this interface"
	}

	s, reason := g.shapeOf(typ)
	if reason != "" {
		return shape{}, MetadataBinding{}, Constructor{}, reason
	}
	var ctor Constructor
	switch {
	case s.kind == shapeScalar && s.width == 8 && s.words == 1 && s.goType != "bool":
	case s.kind == shapeStruct && !s.frozen:
		c, ok := g.constructorFor(s.structName)
		if !ok {
			return shape{}, MetadataBinding{}, Constructor{}, "the storage a substituted value needs can only come from the type's own initializer, which is not bound"
		}
		ctor = c
	default:
		return shape{}, MetadataBinding{}, Constructor{}, "no measured indirect form; a substituted value is passed as the address of storage holding it, and only a whole-word integer and a resilient struct have one"
	}

	sym, err := swiftmangle.MangleMetadataAccessor(module, name, kind)
	if err != nil {
		return shape{}, MetadataBinding{}, Constructor{}, "metadata accessor cannot be mangled: " + err.Error()
	}
	if err := g.Probe(sym); err != nil {
		return shape{}, MetadataBinding{}, Constructor{}, "metadata accessor " + sym + " does not resolve: " + err.Error()
	}
	// The request travels in x0, which the carrier zeroes, and zero is the
	// complete-metadata request. The response is the metadata in x0 and the
	// state in x1; only the metadata is read.
	return s, MetadataBinding{
		Type:   typ,
		GoName: metadataGoName(typ),
		Symbol: sym,
		Plan: swiftcall.Plan{
			Symbol: sym,
			Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
		},
	}, ctor, ""
}

// metadataGoName is the name fragment for one substituted type: every
// component of the spelling, exported and concatenated, so that two types with
// the same base name in different modules do not share a variable.
func metadataGoName(typ string) string {
	var b strings.Builder
	for _, part := range strings.Split(typ, ".") {
		b.WriteString(exportedName(part))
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
		b.WriteString(exportedName(typeBaseName(t)))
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
		fmt.Fprintf(b, "\tv%d, err := lib.New%s(", i, c.GoName)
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
