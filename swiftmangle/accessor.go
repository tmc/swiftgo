package swiftmangle

import (
	"fmt"
	"strings"
)

// An Accessor is the kind of accessor a property symbol names. The letter is
// the mangling's own, taken from the compiler's export table rather than from
// the demangler: see TestMangleAccessorAgainstCompiler.
type Accessor string

const (
	// Get is the getter, mangled vg.
	Get Accessor = "g"
	// Set is the setter, mangled vs.
	Set Accessor = "s"
	// Modify is the yield-once modify coroutine, mangled vM. It is not
	// callable through swiftcall; see docs/specs/accessor-calls-2026-08-07.md.
	Modify Accessor = "M"
	// Read is the yield-once read coroutine, mangled vr, and is likewise not
	// callable through swiftcall.
	Read Accessor = "r"
)

func (a Accessor) valid() bool {
	switch a {
	case Get, Set, Modify, Read:
		return true
	}
	return false
}

// A Property is a property declaration whose accessor symbols are to be
// mangled. It describes only the shapes swiftinterface classifies as direct:
// the property's type must be one EncodeType accepts, and the property must not
// be static, generic or subscripted.
//
// The zero value mangles nothing. Module, Name and Type are required.
type Property struct {
	// Module is the Swift module the declaration lives in.
	Module string
	// Nominal, when set, is the type whose body the property sits in, and
	// NominalKind is that type's kind. A module-level variable leaves both
	// empty.
	Nominal     string
	NominalKind Nominal
	// Name is the property's name.
	Name string
	// Type is the property's type, spelled as the interface spells it.
	Type string
}

// MangleAccessor returns the mangled symbol for one of a property's accessors.
//
// The symbol is the direct entry point. A non-final property of a class is not
// reached this way: it has a dispatch thunk instead, and MangleAccessorThunk
// returns that. Calling the wrong one of the two is the hazard section 4 of
// docs/specs/dispatch.md describes, and this package cannot tell them apart —
// the caller must, from the declaration.
//
// As with MangleFunc, the result is a candidate and not a fact: it must be
// resolved against the image before anything is generated for it.
func MangleAccessor(p Property, a Accessor) (string, error) {
	if !a.valid() {
		return "", fmt.Errorf("mangle accessor %s.%s: invalid accessor kind %q",
			p.Module, p.Name, string(a))
	}
	base, err := manglePropertyBase(p)
	if err != nil {
		return "", err
	}
	return base + "v" + string(a), nil
}

// MangleAccessorThunk returns the mangled dispatch thunk for one of a
// property's accessors, which is the entry point a non-final class property
// exports in place of a direct accessor symbol.
func MangleAccessorThunk(p Property, a Accessor) (string, error) {
	sym, err := MangleAccessor(p, a)
	if err != nil {
		return "", err
	}
	if p.NominalKind != Class {
		return "", fmt.Errorf("mangle accessor thunk %s.%s: %s is not a class",
			p.Module, p.Name, p.Nominal)
	}
	return sym + "Tj", nil
}

// manglePropertyBase encodes everything a property's accessor symbols share:
// the prefix, the context, the property name and its type. The accessor letter
// is all that follows.
func manglePropertyBase(p Property) (string, error) {
	if p.Module == "" {
		return "", fmt.Errorf("mangle accessor: no module")
	}
	if p.Name == "" {
		return "", fmt.Errorf("mangle accessor %s: no name", p.Module)
	}
	var b strings.Builder
	b.WriteString("$s")

	ctx, err := encodePropertyContext(p)
	if err != nil {
		return "", err
	}
	b.WriteString(ctx)

	name, err := encodeIdentifier(p.Name)
	if err != nil {
		return "", fmt.Errorf("mangle accessor %s.%s: name: %w", p.Module, p.Name, err)
	}
	b.WriteString(name)

	// A property's symbol carries its type where a function's carries a
	// signature: there are no labels, no argument tuple and no trailing F.
	typ, err := EncodeType(p.Type)
	if err != nil {
		return "", fmt.Errorf("mangle accessor %s.%s: type: %w", p.Module, p.Name, err)
	}
	b.WriteString(typ)
	return b.String(), nil
}

// encodePropertyContext encodes the module, and the enclosing nominal type when
// there is one.
func encodePropertyContext(p Property) (string, error) {
	if p.Nominal == "" {
		if p.NominalKind != "" {
			return "", fmt.Errorf("mangle accessor %s.%s: nominal kind %q with no nominal type",
				p.Module, p.Name, string(p.NominalKind))
		}
		if p.Module == "Swift" {
			return "s", nil
		}
		return encodeIdentifier(p.Module)
	}
	if !p.NominalKind.valid() {
		return "", fmt.Errorf("mangle accessor %s.%s: invalid nominal kind %q",
			p.Module, p.Name, string(p.NominalKind))
	}
	return encodeNominal(p.Module, p.Nominal, p.NominalKind)
}
