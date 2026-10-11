package swiftgen

import (
	"fmt"
	"strings"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

// staticGetterOwned reports whether the static-getter path owns d.
//
// It owns every static property the classifier admitted, which is the shape
// this path exists for. It also owns one it did not admit: a static property no
// receiver wrapper can claim, because the alternative for those is the
// top-level binding path, whose first answer for anything that is not a
// function is "not a function; only functions are bound" -- a true sentence
// that names the wrong thing. A static property of an extension whose target
// module was never read should say that, and here it does.
//
// A static property of a type this module declares stays with the receiver
// path when the classifier refused it, so its refusal reads as it did before.
func staticGetterOwned(d *swiftinterface.Decl) bool {
	if d.Kind != swiftinterface.KindVar || !d.IsStatic {
		return false
	}
	return d.Verdict == swiftinterface.VerdictDirect || receiverMemberOf(d) == ""
}

// staticMethodOwned reports whether the static-method path owns d: a static,
// synchronous method of a non-generic, non-frozen struct or enum, which is
// the shape docs/specs/static-surface-by-metadata-2026-09-02.md measured.
//
// The classifier marks every static method metatype-self and leaves it to the
// receiver path, which has no receiver value to offer it. A class's static
// method is left there too: its self register carries the class metatype,
// which is the one static shape whose register the callee may read, and no
// generated call to one has been measured. A protocol's is a requirement.
func (g *Generator) staticMethodOwned(d *swiftinterface.Decl) bool {
	if d.Kind != swiftinterface.KindFunc || !d.IsStatic || d.IsAsync ||
		d.Verdict != swiftinterface.VerdictMetatypeSelf || receiverMemberOf(d) == "" {
		return false
	}
	// Bool inout storage is measured on the synchronous top-level Void
	// route. A static method has not acquired its own copyback witness.
	for _, p := range d.Params {
		if p.InOut && g.resolveAlias(p.Type) == "Swift.Bool" {
			return false
		}
	}
	if d.ParentFrozen || d.ParentGeneric {
		return false
	}
	_, _, kind, why := g.staticGetterReceiver(d)
	return why == "" && (kind == swiftmangle.Struct || kind == swiftmangle.Enum)
}

// bindStaticMethod binds a static method of a struct or an enum.
//
// Measured against the compiler's own caller on a resilient struct and on an
// enum (docs/specs/static-surface-by-metadata-2026-09-02.md): a static method
// of either takes no self register at all. Its metatype is thin and has no
// runtime representation, so the caller writes x20 for nothing; what the caller
// does do, for a method answering the struct itself, is call the type's
// metadata accessor to size the buffer whose address goes in x8. A final
// class's static method is the opposite shape -- its caller calls the accessor
// and moves the answer into x20 -- and it is not admitted here.
//
// The metadata is acquired and placed in x20 anyway, the way the static getter
// does, so that the two static shapes make one call and a host on which the
// accessor does not resolve is a refusal rather than a zero word. Nothing rests
// on the register being dead. The arguments and the result take the top-level
// function's lowering, which is the same lowering with a nominal context added
// to the symbol.
func (g *Generator) bindStaticMethod(d *swiftinterface.Decl) (Binding, string) {
	nominal, nominalModule, kind, why := g.staticGetterReceiver(d)
	if why != "" {
		return Binding{}, why
	}
	if kind != swiftmangle.Struct && kind != swiftmangle.Enum {
		return Binding{}, "static method of " + string(kind) + " " + nominal + "; only a struct's and an enum's take no self register"
	}
	if strings.Contains(nominal, ".") && !g.valueChainType(nominal) && kind == swiftmangle.Struct {
		return Binding{}, "nested receiver " + nominal + " is not a resilient struct"
	}
	module := g.manglingModuleOf(d)
	if d.Scope == swiftinterface.ScopeExtension {
		module = g.extensionManglingModuleOf(d)
	}
	if module == "" {
		return Binding{}, "@_originallyDefinedIn names more than one module; which one the symbol uses was not read"
	}
	meta, why := g.staticGetterMetadata(nominalModule, nominal, kind)
	if why != "" {
		return Binding{}, why
	}
	context := &staticContext{
		nominal:       nominal,
		nominalModule: nominalModule,
		kind:          kind,
		module:        module,
		metadata:      meta,
	}
	if binding, why, ok := g.bindBookmarkWrite(d, context); ok {
		return binding, why
	}
	if binding, why, ok := g.bindBookmarkResourceValues(d, context); ok {
		return binding, why
	}
	if binding, why, ok := g.bindBookmarkRead(d, context); ok {
		return binding, why
	}
	return g.bindFunction(d, context)
}

// A staticContext is what a static method's binding carries that a top-level
// function's does not: the type the symbol names, the module the symbol
// mangles in, and the metadata whose word goes in the self register.
type staticContext struct {
	nominal       string
	nominalModule string
	kind          swiftmangle.Nominal
	module        string
	metadata      MetadataBinding
}

// bindStaticGetter binds the getter of a static property.
//
// It is the one member shape this generator emits a call for without a
// receiver wrapper, and the reason is that it needs no receiver value. A
// static member's self register carries type metadata rather than an instance,
// and on both admitted shapes that metadata is measured dead: the fixture's
// struct static members returned the same answer with self in {the correct
// metatype, 0, another type's metatype, 0xdeadbeef}, and on H27
// AIModelCache.default — a static let of a final class — returned the same
// singleton with self in {its own metatype, 0, another type's metatype, the
// instance}. The neighbouring shape that does read the register is a class var
// of a non-final class, which selects its override out of it alone and is
// refused by name.
//
// The metadata is acquired and placed anyway. Nothing here rests on the
// register being dead — that measurement bounds the risk, it is not the
// contract — so the call is made the way the Swift compiler's own caller makes
// a call that does read it: the type's metadata accessor is resolved beside the
// getter, called first, and its answer goes in the self register. A host on
// which the accessor does not resolve is a refusal here rather than a zero word
// handed to Swift.
func (g *Generator) bindStaticGetter(d *swiftinterface.Decl) (Binding, string) {
	if d.Verdict != swiftinterface.VerdictDirect {
		return Binding{}, verdictReason(d)
	}
	if !goIdentifier(d.Name) {
		return Binding{}, "name is not spellable as a Go identifier"
	}
	nominal, nominalModule, kind, why := g.staticGetterReceiver(d)
	if why != "" {
		return Binding{}, why
	}
	if strings.Contains(nominal, ".") && !g.valueChainType(nominal) {
		return Binding{}, "nested receiver " + nominal + " is not a resilient struct"
	}
	// The module the symbol names. For a member written in an extension it
	// is the extension block's, which is what the extension-context
	// component of the symbol holds; for one written in the type's own body
	// it is the declaration's.
	module := g.manglingModuleOf(d)
	if d.Scope == swiftinterface.ScopeExtension {
		module = g.extensionManglingModuleOf(d)
	}
	if module == "" {
		return Binding{}, "@_originallyDefinedIn names more than one module; which one the symbol uses was not read"
	}

	result := strings.TrimSpace(d.Results[0])
	// A class-typed result is classified before the general path, which
	// would decline it for having no measured Go lowering -- true of the
	// class's storage and beside the point, because what crosses the
	// boundary is a reference and nothing else.
	s, reason, isClass := g.classRefShape(result)
	if !isClass {
		s, reason = g.shapeOf(result)
	}
	if reason != "" {
		return Binding{}, fmt.Sprintf("result type %q: %s", result, reason)
	}
	switch s.kind {
	case shapeDictionary, shapeSet:
		return Binding{}, fmt.Sprintf("result type %s is a hashed collection; reading one back means decoding native storage whose bucket order comes from the per-process hash seed", result)
	case shapeStruct:
	case shapeExistential, shapeOpaque:
		// Both come back through x8 into storage whose size this call
		// site does not lay out, and the static path has no wrapper to
		// own it. Refused by name rather than planned.
		return Binding{}, fmt.Sprintf("result type %s of a static property is returned indirectly; the static path allocates no result buffer", result)
	}

	mangleResult := result
	if d.ManglingModule != "" && (result == g.Module+"."+nominal || result == nominal) {
		mangleResult = nominalModule + "." + nominal
	}
	sym, err := swiftmangle.MangleAccessor(swiftmangle.Property{
		Module:        module,
		Nominal:       nominal,
		NominalKind:   kind,
		NominalModule: nominalModule,
		Name:          d.Name,
		Type:          mangleResult,
		TypeKinds:     g.manglingTypeKinds(nominalModule, nominal, []string{mangleResult}),
		Static:        true,
	}, swiftmangle.Get)
	if err != nil {
		return Binding{}, "cannot be mangled: " + err.Error()
	}
	if ok, why := d.MacOSAvailability(g.MinimumMacOS); !ok {
		return Binding{}, "unavailable: " + why
	}
	// The gate of record, for both symbols. The metadata accessor is a
	// second symbol this call needs and it is resolved here, so that a host
	// exporting the getter and not the accessor is a refusal rather than a
	// call made with a zero self register.
	if err := g.Probe(sym); err != nil {
		return Binding{}, "symbol " + sym + " does not resolve: " + err.Error()
	}
	meta, why := g.staticGetterMetadata(nominalModule, nominal, kind)
	if why != "" {
		return Binding{}, why
	}

	var owned OwnedValue
	if s.kind == shapeStruct && !s.frozen {
		var ok bool
		owned, ok = g.ownedValueFor(result)
		if !ok {
			return Binding{}, fmt.Sprintf("result type %s is resilient but its metadata accessor is unavailable", s.structName)
		}
	}
	plan := swiftcall.Plan{
		Symbol: sym,
		Self:   swiftcall.SelfMetatype,
		Result: planResultShape(s),
	}
	if owned.TypeName != "" {
		plan.IndirectResult = true
	}
	if err := plan.Validate(); err != nil {
		return Binding{}, "no executable call plan: " + err.Error()
	}
	binding := Binding{
		GoName:        receiverGoName(nominal) + exportedName(d.Name),
		SwiftName:     d.Name,
		SwiftReceiver: nominalModule + "." + nominal,
		Symbol:        sym,
		Result:        s.goType,
		ResultShape:   s,
		Metadata:      []MetadataBinding{meta},
		SelfMetatype:  true,
		Plan:          plan,
	}
	if owned.TypeName != "" {
		binding.Result = "*" + owned.GoName
		binding.ValueResult = owned.TypeName
		binding.ValueResultGo = owned.GoName
		binding.OwnedValue = owned
	}
	return binding, ""
}

// staticGetterReceiver names the type the property is a static member of: its
// name, the module declaring it, and its nominal kind, which is the letter the
// symbol carries after the name.
//
// The kind is read, never inferred. For a member of a type's own body it comes
// from that type's declaration in this interface; for a member of an extension
// it is what resolved the extension's provenance, which for a foreign type is
// the declaring module's own interface.
func (g *Generator) staticGetterReceiver(d *swiftinterface.Decl) (nominal, module string, kind swiftmangle.Nominal, why string) {
	switch d.Scope {
	case swiftinterface.ScopeType:
		if !d.ParentPublic || !isClientVisible(d.ParentType) {
			return "", "", "", "parent type " + d.ParentType + " is not client-visible"
		}
		k, ok := g.nominalKind(d.ParentType)
		if !ok {
			return "", "", "", "no top-level declaration of this module names " + d.ParentType + ", so its nominal kind was not read"
		}
		if k != swiftmangle.Struct && k != swiftmangle.Class && k != swiftmangle.Enum {
			return "", "", "", "static property of " + string(k) + " " + d.ParentType + "; only a struct's, an enum's and a final class's are measured"
		}
		if k == swiftmangle.Class && !d.ParentFinal {
			return "", "", "", "static property of non-final class " + d.ParentType + "; only a final class's is measured"
		}
		return d.ParentType, g.manglingModuleOf(d), k, ""
	case swiftinterface.ScopeExtension:
		if !d.ExtensionResolved {
			return "", "", "", "member of extension " + d.ScopeName + "; " + d.ExtensionResolutionWhy
		}
		// Both extension resolvers refuse a non-final class before they
		// record a kind, so a class that reached here is final.
		kind := swiftmangle.Struct
		switch d.ExtensionNominalKind {
		case swiftinterface.KindStruct:
		case swiftinterface.KindClass:
			kind = swiftmangle.Class
		case swiftinterface.KindEnum:
			// K1. Only the local resolver ever records an enum, so
			// reaching here means a same-module extension, which
			// writes no extension-context component: the enum's
			// letter appears once, as the nominal's own O.
			kind = swiftmangle.Enum
		default:
			return "", "", "", "static property of extension of " + string(d.ExtensionNominalKind) + " " +
				d.ExtensionNominal + "; only a struct's, an enum's and a final class's are measured"
		}
		module := d.ExtensionModule
		if module == "" {
			module = g.Module
		}
		return d.ExtensionNominal, module, kind, ""
	}
	return "", "", "", "static property at " + string(d.Scope) + " scope has no enclosing type"
}

// staticGetterMetadata is the metadata acquisition whose answer goes in the
// self register. It is one call with no generic arguments: the request travels
// in x0, which the carrier zeroes, and zero is the complete-metadata request.
func (g *Generator) staticGetterMetadata(module, nominal string, kind swiftmangle.Nominal) (MetadataBinding, string) {
	sym, err := swiftmangle.MangleMetadataAccessor(module, nominal, kind, g.manglingTypeKinds(module, nominal, nil))
	if err != nil {
		return MetadataBinding{}, "metadata accessor cannot be mangled: " + err.Error()
	}
	if err := g.Probe(sym); err != nil {
		return MetadataBinding{}, "metadata accessor " + sym + " does not resolve: " + err.Error()
	}
	plan := swiftcall.Plan{
		Symbol: sym,
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	}
	if err := plan.Validate(); err != nil {
		return MetadataBinding{}, "no executable metadata plan: " + err.Error()
	}
	typ := module + "." + nominal
	return MetadataBinding{Type: typ, GoName: metadataGoName(typ), Symbol: sym, Plan: plan}, ""
}

func isClientVisible(name string) bool {
	if name == "" {
		return false
	}
	for _, part := range strings.Split(name, ".") {
		if part == "" || strings.HasPrefix(part, "_") {
			return false
		}
	}
	return true
}
