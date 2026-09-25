package swiftmangle

import (
	"fmt"
	"strings"
)

// A Func is a function declaration to be mangled. It describes a direct call
// and a generic one at depth zero: no async, no mutating or static receiver,
// no key paths, and no stdlib types beyond the ones EncodeType accepts. A
// generic signature may state conformance requirements, and a parameter may be
// a type parameter's metatype; every other generic shape is an error rather
// than a plausible symbol.
//
// The zero value mangles nothing. Module and Name are required.
type Func struct {
	// Module is the module the declaration mangles in.
	//
	// It is not necessarily the module whose .swiftinterface declares it.
	// @_originallyDefinedIn(module:) moves a declaration's mangling module
	// without moving where it is declared or which library ships it, and
	// the symbol then names the module the attribute gives. The three are
	// independent facts and this package is told the mangling one; nothing
	// here infers it from a file, because inferring it emits a well-formed
	// symbol that resolves to nothing. Measured: AIModel.loadFunction is
	// declared in CoreAIDelegates and mangles 13CoreAIRuntime, and the
	// 19CoreAIDelegates spelling of it exists in no library.
	//
	// The attribute is not an extension feature. It sits on structs,
	// classes, enums, protocols, individual members and top-level
	// functions as readily as on extension blocks -- of the 2,160 blocks
	// carrying it in MacOSX27.0.sdk, only 1,216 are extensions -- so it is
	// honored here as the module of whatever declaration is being mangled,
	// with extension membership orthogonal to it. See
	// docs/specs/coreai-feasibility-2026-08-17.md.
	Module string
	// Name is the base name, without labels or parentheses.
	Name string
	// Nominal, when set, is the type the declaration is a member of, and
	// NominalKind is that type's kind. A top-level function leaves both
	// empty. Whether the member is written in the type's own body or in an
	// extension is not recorded, because for a type of the same module the
	// two mangle alike; NominalModule is what decides the difference.
	Nominal     string
	NominalKind Nominal
	// NominalModule is the module Nominal is declared in. The zero value
	// means Module, which is the ordinary case: a member of a type of the
	// module the declaration mangles in.
	//
	// It differs from Module when a member is reached through an extension
	// whose mangling module is not the extended type's -- an extension of
	// another module's type, or one @_originallyDefinedIn moves elsewhere.
	// The symbol then carries an extension-context component naming
	// Module, after the type, which is exactly what the difference between
	// the two is for. See [symbol.appendReceiver] for the four measured
	// shapes.
	NominalModule string
	// Throws marks a throwing function. The marker is part of the function
	// signature, so it precedes the generic signature and its
	// requirements: measured, genThrow<A>(A) throws -> Int is
	// $s3qfx8genThrowySixKlF and genThrowReq<A: Hashable> is
	// $s3zfx11genThrowReqySixKSHRzlF, K before l and before SHRz.
	//
	// The Swift error is returned out of band, in a register the direct
	// call does not model, so a symbol mangled here is callable only by
	// something that knows to check it.
	Throws bool
	// Async marks an async function. The marker is Ya and it closes the
	// function signature ahead of the throws marker: measured against the
	// compiler on this project's own fixture, a1xWrap(_: Int) async -> Int
	// is $s12swiftfixture7a1xWrapyS2iYaF and a1xThrows(_: Int) async
	// throws -> Int is $s12swiftfixture9a1xThrowsyS2iYaKF, Ya before K.
	//
	// Without this field an async declaration mangled here produced a
	// well-formed symbol naming a SYNCHRONOUS declaration that does not
	// exist, and returned no error while doing it -- exactly the hazard
	// this package's doc comment describes. The symbol the compiler
	// exports for an async declaration also has a second form: the async
	// function pointer, which is this symbol with Tu appended and which
	// carries the frame size the caller must allocate. See
	// [AsyncFunctionPointer].
	Async bool
	// Static marks a static or class method, whose symbol ends in Z after
	// the F.
	//
	// It is a different insertion from [Property.Static], which closes an
	// accessor: the getter of a static property ends vgZ, where the method
	// ends FZ. The two cannot share a code path and neither position is
	// derivable from the other.
	//
	// Measured against the compiler on a two-module fixture built for this
	// slice, in specialize's exact shape -- a static async throws method
	// declared in an extension of another module's struct:
	// nm -gU gives
	// $s3pia8PiaModelV3pibE4spec10contentsOf7options5cache0I6PolicyACSi_SiAA0B5CacheCSitYaKFZ,
	// with the Z after the F and before the Tu of the async function
	// pointer. Without this field the same declaration mangled here
	// produced the Z-less symbol WITH A NIL ERROR, and swift-demangle
	// reads that as a well-formed INSTANCE method that does not exist,
	// while dlsym of it returns nothing. That is the same silent-wrong-
	// symbol hazard [Func.Async] records for the missing Ya.
	//
	// It says nothing about how the call is made. Measured separately:
	// a static member of a struct or enum is called with NO metatype and no
	// self register at all, one of a class takes its metatype in x20, and
	// one of a generic type takes it in a trailing ordinary argument
	// register. Which of those a caller must supply is a property of the
	// declaration that this package does not decide.
	Static bool
	// Params are the parameter types in declaration order, spelled as the
	// interface spells them: "Swift.Int", "Foo.Bar", "Int".
	Params []string
	// Labels are the argument labels in declaration order, parallel to
	// Params. An empty string is the "_" wildcard label. A nil Labels is
	// the same as all-wildcard.
	Labels []string
	// Result is the result type, or empty for a function returning Void.
	// A parenthesised spelling is a tuple result.
	Result string
	// TypeKinds gives the nominal kind of each type of Module's own that
	// Params or Result names. A type spelling carries no kind, and a symbol
	// assembled from a guessed one names a declaration that may not exist,
	// so a signature naming a module type without an entry here is an
	// error. The key is the type spelling as Params and Result spell it.
	TypeKinds map[string]Nominal

	// GenericParams are the declaration's own type parameters, in order, as
	// the interface names them. A Params or Result entry spelled as one of
	// these names is written as the type parameter it is, and the symbol
	// carries the generic signature that follows the argument tuple.
	//
	// The parameters are at depth zero, so a generic member of a generic
	// type is not encodable here: its signature carries the enclosing
	// parameters too, and that is a refusal rather than a guess.
	GenericParams []string

	// Requirements are the generic signature's requirements, in the order
	// the interface prints them, which is the canonical order the compiler
	// mangles. A requirement writes its own text into the signature, so a
	// symbol assembled without one names a declaration that does not
	// exist; a signature with requirements this cannot spell is an error.
	Requirements []Requirement
}

// A Requirement is one conformance requirement of a generic signature. Only
// conformance is encodable here: a same-type, layout or superclass requirement
// writes different text, and none of them has been measured.
type Requirement struct {
	// Subject is the constrained type: a type parameter of the signature,
	// or one associated type of one, written "T.Element".
	Subject string
	// Protocol is the protocol the subject must conform to,
	// module-qualified.
	Protocol string
}

// MangleFunc returns the mangled symbol for a function declaration.
//
// The grammar implemented here is deliberately narrow, and the narrowness is
// the safety argument rather than a limitation to be apologised for. An
// earlier mangler in this package appended a fixed signature and a hardcoded
// nominal kind, so it produced well-formed symbols naming other declarations
// -- wrong without being an error, which is the hazard the specification's
// section 3.2 describes. Every shape this function cannot express is an error
// here, so a caller learns it rather than receiving a plausible symbol.
//
// A symbol returned by this function is a candidate, not a fact. It must be
// resolved against the image before anything is generated for it; see the
// specification's section 5, where the symbol probe is the gate of record.
func MangleFunc(f Func) (string, error) {
	if f.Module == "" {
		return "", fmt.Errorf("mangle func: no module")
	}
	if f.Name == "" {
		return "", fmt.Errorf("mangle func %s: no name", f.Module)
	}
	if f.Labels != nil && len(f.Labels) != len(f.Params) {
		return "", fmt.Errorf("mangle func %s.%s: %d labels for %d parameters",
			f.Module, f.Name, len(f.Labels), len(f.Params))
	}

	s := newSymbol(f.TypeKinds)
	if len(f.GenericParams) > 0 {
		if f.Nominal != "" {
			return "", fmt.Errorf("mangle func %s.%s: a generic member's signature also carries %s's type parameters, which are not encodable here",
				f.Module, f.Name, f.Nominal)
		}
		if err := s.setGenericParams(f.GenericParams); err != nil {
			return "", fmt.Errorf("mangle func %s.%s: %w", f.Module, f.Name, err)
		}
	}
	if f.Nominal == "" {
		if f.NominalKind != "" {
			return "", fmt.Errorf("mangle func %s.%s: nominal kind %q with no nominal type",
				f.Module, f.Name, string(f.NominalKind))
		}
		if f.NominalModule != "" {
			return "", fmt.Errorf("mangle func %s.%s: nominal module %q with no nominal type",
				f.Module, f.Name, f.NominalModule)
		}
		if err := s.appendModule(f.Module); err != nil {
			return "", fmt.Errorf("mangle func %s.%s: %w", f.Module, f.Name, err)
		}
	} else {
		if !f.NominalKind.validReceiver() {
			return "", fmt.Errorf("mangle func %s.%s: invalid nominal kind %q",
				f.Module, f.Name, string(f.NominalKind))
		}
		nominalModule := f.NominalModule
		if nominalModule == "" {
			nominalModule = f.Module
		}
		if err := s.appendReceiver(nominalModule, f.Nominal, f.NominalKind, f.Module); err != nil {
			return "", fmt.Errorf("mangle func %s.%s: receiver: %w", f.Module, f.Name, err)
		}
	}

	labels := f.Labels
	if f.Name == "==" {
		// An infix operator carries its operator encoding, and its
		// parameter names are local names, not argument labels.
		s.raw("2eeoi")
		labels = nil
	} else if err := s.appendIdentifier(f.Name); err != nil {
		return "", fmt.Errorf("mangle func %s.%s: name: %w", f.Module, f.Name, err)
	}
	if err := s.appendLabels(f.Params, labels); err != nil {
		return "", fmt.Errorf("mangle func %s.%s: %w", f.Module, f.Name, err)
	}
	if err := s.appendSignature(f.Result, f.Params, labels); err != nil {
		return "", fmt.Errorf("mangle func %s.%s: %w", f.Module, f.Name, err)
	}
	if f.Async {
		// Ya closes the function signature ahead of K. Measured:
		// a1xThrows(_: Int) async throws -> Int is
		// $s12swiftfixture9a1xThrowsyS2iYaKF, and the same symbol with
		// the two markers swapped resolves to nothing.
		s.raw("Ya")
	}
	if f.Throws {
		// K closes the function signature, so it goes before the generic
		// signature and before the requirements that lead it -- not at
		// the end beside F. See [Func.Throws].
		s.raw("K")
	}
	if len(f.GenericParams) > 0 {
		for i, r := range f.Requirements {
			if err := s.appendRequirement(r); err != nil {
				return "", fmt.Errorf("mangle func %s.%s: requirement %d: %w", f.Module, f.Name, i, err)
			}
		}
		s.raw(genericSignature(len(f.GenericParams)))
	} else if len(f.Requirements) > 0 {
		return "", fmt.Errorf("mangle func %s.%s: %d requirements with no type parameters",
			f.Module, f.Name, len(f.Requirements))
	}
	s.raw("F")
	if f.Static {
		if f.Nominal == "" {
			return "", fmt.Errorf("mangle func %s.%s: static with no nominal type; a top-level function has no static form",
				f.Module, f.Name)
		}
		// Z closes the declaration, after the F. See [Func.Static] for
		// the compiler symbol this is read off and for why the
		// accessor's Z is a different insertion.
		s.raw("Z")
	}
	return s.build(), nil
}

// appendRequirement writes one conformance requirement of a generic signature.
//
// The text is the protocol, then R for a requirement on a type parameter or
// the associated type's name and Rp for one on an associated type, then the
// parameter's index. Measured against the compiler, with the requirements in
// the order the signature declares them: <A: Pa, B: Pb> is AA2PaRzAA2PbR_,
// <A, B, C where C: Pa> is AA2PaR0_, and <H: T1cxHolder where H.Element:
// T1cxUnit> is AA10T1cxHolderRzAA0eD07ElementRpz.
func (s *symbol) appendRequirement(r Requirement) error {
	base, assoc, hasAssoc := strings.Cut(strings.TrimSpace(r.Subject), ".")
	index, ok := s.generics[base]
	if !ok {
		return fmt.Errorf("subject %q is not one of the signature's type parameters", r.Subject)
	}
	if hasAssoc && strings.Contains(assoc, ".") {
		return fmt.Errorf("subject %q is a member of a member; a path of more than one component is unmeasured", r.Subject)
	}
	if err := s.appendProtocol(r.Protocol); err != nil {
		return err
	}
	if hasAssoc {
		if err := s.appendIdentifier(assoc); err != nil {
			return fmt.Errorf("associated type %q: %w", assoc, err)
		}
		s.raw("Rp" + genericParamIndex(index))
		return nil
	}
	s.raw("R" + genericParamIndex(index))
	return nil
}

// appendProtocol writes a reference to a protocol in requirement position: the
// module context and the name, with no nominal-kind letter, because the R that
// follows is what says it is a protocol.
func (s *symbol) appendProtocol(spelling string) error {
	i := strings.LastIndex(spelling, ".")
	if i <= 0 || i == len(spelling)-1 {
		return fmt.Errorf("protocol %q is not module-qualified", spelling)
	}
	module, name := spelling[:i], spelling[i+1:]
	if strings.Contains(module, ".") {
		return fmt.Errorf("protocol %q is nested", spelling)
	}
	if module == "Swift" {
		abbr, ok := abbreviation(name)
		if !ok {
			return fmt.Errorf("standard protocol %q has no measured abbreviation", spelling)
		}
		s.std(abbr)
		return nil
	}
	if err := s.appendModule(module); err != nil {
		return err
	}
	return s.appendIdentifier(name)
}

// genericParamIndex writes a reference to the type parameter at index i of
// depth zero, in the form a requirement uses. Measured: index 0 is z, index 1
// is _, index 2 is 0_.
func genericParamIndex(i int) string {
	if i == 0 {
		return "z"
	}
	return mangleIndex(i - 1)
}

// appendLabels writes the argument labels, which precede the signature.
//
// The all-wildcard case is not the empty string. A function whose labels are
// all "_" writes a single y where the label list would go, while one with any
// named label writes every label including the wildcards. A function with no
// parameters writes no label section at all. Measured against a compiled
// fixture: oneInt(_:) is yS2i and mixed(_:flag:) is _4flagS2i_Sbt, with no y.
func (s *symbol) appendLabels(params, labels []string) error {
	if len(params) == 0 {
		return nil
	}
	if labelsAllWildcard(labels) {
		s.raw("y")
		return nil
	}
	for _, l := range labels {
		if l == "" {
			s.raw("_")
			continue
		}
		if err := s.appendIdentifier(l); err != nil {
			return fmt.Errorf("label %q: %w", l, err)
		}
	}
	return nil
}

// VariadicElement returns the element spelling of a variadic parameter, T...,
// and whether the spelling is one. The ellipsis is a parameter's property
// rather than a type's: there is no type "Int...", so a caller that holds a
// parameter spelling asks here before treating it as a type.
func VariadicElement(param string) (string, bool) {
	s := strings.TrimSpace(param)
	elem, ok := strings.CutSuffix(s, "...")
	if !ok {
		return "", false
	}
	elem = strings.TrimSpace(elem)
	if elem == "" {
		return "", false
	}
	return elem, true
}

// appendSignature writes the result and the parameter list.
//
// The order is result first, then parameters, which is the reverse of how a
// declaration reads and is a common source of a symbol that looks right. A
// parameter list of two or more separates its first element from the rest with
// a single underscore and closes with t; the underscore does not repeat per
// element. threeInts measures as S2i_S2it, not S2i_Si_Sit.
func (s *symbol) appendSignature(result string, params, labels []string) error {
	if result == "" {
		// Void is the empty tuple, spelled y in result position.
		s.raw("y")
	} else if OpaqueResult(result) {
		// An opaque result names no type. The signature says only that
		// there is one; the underlying type lives in the opaque type
		// descriptor emitted beside the symbol, which is this symbol
		// with QOMQ appended. Measured on swiftfixture's
		// t2bxOpaqueDirect, t2bxOpaqueIndirect, t2bxOpaqueOwned and
		// makeOpaqueValue, all of which mangle as yQrSiF.
		//
		// Qr is written raw rather than through the type encoder,
		// which refuses the spelling: "some P" is not a reference to a
		// type and has no place in argument position, where the same
		// spelling is a generic parameter with a requirement and
		// mangles as a generic signature instead.
		s.raw("Qr")
	} else if err := s.appendTypeSpelling(result); err != nil {
		return fmt.Errorf("result: %w", err)
	}
	return s.appendParams(params, labels)
}

// appendParams writes the argument list of a function or an initializer.
//
// A parameter list of two or more separates its first element from the rest
// with a single underscore and closes with t; the underscore does not repeat
// per element. threeInts measures as S2i_S2it, not S2i_Si_Sit.
// ownershipMarker splits an ownership modifier off a parameter spelling and
// returns the marker the symbol carries for it, together with the spelling the
// type encoder sees.
//
// The four spellings do not fall into two groups the way the calling
// convention does. Measured against the compiler on a resilient two-module
// fixture, one declaration per row, read with nm -gU:
//
//	ownPlain(_ v: OwnRes)                 $s6OwnLib8ownPlainySiAA0A3ResVF
//	ownBorrowing(_ v: borrowing OwnRes)   $s6OwnLib12ownBorrowingySiAA0A3ResVF
//	ownShared(_ v: __shared OwnRes)       $s6OwnLib9ownSharedySiAA0A3ResVhF
//	ownOwned(_ v: __owned OwnRes)         $s6OwnLib8ownOwnedySiAA0A3ResVnF
//	ownConsuming(_ v: consuming OwnRes)   $s6OwnLib12ownConsumingySiAA0A3ResVnF
//
// So borrowing carries NO marker and mangles exactly as a plain parameter
// does, while __shared carries h; __owned and consuming both carry n. The two
// pairs a reader expects — (plain, borrowing) against (__shared) and (__owned,
// consuming) — are not the pairs the mangling makes, and swift-demangle prints
// ownBorrowing and ownPlain identically, so the demangled form cannot be used
// to check this.
//
// The marker sits exactly where inout's z sits: after the parameter's own type
// and before the tuple separator. Measured, ownTwo(_ a: __shared OwnRes, _ b:
// __owned OwnRes) is $s6OwnLib6ownTwoySiAA0A3ResVh_ADntF.
//
// This is not a corner. Foundation.URL.init(fileURLWithPath:) takes a
// __shared String, so its symbol is
// $s10Foundation3URLV15fileURLWithPathACSSh_tcfC; the same symbol without the
// h is well formed, demangles to a plausible declaration, and dlsym resolves
// it to nothing.
func ownershipMarker(p string) (marker, rest string) {
	for _, m := range []struct{ spelling, marker string }{
		{"__shared ", "h"},
		{"__owned ", "n"},
		{"consuming ", "n"},
		{"borrowing ", ""},
	} {
		if r, ok := strings.CutPrefix(p, m.spelling); ok {
			return m.marker, strings.TrimSpace(r)
		}
	}
	return "", p
}

func (s *symbol) appendParams(params, labels []string) error {
	if len(params) == 0 {
		// No parameters is the empty tuple in argument position.
		s.raw("y")
		return nil
	}
	variadic := false
	for i, p := range params {
		isInOut := false
		if rest, ok := strings.CutPrefix(p, "inout "); ok {
			// inout is a parameter convention, not a type, so the
			// spelling carries it the way @escaping does and the
			// type encoder never sees it. Measured against the
			// compiler on internal/fixture/fixture.swift:
			//
			//	incrementScalarInout(_ val: inout Int)
			//	  $s12swiftfixture20incrementScalarInoutyySizF
			//	swiftinoutxAddTo(_ val: inout Int, amount: Int)
			//	  $s12swiftfixture16swiftinoutxAddTo_6amountySiz_SitF
			//	updatePointInout(_ p: inout ResilientPoint, ...)
			//	  $s12swiftfixture16updatePointInout_2dx2dyyAA09ResilientC0Vz_S2itF
			//
			// z follows the parameter's own type and precedes the
			// tuple separator, so it sits inside the parameter list
			// where K sits outside it. A lone inout parameter with a
			// wildcard label stays bare — SizF, not Siz_tF — so the
			// marker does not force the one-element tuple form.
			isInOut, p = true, strings.TrimSpace(rest)
		}
		ownership, rest := ownershipMarker(p)
		p = rest
		if isInOut && ownership != "" {
			return fmt.Errorf("parameter %q: inout carries its own convention and cannot also be spelled shared or owned", params[i])
		}
		elem, isVariadic := VariadicElement(p)
		if isVariadic {
			// A Swift variadic is not a C variadic. The callee takes
			// one Array, and the mangling says so with the element
			// type followed by d, the tuple element's variadic
			// marker. Measured against the compiler: (_ xs: Int...)
			// is S2id_t, where [Int] would be ySaySiG.
			variadic = true
			p = elem
		}
		if isInOut && isVariadic {
			return fmt.Errorf("parameter %q: a variadic cannot be inout", params[i])
		}
		if err := s.appendTypeSpelling(p); err != nil {
			return fmt.Errorf("parameter %q: %w", p, err)
		}
		if isVariadic {
			s.raw("d")
		}
		if isInOut {
			s.raw("z")
		}
		if ownership != "" {
			s.raw(ownership)
		}
		if i == 0 && len(params) > 1 {
			s.raw("_")
		}
	}
	if len(params) == 1 {
		// A lone parameter is bare only when its label is the wildcard.
		// Give it a name and it becomes a one-element tuple: oneInt(_:)
		// measures as yS2i, while oneLabelOnly(value:) is 5valueS2i_t.
		// A variadic parameter is a one-element tuple whatever its label
		// is, because the marker it carries is a tuple element's:
		// variadicInts(_:) measures as yS2id_t. So is a parameter that is
		// itself a tuple, whatever its label: measured, one declaration
		// per row,
		//
		//	m2.g(_ x: Int)             $s2m21gyySiF
		//	m2.h(_ t: (Int, Int))      $s2m21hyySi_Sit_tF
		//	m2.k(_ t: (a: Int, b: Int) $s2m21kyySi1a_Si1bt_tF
		if !labelsAllWildcard(labels) || variadic || tupleSpelling(params[0]) {
			s.raw("_t")
		}
		return nil
	}
	s.raw("t")
	return nil
}

// An Init is an initializer declaration to be mangled. Structs and classes
// only: enum payload construction has a different ownership and calling
// convention and is not mangled here.
type Init struct {
	// Module is the module the declaration mangles in; see [Func.Module].
	Module string
	// Nominal is the type being initialized, written "Outer.Inner" when it
	// is nested. TypeKinds must give the kind of each enclosing type.
	Nominal     string
	NominalKind Nominal
	// Labels are the argument labels, parallel to Params. An empty string
	// is the "_" wildcard label.
	Labels []string
	// Params are the parameter types, spelled as the interface spells them.
	Params []string
	// TypeKinds gives the nominal kind of every type of Module's own that
	// Nominal's enclosing context or Params names; see [Func.TypeKinds].
	TypeKinds map[string]Nominal
	// Throws is whether the initializer is declared throws. K closes the
	// signature ahead of the cfC suffix. Measured, one declaration per row,
	// on a module m built with -enable-library-evolution:
	//
	//	m.S.init(base: Int) throws  (struct) $s1m1SV4baseACSi_tKcfC
	//	m.C.init(base: Int) throws  (class)  $s1m1CC4baseACSi_tKcfC
	Throws bool
	// Failable is whether the initializer is failable (init?), returning
	// an Optional of the instance.
	Failable bool
}

// MangleInitializer returns the allocating entry point for a resilient
// struct initializer. The initializer's result is the nominal value in an
// indirect result buffer, so its suffix is distinct from an ordinary method.
func MangleInitializer(in Init) (string, error) {
	if in.NominalKind != Struct && in.NominalKind != Class {
		return "", fmt.Errorf("mangle initializer %s.%s: unsupported nominal kind %q", in.Module, in.Nominal, string(in.NominalKind))
	}
	if in.Module == "" || in.Nominal == "" {
		return "", fmt.Errorf("mangle initializer: missing module or nominal type")
	}
	if len(in.Labels) != len(in.Params) {
		return "", fmt.Errorf("mangle initializer %s.%s: %d labels for %d parameters", in.Module, in.Nominal, len(in.Labels), len(in.Params))
	}
	s := newSymbol(in.TypeKinds)
	t, err := nominalType(in.Module, in.Nominal)
	if err != nil {
		return "", fmt.Errorf("mangle initializer %s.%s: %w", in.Module, in.Nominal, err)
	}
	key := "ty:" + t.String()
	if err := s.appendNominalDecl(t, in.NominalKind, key); err != nil {
		return "", fmt.Errorf("mangle initializer %s.%s: %w", in.Module, in.Nominal, err)
	}
	if err := s.appendLabels(in.Params, in.Labels); err != nil {
		return "", fmt.Errorf("mangle initializer %s.%s: %w", in.Module, in.Nominal, err)
	}
	// The initializer's result is the nominal itself, which the receiver
	// context already gave an entity index, so it is a back-reference. A
	// failable initializer returns an Optional of it, and that Optional is
	// written as a type rather than as the nominal followed by a raw Sg:
	// Optional<Nominal> takes an entity index of its own, so a parameter of
	// the same type later in the signature is a back-reference to it.
	// Measured against the compiler, both rows Foundation.URL:
	//
	//	init?(string:relativeTo: URL?)  ...6string10relativeToACSgSSh_AFhtcfC
	//	init?(string:)                  ...6stringACSgSSh_tcfC
	//
	// The second row is what the raw atom also produced, so the two already
	// bound failable initializers do not move; the first is the one the raw
	// atom spelled ACSgh instead of AFh, and that spelling resolves to
	// nothing in the Foundation image.
	result := t
	if in.Failable {
		result = stype{module: "Swift", name: "Optional", args: []stype{t}}
	}
	if err := s.appendType(result); err != nil {
		return "", fmt.Errorf("mangle initializer %s.%s: result: %w", in.Module, in.Nominal, err)
	}
	if err := s.appendParams(in.Params, in.Labels); err != nil {
		return "", fmt.Errorf("mangle initializer %s.%s: %w", in.Module, in.Nominal, err)
	}
	if in.Throws {
		s.raw("K")
	}
	s.raw("cfC")
	return s.build(), nil
}

// MangleEnumCase returns the enum case descriptor symbol for a case that
// carries no payload. The descriptor is what a resilient enum exports for the
// case; a fragile build emits none, so the fixture behind the measurement is
// built with -enable-library-evolution.
//
// The case's entity is its constructor, the function (Enum.Type) -> Enum, so
// the symbol carries a whole function signature in which both types are
// back-references to the enum declaration written a moment earlier. Measured,
// one declaration per row:
//
//	nfx.OS.iOS                     $s3nfx2OSO01iB0yA2CmFWC
//	nfx.NDArray.ScalarType.f32     $s3nfx7NDArrayV10ScalarTypeO3f32yA2EmFWC
//
// Only a top-level enum is mangled here: a nested one needs its enclosing
// declarations and their kinds, which this signature does not carry.
func MangleEnumCase(module, enumName, caseName string) (string, error) {
	if module == "" || enumName == "" || caseName == "" {
		return "", fmt.Errorf("mangle enum case: missing module, enum or case name")
	}
	if strings.Contains(enumName, ".") {
		return "", fmt.Errorf("mangle enum case %s.%s.%s: a nested enum is not mangled here", module, enumName, caseName)
	}
	s := newSymbol(nil)
	t := stype{module: module, name: enumName}
	key := "ty:" + t.String()
	if err := s.appendNominalDecl(t, Enum, key); err != nil {
		return "", fmt.Errorf("mangle enum case %s.%s.%s: %w", module, enumName, caseName, err)
	}
	if err := s.appendIdentifier(caseName); err != nil {
		return "", fmt.Errorf("mangle enum case %s.%s.%s: %w", module, enumName, caseName, err)
	}
	// The constructor's one parameter is unlabelled, its result is the
	// enum, and its parameter is the enum's metatype.
	s.raw("y")
	if err := s.appendType(t); err != nil {
		return "", fmt.Errorf("mangle enum case %s.%s.%s: result: %w", module, enumName, caseName, err)
	}
	if err := s.appendType(t); err != nil {
		return "", fmt.Errorf("mangle enum case %s.%s.%s: metatype: %w", module, enumName, caseName, err)
	}
	s.raw("mFWC")
	return s.build(), nil
}

// MangleNestedEnumCase is [MangleEnumCase] for an enum nested in other
// declarations, "Outer.Inner". kinds gives the nominal kind of each enclosing
// declaration, keyed by its module-qualified spelling, as [Func.TypeKinds]
// does; the enum itself is written as an enum whatever kinds says.
//
// The shape is the top-level one with the enclosing declarations written
// first, and both types of the constructor are back-references to the enum,
// so the reference index grows with the nesting depth. Measured:
//
//	WordSub.NDArray.ScalarType.f32             $s7WordSub7NDArrayV10ScalarTypeO3f32yA2EmFWC
//	Foundation.URL.FormatStyle.Component.host  $s10Foundation3URLV11FormatStyleV9ComponentO4hostyA2GmFWC
//	Foundation.URL.DirectoryHint.isDirectory   $s10Foundation3URLV13DirectoryHintO02isC0yA2EmFWC
func MangleNestedEnumCase(module, enumName, caseName string, kinds map[string]Nominal) (string, error) {
	if module == "" || enumName == "" || caseName == "" {
		return "", fmt.Errorf("mangle enum case: missing module, enum or case name")
	}
	t, err := nominalType(module, enumName)
	if err != nil {
		return "", fmt.Errorf("mangle enum case %s.%s.%s: %w", module, enumName, caseName, err)
	}
	s := newSymbol(kinds)
	key := "ty:" + t.String()
	if err := s.appendNominalDecl(t, Enum, key); err != nil {
		return "", fmt.Errorf("mangle enum case %s.%s.%s: %w", module, enumName, caseName, err)
	}
	if err := s.appendIdentifier(caseName); err != nil {
		return "", fmt.Errorf("mangle enum case %s.%s.%s: %w", module, enumName, caseName, err)
	}
	s.raw("y")
	if err := s.appendType(t); err != nil {
		return "", fmt.Errorf("mangle enum case %s.%s.%s: result: %w", module, enumName, caseName, err)
	}
	if err := s.appendType(t); err != nil {
		return "", fmt.Errorf("mangle enum case %s.%s.%s: metatype: %w", module, enumName, caseName, err)
	}
	s.raw("mFWC")
	return s.build(), nil
}

// stdlibNominals are the standard-library types with no single-letter
// abbreviation whose mangling a compiled fixture pins: swiftfixture's own
// symbols spell Int8, Int16, Int32 and Int64 as s4Int8V, s5Int16V, s5Int32V
// and s5Int64V. A type not listed here has no measured form and is an error.
var stdlibNominals = map[string]Nominal{
	"Int8":  Struct,
	"Int16": Struct,
	"Int32": Struct,
	"Int64": Struct,
	// UInt64 is s6UInt64V, and only UInt64: the unsigned widths are
	// added one at a time as a declaration needs one, because a mangling
	// nothing names is a guess carried as a fact. Measured against the
	// shipped framework's own export table --
	// `dyld_info -exports /System/Library/Frameworks/Foundation.framework/Foundation`
	// lists
	// _$s10Foundation17URLResourceValuesV14fileIdentifiers6UInt64VSgvg,
	// which is URLResourceValues.fileIdentifier.getter : Swift.UInt64?
	// and is the symbol this entry makes nameable. Without it that getter
	// refuses as an unresolved accessor, which reads as a symbol problem
	// and is a mangling one.
	"UInt64": Struct,
	// Hasher is s6HasherV: swiftfixture's HasherxPair.hash(into:) is
	// $s12swiftfixture11HasherxPairV4hash4intoys6HasherVz_tF, and the
	// stdlib's own entry points are $ss6HasherVABycfC (init()) and
	// $ss6HasherV8finalizeSiyF (finalize()).
	"Hasher": Struct,
}

// EncodeType encodes a type as it appears in a function signature.
//
// It accepts the spellings a .swiftinterface uses: a qualified "Swift.Int" or
// "Module.Type", or a bare "Int". A bare name that is not a stdlib
// abbreviation is an error rather than a guess, because a bare name gives no
// module and a symbol assembled from a guessed module names a declaration in
// the wrong place.
//
// Types this refuses are refused deliberately, and each is a shape
// swiftinterface already declines to bind: String and Array need construction
// nobody has wired to the generator, an existential needs a witness table, an
// optional needs the extra-inhabitant work, and a function type needs the
// callback tier.
func EncodeType(spelling string) (string, error) {
	s := strings.TrimSpace(spelling)
	if s == "" {
		return "", fmt.Errorf("empty type")
	}
	if strings.ContainsAny(s, "[](){}<>?!&") || strings.Contains(s, " -> ") {
		return "", fmt.Errorf("unsupported type %q", spelling)
	}
	if strings.HasPrefix(s, "any ") || strings.HasPrefix(s, "some ") ||
		strings.HasPrefix(s, "inout ") || strings.HasPrefix(s, "borrowing ") {
		return "", fmt.Errorf("unsupported type %q", spelling)
	}

	module, name := "", s
	if i := strings.LastIndex(s, "."); i != -1 {
		module, name = s[:i], s[i+1:]
	}
	// A nested type such as Swift.String.Index names a type this cannot
	// place: the context is the outer type, not the module, and encoding
	// it as a module member would name a declaration that does not exist.
	if strings.Contains(module, ".") {
		return "", fmt.Errorf("nested type %q", spelling)
	}

	if module == "" || module == "Swift" {
		if abbr, ok := abbreviation(name); ok {
			return abbr, nil
		}
		if module == "" {
			return "", fmt.Errorf("unqualified type %q", spelling)
		}
		if kind, ok := stdlibNominals[name]; ok {
			return encodeNominal("Swift", name, kind, nil)
		}
	}
	// A type outside the stdlib needs its nominal kind to mangle, and a
	// type spelling does not carry one. Refusing is the direction to err:
	// guessing struct is what made the previous mangler emit symbols for
	// classes that do not exist.
	return "", fmt.Errorf("type %q needs a nominal kind", spelling)
}

// tupleSpelling reports whether a parameter spelling names a tuple. An
// unparseable spelling is not one: the type encoder refuses it with its own
// message, which is more use than this function's boolean.
func tupleSpelling(param string) bool {
	t, err := parseType(param)
	return err == nil && t.name == "" && len(t.fn) == 0 && len(t.elems) > 0
}

// labelsAllWildcard reports whether every argument label is the wildcard. A
// nil Labels means the caller supplied none, which is all-wildcard.
func labelsAllWildcard(labels []string) bool {
	for _, l := range labels {
		if l != "" {
			return false
		}
	}
	return true
}

// OpaqueResult reports whether a result spelling is an opaque result type,
// "some P". Such a result mangles as Qr and its underlying type is recovered
// at run time from the opaque type descriptor beside the symbol, never from
// the spelling.
func OpaqueResult(result string) bool {
	return strings.HasPrefix(strings.TrimSpace(result), "some ")
}

// AsyncFunctionPointer is the symbol of the async function pointer the
// compiler exports beside an async declaration: the declaration's own symbol
// with Tu appended.
//
// The two are used for different things and both are needed. The caller
// branches to the direct entry; the async function pointer is where the frame
// size comes from, and that size is per-callee and not derivable from the
// signature. For a non-final class method, an actor method or a protocol
// requirement the direct pair is not exported at all and the callable pair is
// Tj plus TjTu, whose declared sizes differ from the direct pair's -- which is
// why this function is not the whole answer for those shapes and they are
// refused rather than mangled through it.
func AsyncFunctionPointer(symbol string) string { return symbol + "Tu" }
