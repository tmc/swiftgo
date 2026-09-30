package swiftgen

import (
	"strings"
	"unicode"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
)

// planForBinding builds the call plan for one top-level binding. Arguments
// are placed exactly as the carrier assigns them: integer words fill x0-x7
// then the stack, floating-point words fill v0-v7 then the stack, each file
// consumed independently in source order. The plan is framework-neutral: it
// names the symbol and the ABI facts, never a module or a declaration.
func planForBinding(bind Binding) swiftcall.Plan {
	return swiftcall.Plan{
		Symbol: bind.Symbol,
		Args:   planPlacements(bind.Params),
		Result: planResult(bind.Result),
	}
}

// planResult is the result convention for a Go result type.
func planResult(goResult string) swiftcall.ResultSpec {
	switch goResult {
	case "float64":
		return swiftcall.ResultSpec{Kind: swiftcall.ResultFloat, Reg: 0}
	default: // int, bool
		return swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0}
	}
}

// planPlacements assigns one ArgSpec per Go parameter type, in source order,
// using the carrier's exact placement rule.
func planPlacements(params []string) []swiftcall.ArgSpec {
	// The stack area is packed to the natural alignment of each value,
	// as [alloc.place] packs it: for the word-wide types every slot
	// begins at a word, and a Float that spills takes the next four
	// aligned bytes rather than a whole word.
	var ints, floats, stack int
	spill := func(spec *swiftcall.ArgSpec, words int) {
		offset := alignUp(stack, spec.Align)
		spec.Stack = offset / 8
		spec.StackByte = offset % 8
		stack = offset + spec.Width*words
	}
	out := make([]swiftcall.ArgSpec, len(params))
	for i, t := range params {
		spec := swiftcall.ArgSpec{Width: 8, Align: 8, Reg: -1, Stack: -1}
		switch t {
		case "float64":
			spec.Kind = swiftcall.KindFloat
			if floats < 8 {
				spec.Reg = floats
				floats++
			} else {
				spill(&spec, 1)
			}
		case "float32":
			// A Float is the low 32 bits of one s register, consuming
			// one index of the float file the way a Double does:
			// mixIntDoubleFloat(Int, Double, Float) is x0, d0, s1.
			// It is the placement the shape path gives a top-level
			// Float (shape.go: width 4, align 4, KindFloat).
			spec.Kind = swiftcall.KindFloat
			spec.Width, spec.Align = 4, 4
			if floats < 8 {
				spec.Reg = floats
				floats++
			} else {
				spill(&spec, 1)
			}
		case "OptionalInt":
			// An Int? is two consecutive integer words, the payload
			// first and the tag second (0 = .some, 1 = .none), the
			// same two words the shape path places for a top-level
			// Int? parameter (optionalShape: words 2, noneTag 1).
			spec.Kind = swiftcall.KindInt
			spec.Count = 2
			if ints+2 <= 8 {
				spec.Reg = ints
				ints += 2
			} else {
				spill(&spec, 2)
			}
		case "string", "OptionalString", "*CallbackStringVoid", "*Data":
			// A String and an escaping String callback each occupy two
			// consecutive integer words. The callback carries its function
			// pointer first and its reference-counted context second.
			// A borrowed Foundation.Data is its own two words, admitted
			// only where [Generator.urlDataRepresentationParam] measured it.
			spec.Kind = swiftcall.KindInt
			spec.Count = 2
			if ints+2 <= 8 {
				spec.Reg = ints
				ints += 2
			} else {
				spill(&spec, 2)
			}
		default: // int, bool
			spec.Kind = swiftcall.KindInt
			if ints < 8 {
				spec.Reg = ints
				ints++
			} else {
				spill(&spec, 1)
			}
		}
		out[i] = spec
	}
	return out
}

func shiftPlanPlacements(in []swiftcall.ArgSpec) []swiftcall.ArgSpec {
	for i := range in {
		if in[i].Reg >= 0 {
			in[i].Reg++
		}
		if in[i].Stack >= 0 {
			in[i].Stack++
		}
	}
	return in
}

// planVar is the generated variable holding one call plan.
func planVar(goName string) string {
	return "plan" + goName
}

// protocolVar is the generated handle field holding one protocol descriptor.
func protocolVar(goName string) string {
	return "proto" + goName
}

func declName(d *swiftinterface.Decl) string {
	if d.Name != "" {
		return d.Name
	}
	return "(unnamed " + string(d.Kind) + ")"
}

// goIdentifier reports whether name can be used to build a Go identifier. A
// Swift operator such as == parses as a declaration name and cannot.
func goIdentifier(name string) bool {
	if name == "" {
		return false
	}
	for i, r := range name {
		if r == '_' || unicode.IsLetter(r) || (i > 0 && unicode.IsDigit(r)) {
			continue
		}
		return false
	}
	return true
}

// exportedName upper-cases the first letter of a Swift declaration name.
//
// An empty name reports empty. The callers that compose a disambiguated
// constructor name pass receiverGoType's answer, which is "" for every type it
// does not lower, so this is reachable the moment a parameter shape is admitted
// without a lowering; see docs/specs/formatstyle-three-gates-2026-09-21.md.
func exportedName(name string) string {
	if name == "" {
		return ""
	}
	r := []rune(name)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

// receiverGoName flattens a nested Swift nominal into one Go identifier.
// Dots carry nesting in Swift source but are selectors in Go source, so they
// cannot survive inside a generated type or symbol field name.
func receiverGoName(name string) string {
	parts := strings.Split(name, ".")
	for i := range parts {
		parts[i] = exportedName(parts[i])
	}
	return strings.Join(parts, "")
}
