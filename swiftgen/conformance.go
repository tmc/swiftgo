package swiftgen

import (
	"fmt"
	"strings"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

// This file resolves the two things a substituted call needs that a symbol
// cannot supply: the metadata of a bound generic nominal, which is
// instantiated at run time, and the witness table for a conformance, which for
// a conditional conformance is instantiated at run time too.
//
// Neither has a symbol. $s12swiftfixture7T1cxBoxVN mangles and is absent from
// the image, because a generic type has no static metadata; and the witness
// table for T1cxBox<T1cxElem> : T1cxUnit has no symbol either, because the
// compiler emits the conformance descriptor and lets the runtime build the
// table. So the generated package calls for both, and the generator's job is
// to decide, before emitting anything, that the call will have an answer.
//
// Deciding it is possible because a protocol this module declares can only be
// conformed to by an extension this module's interface prints. The interface
// prints the extension's protocol and its where clause, so the conformance of
// T1cxBox<Swift.Int> to T1cxUnit is decidable: the extension holds only where
// T : T1cxUnit, and no extension conforms Swift.Int to it. A protocol of
// another module is refused by name rather than guessed at.

// A MetadataBinding is one type-metadata acquisition. A resilient type's
// metadata pointer is not a link-time constant, so it is obtained by calling
// the type's accessor and reading the first result register. That is correct
// for a non-resilient type too, and measured here — $sSiMa returns exactly the
// address the data symbol $sSiN has — so there is one path rather than two.
//
// A bound generic nominal has no metadata symbol at all. Its accessor is
// spelled on the unbound nominal and takes one generic-argument register per
// type parameter, which is what Args names.
type MetadataBinding struct {
	// Type is the concrete Swift type spelling.
	Type string
	// GoName is the fragment the generated plan and symbol variables are
	// named for: the spelling's components, exported and concatenated.
	GoName string
	// Symbol is the metadata accessor, which resolved at generation time.
	// For a bound generic it is the unbound nominal's accessor.
	Symbol string
	// Args are the indices, within the binding's own metadata list, of the
	// generic arguments this acquisition passes. They are always lower than
	// this entry's index: md(Box<Int>) needs md(Int), so the list is in
	// dependency order and a wrong order is a nil or a garbage pointer
	// rather than a compile error.
	Args []int
	// Plan calls Symbol with the generic arguments in x1 onwards and reads
	// the metadata out of the first result register.
	Plan swiftcall.Plan
}

// A WitnessBinding is one protocol-conformance acquisition. The witness table
// is the answer swift_conformsToProtocol gives for the conforming type's
// metadata and the protocol's descriptor: a symbol for a conditional
// conformance's table does not exist, so there is nothing to resolve and the
// acquisition is a call.
type WitnessBinding struct {
	// Type is the conforming type's spelling.
	Type string
	// Protocol is the protocol's spelling, module-qualified.
	Protocol string
	// GoName is the fragment the generated protocol variable is named for.
	GoName string
	// Descriptor is the protocol descriptor symbol, which resolved at
	// generation time.
	Descriptor string
	// Metadata is the index, within the binding's metadata list, of the
	// conforming type's metadata.
	Metadata int
	// Conditional records that the interface states the conformance under a
	// where clause, so the table exists for some substitutions and not for
	// others.
	Conditional bool
}

// maxGenericArguments is how many generic arguments a metadata accessor is
// called with here. One and two are measured on this host — T1cxBox<Swift.Int>
// in x1, T1cxPair<Swift.Int, swiftfixture.T1cxElem> in x1 and x2. At three the
// Swift ABI is documented to pass a pointer to an array instead, which nothing
// here has measured, so three is refused rather than placed.
const maxGenericArguments = 2

// metaSet accumulates one binding's metadata acquisitions in dependency order.
type metaSet struct {
	list  []MetadataBinding
	index map[string]int
}

func (m *metaSet) find(typ string) (int, bool) {
	i, ok := m.index[typ]
	return i, ok
}

func (m *metaSet) add(b MetadataBinding) int {
	if m.index == nil {
		m.index = make(map[string]int)
	}
	m.list = append(m.list, b)
	m.index[b.Type] = len(m.list) - 1
	return len(m.list) - 1
}

// resolveMetadata resolves the metadata acquisition for typ, appending it and
// anything it depends on to ms, and returns its index in ms.
func (g *Generator) resolveMetadata(ms *metaSet, typ string) (int, string) {
	typ = strings.TrimSpace(typ)
	if i, ok := ms.find(typ); ok {
		return i, ""
	}
	base, args, err := splitBoundGeneric(typ)
	if err != nil {
		return 0, err.Error()
	}
	if len(args) > maxGenericArguments {
		return 0, fmt.Sprintf("%d generic arguments; at three the accessor takes a pointer to an array rather than a register each, which is unmeasured", len(args))
	}
	module, name, kind, why := g.nominalRef(base)
	if why != "" {
		return 0, why
	}
	argIndex := make([]int, len(args))
	for i, a := range args {
		j, why := g.resolveMetadata(ms, a)
		if why != "" {
			return 0, fmt.Sprintf("generic argument %q: %s", a, why)
		}
		argIndex[i] = j
	}
	sym, err := swiftmangle.MangleMetadataAccessor(module, name, kind, nil)
	if err != nil {
		return 0, "metadata accessor cannot be mangled: " + err.Error()
	}
	if err := g.Probe(sym); err != nil {
		return 0, "metadata accessor " + sym + " does not resolve: " + err.Error()
	}
	// The request travels in x0, which the carrier zeroes, and zero is the
	// complete-metadata request. The generic arguments follow it, one whole
	// integer register each. The response is the metadata in x0 and the
	// state in x1; only the metadata is read.
	plan := swiftcall.Plan{
		Symbol: sym,
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	}
	for i := range args {
		plan.Hidden = append(plan.Hidden, swiftcall.ArgSpec{
			Kind: swiftcall.KindInt, Reg: i + 1, Stack: -1, Width: 8, Align: 8, Count: 1,
		})
	}
	if err := plan.Validate(); err != nil {
		return 0, "no executable metadata plan: " + err.Error()
	}
	return ms.add(MetadataBinding{
		Type:   typ,
		GoName: metadataGoName(typ),
		Symbol: sym,
		Args:   argIndex,
		Plan:   plan,
	}), ""
}

// nominalRef resolves an unqualified nominal spelling to its module, name and
// nominal kind.
func (g *Generator) nominalRef(spelling string) (module, name string, kind swiftmangle.Nominal, why string) {
	// The module is the first component; the remaining qualified spelling
	// may name a nominal nested inside another nominal.
	i := strings.Index(spelling, ".")
	if i <= 0 || i == len(spelling)-1 {
		return "", "", "", "a substituted type is written module-qualified, so that the metadata accessor names the type the caller meant"
	}
	module, name = spelling[:i], spelling[i+1:]
	switch module {
	case "Swift":
		return module, name, swiftmangle.Struct, ""
	case g.Module:
		k, ok := g.nominalKind(name)
		if !ok {
			return "", "", "", "no top-level declaration of this module names it, so it has no nominal kind and no metadata accessor can be mangled"
		}
		return module, name, k, ""
	}
	return "", "", "", "a type of another module has no nominal kind on any line of this interface"
}

// splitBoundGeneric splits a type spelling into its nominal and its generic
// arguments. A spelling with no arguments is its own nominal.
func splitBoundGeneric(typ string) (base string, args []string, err error) {
	typ = strings.TrimSpace(typ)
	i := strings.Index(typ, "<")
	if i < 0 {
		if strings.Contains(typ, ">") {
			return "", nil, fmt.Errorf("unbalanced angle brackets in %q", typ)
		}
		return typ, nil, nil
	}
	if !strings.HasSuffix(typ, ">") {
		return "", nil, fmt.Errorf("unbalanced angle brackets in %q", typ)
	}
	base = strings.TrimSpace(typ[:i])
	if base == "" {
		return "", nil, fmt.Errorf("no nominal before the generic arguments of %q", typ)
	}
	depth, start := 0, 0
	inner := typ[i+1 : len(typ)-1]
	for j := 0; j <= len(inner); j++ {
		if j == len(inner) || inner[j] == ',' && depth == 0 {
			a := strings.TrimSpace(inner[start:j])
			if a == "" {
				return "", nil, fmt.Errorf("empty generic argument in %q", typ)
			}
			args = append(args, a)
			start = j + 1
			continue
		}
		switch inner[j] {
		case '<':
			depth++
		case '>':
			depth--
			if depth < 0 {
				return "", nil, fmt.Errorf("unbalanced angle brackets in %q", typ)
			}
		}
	}
	if depth != 0 {
		return "", nil, fmt.Errorf("unbalanced angle brackets in %q", typ)
	}
	return base, args, nil
}

// A conformanceFact is one conformance an extension in this module's interface
// states, together with the where clause that makes it conditional.
type conformanceFact struct {
	// nominal is the extended type, module-qualified and unbound.
	nominal string
	// protocol is the protocol conformed to, module-qualified.
	protocol string
	// where are the requirements the conformance holds under. An empty
	// slice is an unconditional conformance.
	where []swiftinterface.Requirement
}

// conformanceFacts reads every conformance this module's interface states in an
// extension header.
//
// Only extensions are read. An inheritance clause names its protocols on the
// type's own line, which the parser records as a bare bool, so a conformance
// written there is invisible here and a type that needs one is refused rather
// than guessed at.
func (g *Generator) conformanceFacts() []conformanceFact {
	var out []conformanceFact
	seen := make(map[string]bool)
	for i := range g.Decls {
		d := &g.Decls[i]
		if d.Scope != swiftinterface.ScopeExtension || !d.ExtensionConformance || d.ExtensionNominal == "" {
			continue
		}
		// The fact is keyed by the qualified spelling, which is what the
		// types being checked against it are written in. ExtensionNominal
		// is the type within its module: it held the qualified spelling
		// only while the parser failed to recognize a dotted subject as
		// qualified and left the module glued onto the front of it.
		nominal := d.ExtensionNominal
		if d.ExtensionQualified {
			nominal = d.ExtensionModule + "." + d.ExtensionNominal
		}
		for _, proto := range extensionProtocols(d.ExtensionRawTarget) {
			key := nominal + " : " + proto + " | " + d.ExtensionRawTarget
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, conformanceFact{
				nominal:  nominal,
				protocol: proto,
				where:    d.ExtensionRequirements,
			})
		}
	}
	return out
}

// extensionProtocols reads the protocol list out of an extension header:
// everything between the first " : " and the where clause.
func extensionProtocols(raw string) []string {
	rest := raw
	if i := strings.Index(rest, " where "); i >= 0 {
		rest = rest[:i]
	}
	i := strings.Index(rest, " : ")
	if i < 0 {
		return nil
	}
	var out []string
	for _, p := range strings.Split(rest[i+3:], ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// conforms reports whether typ conforms to proto and whether the conformance is
// conditional. why is a refusal when the question cannot be decided from this
// interface, and empty when the answer — true or false — is known.
//
// A false answer with no refusal is a fact, not a failure to find one: a
// protocol this module declares can only be conformed to by an extension this
// module's interface prints, so no extension conforming Swift.Int to it means
// Swift.Int does not conform to it.
func (g *Generator) conforms(typ, proto string) (ok, conditional bool, why string) {
	return g.conformsDepth(g.conformanceFacts(), typ, proto, 0)
}

func (g *Generator) conformsDepth(facts []conformanceFact, typ, proto string, depth int) (ok, conditional bool, why string) {
	if depth > 8 {
		return false, false, "the conformance of " + typ + " to " + proto + " is nested more than eight extensions deep; the search is bounded rather than left to recurse"
	}
	base, args, err := splitBoundGeneric(typ)
	if err != nil {
		return false, false, err.Error()
	}
	for _, f := range facts {
		if f.nominal != base || f.protocol != proto {
			continue
		}
		if len(f.where) == 0 {
			return true, false, ""
		}
		held := true
		for _, r := range f.where {
			if r.Kind != swiftinterface.RequirementConformance {
				return false, false, fmt.Sprintf("the conformance of %s to %s holds under a %s requirement, which is not decided here", base, proto, r.Kind)
			}
			i, found := g.genericParamIndex(base, r.Subject)
			if !found {
				return false, false, fmt.Sprintf("the conformance of %s to %s is conditional on %s, which is not one of its type parameters", base, proto, r.Subject)
			}
			if i >= len(args) {
				return false, false, fmt.Sprintf("%s names %d generic arguments and its conformance to %s constrains the one at index %d", typ, len(args), proto, i)
			}
			inner, _, why := g.conformsDepth(facts, args[i], r.Object, depth+1)
			if why != "" {
				return false, false, why
			}
			if !inner {
				held = false
				break
			}
		}
		if held {
			return true, true, ""
		}
		// A conditional conformance whose condition fails is genuinely
		// absent, not undecided: nothing else can supply it.
		return false, true, ""
	}
	return false, false, ""
}

// genericParamIndex reports the position of the named type parameter in the
// module type nominal declares.
func (g *Generator) genericParamIndex(nominal, param string) (int, bool) {
	module, name, qualified := strings.Cut(nominal, ".")
	if !qualified || module != g.Module {
		return 0, false
	}
	for i := range g.Decls {
		d := &g.Decls[i]
		if d.Scope != swiftinterface.ScopeTopLevel || nominalBaseName(d.Name) != name {
			continue
		}
		for _, p := range d.GenericParams {
			if p.Name == param {
				return p.Index, true
			}
		}
	}
	return 0, false
}

// nominalBaseName cuts a declaration's name at its generic parameter list: a
// generic struct is printed as "T1cxBox<T>" and named T1cxBox.
func nominalBaseName(name string) string {
	if i := strings.Index(name, "<"); i >= 0 {
		return name[:i]
	}
	return name
}

// protocolDescriptor is the protocol's descriptor symbol, which is the second
// argument of a conformance query and, unlike the witness table, always exists.
func (g *Generator) protocolDescriptor(proto string) (string, string) {
	// A marker protocol and an inverse constraint are requirements with no
	// witness table at all, and they are the reason this check comes before
	// the module one: telling a caller to look in another module for
	// Sendable's table would name the wrong obstacle. Sendable, Copyable
	// and Escapable emit no protocol descriptor and no witness table — the
	// compiler checks them and erases them — and ~Copyable is the withdrawal
	// of a conformance rather than one.
	if bare := strings.TrimPrefix(proto, "Swift."); strings.HasPrefix(bare, "~") {
		return "", "requirement " + proto + " is an inverse constraint; it withdraws a default conformance rather than stating one, so there is no witness table to acquire"
	} else if markerProtocols[bare] {
		return "", "requirement " + proto + " names a marker protocol; the compiler checks it and emits no descriptor and no witness table, so there is nothing to acquire"
	}
	i := strings.LastIndex(proto, ".")
	if i <= 0 || i == len(proto)-1 {
		return "", "protocol " + proto + " is not module-qualified"
	}
	module, name := proto[:i], proto[i+1:]
	if module != g.Module {
		return "", "protocol " + proto + " is declared by another module; whether a substitution conforms to it cannot be decided from this interface"
	}
	sym, err := swiftmangle.MangleProtocolDescriptor(module, name)
	if err != nil {
		return "", "protocol descriptor for " + proto + " cannot be mangled: " + err.Error()
	}
	if err := g.Probe(sym); err != nil {
		return "", "protocol descriptor " + sym + " does not resolve: " + err.Error()
	}
	return sym, ""
}

// markerProtocols are the standard protocols that carry no runtime witness.
// swiftruntime reports the same fact from the other side: a marker protocol's
// descriptor symbol does not resolve, so a conformance query for one cannot be
// made at all.
var markerProtocols = map[string]bool{
	"Sendable":  true,
	"Copyable":  true,
	"Escapable": true,
}
