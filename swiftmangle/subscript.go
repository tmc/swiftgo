package swiftmangle

import (
	"fmt"
	"strings"
)

// A Subscript is a subscript declaration whose accessor symbols are to be
// mangled. It describes the shapes swiftinterface admits: the value type and
// every index type must be one EncodeType accepts, and the subscript must sit
// in a nominal type.
//
// The zero value mangles nothing. Module, Nominal, NominalKind, Value and at
// least one index are required.
type Subscript struct {
	// Module is the Swift module the declaration lives in.
	Module string
	// Nominal is the type whose body the subscript sits in, and NominalKind
	// is that type's kind. A subscript has no module-level form.
	Nominal     string
	NominalKind Nominal
	// Indices are the index parameter types in declaration order.
	Indices []string
	// Labels are the argument labels, one per index, empty for an
	// unlabelled index. A nil Labels means every index is unlabelled.
	Labels []string
	// Value is the element type, which the signature carries as the result.
	Value string
}

// MangleSubscript returns the mangled symbol for one of a subscript's
// accessors.
//
// A subscript accessor is not a property accessor with an argument bolted on.
// Where a property's symbol ends in v and the accessor letter, a subscript's
// ends in ci and the accessor letter, and what precedes it is a function type
// rather than a property type: the label list, then the value and the indices
// as a signature, then c. Measured against the compiler on swiftfixture's own
// exports, which is what TestMangleSubscriptAgainstCompiler compares:
//
//	subscript(i: Int) -> Int      $s12swiftfixture10T3xIndexedVyS2icig
//	subscript(at i: Int) -> Int   $s12swiftfixture10T3xIndexedV2atS2i_tcig
//	subscript(i: Int, j: Int)     $s12swiftfixture10T3xIndexedVyS2i_Sitcig
//
// A subscript's indices carry no argument label unless one is written, which is
// the opposite of a function's parameters, and the label is not decoration: it
// moves the symbol.
//
// As with MangleFunc, the result is a candidate and not a fact: it must be
// resolved against the image before anything is generated for it.
func MangleSubscript(s Subscript, a Accessor) (string, error) {
	if !a.valid() {
		return "", fmt.Errorf("mangle subscript %s.%s: invalid accessor kind %q",
			s.Module, s.Nominal, string(a))
	}
	base, err := mangleSubscriptBase(s)
	if err != nil {
		return "", err
	}
	return base + "i" + string(a), nil
}

// MangleSubscriptThunk returns the mangled dispatch thunk for one of a
// subscript's accessors, which is the entry point a non-final class subscript
// exports in place of a direct accessor symbol.
//
// The two are not interchangeable. A non-final class subscript exports the
// thunk and nothing else: swiftfixture's T3xOpenSub has cigTj, cisTj and
// ciMTj, and no cig at all.
func MangleSubscriptThunk(s Subscript, a Accessor) (string, error) {
	sym, err := MangleSubscript(s, a)
	if err != nil {
		return "", err
	}
	if s.NominalKind != Class {
		return "", fmt.Errorf("mangle subscript thunk %s.%s: %s is not a class",
			s.Module, s.Nominal, s.Nominal)
	}
	return sym + "Tj", nil
}

// mangleSubscriptBase encodes everything a subscript's accessor symbols share:
// the prefix, the nominal context, the label list, the signature and the
// function-type marker. The entity letter and the accessor letter are all that
// follow.
func mangleSubscriptBase(s Subscript) (string, error) {
	if s.Module == "" {
		return "", fmt.Errorf("mangle subscript: no module")
	}
	if s.Nominal == "" {
		return "", fmt.Errorf("mangle subscript %s: no nominal type", s.Module)
	}
	if !s.NominalKind.valid() {
		return "", fmt.Errorf("mangle subscript %s.%s: invalid nominal kind %q",
			s.Module, s.Nominal, string(s.NominalKind))
	}
	if len(s.Indices) == 0 {
		return "", fmt.Errorf("mangle subscript %s.%s: no indices", s.Module, s.Nominal)
	}
	if s.Labels != nil && len(s.Labels) != len(s.Indices) {
		return "", fmt.Errorf("mangle subscript %s.%s: %d labels for %d indices",
			s.Module, s.Nominal, len(s.Labels), len(s.Indices))
	}
	if strings.TrimSpace(s.Value) == "" {
		return "", fmt.Errorf("mangle subscript %s.%s: no value type", s.Module, s.Nominal)
	}
	for _, index := range s.Indices {
		if _, ok := VariadicElement(index); ok {
			// A variadic index is one Array parameter carrying the
			// tuple element's d marker. The symbol is mangleable —
			// swiftfixture's T3xVariadicSub exports yS2id_tcig — but
			// the call is an Array construction, not N words, so
			// naming it here would offer an entry point nothing can
			// fill.
			return "", fmt.Errorf("mangle subscript %s.%s: variadic index %q; the callee takes one Array, not a word per index",
				s.Module, s.Nominal, index)
		}
	}

	sym := newSymbol(nil)
	key := "ty:" + s.Module + "." + s.Nominal
	if err := sym.appendNominalDecl(stype{module: s.Module, name: s.Nominal}, s.NominalKind, key); err != nil {
		return "", fmt.Errorf("mangle subscript %s.%s: %w", s.Module, s.Nominal, err)
	}
	labels := s.Labels
	if labels == nil {
		labels = make([]string, len(s.Indices))
	}
	if err := sym.appendLabels(s.Indices, labels); err != nil {
		return "", fmt.Errorf("mangle subscript %s.%s: %w", s.Module, s.Nominal, err)
	}
	if err := sym.appendSignature(s.Value, s.Indices, labels); err != nil {
		return "", fmt.Errorf("mangle subscript %s.%s: %w", s.Module, s.Nominal, err)
	}
	// c closes the function type. A function declaration writes F here
	// instead; the letter is the difference between "the entity is this
	// function" and "the entity's type is this function type".
	sym.raw("c")
	return sym.build(), nil
}
