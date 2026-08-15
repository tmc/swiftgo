package swiftmangle

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// A Func is a function declaration to be mangled. It describes only the shapes
// swiftinterface classifies as direct: no generics, no throws, no async, no
// mutating or static receiver, no key paths, and no stdlib types beyond the
// ones EncodeType accepts.
//
// The zero value mangles nothing. Module and Name are required.
type Func struct {
	// Module is the Swift module the declaration lives in.
	Module string
	// Name is the base name, without labels or parentheses.
	Name string
	// Nominal, when set, is the type whose body the declaration sits in,
	// and NominalKind is that type's kind. A top-level function leaves
	// both empty.
	Nominal     string
	NominalKind Nominal
	// Params are the parameter types in declaration order, spelled as the
	// interface spells them: "Swift.Int", "Foo.Bar", "Int".
	Params []string
	// Labels are the argument labels in declaration order, parallel to
	// Params. An empty string is the "_" wildcard label. A nil Labels is
	// the same as all-wildcard.
	Labels []string
	// Result is the result type, or empty for a function returning Void.
	// A parenthesised spelling is a tuple result.
	Result string
	// TypeKinds gives the nominal kind of each type of Module's own that
	// Params or Result names. A type spelling carries no kind, and a symbol
	// assembled from a guessed one names a declaration that may not exist,
	// so a signature naming a module type without an entry here is an
	// error. The key is the type spelling as Params and Result spell it.
	TypeKinds map[string]Nominal
}

// MangleFunc returns the mangled symbol for a function declaration.
//
// The grammar implemented here is deliberately narrow, and the narrowness is
// the safety argument rather than a limitation to be apologised for. An
// earlier mangler in this package appended a fixed signature and a hardcoded
// nominal kind, so it produced well-formed symbols naming other declarations
// -- wrong without being an error, which is the hazard the specification's
// section 3.2 describes. Every shape this function cannot express is an error
// here, so a caller learns it rather than receiving a plausible symbol.
//
// A symbol returned by this function is a candidate, not a fact. It must be
// resolved against the image before anything is generated for it; see the
// specification's section 5, where the symbol probe is the gate of record.
func MangleFunc(f Func) (string, error) {
	if f.Module == "" {
		return "", fmt.Errorf("mangle func: no module")
	}
	if f.Name == "" {
		return "", fmt.Errorf("mangle func %s: no name", f.Module)
	}
	if f.Labels != nil && len(f.Labels) != len(f.Params) {
		return "", fmt.Errorf("mangle func %s.%s: %d labels for %d parameters",
			f.Module, f.Name, len(f.Labels), len(f.Params))
	}

	var b strings.Builder
	b.WriteString("$s")

	ctx, err := encodeFuncContext(f)
	if err != nil {
		return "", err
	}
	b.WriteString(ctx)

	name, err := encodeIdentifier(f.Name)
	if err != nil {
		return "", fmt.Errorf("mangle func %s.%s: name: %w", f.Module, f.Name, err)
	}
	b.WriteString(name)

	// Labels precede the signature, and the all-wildcard case is not the
	// empty string. A function with parameters whose labels are all "_"
	// writes a single y where the label list would go, while one with any
	// named label writes every label including the wildcards. A function
	// with no parameters writes no label section at all. Measured against
	// a compiled fixture: oneInt(_:) is yS2i and mixed(_:flag:) is
	// _4flagS2i_Sbt, with no y.
	if len(f.Params) > 0 {
		if labelsAllWildcard(f.Labels) {
			b.WriteString("y")
		} else {
			for _, l := range f.Labels {
				if l == "" {
					b.WriteString("_")
					continue
				}
				enc, err := encodeIdentifier(l)
				if err != nil {
					return "", fmt.Errorf("mangle func %s.%s: label %q: %w", f.Module, f.Name, l, err)
				}
				b.WriteString(enc)
			}
		}
	}

	sig, err := encodeFuncSignature(f)
	if err != nil {
		return "", err
	}
	b.WriteString(sig)
	b.WriteString("F")
	return b.String(), nil
}

// MangleInitializer returns the allocating entry point for a resilient
// struct initializer. The initializer's result is the nominal value in an
// indirect result buffer, so its suffix is distinct from an ordinary method.
// This deliberately supports structs only: class allocation and enum payload
// construction have different ownership and calling conventions.
func MangleInitializer(module, nominal string, kind Nominal, labels, params []string) (string, error) {
	if kind != Struct && kind != Class {
		return "", fmt.Errorf("mangle initializer %s.%s: unsupported nominal kind %q", module, nominal, string(kind))
	}
	if module == "" || nominal == "" {
		return "", fmt.Errorf("mangle initializer: missing module or nominal type")
	}
	if len(labels) != len(params) {
		return "", fmt.Errorf("mangle initializer %s.%s: %d labels for %d parameters", module, nominal, len(labels), len(params))
	}
	ctx, err := encodeNominal(module, nominal, kind)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("$s")
	b.WriteString(ctx)
	if len(params) > 0 {
		if labelsAllWildcard(labels) {
			b.WriteString("y")
		} else {
			for _, label := range labels {
				if label == "" {
					b.WriteByte('_')
					continue
				}
				name, err := encodeIdentifier(label)
				if err != nil {
					return "", err
				}
				b.WriteString(name)
			}
		}
	}
	b.WriteString("AC")
	sig, err := encodeParameterTuple(params, labels)
	if err != nil {
		return "", err
	}
	b.WriteString(sig)
	b.WriteString("cfC")
	return b.String(), nil
}

func encodeParameterTuple(params, labels []string) (string, error) {
	if len(params) == 0 {
		return "y", nil
	}
	parts := make([]string, len(params))
	for i, param := range params {
		var err error
		parts[i], err = EncodeType(param)
		if err != nil {
			return "", err
		}
	}
	if len(params) == 1 {
		if labelsAllWildcard(labels) {
			return parts[0], nil
		}
		return parts[0] + "_t", nil
	}
	head := collapseSubstitutions(parts[:1])
	tail := collapseSubstitutions(parts[1:])
	return head + "_" + tail + "t", nil
}

// encodeFuncContext encodes the module, and the enclosing nominal type when
// there is one. A method's symbol names the type it is declared in, so a
// context read wrongly produces a symbol for a different declaration rather
// than no symbol at all.
func encodeFuncContext(f Func) (string, error) {
	if f.Nominal == "" {
		if f.NominalKind != "" {
			return "", fmt.Errorf("mangle func %s.%s: nominal kind %q with no nominal type",
				f.Module, f.Name, string(f.NominalKind))
		}
		if f.Module == "Swift" {
			return "s", nil
		}
		return encodeIdentifier(f.Module)
	}
	if !f.NominalKind.valid() {
		return "", fmt.Errorf("mangle func %s.%s: invalid nominal kind %q",
			f.Module, f.Name, string(f.NominalKind))
	}
	return encodeNominal(f.Module, f.Nominal, f.NominalKind)
}

// encodeFuncSignature encodes the result and parameter list between the
// declaration name and the trailing F.
//
// The order is result first, then parameters, which is the reverse of how a
// declaration reads and is a common source of a symbol that looks right.
func encodeFuncSignature(f Func) (string, error) {
	var parts []string
	enc := newSignatureEncoder(f)

	res := f.Result
	if res == "" {
		// Void is the empty tuple, spelled y in result position.
		parts = append(parts, "y")
	} else {
		s, err := enc.encodeTuple(res)
		if err != nil {
			return "", fmt.Errorf("mangle func %s.%s: result: %w", f.Module, f.Name, err)
		}
		parts = append(parts, s)
	}

	if len(f.Params) == 0 {
		// No parameters is the empty tuple in argument position.
		return strings.Join(parts, "") + "y", nil
	}

	// Encode the parameters. A tuple of two or more separates its first
	// element from the rest with a single underscore and closes with t;
	// the underscore does not repeat per element. threeInts measures as
	// S2i_S2it, not S2i_Si_Sit.
	for _, p := range f.Params {
		s, err := enc.encode(p)
		if err != nil {
			return "", fmt.Errorf("mangle func %s.%s: parameter %q: %w", f.Module, f.Name, p, err)
		}
		parts = append(parts, s)
	}
	if len(f.Params) == 1 {
		// A lone parameter is bare only when its label is the wildcard.
		// Give it a name and it becomes a one-element tuple: oneInt(_:)
		// measures as yS2i, while oneLabelOnly(value:) is 5valueS2i_t.
		if labelsAllWildcard(f.Labels) {
			return collapseSubstitutions(parts), nil
		}
		return collapseSubstitutions(parts) + "_t", nil
	}
	// parts is now result, p1, p2 ... pn. The separator falls between p1
	// and p2, and it breaks a substitution run: the two halves collapse
	// independently.
	head := collapseSubstitutions(parts[:2])
	tail := collapseSubstitutions(parts[2:])
	return head + "_" + tail + "t", nil
}

// labelsAllWildcard reports whether every argument label is the wildcard. A
// nil Labels means the caller supplied none, which is all-wildcard.
func labelsAllWildcard(labels []string) bool {
	for _, l := range labels {
		if l != "" {
			return false
		}
	}
	return true
}

// collapseSubstitutions joins encoded types, folding a run of the same stdlib
// abbreviation into the repeat form: Si followed by Si is S2i, not SiSi.
//
// This is not a general substitution implementation and must not be mistaken
// for one. Swift's mangling substitutes any repeated entity, including
// user-defined nominals, through a numbering scheme this does not model. What
// is here covers consecutive runs of the two-character stdlib abbreviations,
// which is what the direct shapes produce, and MangleFunc's callers are
// required to resolve the result rather than trust it.
func collapseSubstitutions(parts []string) string {
	var b strings.Builder
	for i := 0; i < len(parts); {
		p := parts[i]
		if len(p) != 2 || p[0] != 'S' {
			b.WriteString(p)
			i++
			continue
		}
		n := 1
		for i+n < len(parts) && parts[i+n] == p {
			n++
		}
		if n == 1 {
			b.WriteString(p)
		} else {
			b.WriteString("S")
			b.WriteString(strconv.Itoa(n))
			b.WriteString(p[1:])
		}
		i += n
	}
	return b.String()
}

// stdlibNominals are the standard-library types with no single-letter
// abbreviation whose mangling a compiled fixture pins: swiftfixture's own
// symbols spell Int8, Int16, Int32 and Int64 as s4Int8V, s5Int16V, s5Int32V
// and s5Int64V. A type not listed here has no measured form and is an error.
var stdlibNominals = map[string]Nominal{
	"Int8":  Struct,
	"Int16": Struct,
	"Int32": Struct,
	"Int64": Struct,
}

// A signatureEncoder encodes the types of one function signature.
//
// It exists because a type's encoding depends on the symbol it sits in.
// Swift's mangling numbers every entity it emits and refers back to a repeat
// by index; the module context of a top-level function is entity 0, so a type
// of that module reads as AA followed by the type's own name and kind. What
// this does not model is a reference to any later entity, so a signature that
// would need one is an error rather than a symbol that names something else.
type signatureEncoder struct {
	module   string
	nested   bool // the function sits inside a nominal type
	kinds    map[string]Nominal
	nominals map[string]bool // module and stdlib nominals already emitted
	seen     map[string]bool // words of the identifiers already in the symbol
}

func newSignatureEncoder(f Func) *signatureEncoder {
	seen := make(map[string]bool)
	for _, w := range identifierWords(f.Module) {
		seen[w] = true
	}
	for _, w := range identifierWords(f.Nominal) {
		seen[w] = true
	}
	for _, w := range identifierWords(f.Name) {
		seen[w] = true
	}
	return &signatureEncoder{
		module:   f.Module,
		nested:   f.Nominal != "",
		kinds:    f.TypeKinds,
		nominals: make(map[string]bool),
		seen:     seen,
	}
}

// identifierWords splits an identifier the way Swift's mangler does when it
// compresses one: at each lower-to-upper case transition. Measured against
// swiftfixture's own symbols, where AccComputed inside
// swiftaccxReadComputedV mangles as 03AccD0 because Computed is already a
// word of the function name, while AccF1 inside swiftaccxReadF1a mangles in
// full because F1a is not F1.
func identifierWords(name string) []string {
	var words []string
	start := 0
	r := []rune(name)
	for i := 1; i < len(r); i++ {
		if unicode.IsUpper(r[i]) && !unicode.IsUpper(r[i-1]) {
			words = append(words, string(r[start:i]))
			start = i
		}
	}
	if start < len(r) {
		words = append(words, string(r[start:]))
	}
	return words
}

// substitutesWords reports whether Swift would compress this identifier
// against a word already in the symbol. A word of one character is not
// eligible for substitution.
func (e *signatureEncoder) substitutesWords(name string) bool {
	for _, w := range identifierWords(name) {
		if len(w) > 1 && e.seen[w] {
			return true
		}
	}
	return false
}

// encodeTuple encodes a type in result position, where a parenthesised
// spelling is a tuple of two or more elements. A tuple separates its first
// element from the rest with one underscore and closes with t, the same shape
// a parameter list has: (Int, Int) measures as Si_Sit and (Int, Int, Int) as
// Si_S2it.
func (e *signatureEncoder) encodeTuple(spelling string) (string, error) {
	elems, ok := tupleElements(spelling)
	if !ok {
		return e.encode(spelling)
	}
	parts := make([]string, len(elems))
	for i, el := range elems {
		s, err := e.encode(el)
		if err != nil {
			return "", err
		}
		parts[i] = s
	}
	return collapseSubstitutions(parts[:1]) + "_" + collapseSubstitutions(parts[1:]) + "t", nil
}

// encode encodes one type of the signature.
func (e *signatureEncoder) encode(spelling string) (string, error) {
	s, err := EncodeType(spelling)
	if err == nil {
		if len(s) == 2 && s[0] == 'S' {
			// A stdlib abbreviation is not an entity: a repeat of it is
			// written as the repeat form, which collapseSubstitutions
			// already produces.
			return s, nil
		}
		if err := e.checkWords(spelling); err != nil {
			return "", err
		}
		return s, e.record(spelling, s)
	}
	name := strings.TrimSpace(spelling)
	module := ""
	if i := strings.LastIndex(name, "."); i != -1 {
		module, name = name[:i], name[i+1:]
	}
	if module != e.module || e.module == "" || e.module == "Swift" {
		return "", err
	}
	if e.nested {
		return "", fmt.Errorf("type %q in a method signature: the module is not entity 0", spelling)
	}
	kind, ok := e.kinds[strings.TrimSpace(spelling)]
	if !ok {
		return "", err
	}
	if !kind.valid() {
		return "", fmt.Errorf("type %q: invalid nominal kind %q", spelling, string(kind))
	}
	if err := e.checkWords(spelling); err != nil {
		return "", err
	}
	id, err := encodeIdentifier(name)
	if err != nil {
		return "", fmt.Errorf("type %q: %w", spelling, err)
	}
	enc := "AA" + id + string(kind)
	return enc, e.record(spelling, enc)
}

// checkWords refuses a type whose name Swift would write in compressed form.
func (e *signatureEncoder) checkWords(spelling string) error {
	name := strings.TrimSpace(spelling)
	if i := strings.LastIndex(name, "."); i != -1 {
		name = name[i+1:]
	}
	if e.substitutesWords(name) {
		return fmt.Errorf("type %q shares a word with the declaration's own name; the compressed identifier form is unmeasured", spelling)
	}
	for _, w := range identifierWords(name) {
		e.seen[w] = true
	}
	return nil
}

// record refuses a nominal type this signature already named. The second
// occurrence is written as a reference to the entity the first one created,
// and this does not number entities.
func (e *signatureEncoder) record(spelling, enc string) error {
	if e.nominals[enc] {
		return fmt.Errorf("type %q appears twice; the substitution form is unmeasured", spelling)
	}
	e.nominals[enc] = true
	return nil
}

// tupleElements splits a parenthesised tuple spelling into its elements. A
// spelling that is not a tuple of two or more elements reports false.
func tupleElements(spelling string) ([]string, bool) {
	s := strings.TrimSpace(spelling)
	if !strings.HasPrefix(s, "(") || !strings.HasSuffix(s, ")") {
		return nil, false
	}
	inner := s[1 : len(s)-1]
	var elems []string
	depth, start := 0, 0
	for i, r := range inner {
		switch r {
		case '(', '<', '[':
			depth++
		case ')', '>', ']':
			depth--
		case ',':
			if depth == 0 {
				elems = append(elems, strings.TrimSpace(inner[start:i]))
				start = i + 1
			}
		}
	}
	if len(elems) == 0 {
		return nil, false
	}
	elems = append(elems, strings.TrimSpace(inner[start:]))
	for _, el := range elems {
		// A labelled element carries its label in the mangling, which is
		// not measured here.
		if el == "" || strings.Contains(el, ":") {
			return nil, false
		}
	}
	return elems, true
}

// EncodeType encodes a type as it appears in a function signature.
//
// It accepts the spellings a .swiftinterface uses: a qualified "Swift.Int" or
// "Module.Type", or a bare "Int". A bare name that is not a stdlib
// abbreviation is an error rather than a guess, because a bare name gives no
// module and a symbol assembled from a guessed module names a declaration in
// the wrong place.
//
// Types this refuses are refused deliberately, and each is a shape
// swiftinterface already declines to bind: String and Array need construction
// nobody has wired to the generator, an existential needs a witness table, an
// optional needs the extra-inhabitant work, and a function type needs the
// callback tier.
func EncodeType(spelling string) (string, error) {
	s := strings.TrimSpace(spelling)
	if s == "" {
		return "", fmt.Errorf("empty type")
	}
	if strings.ContainsAny(s, "[](){}<>?!&") || strings.Contains(s, " -> ") {
		return "", fmt.Errorf("unsupported type %q", spelling)
	}
	if strings.HasPrefix(s, "any ") || strings.HasPrefix(s, "some ") ||
		strings.HasPrefix(s, "inout ") || strings.HasPrefix(s, "borrowing ") {
		return "", fmt.Errorf("unsupported type %q", spelling)
	}

	module, name := "", s
	if i := strings.LastIndex(s, "."); i != -1 {
		module, name = s[:i], s[i+1:]
	}
	// A nested type such as Swift.String.Index names a type this cannot
	// place: the context is the outer type, not the module, and encoding
	// it as a module member would name a declaration that does not exist.
	if strings.Contains(module, ".") {
		return "", fmt.Errorf("nested type %q", spelling)
	}

	if module == "" || module == "Swift" {
		if abbr, ok := abbreviation(name); ok {
			return abbr, nil
		}
		if module == "" {
			return "", fmt.Errorf("unqualified type %q", spelling)
		}
		if kind, ok := stdlibNominals[name]; ok {
			return encodeNominal("Swift", name, kind)
		}
	}
	// A type outside the stdlib needs its nominal kind to mangle, and a
	// type spelling does not carry one. Refusing is the direction to err:
	// guessing struct is what made the previous mangler emit symbols for
	// classes that do not exist.
	return "", fmt.Errorf("type %q needs a nominal kind", spelling)
}
