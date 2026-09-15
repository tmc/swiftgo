package swiftgen

import (
	"strings"

	"github.com/tmc/swiftgo/swiftinterface"
)

// receiverInitTrace, when non-nil, observes every initializer
// [Generator.buildReceiverBinding] considers: step is "" for one it admitted
// and otherwise names the step that dropped it, and detail carries that step's
// own reason where it has one.
//
// It exists so a census can say why a receiver was not built by watching the
// code that did not build it. Replaying the same filters in a second
// implementation has twice produced a number that no longer matched the pass
// it claimed to describe.
var receiverInitTrace func(nominal string, in *swiftinterface.Decl, step, detail string)

func receiverInitDropped(nominal string, in *swiftinterface.Decl, step, detail string) {
	if receiverInitTrace != nil {
		receiverInitTrace(nominal, in, step, detail)
	}
}

// shapeKindName names a lowering class for a census. It is the shape's own
// identity and not a refusal reason, so counting it survives a rewording of
// the refusals.
func shapeKindName(k shapeKind) string {
	switch k {
	case shapeScalar:
		return "scalar"
	case shapeDouble:
		return "double"
	case shapeFloat:
		return "float"
	case shapeSubword:
		return "subword"
	case shapeTuple:
		return "tuple"
	case shapeStruct:
		return "struct"
	case shapeVector:
		return "vector"
	case shapeEnum:
		return "enum"
	case shapeOptional:
		return "optional"
	case shapeString:
		return "string"
	case shapeDictionary:
		return "dictionary"
	case shapeSet:
		return "set"
	case shapeArray:
		return "array"
	case shapeClosure:
		return "closure"
	case shapeEscaping:
		return "escaping"
	case shapeBlock:
		return "block"
	case shapeExistential:
		return "existential"
	case shapeOpaque:
		return "opaque"
	case shapeClassRef:
		return "classref"
	case shapeObjCDelegate:
		return "objcdelegate"
	}
	return "unknown"
}

// receiverParamWideKinds names, for every parameter the receiver path refused,
// the lowering the wider top-level parameter path gives it, or "refused" where
// that path refuses it too. A receiver refusal whose shape the wider path
// already lowers is a shape this tree has measured somewhere; one it refuses
// as well needs a new lowering first.
func (g *Generator) receiverParamWideKinds(nominal string, params []swiftinterface.Param) []string {
	var out []string
	for i, p := range params {
		if _, why := g.receiverParamWhy(nominal, i, p); why == "" {
			continue
		}
		s, wideWhy := g.paramShapeOf(p)
		if wideWhy != "" {
			out = append(out, "refused")
			continue
		}
		out = append(out, shapeKindName(s.kind))
	}
	return out
}

// argumentNominal names the nominal a refused receiver parameter would need a
// value of, or "" where the parameter is not a nominal the wider path lowers
// as a struct. The name is the qualified spelling the interface printed, so a
// nested type keeps its parents.
func (g *Generator) argumentNominal(p swiftinterface.Param) string {
	s, why := g.paramShapeOf(p)
	if why != "" || s.kind != shapeStruct || s.frozen {
		return ""
	}
	return strings.TrimSpace(p.Type)
}

// argumentDepth1Constructible reports whether the nominal spelled typ has an
// initializer of its own that this generator's receiver path would lower
// whole. It answers one level down and no further: an argument whose own
// initializer takes a third unconstructible nominal reports false here, so the
// count it feeds is a ceiling on what one step of construction closure is
// worth and not a claim that the chain terminates.
func (g *Generator) argumentDepth1Constructible(typ string) bool {
	name := strings.TrimSpace(typ)
	if dot := strings.Index(name, "."); dot >= 0 {
		name = name[dot+1:]
	}
	for i := range g.Decls {
		d := &g.Decls[i]
		if d.Kind != swiftinterface.KindInit || d.Scope != swiftinterface.ScopeType || d.ParentType != name {
			continue
		}
		if ok, _ := d.MacOSAvailability(g.MinimumMacOS); !ok {
			continue
		}
		if d.Verdict != swiftinterface.VerdictDirect {
			continue
		}
		if _, _, _, why := g.receiverParamShapeWhy(name, d.Params); why == "" {
			return true
		}
	}
	return false
}
