package swiftgen

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/tmc/swiftgo/swiftinterface"
)

// Default arguments, and why a binding requires every one of them explicitly.
//
// A defaulted parameter is printed in the interface with its expression:
// "options: SpecializationOptions = .default". Before V1 the parser dropped
// the expression at the "=" and a binding simply required the argument, which
// is correct and is still what this package does. What V1 adds is the ability
// to SAY WHY, with the symbol that would have to be resolved and is not there.
//
// # The generator symbol is local, for every expression kind
//
// swiftc emits one default-argument generator per defaulted parameter. Its
// symbol is the declaration's own symbol with fA<n>_ appended, where n is the
// parameter's POSITION in the whole list — not its position among the
// defaulted ones — and position 0 spells fA_ rather than fA0_. Measured
// against the compiler on a resilient module, read with nm -a, one declaration
// per row:
//
//	d2Mid(_ a: Int, b: Int = 5, _ c: Int)    t _$s2D25d2Mid_1b_S2i_S2itFfA0_
//	d2Last(_ a: Int, _ b: Int, c: Int = 9)   t _$s2D26d2Last__1cS2i_S2itFfA1_
//	d2Two(a: Int = 1, b:, c: Int = 3, d:)    t _$s2D25d2Two1a1b1c1dS2i_S3itFfA_
//	                                         t _$s2D25d2Two1a1b1c1dS2i_S3itFfA1_
//	D2Host.m(_ x: Int = 7)                   t _$s2D20A4HostV1myS2iFfA_
//	D2Host.s(_ x: Int = 8)   (static)        t _$s2D20A4HostV1syS2iFZfA_
//	D2Made.init(v: Int = 11)                 t _$s2D20A4MadeV1vACSi_tcfcfA_
//
// Every one is lowercase t — a LOCAL text symbol. `nm -gU` over the same
// library lists none of them, and dlsym resolves none of them, for every
// expression kind tried: an integer literal, a static let of another module's
// type, an enum case, an initializer call, a function call and a static
// computed property. So there is nothing in a shipped framework for a caller
// to call, and that is a property of default arguments and not of any
// particular library.
//
// Note the initializer's spelling: the generator hangs off cfc, the
// INITIALIZING entry point, not the cfC allocating one a caller resolves.
//
// # What the compiler does instead
//
// It re-emits the generator into every calling image, as a local symbol there,
// and the re-emitted body is a one-call forwarder to an exported symbol the
// expression names — a static property's getter for ".default", the type's
// initializer for "T()", the function for "f()". So a caller that materializes
// the value itself by calling that exported symbol does literally what the
// compiler's generator does. The value is REACHABLE even though the generator
// is not.
//
// This package does not do that yet. It requires the argument, and where it
// declines to synthesize one it says which symbol it could not resolve.

// defaultArgumentGenerator returns the default-argument generator symbol for
// parameter i of the declaration whose own symbol is sym.
//
// The symbol is a candidate and never a fact — it is local in every library
// measured, so it is returned to be NAMED in a refusal rather than resolved.
func defaultArgumentGenerator(sym string, i int) string {
	if i == 0 {
		return sym + "fA_"
	}
	return sym + "fA" + strconv.Itoa(i-1) + "_"
}

// A defaultKind is what a default expression is made of. The distinction is
// not cosmetic: it decides which exported symbol would have to be called to
// materialize the value, and whether one exists at all.
type defaultKind string

const (
	// defaultLiteral is a literal the caller can write without calling
	// anything: 42, true, "text", 1.5, nil, [] and [:].
	defaultLiteral defaultKind = "literal"
	// defaultStaticMember is ".name", which names a static property or an
	// enum case of the parameter's own type. Which of the two it is cannot
	// be told from the expression: the leading dot is Swift's implicit
	// member syntax and it elides exactly the type that would say. Both
	// forms have an exported symbol, and they are DIFFERENT symbols — a
	// static property has a getter, and a no-payload enum case has a case
	// descriptor and is built by injecting a tag — so a binding that
	// guessed would call one where the other exists.
	defaultStaticMember defaultKind = "static member"
	// defaultCall is "T()" or "f(...)": an initializer or a function call.
	defaultCall defaultKind = "call"
	// defaultUnknown is everything else — a closure, an operator
	// expression, a magic literal such as #function, an expression naming
	// another parameter.
	defaultUnknown defaultKind = "unknown"
)

// classifyDefault reports what a default expression is made of.
func classifyDefault(expr string) defaultKind {
	e := strings.TrimSpace(expr)
	switch {
	case e == "":
		return defaultUnknown
	case e == "nil" || e == "[]" || e == "[:]" || e == "true" || e == "false":
		return defaultLiteral
	case e[0] == '"':
		return defaultLiteral
	case e[0] == '-' || (e[0] >= '0' && e[0] <= '9'):
		return defaultLiteral
	case e[0] == '.':
		if strings.ContainsAny(e, "()") {
			// ".foo(x)" is a call on the elided type, not a member.
			return defaultCall
		}
		return defaultStaticMember
	case strings.HasSuffix(e, ")") && strings.ContainsAny(e, "("):
		return defaultCall
	default:
		return defaultUnknown
	}
}

// defaultArgumentRefusal reports why a declaration's defaulted parameters
// cannot be synthesized, naming the generator symbol that does not resolve,
// or "" when no parameter carries a default.
//
// It is a refusal and not a diagnosis: this package requires every argument
// explicitly, so a defaulted parameter is not by itself a reason to decline a
// binding. What this text is for is the place a caller asks "what would it
// take to omit this argument", which for both CoreAI routes is the whole of
// what stands between swiftgo and calling them with their published spelling.
func defaultArgumentRefusal(sym string, params []swiftinterface.Param) string {
	var parts []string
	for i, p := range params {
		if p.Default == "" {
			continue
		}
		gen := defaultArgumentGenerator(sym, i)
		kind := classifyDefault(p.Default)
		reachable := "its value is reachable: the compiler re-emits this generator into every calling image and the re-emitted body forwards to one exported symbol"
		switch kind {
		case defaultUnknown:
			reachable = "its value is NOT reachable by any measured route: nothing exported names it"
		case defaultStaticMember:
			reachable = "its value is reachable through an exported symbol, but WHICH one is not decided by the expression: a leading dot elides the type, and a static property's getter and an enum case's descriptor are different symbols"
		}
		parts = append(parts, fmt.Sprintf(
			"parameter %d (%s) defaults to %s, a %s expression: its default-argument generator %s is a LOCAL symbol of the declaring library, which dlsym does not resolve, so there is nothing in a shipped framework to call; %s",
			i, p.Label, p.Default, kind, gen, reachable))
	}
	if len(parts) == 0 {
		return ""
	}
	return "every argument is required explicitly, because " + strings.Join(parts, "; and ")
}
