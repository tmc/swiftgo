package swiftgen

import (
	"fmt"
	"strings"

	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

const receiverInheritanceReason = "receiver parent has inheritance or conformance"

// receiverRefusalReasons is deliberately a post-pass. The emission loop keeps
// its first-reason control flow, while this pass asks the receiver predicates
// for the blockers it can evaluate independently. It is intentionally scoped
// to receiver blockers; other refusal paths are entangled with binding
// construction and are not claimed here.
func (g *Generator) receiverRefusalReasons(d *swiftinterface.Decl, first string, naming map[*swiftinterface.Decl]string) []string {
	reasons := []string{first}
	if receiverMemberOf(d) == "" {
		return reasons
	}
	if d.ParentHasInheritance && !d.ParentHasClassInheritance {
		if !containsString(reasons, receiverInheritanceReason) {
			reasons = append(reasons, receiverInheritanceReason)
		}
		if downstream := g.receiverRefusalWithConformance(d, naming); downstream != "" && !containsString(reasons, downstream) {
			reasons = append(reasons, downstream)
		}
	}
	return reasons
}

func (g *Generator) receiverRefusalWithConformance(d *swiftinterface.Decl, naming map[*swiftinterface.Decl]string) string {
	if naming[d] != "" {
		return naming[d]
	}
	if d.Scope == swiftinterface.ScopeExtension {
		return g.extensionMemberRefusal(d)
	}
	return g.receiverRefusalKind(d, true)
}

// conformanceSoleRefusal answers the useful counterfactual directly: if the
// conformance/inheritance admission were lifted, would the declaration reach
// a receiver binding? It intentionally does not claim that a future admission
// will lower successfully.
func (g *Generator) conformanceSoleRefusal() int {
	count := 0
	receivers, _ := g.receiverBindings()
	for i := range g.Decls {
		d := &g.Decls[i]
		if receiverMemberOf(d) == "" || !d.ParentHasInheritance || d.ParentHasClassInheritance ||
			g.conformingReceiverAdmitted(d.ParentType) || g.valueChain(d.ParentType) {
			continue
		}
		for _, receiver := range receivers {
			if receiver.TypeName == receiverMemberOf(d) && receiverDeclAccepted(receiver, d) {
				count++
				break
			}
		}
	}
	return count
}

// resilientResultSoleRefusal is zero after resilient-result admission. Commit
// 28d9217 preserves the pre-admission accepted-index counterfactual and its
// movement tooth; there is no refusal gate left for an alternate run to lift.
func (g *Generator) resilientResultSoleRefusal(_ []AcceptedDeclaration) (int, error) {
	return 0, nil
}

func classDispatchDeclKind(d swiftinterface.Decl, kind classDispatchSole) bool {
	switch kind {
	case classDispatchMethod:
		return d.Kind == swiftinterface.KindFunc
	case classDispatchProperty:
		return d.Kind == swiftinterface.KindVar
	case classDispatchSubscript:
		return d.Kind == swiftinterface.KindSubscript
	default:
		return false
	}
}

func (g *Generator) classDispatchSoleRefusal(current []AcceptedDeclaration, kind classDispatchSole) (int, error) {
	base := *g
	base.measureOnly = true
	base.skipSoleMetrics = true
	base.measureClassDispatch = classDispatchNone
	base.measureClassReceiver = false
	baseRes, err := base.Generate()
	if err != nil {
		return 0, err
	}
	alt := *g
	alt.measureClassDispatch = kind
	alt.measureClassReceiver = true
	alt.skipSoleMetrics = true
	alt.measureOnly = true
	altRes, err := alt.Generate()
	if err != nil {
		return 0, err
	}
	seen := make(map[int]bool, len(baseRes.Accepted))
	for _, a := range baseRes.Accepted {
		seen[a.Index] = true
	}
	count := 0
	for _, a := range altRes.Accepted {
		if !seen[a.Index] && classDispatchDeclKind(g.Decls[a.Index], kind) {
			count++
		}
	}
	return count, nil
}

func (g *Generator) classReceiverSoleRefusal(current []AcceptedDeclaration, kind classDispatchSole) (int, error) {
	base := *g
	base.measureOnly = true
	base.skipSoleMetrics = true
	base.measureClassDispatch = classDispatchNone
	base.measureClassReceiver = false
	baseRes, err := base.Generate()
	if err != nil {
		return 0, err
	}
	alt := *g
	alt.measureClassDispatch = kind
	alt.measureClassReceiver = true
	alt.skipSoleMetrics = true
	alt.measureOnly = true
	altRes, err := alt.Generate()
	if err != nil {
		return 0, err
	}
	seen := make(map[int]bool, len(baseRes.Accepted))
	for _, a := range baseRes.Accepted {
		seen[a.Index] = true
	}
	count := 0
	for _, a := range altRes.Accepted {
		if !seen[a.Index] && classDispatchDeclKind(g.Decls[a.Index], kind) {
			count++
		}
	}
	return count, nil
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func validateAccounting(total int, res *Result) error {
	if len(res.Accepted)+len(res.Refused) != total {
		return fmt.Errorf("declaration accounting: %d accepted + %d refused != %d total", len(res.Accepted), len(res.Refused), total)
	}
	seen := make([]bool, total)
	for _, a := range res.Accepted {
		if a.Identity == "" {
			return fmt.Errorf("declaration accounting: accepted index %d has no identity", a.Index)
		}
		if a.Index < 0 || a.Index >= total || seen[a.Index] {
			return fmt.Errorf("declaration accounting: invalid or duplicate accepted index %d", a.Index)
		}
		seen[a.Index] = true
	}
	for _, r := range res.Refused {
		if r.Identity == "" || r.Name == "" || strings.TrimSpace(r.Reason) == "" {
			return fmt.Errorf("declaration accounting: refused index %d has unnamed refusal", r.Index)
		}
		if r.Index < 0 || r.Index >= total || seen[r.Index] {
			return fmt.Errorf("declaration accounting: invalid or duplicate refused index %d", r.Index)
		}
		seen[r.Index] = true
	}
	for i, ok := range seen {
		if !ok {
			return fmt.Errorf("declaration accounting: missing index %d", i)
		}
	}
	return nil
}

// receiverMemberOf is the nominal type a declaration is a member of, when the
// membership is one this package resolves: a declaration in the type's own
// body, or one in an extension whose provenance resolved. It is empty for
// everything else, including an extension whose target was not read — that
// declaration keeps the classifier's refusal rather than being reported as a
// receiver member the generator declined.
func receiverMemberOf(d *swiftinterface.Decl) string {
	if templateConstructorDecl(d) {
		return "URL.Template"
	}
	switch d.Scope {
	case swiftinterface.ScopeType:
		return d.ParentType
	case swiftinterface.ScopeExtension:
		if d.ExtensionResolved {
			return d.ExtensionNominal
		}
	}
	return ""
}

func (g *Generator) receiverRefusalNamed(d *swiftinterface.Decl, naming map[*swiftinterface.Decl]string) string {
	if why := naming[d]; why != "" {
		// A name the scheme could not make unique is a refusal of its
		// own, and it must be reported as one: the alternative is
		// binding whichever member of the set was reached first, which
		// is the wrong-answer failure the overload census warns about.
		return why
	}
	if d.Scope == swiftinterface.ScopeExtension {
		// Calendar.RecurrenceRule.End is already an owned receiver: its
		// accepted static `never` factory gives the generated wrapper storage,
		// and the extension's String description getter has a resolved symbol
		// and the same self-pointer convention as the type-body getter. Keep
		// this admission exact; other extension properties still require
		// their own construction and runtime evidence.
		if g.Module == "Foundation" && d.ExtensionNominal == "Calendar.RecurrenceRule.End" &&
			d.Name == "description" && d.Kind == swiftinterface.KindVar &&
			len(d.Results) == 1 && d.Results[0] == "Swift.String" &&
			len(d.Accessors) == 1 && d.Accessors[0] == "get" {
			return "property accessor is unresolved or unsupported"
		}
		// URL.Template.Value is an owned result of the measured text(String)
		// factory. Its concrete String description getter has the same
		// accessor convention as the other owned-value properties, and the
		// generated Value wrapper already carries its storage and metadata.
		// Keep this admission exact: other nested extension descriptions
		// still need their own construction and runtime controls.
		if g.Module == "Foundation" && d.ExtensionNominal == "URL.Template.Value" &&
			d.Name == "description" && d.Kind == swiftinterface.KindVar &&
			len(d.Results) == 1 && d.Results[0] == "Swift.String" &&
			len(d.Accessors) == 1 && d.Accessors[0] == "get" {
			return "property accessor is unresolved or unsupported"
		}
		return g.extensionMemberRefusal(d)
	}
	if nonFinalClassThunkMember(d) && !d.ParentHasClassInheritance {
		return "receiver parent has no usable initializer"
	}
	return g.receiverRefusalKind(d, g.conformingReceiverAdmitted(d.ParentType))
}

// extensionMemberRefusal says why a member of a resolved extension was not
// bound. The facts a body member carries about its enclosing nominal are not
// on an extension member, so the reason is composed from the extension's own
// provenance and from whether a wrapper for the extended type exists at all.
func (g *Generator) extensionMemberRefusal(d *swiftinterface.Decl) string {
	nominal := d.ExtensionNominal
	if d.Verdict == swiftinterface.VerdictMutatingSelf && d.IsMutating {
		// As in [Generator.receiverRefusalKind]: the verdict is a shape
		// the receiver pass binds past, and what it recorded is the cause.
		if why := g.declined[d]; why != "" {
			return why
		}
	}
	if d.Verdict != swiftinterface.VerdictDirect {
		return verdictReason(d)
	}
	switch d.Kind {
	case swiftinterface.KindInit:
		return g.extensionInitializerRefusal(d, nominal)
	case swiftinterface.KindSubscript:
		return verdictReason(d)
	}
	if d.IsStatic {
		return "static method of extension " + nominal + " is unsupported"
	}
	if d.IsMutating {
		if why := g.declined[d]; why != "" {
			return why
		}
		return "mutating method of extension " + nominal + " is unsupported"
	}
	if !g.receiverBound(nominal) {
		// The type's own body is what says the type may be wrapped and
		// what supplies the initializer the wrapper owns storage with. An
		// extension header says neither, so a type reachable only through
		// extensions is not wrapped and its members are refused here
		// rather than bound against a receiver that was assumed.
		return "member of extension " + nominal + "; no receiver wrapper is built for that type"
	}
	if why := g.formatStyleURLRefusal(d); why != "" {
		return why
	}
	if why := g.formatStyleBuilderRefusal(d); why != "" {
		return why
	}
	if why := g.declined[d]; why != "" {
		return why
	}
	return "method of extension " + nominal + " is ambiguous or unsupported"
}

// extensionInitializerRefusal says why an extension's initializer was not
// bound. The mangler is not the blocker: same-module extension initializers
// are bound in the SDK census, among them
// CoreML.ext:MLTensor.init(linearSpaceFrom:through:count:) and the
// SwiftUICore.ext:Spring initializers, so an extension member's symbol is
// named and resolved. How many is recorded and gated with the split below,
// not written here. What refuses a row is the constructor contract, asked
// here in the order the constructor path asks it.
//
// Over the SDK census the refused extension initializers split across the
// three clauses below plus the default. How many fall to each is deliberately
// not written here: a count in a doc comment is compared to nothing and drifts
// in the flattering direction. The counts live in the sha256-pinned record
// cmd/sdkcensus/testdata/classifier-retirement1819-v2.json, and
// TestExtensionInitializerSplitIsRecorded re-derives them from a live walk, so
// rewording a clause here without repinning that record reddens there.
//
// The residue the default reports is RealityFoundation materials whose
// initializer symbol is absent from the image. Saying that exactly would mean
// mangling and probing a second time in a refusal path, so the default says
// the weaker true thing instead.
func (g *Generator) extensionInitializerRefusal(d *swiftinterface.Decl, nominal string) string {
	for i, p := range d.Params {
		if _, why := g.paramShapeOf(p); why != "" {
			return fmt.Sprintf("parameter %d has type %q: %s", i, p.Type, why)
		}
	}
	// A wrapper is the storage a constructor initializes. Without one there
	// is nothing for the initializer to return, whatever its arguments are.
	if !g.receiverBound(nominal) {
		return "member of extension " + nominal + "; no receiver wrapper is built for that type"
	}
	// receiverParamShapesOf is narrower than paramShapeOf on purpose: a
	// constructor's arguments are the ones the wrapper can spend in a
	// register, not every type that has a measured lowering.
	if _, _, _, ok := g.receiverParamShapesOf(nominal, d.Params); !ok {
		return "initializer of extension " + nominal + "; a receiver constructor's arguments are the scalars, Bool, String and Optionals of those, and this parameter list is not"
	}
	if why := g.declined[d]; why != "" {
		return why
	}
	return "initializer is ambiguous or unsupported"
}

func receiverRefusal(d *swiftinterface.Decl, conformanceAdmitted bool) string {
	return (&Generator{}).receiverRefusalKind(d, conformanceAdmitted)
}

func nonFinalClassThunkMember(d *swiftinterface.Decl) bool {
	if d.ParentKind != swiftinterface.KindClass || d.IsFinal || d.ParentFinal {
		return false
	}
	switch d.Kind {
	case swiftinterface.KindFunc:
		return !d.IsStatic && !d.IsMutating && !d.IsThrows && d.Verdict == swiftinterface.VerdictDirect && goIdentifier(d.Name)
	case swiftinterface.KindVar:
		if d.IsStatic || len(d.Results) != 1 || strings.TrimSpace(d.Results[0]) != "Swift.Int" {
			return false
		}
		for _, a := range d.Accessors {
			if a == "_read" || a == "_modify" || a == "unsafeAddress" || a == "unsafeMutableAddress" {
				return false
			}
		}
		return true
	case swiftinterface.KindSubscript:
		return d.Verdict == swiftinterface.VerdictDirect
	default:
		return false
	}
}

// nonFinalClassThrowingMethod reports a throwing instance method of a
// non-final class. Such a method is reached through its dispatch thunk, and
// the aex fixture measured x20 and x21 together only on a direct symbol: a
// resilient struct's and a final class's. Whether the thunk relays x21
// unchanged was not read, so the shape is refused by name.
func nonFinalClassThrowingMethod(d *swiftinterface.Decl) bool {
	return d.Kind == swiftinterface.KindFunc && d.IsThrows && d.ParentKind == swiftinterface.KindClass && !d.IsFinal && !d.ParentFinal
}

func (g *Generator) nonFinalThrowingMethodAdmitted(d *swiftinterface.Decl) bool {
	if !nonFinalClassThrowingMethod(d) || d.IsAsync || d.IsStatic || d.IsMutating {
		return false
	}
	identity := declIdentity(d)
	for _, admitted := range g.NonFinalThrowingMethods {
		if admitted == identity {
			return true
		}
	}
	return false
}

// nonFinalClassReceiverThunk reports a non-final class method that may use a
// dispatch thunk in a receiver wrapper. Throwing methods require an exact
// declaration admission; the ordinary shape remains governed by the existing
// classifier.
func (g *Generator) nonFinalClassReceiverThunk(d *swiftinterface.Decl) bool {
	return nonFinalClassThunkMember(d) || g.nonFinalThrowingMethodAdmitted(d)
}

func unsupportedNonFinalClassFunction(d *swiftinterface.Decl) bool {
	return d.Kind == swiftinterface.KindFunc && d.ParentKind == swiftinterface.KindClass && !d.IsFinal && !d.ParentFinal && (d.IsStatic || d.Name == "make")
}

func (g *Generator) receiverRefusalKind(d *swiftinterface.Decl, conformanceAdmitted bool) string {
	if nominalKind(d.Kind) {
		// A nested type declaration is a member of its parent the way a
		// method is, so it reaches this switch; but it is not a callable,
		// and every arm below is about how a call would be made. The
		// reason is the one bindFunction gives a top-level nominal, so
		// the census reads both under one unreachable prefix instead of
		// counting 1,379 struct, enum, and class declarations behind
		// "receiver method is ambiguous or unsupported" and "receiver
		// parent is not a resilient struct".
		return "not a function; only functions are bound"
	}
	if d.Kind == swiftinterface.KindDeinit {
		return "deinitializer is not callable from Go"
	}
	if unsupportedNonFinalClassFunction(d) {
		return "non-final class function; metatype dispatch is unmeasured"
	}
	if d.Kind == swiftinterface.KindSubscript {
		if nonFinalClassThunkMember(d) && !d.ParentHasClassInheritance && (!g.measureOnly || g.measureClassDispatch == classDispatchSubscript) {
			return ""
		}
		// The classifier has already answered, from the interface's own
		// accessor lines and from the enclosing type's shape. Composing a
		// second spelling here is the #62 shape.
		if !(d.Kind == swiftinterface.KindSubscript && g.measureClassDispatch == classDispatchSubscript && d.ParentKind == swiftinterface.KindClass && !d.IsFinal && !d.ParentFinal) {
			return verdictReason(d)
		}
	}
	if d.Kind == swiftinterface.KindVar {
		if d.IsStatic {
			// A static property that reached here is one the
			// classifier refused: staticGetterOwned takes every one
			// it admitted. The classifier's reason names the
			// mechanism -- an inlinable body, a generic parent, an
			// Array result, a setter this does not call -- and a
			// blanket string here hid 544 of them in the SDK census
			// behind one sentence about the receiver.
			if d.Reason == "" {
				return "static receiver property is unsupported"
			}
			return verdictReason(d)
		}
		if len(d.Results) == 1 && strings.TrimSpace(d.Results[0]) == "Swift.Never" {
			// A getter typed Never does not return: the callee traps
			// after whatever it does, and the result registers hold
			// nothing a plan could read. That is a fact about the
			// declaration, not about a lowering this lacks, so it is
			// named apart from "unsupported property type".
			return noreturnResultReason
		}
		goRes, ok := propertyGoType(d.Results[0])
		_, isEnum := g.propertyEnumShape(d.Results[0])
		unsupportedType := len(d.Results) != 1 || !(isEnum || (ok && (goRes == "int" || goRes == "int64" || goRes == "string" || goRes == "bool" || goRes == "float64" || goRes == "float32" || goRes == "OptionalInt" || goRes == "OptionalInt64" || goRes == "OptionalUint64" || goRes == "OptionalString" || goRes == "OptionalBool" || goRes == "OptionalFloat64" || goRes == "OptionalFloat32" || goRes == "[]string")))
		if unsupportedType && !g.measureReceiverPropertyType {
			return "unsupported property type"
		}
		for _, a := range d.Accessors {
			if a == "_read" || a == "_modify" || a == "unsafeAddress" || a == "unsafeMutableAddress" {
				// One fact, one string. swiftinterface has already
				// answered this from the interface's own accessor
				// lines, and composing a second spelling here was
				// a fourth site for the two to drift apart. See
				// the #62 note in the T3 record.
				return verdictReason(d)
			}
		}
		if unsupportedType {
			if !g.measureReceiverPropertyType {
				return "unsupported property type"
			}
			return "property accessor is unresolved or unsupported"
		}
		if nonFinalClassThunkMember(d) && !d.ParentHasClassInheritance && (!g.measureOnly || g.measureClassDispatch == classDispatchProperty) {
			return ""
		}
		// The Slice D arm does not fire here. Naming the row from this
		// function replaces the blanket string
		// [Generator.acceptOwnedValueProperties] keys on, and that pass
		// runs later; see
		// [Generator.relabelReceiverlessScalarProperties].
		return "property accessor is unresolved or unsupported"
	}
	// Before D1 every one of these landed on one string, "receiver parent is
	// not a resilient struct", which covered four unrelated mechanisms and
	// discarded the name the classifier had already given two of them. The
	// two cases below name a mechanism, and the passthrough inside the first
	// restores the name the classifier gave; everything else still falls
	// through to the blanket string, which is now only about the parent.
	if d.ParentKind == swiftinterface.KindProtocol {
		// The classifier answers first for a requirement whose own shape
		// decides it: a static requirement is metatype-self whatever
		// encloses it, and re-spelling that here threw the name away.
		if d.Verdict != swiftinterface.VerdictDirect {
			return verdictReason(d)
		}
		// Measured: a protocol requirement exports a dispatch thunk (Tj)
		// and a method descriptor (Tq) and no direct entry at all; every
		// conformance's witness (TW) is a local symbol. So there is no
		// symbol for a receiver wrapper to call, and the entry point is a
		// word read out of a witness table at an index the symbols give.
		return "protocol requirement; witness dispatch is unmeasured — the entry point is a witness table slot, not a symbol"
	}
	if g.nonFinalClassReceiverThunk(d) && !d.ParentHasClassInheritance &&
		((!g.measureOnly || g.measureClassDispatch == classDispatchMethod) || g.nonFinalThrowingMethodAdmitted(d)) {
		return ""
	}
	if d.ParentKind != swiftinterface.KindStruct && d.ParentKind != swiftinterface.KindClass {
		return "receiver parent is not a resilient struct"
	}
	if d.ParentFrozen {
		// This group-wide refusal covers initializers and methods. The live
		// SwiftUICore.EventModifiers probe constructs rawValue 37 in x0, then
		// reads it back only when that word is supplied in x0; x20 as either
		// the word or its address reads zero. The current receiver wrappers
		// instead carry resilient storage through x20, so their plan cannot
		// call this frozen shape. initresult.go's direct-result measurement is
		// consistent with this result but does not replace it.
		return "frozen receiver"
	}
	if d.ParentGeneric {
		return "generic receiver parent"
	}
	if d.ParentHasClassInheritance || d.ParentHasInheritance && !conformanceAdmitted && d.ParentKind != swiftinterface.KindStruct {
		return "receiver parent has inheritance or conformance"
	}
	if d.Verdict == swiftinterface.VerdictMutatingSelf && d.IsMutating {
		// The mutating-self verdict does not refuse a member by itself:
		// the receiver pass binds a Void mutation of a value-chain type
		// that carries it. When the pass turned this one down it
		// recorded which of its own clauses did, and that clause is the
		// cause; the verdict is only the shape it shares with the ones
		// that were bound.
		if why := g.declined[d]; why != "" {
			return why
		}
	}
	if d.Verdict != swiftinterface.VerdictDirect {
		// The same composition genericSignature uses, and the same
		// function: a fourth site that spelled "verdict: reason" itself
		// is a fourth place for the two to drift apart.
		return verdictReason(d)
	}
	if d.Kind == swiftinterface.KindInit {
		// The receiver pass has already asked this initializer its
		// own questions and recorded the one that turned it down; the
		// default is for a member it never saw.
		if why := g.declined[d]; why != "" {
			return why
		}
		return "initializer is ambiguous or unsupported"
	}
	if nonFinalClassThrowingMethod(d) && !g.nonFinalThrowingMethodAdmitted(d) {
		return "throwing method of a non-final class; whether the dispatch thunk relays x21 is unmeasured"
	}
	if d.Kind == swiftinterface.KindFunc {
		for _, p := range d.Params {
			if p.InOut {
				return "receiver method with an inout parameter; the receiver wrapper takes values, not caller storage"
			}
		}
	}
	if why := g.declined[d]; why != "" {
		return why
	}
	return "receiver method is ambiguous or unsupported"
}

func receiverHasProperty(receiver ReceiverBinding, name string) bool {
	for _, property := range receiver.Properties {
		if property.Name == name {
			return true
		}
	}
	return false
}

func receiverDeclAccepted(receiver ReceiverBinding, d *swiftinterface.Decl) bool {
	if receiver.TypeName == "URL.Template" {
		if d.Kind == swiftinterface.KindInit {
			return templateConstructorDecl(d) && receiver.InitIdentity == templateConstructorIdentity
		}
		if d.Kind == swiftinterface.KindVar {
			return templateDescriptionDecl(d) && receiverHasProperty(receiver, "description")
		}
		return false
	}
	if receiver.qualifiedMembers != nil {
		return len(receiver.qualifiedMembers[declIdentity(d)]) > 0
	}
	switch d.Kind {
	case swiftinterface.KindInit:
		if templateVariablesDecl(d) {
			for _, in := range receiver.initializers() {
				if in.templateVariables && in.InitIdentity == templateVariablesIdentity {
					return true
				}
			}
			return false
		}
		if searchPathDecl(d) {
			for _, in := range receiver.initializers() {
				if in.searchPath && in.InitIdentity == searchPathIdentity {
					return true
				}
			}
			return false
		}
		if fileSystemRepresentationDecl(d) {
			for _, in := range receiver.initializers() {
				if in.fileSystemRepresentation && in.InitIdentity == fileSystemRepresentationIdentity {
					return true
				}
			}
			return false
		}
		if templateArrayLiteralDecl(d) {
			for _, in := range receiver.initializers() {
				if in.templateArrayShape.kind == shapeArray && in.InitIdentity == templateArrayLiteralIdentity {
					return true
				}
			}
			return false
		}
		if aliasResolutionDecl(d) {
			for _, in := range receiver.initializers() {
				if in.InitIdentity == aliasResolutionIdentity {
					return true
				}
			}
			return false
		}
		isFailable := d.InitFailability == swiftinterface.FailableOptional
		if d.InitFailability != swiftinterface.FailableNone && !isFailable {
			return false
		}
		if len(receiver.Initializers) > 0 {
			for _, in := range receiver.Initializers {
				if in.bookmarkResolution && in.InitIdentity == declIdentity(d) && !isFailable {
					return true
				}
				if len(d.Params) == len(in.Params) && receiverParamsMatch(d.Params, in.Params, in.Labels, receiver.TypeName, d.Module) {
					if in.Failable == isFailable {
						return true
					}
				}
			}
			return false
		}
		if receiver.Initializer == "" || len(d.Params) != len(receiver.InitParams) || isFailable {
			return false
		}
		return receiverParamsMatch(d.Params, receiver.InitParams, receiver.InitLabels, receiver.TypeName, d.Module)
	case swiftinterface.KindFunc:
		// One base name may name several methods of the receiver, so the
		// match is against a signature and not against a name: the
		// declaration is the one whose labels and parameter types are
		// this method's. Matching on the name alone would credit an
		// overload the generator refused to the one it bound.
		for _, method := range receiver.Methods {
			if method.appendComponents {
				if receiver.TypeName == "URL" && appendComponentsDecl(d) && method.Mutating == d.IsMutating {
					return true
				}
				continue
			}
			if method.appendScalar {
				if receiver.TypeName == "URL" && appendScalarDecl(d) && method.Labels[0] == d.Params[0].Label {
					return true
				}
				continue
			}
			if method.appendingComponent {
				if receiver.TypeName == "URL" && appendingComponentDecl(d) {
					return true
				}
				continue
			}
			if method.appendingPath {
				if receiver.TypeName == "URL" && appendingPathDecl(d) {
					return true
				}
				continue
			}
			if method.bookmarkCreation {
				if receiver.TypeName == "URL" && bookmarkCreationDecl(d) {
					return true
				}
				continue
			}
			if method.HashInto {
				// The bound method has no Go parameters, so the
				// match is against the declaration's own shape.
				if isHashInto(d) {
					return true
				}
				continue
			}
			if d.Name != method.SwiftName || len(d.Params) != len(method.Params) {
				continue
			}
			if receiverParamsMatch(d.Params, method.Params, method.Labels, "", d.Module) {
				return true
			}
		}
		return false
	case swiftinterface.KindVar:
		return !d.IsStatic && receiverHasProperty(receiver, d.Name)
	case swiftinterface.KindSubscript:
		for _, subscript := range receiver.Subscripts {
			if len(d.Params) != len(subscript.Indices) {
				continue
			}
			ok := true
			for i, p := range d.Params {
				typ, good := receiverGoType(p.Type)
				if !good || typ != subscript.Indices[i] {
					ok = false
				}
			}
			if ok {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func receiverDeclSymbols(receiver ReceiverBinding, d *swiftinterface.Decl) []string {
	if receiver.TypeName == "URL.Template" {
		if !receiverDeclAccepted(receiver, d) {
			return nil
		}
		if d.Kind == swiftinterface.KindInit {
			return []string{receiver.Initializer}
		}
		for _, p := range receiver.Properties {
			if p.Name == "description" {
				return []string{p.Getter}
			}
		}
		return nil
	}
	if receiver.qualifiedMembers != nil {
		return receiver.qualifiedMembers[declIdentity(d)]
	}
	switch d.Kind {
	case swiftinterface.KindInit:
		if templateVariablesDecl(d) {
			for _, in := range receiver.initializers() {
				if in.templateVariables && in.InitIdentity == templateVariablesIdentity {
					return []string{in.Symbol}
				}
			}
			return nil
		}
		if searchPathDecl(d) {
			for _, in := range receiver.initializers() {
				if in.searchPath && in.InitIdentity == searchPathIdentity {
					return []string{in.Symbol}
				}
			}
			return nil
		}
		if fileSystemRepresentationDecl(d) {
			for _, in := range receiver.initializers() {
				if in.fileSystemRepresentation && in.InitIdentity == fileSystemRepresentationIdentity {
					return []string{in.Symbol}
				}
			}
			return nil
		}
		if templateArrayLiteralDecl(d) {
			for _, in := range receiver.initializers() {
				if in.templateArrayShape.kind == shapeArray && in.InitIdentity == templateArrayLiteralIdentity {
					return []string{in.Symbol}
				}
			}
			return nil
		}
		if aliasResolutionDecl(d) {
			for _, in := range receiver.initializers() {
				if in.InitIdentity == aliasResolutionIdentity {
					return []string{in.Symbol}
				}
			}
			return nil
		}
		isFailable := d.InitFailability == swiftinterface.FailableOptional
		if d.InitFailability != swiftinterface.FailableNone && !isFailable {
			return nil
		}
		if len(receiver.Initializers) > 0 {
			for _, in := range receiver.Initializers {
				if in.bookmarkResolution && in.InitIdentity == declIdentity(d) && !isFailable {
					return []string{in.Symbol}
				}
				if len(d.Params) == len(in.Params) && receiverParamsMatch(d.Params, in.Params, in.Labels, receiver.TypeName, d.Module) {
					if in.Failable == isFailable {
						return []string{in.Symbol}
					}
				}
			}
			return nil
		}
		if receiverDeclAccepted(receiver, d) {
			return []string{receiver.Initializer}
		}
	case swiftinterface.KindFunc:
		for _, method := range receiver.Methods {
			if method.appendComponents {
				if receiver.TypeName == "URL" && appendComponentsDecl(d) && method.Mutating == d.IsMutating {
					return []string{method.Symbol}
				}
				continue
			}
			if method.appendScalar {
				if receiver.TypeName == "URL" && appendScalarDecl(d) && method.Labels[0] == d.Params[0].Label {
					return []string{method.Symbol}
				}
				continue
			}
			if method.appendingComponent {
				if receiver.TypeName == "URL" && appendingComponentDecl(d) {
					return []string{method.Symbol}
				}
				continue
			}
			if method.appendingPath {
				if receiver.TypeName == "URL" && appendingPathDecl(d) {
					return []string{method.Symbol}
				}
				continue
			}
			if method.bookmarkCreation {
				if receiver.TypeName == "URL" && bookmarkCreationDecl(d) {
					return []string{method.Symbol}
				}
				continue
			}
			if method.HashInto {
				if isHashInto(d) {
					return []string{method.Symbol, hasherInitSymbol, hasherFinalizeSymbol}
				}
				continue
			}
			if d.Name != method.SwiftName || len(d.Params) != len(method.Params) ||
				!receiverParamsMatch(d.Params, method.Params, method.Labels, "", d.Module) {
				continue
			}
			symbols := []string{method.Symbol}
			if method.AsyncPointer != "" {
				symbols = append(symbols, method.AsyncPointer)
			}
			return symbols
		}
	case swiftinterface.KindVar:
		for _, property := range receiver.Properties {
			if d.IsStatic || d.Name != property.Name {
				continue
			}
			symbols := []string{property.Getter}
			if property.HasSetter {
				symbols = append(symbols, property.Setter)
			}
			return symbols
		}
	case swiftinterface.KindSubscript:
		for _, subscript := range receiver.Subscripts {
			if len(d.Params) != len(subscript.Indices) {
				continue
			}
			match := true
			for i, p := range d.Params {
				typ, ok := receiverGoType(p.Type)
				if !ok || typ != subscript.Indices[i] {
					match = false
					break
				}
			}
			if !match {
				continue
			}
			symbols := []string{subscript.Getter}
			if subscript.HasSetter {
				symbols = append(symbols, subscript.Setter)
			}
			return symbols
		}
	}
	return nil
}

// structParamGoName is the Go pointer type a resilient-struct parameter of
// this module is rendered as: the nominal with its module qualifier dropped,
// which is what [Generator.valueChainStructParam] produced.
func structParamGoName(spelling string) string {
	name := strings.TrimSpace(spelling)
	if i := strings.Index(name, "."); i >= 0 {
		name = name[i+1:]
	}
	return "*" + receiverGoName(name)
}

// receiverParamsMatch reports whether a declaration's parameter list is the
// one a bound member was built from. selfOptional is the receiver's Swift type
// name where an Optional of it is an admitted parameter -- the initializer
// path -- and empty for a method, which does not admit one.
func receiverParamsMatch(params []swiftinterface.Param, types, labels []string, selfOptional, module string) bool {
	if module == "Foundation" && selfOptional == "URLQueryItem" && len(types) == 2 && types[1] == "OptionalString" {
		// The measured initializer borrows both arguments. A refused
		// ownership sibling must not borrow this constructor's credit.
		for _, p := range params {
			if p.Ownership != "__shared" || p.InOut || p.Escaping {
				return false
			}
		}
	}
	if len(params) != len(types) || len(params) != len(labels) {
		return false
	}
	for i, p := range params {
		if p.Escaping {
			s, why := (&Generator{}).paramShapeOf(p)
			if why != "" || s.kind != shapeEscaping || s.callbackFunc != "func(string)" || p.InOut || s.goType != types[i] || p.Label != labels[i] {
				return false
			}
			continue
		}
		// The union of what both bound paths admit, deliberately.
		// This decides whether a declaration is the one a bound member
		// came from, so it has to admit exactly what the emitters
		// admit — receiverParamType for the receiver path (which
		// reaches Swift.String and Swift.Int?), and the raw-buffer
		// spelling for the value chain. The two drifting apart is how
		// a declaration gets emitted into the package and reported
		// refused at the same time, the accounting defect
		// TestE1RefusedOverloadIsNotCreditedToItsSiblings exists for;
		// it recurred here when Int? was admitted through
		// receiverParams while this still asked receiverGoType.
		t, ok := valueChainParamType(p.Type)
		if !ok && module == "Foundation" && p.Type == urlResourceKeySet && types[i] == "[]string" {
			t, ok = "[]string", true
		}
		if !ok && module == "Foundation" && types[i] == "[]*URLQueryItem" && p.Type == "[Foundation.URLQueryItem]" && p.Ownership == "" {
			t, ok = "[]*URLQueryItem", true
		}
		if !ok && urlQueryItemOptionalString(module, selfOptional, p.Type) {
			t, ok = "OptionalString", true
		}
		if !ok {
			t, ok = receiverParamType(p.Type)
		}
		if !ok {
			t, ok = receiverSelfOptionalParamType(module, selfOptional, p.Type)
		}
		if !ok && module == "Foundation" && (p.Type == "Foundation.URL?" || p.Type == "URL?") && types[i] == "*URL" {
			t, ok = "*URL", true
		}
		if !ok && strings.HasPrefix(types[i], "*") {
			// A resilient struct of this module passed by address,
			// which only the value chain admits and only for a
			// type it can construct. The bound member is the
			// authority on the admission; what has to agree here
			// is that the spelling and the Go pointer type name
			// the same nominal, so a sibling overload taking a
			// different struct is not credited to this binding.
			t, ok = structParamGoName(p.Type), true
		}
		if !ok || p.InOut || t != types[i] || p.Label != labels[i] {
			return false
		}
	}
	return true
}

func nominalKind(k swiftinterface.DeclKind) bool {
	switch k {
	case swiftinterface.KindStruct, swiftinterface.KindEnum, swiftinterface.KindClass, swiftinterface.KindProtocol:
		return true
	}
	return false
}

func blockingVerdict(v swiftinterface.Verdict) bool {
	switch v {
	case swiftinterface.VerdictDirect, swiftinterface.VerdictStub:
		return false
	}
	return true
}

// derivedPropertyRefusal is the reason the generator's own path gives for an
// instance property of a resolved extension: the step that refused it, asked
// in the order the generator takes those steps. It answers "" for a
// declaration this derivation does not cover, and the caller then keeps
// whatever reason the declaration already had.
//
// It exists because [swiftinterface.Classify] answers every non-static var
// with [swiftinterface.UnmeasuredPropertyDefault] before anything about the
// declaration has been read, and [Generator.extensionMemberRefusal] returns
// that default ahead of its own clauses for any declaration whose verdict is
// not direct — which a var's never is. Measured SDK-wide that discarded the
// derived reason for 543 declarations and reported a default in its place.
// See docs/specs/receiver-construction-root-causes-2026-09-15.md; the counts
// are pinned in testdata rather than written here.
//
// built is the set of types a receiver wrapper was emitted for, which is the
// question this asks first and the reason four fifths of the population never
// reaches a property clause at all.
func (g *Generator) derivedPropertyRefusal(d *swiftinterface.Decl, built map[string]bool) string {
	if d.Kind != swiftinterface.KindVar || d.IsStatic {
		return ""
	}
	if receiverMemberOf(d) == "" {
		if d.Scope != swiftinterface.ScopeTopLevel {
			return ""
		}
		// [Generator.bindFunction] has this answer and discards it the
		// same way: it tests the verdict before it reaches its own
		// KindVar arm, and a var's verdict is never direct. A module
		// level var is not a member of anything, so no receiver
		// question arises and the answer is about the call shape alone.
		return "property is not callable as a top-level function"
	}
	if d.Scope != swiftinterface.ScopeExtension || !d.ExtensionResolved {
		return ""
	}
	nominal := d.ExtensionNominal
	if !built[nominal] {
		// A member written in an extension joins a receiver group and
		// never forms one: a group is built from the nominal's own body
		// members. With no wrapper there is nothing for the property to
		// hang off, and its own shape is never consulted — so the reason
		// must not describe that shape.
		return "member of extension " + nominal + "; no receiver wrapper is built for that type"
	}
	// A wrapper exists, so the property's own shape was asked, and the
	// answer is whatever asking it gave. The kind is read from the group
	// only when one was kept, which is to say only when no wrapper was
	// built; here that map holds nothing for the nominal and the lookup is
	// kept so this reads the same way [Generator.blockerBucket] does.
	kind, isClass := swiftmangle.Struct, false
	if gr := g.unwrappedGroups[nominal]; gr != nil {
		kind, isClass = gr.kind, gr.isClass
	}
	_, why := g.propertyBindingRefusal(d, kind, isClass)
	return why
}
