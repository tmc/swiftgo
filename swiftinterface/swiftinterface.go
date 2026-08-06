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

		if strings.HasPrefix(line, "@") {
			parts := strings.Split(line, " ")
			for _, p := range parts {
				if strings.HasPrefix(p, "@") {
					currentAttributes = append(currentAttributes, p)
				}
			}
			if !strings.Contains(line, "func ") && !strings.Contains(line, "struct ") && !strings.Contains(line, "class ") && !strings.Contains(line, "var ") {
				continue
			}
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
		} else if kind == KindStruct || kind == KindClass {
			kw := "struct "
			if kind == KindClass {
				kw = "class "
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
