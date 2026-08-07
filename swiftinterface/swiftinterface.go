package swiftinterface

import (
	"bufio"
	"io"
	"os"
	"strings"
)

type DeclKind string

const (
	KindStruct DeclKind = "struct"
	KindClass  DeclKind = "class"
	KindEnum   DeclKind = "enum"
	KindFunc   DeclKind = "func"
	KindVar    DeclKind = "var"
	KindInit   DeclKind = "init"
)

type Verdict string

const (
	VerdictDirect             Verdict = "direct"
	VerdictStub               Verdict = "stub"
	VerdictNoSymbol           Verdict = "no-symbol"
	VerdictDispatchUnmeasured Verdict = "dispatch-unmeasured"
	VerdictWitnessDispatch    Verdict = "witness-dispatch"
	VerdictClassDispatch      Verdict = "class-dispatch"
	VerdictAccessorCoroutine  Verdict = "accessor-coroutine"
	VerdictAmbiguousEntry     Verdict = "ambiguous-entry"
	VerdictInlinable          Verdict = "inlinable"
	VerdictGeneric            Verdict = "generic"
	VerdictGenericRuntime     Verdict = "generic-runtime"
	VerdictAsync              Verdict = "async"
	VerdictActorIsolated      Verdict = "actor-isolated"
	VerdictAsyncCompletion    Verdict = "async-completion"
	VerdictUnsupportedType    Verdict = "unsupported-type"
	VerdictUnsupportedShape   Verdict = "unsupported-shape"
	VerdictNeedsSwiftShim     Verdict = "needs-swift-shim"
	VerdictUnmeasured         Verdict = "unmeasured"
	VerdictCallbackC          Verdict = "callback-c"
	VerdictCallbackBlock      Verdict = "callback-block"
	VerdictCallbackSwift      Verdict = "callback-swift"
	VerdictCallbackEscaping   Verdict = "callback-escaping"
	VerdictClosureReturn      Verdict = "closure-return"
)

type Param struct {
	Label string
	Name  string
	Type  string
}

type Decl struct {
	Module     string
	ParentType string
	Name       string
	Kind       DeclKind
	Labels     []string
	Params     []Param
	Results    []string
	IsStatic   bool
	IsThrows   bool
	IsMutating bool
	Attributes []string
	Verdict    Verdict
	Reason     string
}

// Parse reads from r and parses .swiftinterface contents.
func Parse(r io.Reader, module string) ([]Decl, error) {
	scanner := bufio.NewScanner(r)
	var decls []Decl
	var currentAttributes []string

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "//") {
			continue
		}

		// An attribute-only line carries its attributes forward to the
		// declaration that follows. A line that also declares something
		// falls through to the scan below, which collects the same
		// attributes; collecting them here as well recorded each twice.
		if strings.HasPrefix(line, "@") &&
			!strings.Contains(line, "func ") && !strings.Contains(line, "struct ") &&
			!strings.Contains(line, "class ") && !strings.Contains(line, "enum ") &&
			!strings.Contains(line, "var ") {
			for _, w := range strings.Fields(line) {
				if strings.HasPrefix(w, "@") {
					currentAttributes = append(currentAttributes, w)
				}
			}
			continue
		}

		words := strings.Fields(line)
		for _, w := range words {
			if strings.HasPrefix(w, "@") {
				currentAttributes = append(currentAttributes, w)
			}
		}

		var kind DeclKind
		if strings.Contains(line, "func ") {
			kind = KindFunc
		} else if strings.Contains(line, "struct ") {
			kind = KindStruct
		} else if strings.Contains(line, "class ") {
			kind = KindClass
		} else if strings.Contains(line, "enum ") {
			kind = KindEnum
		} else if strings.Contains(line, "var ") {
			kind = KindVar
		} else if strings.Contains(line, "init(") {
			kind = KindInit
		} else {
			currentAttributes = nil
			continue
		}

		d := Decl{
			Module:     module,
			Kind:       kind,
			Attributes: currentAttributes,
		}

		if strings.Contains(line, "static ") {
			d.IsStatic = true
		}
		if strings.Contains(line, "mutating ") {
			d.IsMutating = true
		}
		if strings.Contains(line, "throws") {
			d.IsThrows = true
		}

		if kind == KindFunc {
			idx := strings.Index(line, "func ")
			if idx != -1 {
				rest := line[idx+5:]
				parenIdx := strings.Index(rest, "(")
				if parenIdx != -1 {
					d.Name = strings.TrimSpace(rest[:parenIdx])
				}
			}

			if start := strings.Index(line, "("); start != -1 {
				if end := matchParen(line, start); end != -1 {
					d.Params = parseParams(line[start+1 : end])
					d.Results = parseResult(line[end+1:])
				}
			}
		} else if kind == KindStruct || kind == KindClass || kind == KindEnum {
			kw := "struct "
			switch kind {
			case KindClass:
				kw = "class "
			case KindEnum:
				kw = "enum "
			}
			idx := strings.Index(line, kw)
			if idx != -1 {
				rest := line[idx+len(kw):]
				fields := strings.Fields(rest)
				if len(fields) > 0 {
					d.Name = fields[0]
					if colonIdx := strings.Index(d.Name, ":"); colonIdx != -1 {
						d.Name = d.Name[:colonIdx]
					}
				}
			}
		}

		// A generic signature means type parameters on the declaration
		// itself, which stand between the name and the parameter list.
		// Angle brackets anywhere on the line would also match a
		// concrete generic type in a parameter, such as SIMD4<Float>,
		// and hide the real reason such a declaration is refused.
		if kind == KindFunc {
			if i := strings.Index(d.Name, "<"); i != -1 {
				d.Attributes = append(d.Attributes, "generic_sig")
				d.Name = strings.TrimSpace(d.Name[:i])
			}
		} else if strings.Contains(line, "<") && strings.Contains(line, ">") {
			d.Attributes = append(d.Attributes, "generic_sig")
		}

		if strings.Contains(line, "async") {
			d.Attributes = append(d.Attributes, "async_sig")
		}

		decls = append(decls, d)
		currentAttributes = nil
	}
	return decls, scanner.Err()
}

func ParseFile(path string) ([]Decl, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return Parse(f, "")
}

func Classify(d *Decl, handle uintptr) {
	// A function's symbol is mangled from its name, so a func Parse
	// recorded without one names nothing to look up. Reporting it as a
	// direct call claims a symbol exists for a name that was never read:
	// "func f<T", wrapped before its parameter list, and the malformed
	// "public func (x: Int)" both parse into a nameless func.
	//
	// Only a func is checked. Parse records no name for a var or an init
	// at all, so refusing on an empty name there would refuse every one of
	// them for a reason that is about the parser rather than the symbol.
	if d.Kind == KindFunc && d.Name == "" {
		d.Verdict = VerdictNoSymbol
		d.Reason = "no declaration name"
		return
	}

	for _, attr := range d.Attributes {
		if strings.HasPrefix(attr, "@inlinable") || strings.HasPrefix(attr, "@_alwaysEmitIntoClient") {
			d.Verdict = VerdictInlinable
			d.Reason = "inlinable attribute"
			return
		}
		if attr == "async_sig" {
			d.Verdict = VerdictAsync
			d.Reason = "async signature"
			return
		}
		// Entering an actor's executor from a foreign thread is out of
		// reach in v1. See Reachability, section 2.
		if isActorIsolated(attr) {
			d.Verdict = VerdictActorIsolated
			d.Reason = "actor-isolated declaration"
			return
		}
		if attr == "generic_sig" {
			d.Verdict = VerdictGeneric
			d.Reason = "generic signature"
			return
		}
	}

	if len(d.Params) > 7 {
		d.Verdict = VerdictUnsupportedShape
		d.Reason = "stack arguments"
		return
	}

	// A String, an Array or a variadic parameter cannot be constructed from
	// Go by anything measured, and one coming back cannot be read. Binding
	// such a declaration as though its type were a pointer is the exact
	// failure this project exists to avoid. Refuse by name until the R2, R3
	// and T1 through T4 gates run. See Stdlib types, section 3.
	// A parameter whose type Parse could not read, as in "func f(:)",
	// reaches every check below as the empty spelling, which names no
	// String, no Array and no float and so passes all of them. Refusing
	// is the direction to err: the type is what decides bindability, so
	// an unread one is an unanswered question, not an answer of no.
	for _, p := range d.Params {
		if strings.TrimSpace(p.Type) == "" {
			d.Verdict = VerdictUnsupportedShape
			d.Reason = "unreadable parameter type"
			return
		}
	}

	for _, p := range d.Params {
		if why := unmeasuredStdlibType(p.Type); why != "" {
			d.Verdict = VerdictUnmeasured
			d.Reason = "unmeasured: " + why
			return
		}
	}
	for _, r := range d.Results {
		if why := unmeasuredStdlibType(r); why != "" {
			d.Verdict = VerdictUnmeasured
			d.Reason = "unmeasured: " + why + " result"
			return
		}
	}

	// The trampoline populates general-purpose registers only. A float or
	// vector argument travels in v0 through v7, which nothing writes, so
	// the callee would read whatever the register last held. Refusing is
	// the whole point: a binding that reads a stale register returns a
	// plausible number rather than faulting.
	for _, p := range d.Params {
		if isFloatOrVector(p.Type) {
			d.Verdict = VerdictUnsupportedType
			d.Reason = "float or vector argument needs v0-v7 lowering"
			return
		}
	}
	for _, r := range d.Results {
		if isFloatOrVector(r) {
			d.Verdict = VerdictUnsupportedType
			d.Reason = "float or vector result needs v0-v7 lowering"
			return
		}
	}

	if handle != 0 {
		d.Verdict = VerdictStub
		d.Reason = "needs stub"
		return
	}

	d.Verdict = VerdictDirect
	d.Reason = "direct call"
}

// floatTypes are the Swift types lowered to the floating-point and vector
// register file rather than to general-purpose registers.
var floatTypes = map[string]bool{
	"Float":   true,
	"Double":  true,
	"Float16": true,
	"Float32": true,
	"Float64": true,
	"Float80": true,
	"CGFloat": true,
	"CFloat":  true,
	"CDouble": true,
}

// isFloatOrVector reports whether a parameter or result type reaches the
// floating-point and vector registers.
//
// It answers on any mention of such a type anywhere in the spelling, rather
// than on the outermost name, so that Swift.SIMD4<Swift.Float>, [Double],
// (Int, Double) and Optional<CGFloat> are all caught. That over-refuses a type
// that merely names a float in a phantom position, which is the direction to
// err: the cost is a declaration left unbound, against a call that returns a
// stale register's contents as though it were an answer.
func isFloatOrVector(typ string) bool {
	for _, word := range identifiers(typ) {
		if floatTypes[word] || strings.HasPrefix(word, "SIMD") || strings.HasPrefix(word, "simd_") {
			return true
		}
	}
	return false
}

// isActorIsolated reports whether an attribute spells actor isolation.
//
// The final identifier of @MainActor, of @_Concurrency.MainActor and of any
// custom global actor ends in "Actor". Matching on that suffix also catches
// @globalActor, which marks an actor type rather than isolating a declaration.
// That over-refuses, which is the direction to err: the cost is a declaration
// left unbound, against a call that enters an executor nothing ever entered.
func isActorIsolated(attr string) bool {
	ids := identifiers(attr)
	return len(ids) > 0 && strings.HasSuffix(ids[len(ids)-1], "Actor")
}

// unmeasuredStdlibType names the standard library type a spelling reaches whose
// construction across the boundary has never been measured, or "" if it reaches
// none. See Stdlib types, section 3.
//
// Like isFloatOrVector it answers on any mention anywhere in the spelling, so
// that Swift.Dictionary<Swift.String, Swift.Int> and [Swift.String] are both
// caught: a container of Strings is no more constructible than a String.
// Qualification is dropped identifier by identifier, so Swift.String.Index —
// a trivial index struct, not a String — is left alone.
func unmeasuredStdlibType(typ string) string {
	// Swift builds an Array at a variadic call site. A C-style variadic
	// call for it reads garbage while looking plausible.
	if strings.Contains(typ, "...") {
		return "variadic parameter"
	}
	for _, w := range identifiers(typ) {
		switch w {
		case "String", "StaticString", "Substring":
			return "String parameter"
		case "Array", "ContiguousArray", "ArraySlice":
			return "Array parameter"
		}
	}
	if hasArraySugar(typ) {
		return "Array parameter"
	}
	return ""
}

// hasArraySugar reports whether a type spelling contains [T], the sugar for an
// Array. A bracket pair holding a top-level colon spells a Dictionary instead,
// which section 3 does not name; it is left to the identifier scan above, which
// refuses it when its key or element type is one that is named.
//
// Top-level means at the bracket pair's own nesting depth. A colon nested
// inside the pair labels a tuple element rather than separating a key from a
// value, so [(a: Int, b: Int)] is an Array of tuples, not a Dictionary.
// Reading that colon as a separator left an Array classified as a direct call.
func hasArraySugar(typ string) bool {
	for i := 0; i < len(typ); i++ {
		if typ[i] != '[' {
			continue
		}
		depth := 0
		for j := i; j < len(typ); j++ {
			switch typ[j] {
			case '[', '<', '(':
				depth++
			case ']', '>', ')':
				// The '>' of "->" closes nothing.
				if typ[j] == '>' && j > 0 && typ[j-1] == '-' {
					continue
				}
				depth--
				if depth == 0 {
					if len(splitTop(typ[i+1:j], ':')) == 1 {
						return true
					}
					// A Dictionary. Its key and element
					// are still scanned, by the next
					// bracket the outer loop reaches:
					// [Int : [Int]] is a Dictionary
					// holding an Array. Resuming past
					// the pair hid that Array entirely.
				}
			}
			if depth == 0 {
				break
			}
		}
	}
	return false
}

// identifiers splits a type spelling into its unqualified identifiers, so that
// "Swift.SIMD4<Swift.Float>" yields SIMD4 and Float. Module qualification is
// dropped component by component: a dot separates identifiers rather than
// ending the spelling, which taking the last one would assume.
func identifiers(typ string) []string {
	var out []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			out = append(out, cur.String())
			cur.Reset()
		}
	}
	for _, r := range typ {
		switch {
		case r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9':
			cur.WriteRune(r)
		case r == '.':
			// A qualifier, so the identifier before it is a module or
			// parent type name and the one that matters follows.
			cur.Reset()
		default:
			flush()
		}
	}
	flush()
	return out
}

// matchParen returns the index of the parenthesis closing the one at open, or
// -1 if it is unbalanced. A parameter list may contain a nested function type,
// so the closing parenthesis is not the last one on the line.
func matchParen(s string, open int) int {
	depth := 0
	for i := open; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// splitTop splits on sep at nesting depth zero, so that a comma inside a
// generic argument list, a tuple or a function type does not start a new field.
func splitTop(s string, sep byte) []string {
	var out []string
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(', '[', '<':
			depth++
		case ')', ']', '>':
			// A '>' closes a generic argument list, but the same
			// byte appears in "->". Only descend if something is
			// open, so an arrow at depth zero is left alone.
			if s[i] == '>' && i > 0 && s[i-1] == '-' {
				continue
			}
			if depth > 0 {
				depth--
			}
		case sep:
			if depth == 0 {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	return append(out, s[start:])
}

// parseParams splits a parameter list into its parameters, recording the type
// of each. The type is what decides whether a declaration is bindable, so a
// parameter whose type is left empty silently defeats classification.
func parseParams(list string) []Param {
	if strings.TrimSpace(list) == "" {
		return nil
	}
	var out []Param
	for _, field := range splitTop(list, ',') {
		field = strings.TrimSpace(field)
		if field == "" {
			continue
		}
		// Drop a default value, which may itself contain a colon.
		if eq := splitTop(field, '='); len(eq) > 1 {
			field = strings.TrimSpace(eq[0])
		}
		var p Param
		if colon := splitTop(field, ':'); len(colon) > 1 {
			names := strings.Fields(colon[0])
			switch len(names) {
			case 1:
				p.Name = names[0]
				p.Label = names[0]
			default:
				if len(names) >= 2 {
					p.Label = names[0]
					p.Name = names[1]
				}
			}
			if p.Label == "_" {
				p.Label = ""
			}
			p.Type = strings.TrimSpace(strings.Join(colon[1:], ":"))
		} else {
			// An unlabelled type, as in a function type's own
			// parameter list.
			p.Type = field
		}
		p.Type = trimParamModifiers(p.Type)
		out = append(out, p)
	}
	return out
}

// trimParamModifiers removes the ownership and escaping spellings that precede
// a parameter's type without being part of it.
func trimParamModifiers(typ string) string {
	typ = strings.TrimSpace(typ)
	for {
		trimmed := typ
		for _, mod := range []string{"@escaping", "@autoclosure", "@Sendable", "inout", "__owned", "__shared", "borrowing", "consuming", "isolated"} {
			if rest, ok := strings.CutPrefix(trimmed, mod); ok && (rest == "" || rest[0] == ' ') {
				trimmed = strings.TrimSpace(rest)
			}
		}
		if trimmed == typ {
			return typ
		}
		typ = trimmed
	}
}

// parseResult reads the result types out of what follows a parameter list.
// A tuple result is recorded as one type per element, matching how the
// registers carry it.
func parseResult(rest string) []string {
	arrow := strings.Index(rest, "->")
	if arrow == -1 {
		return nil
	}
	typ := strings.TrimSpace(rest[arrow+2:])
	// A generic signature's constraints follow the result.
	if i := strings.Index(typ, " where "); i != -1 {
		typ = strings.TrimSpace(typ[:i])
	}
	typ = strings.TrimSuffix(strings.TrimSpace(typ), "{")
	typ = strings.TrimSpace(typ)
	if typ == "" || typ == "Swift.Void" || typ == "Void" || typ == "()" {
		return nil
	}
	// Unwrap a tuple result into its elements, but leave a parenthesised
	// function type alone.
	if strings.HasPrefix(typ, "(") && matchParen(typ, 0) == len(typ)-1 && !strings.Contains(typ, "->") {
		inner := typ[1 : len(typ)-1]
		var out []string
		for _, e := range splitTop(inner, ',') {
			e = strings.TrimSpace(e)
			// A labelled tuple element, as in (x: Int, y: Int).
			if c := splitTop(e, ':'); len(c) > 1 {
				e = strings.TrimSpace(strings.Join(c[1:], ":"))
			}
			if e != "" {
				out = append(out, e)
			}
		}
		return out
	}
	return []string{typ}
}
