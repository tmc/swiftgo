package swiftmangle

import (
	"fmt"
	"strconv"
	"strings"
)

// A symbol assembles one mangled symbol.
//
// Swift's mangling is not a concatenation of independently encoded pieces.
// Two tables span the whole symbol and both are consulted by every component:
//
//   - The entity table. Every module, identifier, nominal declaration and
//     bound generic type the mangler writes is given the next index, and a
//     repeat is written as a back-reference to that index instead of being
//     written again. An encoder that does not keep this table cannot know
//     whether to write a type or a reference, which is why the earlier
//     encoder had to refuse any signature naming one type twice.
//
//   - The word table. Every word of every identifier is given the next index,
//     and an identifier that repeats a word already in the table writes a
//     letter naming that word instead of the letters of the word. This is why
//     AccF2 inside b2xTakeF2 is written 03AccD0 and not 5AccF2.
//
// Both tables are measured against the compiler, not derived from the
// specification: see docs/specs/g1m-canonical-mangling-2026-08-15.md and
// TestG1mSignaturesAgainstCompiler, which compares every shape here byte for
// byte with nm's export table.
type symbol struct {
	atoms []atom
	words []string
	subst map[string]int
	next  int
	kinds map[string]Nominal
	// generics maps a type parameter's name to its index at depth zero. A
	// type parameter is not an entity: the compiler writes x twice for
	// identity<T>(_: T) -> T rather than writing a back-reference, so these
	// take no entity index and are not in subst.
	generics map[string]int
}

// maxIndex is the number of entries either table can name. A back-reference
// and a word reference are both a single letter, so the twenty-seventh entry
// has no measured spelling: Swift writes a natural number there and that form
// is not measured here.
const maxIndex = 26

// An atom is one piece of the emitted symbol. The distinction matters because
// two adjacent pieces of the same kind fuse: SiSi is written S2i and two
// adjacent back-references share one A prefix.
type atom struct {
	kind  atomKind
	text  string
	index int
}

type atomKind int

const (
	// atomRaw is literal output that fuses with nothing.
	atomRaw atomKind = iota
	// atomStd is a two-character standard substitution such as Si.
	atomStd
	// atomRef is a back-reference to an entity table index.
	atomRef
)

func newSymbol(kinds map[string]Nominal) *symbol {
	s := &symbol{subst: make(map[string]int), kinds: make(map[string]Nominal, len(kinds))}
	for spelling, kind := range kinds {
		key := spelling
		if t, err := parseType(spelling); err == nil {
			key = t.String()
		}
		s.kinds[key] = kind
	}
	return s
}

// setGenericParams records the type parameters a generic signature declares at
// depth zero, in order.
func (s *symbol) setGenericParams(names []string) error {
	s.generics = make(map[string]int, len(names))
	for i, name := range names {
		if !plainIdentifier(name) {
			return fmt.Errorf("type parameter %q is not a plain identifier", name)
		}
		if _, dup := s.generics[name]; dup {
			return fmt.Errorf("type parameter %q declared twice", name)
		}
		s.generics[name] = i
	}
	return nil
}

// plainIdentifier reports whether name is a bare Swift identifier, which is
// what a type parameter is. A qualified name, a spelling with brackets and the
// pack spelling "each T" are not.
func plainIdentifier(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c == '_':
		case c >= '0' && c <= '9' && i > 0:
		default:
			return false
		}
	}
	return true
}

// genericParamRef is the mangling of a reference to the type parameter at
// index i of depth zero. Measured against the compiler: <A, B> writes A as x
// and B as q_, and <A, B, C> writes C as q0_.
func genericParamRef(i int) string {
	if i == 0 {
		return "x"
	}
	return "q" + mangleIndex(i-1)
}

// genericSignature is the signature suffix a declaration with n type
// parameters at depth zero carries, written after the argument tuple. One
// parameter has its own short form; measured, <A> is l and <A, B> is r0_l.
func genericSignature(n int) string {
	if n == 1 {
		return "l"
	}
	return "r" + mangleIndex(n-1) + "l"
}

// mangleIndex writes Swift's INDEX: zero is a bare underscore, and every other
// value is the decimal of one less followed by an underscore.
func mangleIndex(i int) string {
	if i == 0 {
		return "_"
	}
	return strconv.Itoa(i-1) + "_"
}

func (s *symbol) raw(text string) { s.atoms = append(s.atoms, atom{kind: atomRaw, text: text}) }

func (s *symbol) std(abbr string) { s.atoms = append(s.atoms, atom{kind: atomStd, text: abbr}) }

// define gives key the next entity index.
func (s *symbol) define(key string) int {
	i := s.next
	s.next++
	s.subst[key] = i
	return i
}

// appendRef writes a back-reference to an entity index.
func (s *symbol) appendRef(i int) error {
	if i >= maxIndex {
		return fmt.Errorf("back-reference to entity %d: the letter form names at most %d entities and the natural-number form is unmeasured", i, maxIndex)
	}
	s.atoms = append(s.atoms, atom{kind: atomRef, index: i})
	return nil
}

// build renders the whole symbol, prefix and all.
func (s *symbol) build() string { return "$s" + s.body() }

// body renders the atoms, fusing adjacent runs, with no symbol prefix. A
// mangled type name -- what the runtime's metadata lookup takes -- is a body
// without a prefix, and so is the nominal part a metadata symbol puts its own
// suffix on.
func (s *symbol) body() string {
	var b strings.Builder
	for i := 0; i < len(s.atoms); {
		a := s.atoms[i]
		switch a.kind {
		case atomRaw:
			b.WriteString(a.text)
			i++
		case atomStd:
			n := 1
			for i+n < len(s.atoms) && s.atoms[i+n].kind == atomStd && s.atoms[i+n].text == a.text {
				n++
			}
			if n == 1 {
				b.WriteString(a.text)
			} else {
				b.WriteString("S")
				b.WriteString(strconv.Itoa(n))
				b.WriteString(a.text[1:])
			}
			i += n
		case atomRef:
			j := i
			for j < len(s.atoms) && s.atoms[j].kind == atomRef {
				j++
			}
			b.WriteString(refRun(s.atoms[i:j]))
			i = j
		}
	}
	return b.String()
}

// refRun writes a run of adjacent back-references. The run opens with one A,
// each entry that repeats carries its repeat count, and the last entry's
// letter is upper case because that is what ends the run. Measured:
// A2dA is entity 3 twice then entity 0.
func refRun(refs []atom) string {
	var b strings.Builder
	b.WriteString("A")
	for i := 0; i < len(refs); {
		n := 1
		for i+n < len(refs) && refs[i+n].index == refs[i].index {
			n++
		}
		if n > 1 {
			b.WriteString(strconv.Itoa(n))
		}
		if i+n == len(refs) {
			b.WriteByte(byte('A' + refs[i].index))
		} else {
			b.WriteByte(byte('a' + refs[i].index))
		}
		i += n
	}
	return b.String()
}

// appendModule writes a module context. The Swift module is a standard
// substitution and takes no entity index; any other module takes one, and a
// second mention of it is a back-reference.
func (s *symbol) appendModule(name string) error {
	if name == "" {
		return fmt.Errorf("empty module")
	}
	if name == "Swift" {
		s.raw("s")
		return nil
	}
	if i, ok := s.subst["mod:"+name]; ok {
		return s.appendRef(i)
	}
	if err := s.appendIdentifier(name); err != nil {
		return err
	}
	// The identifier just written is the module entity; naming it under
	// both keys keeps a later module mention and a later identifier of the
	// same spelling on the same index.
	s.subst["mod:"+name] = s.subst["id:"+name]
	return nil
}

// appendIdentifier writes an identifier, as a back-reference if the whole
// spelling has been written before and in word-compressed form otherwise.
func (s *symbol) appendIdentifier(name string) error {
	if name == "" {
		return fmt.Errorf("empty identifier")
	}
	if i, ok := s.subst["id:"+name]; ok {
		return s.appendRef(i)
	}
	if needsPunycode(name) {
		enc, err := punycodeIdentifier(name)
		if err != nil {
			return err
		}
		s.raw(enc)
		s.define("id:" + name)
		return nil
	}
	s.raw(s.compressIdentifier(name))
	s.define("id:" + name)
	return nil
}

// compressIdentifier writes an identifier, replacing each word already in the
// word table with a letter naming it and recording the words that are new.
//
// The compressed form opens with 0, then alternates runs of word letters with
// length-prefixed literal text. Every letter but the last is lower case; the
// last is upper case, which is what tells the demangler the letters have run
// out. A compressed form whose last element is a letter closes with a zero
// length. Measured: fooBarFooBarFoo is 09fooBarFoocD0 and AccF2 inside
// b2xTakeF2 is 03AccD0.
func (s *symbol) compressIdentifier(name string) string {
	type event struct {
		word  int
		lit   string
		isSub bool
	}
	var events []event
	last := 0
	for _, span := range splitWords(name) {
		text := name[span[0]:span[1]]
		if i, ok := s.wordIndex(text); ok {
			events = append(events, event{lit: name[last:span[0]]}, event{word: i, isSub: true})
			last = span[1]
			continue
		}
		s.recordWord(text)
	}
	if len(events) == 0 {
		return strconv.Itoa(len(name)) + name
	}
	events = append(events, event{lit: name[last:]})

	lastSub := 0
	for i, e := range events {
		if e.isSub {
			lastSub = i
		}
	}
	var b strings.Builder
	b.WriteString("0")
	for i, e := range events {
		if e.isSub {
			if i == lastSub {
				b.WriteByte(byte('A' + e.word))
			} else {
				b.WriteByte(byte('a' + e.word))
			}
			continue
		}
		if e.lit != "" {
			b.WriteString(strconv.Itoa(len(e.lit)))
			b.WriteString(e.lit)
		}
	}
	if events[len(events)-1].lit == "" {
		b.WriteString("0")
	}
	return b.String()
}

func (s *symbol) wordIndex(word string) (int, bool) {
	for i, w := range s.words {
		if w == word {
			return i, i < maxIndex
		}
	}
	return 0, false
}

// recordWord adds a word to the word table. A word of one character is never
// recorded -- measured: the x of xRedGreenRedGreenRed is written out while Red
// and Green are compressed -- and the table stops at the last index a letter
// can name.
func (s *symbol) recordWord(word string) {
	if len(word) < 2 || len(s.words) >= maxIndex {
		return
	}
	if _, ok := s.wordIndex(word); ok {
		return
	}
	s.words = append(s.words, word)
}

// splitWords returns the spans of the words of an identifier. A word starts at
// a character that is neither a digit nor an underscore and ends at an
// underscore or at an upper-case character following a lower-case one.
// Measured: b2xTakeF2 is b2x, Take, F2, and ABCDef is one word.
func splitWords(name string) [][2]int {
	var spans [][2]int
	start := -1
	for i := 0; i <= len(name); i++ {
		if start >= 0 && (i == len(name) || isWordEnd(name[i], name[i-1])) {
			spans = append(spans, [2]int{start, i})
			start = -1
		}
		if start < 0 && i < len(name) && isWordStart(name[i]) {
			start = i
		}
	}
	return spans
}

func isWordStart(c byte) bool { return !(c >= '0' && c <= '9') && c != '_' }

func isWordEnd(c, prev byte) bool {
	if c == '_' {
		return true
	}
	return !isUpper(prev) && isUpper(c)
}

func isUpper(c byte) bool { return c >= 'A' && c <= 'Z' }

// A stype is a parsed type spelling. A tuple has no name and holds its
// elements; every other type has a module and a name and, when it is a bound
// generic, its arguments.
type stype struct {
	module string
	// nest holds the names of the types this one is nested in, outermost
	// first. CoreAIRuntime.NDArray.RawView has module CoreAIRuntime, nest
	// ["NDArray"] and name RawView. A nested type's mangled context is the
	// enclosing declaration, not the module, so the enclosing type takes an
	// entity index of its own and a second mention of it is a
	// back-reference: measured, NDArray.RawView.init(unownedView:) writes
	// AeC07UnownedE0V, where e names the RawView entity and C the NDArray
	// one.
	nest  []string
	name  string
	args  []stype
	elems []stype
	// elemLabels are the tuple element labels, parallel to elems, or nil
	// when no element is labelled. A label is written after its element's
	// type, not before it: measured, () -> (a: Int, b: Int) is Si1a_Si1bt.
	elemLabels []string
	// fn holds a function type: fn[0] is the result and the rest are the
	// parameters. Two thick forms are encodable, the nonescaping one and
	// the escaping one; see [symbol.appendFunctionType].
	fn []stype
	// escaping marks the escaping thick form, which the spelling writes
	// "@escaping (A) -> B" and the encoding writes c rather than XE.
	escaping bool
	// block marks an Objective-C block, which the spelling writes
	// "@convention(block) (A) -> B" and the encoding writes XB. It wins
	// over escaping: a block is one pointer whether or not the callee may
	// store it, and the two spellings mangle alike. Measured, one
	// declaration per row:
	//
	//	@escaping @convention(block) (Int) -> Int   S3iXB_SitF
	//	@convention(block) (Int) -> Int             S3iXB_SitF
	//	@escaping @convention(block) () -> Int      S2iyXBF
	//	@convention(block) () -> Int                S2iyXBF
	//	@escaping (Int) -> Int                      S3ic_SitF
	block bool
	// throws marks a throwing function type. The marker precedes the form
	// letter. Measured on cfx.Model, one declaration per row:
	//
	//	(Ctx) throws -> KB?              ...VKXE
	//	@escaping (Ctx) throws -> KB?    ...VKc
	//	((Ctx) throws -> KB?)?           ...VKcSg
	//	@escaping (Ctx) -> KB?           ...Vc
	throws bool
	// existential marks a value of protocol type, which the spelling
	// writes "any Module.P". module and name are the protocol's; the
	// encoding is the protocol declaration followed by _p.
	existential bool
}

func (t stype) String() string {
	if t.existential {
		return "any " + t.module + "." + t.name
	}
	if len(t.fn) > 0 {
		parts := make([]string, 0, len(t.fn)-1)
		for _, p := range t.fn[1:] {
			parts = append(parts, p.String())
		}
		s := "(" + strings.Join(parts, ",") + ")"
		if t.throws {
			s += " throws"
		}
		s += "->" + t.fn[0].String()
		if t.block {
			// The convention is part of the type's identity, so a block
			// and a thick closure of the same shape take separate
			// entity indices rather than one back-referencing the other.
			s = "@convention(block) " + s
		}
		return s
	}
	if t.name == "" {
		parts := make([]string, len(t.elems))
		for i, e := range t.elems {
			parts[i] = e.String()
			if i < len(t.elemLabels) && t.elemLabels[i] != "" {
				parts[i] = t.elemLabels[i] + ":" + parts[i]
			}
		}
		return "(" + strings.Join(parts, ",") + ")"
	}
	base := t.name
	if len(t.nest) > 0 {
		base = strings.Join(t.nest, ".") + "." + base
	}
	if t.module != "" {
		base = t.module + "." + base
	}
	if len(t.args) == 0 {
		return base
	}
	parts := make([]string, len(t.args))
	for i, a := range t.args {
		parts[i] = a.String()
	}
	return base + "<" + strings.Join(parts, ",") + ">"
}

// parent returns the type this one is nested in, and whether there is one.
func (t stype) parent() (stype, bool) {
	if len(t.nest) == 0 {
		return stype{}, false
	}
	return stype{module: t.module, nest: t.nest[:len(t.nest)-1], name: t.nest[len(t.nest)-1]}, true
}

// nominalType parses a receiver spelling, which may name a nested type as
// "Outer.Inner", into the type it denotes in module.
func nominalType(module, nominal string) (stype, error) {
	parts := strings.Split(nominal, ".")
	for _, p := range parts {
		if p == "" {
			return stype{}, fmt.Errorf("nominal type %q", nominal)
		}
	}
	return stype{module: module, nest: parts[:len(parts)-1], name: parts[len(parts)-1]}, nil
}

// foreignAliases are the typealiases of other modules that an SDK interface
// spells by their alias name. A typealias has no mangling of its own: the
// symbol carries the underlying type, and a spelling left unresolved names a
// nominal that does not exist. Each entry is pinned to a shipped symbol in
// TestForeignAliasAgainstSDK: Foundation.TimeInterval is Swift.Double
// ($s8CreateML10MLProgressV11elapsedTimeSdvg) and CoreFoundation.CGFloat is
// the CoreGraphics struct ($s9PencilKit12InkSmoothingV6radius12CoreGraphics7CGFloatVvg),
// whatever module the interface qualifies it with.
var foreignAliases = map[string]string{
	"Foundation.TimeInterval": "Swift.Double",
	"CoreFoundation.CGFloat":  "CoreGraphics.CGFloat",
}

// foreignNominals are the nominal kinds of types outside the standard library
// and outside the module being mangled that this package knows without being
// told: each is what a shipped symbol says it is, and a caller's TypeKinds
// still wins when it names the same type.
var foreignNominals = map[string]Nominal{
	"CoreGraphics.CGFloat": Struct,
}

// simdWidths are the SIMD vector types whose mangling a compiled fixture
// pins. Each is a struct of the Swift module generic over its scalar, so
// SIMD4<Float> is s5SIMD4V y Sf G.
var simdWidths = map[string]bool{
	"SIMD2": true, "SIMD3": true, "SIMD4": true,
	"SIMD8": true, "SIMD16": true, "SIMD32": true, "SIMD64": true,
}

// stdlibGenerics are the standard-library generic types with an abbreviation
// for the unbound type, and the number of arguments each takes.
var stdlibGenerics = map[string]struct {
	abbr  string
	arity int
}{
	"Array":      {"Sa", 1},
	"Dictionary": {"SD", 2},
	"Set":        {"Sh", 1},
}

// bareStdlib reports whether an unqualified name is a Swift type this package
// can place in the Swift module. A bare name that is not one of these gives no
// module, and a symbol assembled from a guessed module names a declaration in
// the wrong place.
func bareStdlib(name string) bool {
	if _, ok := abbreviation(name); ok {
		return true
	}
	if _, ok := stdlibNominals[name]; ok {
		return true
	}
	if _, ok := stdlibGenerics[name]; ok {
		return true
	}
	return simdWidths[name] || name == "Optional"
}

// parseFunctionType parses "(A) -> B". Only a parenthesised parameter list at
// the top level is accepted: a spelling with an arrow anywhere else is some
// other shape, and guessing at it assembles a symbol for a declaration that
// does not exist.
func parseFunctionType(s string) (stype, error) {
	escaping, block := false, false
	// The two attributes are independent and the interface prints them in
	// this order, but neither is required and a loop reads them in either.
	for {
		trimmed := s
		if rest, ok := strings.CutPrefix(trimmed, "@escaping "); ok {
			escaping, trimmed = true, strings.TrimSpace(rest)
		}
		if rest, ok := strings.CutPrefix(trimmed, "@convention(block) "); ok {
			block, trimmed = true, strings.TrimSpace(rest)
		}
		if trimmed == s {
			break
		}
		s = trimmed
	}
	if strings.Count(s, "->") != 1 {
		// A function that takes or returns another function. The
		// encoding nests, but which nesting swiftc writes is not
		// measured, and a symbol assembled from a guess names nothing.
		return stype{}, fmt.Errorf("function type %q", s)
	}
	i := strings.Index(s, "->")
	params, result := strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+2:])
	throws := false
	if rest, ok := strings.CutSuffix(params, "throws"); ok {
		throws, params = true, strings.TrimSpace(rest)
	}
	if !strings.HasPrefix(params, "(") || !strings.HasSuffix(params, ")") {
		return stype{}, fmt.Errorf("function type %q", s)
	}
	var inner []string
	if body := strings.TrimSpace(params[1 : len(params)-1]); body != "" {
		var err error
		inner, err = splitTop(body, ',')
		if err != nil {
			return stype{}, err
		}
	}
	// One parameter is what C1a measured for the nonescaping form and C2c
	// for the escaping one; the escaping form also admits none, which is
	// the () -> Int shape C2c lends. Anything else is unmeasured.
	if len(inner) > 1 {
		return stype{}, fmt.Errorf("function type %q takes %d parameters; only one is measured", s, len(inner))
	}
	res, err := parseType(result)
	if err != nil {
		return stype{}, err
	}
	fn := []stype{res}
	if len(inner) == 1 {
		arg, err := parseType(inner[0])
		if err != nil {
			return stype{}, err
		}
		fn = append(fn, arg)
	}
	if len(fn) == 1 && !escaping && !block {
		return stype{}, fmt.Errorf("function type %q takes no parameter; only the escaping form of that is measured", s)
	}
	return stype{fn: fn, escaping: escaping, block: block, throws: throws}, nil
}

// topLevelArrow returns the index of the function arrow at bracket depth zero,
// or -1. An arrow inside brackets belongs to a nested spelling: the arrow of
// "((A) throws -> B)?" is the optional's wrapped type, not this type's own.
func topLevelArrow(s string) int {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(', '<', '[':
			depth++
		case ')', '>', ']':
			depth--
		case '-':
			if depth == 0 && i+1 < len(s) && s[i+1] == '>' {
				return i
			}
		}
	}
	return -1
}

// cutLabel splits a tuple element spelling "label: Type" at a colon that is at
// bracket depth zero and preceded by a plain identifier. A dictionary's colon
// is inside brackets and a qualified name has none, so neither is cut here.
func cutLabel(s string) (label, rest string, ok bool) {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '-':
			if i+1 < len(s) && s[i+1] == '>' {
				i++
			}
		case '(', '<', '[':
			depth++
		case ')', '>', ']':
			depth--
		case ':':
			if depth != 0 {
				continue
			}
			label = strings.TrimSpace(s[:i])
			rest = strings.TrimSpace(s[i+1:])
			if !plainIdentifier(label) || rest == "" {
				return "", "", false
			}
			return label, rest, true
		}
	}
	return "", "", false
}

// parseType parses a type spelling as a .swiftinterface writes it. Sugar is
// desugared here so that the encoder sees one shape: T? is Swift.Optional<T>,
// [T] is Swift.Array<T> and [K : V] is Swift.Dictionary<K, V>.
func parseType(spelling string) (stype, error) {
	s := strings.TrimSpace(spelling)
	if s == "" {
		return stype{}, fmt.Errorf("empty type")
	}
	if topLevelArrow(s) >= 0 {
		return parseFunctionType(s)
	}
	if strings.HasPrefix(s, "@escaping ") {
		// @escaping without an arrow is not a function type at all.
		return stype{}, fmt.Errorf("unsupported type %q", spelling)
	}
	if proto, ok := strings.CutPrefix(s, "any "); ok {
		return parseExistential(spelling, proto)
	}
	for _, p := range []string{"some ", "inout ", "borrowing ", "consuming ", "__owned ", "__shared ", "@"} {
		if strings.HasPrefix(s, p) {
			return stype{}, fmt.Errorf("unsupported type %q", spelling)
		}
	}
	if strings.ContainsAny(s, "!&{}") {
		return stype{}, fmt.Errorf("unsupported type %q", spelling)
	}
	if strings.HasSuffix(s, "?") {
		inner, err := parseType(s[:len(s)-1])
		if err != nil {
			return stype{}, err
		}
		if len(inner.fn) > 0 {
			// An optional function type is escaping whether or not
			// the spelling says so: a value of it outlives the
			// call. Measured, c(f: ((Ctx) throws -> KB?)?) is
			// $s3cfx5ModelV1c1fSiAA13KernelBindingVSgAA0C17ResolutionContextVKcSg_tKF,
			// KcSg and not KXESg.
			inner.escaping = true
		}
		return stype{module: "Swift", name: "Optional", args: []stype{inner}}, nil
	}
	if strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")") {
		parts, err := splitTop(s[1:len(s)-1], ',')
		if err != nil {
			return stype{}, err
		}
		if len(parts) == 1 {
			// A parenthesised function type, which is how an
			// optional one is spelled. A single parenthesised
			// element of any other shape is not a tuple in Swift
			// and has no measured encoding.
			if topLevelArrow(parts[0]) >= 0 {
				return parseType(parts[0])
			}
			return stype{}, fmt.Errorf("parenthesised type %q", spelling)
		}
		elems := make([]stype, len(parts))
		labels := make([]string, len(parts))
		labelled := false
		for i, p := range parts {
			if label, rest, ok := cutLabel(p); ok {
				labels[i], p, labelled = label, rest, true
			}
			e, err := parseType(p)
			if err != nil {
				return stype{}, err
			}
			elems[i] = e
		}
		if !labelled {
			labels = nil
		}
		return stype{elems: elems, elemLabels: labels}, nil
	}
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		parts, err := splitTop(s[1:len(s)-1], ':')
		if err != nil {
			return stype{}, err
		}
		switch len(parts) {
		case 1:
			el, err := parseType(parts[0])
			if err != nil {
				return stype{}, err
			}
			return stype{module: "Swift", name: "Array", args: []stype{el}}, nil
		case 2:
			k, err := parseType(parts[0])
			if err != nil {
				return stype{}, err
			}
			v, err := parseType(parts[1])
			if err != nil {
				return stype{}, err
			}
			return stype{module: "Swift", name: "Dictionary", args: []stype{k, v}}, nil
		}
		return stype{}, fmt.Errorf("unsupported type %q", spelling)
	}
	if strings.HasSuffix(s, ">") {
		i := strings.Index(s, "<")
		if i <= 0 {
			return stype{}, fmt.Errorf("unsupported type %q", spelling)
		}
		base, err := parseType(s[:i])
		if err != nil {
			return stype{}, err
		}
		parts, err := splitTop(s[i+1:len(s)-1], ',')
		if err != nil {
			return stype{}, err
		}
		args := make([]stype, len(parts))
		for j, p := range parts {
			a, err := parseType(p)
			if err != nil {
				return stype{}, err
			}
			args[j] = a
		}
		base.args = args
		return base, nil
	}

	if underlying, ok := foreignAliases[s]; ok {
		return parseType(underlying)
	}
	parts := strings.Split(s, ".")
	module, nest, name := "", parts[:len(parts)-1], parts[len(parts)-1]
	if len(nest) > 0 {
		module, nest = nest[0], nest[1:]
	}
	if module == "Swift" && len(nest) > 0 {
		// Swift.String.Index and its kin are nested in a type written
		// with a standard substitution, a context nothing here has
		// measured.
		return stype{}, fmt.Errorf("nested type %q", spelling)
	}
	if module == "" {
		if !bareStdlib(name) {
			return stype{}, fmt.Errorf("unqualified type %q", spelling)
		}
		module = "Swift"
	}
	return stype{module: module, nest: nest, name: name}, nil
}

// parseExistential parses "any Module.P". Only the single-protocol form of a
// module's own protocol is encodable here.
//
// A composition carries one protocol declaration per member and the order they
// are written in the symbol is unmeasured, so "any A & B" is refused rather
// than assembled. A protocol of the standard library is refused too: Error and
// the other abbreviated protocols have standard substitutions whose existential
// form nothing here has measured against the compiler.
func parseExistential(spelling, proto string) (stype, error) {
	p := strings.TrimSpace(proto)
	if strings.Contains(p, "&") {
		return stype{}, fmt.Errorf("unsupported type %q", spelling)
	}
	i := strings.LastIndex(p, ".")
	if i <= 0 || i == len(p)-1 {
		return stype{}, fmt.Errorf("unsupported type %q", spelling)
	}
	module, name := p[:i], p[i+1:]
	if module == "Swift" || strings.Contains(module, ".") || strings.ContainsAny(p, "<>[]()?!") {
		return stype{}, fmt.Errorf("unsupported type %q", spelling)
	}
	return stype{module: module, name: name, existential: true}, nil
}

// splitTop splits at sep, ignoring separators inside brackets. The function
// arrow's > is not a bracket: without that exception "(A) throws -> B" counts
// as unbalanced and every spelling holding a function type is refused.
func splitTop(s string, sep rune) ([]string, error) {
	var parts []string
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		switch c := rune(s[i]); {
		case c == '-' && i+1 < len(s) && s[i+1] == '>':
			i++
		case c == '(' || c == '<' || c == '[':
			depth++
		case c == ')' || c == '>' || c == ']':
			depth--
			if depth < 0 {
				return nil, fmt.Errorf("unbalanced brackets in %q", s)
			}
		case c == sep:
			if depth == 0 {
				parts = append(parts, strings.TrimSpace(s[start:i]))
				start = i + len(string(sep))
			}
		}
	}
	if depth != 0 {
		return nil, fmt.Errorf("unbalanced brackets in %q", s)
	}
	parts = append(parts, strings.TrimSpace(s[start:]))
	for _, p := range parts {
		if p == "" {
			return nil, fmt.Errorf("empty element in %q", s)
		}
	}
	return parts, nil
}

// appendTypeSpelling writes one type of a signature.
//
// A spelling that names a type parameter in scope is written as that
// parameter. Only the whole spelling is looked up: a type parameter inside a
// bound generic, a tuple or a function type is a shape no golden pins, so it
// falls through to parseType and is refused there as an unqualified type.
func (s *symbol) appendTypeSpelling(spelling string) error {
	if i, ok := s.generics[strings.TrimSpace(spelling)]; ok {
		s.raw(genericParamRef(i))
		return nil
	}
	if inner, ok := strings.CutSuffix(strings.TrimSpace(spelling), ".Type"); ok {
		// A thick metatype is its instance type followed by m.
		// Measured: (_ t: T.Type) is xm. Only a type parameter's
		// metatype is written here; a concrete type's metatype is a
		// different runtime value and is unmeasured.
		i, ok := s.generics[strings.TrimSpace(inner)]
		if !ok {
			return fmt.Errorf("metatype %q: only a type parameter's metatype is measured", spelling)
		}
		s.raw(genericParamRef(i))
		s.raw("m")
		return nil
	}
	t, err := parseType(spelling)
	if err != nil {
		return err
	}
	return s.appendType(t)
}

// appendType writes a parsed type, as a back-reference if the whole type has
// been written before.
func (s *symbol) appendType(t stype) error {
	key := "ty:" + t.String()
	if i, ok := s.subst[key]; ok {
		return s.appendRef(i)
	}
	switch {
	case t.existential:
		return s.appendExistential(t)
	case len(t.fn) > 0:
		return s.appendFunctionType(t)
	case t.name == "":
		return s.appendTupleElements(t.elems, t.elemLabels)
	case len(t.args) > 0:
		return s.appendBoundGeneric(t, key)
	default:
		return s.appendNominalType(t, key)
	}
}

// appendTupleElements writes a tuple. A tuple takes no entity index of its
// own; a repeated tuple is written out again, which is what the compiler does.
//
// An element's label follows its type rather than preceding it, and the
// separator that follows the first element follows the label too. Measured, one
// declaration per row:
//
//	m2.r() -> (a: Int, b: Int)          $s2m21rSi1a_Si1btyF
//	m2.r3() -> (a: Int, Int, c: Int)    $s2m22r3Si1a_S2i1ctyF
//
// The second row also shows that an unlabelled element writes no placeholder,
// and that two adjacent standard substitutions still fuse across the boundary.
func (s *symbol) appendTupleElements(elems []stype, labels []string) error {
	for i, e := range elems {
		if err := s.appendType(e); err != nil {
			return err
		}
		if i < len(labels) && labels[i] != "" {
			if err := s.appendIdentifier(labels[i]); err != nil {
				return fmt.Errorf("tuple element label %q: %w", labels[i], err)
			}
		}
		if i == 0 {
			s.raw("_")
		}
	}
	s.raw("t")
	return nil
}

// appendFunctionType writes a thick function type: the result, then the
// parameter list, then the form.
//
// XE is the @noescape thick form and c is the escaping one; XB is an
// Objective-C block. A C-convention function is XC and is not written here,
// because it is not measured, and a symbol assembled with the wrong one names a
// declaration that does not exist. An empty parameter list is y, which the
// escaping thick form and the block form both reach:
// $s12swiftfixture27swiftclosurexEscapingNativeySiycSiycF spells its
// @escaping () -> Int parameter Siyc, and a @convention(block) () -> Int
// parameter is SiyXB.
//
// A block's form does not depend on escaping. Measured, one declaration per
// row: @escaping @convention(block) (Int) -> Int and the same spelling without
// @escaping both mangle S3iXB_SitF, and the two no-argument spellings both
// mangle S2iyXBF. A throwing block is refused rather than assembled: the
// marker's placement relative to XB is not measured, and a block cannot be
// spelled throws in Swift at all.
func (s *symbol) appendFunctionType(t stype) error {
	switch {
	case len(t.fn) == 2:
	case len(t.fn) == 1 && (t.escaping || t.block):
	default:
		return fmt.Errorf("unmeasured function type %q", t.String())
	}
	if t.block && t.throws {
		return fmt.Errorf("unmeasured function type %q: a throwing block's marker placement is not measured", t.String())
	}
	if err := s.appendType(t.fn[0]); err != nil {
		return err
	}
	if len(t.fn) == 1 {
		s.raw("y")
	} else if err := s.appendType(t.fn[1]); err != nil {
		return err
	}
	if t.block {
		s.raw("XB")
		return nil
	}
	if t.throws {
		// The throws marker precedes the form letter; see [stype.throws].
		s.raw("K")
	}
	if t.escaping {
		s.raw("c")
		return nil
	}
	s.raw("XE")
	return nil
}

func (s *symbol) appendNominalType(t stype, key string) error {
	if t.module == "Swift" && len(t.nest) == 0 {
		if t.name == "Void" {
			s.raw("y")
			return nil
		}
		if t.name == "AnyObject" {
			// AnyObject is a layout constraint, not a nominal
			// declaration: it takes no entity index and a second
			// mention writes it again. Measured,
			// anyObj(_ x: AnyObject?) -> AnyObject is
			// $s3nfx19TypeInferenceResultV6anyObjyyXlyXlSgF.
			s.raw("yXl")
			return nil
		}
	}
	return s.appendKnownNominal(t, key)
}

// appendKnownNominal writes a nominal after resolving its kind from the same
// sources in every context position. Standard-library abbreviations need no
// kind; other standard-library types use the built-in table; module types use
// the kinds read from the interface.
func (s *symbol) appendKnownNominal(t stype, key string) error {
	if t.module == "Swift" && len(t.nest) == 0 {
		if abbr, ok := abbreviation(t.name); ok {
			// A standard substitution takes no entity index: a repeat of
			// it is the S2i repeat form, not a back-reference.
			s.std(abbr)
			return nil
		}
		kind, ok := stdlibNominals[t.name]
		if !ok {
			return fmt.Errorf("unmeasured stdlib type %q", t.String())
		}
		return s.appendNominalDecl(t, kind, key)
	}
	kind, ok := s.kinds[t.String()]
	if !ok {
		kind, ok = foreignNominals[t.String()]
	}
	if !ok {
		return fmt.Errorf("type %q needs a nominal kind", t.String())
	}
	if !kind.valid() {
		return fmt.Errorf("type %q: invalid nominal kind %q", t.String(), string(kind))
	}
	return s.appendNominalDecl(t, kind, key)
}

// appendNominalDecl writes a nominal declaration and gives it an entity index.
// Its context is written first -- the module, or, for a nested type, the
// declaration of the type it is nested in -- so a context mentioned twice
// becomes a back-reference on its second appearance.
//
// A nested type's enclosing declaration is an entity of its own, which is why
// the enclosing type needs a nominal kind too and why the second mention of it
// is one letter. Measured, one declaration per row:
//
//	nfx.RawView2.init(unownedView: NDArray.UnownedView)
//	  $s3nfx8RawView2V11unownedViewAcA7NDArrayV07UnownedE0V_tcfC
//	nfx.TypeInferenceResult.nested(_: NDArray.RawView, w: Outer.Mid.Inner) -> NDArray.UnownedView
//	  $s3nfx19TypeInferenceResultV6nested_1wAA7NDArrayV11UnownedViewVAG03RawH0V_AA5OuterV3MidV5InnerVtF
//
// The second row shows both halves: three levels write three declarations in
// order, and the second mention of NDArray is AG, the entity index the first
// mention took.
func (s *symbol) appendNominalDecl(t stype, kind Nominal, key string) error {
	if i, ok := s.subst[key]; ok {
		return s.appendRef(i)
	}
	if parent, ok := t.parent(); ok {
		if err := s.appendKnownNominal(parent, "ty:"+parent.String()); err != nil {
			return err
		}
	} else if err := s.appendModule(t.module); err != nil {
		return err
	}
	if err := s.appendIdentifier(t.name); err != nil {
		return err
	}
	s.raw(string(kind))
	s.define(key)
	return nil
}

// appendExistential writes a value of protocol type: the module, the protocol's
// name, then _p. A protocol reference carries no nominal-kind letter -- the _p
// is what says what it is.
//
// The composite takes no entity index. Its two halves are substituted
// separately, so a symbol naming the same protocol twice writes the module and
// the name as two back-references rather than one. Measured against the
// compiler: two(p: any ZSpec, q: any ZSpec) of zfx.ZHost is
//
//	$s3zfx5ZHostV3two1p1qSiAA5ZSpec_p_AaG_ptF
//
// where the second existential is AaG_p -- entity 0, the module, then entity 6,
// the name -- and not a single reference to a protocol entity. Giving the
// composite an index would both write the wrong text here and shift every entity
// defined after it.
func (s *symbol) appendExistential(t stype) error {
	if err := s.appendModule(t.module); err != nil {
		return err
	}
	if err := s.appendIdentifier(t.name); err != nil {
		return err
	}
	s.raw("_p")
	return nil
}

// appendReceiver writes the context of a member declaration: the type the
// member belongs to, followed by an extension-context component when the
// declaration mangles in a different module from the type.
//
// nominalModule is the module the type is declared in and declModule is the
// module the declaration itself mangles in. The two are usually the same. They
// come apart when a member is written in an extension declared elsewhere, and
// -- independently -- when @_originallyDefinedIn(module:) moves the
// declaration's mangling module; see [Func.Module].
//
// The component is not a property of being written in an extension, and an
// implementation that keys it on extension membership is wrong in both
// directions. An extension of a type in the same module mangles exactly as the
// type's own body does, and a retargeted extension of a type in the module it
// is retargeted to loses the component it would otherwise carry. Measured
// against the compiler, four shapes from one build (~/tmp/e1mangle/mfix.swift):
//
//	extension MHost, same module        $s4mfix5MHostV10sameModuleSiyF
//	extension MHost, moved to MMoved    $s4mfix5MHostV6MMovedE10movedLocalSiyF
//	extension UUID, from mfix           $s10Foundation4UUIDV4mfixE12foreignPlainSiyF
//	extension UUID, moved to Foundation $s10Foundation4UUIDV12foreignMovedSiyF
//
// The rule is a comparison of two modules, so the second and fourth rows --
// one keeping the component and the other dropping it, both under the same
// attribute -- fall out of the comparison rather than out of a special case
// for the attribute.
//
// A protocol is the one exception and it is not a special case either: the
// component is what tells a default implementation apart from the requirement
// it satisfies, so dropping it would collide with the requirement's own
// mangling. Measured: $s4mfix5PSpecPAAE5defltSiyF carries AAE, a reference to
// the protocol's own module, where the same-module struct carries nothing.
func (s *symbol) appendReceiver(nominalModule, nominal string, kind Nominal, declModule string) error {
	t, err := nominalType(nominalModule, nominal)
	if err != nil {
		return err
	}
	key := "ty:" + t.String()
	if kind == Protocol {
		key = "proto:" + t.String()
	}
	if err := s.appendNominalDecl(t, kind, key); err != nil {
		return err
	}
	if nominalModule == declModule && kind != Protocol {
		return nil
	}
	if err := s.appendModule(declModule); err != nil {
		return err
	}
	s.raw("E")
	return nil
}

func (s *symbol) appendBoundGeneric(t stype, key string) error {
	if t.module != "Swift" {
		return s.appendModuleBoundGeneric(t, key)
	}
	switch {
	case t.name == "Optional":
		if len(t.args) != 1 {
			return fmt.Errorf("unmeasured generic type %q", t.String())
		}
		// An optional is written as its wrapped type followed by Sg,
		// not as the general bound-generic form.
		if err := s.appendType(t.args[0]); err != nil {
			return err
		}
		s.raw("Sg")
		s.define(key)
		return nil
	case simdWidths[t.name]:
		if len(t.args) != 1 {
			return fmt.Errorf("unmeasured generic type %q", t.String())
		}
		if err := s.appendNominalDecl(stype{module: "Swift", name: t.name}, Struct, "ty:Swift."+t.name); err != nil {
			return err
		}
		return s.appendGenericArguments(t, key)
	}
	g, ok := stdlibGenerics[t.name]
	if !ok {
		return fmt.Errorf("unmeasured generic type %q", t.String())
	}
	if len(t.args) != g.arity {
		return fmt.Errorf("generic type %q takes %d arguments", t.String(), g.arity)
	}
	s.std(g.abbr)
	return s.appendGenericArguments(t, key)
}

// appendModuleBoundGeneric writes a generic type declared outside the standard
// library, bound to its arguments: the unbound declaration, then y, then one
// argument list per level of nesting, outermost first, separated by _, then G.
// A level that binds no arguments writes an empty list, so a generic type
// nested two levels inside non-generic ones writes two separators before its
// own arguments. Measured against Foundation.tbd, one declaration per row:
//
//	URL.ParseStrategy.host(_: ComponentParseStrategy<String>)
//	  $s10Foundation3URLV13ParseStrategyV4hostyA2E09ComponentcD0Oy__SSGF
//	URL.ParseStrategy.port(_: ComponentParseStrategy<Int>)
//	  $s10Foundation3URLV13ParseStrategyV4portyA2E09ComponentcD0Oy__SiGF
//
// The enclosing types are named without arguments, which is only right when
// they bind none; nest cannot spell an enclosing type's arguments, so a type
// nested in a generic one never reaches here with them.
func (s *symbol) appendModuleBoundGeneric(t stype, key string) error {
	unbound := stype{module: t.module, nest: t.nest, name: t.name}
	if err := s.appendKnownNominal(unbound, "ty:"+unbound.String()); err != nil {
		return err
	}
	return s.appendGenericArguments(t, key)
}

// appendGenericArguments writes the y ... G argument list and gives the bound
// type its entity index, which follows the indices its arguments took. Each
// enclosing type contributes an empty argument list ahead of the type's own;
// see [symbol.appendModuleBoundGeneric].
func (s *symbol) appendGenericArguments(t stype, key string) error {
	s.raw("y" + strings.Repeat("_", len(t.nest)))
	for _, a := range t.args {
		if err := s.appendType(a); err != nil {
			return err
		}
	}
	s.raw("G")
	s.define(key)
	return nil
}
