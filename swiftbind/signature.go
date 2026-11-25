package swiftbind

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"unicode"
	"unicode/utf8"
	"unsafe"

	"github.com/tmc/swiftgo"
)

// errSignatureMismatch reports that a supported Go function type does not match
// a supported Swift function signature (wrong arity, type, throws, or kind).
// Binder uses it to skip non-matching overloads without masking real
// ErrUnsupportedSignature failures.
var errSignatureMismatch = errors.New("swiftbind: signature mismatch")

// funcSignature is the parsed representation of a demangled Swift function symbol.
type funcSignature struct {
	Module        string
	FuncName      string
	CanonicalName string   // e.g. "MyModule.divide(_:by:)"
	Labels        []string // e.g. ["_", "by"]
	Params        []string // Swift parameter type spellings in source order
	Result        string   // Swift return type spelling (e.g. "Swift.Int" or "()")
	Async         bool
	Throws        bool
	TypedThrows   bool
	ErrorType     string // non-empty when TypedThrows is true
}

// parsedSymbol pairs a classified Symbol with its parsed function signature or
// a fail-closed rejection error.
type parsedSymbol struct {
	Symbol    Symbol
	Func      *funcSignature
	RejectErr error
}

// goFuncShape describes a validated Go function type split into its Swift ABI
// components.
type goFuncShape struct {
	Async     bool           // leading context.Context parameter
	Throws    bool           // trailing error return (always true when Async)
	Params    []reflect.Type // Swift-facing parameter types (excluding leading context.Context)
	HasResult bool           // true when a non-error return value is present
	Result    reflect.Type   // non-error return type when HasResult is true
}

var (
	contextType       = reflect.TypeFor[context.Context]()
	errorType         = reflect.TypeFor[error]()
	unsafePointerType = reflect.TypeFor[unsafe.Pointer]()
	swiftValueType    = reflect.TypeFor[*swiftgo.Value]()
)

// classifySymbol classifies a Swift mangled symbol name by its ABI-frozen
// Swift 5+ suffix. An optional leading Mach-O underscore is stripped before
// matching.
func classifySymbol(mangled string) SymbolKind {
	s := strings.TrimPrefix(mangled, "_")
	if !strings.HasPrefix(s, "$s") || len(s) <= 2 {
		return SymbolOther
	}
	switch {
	case strings.HasSuffix(s, "Ma"):
		return SymbolTypeMetadataAccessor
	case strings.HasSuffix(s, "Mp"):
		return SymbolProtocolDescriptor
	case strings.HasSuffix(s, "WP"):
		return SymbolWitnessTable
	case strings.HasSuffix(s, "Tu"):
		return SymbolAsyncFunc
	case strings.HasSuffix(s, "F"):
		// Raw async funclet entries (...YaF, ...YaKF) cannot be called via
		// swiftcall.Plan; async calls must bind the corresponding ...Tu pointer.
		if strings.HasSuffix(s, "YaF") || strings.HasSuffix(s, "YaKF") {
			return SymbolOther
		}
		return SymbolFunc
	default:
		return SymbolOther
	}
}

const (
	prefixAsyncFuncPtr       = "async function pointer to "
	prefixTypeMetadata       = "type metadata accessor for "
	prefixProtocolDesc       = "protocol descriptor for "
	prefixWitnessTable       = "protocol witness table for "
	unsupportedGuidance      = "use swiftcall.Plan or github.com/tmc/swiftgen"
	asyncUnsupportedGuidance = "async binding is unsupported because Swift 6.2+ SE-0461 nonisolated(nonsending) prepends a hidden isolated (any Actor)? parameter in x0, x1 with identical mangling and demangled text to @concurrent async functions; use swiftasync.Plan or github.com/tmc/swiftgen"
)

// disallowedFuncPrefixes lists demangled prefixes that never represent a
// directly callable top-level Swift free function.
var disallowedFuncPrefixes = []string{
	"static ",
	"dispatch thunk of ",
	"method descriptor for ",
	"protocol witness for ",
	"default argument ",
	"variable initialization expression of ",
	"@objc ",
	"(extension in ",
	"closure #",
	"partial apply ",
	"reabstraction thunk ",
	"outlined ",
	"generic specialization ",
	"function signature specialization ",
}

// unsupportedParamModifiers lists parameter modifiers that change calling
// convention or ownership outside swiftbind's provably trivial subset.
var unsupportedParamModifiers = []string{
	"inout ",
	"__owned ",
	"__shared ",
	"consuming ",
	"borrowing ",
	"isolated ",
	"sending ",
	"@autoclosure ",
	"@escaping ",
	"@Sendable ",
}

// parseDemangledSymbol classifies mangled and parses its swift_demangle output
// into a parsedSymbol. It never panics on arbitrary input and fails closed for
// any construct outside swiftbind's strict grammar.
func parseDemangledSymbol(mangled, demangled string) parsedSymbol {
	kind := classifySymbol(mangled)
	sym := Symbol{
		Mangled:   mangled,
		Demangled: demangled,
		Kind:      kind,
	}
	if demangled == "" || strings.IndexByte(demangled, 0) >= 0 || !utf8.ValidString(demangled) {
		if kind == SymbolFunc || kind == SymbolAsyncFunc {
			return parsedSymbol{
				Symbol:    sym,
				RejectErr: fmt.Errorf("%w: invalid demangled symbol for %q", ErrUnsupportedSignature, mangled),
			}
		}
		return parsedSymbol{Symbol: sym}
	}

	switch kind {
	case SymbolTypeMetadataAccessor:
		if rest, ok := strings.CutPrefix(demangled, prefixTypeMetadata); ok && rest != "" {
			sym.Name = rest
			sym.Module = leadingModule(rest)
		}
		return parsedSymbol{Symbol: sym}

	case SymbolProtocolDescriptor:
		if rest, ok := strings.CutPrefix(demangled, prefixProtocolDesc); ok && rest != "" {
			sym.Name = rest
			sym.Module = leadingModule(rest)
		}
		return parsedSymbol{Symbol: sym}

	case SymbolWitnessTable:
		if rest, ok := strings.CutPrefix(demangled, prefixWitnessTable); ok && rest != "" {
			if idx := strings.LastIndex(rest, " in "); idx > 0 {
				sym.Name = rest[:idx]
				sym.Module = rest[idx+len(" in "):]
			} else {
				sym.Name = rest
				sym.Module = leadingModule(rest)
			}
		}
		return parsedSymbol{Symbol: sym}

	case SymbolFunc, SymbolAsyncFunc:
		return parseDemangledFunc(sym, demangled)

	default:
		return parsedSymbol{Symbol: sym}
	}
}

func parseDemangledFunc(sym Symbol, demangled string) parsedSymbol {
	rest := demangled
	if sym.Kind == SymbolAsyncFunc {
		rest = strings.TrimPrefix(rest, prefixAsyncFuncPtr)
	}
	for _, pfx := range disallowedFuncPrefixes {
		if strings.HasPrefix(rest, pfx) {
			return parsedSymbol{
				Symbol:    sym,
				RejectErr: fmt.Errorf("%w: %q is not a top-level free function (%s)", ErrUnsupportedSignature, demangled, unsupportedGuidance),
			}
		}
	}

	openParen, genericStart, ok := findParamListOpen(rest)
	if !ok {
		return parsedSymbol{
			Symbol:    sym,
			RejectErr: fmt.Errorf("%w: malformed function signature %q", ErrUnsupportedSignature, demangled),
		}
	}

	qualName := rest[:openParen]
	hasGenerics := false
	if genericStart >= 0 {
		qualName = rest[:genericStart]
		hasGenerics = true
	}

	parts := strings.Split(qualName, ".")
	if len(parts) < 2 {
		return parsedSymbol{
			Symbol:    sym,
			RejectErr: fmt.Errorf("%w: function name %q must be module-qualified", ErrUnsupportedSignature, qualName),
		}
	}
	for _, part := range parts {
		if !isSwiftIdent(part) {
			return parsedSymbol{
				Symbol:    sym,
				RejectErr: fmt.Errorf("%w: invalid identifier %q in %q", ErrUnsupportedSignature, part, demangled),
			}
		}
	}
	sym.Module = parts[0]
	isNested := len(parts) > 2

	closeParen, ok := findMatchingParen(rest, openParen)
	if !ok {
		return parsedSymbol{
			Symbol:    sym,
			RejectErr: fmt.Errorf("%w: unbalanced parentheses in %q", ErrUnsupportedSignature, demangled),
		}
	}

	paramsRaw := rest[openParen+1 : closeParen]
	afterParams := rest[closeParen+1:]

	labels, params, err := parseParamList(paramsRaw)
	if err != nil {
		return parsedSymbol{
			Symbol:    sym,
			RejectErr: fmt.Errorf("%w: %s: %v", ErrUnsupportedSignature, demangled, err),
		}
	}

	canonicalName := formatCanonicalName(qualName, labels)
	sym.Name = canonicalName

	arrowIdx := findTopLevelArrow(afterParams)
	if arrowIdx < 0 {
		return parsedSymbol{
			Symbol:    sym,
			RejectErr: fmt.Errorf("%w: missing return arrow in %q", ErrUnsupportedSignature, demangled),
		}
	}

	effectsRaw := strings.TrimSpace(afterParams[:arrowIdx])
	resultRaw := strings.TrimSpace(afterParams[arrowIdx+len(" -> "):])
	if resultRaw == "" || !hasBalancedDelimiters(resultRaw) {
		return parsedSymbol{
			Symbol:    sym,
			RejectErr: fmt.Errorf("%w: malformed return type %q in %q", ErrUnsupportedSignature, resultRaw, demangled),
		}
	}

	sig := &funcSignature{
		Module:        parts[0],
		FuncName:      parts[len(parts)-1],
		CanonicalName: canonicalName,
		Labels:        labels,
		Params:        params,
		Result:        resultRaw,
	}

	effectErr := parseEffects(effectsRaw, sig)

	// Downgrade raw async function entries (for example typed-throws Ya<Err>KF)
	// so they are never mistaken for synchronous functions.
	if sym.Kind == SymbolFunc && sig.Async {
		sym.Kind = SymbolOther
		return parsedSymbol{
			Symbol:    sym,
			Func:      sig,
			RejectErr: fmt.Errorf("%w: %s is a raw async entry point; bind the Tu async function pointer instead", ErrUnsupportedSignature, canonicalName),
		}
	}
	if sym.Kind == SymbolAsyncFunc && !sig.Async {
		return parsedSymbol{
			Symbol:    sym,
			Func:      sig,
			RejectErr: fmt.Errorf("%w: async function pointer %s is not marked async", ErrUnsupportedSignature, canonicalName),
		}
	}

	if isNested {
		return parsedSymbol{
			Symbol:    sym,
			Func:      sig,
			RejectErr: fmt.Errorf("%w: %s is a method or nested declaration; only top-level free functions are supported (%s)", ErrUnsupportedSignature, qualName, unsupportedGuidance),
		}
	}
	if hasGenerics || strings.Contains(resultRaw, " where ") {
		return parsedSymbol{
			Symbol:    sym,
			Func:      sig,
			RejectErr: fmt.Errorf("%w: %s is generic; generic functions are not supported (%s)", ErrUnsupportedSignature, canonicalName, unsupportedGuidance),
		}
	}
	if effectErr != nil {
		return parsedSymbol{
			Symbol:    sym,
			Func:      sig,
			RejectErr: fmt.Errorf("%w: %s: %v (%s)", ErrUnsupportedSignature, canonicalName, effectErr, unsupportedGuidance),
		}
	}
	if strings.Contains(resultRaw, "->") {
		return parsedSymbol{
			Symbol:    sym,
			Func:      sig,
			RejectErr: fmt.Errorf("%w: %s has curried or function return type %q (%s)", ErrUnsupportedSignature, canonicalName, resultRaw, unsupportedGuidance),
		}
	}
	if resultRaw != "()" && strings.HasPrefix(resultRaw, "(") {
		return parsedSymbol{
			Symbol:    sym,
			Func:      sig,
			RejectErr: fmt.Errorf("%w: %s returns tuple type %q (%s)", ErrUnsupportedSignature, canonicalName, resultRaw, unsupportedGuidance),
		}
	}
	for i, param := range params {
		if reject := rejectParamSyntax(param); reject != "" {
			return parsedSymbol{
				Symbol:    sym,
				Func:      sig,
				RejectErr: fmt.Errorf("%w: %s parameter %d (%s): %s (%s)", ErrUnsupportedSignature, canonicalName, i, param, reject, unsupportedGuidance),
			}
		}
	}

	return parsedSymbol{
		Symbol: sym,
		Func:   sig,
	}
}

func rejectParamSyntax(param string) string {
	for _, mod := range unsupportedParamModifiers {
		if strings.HasPrefix(param, mod) {
			return fmt.Sprintf("modifier %q is not supported", strings.TrimSpace(mod))
		}
	}
	if strings.HasPrefix(param, "@") {
		return "parameter attribute is not supported"
	}
	if strings.HasSuffix(param, "...") {
		return "variadic parameter is not supported"
	}
	if strings.Contains(param, "->") {
		return "closure/function parameter is not supported"
	}
	if strings.HasPrefix(param, "(") {
		return "tuple parameter is not supported"
	}
	return ""
}

func parseEffects(effects string, sig *funcSignature) error {
	if effects == "" {
		return nil
	}
	rest := effects
	if rest == "async" {
		sig.Async = true
		return nil
	}
	if after, ok := strings.CutPrefix(rest, "async "); ok {
		sig.Async = true
		rest = strings.TrimSpace(after)
	}
	if rest == "" {
		return nil
	}
	if rest == "throws" {
		sig.Throws = true
		return nil
	}
	if rest == "rethrows" {
		return errors.New("rethrows is not supported")
	}
	if strings.HasPrefix(rest, "throws(") && strings.HasSuffix(rest, ")") {
		closeIdx, ok := findMatchingParen(rest, len("throws"))
		if !ok || closeIdx != len(rest)-1 {
			return fmt.Errorf("malformed typed throws clause %q", rest)
		}
		errType := strings.TrimSpace(rest[len("throws(") : len(rest)-1])
		if errType == "" {
			return fmt.Errorf("empty typed throws clause %q", rest)
		}
		sig.Throws = true
		sig.TypedThrows = true
		sig.ErrorType = errType
		return fmt.Errorf("typed throws(%s) is not supported", errType)
	}
	return fmt.Errorf("unsupported effect %q", rest)
}

// findParamListOpen locates the opening '(' of a function parameter list and an
// optional generic '<...>' clause immediately preceding it.
func findParamListOpen(s string) (openParen, genericStart int, ok bool) {
	genericStart = -1
	angleDepth := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '-' && i+1 < len(s) && s[i+1] == '>' {
			i++
			continue
		}
		switch s[i] {
		case '<':
			if angleDepth == 0 {
				if genericStart >= 0 {
					return -1, -1, false
				}
				genericStart = i
			}
			angleDepth++
		case '>':
			if angleDepth == 0 {
				return -1, -1, false
			}
			angleDepth--
		case '(':
			if angleDepth == 0 {
				// If a generic clause appeared earlier, it must end right before '('.
				if genericStart >= 0 && (i == 0 || s[i-1] != '>') {
					return -1, -1, false
				}
				return i, genericStart, i > 0
			}
		}
	}
	return -1, -1, false
}

// findMatchingParen returns the index of the ')' matching the '(' at openIdx,
// tracking nested (), <>, and [] delimiters while ignoring '->' arrows.
func findMatchingParen(s string, openIdx int) (int, bool) {
	if openIdx < 0 || openIdx >= len(s) || s[openIdx] != '(' {
		return -1, false
	}
	parenDepth, angleDepth, bracketDepth := 0, 0, 0
	for i := openIdx; i < len(s); i++ {
		if s[i] == '-' && i+1 < len(s) && s[i+1] == '>' {
			i++
			continue
		}
		switch s[i] {
		case '(':
			parenDepth++
		case ')':
			parenDepth--
			if parenDepth < 0 {
				return -1, false
			}
			if parenDepth == 0 {
				if angleDepth != 0 || bracketDepth != 0 {
					return -1, false
				}
				return i, true
			}
		case '<':
			angleDepth++
		case '>':
			angleDepth--
			if angleDepth < 0 {
				return -1, false
			}
		case '[':
			bracketDepth++
		case ']':
			bracketDepth--
			if bracketDepth < 0 {
				return -1, false
			}
		}
	}
	return -1, false
}

// findTopLevelArrow finds the first " -> " at delimiter depth 0.
func findTopLevelArrow(s string) int {
	parenDepth, angleDepth, bracketDepth := 0, 0, 0
	for i := 0; i < len(s); i++ {
		if parenDepth == 0 && angleDepth == 0 && bracketDepth == 0 && strings.HasPrefix(s[i:], " -> ") {
			return i
		}
		if s[i] == '-' && i+1 < len(s) && s[i+1] == '>' {
			i++
			continue
		}
		switch s[i] {
		case '(':
			parenDepth++
		case ')':
			parenDepth--
			if parenDepth < 0 {
				return -1
			}
		case '<':
			angleDepth++
		case '>':
			angleDepth--
			if angleDepth < 0 {
				return -1
			}
		case '[':
			bracketDepth++
		case ']':
			bracketDepth--
			if bracketDepth < 0 {
				return -1
			}
		}
	}
	return -1
}

func hasBalancedDelimiters(s string) bool {
	parenDepth, angleDepth, bracketDepth := 0, 0, 0
	for i := 0; i < len(s); i++ {
		if s[i] == '-' && i+1 < len(s) && s[i+1] == '>' {
			i++
			continue
		}
		switch s[i] {
		case '(':
			parenDepth++
		case ')':
			parenDepth--
			if parenDepth < 0 {
				return false
			}
		case '<':
			angleDepth++
		case '>':
			angleDepth--
			if angleDepth < 0 {
				return false
			}
		case '[':
			bracketDepth++
		case ']':
			bracketDepth--
			if bracketDepth < 0 {
				return false
			}
		}
	}
	return parenDepth == 0 && angleDepth == 0 && bracketDepth == 0
}

func parseParamList(raw string) (labels, params []string, err error) {
	if raw == "" {
		return nil, nil, nil
	}
	elems, err := splitTopLevel(raw, ',')
	if err != nil {
		return nil, nil, err
	}
	labels = make([]string, 0, len(elems))
	params = make([]string, 0, len(elems))
	for _, elem := range elems {
		elem = strings.TrimSpace(elem)
		if elem == "" {
			return nil, nil, errors.New("empty parameter entry")
		}
		colon := findTopLevelByte(elem, ':')
		if colon >= 0 {
			label := strings.TrimSpace(elem[:colon])
			typ := strings.TrimSpace(elem[colon+1:])
			if label == "" || (label != "_" && !isSwiftIdent(label)) {
				return nil, nil, fmt.Errorf("invalid parameter label %q", label)
			}
			if typ == "" {
				return nil, nil, fmt.Errorf("empty parameter type for label %q", label)
			}
			labels = append(labels, label)
			params = append(params, typ)
		} else {
			labels = append(labels, "_")
			params = append(params, elem)
		}
	}
	return labels, params, nil
}

func splitTopLevel(s string, sep byte) ([]string, error) {
	var parts []string
	parenDepth, angleDepth, bracketDepth := 0, 0, 0
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '-' && i+1 < len(s) && s[i+1] == '>' {
			i++
			continue
		}
		switch s[i] {
		case '(':
			parenDepth++
		case ')':
			parenDepth--
			if parenDepth < 0 {
				return nil, errors.New("unbalanced ')'")
			}
		case '<':
			angleDepth++
		case '>':
			angleDepth--
			if angleDepth < 0 {
				return nil, errors.New("unbalanced '>'")
			}
		case '[':
			bracketDepth++
		case ']':
			bracketDepth--
			if bracketDepth < 0 {
				return nil, errors.New("unbalanced ']'")
			}
		default:
			if s[i] == sep && parenDepth == 0 && angleDepth == 0 && bracketDepth == 0 {
				parts = append(parts, s[start:i])
				start = i + 1
			}
		}
	}
	if parenDepth != 0 || angleDepth != 0 || bracketDepth != 0 {
		return nil, errors.New("unbalanced delimiters")
	}
	parts = append(parts, s[start:])
	return parts, nil
}

func findTopLevelByte(s string, target byte) int {
	parenDepth, angleDepth, bracketDepth := 0, 0, 0
	for i := 0; i < len(s); i++ {
		if s[i] == '-' && i+1 < len(s) && s[i+1] == '>' {
			i++
			continue
		}
		switch s[i] {
		case '(':
			parenDepth++
		case ')':
			parenDepth--
			if parenDepth < 0 {
				return -1
			}
		case '<':
			angleDepth++
		case '>':
			angleDepth--
			if angleDepth < 0 {
				return -1
			}
		case '[':
			bracketDepth++
		case ']':
			bracketDepth--
			if bracketDepth < 0 {
				return -1
			}
		default:
			if s[i] == target && parenDepth == 0 && angleDepth == 0 && bracketDepth == 0 {
				return i
			}
		}
	}
	return -1
}

func formatCanonicalName(qualName string, labels []string) string {
	if len(labels) == 0 {
		return qualName + "()"
	}
	var b strings.Builder
	b.Grow(len(qualName) + 2 + len(labels)*4)
	b.WriteString(qualName)
	b.WriteByte('(')
	for _, label := range labels {
		b.WriteString(label)
		b.WriteByte(':')
	}
	b.WriteByte(')')
	return b.String()
}

func leadingModule(name string) string {
	mod, _, ok := strings.Cut(name, ".")
	if !ok || !isSwiftIdent(mod) {
		return ""
	}
	return mod
}

func isSwiftIdent(s string) bool {
	if s == "" || !utf8.ValidString(s) {
		return false
	}
	for i, r := range s {
		if i == 0 {
			if !unicode.IsLetter(r) && r != '_' {
				return false
			}
		} else {
			if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
				return false
			}
		}
	}
	return true
}

// validateGoFuncType validates that fnType is a Go func type within swiftbind's
// provably sound scalar/pointer ABI subset and splits out leading
// context.Context (async) and trailing error (throws/async).
func validateGoFuncType(fnType reflect.Type) (goFuncShape, error) {
	if fnType == nil || fnType.Kind() != reflect.Func {
		return goFuncShape{}, fmt.Errorf("%w: got %v", ErrInvalidTarget, fnType)
	}
	if fnType.IsVariadic() {
		return goFuncShape{}, fmt.Errorf("%w: variadic Go function %v is not supported (%s)", ErrUnsupportedSignature, fnType, unsupportedGuidance)
	}

	var shape goFuncShape
	inStart := 0
	if fnType.NumIn() > 0 && fnType.In(0) == contextType {
		shape.Async = true
		inStart = 1
	}

	if n := fnType.NumIn() - inStart; n > 0 {
		shape.Params = make([]reflect.Type, 0, n)
		for i := inStart; i < fnType.NumIn(); i++ {
			pt := fnType.In(i)
			if pt == contextType {
				return goFuncShape{}, fmt.Errorf("%w: Go parameter %d (%v): context.Context is only allowed as the first parameter", ErrUnsupportedSignature, i, pt)
			}
			if !isSupportedGoValueType(pt) {
				return goFuncShape{}, fmt.Errorf("%w: Go parameter %d has unsupported type %v (%s)", ErrUnsupportedSignature, i, pt, unsupportedGuidance)
			}
			shape.Params = append(shape.Params, pt)
		}
	}

	numOut := fnType.NumOut()
	if numOut > 2 {
		return goFuncShape{}, fmt.Errorf("%w: Go function %v has %d return values; at most one value plus optional trailing error is supported (%s)", ErrUnsupportedSignature, fnType, numOut, unsupportedGuidance)
	}
	if numOut > 0 && fnType.Out(numOut-1) == errorType {
		shape.Throws = true
		numOut--
	}
	if numOut > 1 {
		return goFuncShape{}, fmt.Errorf("%w: Go function %v has multiple non-error return values (%s)", ErrUnsupportedSignature, fnType, unsupportedGuidance)
	}
	if numOut == 1 {
		rt := fnType.Out(0)
		if !isSupportedGoValueType(rt) {
			return goFuncShape{}, fmt.Errorf("%w: Go return type %v is not supported (%s)", ErrUnsupportedSignature, rt, unsupportedGuidance)
		}
		shape.HasResult = true
		shape.Result = rt
	}
	if shape.Async && !shape.Throws {
		return goFuncShape{}, fmt.Errorf("%w: async Go function %v must have a trailing error return", ErrUnsupportedSignature, fnType)
	}
	return shape, nil
}

// isSupportedGoValueType reports whether t is one of the exact predeclared Go
// scalar types or unsafe.Pointer permitted by swiftbind's v1 ABI table.
func isSupportedGoValueType(t reflect.Type) bool {
	if t == nil {
		return false
	}
	if t == unsafePointerType || t == swiftValueType {
		return true
	}
	if t.PkgPath() != "" {
		// Reject named user types (for example type MyInt int64) to keep type
		// matching exact and unambiguous.
		return false
	}
	switch t.Kind() {
	case reflect.Int, reflect.Uint,
		reflect.Int8, reflect.Uint8,
		reflect.Int16, reflect.Uint16,
		reflect.Int32, reflect.Uint32,
		reflect.Int64, reflect.Uint64,
		reflect.Uintptr,
		reflect.Bool,
		reflect.Float32, reflect.Float64:
		return true
	default:
		return false
	}
}

// isSwiftVoid reports whether swiftType spells Swift's Void return type.
func isSwiftVoid(swiftType string) bool {
	return swiftType == "()" || swiftType == "Swift.Void"
}

// isSwiftNonOptionalRawPointer reports whether swiftType is one of the three
// non-optional raw/opaque Swift pointer types whose ABI forbids a null word.
func isSwiftNonOptionalRawPointer(swiftType string) bool {
	switch swiftType {
	case "Swift.UnsafeRawPointer",
		"Swift.UnsafeMutableRawPointer",
		"Swift.OpaquePointer":
		return true
	default:
		return false
	}
}

// isSwiftOptionalRawPointer reports whether swiftType is an Optional form of
// one of the three raw/opaque Swift pointer types (which Swift represents using
// a null pointer word for Optional.none).
func isSwiftOptionalRawPointer(swiftType string) bool {
	switch swiftType {
	case "Swift.UnsafeRawPointer?",
		"Swift.UnsafeMutableRawPointer?",
		"Swift.OpaquePointer?",
		"Swift.Optional<Swift.UnsafeRawPointer>",
		"Swift.Optional<Swift.UnsafeMutableRawPointer>",
		"Swift.Optional<Swift.OpaquePointer>":
		return true
	default:
		return false
	}
}

// isSwiftRawPointer reports whether swiftType is one of the three raw/opaque
// Swift pointer types or their Optional form.
func isSwiftRawPointer(swiftType string) bool {
	return isSwiftNonOptionalRawPointer(swiftType) || isSwiftOptionalRawPointer(swiftType)
}

// goMatchesSwiftType reports whether a validated Go scalar/pointer type matches
// swiftType under the exact Go <-> Swift mapping table.
func goMatchesSwiftType(goType reflect.Type, swiftType string) bool {
	if goType == unsafePointerType {
		return isSwiftRawPointer(swiftType)
	}
	if goType == swiftValueType {
		// Nominal types (classes and >32B indirect structs/enums) are matched
		// dynamically against the loaded image's runtime metadata.
		return !isSwiftVoid(swiftType) && !isSwiftRawPointer(swiftType) && strings.Contains(swiftType, ".")
	}
	if goType == nil || goType.PkgPath() != "" {
		return false
	}
	switch goType.Kind() {
	case reflect.Int:
		return swiftType == "Swift.Int"
	case reflect.Uint:
		return swiftType == "Swift.UInt"
	case reflect.Int8:
		return swiftType == "Swift.Int8"
	case reflect.Uint8:
		return swiftType == "Swift.UInt8"
	case reflect.Int16:
		return swiftType == "Swift.Int16"
	case reflect.Uint16:
		return swiftType == "Swift.UInt16"
	case reflect.Int32:
		return swiftType == "Swift.Int32"
	case reflect.Uint32:
		return swiftType == "Swift.UInt32"
	case reflect.Int64:
		return swiftType == "Swift.Int64"
	case reflect.Uint64:
		return swiftType == "Swift.UInt64"
	case reflect.Uintptr:
		return swiftType == "Swift.UInt"
	case reflect.Bool:
		return swiftType == "Swift.Bool"
	case reflect.Float32:
		return swiftType == "Swift.Float"
	case reflect.Float64:
		return swiftType == "Swift.Double"
	default:
		return false
	}
}
