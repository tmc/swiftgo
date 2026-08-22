package swiftmangle

import "fmt"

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
// be generic or subscripted.
//
// The zero value mangles nothing. Module, Name and Type are required.
type Property struct {
	// Module is the Swift module the declaration mangles in.
	Module string
	// Nominal, when set, is the type the property is a member of, and
	// NominalKind is that type's kind. A module-level variable leaves both
	// empty. Whether the member is written in the type's own body or in an
	// extension is not recorded, because for a type of the same module the
	// two mangle alike; NominalModule is what decides the difference.
	Nominal     string
	NominalKind Nominal
	// TypeKinds gives the nominal kind of every type of Module's own that
	// Nominal's enclosing context or Type names; see [Func.TypeKinds]. Keys
	// are fully-qualified Swift type names.
	TypeKinds map[string]Nominal
	// NominalModule is the module Nominal is declared in. The zero value
	// means Module, which is the ordinary case: a property of a type of
	// the module the declaration mangles in.
	//
	// It differs from Module when the property is written in an extension
	// whose mangling module is not the extended type's -- an extension of
	// another module's type, or one @_originallyDefinedIn moves elsewhere.
	// The symbol then carries an extension-context component naming
	// Module, after the type. It is the same rule and the same field
	// [Func.NominalModule] is; see [symbol.appendReceiver] for the four
	// measured shapes.
	NominalModule string
	// Name is the property's name.
	Name string
	// Type is the property's type, spelled as the interface spells it.
	Type string
	// Static marks a static or class property, whose accessor symbol ends
	// in Z. The letter is the compiler's, read off an export table rather
	// than off a demangler: TestCoreAILoadFunctionAgainstCompiler builds a
	// two-module fixture and reads
	// $s13CoreAIRuntime7AIModelV0A11AIDelegatesE22deviceArchitectureNameSSvgZ
	// out of nm -gU, where the same declaration written as an instance
	// property ends in vg. That symbol is also, byte for byte, the one in
	// the shipped CoreAIDelegates on macOS 27; the same symbol without the
	// Z resolves to nothing there.
	//
	// It says nothing about how the call is made. A static member's self
	// register carries type metadata rather than a receiver, and which of
	// the two a caller must supply is a property of the declaration that
	// this package does not decide.
	Static bool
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
	sym := base + "v" + string(a)
	if p.Static {
		sym += "Z"
	}
	return sym, nil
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
	// One symbol builder for the whole name, rather than three independently
	// encoded pieces concatenated. The word and substitution tables are
	// position-dependent, so a context and a type encoded apart from each
	// other cannot back-reference across the boundary between them; the
	// extension-context component the cross-module case needs is written by
	// the same appendReceiver a function's is.
	s := newSymbol(p.TypeKinds)
	if err := appendPropertyContext(s, p); err != nil {
		return "", err
	}
	if err := s.appendIdentifier(p.Name); err != nil {
		return "", fmt.Errorf("mangle accessor %s.%s: name: %w", p.Module, p.Name, err)
	}
	// A property's symbol carries its type where a function's carries a
	// signature: there are no labels, no argument tuple and no trailing F.
	if err := s.appendTypeSpelling(p.Type); err != nil {
		return "", fmt.Errorf("mangle accessor %s.%s: type: %w", p.Module, p.Name, err)
	}
	return s.build(), nil
}

// appendPropertyContext writes the module, and the enclosing nominal type when
// there is one.
func appendPropertyContext(s *symbol, p Property) error {
	if p.Nominal == "" {
		if p.NominalKind != "" {
			return fmt.Errorf("mangle accessor %s.%s: nominal kind %q with no nominal type",
				p.Module, p.Name, string(p.NominalKind))
		}
		if p.NominalModule != "" {
			return fmt.Errorf("mangle accessor %s.%s: nominal module %q with no nominal type",
				p.Module, p.Name, p.NominalModule)
		}
		if err := s.appendModule(p.Module); err != nil {
			return fmt.Errorf("mangle accessor %s.%s: %w", p.Module, p.Name, err)
		}
		return nil
	}
	if !p.NominalKind.valid() {
		return fmt.Errorf("mangle accessor %s.%s: invalid nominal kind %q",
			p.Module, p.Name, string(p.NominalKind))
	}
	nominalModule := p.NominalModule
	if nominalModule == "" {
		nominalModule = p.Module
	}
	if err := s.appendReceiver(nominalModule, p.Nominal, p.NominalKind, p.Module); err != nil {
		return fmt.Errorf("mangle accessor %s.%s: receiver: %w", p.Module, p.Name, err)
	}
	return nil
}
