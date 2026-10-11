package swiftinterface

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
)

type DeclKind string

const (
	KindStruct DeclKind = "struct"
	KindClass  DeclKind = "class"
	KindEnum   DeclKind = "enum"
	KindFunc   DeclKind = "func"
	KindVar    DeclKind = "var"
	KindInit   DeclKind = "init"
	KindDeinit DeclKind = "deinit"
	// KindSubscript is a subscript declaration. It is a member with no
	// name: its identity is its enclosing type, its argument labels and its
	// index and value types, and its accessors mangle as ci and the
	// accessor letter where a property's mangle as v and the letter.
	KindSubscript DeclKind = "subscript"
	// KindProtocol is a protocol declaration. It produces no Decl of its
	// own — a protocol declares no entry point to call — and appears only
	// as the ParentKind of the members printed inside its braces. Without
	// it the only test for "this declaration is a protocol requirement" is
	// the negative Scope == ScopeType && ParentKind == "", which is also
	// what an unread enclosing scope looks like.
	KindProtocol DeclKind = "protocol"
	// KindAssociatedType is an associatedtype line. It declares nothing to
	// call and produces no Decl, and exists so that a protocol's printed
	// requirement order can be recorded complete rather than with its
	// associated types silently missing from it.
	KindAssociatedType DeclKind = "associatedtype"
)

// Failability records whether an initializer declaration is non-failable,
// failable returning an Optional (init?), or implicitly unwrapped (init!).
type Failability string

const (
	FailableNone     Failability = ""
	FailableOptional Failability = "?"
	FailableIUO      Failability = "!"
)

type Verdict string

const (
	VerdictDirect Verdict = "direct"
	// VerdictFailableInit is an initializer declared with init? or init!.
	// Its Optional return is measured and bound generically; what it waits
	// on is a per-identity measurement of its parameter list. See the
	// clause in Classify that assigns it.
	VerdictFailableInit       Verdict = "failable-initializer"
	VerdictStub               Verdict = "stub"
	VerdictNoSymbol           Verdict = "no-symbol"
	VerdictDispatchUnmeasured Verdict = "dispatch-unmeasured"
	VerdictWitnessDispatch    Verdict = "witness-dispatch"
	VerdictClassDispatch      Verdict = "class-dispatch"
	VerdictAccessorCoroutine  Verdict = "accessor-coroutine"
	// VerdictAccessorAddressor is separate from the coroutine one because
	// the two have separate unblock paths, which is the rule the rest of
	// this list follows. An addressor is an ordinary function returning a
	// pointer to the property's storage — measured as the exported globals
	// $s5AddrP1AV4addrSivlu and ...vau, demangling to
	// "A.addr.unsafeAddressor" and "A.addr.unsafeMutableAddressor" — so
	// what it needs is a mangler for the lu and au suffixes and nothing
	// else. A _read or _modify accessor needs a coroutine frame API that
	// Dispatch, open question 4, records as not even whole.
	VerdictAccessorAddressor Verdict = "accessor-addressor"
	VerdictAmbiguousEntry    Verdict = "ambiguous-entry"
	VerdictInlinable         Verdict = "inlinable"
	// VerdictEmitIntoClient is not VerdictInlinable under another name.
	// @inlinable keeps its ordinary ABI entry point and
	// @_alwaysEmitIntoClient does not, so the one reason cannot cover
	// both. See Inlinable linkage, sections 1 and 6.
	VerdictEmitIntoClient Verdict = "emit-into-client"
	// VerdictGeneric is an unconstrained generic signature: the declaration
	// abstracts over a type and states no requirement about it, so what is
	// missing is the metadata for the parameter.
	VerdictGeneric Verdict = "generic"
	// VerdictGenericRuntime is a generic signature that states a
	// requirement. It is separate from VerdictGeneric because the unblock
	// path is: satisfying a requirement means building the substitution the
	// caller stands for and handing the callee what the requirement
	// promises — a witness table, a layout, a class — none of which is
	// acquired. [Decl.Reason] names which kind stopped the caller.
	VerdictGenericRuntime   Verdict = "generic-runtime"
	VerdictAsync            Verdict = "async"
	VerdictActorIsolated    Verdict = "actor-isolated"
	VerdictUnsupportedType  Verdict = "unsupported-type"
	VerdictUnsupportedShape Verdict = "unsupported-shape"
	VerdictNeedsSwiftShim   Verdict = "needs-swift-shim"
	VerdictUnmeasured       Verdict = "unmeasured"
	VerdictCallbackC        Verdict = "callback-c"
	VerdictCallbackBlock    Verdict = "callback-block"
	VerdictCallbackSwift    Verdict = "callback-swift"
	VerdictCallbackEscaping Verdict = "callback-escaping"
	VerdictClosureReturn    Verdict = "closure-return"
	VerdictThrowsUnmeasured Verdict = "throws-unmeasured"
	// VerdictTypedThrows is a throws(E) declaration. It is separate from
	// VerdictThrowsUnmeasured because it is a separate ABI, not a stricter
	// spelling of the same one: see [Decl.ThrowsType].
	VerdictTypedThrows   Verdict = "typed-throws"
	VerdictMutatingSelf  Verdict = "mutating-self"
	VerdictMetatypeSelf  Verdict = "metatype-self"
	VerdictDeinitializer Verdict = "deinitializer"
	VerdictObjCEntry     Verdict = "objc-entry"
	VerdictKeyPath       Verdict = "key-path"
	VerdictSubscript     Verdict = "subscript"
)

// UnmeasuredPropertyDefault is the answer [Classify] records for a non-static
// var. It is a default and not a finding, and it says so: the branch that
// writes it runs before a nominal, a module, a result type or an accessor
// line has been read, so it asserts nothing about any of them.
//
// The sentence it replaced said that no accessor symbol is mangled or called.
// That was false of most of the declarations carrying it — measured SDK-wide,
// the direct getter this project mangles for them resolves in the shipping
// image for a majority — and reading it as a finding mis-sized the same
// population four times. See
// docs/specs/instance-extension-property-blocker-2026-09-15.md.
//
// The blocker that actually holds such a declaration is derived by whichever
// path refuses it, downstream of here.
const UnmeasuredPropertyDefault = "unmeasured: property; classifier default, no blocker was derived for this declaration"

// ScopeKind names the lexical scope enclosing a declaration. A declaration's
// enclosing scope decides what symbol it has, so a scope read wrongly produces
// a symbol that is wrong rather than missing.
type ScopeKind string

const (
	// ScopeTopLevel is the zero value: the declaration stands at file
	// scope, which is what a Decl built by hand rather than by Parse means.
	ScopeTopLevel  ScopeKind = ""
	ScopeType      ScopeKind = "type"
	ScopeActor     ScopeKind = "actor"
	ScopeExtension ScopeKind = "extension"
	// ScopeUnknown means the tracker lost the file's brace nesting. It is
	// not "no scope"; it is "the scope was not read", which Classify must
	// treat as a refusal rather than as top level.
	ScopeUnknown ScopeKind = "unknown"
)

type Param struct {
	Label string
	Name  string
	Type  string
	// InOut records that the parameter was spelled inout. The modifier is
	// trimmed from Type, and it changes the convention rather than the
	// type: the callee receives the address of the caller's storage and
	// writes through it. A binding that passed the value itself would hand
	// the callee an integer to dereference.
	InOut bool
	// Escaping records that the parameter was spelled @escaping. The
	// modifier is trimmed from Type, and for a function type it is the
	// difference between a closure the callee may only borrow and one it
	// retains: an escaping closure's context is a reference-counted heap
	// box, a nonescaping one's is whatever the caller put there.
	Escaping bool
	// Ownership records the ownership modifier the parameter was spelled
	// with: "__shared", "__owned", "borrowing", "consuming", or "" for
	// none. The modifier is trimmed from Type.
	//
	// It carries two separate facts and neither derives the other. It moves
	// the SYMBOL — measured against the compiler, __shared carries h and
	// __owned and consuming carry n, where plain and borrowing carry
	// nothing — so a declaration parsed without it mangles to a name the
	// compiler did not emit. And it moves the OWNERSHIP: a plain, __shared
	// or borrowing parameter is @in_guaranteed and the CALLER destroys it,
	// while __owned and consuming are @in and the CALLEE does, so a binding
	// that discarded the modifier would destroy a value it no longer owns.
	//
	// Before V1 the modifier was trimmed and thrown away, which is why
	// Foundation.URL.init(fileURLWithPath:) — whose String is __shared —
	// could not be named at all.
	Ownership string
	// Default records the default-argument expression verbatim, as the
	// interface prints it after the "=", or "" when the parameter has none.
	//
	// The expression is recorded rather than evaluated. Its
	// default-argument GENERATOR is a local symbol of the declaring
	// library that dlsym does not resolve, for every expression kind
	// measured, so there is nothing in a shipped framework to call; what
	// swiftc does in a calling image is re-emit a generator whose body
	// forwards to an exported symbol the expression names. Recording the
	// text is what lets a binding do the same, or refuse by naming the
	// symbol it could not reach.
	Default string
}

// CanonicalTypeSpelling normalizes Swift's module separator to the spelling
// used by the generator. It preserves generic and tuple structure.
// It also collapses the module qualifier a NESTED type repeats. Some SDK
// interfaces qualify every component of a nested type separately, so
// AIModelCache.Policy of CoreAIDelegates prints as
//
//	CoreAIDelegates::AIModelCache.CoreAIDelegates::Policy
//
// and replacing "::" alone gives
// "CoreAIDelegates.AIModelCache.CoreAIDelegates.Policy", which names nothing:
// it reads as a type Policy nested in a type CoreAIDelegates nested in
// AIModelCache. The canonical spelling is CoreAIDelegates.AIModelCache.Policy.
//
// A nested type's enclosing type is in the same module by construction, so a
// repeated qualifier is always the same module and dropping it loses nothing.
// The leading one is kept, because that one is the module.
//
// This rule is READ off the interface files that use the form — the two
// CoreAI ones — and not produced under controlled variation: swiftc's
// -emit-module-interface on this host prints "NLib.NOuter.Policy" with no
// "::" at all, so the printing mode that produces the doubled form could not
// be reproduced here. What IS gated against the compiler is the other half:
// that a nested type spelled the canonical way mangles to the symbol swiftc
// emits. See TestV1NestedTypeSpelling.
func CanonicalTypeSpelling(typ string) string {
	typ = collapseRepeatedModule(typ)
	return strings.ReplaceAll(typ, "::", ".")
}

// collapseRepeatedModule removes a module qualifier that follows a dot, which
// is how a nested type's enclosing module is repeated.
func collapseRepeatedModule(typ string) string {
	for {
		i := strings.Index(typ, "::")
		if i < 0 {
			return typ
		}
		// Find the start of the qualifier and whether a dot precedes it.
		j := i
		for j > 0 && (isTypeNameByte(typ[j-1])) {
			j--
		}
		if j > 0 && typ[j-1] == '.' {
			typ = typ[:j] + typ[i+2:]
			continue
		}
		// Leading qualifier: keep it, and look past it.
		rest := collapseRepeatedModule(typ[i+2:])
		return typ[:i+2] + rest
	}
}

func isTypeNameByte(b byte) bool {
	return b == '_' || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

type Decl struct {
	// Module is the declaring module: the module the interface holding this
	// declaration was parsed as. It is not necessarily the module the
	// declaration's symbol names — see ManglingModule.
	Module string
	// ManglingModule is the module the declaration's symbol is mangled in.
	// It is Module unless an @_originallyDefinedIn(module:) on the
	// declaration, or on the extension block or nominal enclosing it, names
	// another; the two are then separate facts and neither derives the
	// other. AIModel.loadFunction(named:) is declared in CoreAIDelegates and
	// mangles 13CoreAIRuntime, and the symbol assembled from the declaring
	// module resolves to a null address with no error.
	//
	// For a member of an extension this is the extension's mangling module,
	// which is what the member's extension-context component holds. Whether
	// that component is emitted at all is decided by comparing it with the
	// extended type's own module, ExtensionModule: measured against a
	// fixture, an extension member carries the component exactly when the
	// two differ. Neither "always emit it" nor "never emit it" is right —
	// swiftfixture.E1xHost moved to E1xMoved keeps it and Foundation.UUID
	// moved to Foundation loses it, and each rule emits a symbol that does
	// not exist for the other case.
	ManglingModule string
	// OriginallyDefinedIn is every @_originallyDefinedIn clause that applies
	// to the declaration: the ones written on it, or, for a declaration that
	// writes none, the ones written on the extension block or nominal that
	// encloses it. Attributes holds the same clauses as whitespace-separated
	// tokens, which cannot say what they name: the module is a separate
	// field there, so a run of them collapses to one repeated token.
	OriginallyDefinedIn []OriginallyDefinedIn
	// ManglingModuleUnread records that clauses applying to the declaration
	// name more than one module, so which one its symbol uses was not read.
	// It is the difference between "no override" and "the override was not
	// read", which ManglingModule alone cannot say.
	ManglingModuleUnread bool
	ParentType           string
	// ParentKind and ParentFrozen describe the enclosing nominal declaration
	// when Scope is ScopeType. A receiver's calling convention depends on the
	// nominal shape, so this fact is retained by parsing.
	ParentKind                DeclKind
	ParentFrozen              bool
	ParentFinal               bool
	ParentGeneric             bool
	ParentPublic              bool
	ParentHasInheritance      bool
	ParentHasClassInheritance bool
	IsPublic                  bool
	Name                      string
	Kind                      DeclKind
	// InitFailability records whether an initializer was declared with
	// init? (FailableOptional), init! (FailableIUO), or an ordinary init
	// (FailableNone).
	InitFailability Failability
	Labels          []string
	Params          []Param
	Results         []string
	IsStatic        bool
	IsFinal         bool
	// IsLet records that the property was declared with "let" rather than
	// "var". A let is get-only by construction and prints no accessor block,
	// because there is no setter and no modify coroutine to print. CORRECTED
	// 2026-08-21: this said a stored var prints "{ get set }"; it prints no
	// block either, as the classifier at :2323-2327 already relies on, so an
	// empty slice does not mean get-only and "{ get }" does. The flag says
	// which absence this is; only a printed block means computed.
	IsLet bool
	// IsOverridableTypeMember records that the property was declared
	// "class var" rather than "static var" or "static let". Both are type
	// members and both take the metatype in the self register. The name is
	// the keyword's intent rather than a guarantee: in a final class the
	// declaration cannot in fact be overridden and the compiler exports a
	// concrete getter for it, which is measured in swiftmangle's
	// TestF1ClassStaticAgainstCompiler.
	IsOverridableTypeMember bool
	// IsThrows is the declaration's own throws effect, not the effect of a
	// type it mentions. See [declThrows]: a non-throwing function taking a
	// throwing closure is not throwing, and throws(Never) is not throwing.
	IsThrows bool
	// IsAsync is the declaration's own async effect. It is a separate fact
	// from the verdict, which refuses async by default: a reader that
	// needed to know whether a declaration is async had only the verdict
	// string, and a verdict is a decision rather than a fact.
	//
	// The ABI it names is not the synchronous one with a suspension added.
	// The task context travels in x22, the error of a throwing async callee
	// travels in x20 rather than the x21 a synchronous throw uses, and the
	// caller must allocate the callee's frame at a size read from the
	// callee's own async function pointer. See
	// docs/specs/a1-async-completion-2026-08-17.md.
	IsAsync bool
	// ThrowsType is the error type of a typed throw, empty for an untyped
	// one. It is a separate fact because it is a separate ABI: an untyped
	// throw returns a +1 error box in x21 that the caller releases with
	// swift_errorRelease, while a typed throw uses x21 as a 0/1 flag and
	// returns the thrown value in the ordinary result registers under
	// ordinary ownership. Measured, tt.tClass(Int) throws(CE) -> Int leaves
	// x21 == 1 and the CE instance in x0, and applying the untyped
	// contract — swift_errorRelease(x21) — dereferences the literal 1 and
	// crashes.
	ThrowsType string
	IsMutating bool
	// Scope is the lexical scope the declaration was read in.
	Scope ScopeKind
	// ScopeName names that scope: the extended type for an extension, the
	// actor or type name otherwise. It is empty at top level and whenever
	// the scope could not be read.
	ScopeName string
	// NestedInExtension records that this declaration belongs to a nested
	// nominal which a simple, module-qualified local extension declared.
	// Its Scope is ScopeType because that is the symbol context; this bit
	// preserves its provenance. No separate ABI mechanism was found that
	// requires generators to reject an otherwise supported nested nominal.
	NestedInExtension bool
	// Extension provenance is retained without changing ScopeExtension.
	ExtensionRawTarget string
	// ExtensionModule is the module qualifying the extended type, read off
	// the header: the module the type is declared in, not the module the
	// extension is mangled in. ExtensionManglingModule is the second.
	ExtensionModule    string
	ExtensionNominal   string
	ExtensionQualified bool
	// ExtensionManglingModule is the module the enclosing extension block is
	// mangled in: ExtensionOriginallyDefinedIn's module when the block
	// carries the attribute, and the declaring module otherwise.
	//
	// The override belongs to the block and to nothing coarser.
	// CoreAIDelegates.swiftinterface holds four blocks extending
	// CoreAIRuntime::AIModel and only the fourth carries the attribute, so
	// both manglings ship side by side; resolving the override by extended
	// type, or by file, gets one half of AIModel wrong in one direction and
	// the other half wrong in the other.
	ExtensionManglingModule      string
	ExtensionOriginallyDefinedIn []OriginallyDefinedIn
	ExtensionConformance         bool
	ExtensionWhere               bool
	ExtensionGeneric             bool
	ExtensionNested              bool
	ExtensionResolved            bool
	ExtensionResolutionWhy       string
	// ExtensionNominalKind is the kind of the extended type, written by
	// whichever resolver resolved the provenance. It is empty until one
	// does, and it is empty for an unresolved extension: the kind is the
	// letter the symbol carries after the type name, so a guessed one names
	// a declaration that does not exist. The resolver reads it from the
	// declaration of the type -- in these decls for a type of this module,
	// and from [Nominals] of the declaring module's own interface for a
	// type of another.
	ExtensionNominalKind DeclKind
	Attributes           []string
	// Availability is every @available clause that governs the declaration:
	// the clauses on the declaration itself and the clauses on every scope
	// enclosing it, outermost first. Attributes holds the declaration's own
	// clauses as whitespace-separated tokens, which is enough to notice an
	// attribute and not enough to read one: "@available(macOS 26.0, *)" is
	// three tokens there and one fact here.
	//
	// The enclosing clauses are included because a framework states a whole
	// block's availability once, on the header. Every member of
	// CoreAIDelegates is inside an "@available(macOS 27.0, ...)" extension
	// and only one of them repeats the clause; reading the members' own
	// lines alone reports every one of them as available everywhere.
	Availability []Availability
	// Accessors names the accessors a property declares, in the order the
	// interface printed them: get, set, _read, _modify, unsafeAddress,
	// unsafeMutableAddress. It is empty for a bare stored property and for
	// every declaration that is not a property.
	//
	// A .swiftinterface prints these on their own lines inside the
	// property's braces, one per line, and never on the property's own
	// line — measured by compiling a fixture with
	// -emit-module-interface -enable-library-evolution. Until Parse read
	// those lines a property whose only accessors are coroutines was
	// indistinguishable from a bare stored one.
	Accessors []string
	// Cases names an enum's cases in declaration order, each as the
	// interface spelled it. A case with an associated value keeps its
	// parenthesized payload — "refused(Swift.Int)" — because the payload is
	// what decides whether the enum has a measured layout, and a case
	// stripped of it would read as a bare tag.
	//
	// The order is the ABI order: measured by disassembling a fixture, a
	// no-payload enum travels as its declaration index, not as its raw
	// value, so a reordering here is a different ABI.
	Cases []string
	// Indirect reports that an enum was declared with the indirect
	// modifier, so every payload case is boxed.
	//
	// It is retained because it is the difference between two enums that
	// are otherwise identical in this model. swiftc prints
	// "@frozen indirect public enum B3fList" and "@frozen public enum
	// B3aPayload", and indirect is a modifier rather than an attribute, so
	// without this field both parse to the same thing: kind enum, one
	// payload case, attributes [@frozen]. A reader then cannot tell a
	// payload whose layout depends on the payload's spare bits from one
	// that is behind a box and is therefore always a single refcounted
	// word -- measured on swiftfixture.B3fList as size 8, stride 8, align
	// 8, non-trivial, bitwise-takable.
	Indirect bool
	// GenericParams are the type parameters in scope for the declaration:
	// the ones enclosing declarations declare, outermost first, then the
	// ones the declaration itself declares. Each carries the depth and index
	// its list gives it. See generic.go.
	GenericParams []GenericParam
	// GenericParamsUnread records that the declaration carries a generic
	// parameter list this parser did not enumerate. It is the difference
	// between "declares no type parameters" and "its type parameters were
	// not read", which an empty GenericParams cannot say. A parameter pack,
	// "<each T>", leaves it set, and so does a name that is itself an angle
	// bracket, as the operator "<" is.
	GenericParamsUnread bool
	// GenericContextUnread records that an enclosing declaration contributes
	// type parameters this parser cannot see, so the depths in GenericParams
	// are the readable ones rather than Swift's. An extension of a generic
	// type does not spell its parameters: "extension A.Box : A.P where T :
	// A.Q" names T without saying which parameter of Box it is.
	GenericContextUnread bool
	// GenericRequirements are the requirements the declaration's own generic
	// signature states, in the order the interface spells them: the
	// constraints inside its parameter list first, then its where clause.
	GenericRequirements []Requirement
	// ExtensionRequirements are the requirements the enclosing extension's
	// header states. They constrain the member without being part of its own
	// signature, and are retained rather than classified: a member of an
	// extension is already refused for its scope.
	ExtensionRequirements []Requirement
	// Substitutions are the generic arguments applied at each use site in the
	// declaration's parameters and results, in that order.
	Substitutions []Substitution
	// DependentMembers are the types written as members of a type parameter
	// anywhere in the declaration — its requirements, its parameters and its
	// results — each recorded once, in that order.
	DependentMembers []DependentMember
	Verdict          Verdict
	Reason           string
}

// accessorKeywords are the accessor spellings a .swiftinterface prints. A line
// inside a property's braces may carry attributes and an ownership modifier
// first, as in "@_transparent unsafeAddress {" and
// "@_alwaysEmitIntoClient borrowing get {", so the whole line is scanned rather
// than just its first word.
var accessorKeywords = []string{
	"get", "set", "_read", "_modify", "unsafeAddress", "unsafeMutableAddress",
}

// enumCaseNames reports the cases an enum body line declares, in order, or nil
// if the line declares none. A case with an associated value keeps its
// parenthesized payload, so splitting on commas respects parenthesis nesting:
// "case pair(Swift.Int, Swift.Int)" is one case, not two.
func enumCaseNames(line string) []string {
	if keywordIndex(line, "case") != 0 {
		return nil
	}
	rest := strings.TrimSpace(line[len("case"):])
	if rest == "" {
		return nil
	}
	var out []string
	depth, start := 0, 0
	for i, r := range rest {
		switch r {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, strings.TrimSpace(rest[start:i]))
				start = i + 1
			}
		}
	}
	return append(out, strings.TrimSpace(rest[start:]))
}

// lastDeclIndex is the index of the most recent declaration of a kind and
// qualified name, or -1. An enum's cases are read after the enum itself, so
// the case line attaches to the declaration the scope tracker says it stands
// inside.
//
// The scope tracker names a nested type by its full path, "URL.DirectoryHint",
// while its declaration records Name "DirectoryHint" under ParentType "URL".
// Matching the bare Name alone dropped the cases of every nested enum.
func lastDeclIndex(decls []Decl, kind DeclKind, name string) int {
	for i := len(decls) - 1; i >= 0; i-- {
		d := &decls[i]
		if d.Kind != kind {
			continue
		}
		if d.ParentType == "" && d.Name == name || d.ParentType != "" && d.ParentType+"."+d.Name == name {
			return i
		}
	}
	return -1
}

// accessorNames reports the accessors a line declares, in the order they
// appear, or nil if it declares none. A line inside a property's braces holds
// one; a property whose whole block was printed on its own line holds several,
// as in "{ get set }".
func accessorNames(line string) []string {
	type at struct {
		i int
		w string
	}
	var found []at
	for _, w := range accessorKeywords {
		for i := 0; ; {
			j := keywordIndex(line[i:], w)
			if j == -1 {
				break
			}
			found = append(found, at{i + j, w})
			i += j + len(w)
		}
	}
	if len(found) == 0 {
		return nil
	}
	sort.Slice(found, func(a, b int) bool { return found[a].i < found[b].i })
	out := make([]string, len(found))
	for i, f := range found {
		out[i] = f.w
	}
	return out
}

// A Protocol is one protocol declaration's header, and the associated types
// printed inside it.
//
// Protocols are collected beside Decls rather than as one of them. A protocol
// declares no entry point to call, so it is not a candidate for binding and
// does not belong in the declaration census; what a caller needs from one is
// what its existential looks like, and that is decided by the header. A
// protocol whose header the tracker could not read is not recorded at all,
// which reads as "no such protocol" rather than as an unconstrained one.
type Protocol struct {
	// Name is the protocol's own name, unqualified.
	Name string
	// Public reports whether the declaration carries public visibility.
	Public bool
	// Inherited is the inheritance clause, entry by entry and verbatim:
	// the protocols this one refines, and AnyObject when it is written.
	Inherited []string
	// AssociatedTypes are the associated type names, in printed order.
	AssociatedTypes []string
	// Attributes are the attributes printed on the declaration's own line,
	// such as @objc and @_marker.
	Attributes []string

	// Requirements are the members printed inside this protocol's braces,
	// in printed order, including the associated types.
	//
	// The order is retained because it is a source fact worth keeping, and
	// not because it is a witness table index. A witness table is
	// positional, but the position is decided by the protocol's owner and
	// is grouped — inherited conformances, then associated conformances,
	// then associated types, then the value requirements — so a printed
	// position is not a slot number. The index is read from the symbols,
	// as (requirement Tq - protocol TL) / 8. See RequirementOrderWhy for
	// the shapes whose printed order is known to be incomplete.
	Requirements []ProtocolRequirement

	// RequirementOrderWhy names the shape whose requirement order this
	// parser did not recover, and is empty when Requirements is the whole
	// printed body in printed order. A caller that dispatches a
	// requirement must refuse a protocol that sets it rather than guess
	// the missing entries: a wrong slot is a plausible number, not a
	// fault.
	RequirementOrderWhy string
}

// A ProtocolRequirement is one member printed inside a protocol's braces.
//
// A requirement that declares something callable also appears in File.Decls,
// and Decl is its index there; a requirement that declares nothing callable —
// an associatedtype — has Decl of -1. The two views are kept in step by
// construction rather than by matching names, because a protocol may print two
// members with the same base name and different signatures.
type ProtocolRequirement struct {
	// Name is the member's base name, and is empty for a subscript, whose
	// identity is its signature rather than a name.
	Name string
	// Kind is the member's kind: KindFunc, KindVar, KindSubscript,
	// KindInit or KindAssociatedType.
	Kind DeclKind
	// Decl is the index in File.Decls of the Decl this requirement
	// produced, or -1 when it produced none.
	Decl int
}

// ClassConstrained reports whether the protocol is restricted to class types,
// which an interface prints as AnyObject in the inheritance clause.
//
// It is a property of the protocol's own clause only. A protocol that refines
// another one which is class-constrained is not reported here, which is why
// Inherited is exported: a caller that must be sure asks for an empty clause.
func (p Protocol) ClassConstrained() bool {
	for _, in := range p.Inherited {
		if in == "AnyObject" {
			return true
		}
	}
	return false
}

// HasAttribute reports whether the protocol's own line carried the attribute,
// which is written with its leading at sign: "@objc".
func (p Protocol) HasAttribute(name string) bool {
	for _, a := range p.Attributes {
		if a == name || strings.HasPrefix(a, name+"(") {
			return true
		}
	}
	return false
}

// File is a parsed .swiftinterface: what the file says about itself, and what
// it declares.
type File struct {
	Header Header
	// Grammar is the printing grammar Parse selected from Header's
	// swift-compiler-version line, before it read a single declaration. A
	// non-empty Grammar.Fallback says the file stated no language version
	// and both module separators were accepted, which Header.Validate
	// refuses to generate against.
	Grammar   Grammar
	Decls     []Decl
	Protocols []Protocol
	// Typealiases maps a fully qualified alias to the spelling it stands
	// for: "CryptoKit.SHA256.Digest" to "CryptoKit.SHA256Digest". A
	// typealias exports no entry point, so it is not a [Decl] and it does
	// not enter any accounting; it is here because a member's signature may
	// be printed in either spelling and only one of them mangles.
	//
	// The map holds one hop. [File.ResolveAlias] follows a chain.
	Typealiases map[string]string
}

// ResolveAlias returns the spelling a type name stands for, following a chain
// of typealiases, or the name unchanged when it names no alias.
//
// The walk is bounded: an interface cannot express a cycle, but this reads a
// file rather than a compiler's answer, and a bound is cheaper than trusting
// that.
func (f *File) ResolveAlias(name string) string {
	name = strings.TrimSpace(name)
	for i := 0; i < 8; i++ {
		next, ok := f.Typealiases[name]
		if !ok {
			return name
		}
		name = next
	}
	return name
}

// readTypealias reads the name and right-hand side of a typealias line, with
// the "typealias " keyword already consumed.
//
// A generic alias is refused: "typealias Iterator = Array<UInt8>.Iterator" is
// a spelling no mangler in this repository names, and an alias whose left side
// takes parameters stands for a different type per substitution. Refusing both
// leaves the alias unrecorded, which is what the parser did with every alias
// before this and is the outcome that resolves nothing rather than the one
// that resolves wrongly.
func readTypealias(rest string) (name, rhs string, ok bool) {
	eq := strings.Index(rest, "=")
	if eq == -1 {
		return "", "", false
	}
	name = strings.TrimSpace(rest[:eq])
	rhs = strings.TrimSpace(rest[eq+1:])
	if name == "" || rhs == "" {
		return "", "", false
	}
	if strings.ContainsAny(name, "<>") || strings.ContainsAny(rhs, "<>()[]?&,") {
		return "", "", false
	}
	if strings.Contains(rhs, " ") {
		return "", "", false
	}
	return unquoteIdentifier(name), rhs, true
}

// Parse reads from r and parses .swiftinterface contents. It does not judge
// the header; a caller that intends to generate must call Header.Validate,
// because a fragment with no header is a legitimate thing to parse and an
// illegitimate thing to bind against.
func Parse(r io.Reader, module string) (*File, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	first, err := parse(bytes.NewReader(data), module, nil)
	if err != nil || !needsOrderIndependentNestedPass(first.Decls, module) {
		return first, err
	}
	return parse(bytes.NewReader(data), module, first.Decls)
}

// parse makes one pass over an interface. knownDecls is nil on the ordinary
// path. It is the first pass's declarations only when a local extension
// declares a nested struct before declaring its parent later in the file.
func parse(r io.Reader, module string, knownDecls []Decl) (*File, error) {
	scanner := bufio.NewScanner(r)
	var header Header
	var decls []Decl
	var protocols []Protocol
	protoIndex := make(map[string]int)
	var currentAttributes []string
	var currentAvailability []Availability
	// currentODI is the @_originallyDefinedIn run carried forward to the
	// declaration below it, read alongside currentAvailability and for the
	// same reason: the attribute is spelled once per platform and its module
	// is a field of the clause, which the whitespace tokens in
	// currentAttributes cannot hold.
	var currentODI []OriginallyDefinedIn
	aliases := make(map[string]string)
	var tr scopeTracker
	// accessorOf is the index in decls of the property whose brace block is
	// open, or -1. accessorDepth is the nesting depth inside that block: an
	// accessor line stands at exactly that depth, while anything deeper is
	// an accessor's body, which this parser does not read.
	accessorOf, accessorDepth := -1, 0
	// The printing grammar is selected from the header and then applied to
	// every declaration line, once, before anything reads it. It is frozen
	// at the first line that is neither blank nor a comment, because the
	// header lines swiftc prints are comments and all of them precede the
	// first declaration; nothing after that point can change which compiler
	// wrote the file.
	var gram Grammar
	grammarSet := false

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !grammarSet && line != "" && !strings.HasPrefix(line, "//") && !strings.HasPrefix(line, "/*") {
			gram, grammarSet = SelectGrammar(header.CompilerVersion), true
		}
		if grammarSet {
			line = gram.canonical(line)
		}
		depth := len(tr.stack)
		// The scope is read before the line is consumed, because a
		// declaration belongs to the scope it opens inside of, not to the
		// one its own trailing brace opens.
		scope, scopeName, parentKind, parentFrozen, parentFinal, parentPublic, parentGeneric, parentHasInheritance, parentHasClassInheritance := tr.scope()
		nestedInExtension := false
		if nested, ok := tr.localNestedTypeScope(module, decls, knownDecls); ok {
			nestedInExtension = true
			scope = ScopeType
			scopeName = nested.name
			parentKind = nested.declKind
			parentFrozen = nested.frozen
			parentFinal = nested.final
			parentPublic = nested.public
			parentGeneric = nested.generic
			parentHasInheritance = nested.inheritance
			parentHasClassInheritance = nested.classInheritance
		}
		// The type parameters an enclosing declaration contributes are
		// read at the same point and for the same reason: a declaration
		// inherits the context it stands inside, not the one its own
		// trailing brace opens.
		inherited, ownDepth, contextUnread := tr.genericContext()
		// The availability the enclosing frames state, read at the same
		// point and for the same reason: a declaration inherits the
		// context it stands inside. It is read before the line is
		// consumed so that a line which both declares something and
		// opens a frame — "public struct Policy : Sendable {" — does
		// not count its own clause twice.
		enclosingAvailability := tr.availabilityContext()
		skip := tr.comment > 0 || tr.strDelim != ""
		// The run read above this line belongs to whatever this line
		// declares, including a scope this line opens. An extension header
		// declares no keyword the scan below reads, so before the tracker
		// carried the run the pending attributes were cleared at the header
		// and never reached the block's members.
		tr.pendingODI = currentODI
		tr.pendingAvailability = currentAvailability
		ext := tr.extensionFacts()
		// An @_alwaysEmitIntoClient or @inlinable initializer or function
		// is printed in the interface WITH its statement body. Any brace
		// such a line opens therefore holds the declaration's own text,
		// not members of a scope. Recorded per frame, not as a depth,
		// because a sibling declaration opening later at the same nesting
		// level must parse normally and a depth comparison cannot tell the
		// two apart.
		declaresBody := opensStatementBody(line)
		stackBefore := len(tr.stack)
		// Read BEFORE the advance: the opening line of a body declares
		// something and must be emitted; only lines entered while a body
		// frame was already open are the declaration's own statements.
		wasInBody := tr.inDeclBody()
		firstBrace := tr.advance(line)
		if !tr.lost && len(tr.stack) > stackBefore {
			switch {
			case declaresBody:
				tr.stack[len(tr.stack)-1].body = true
			case keywordIndex(line, "var") != -1 || keywordIndex(line, "subscript") != -1:
				// A var or subscript header's brace opens an
				// accessor block. Its lines declare accessors,
				// never members.
				tr.stack[len(tr.stack)-1].accessorBlock = true
			}
		}
		inAccessorBlock := len(tr.stack) > 0 && tr.stack[len(tr.stack)-1].accessorBlock && len(tr.stack) == stackBefore
		// A line that made the tracker give up is a line the tracker did
		// not read, so what it declares is not knowably at any scope.
		if tr.lost {
			scope, scopeName, parentKind, parentFrozen, parentFinal, parentPublic, parentGeneric, parentHasInheritance, parentHasClassInheritance = ScopeUnknown, "", "", false, false, false, false, false, false
			inherited, ownDepth, contextUnread = nil, 0, true
		}
		if !skip && header.readHeaderLine(line) {
			continue
		}
		if skip || line == "" || strings.HasPrefix(line, "//") || strings.HasPrefix(line, "/*") {
			continue
		}
		// A line entered while a body frame was open is the declaration's
		// own statement text: its braces were counted above and nothing on
		// it declares API. Without this, an @_alwaysEmitIntoClient
		// initializer printed with its body emitted its call fragments as
		// phantom members and its locals as invented vars.
		if wasInBody {
			continue
		}

		// A protocol declares nothing to call, so it produces no Decl and
		// nothing below reads it. Its header is recorded separately: a
		// caller lowering a value of protocol type needs to know whether
		// the protocol is class-constrained, refines another, or has an
		// associated type, and no member line says any of that.
		if !tr.lost && scope == ScopeTopLevel {
			if p, ok := protocolHeader(line); ok {
				protoIndex[p.Name] = len(protocols)
				protocols = append(protocols, p)
			}
		}
		if scope == ScopeType && scopeName != "" {
			if name := associatedTypeName(line); name != "" {
				if i, ok := protoIndex[scopeName]; ok {
					protocols[i].AssociatedTypes = append(protocols[i].AssociatedTypes, name)
					protocols[i].Requirements = append(protocols[i].Requirements,
						ProtocolRequirement{Name: name, Kind: KindAssociatedType, Decl: -1})
				}
			}
		}

		// A property's accessors are printed inside its braces, one per
		// line, so they are read here rather than off the property's own
		// line. Leaving the block — or losing the nesting — ends it.
		if accessorOf != -1 && (tr.lost || depth < accessorDepth) {
			accessorOf = -1
		}
		if accessorOf != -1 && depth == accessorDepth {
			if a := accessorNames(line); a != nil {
				// A throwing accessor puts the keyword on its own
				// line — "get throws" — not on the var line, so a
				// property whose getter throws reads as
				// non-throwing off its own line. Measured, that
				// getter carries NO K in its symbol
				// ($s2m21GV1pSivg, the same shape as a
				// non-throwing one) and yet uses the x21
				// convention: the mangling cannot classify it, so
				// the accessor line is where the fact is.
				if t, _ := declThrows(line); t {
					decls[accessorOf].IsThrows = true
				}
				decls[accessorOf].Accessors = append(decls[accessorOf].Accessors, a...)
				currentAttributes, currentAvailability, currentODI = nil, nil, nil
				continue
			}
		}

		// An enum's cases are printed inside its braces, one line
		// holding one or several, as "case alpha, beta, gamma". The
		// line declares no keyword the scan below reads, so without
		// this the cases were dropped and every enum looked empty.
		if scope == ScopeType && parentKind == KindEnum {
			if names := enumCaseNames(line); names != nil {
				if i := lastDeclIndex(decls, KindEnum, scopeName); i != -1 {
					decls[i].Cases = append(decls[i].Cases, names...)
				}
				currentAttributes, currentAvailability, currentODI = nil, nil, nil
				continue
			}
		}

		// A line standing in an accessor block that the accessor scan
		// above did not consume declares no member: see accessorBlock.
		if inAccessorBlock {
			currentAttributes, currentAvailability, currentODI = nil, nil, nil
			continue
		}

		// An attribute-only line carries its attributes forward to the
		// declaration that follows. A line that also declares something
		// falls through to the scan below, which collects the same
		// attributes; collecting them here as well recorded each twice.
		// "@objc deinit" declares something and must not be mistaken for
		// an attribute-only line: a deinitializer names no keyword from
		// the list below, so without it the whole declaration was
		// swallowed and its @objc carried forward to the next one.
		// "init(" is excluded for the same reason: an
		// @_alwaysEmitIntoClient initializer prints its attributes, its
		// header and its body-opening brace on one line, and without the
		// exclusion that line was consumed here as attribute-run text.
		// The header never became a declaration; the lines of its body
		// then parsed inside the brace it left open, inventing members
		// from its locals and call fragments.
		//
		// Both this exclusion and the kind scan below handle the generic
		// form: the exclusion tests the "init" keyword rather than the
		// literal "init(", and the scan uses initDeclAt, which matches
		// "init(" and "init<" alike. An "init<F>(...)" header must reach
		// the scan; when it was consumed here as attribute-run text its
		// trailing brace pushed an unattributed scope frame and its body
		// lines parsed as phantom members at unknown depth.
		//
		// The keywords are looked for outside the line's string
		// literals. An attribute that quotes a declaration —
		// @available's message and renamed both do — names the keyword
		// in prose, and reading it as syntax invented a declaration per
		// attribute line; see [maskStringLiterals].
		keywords := line
		if strings.HasPrefix(line, "@") {
			keywords = maskStringLiterals(line)
		}
		if strings.HasPrefix(line, "@") &&
			!strings.Contains(keywords, "func ") && !strings.Contains(keywords, "struct ") &&
			!strings.Contains(keywords, "class ") && !strings.Contains(keywords, "enum ") &&
			!strings.Contains(keywords, "var ") && keywordIndex(keywords, "let") == -1 &&
			keywordIndex(keywords, "deinit") == -1 &&
			keywordIndex(keywords, "subscript") == -1 &&
			keywordIndex(keywords, "init") == -1 {
			for _, w := range strings.Fields(line) {
				if strings.HasPrefix(w, "@") {
					currentAttributes = append(currentAttributes, w)
				}
			}
			currentAvailability = append(currentAvailability, readAvailability(line)...)
			currentODI = append(currentODI, readOriginallyDefinedIn(line)...)
			continue
		}

		// A typealias declares no entry point, so it is not a
		// declaration and is not counted as one. What it does is give a
		// type a second spelling, and a member's signature may be
		// written in either. CryptoKit prints
		// "func finalize() -> CryptoKit.SHA256.Digest" beside
		// "typealias Digest = CryptoKit.SHA256Digest", and a mangler
		// handed the first spelling names a symbol no image exports.
		// The alias is recorded in a side table for exactly that
		// resolution; nothing in the accounting moves, because before
		// this the line named no keyword the scan reads and was
		// dropped.
		if at := keywordIndex(line, "typealias "); at != -1 && (firstBrace == -1 || at < firstBrace) {
			if name, rhs, ok := readTypealias(line[at+len("typealias "):]); ok {
				qualified := module + "." + name
				if scope == ScopeType && scopeName != "" {
					qualified = module + "." + scopeName + "." + name
				}
				// First spelling wins. An interface that prints
				// one name twice under different availability
				// prints the same right-hand side both times;
				// overwriting would make the answer depend on
				// scan order.
				if _, seen := aliases[qualified]; !seen {
					aliases[qualified] = rhs
				}
			}
			currentAttributes, currentAvailability, currentODI = nil, nil, nil
			continue
		}

		words := strings.Fields(line)
		for _, w := range words {
			if strings.HasPrefix(w, "@") {
				currentAttributes = append(currentAttributes, w)
			}
		}
		currentAvailability = append(currentAvailability, readAvailability(line)...)
		currentODI = append(currentODI, readOriginallyDefinedIn(line)...)

		var kind DeclKind
		isLet, isClassMember := false, false
		declAt := -1
		// deinit is read before func, and with keywordIndex rather than
		// Index, so that "func deinitialize(count:)" — a real
		// UnsafeMutablePointer method — stays a func. A deinitializer
		// takes no parameter list, so there is nothing after the
		// keyword to parse.
		if declAt = keywordIndex(line, "deinit"); declAt != -1 {
			kind = KindDeinit
		} else if declAt = strings.Index(line, "func "); declAt != -1 {
			kind = KindFunc
		} else if declAt = strings.Index(line, "struct "); declAt != -1 {
			kind = KindStruct
		} else if declAt = strings.Index(line, "class var "); declAt != -1 {
			// A type member declared "class" rather than "static".
			// It is read before "class " because the nominal scan
			// would otherwise take it for a class declaration named
			// "var" -- a phantom declaration that is neither the
			// property nor a refusal of it.
			//
			// What it exports depends on the enclosing class and not
			// on the keyword, measured on a two-class probe: in a
			// non-final class it exports a dispatch thunk (...vgZTj)
			// and no concrete getter, and the thunk selects the
			// override out of the self register; in a final class
			// there is nothing to override, so it exports a concrete
			// getter and no thunk. staticGetterRefusal splits the
			// two and refuses each for its own reason.
			kind, isClassMember = KindVar, true
		} else if declAt = strings.Index(line, "class "); declAt != -1 {
			kind = KindClass
		} else if declAt = strings.Index(line, "enum "); declAt != -1 {
			kind = KindEnum
		} else if declAt = strings.Index(line, "var "); declAt != -1 {
			kind = KindVar
		} else if declAt = keywordIndex(line, "let "); declAt != -1 {
			// A stored constant. Before this it named no keyword the
			// scan read, so "public static let `default`" — the
			// declaration this slice calls in CoreAIDelegates — was
			// swallowed whole: not accepted, not refused, invisible,
			// and therefore uncountable and undisclosable. It is read
			// with keywordIndex rather than Index because "Outlet "
			// contains "let ".
			kind, isLet = KindVar, true
		} else if declAt = initDeclAt(line); declAt != -1 {
			kind = KindInit
		} else if declAt = keywordIndex(line, "subscript"); declAt != -1 {
			// Before this, "subscript" named no keyword the scan read,
			// so a subscript and every accessor line inside its braces
			// were swallowed whole. A swallowed declaration is neither
			// accepted nor refused but invisible, and an invisible
			// declaration cannot be counted, refused by name or
			// disclosed. See TestT3SubscriptsAreParsed.
			kind = KindSubscript
		} else {
			currentAttributes, currentAvailability, currentODI = nil, nil, nil
			continue
		}

		// A public nominal declared in a chain of public, non-generic
		// nominals inside a simple local extension is a nested type, not an
		// extension member. Preserve the complete parent path. Generator
		// admission retains NestedInExtension as provenance.
		if (kind == KindStruct || kind == KindEnum) && scope == ScopeExtension &&
			depth <= len(tr.stack) && keywordIndex(line, "public ") >= 0 {
			if parent, ok := localNestedScope(tr.stack[:depth], module, decls, knownDecls); ok {
				nestedInExtension = true
				scope = ScopeType
				scopeName = parent.name
				parentKind = parent.declKind
				parentFrozen = parent.frozen
				parentFinal = parent.final
				parentGeneric = parent.generic
				parentHasInheritance = parent.inheritance
				parentHasClassInheritance = parent.classInheritance
			}
		}

		// A declaration standing after a brace this same line opened is
		// inside that brace, not inside the scope the line began in:
		// "extension A { public struct S {" declares S inside A. Reading
		// the nesting through a line rather than between lines is the
		// parser this tracker refuses to become, so the scope is unread.
		if firstBrace != -1 && declAt > firstBrace {
			scope, scopeName = ScopeUnknown, ""
			inherited, ownDepth, contextUnread = nil, 0, true
		}

		d := Decl{
			Module:                    module,
			Kind:                      kind,
			Scope:                     scope,
			ScopeName:                 scopeName,
			ParentType:                scopeName,
			ParentKind:                parentKind,
			ParentFrozen:              parentFrozen,
			ParentFinal:               parentFinal,
			ParentGeneric:             parentGeneric,
			ParentPublic:              parentPublic,
			ParentHasInheritance:      parentHasInheritance,
			ParentHasClassInheritance: parentHasClassInheritance,
			NestedInExtension:         nestedInExtension,
			Attributes:                currentAttributes,
			Availability:              append(append([]Availability(nil), enclosingAvailability...), currentAvailability...),
			IsPublic:                  keywordIndex(line, "public ") >= 0,
			Indirect:                  kind == KindEnum && keywordIndex(line, "indirect ") >= 0,
		}

		// The mangling module. A declaration's own clauses answer it; a
		// declaration that writes none inherits the answer from the frame
		// enclosing it, because a moved nominal takes its members with it
		// and a moved extension block moves every member it holds. With
		// neither, the mangling module is the declaring module — which is
		// the assumption that must not be made silently, since it is what
		// emits _$s19CoreAIDelegates... for a declaration whose symbol
		// names 13CoreAIRuntime.
		d.ManglingModule = module
		d.OriginallyDefinedIn = currentODI
		own, unread := manglingOverride(currentODI)
		switch {
		case unread:
			d.ManglingModuleUnread = true
		case own != "":
			d.ManglingModule = own
		default:
			outer, outerClauses, outerUnread := tr.manglingContext()
			switch {
			case outerUnread:
				d.ManglingModuleUnread = true
				d.OriginallyDefinedIn = outerClauses
			case outer != "":
				d.ManglingModule = outer
				d.OriginallyDefinedIn = outerClauses
			}
		}

		if scope == ScopeExtension {
			d.ExtensionRawTarget = ext.extRaw
			d.ExtensionModule = ext.extModule
			d.ExtensionNominal = ext.extNominal
			d.ExtensionQualified = ext.extQualified
			d.ExtensionConformance = ext.extConformance
			d.ExtensionWhere = ext.extWhere
			d.ExtensionGeneric = ext.extGeneric
			// The nesting is the one the declaration stands in, read
			// before this line was consumed -- the same point and the
			// same reason the scope above it is read at. Measuring it
			// from the stack as it is now counts a brace this very
			// line opened, and a property is the shape that opens one:
			// "public var v: Int {" pushed its own accessor block, so
			// every property of every extension read as nested and was
			// refused for a property of the parser rather than one of
			// the declaration. Measured under controlled variation --
			// one same-module extension holding a "{ get }" property
			// and a block-free func -- the property reported nested and
			// the func did not.
			d.ExtensionNested = depth > 1
			d.ExtensionRequirements = ext.extRequirements
			d.ExtensionOriginallyDefinedIn = ext.originallyDefinedIn
			d.ExtensionManglingModule = module
			if ext.manglingModule != "" {
				d.ExtensionManglingModule = ext.manglingModule
			}
			if ext.manglingModuleUnread {
				d.ManglingModuleUnread = true
			}
		}

		// keywordIndex rather than Contains, so that "nonmutating set"
		// does not read as mutating and a type named Statics does not
		// read as static. These flags refuse declarations, so a false
		// positive is a binding silently withheld.
		//
		// The throws effect is not read with keywordIndex, because a
		// keyword scan cannot tell the declaration's own effect from
		// the effect of a function type it mentions. See [declThrows]
		// for the three over-matches that scan had — a throwing closure
		// parameter, an inout-of-throwing-function parameter, and
		// throws(Never) — each of which withheld a binding silently.
		d.IsStatic = keywordIndex(line, "static ") != -1
		d.IsFinal = keywordIndex(line, "final ") != -1
		d.IsLet = isLet
		d.IsOverridableTypeMember = isClassMember
		if isClassMember {
			// "class var" is a type member: it takes the same self
			// register a static does, and IsStatic is what every
			// reader of that fact tests.
			d.IsStatic = true
		}
		d.IsMutating = keywordIndex(line, "mutating ") != -1
		d.IsThrows, d.ThrowsType = declThrows(line)

		// declSpelling is the text a declaration's own generic parameter
		// list stands in: after the name for a func or a nominal, and
		// between the keyword and the parameter list for an initializer,
		// which spells the list with no name in front of it.
		declSpelling := ""
		if kind == KindFunc {
			// The parameter list opens at the first parenthesis after the
			// declaration's own name, not at the first one on the line: an
			// attribute may carry parenthesized arguments of its own, as
			// "@inline(never) public func f(_ v: Int)" does, and reading
			// from the start of the line takes the attribute's argument for
			// the whole signature.
			if idx := strings.Index(line, "func "); idx != -1 {
				after := idx + len("func ")
				if parenIdx := strings.Index(line[after:], "("); parenIdx != -1 {
					start := after + parenIdx
					d.Name = strings.TrimSpace(line[after:start])
					declSpelling = d.Name
					if end := matchParen(line, start); end != -1 {
						d.Params = parseParams(line[start+1 : end])
						d.Results = parseResult(line[end+1:])
					}
				}
			}
		} else if kind == KindInit {
			// Anchored on the initializer keyword for the same reason.
			if idx := initDeclAt(line); idx != -1 {
				after := idx + len("init")
				if parenIdx := strings.Index(line[after:], "("); parenIdx != -1 {
					start := after + parenIdx
					between := strings.TrimSpace(line[after:start])
					if strings.HasPrefix(between, "?") {
						d.InitFailability = FailableOptional
						between = strings.TrimSpace(between[1:])
					} else if strings.HasPrefix(between, "!") {
						d.InitFailability = FailableIUO
						between = strings.TrimSpace(between[1:])
					}
					declSpelling = between
					if end := matchParen(line, start); end != -1 {
						d.Params = parseParams(line[start+1 : end])
						d.Results = []string{}
					}
				}
			}
		} else if kind == KindSubscript {
			// A subscript has no name. Its parameter list opens at the
			// first parenthesis after the keyword and its value type
			// follows the arrow, exactly as a function's result does.
			if idx := keywordIndex(line, "subscript"); idx != -1 {
				after := idx + len("subscript")
				if parenIdx := strings.Index(line[after:], "("); parenIdx != -1 {
					start := after + parenIdx
					declSpelling = strings.TrimSpace(line[after:start])
					if end := matchParen(line, start); end != -1 {
						d.Params = parseIndices(line[start+1 : end])
						d.Results = parseResult(line[end+1:])
					}
				}
			}
		} else if kind == KindVar {
			idx := strings.Index(line, "var ")
			if isLet {
				idx = keywordIndex(line, "let ")
			}
			rest := strings.TrimSpace(line[idx+4:])
			if end := strings.IndexAny(rest, ":={"); end != -1 {
				d.Name = unquoteIdentifier(strings.TrimSpace(rest[:end]))
				if rest[end] == ':' {
					typ := strings.TrimSpace(rest[end+1:])
					if stop := strings.IndexAny(typ, "={"); stop != -1 {
						typ = strings.TrimSpace(typ[:stop])
					}
					if typ != "" {
						d.Results = []string{typ}
					}
				}
			}
		} else if kind == KindStruct || kind == KindClass || kind == KindEnum {
			kw := "struct "
			switch kind {
			case KindClass:
				kw = "class "
			case KindEnum:
				kw = "enum "
			}
			idx := strings.Index(line, kw)
			if idx != -1 {
				rest := line[idx+len(kw):]
				fields := strings.Fields(rest)
				if len(fields) > 0 {
					d.Name = fields[0]
					if colonIdx := strings.Index(d.Name, ":"); colonIdx != -1 {
						d.Name = d.Name[:colonIdx]
					}
				}
				declSpelling = nominalHead(rest)
			}
		}
		for i := range d.Params {
			d.Params[i].Type = CanonicalTypeSpelling(d.Params[i].Type)
		}
		for i := range d.Results {
			d.Results[i] = CanonicalTypeSpelling(d.Results[i])
		}

		// A generic signature means type parameters on the declaration
		// itself, which stand between the name and the parameter list.
		// Angle brackets anywhere on the line would also match a
		// concrete generic type in a parameter, such as SIMD4<Float>,
		// and hide the real reason such a declaration is refused.
		//
		// What marks a declaration generic is unchanged by reading its
		// signature. A name carrying an angle bracket names no symbol
		// swiftmangle produces, whether the brackets hold a parameter
		// list or an operator, so it is still truncated here and still
		// marked: which declarations are refused is a separate question
		// from which facts are read about them, and moving both at once
		// would reclassify declarations no measurement covers.
		if kind == KindFunc {
			if i := strings.Index(d.Name, "<"); i != -1 {
				d.Attributes = append(d.Attributes, "generic_sig")
				d.Name = strings.TrimSpace(d.Name[:i])
			}
		} else if kind == KindInit {
			// An initializer's generic parameter list is the text between
			// `init` and its argument list. Do not inspect the whole line:
			// concrete parameter types such as UnsafePointer<Int8> are
			// generic uses, not a generic declaration.
			if strings.HasPrefix(strings.TrimSpace(declSpelling), "<") {
				d.Attributes = append(d.Attributes, "generic_sig")
			}
		} else if kind == KindSubscript {
			if strings.HasPrefix(strings.TrimSpace(declSpelling), "<") {
				d.Attributes = append(d.Attributes, "generic_sig")
			}
		} else if strings.Contains(line, "<") && strings.Contains(line, ">") {
			d.Attributes = append(d.Attributes, "generic_sig")
		}

		if strings.Contains(line, "async") {
			d.Attributes = append(d.Attributes, "async_sig")
			d.IsAsync = true
		}

		// The declaration's own generic signature: the type parameters it
		// declares, the constraints inside that list, and the where clause
		// at the end of the line. A var declares no type parameters, so it
		// states no signature: "public var xs: Swift.Array<Swift.Int>"
		// applies generic arguments and declares nothing.
		list := parseGenericList(declSpelling)
		d.GenericParamsUnread = list.has && !list.read
		d.GenericContextUnread = contextUnread
		d.GenericParams = inherited
		for i, name := range list.params {
			d.GenericParams = append(d.GenericParams, GenericParam{Name: name, Depth: ownDepth, Index: i})
		}
		d.GenericRequirements = list.reqs
		if clause := whereClause(line); clause != "" {
			d.GenericRequirements = append(d.GenericRequirements, parseRequirements(clause)...)
		}

		// The use sites: what the signature abstracts over, applied. A
		// dependent member is one only when its root is a parameter in
		// scope, so the requirements and the types are read against the
		// parameters read above.
		inScope := make(map[string]bool, len(d.GenericParams))
		for _, g := range d.GenericParams {
			inScope[g.Name] = true
		}
		for i, p := range d.Params {
			d.Substitutions = append(d.Substitutions, substitutionsOf(SubstitutionParam, i, p.Type)...)
		}
		for i, r := range d.Results {
			d.Substitutions = append(d.Substitutions, substitutionsOf(SubstitutionResult, i, r)...)
		}
		for _, r := range d.GenericRequirements {
			d.DependentMembers = appendDependentMembers(d.DependentMembers, r.Subject, inScope)
			d.DependentMembers = appendDependentMembers(d.DependentMembers, r.Object, inScope)
		}
		for _, p := range d.Params {
			d.DependentMembers = appendDependentMembers(d.DependentMembers, p.Type, inScope)
		}
		for _, r := range d.Results {
			d.DependentMembers = appendDependentMembers(d.DependentMembers, r, inScope)
		}

		decls = append(decls, d)
		// A member printed inside a protocol's braces is a requirement,
		// and its position among its siblings is recorded here because
		// nothing downstream can reconstruct it: File.Decls is one flat
		// slice interleaving every declaration in the file.
		if d.ParentKind == KindProtocol && !tr.lost && scope == ScopeType {
			if i, ok := protoIndex[scopeName]; ok {
				protocols[i].Requirements = append(protocols[i].Requirements,
					ProtocolRequirement{Name: d.Name, Kind: d.Kind, Decl: len(decls) - 1})
			}
		}
		currentAttributes, currentAvailability, currentODI = nil, nil, nil
		// A property or a subscript that opened a brace on this line owns
		// the accessor lines that follow, until the block closes. A block
		// printed entirely on the declaration's own line — "{ get set }" —
		// closes before any of them, so that form is read here instead.
		// The measured format prints one accessor per line, but a
		// hand-written interface may use either, and reading both only
		// ever adds a refusal.
		//
		// A subscript's block is read for the same reason a property's is,
		// and it is the fact the coroutine refusal rests on: the interface
		// prints _read and _modify inside a coroutine subscript's braces
		// and get and set inside an ordinary one's. The symbol table does
		// not say it — swiftc exports working cig and cis thunks around
		// the coroutine — so the interface is the measurement.
		if (kind == KindVar || kind == KindSubscript) && firstBrace != -1 && !tr.lost {
			decls[len(decls)-1].Accessors = accessorNames(line[firstBrace:])
			accessorOf, accessorDepth = len(decls)-1, depth+1
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if !grammarSet {
		// A file with no declarations still states which compiler wrote
		// it, and a caller reads the grammar off the result either way.
		gram = SelectGrammar(header.CompilerVersion)
	}
	resolveExtensionProvenance(decls, protocols, module)
	resolveSuperclassRequirements(decls, module)
	for i := range protocols {
		protocols[i].RequirementOrderWhy = requirementOrderWhy(&protocols[i])
	}
	return &File{Header: header, Grammar: gram, Decls: decls, Protocols: protocols, Typealiases: aliases}, nil
}

// requirementOrderWhy names the shape whose printed body is not the protocol's
// requirement list, and returns "" when it is.
//
// Each of these was measured rather than assumed. A refining protocol's table
// leads with one slot per inherited protocol, holding that protocol's witness
// table rather than a function, and the inherited requirements are reached
// through it and are printed in the other protocol's body, not in this one. A
// marker protocol emits no descriptor and no table at all. An @objc protocol's
// requirements are reached by selector, so there is no slot to number.
func requirementOrderWhy(p *Protocol) string {
	for _, a := range p.Attributes {
		switch a {
		case "@_marker":
			return "marker protocol; the compiler checks it and emits no protocol descriptor and no witness table, so it has no requirement slots"
		case "@objc":
			return "@objc protocol; its requirements are reached by selector rather than by a witness table slot"
		}
	}
	for _, in := range p.Inherited {
		if in == "AnyObject" || in == "Swift.AnyObject" {
			// A class constraint adds no requirement and no slot.
			continue
		}
		return "protocol refines " + in + "; the inherited requirements are printed in that protocol's body and reached through a leading slot of this one, so the printed order here is not the whole requirement order"
	}
	return ""
}

// protocolHeader reads a protocol declaration's header off one line.
//
// The second result is false for a line that does not declare a protocol, and
// for one that declares it after another scope keyword: the brace tracker reads
// the first keyword as the one whose body the line opens, so a protocol behind
// another keyword stands in a scope this parser did not follow.
func protocolHeader(line string) (Protocol, bool) {
	at := keywordIndex(line, "protocol ")
	if at == -1 {
		return Protocol{}, false
	}
	for _, kw := range scopeKeywords {
		if kw.word == "protocol " {
			continue
		}
		if i := keywordIndex(line, kw.word); i != -1 && i < at {
			return Protocol{}, false
		}
	}
	rest := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(line[at+len("protocol "):]), "{"))
	p := Protocol{Name: headerName(rest), Public: keywordIndex(line[:at], "public ") >= 0}
	if p.Name == "" {
		return Protocol{}, false
	}
	if i := strings.Index(rest, ":"); i != -1 {
		for _, in := range strings.Split(rest[i+1:], ",") {
			if in = strings.TrimSpace(in); in != "" {
				p.Inherited = append(p.Inherited, in)
			}
		}
	}
	for _, w := range strings.Fields(line[:at]) {
		if strings.HasPrefix(w, "@") {
			p.Attributes = append(p.Attributes, w)
		}
	}
	return p, true
}

// associatedTypeName reads the name out of an "associatedtype E" line, which
// an interface prints inside the protocol's braces and which declares no
// callable entity. It is empty for every other line.
func associatedTypeName(line string) string {
	if keywordIndex(line, "associatedtype ") != 0 {
		return ""
	}
	return headerName(line[len("associatedtype "):])
}

func ParseFile(path string) (*File, error) {
	return ParseModuleFile(path, "")
}

// ParseModuleFile parses path and resolves extension provenance against module.
//
// A file on disk that states no language version is reported to
// GrammarWarnings, naming the path. Parse itself is silent: a fragment handed
// to it in memory has no path to add a version line to, and a warning nobody
// can act on is noise that hides the one that matters.
func ParseModuleFile(path, module string) (*File, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	parsed, err := Parse(f, module)
	if err != nil {
		return nil, err
	}
	if parsed.Grammar.Fallback != "" {
		fmt.Fprintf(GrammarWarnings, "swiftinterface: %s: %s; both module separators were accepted, "+
			"which cannot fail on a printer change — add a swift-compiler-version line to whatever wrote it\n",
			path, parsed.Grammar.Fallback)
	}
	return parsed, nil
}

// ResolveExtensionProvenance records which extension members have a uniquely
// resolved local public nominal parent: a struct, an enum, or a class that is
// final. It deliberately preserves the extension scope; binding eligibility is
// a later generator decision.
//
// A struct is admitted for the same reason a final class is, and the earlier
// final-class-only rule was narrower than the fact it stood on. What the rule
// is about is dispatch: a member of a non-final class may be overridden, so
// the direct symbol is not what a caller holding a subclass must reach. A
// struct cannot be subclassed, so a member of one has no dispatch thunk and
// the direct symbol is the only entry point there is. Restricting to final
// classes refused every struct extension in the SDK — AIModel is a struct
// (7AIModelV), as are swiftfixture.E1xHost and Foundation.UUID — for a hazard
// none of them has.
//
// An enum is admitted by K1 for the same dispatch reason: an enum cannot be
// subclassed either. Only the LOCAL resolver admits one. A same-module
// extension carries no extension-context component in the mangling, so the
// enum's letter appears in exactly one place — the nominal itself, O — and
// swiftmangle's TestK1EnumStaticAgainstCompiler holds that against the
// compiler. [ResolveImportedExtensions] still refuses an enum, because a
// FOREIGN extension does write an extension-context component and the letter
// inside that component was not measured.
func ResolveExtensionProvenance(decls []Decl, module string) {
	resolveExtensionProvenance(decls, nil, module)
}

// descriptionGetter identifies concrete String getters whose calling convention
// does not require the extension's protocol witness table. Other conformance
// members retain their existing refusal.
func descriptionGetter(d *Decl) bool {
	return d.Kind == KindVar && !d.IsStatic && !d.IsAsync && !d.IsThrows &&
		(d.Name == "description" || d.Name == "debugDescription") &&
		len(d.Params) == 0 && len(d.Results) == 1 && d.Results[0] == "Swift.String" &&
		len(d.Accessors) == 1 && d.Accessors[0] == "get"
}

// nestedValueTextFactory is the one nested static factory whose indirect
// resilient result and String argument have a measured generated route. Keep
// this opt-in as narrow as descriptionGetter: resolving every nested
// extension target would admit generic and literal/collection factories whose
// metadata and witness conventions remain unmeasured.
func nestedValueTextFactory(d *Decl) bool {
	return d.Kind == KindFunc && d.IsStatic && !d.IsAsync && !d.IsThrows &&
		d.Name == "text" && d.ExtensionNominal == "URL.Template.Value" &&
		len(d.Params) == 1 && d.Params[0].Type == "Swift.String" &&
		len(d.Results) == 1 && d.Results[0] == "Foundation.URL.Template.Value"
}

// nestedValueStringLiteralInit is the concrete consuming String initializer
// of URL.Template.Value. Live SIL reports an owned String and an indirect
// owned Value result; neither the thin metatype nor a witness table is passed.
// Other literal and collection initializers keep their existing boundary.
func nestedValueStringLiteralInit(d *Decl) bool {
	return d.Kind == KindInit && d.IsPublic && !d.IsAsync && !d.IsThrows &&
		!d.IsStatic && !d.IsMutating && d.InitFailability == FailableNone &&
		d.ExtensionModule == "Foundation" && d.ExtensionNominal == "URL.Template.Value" &&
		len(d.GenericParams) == 0 && !d.GenericParamsUnread && !d.GenericContextUnread && len(d.Params) == 1 &&
		d.Params[0].Label == "stringLiteral" && d.Params[0].Type == "Swift.String" &&
		!d.Params[0].InOut && d.Params[0].Ownership == "" && !d.Params[0].Escaping &&
		len(d.Results) == 0
}

// nestedFormatStyleFormat is URL.FormatStyle's FormatStyle witness,
// format(_: URL) -> String. It is declared in a conformance extension of a
// nested target, but its concrete entry point takes the URL and the style
// @in_guaranteed and answers an owned String (SIL, measured), and its mangling
// carries no conformance component, so neither the witness table nor the
// nested path is an input to the call. Keep it as narrow as
// descriptionGetter: the parse strategy and the component builders in the
// same extensions have their own unmeasured shapes.
func nestedFormatStyleFormat(d *Decl) bool {
	return d.Kind == KindFunc && !d.IsStatic && !d.IsAsync && !d.IsThrows && !d.IsMutating &&
		d.Name == "format" && d.ExtensionNominal == "URL.FormatStyle" &&
		len(d.Params) == 1 && d.Params[0].Type == "Foundation.URL" && !d.Params[0].InOut &&
		len(d.Results) == 1 && d.Results[0] == "Swift.String"
}

// nestedFormatStyleBuilder is one of URL.FormatStyle's component builders,
// scheme(_:) through fragment(_:): a display option in, a new style out. Each
// takes the option and the style @in_guaranteed and answers the style @out
// (SIL, measured for all eight), and the extension declaring them states no
// conformance. The generator binds them only where format(_:) is bound, since
// that is the one member that can read the style they answer.
func nestedFormatStyleBuilder(d *Decl) bool {
	if d.Kind != KindFunc || d.IsStatic || d.IsAsync || d.IsThrows || d.IsMutating ||
		d.ExtensionNominal != "URL.FormatStyle" || d.ExtensionConformance ||
		len(d.Params) != 1 || d.Params[0].InOut ||
		len(d.Results) != 1 || d.Results[0] != "Foundation.URL.FormatStyle" {
		return false
	}
	switch d.Params[0].Type {
	case "Foundation.URL.FormatStyle.ComponentDisplayOption", "Foundation.URL.FormatStyle.HostDisplayOption":
		return true
	}
	return false
}

func resolveExtensionProvenance(decls []Decl, protocols []Protocol, module string) {
	type nominal struct {
		kind                   DeclKind
		public, final, generic bool
	}
	n := make(map[string][]nominal)
	for _, d := range decls {
		if d.Kind != KindClass && d.Kind != KindStruct && d.Kind != KindEnum && d.Kind != KindProtocol {
			continue
		}
		// Extension headers name nested targets with their complete local
		// path (for example URL.Template.VariableName), while the
		// declaration parser records that path in ParentType. Keep the
		// existing top-level key and add the measured nested spelling.
		// This is provenance, not a guess: every segment came from a
		// nominal declaration read from this interface. A duplicate path
		// remains ambiguous through the existing len(matches) check.
		name := d.Name
		if i := strings.Index(name, "<"); i >= 0 {
			name = name[:i]
		}
		if d.Scope == ScopeTopLevel {
			n[name] = append(n[name], nominal{d.Kind, d.IsPublic, d.IsFinal, len(d.GenericParams) > 0})
		} else if d.Scope == ScopeType && d.ParentType != "" {
			n[d.ParentType+"."+name] = append(n[d.ParentType+"."+name], nominal{d.Kind, d.IsPublic, d.IsFinal, len(d.GenericParams) > 0})
		}
	}
	for _, p := range protocols {
		n[p.Name] = append(n[p.Name], nominal{kind: KindProtocol, public: p.Public})
	}
	for i := range decls {
		d := &decls[i]
		if d.Scope != ScopeExtension {
			continue
		}
		d.ExtensionResolutionWhy = "extension target unresolved"
		if d.ExtensionNested {
			d.ExtensionResolutionWhy = "nested extension"
			continue
		}
		if !d.ExtensionQualified {
			d.ExtensionResolutionWhy = "extension target is not module-qualified"
			continue
		}
		if d.ExtensionModule != module {
			d.ExtensionResolutionWhy = "extension target is foreign module"
			continue
		}
		if d.ExtensionConformance && !nestedValueStringLiteralInit(d) && !descriptionGetter(d) && !nestedFormatStyleFormat(d) && !nestedParseStrategyMember(d) {
			d.ExtensionResolutionWhy = "extension has conformance"
			continue
		}
		if d.ExtensionWhere {
			d.ExtensionResolutionWhy = "extension has where clause"
			continue
		}
		if d.ExtensionGeneric {
			d.ExtensionResolutionWhy = "extension target is generic"
			continue
		}
		// The only nested-target route measured here is the concrete
		// String description getter. Its ABI is the same owned-value
		// getter already admitted for nested values, and the receiver
		// declaration supplies the metadata path. Other nested-target
		// members keep the boundary until their own receiver and context
		// contracts are measured; resolving them here would widen the
		// census merely because a nominal happened to be declared.
		if strings.Contains(d.ExtensionNominal, ".") && !nestedValueStringLiteralInit(d) && !descriptionGetter(d) && !nestedValueTextFactory(d) && !nestedFormatStyleFormat(d) && !nestedFormatStyleBuilder(d) && !nestedParseStrategyMember(d) && !nestedParseStrategyBuilder(d) {
			d.ExtensionResolutionWhy = "extension target is missing or ambiguous"
			continue
		}
		matches := n[d.ExtensionNominal]
		if len(matches) != 1 {
			d.ExtensionResolutionWhy = "extension target is missing or ambiguous"
			continue
		}
		if !matches[0].public {
			d.ExtensionResolutionWhy = "extension target is not public"
			continue
		}
		if matches[0].generic {
			d.ExtensionResolutionWhy = "extension target is generic"
			continue
		}
		if matches[0].kind == KindProtocol {
			d.ExtensionResolutionWhy = "extension target is a protocol; witness and conforming-self dispatch are unmeasured"
			continue
		}
		if matches[0].kind == KindClass && !matches[0].final {
			d.ExtensionResolutionWhy = "extension target is not a final class"
			continue
		}
		d.ExtensionResolved = true
		d.ExtensionResolutionWhy = ""
		d.ExtensionNominalKind = matches[0].kind
	}
}

// An ImportedNominal is what one module's interface says about one of its own
// top-level types, for the benefit of another module that extends it.
//
// It exists so that a fact about a foreign type is read rather than assumed.
// The extension-context mangling needs the extended type's kind -- the letter
// after its name, V for a struct and C for a class -- and the extending
// module's interface never states it. Guessing it produces a well-formed
// symbol naming a declaration that does not exist.
type ImportedNominal struct {
	Kind    DeclKind
	Public  bool
	Final   bool
	Generic bool
}

// Nominals is what decls say about module's own public top-level types, keyed
// by the qualified spelling an extension header writes: "CoreAIRuntime.AIModel".
//
// It is the input [ResolveImportedExtensions] takes for the modules an
// interface extends but does not declare.
func Nominals(decls []Decl, module string) map[string]ImportedNominal {
	return NominalsWithProtocols(decls, nil, module)
}

// NominalsWithProtocols is Nominals plus protocol declarations. Protocols
// carry no callable declaration of their own, but their presence and kind are
// provenance facts an extension refusal must report accurately.
func NominalsWithProtocols(decls []Decl, protocols []Protocol, module string) map[string]ImportedNominal {
	out := make(map[string]ImportedNominal)
	for i := range decls {
		d := &decls[i]
		if d.Scope != ScopeTopLevel {
			continue
		}
		switch d.Kind {
		case KindStruct, KindClass, KindEnum, KindProtocol:
		default:
			continue
		}
		// The key is the base name. An extension header writes the type
		// without its parameter list -- "extension Other::Generic" --
		// while the declaration writes "Generic<T>", so keying on the
		// declaration's spelling would report every generic type as
		// absent rather than as generic, which is the wrong refusal.
		name := d.Name
		if i := strings.Index(name, "<"); i >= 0 {
			name = name[:i]
		}
		key := module + "." + name
		if _, dup := out[key]; dup {
			// Two top-level declarations of one name: which one an
			// extension names is not decidable from here, so the
			// answer is withheld rather than picked. A key present
			// with a zero kind resolves nothing below.
			out[key] = ImportedNominal{}
			continue
		}
		out[key] = ImportedNominal{
			Kind:    d.Kind,
			Public:  d.IsPublic,
			Final:   d.IsFinal,
			Generic: len(d.GenericParams) > 0,
		}
	}
	for _, p := range protocols {
		key := module + "." + p.Name
		if _, dup := out[key]; dup {
			out[key] = ImportedNominal{}
			continue
		}
		out[key] = ImportedNominal{Kind: KindProtocol, Public: p.Public}
	}
	return out
}

// ResolveImportedExtensions resolves the extension members
// [ResolveExtensionProvenance] declined because the extended type belongs to
// another module, using what that module's own interface says about the type.
//
// It is a separate pass, and separate on purpose: with no imported facts a
// caller gets exactly the answers it got before, and every member it does
// resolve rests on a type declaration that was read out of a file rather than
// inferred from the extension header. imported is keyed as [Nominals] keys it.
//
// The member is left refused, with the reason ResolveExtensionProvenance
// already wrote, whenever the extended type is absent from imported, is not
// public, is a non-final class, is generic, or is a kind whose members'
// mangling this has not measured.
func ResolveImportedExtensions(decls []Decl, module string, imported map[string]ImportedNominal) {
	for i := range decls {
		d := &decls[i]
		if d.Scope != ScopeExtension || d.ExtensionResolved {
			continue
		}
		if d.ExtensionModule == "" || d.ExtensionModule == module || !d.ExtensionQualified || d.ExtensionNested {
			continue
		}
		// The three header facts ResolveExtensionProvenance checks after
		// the module comparison are checked again here rather than
		// assumed away: a foreign extension reports the module first, so
		// reaching this says nothing about the other three.
		switch {
		case d.ExtensionConformance:
			d.ExtensionResolutionWhy = "extension has conformance"
			continue
		case d.ExtensionWhere:
			d.ExtensionResolutionWhy = "extension has where clause"
			continue
		case d.ExtensionGeneric:
			d.ExtensionResolutionWhy = "extension target is generic"
			continue
		}
		n, ok := imported[d.ExtensionModule+"."+d.ExtensionNominal]
		if !ok {
			d.ExtensionResolutionWhy = "extension target " + d.ExtensionModule + "." + d.ExtensionNominal +
				" is a foreign type whose own module's interface was not read"
			continue
		}
		switch {
		case !n.Public:
			d.ExtensionResolutionWhy = "extension target is not public"
			continue
		case n.Generic:
			d.ExtensionResolutionWhy = "extension target is generic"
			continue
		case n.Kind == KindClass && !n.Final:
			d.ExtensionResolutionWhy = "extension target is not a final class"
			continue
		case n.Kind != KindStruct && n.Kind != KindClass:
			d.ExtensionResolutionWhy = "extension target is a " + string(n.Kind) +
				"; only a struct's and a final class's extension context is measured"
			continue
		}
		d.ExtensionResolved = true
		d.ExtensionResolutionWhy = ""
		d.ExtensionNominalKind = n.Kind
	}
}

// scopeTracker follows the brace nesting of a .swiftinterface line by line.
//
// It is not a Swift parser and must not become one. It is a brace counter that
// knows enough to not count a brace inside a comment or a string literal, and
// that gives up loudly rather than quietly when the nesting stops making sense.
// Giving up is the whole design: a member of an actor reported as top level is
// a wrong answer, while a member reported as unknown is a refusal, and every
// shape this counter cannot read must land on the second.

// initDeclAt finds where an initializer declaration begins on a line.
// Initializers have no name between the keyword and their parameter list,
// but they may carry a failability marker ('?' or '!') and a generic
// parameter list: "init(", "init?(", "init!(", "init<", "init?<", "init!<"
// are all initializer declarations. Without handling "init<", generic
// initializers printed with @_alwaysEmitIntoClient bodies were invisible
// to the declaration scan and never became counted entries in the census.
// Without handling "init?" and "init!", failable and implicitly unwrapped
// initializers were similarly dropped and invisible.
func initDeclAt(line string) int {
	for i := 0; ; {
		j := keywordIndex(line[i:], "init")
		if j == -1 {
			return -1
		}
		pos := i + j
		rest := strings.TrimLeft(line[pos+len("init"):], " \t")
		if strings.HasPrefix(rest, "?") || strings.HasPrefix(rest, "!") {
			rest = strings.TrimLeft(rest[1:], " \t")
		}
		if strings.HasPrefix(rest, "(") || strings.HasPrefix(rest, "<") {
			return pos
		}
		i = pos + len("init")
	}
}

type scopeTracker struct {
	stack []scopeFrame
	// comment is the depth of open /* */ comments. Swift nests them.
	comment int
	// strDelim closes a multi-line string literal left open, or is empty.
	strDelim string
	// lost records that the nesting was read wrong. There is no recovering
	// from it: once the depth is off by one, every scope after it is a
	// guess, so the tracker reports unknown for the rest of the file.
	lost bool
	// pendingODI is the @_originallyDefinedIn run read from the attribute
	// lines above the line being consumed. An attribute run stands on its
	// own lines, so a frame pushed by the header below it cannot see the run
	// on the header line alone.
	pendingODI []OriginallyDefinedIn
	// pendingAvailability is the @available run read from those same lines,
	// carried for the same reason and consumed at the same point.
	pendingAvailability []Availability
}

// opensStatementBody reports whether a brace this line opens holds the
// declaration's own statement text rather than a scope with members.
//
// Two shapes print a body in a .swiftinterface: an @inlinable or
// @_alwaysEmitIntoClient func or init, whose brace holds statements, and an
// accessor of such a property or subscript, written "get {" on its own line.
// A var or subscript header's brace is NOT a statement body: it opens an
// accessor block whose lines are accessor declarations and are read as such.
// "subscript" is excluded for that reason even though it names parameters like
// a func.
func opensStatementBody(line string) bool {
	if keywordIndex(line, "func") != -1 || keywordIndex(line, "init") != -1 {
		return true
	}
	// An accessor keyword counts only as the line's leading token, after an
	// optional mutating/nonmutating modifier. Matching it anywhere would
	// make any line mentioning a property named "set" open a body.
	f := strings.Fields(line)
	for len(f) > 1 && (strings.HasPrefix(f[0], "@") || f[0] == "mutating" || f[0] == "nonmutating") {
		f = f[1:]
	}
	if len(f) == 0 {
		return false
	}
	for _, w := range accessorKeywords {
		if f[0] == w {
			return true
		}
	}
	return false
}

// inDeclBody reports whether any currently-open frame holds a declaration's
// own statement text. Per-frame identity, not absolute depth: a sibling
// declaration opening later at the same nesting level must parse normally,
// which a depth comparison cannot distinguish from the body it replaced.
func (t *scopeTracker) inDeclBody() bool {
	for i := range t.stack {
		if t.stack[i].body {
			return true
		}
	}
	return false
}

type scopeFrame struct {
	kind ScopeKind
	// body records that this frame holds a declaration's own statement
	// text: @_alwaysEmitIntoClient and @inlinable initializers and funcs
	// print their bodies inline. Lines read while such a frame is anywhere
	// on the stack are that declaration's statements, not members.
	body bool
	// accessorBlock records that this frame is a var's or subscript's
	// accessor block. Its lines are accessor declarations — including
	// shapes this parser does not name, such as an init accessor written
	// "@storageRestrictions(...) init(initialValue)" — and never members,
	// so a line in it that the accessor scan did not consume is dropped
	// rather than emitted as an invented declaration.
	accessorBlock    bool
	name             string
	declKind         DeclKind
	frozen           bool
	final            bool
	generic          bool
	inheritance      bool
	classInheritance bool
	public           bool
	extRaw           string
	extModule        string
	extNominal       string
	extQualified     bool
	extConformance   bool
	extWhere         bool
	extGeneric       bool
	// originallyDefinedIn is every @_originallyDefinedIn clause on the
	// declaration that opened the frame — those written on the header line
	// and those on the attribute lines immediately above it. manglingModule
	// is the one module they name, or empty, and manglingModuleUnread
	// records a run that names more than one.
	//
	// This is a frame field rather than a Decl field alone because the
	// declarations inside the frame inherit it: a struct moved to another
	// module takes its members with it, and every member of a moved
	// extension block is moved. Before it existed, an attribute run above an
	// extension header was cleared at the header and reached nothing.
	originallyDefinedIn  []OriginallyDefinedIn
	manglingModule       string
	manglingModuleUnread bool
	// availability is every @available clause on the declaration that
	// opened the frame. It is a frame field for the same reason
	// originallyDefinedIn is: the members inherit it. A framework states a
	// whole block's availability once, on the extension header — CoreAI's
	// deviceArchitectureName is inside "@available(macOS 27.0, ...)
	// extension CoreAIRuntime::AIModel" and writes no clause of its own —
	// so a member read without the header's clause is a member whose
	// availability was not read, and it is bound with no gate at all.
	availability []Availability
	// genericParams are the type parameters the frame's own declaration
	// spells, in order. An extension spells none even when its target is
	// generic: it names them only in extRequirements below.
	genericParams []string
	// extRequirements are the requirements an extension header states.
	extRequirements []Requirement
}

// manglingContext reports the module an enclosing declaration moves everything
// inside it to, innermost first, or empty when none does. unread reports that
// an enclosing declaration states an override this package did not read, which
// is not the same answer as no override.
func (t *scopeTracker) manglingContext() (module string, clauses []OriginallyDefinedIn, unread bool) {
	if t.lost {
		return "", nil, false
	}
	for i := len(t.stack) - 1; i >= 0; i-- {
		f := &t.stack[i]
		if f.manglingModuleUnread {
			return "", f.originallyDefinedIn, true
		}
		if f.manglingModule != "" {
			return f.manglingModule, f.originallyDefinedIn, false
		}
	}
	return "", nil, false
}

// availabilityContext is every @available clause the frames enclosing a
// declaration state, outermost first. A declaration writing its own clause
// adds to this rather than replacing it: an extension available from macOS
// 27.0 whose member is available from macOS 28.0 is reachable on neither 26 nor
// 27, and the stricter of the two is not knowable without holding both.
func (t *scopeTracker) availabilityContext() []Availability {
	if t.lost {
		return nil
	}
	var out []Availability
	for i := range t.stack {
		out = append(out, t.stack[i].availability...)
	}
	return out
}

func (t *scopeTracker) extensionFacts() scopeFrame {
	for i := len(t.stack) - 1; i >= 0; i-- {
		if t.stack[i].kind == ScopeExtension {
			return t.stack[i]
		}
	}
	return scopeFrame{}
}

// scope reports the scope enclosing a declaration read at the current position.
func (t *scopeTracker) scope() (ScopeKind, string, DeclKind, bool, bool, bool, bool, bool, bool) {
	if t.lost {
		return ScopeUnknown, "", "", false, false, false, false, false, false
	}
	// The innermost frame does not decide this on its own. An enclosing
	// frame still shapes the symbol, so the chain is ranked: an unread
	// frame anywhere leaves everything inside it unread, then an actor
	// anywhere, then an extension anywhere, and only then the innermost
	// frame. Without the extension rank, "extension A { struct S { func f"
	// reported f as an ordinary type member and Classify called it
	// bindable; FuzzScope found exactly that.
	//
	// Ranking actor above the innermost frame over-refuses — a struct
	// declared inside an actor is not itself actor-isolated — which is the
	// direction to err.
	var actor, ext *scopeFrame
	for i := len(t.stack) - 1; i >= 0; i-- {
		f := &t.stack[i]
		switch f.kind {
		case ScopeUnknown:
			return ScopeUnknown, "", "", false, false, false, false, false, false
		case ScopeActor:
			if actor == nil {
				actor = f
			}
		case ScopeExtension:
			if ext == nil {
				ext = f
			}
		}
	}
	switch {
	case actor != nil:
		return ScopeActor, actor.name, "", false, false, false, false, false, false
	case ext != nil:
		return ScopeExtension, ext.name, "", false, false, false, false, false, false
	}
	if n := len(t.stack); n > 0 {
		f := t.stack[n-1]
		name := f.name
		parentPublic := true
		if f.kind == ScopeType {
			var parts []string
			for _, outer := range t.stack[:n] {
				if outer.kind == ScopeType && outer.name != "" {
					parts = append(parts, outer.name)
					if !outer.public {
						parentPublic = false
					}
				}
			}
			name = strings.Join(parts, ".")
		}
		return f.kind, name, f.declKind, f.frozen, f.final, parentPublic, f.generic, f.inheritance, f.classInheritance
	}
	return ScopeTopLevel, "", "", false, false, false, false, false, false
}

// localNestedTypeScope reports a public, non-generic struct or enum declared
// in a chain of public, non-generic struct or enum declarations inside a
// simple extension of a local public nominal. Usually the outer parent header
// was already consumed; when it follows the extension, Parse's second pass
// reads it from the first pass. Anything outside that measured shape is left
// to the conservative extension rule in scope.
//
// The enum leaf was admitted after the 147-framework census counted its
// members: a member of an enum declared inside an extension block was refused
// as "nested extension" whatever its own shape, and the same member written in
// the enum's own body was classified on that shape. The compiler mangles the
// two alike (TestK7NestedEnumInExtension pins the receiver path), so the
// difference was the parser's and not the declaration's.
func (t *scopeTracker) localNestedTypeScope(module string, decls, knownDecls []Decl) (scopeFrame, bool) {
	if t.lost || len(t.stack) < 2 {
		return scopeFrame{}, false
	}
	nested, ok := localNestedScope(t.stack, module, decls, knownDecls)
	if !ok || (nested.declKind != KindStruct && nested.declKind != KindEnum) {
		return scopeFrame{}, false
	}
	return nested, true
}

func localNestedScope(stack []scopeFrame, module string, decls, knownDecls []Decl) (scopeFrame, bool) {
	if len(stack) == 0 || stack[0].kind != ScopeExtension {
		return scopeFrame{}, false
	}
	ext := stack[0]
	outer, ok := localExtensionParent(ext, module, decls, knownDecls)
	if !ok {
		return scopeFrame{}, false
	}
	parent := scopeFrame{
		kind: ScopeType, name: ext.extNominal, declKind: outer.Kind,
		final: outer.IsFinal, public: outer.IsPublic,
	}
	parts := []string{ext.extNominal}
	for i := 1; i < len(stack); i++ {
		frame := stack[i]
		if frame.kind != ScopeType || !frame.public || frame.generic ||
			(frame.declKind != KindStruct && frame.declKind != KindEnum) {
			return scopeFrame{}, false
		}
		parts = append(parts, frame.name)
		parent = frame
		parent.name = strings.Join(parts, ".")
	}
	return parent, true
}

// localExtensionParent resolves the nominal a simple local extension extends
// to its declaration: a public, non-generic struct, enum or final class of
// this module. A dotted target names a nested nominal, and each segment after
// the first is resolved as a public, non-generic struct or enum declared in
// the body of the one before it -- the same chain localNestedScope walks
// downward from the extension, walked upward from its header. The whole path
// is read, never assumed: a segment declared in no body, in more than one, or
// as a class or a generic refuses the extension.
func localExtensionParent(ext scopeFrame, module string, decls, knownDecls []Decl) (Decl, bool) {
	if ext.kind != ScopeExtension || !ext.extQualified || ext.extModule != module ||
		ext.extNominal == "" || ext.extConformance || ext.extWhere || ext.extGeneric {
		return Decl{}, false
	}
	if knownDecls != nil {
		decls = knownDecls
	}
	parts := strings.Split(ext.extNominal, ".")
	var match Decl
	found := false
	for i := range decls {
		d := decls[i]
		if d.Scope != ScopeTopLevel || d.Name != parts[0] {
			continue
		}
		switch d.Kind {
		case KindStruct, KindEnum:
		case KindClass:
			if !d.IsFinal {
				return Decl{}, false
			}
		default:
			continue
		}
		if found || !d.IsPublic || len(d.GenericParams) != 0 || d.GenericParamsUnread {
			return Decl{}, false
		}
		match, found = d, true
	}
	if !found {
		return Decl{}, false
	}
	for k := 1; k < len(parts); k++ {
		if match.Kind == KindClass {
			return Decl{}, false
		}
		parent := strings.Join(parts[:k], ".")
		var next Decl
		nextFound := false
		for i := range decls {
			d := decls[i]
			if d.Scope != ScopeType || d.ParentType != parent || d.Name != parts[k] {
				continue
			}
			if d.Kind != KindStruct && d.Kind != KindEnum {
				continue
			}
			if nextFound || !d.IsPublic || len(d.GenericParams) != 0 || d.GenericParamsUnread {
				return Decl{}, false
			}
			next, nextFound = d, true
		}
		if !nextFound {
			return Decl{}, false
		}
		match = next
	}
	return match, true
}

// needsOrderIndependentNestedPass reports whether the first pass found the
// first public nominal in a local extension's nested chain while its uniquely
// usable parent appears later in the file. Most interfaces need one pass.
func needsOrderIndependentNestedPass(decls []Decl, module string) bool {
	for i := range decls {
		d := &decls[i]
		if (d.Kind != KindStruct && d.Kind != KindEnum) || !d.IsPublic ||
			d.Scope != ScopeExtension || d.ExtensionNested {
			continue
		}
		ext := scopeFrame{
			kind:           ScopeExtension,
			extRaw:         d.ExtensionRawTarget,
			extModule:      d.ExtensionModule,
			extNominal:     d.ExtensionNominal,
			extQualified:   d.ExtensionQualified,
			extConformance: d.ExtensionConformance,
			extWhere:       d.ExtensionWhere,
			extGeneric:     d.ExtensionGeneric,
		}
		if _, ok := localExtensionParent(ext, module, nil, decls); ok {
			return true
		}
	}
	return false
}

// genericContext reports the type parameters the enclosing declarations
// declare, outermost first, the depth a declaration's own parameters take, and
// whether an enclosing declaration contributes parameters that were not read.
//
// An extension of a generic type does not spell its parameters: it constrains
// them by name in a where clause, or applies arguments to its target, and
// either way the arity is not on the header line. Such a frame therefore
// contributes no parameters and leaves the context unread, which makes the
// depth reported here a lower bound rather than Swift's depth.
func (t *scopeTracker) genericContext() ([]GenericParam, int, bool) {
	if t.lost {
		return nil, 0, true
	}
	var out []GenericParam
	depth, unread := 0, false
	for _, f := range t.stack {
		if f.kind == ScopeExtension && (f.extWhere || f.extGeneric) {
			unread = true
			continue
		}
		if len(f.genericParams) == 0 {
			continue
		}
		for i, name := range f.genericParams {
			out = append(out, GenericParam{Name: name, Depth: depth, Index: i, Inherited: true})
		}
		depth++
	}
	return out, depth, unread
}

// advance consumes one line, updating the nesting. It returns the index of the
// first opening brace it counted, or -1 if the line opened nothing: a
// declaration standing after that brace is inside a scope this line opened, not
// inside the one the line began in.
func (t *scopeTracker) advance(line string) int {
	if t.lost {
		return -1
	}
	header := headerFrame(line)
	// The attribute run above the header and any clause on the header line
	// itself state one fact together, so they are joined before the frame is
	// pushed. A frame whose kind was not read is left alone: nothing inside
	// it is bindable, so a module recorded for it would be a fact about a
	// declaration this counter cannot see.
	if header.kind != ScopeUnknown {
		header.originallyDefinedIn = append(append([]OriginallyDefinedIn(nil), t.pendingODI...), readOriginallyDefinedIn(line)...)
		header.manglingModule, header.manglingModuleUnread = manglingOverride(header.originallyDefinedIn)
		header.availability = append(append([]Availability(nil), t.pendingAvailability...), readAvailability(line)...)
	}
	pushed := false
	first := -1
	for i := 0; i < len(line); {
		if t.strDelim != "" {
			j := strings.Index(line[i:], t.strDelim)
			if j == -1 {
				return first
			}
			i += j + len(t.strDelim)
			t.strDelim = ""
			continue
		}
		if t.comment > 0 {
			switch {
			case strings.HasPrefix(line[i:], "*/"):
				t.comment--
				i += 2
			case strings.HasPrefix(line[i:], "/*"):
				t.comment++
				i += 2
			default:
				i++
			}
			continue
		}
		switch {
		case strings.HasPrefix(line[i:], "//"):
			return first
		case strings.HasPrefix(line[i:], "/*"):
			t.comment++
			i += 2
		case line[i] == '"' || line[i] == '#':
			if n := t.skipString(line, i); n != i {
				i = n
			} else {
				i++
			}
		case line[i] == '{':
			// Only the first brace on a line can be attributed to
			// that line's declaration keyword. A second one opens
			// something this counter did not read.
			f := scopeFrame{kind: ScopeUnknown}
			if !pushed {
				f, pushed = header, true
				first = i
			}
			t.stack = append(t.stack, f)
			i++
		case line[i] == '}':
			if len(t.stack) == 0 {
				t.lost = true
				return first
			}
			t.stack = t.stack[:len(t.stack)-1]
			i++
		default:
			i++
		}
	}
	return first
}

// skipString skips the string literal beginning at i and returns the index just
// past it, or i unchanged if no literal begins there. A multi-line literal left
// open records its closing delimiter for the next line; a single-line one left
// open cannot be anything this tracker read correctly, so it gives up.
func (t *scopeTracker) skipString(line string, i int) int {
	pounds := 0
	for i+pounds < len(line) && line[i+pounds] == '#' {
		pounds++
	}
	j := i + pounds
	if j >= len(line) || line[j] != '"' {
		return i
	}
	quotes := `"`
	if strings.HasPrefix(line[j:], `"""`) {
		quotes = `"""`
	}
	closing := quotes + line[i:i+pounds]
	j += len(quotes)
	// A backslash escapes only in a literal with no pound delimiters.
	if pounds == 0 && quotes == `"` {
		for ; j < len(line); j++ {
			if line[j] == '\\' {
				j++
				continue
			}
			if line[j] == '"' {
				return j + 1
			}
		}
	} else if k := strings.Index(line[j:], closing); k != -1 {
		return j + k + len(closing)
	}
	if quotes == `"""` {
		t.strDelim = closing
		return len(line)
	}
	t.lost = true
	return len(line)
}

// scopeKeywords are the keywords that decide what a line's opening brace opens,
// in no particular order: the one appearing first in the line wins, so that
// "public func f(_ c: Swift.AnyClass)" opens a function body rather than a
// class body. A keyword not listed here, and any body opened by a func or a
// var, is ScopeUnknown: this counter does not read function bodies, and a
// declaration found inside one has no business being bound.
var scopeKeywords = []struct {
	word string
	kind ScopeKind
}{
	{"extension ", ScopeExtension},
	{"actor ", ScopeActor},
	{"struct ", ScopeType},
	{"class ", ScopeType},
	{"enum ", ScopeType},
	{"protocol ", ScopeType},
	{"func ", ScopeUnknown},
	{"var ", ScopeUnknown},
	{"subscript", ScopeUnknown},
}

// headerFrame reads what a line's first opening brace opens.
func headerFrame(line string) scopeFrame {
	best := -1
	frame := scopeFrame{kind: ScopeUnknown}
	for _, kw := range scopeKeywords {
		i := keywordIndex(line, kw.word)
		if i == -1 || best != -1 && i >= best {
			continue
		}
		best = i
		frame = scopeFrame{kind: kw.kind}
		if kw.kind != ScopeUnknown {
			frame.name = headerName(line[i+len(kw.word):])
			if kw.kind == ScopeExtension {
				rest := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(line[i+len(kw.word):]), "{"))
				frame.extRaw = rest
				frame.extWhere = strings.Contains(rest, " where ")
				frame.extConformance = strings.Contains(rest, " : ")
				frame.extGeneric = strings.Contains(rest, "<") || strings.Contains(rest, ">")
				if clause := whereClause(rest); clause != "" {
					frame.extRequirements = parseRequirements(clause)
				}
				if j := strings.Index(rest, " where "); j >= 0 {
					rest = strings.TrimSpace(rest[:j])
				}
				if j := strings.Index(rest, " : "); j >= 0 {
					rest = strings.TrimSpace(rest[:j])
				}
				frame.extQualified, frame.extModule, frame.extNominal = splitExtensionSubject(rest)
			}
			if kw.kind == ScopeType {
				frame.public = keywordIndex(line, "public ") >= 0
				switch kw.word {
				case "struct ":
					frame.declKind = KindStruct
				case "class ":
					frame.declKind = KindClass
				case "enum ":
					frame.declKind = KindEnum
				case "protocol ":
					// A protocol is not a nominal a member can
					// be bound against, and before D1 this
					// frame left declKind empty, which made a
					// requirement indistinguishable from a
					// member whose enclosing scope was unread.
					frame.declKind = KindProtocol
				}
				frame.frozen = keywordIndex(line, "@frozen") != -1
				frame.final = keywordIndex(line, "final ") != -1
				rest := strings.TrimSpace(line[i+len(kw.word):])
				frame.generic = strings.Contains(rest, "<") && strings.Contains(rest, ">")
				frame.inheritance = strings.Contains(rest, ":")
				frame.classInheritance = nominalHasClassInheritance(rest, frame.declKind)
				// The nominal's own type parameters, which its members
				// inherit. headerName has already cut the name at the
				// first '<', so the list is read off the head of rest.
				frame.genericParams = parseGenericList(nominalHead(rest)).params
			}
		}
	}
	return frame
}

// measuredInOutPointee are the inout pointee types whose caller-side storage
// B4 measured end to end: one integer word written by the callee.
// Int and Int64 are the same 64-bit layout on this target and both
// spellings appear in interfaces; the unsigned pair is the same word read with
// a different sign.
//
// The Bool exception below is scoped to the measured Void function route.
// A narrower integer is absent because the callee writes only its own bytes; a
// Double is absent because no fixture has been run through the float path; a
// struct is absent because assigning through the address destroys the old
// value.
var measuredInOutPointee = map[string]bool{
	"Swift.Int":    true,
	"Swift.Int64":  true,
	"Swift.UInt":   true,
	"Swift.UInt64": true,
}

// HasherInOutPointee is the one non-integer inout pointee the classifier
// admits: Swift.Hasher, the parameter of every Hashable conformance's
// hash(into:). It is not in measuredInOutPointee because its storage is not a
// word the caller reads back. It is a @frozen, BitwiseCopyable stdlib struct
// (Swift.swiftinterface: `@frozen public struct Hasher { internal var _core:
// Swift.Hasher._Core }`, _Core = _TailBuffer(1 word) + _State(8 words)) whose
// storage the caller allocates, initializes with Hasher.init(), lends to the
// callee through the inout address, and consumes with Hasher.finalize(). The
// generator measures that storage against MemoryLayout<Hasher> in its own
// gate; the classifier only names the type.
const HasherInOutPointee = "Swift.Hasher"

// declThrows reads the throws effect of the declaration line itself, as
// distinct from the throws effect of a type the line mentions.
//
// The two are different facts and a keyword scan cannot separate them. Both of
//
//	public func f_paramThrows(_ g: (Swift.Int) throws -> Swift.Int)
//	public func f_selfThrows(_ g: (Swift.Int) -> Swift.Int) throws
//
// contain the token "throws"; only the second one throws. Measured, the two
// mangle as yyS2iKXEF and yyS2iXEKF: the declaration's own K is the one in
// terminal position, and a K followed by the function-type sigil XE or c
// belongs to an operand. In the interface text the same distinction is
// bracket depth — the declaration's own effect stands at depth zero — and
// position relative to the top-level arrow, since
//
//	public func f() -> (Swift.Int) throws -> Swift.Int
//
// has a depth-zero throws that belongs to the result type.
//
// The returned error type is the typed-throws spelling, empty for an untyped
// throw. throws(Swift.Never) is not a throw at all: measured, nv.n1(Int)
// throws(Never) -> Int mangles $s2nv2n1yS2iF, byte-identical in shape to the
// non-throwing nv.n3, with no K.
func declThrows(line string) (throws bool, errorType string) {
	depth := 0
	for i := 0; i < len(line); i++ {
		// The arrow is read before the bracket depth, because its
		// second byte is a closing angle bracket and counting it would
		// take the depth negative.
		if line[i] == '-' && i+1 < len(line) && line[i+1] == '>' {
			if depth == 0 {
				// Past the top-level arrow the text is the
				// result type, whose own effects are not this
				// declaration's.
				return false, ""
			}
			i++
			continue
		}
		switch line[i] {
		case '(', '[', '<', '{':
			depth++
			continue
		case ')', ']', '>', '}':
			depth--
			continue
		}
		if depth != 0 {
			continue
		}
		for _, w := range [...]string{"throws", "rethrows"} {
			if !strings.HasPrefix(line[i:], w) {
				continue
			}
			if keywordIndex(line[i:], w) != 0 {
				continue
			}
			// rethrows and throws are byte-identical in the mangled
			// name — measured, two modules differing only in the
			// keyword produce the same symbol set — so they are one
			// effect here. What separates them is the closure
			// parameter rethrows requires, which the callback tier
			// classifies on its own.
			rest := strings.TrimSpace(line[i+len(w):])
			if !strings.HasPrefix(rest, "(") {
				return true, ""
			}
			j := strings.Index(rest, ")")
			if j == -1 {
				return true, "(unread)"
			}
			t := strings.TrimSpace(rest[1:j])
			switch t {
			case "Swift.Never", "Never":
				// Measured: nv.n1(Int) throws(Never) -> Int
				// mangles $s2nv2n1yS2iF, no K, the same shape as
				// a function that cannot throw at all.
				return false, ""
			case "any Swift.Error", "any Error", "Swift.Error", "Error":
				// Measured: nv.n2(Int) throws(any Error) -> Int
				// mangles $s2nv2n2yS2iKF, a bare K. The spelling
				// is the explicit form of the untyped throw and
				// canonicalises to it, so it is the untyped ABI
				// and not a typed one with Error as the type.
				return true, ""
			}
			return true, t
		}
	}
	return false, ""
}

// maskStringLiterals blanks the contents of every double-quoted string literal
// on the line, keeping its length so that an index into the result indexes the
// original just as well.
//
// An attribute's message is prose, not syntax. swiftc prints
//
//	@available(macOS, deprecated: 100000.0, message: "Use init(filePath:directoryHint:relativeTo:) instead")
//
// above four of Foundation.URL's deprecated initializers, and the declaration
// scan read "init(" out of that sentence: each such line became a phantom
// initializer with one parameter labelled filePath and typed
// "directoryHint:relativeTo:". Foundation.URL alone carried 20 of them, every
// one counted as a declaration and refused as an ambiguous initializer.
func maskStringLiterals(line string) string {
	b := []byte(line)
	quoted := false
	for i := 0; i < len(b); i++ {
		switch {
		case quoted && b[i] == '\\':
			b[i] = ' '
			if i+1 < len(b) {
				i++
				b[i] = ' '
			}
		case b[i] == '"':
			quoted = !quoted
		case quoted:
			b[i] = ' '
		}
	}
	return string(b)
}

// keywordIndex finds word in line at identifier boundaries on both sides, so
// that "AnyClass" does not contain the keyword "class " and "rethrowsCount"
// does not contain "rethrows". The trailing check matters only for a word not
// already ending in a separator; the scope keywords carry a trailing space and
// are unaffected by it.
func keywordIndex(line, word string) int {
	for i := 0; ; {
		j := strings.Index(line[i:], word)
		if j == -1 {
			return -1
		}
		j += i
		end := j + len(word)
		leadOK := j == 0 || !isIdentByte(line[j-1])
		tailOK := !isIdentByte(word[len(word)-1]) || end == len(line) || !isIdentByte(line[end])
		if leadOK && tailOK {
			return j
		}
		i = j + 1
	}
}

// unquoteIdentifier strips the backquotes swiftc prints around a declaration
// name that is also a Swift keyword. The quoting is source syntax and is not
// part of the identifier: AIModelCache's static property prints as `default`
// and its symbol carries 7default, so a name kept with its quotes mangles a
// nine-character identifier that no image exports.
func unquoteIdentifier(name string) string {
	if len(name) >= 2 && name[0] == '`' && name[len(name)-1] == '`' {
		return name[1 : len(name)-1]
	}
	return name
}

func isIdentByte(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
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

// scopeLabel names a scope in a reason string. A scope whose name did not
// parse is reported as unnamed rather than left as an empty quotation.
func scopeLabel(name string) string {
	if name == "" {
		return "(unnamed)"
	}
	return name
}

// headerName reads the declared name out of what follows a scope keyword, so
// that "System.FilePath {" and "Foo : Bar {" both yield their type.
//
// A single ':' ends the name and opens an inheritance clause; a doubled one is
// part of it. Swift 6.4 prints a qualified name as "Module::Type" where 6.3.3
// prints "Module.Type", so "extension swiftfixture::T1cxBox : ..." cut at the
// first ':' yields the module and loses the type — which is what named every
// extension member of a 6.4 interface after "swiftfixture" rather than after
// the type it extends. The separator is then reported as ".", so that one
// declaration has one scope name whichever compiler printed the interface —
// the same both-spellings-one-answer rule splitExtensionSubject holds.
func headerName(rest string) string {
	rest = strings.TrimSpace(rest)
	for i := 0; i < len(rest); i++ {
		switch rest[i] {
		case ' ', '\t', '<', '{', ',', '(':
			rest = rest[:i]
		case ':':
			if i+1 < len(rest) && rest[i+1] == ':' {
				i++
				continue
			}
			rest = rest[:i]
		default:
			continue
		}
		break
	}
	return strings.ReplaceAll(rest, "::", ".")
}

// nominalHasClassInheritance reports the superclass entry in a nominal's
// inheritance clause. Swift puts a class superclass first; the remaining
// entries are conformances. Structs and enums cannot have a superclass, so
// their clauses contain conformances only.
func nominalHasClassInheritance(rest string, kind DeclKind) bool {
	if kind != KindClass {
		return false
	}
	colon := strings.Index(rest, ":")
	if colon < 0 {
		return false
	}
	clause := strings.TrimSpace(rest[colon+1:])
	if i := strings.Index(clause, "{"); i >= 0 {
		clause = clause[:i]
	}
	if i := strings.Index(clause, " where "); i >= 0 {
		clause = clause[:i]
	}
	return strings.TrimSpace(strings.Split(clause, ",")[0]) != ""
}

// staticGetterRefusal says why a static property is not one of the static
// shapes that are measured, or returns an empty reason when it is.
//
// The measured shapes are the getter of a get-only static property of a
// non-generic struct and the getter of a get-only static property of a
// non-generic final class. What makes each callable is not that "static
// works": it is that for both the self register is dead, established by
// controlled variation rather than read off a disassembly.
//
// The struct case: the fixture's struct static members were called from Go
// with self in {the correct metatype, 0, another type's metatype, 0xdeadbeef}
// and every one of them returned the same answer in all four runs.
//
// The class case, measured on H27 against the shipped CoreAIDelegates and
// reproduced under controlled variation on a two-class probe: the getter of
// AIModelCache.default returned the same singleton with self in {the class's
// own metatype, 0, another type's metatype, the instance itself}, and its
// disassembly never reads x20 at all. The same probe shows why this is a
// property of "static" and not of "class": a class `static let` and a class
// `static var` each export a concrete getter and no thunk, while a `class var`
// of a NON-FINAL class exports only a dispatch thunk and a method descriptor,
// and that thunk selects its override out of the register — 53 for the base
// metatype, 63 for the subclass's, and a fault at 0x50 for zero. The same
// `class var` in a FINAL class cannot be overridden and exports a concrete
// getter and no thunk, which swiftmangle's TestF1ClassStaticAgainstCompiler
// asserts both halves of.
//
// So the boundary is static against overridable, not struct against class and
// not the keyword, and the neighbours each keep a refusal for a reason of their
// own:
//
//   - A `class var` of a non-final class dispatches through a thunk that loads
//     a vtable word out of the register, and no concrete getter is exported to
//     call instead.
//   - A `class var` of a final class does export a concrete getter, so the
//     mechanical reason is gone and the honest one remains: whether that
//     getter reads the self register was not measured, and nothing generated
//     calls one.
//   - A non-final class is refused earlier, by the extension resolver for an
//     extension member and here for a body member: an overridable type's
//     static member was not measured.
//   - An enum is admitted by K1. It is not a third case but the same one: an
//     enum cannot be subclassed, so a static member of one exports a concrete
//     getter and no thunk, exactly as a struct's does. Measured on DEV against
//     the shipped CryptoKit — SecureEnclave.isAvailable, whose symbol differs
//     from SHA256Digest.byteCount's in the nominal letter (O against V) and
//     the result letter (Sb against Si) and in nothing else — and gated
//     against the compiler in swiftmangle's TestK1EnumStaticAgainstCompiler.
//   - A generic type's metadata is not in the self register at all; measured,
//     it arrives in x0 as an ordinary hidden argument.
//   - A settable stored property exports a setter and a modify coroutine
//     beside the getter, and nothing here calls either. A `let` exports
//     neither, which is why it is admitted with no accessor block at all.
func staticGetterRefusal(d *Decl) (Verdict, string) {
	if d.IsOverridableTypeMember {
		// Measured under controlled variation on DEV, in
		// swiftmangle's TestF1ClassStaticAgainstCompiler, and it is
		// not what the keyword suggests: what decides the export is
		// overridability and not the word "class". In a non-final
		// class a class var exports a dispatch thunk (...vgZTj) and no
		// concrete getter, and the thunk selects the override out of
		// the self register. In a FINAL class the same declaration
		// cannot be overridden, so it exports a concrete getter and no
		// thunk -- the same export a static var has.
		//
		// The final case is therefore refused for a different reason
		// from the non-final one, and the reason is honest: the symbol
		// exists and is nameable, and what has not been measured is
		// whether its self register is read. Nothing generated calls
		// one, so nothing here has looked.
		if d.Scope == ScopeType && d.ParentFinal {
			return VerdictMetatypeSelf, "class var of final class " + scopeLabel(d.ScopeName) +
				"; it cannot be overridden, so it exports a concrete getter and no thunk, but whether its self register is read was not measured and only static is"
		}
		return VerdictClassDispatch, "class var " + scopeLabel(d.ScopeName) +
			"; an overridable type member exports a dispatch thunk that selects its override out of the self register, and no concrete getter"
	}
	kind, label, final := DeclKind(""), "", false
	switch d.Scope {
	case ScopeType:
		kind, label, final = d.ParentKind, scopeLabel(d.ScopeName), d.ParentFinal
		if !d.ParentPublic || !isClientVisible(d.ParentType) {
			return VerdictUnsupportedShape, "parent type " + label + " is not client-visible"
		}
		if d.ParentGeneric {
			return VerdictMetatypeSelf, "static property of generic type " + label +
				"; a generic type's metadata is a hidden argument rather than the self register, and it is not supplied"
		}
	case ScopeExtension:
		// Reaching here means the provenance resolved, which is what
		// read the kind off the extended type's own declaration. Both
		// resolvers refuse a non-final class before recording a kind,
		// so a class that reached here is final.
		kind, label, final = d.ExtensionNominalKind, scopeLabel(d.ScopeName), true
	default:
		return VerdictUnmeasured, "unmeasured: static property at " + string(d.Scope) +
			" scope; only a member of a struct or of a final class is measured"
	}
	switch {
	case kind == KindStruct:
	case kind == KindEnum:
	case kind == KindClass && final:
	case kind == KindClass:
		return VerdictMetatypeSelf, "static property of non-final class " + label +
			"; the self register is measured for a non-generic struct and for a non-generic final class, and an overridable type's static member is not measured"
	default:
		which := string(kind)
		if which == "" {
			which = "type of unread kind"
		}
		return VerdictMetatypeSelf, "static property of " + which + " " + label +
			"; the self register is measured for a non-generic struct, a non-generic enum and a non-generic final class, and a " + which + " is none of them"
	}
	if len(d.Results) != 1 {
		return VerdictUnmeasured, "unmeasured: static property with no readable type"
	}
	// A let has no accessor block to print, because it has no setter and no
	// modify coroutine; a computed get-only property prints "{ get }". Both
	// are get-only and each proves it a different way, so the absence is
	// read through IsLet rather than through the empty slice, which a
	// stored var also produces.
	if d.IsLet {
		return "", ""
	}
	if len(d.Accessors) != 1 || d.Accessors[0] != "get" {
		got := "no accessor block"
		if len(d.Accessors) > 0 {
			got = strings.Join(d.Accessors, " ")
		}
		return VerdictUnmeasured, "unmeasured: static property with accessors " + got +
			"; only the getter of a get-only static property is called"
	}
	return "", ""
}

func Classify(d *Decl, handle uintptr) {
	// A function's symbol is mangled from its name, so a func Parse
	// recorded without one names nothing to look up. Reporting it as a
	// direct call claims a symbol exists for a name that was never read:
	// "func f<T", wrapped before its parameter list, and the malformed
	// "public func (x: Int)" both parse into a nameless func.
	//
	// Only a func is checked. Parse records no name for a var or an init
	// at all, so refusing on an empty name there would refuse every one of
	// them for a reason that is about the parser rather than the symbol.
	if d.Kind == KindFunc && d.Name == "" {
		d.Verdict = VerdictNoSymbol
		d.Reason = "no declaration name"
		return
	}

	// A deinitializer is checked before the attributes, because no
	// attribute makes one callable and "@objc deinit" is how every class
	// in a framework interface spells it. Until Parse read the keyword it
	// declared nothing at all; the risk now is the opposite one, so the
	// refusal is what it must reach.
	if d.Kind == KindDeinit {
		// Two entry points, measured by demangling a compiled fixture:
		// "fd" is the destroying deinit and "fD" the deallocating one,
		// as in $s1F3BoxCfd and $s1F3BoxCfD. Both were global in the
		// fixture, and a class that inherits from NSObject exported
		// only the deallocating one, so a probe that resolves whichever
		// name it finds first picks a convention rather than reading
		// it: one destroys the stored properties and the other also
		// frees the object.
		//
		// The deeper problem is ownership, not naming. A deinitializer
		// is called by the runtime when the last reference goes away.
		// Calling it from Go destroys an object that ARC still counts
		// as live, and the release that follows runs it a second time.
		// Nothing here tracks the refcount, so there is no call site
		// for this that could be correct.
		d.Verdict = VerdictDeinitializer
		d.Reason = "deinitializer; the runtime calls it when the last reference drops"
		return
	}

	// The accessor shapes are checked before the attributes, for the same
	// reason the deinitializer is: no attribute makes a coroutine or an
	// addressor callable, and in the shipping stdlib these accessors
	// almost always carry @inlinable or @_transparent, which would
	// otherwise decide the answer and hide the convention. Attribute order
	// on the line must not pick between two true refusals.
	for _, a := range d.Accessors {
		switch a {
		case "_read", "_modify":
			// A yield-once coroutine, not a function. It is entered,
			// yields the storage, and is resumed through a separate
			// entry — the measured $s3Acc1SV4compSivM drags a
			// ...vM.resume.0 behind it — over a frame allocated by
			// the runtime. swift_coroFrameDealloc does not even
			// resolve, so the lifecycle is not callable as
			// described. See Dispatch, open question 4.
			d.Verdict = VerdictAccessorCoroutine
			d.Reason = "coroutine accessor " + a + "; the yield-once convention is unmeasured"
			return
		case "unsafeAddress", "unsafeMutableAddress":
			// An addressor returns a pointer into the property's
			// storage and the caller loads or stores through it.
			// The symbols are ordinary exported globals — measured
			// as $s5AddrP1AV4addrSivlu and ...vau — so the blocker
			// is naming them, not the convention. It is separate
			// from the coroutine case because the unblock path is.
			d.Verdict = VerdictAccessorAddressor
			d.Reason = "addressor " + a + "; the lu and au symbols are not mangled"
			return
		}
	}

	for _, attr := range d.Attributes {
		// @inlinable and @_alwaysEmitIntoClient are not the same fact and
		// do not get the same reason. A public @inlinable declaration
		// keeps its ordinary ABI entry point: 720 of 951 in the shipping
		// Swift.swiftinterface have an exported symbol and 716 of 716
		// resolved through dlsym. @_alwaysEmitIntoClient reaches
		// SILLinkage::PublicNonABI, which IRGen gives hidden visibility,
		// and its measured export rate is 0 of 700. @backDeployed takes
		// the same limit. See Inlinable linkage, sections 1 through 3.
		if strings.HasPrefix(attr, "@_alwaysEmitIntoClient") || strings.HasPrefix(attr, "@backDeployed") {
			d.Verdict = VerdictEmitIntoClient
			d.Reason = "body is emitted into the client; no ABI symbol exists to call"
			return
		}
		if strings.HasPrefix(attr, "@inlinable") {
			// Not "no symbol exists". The symbol usually exists and
			// calls correctly; what is missing is any way to find out
			// which quarter of them does not, since swiftmangle
			// cannot mangle a function symbol and Classify never
			// calls dlsym. Refusing all of them to avoid accepting
			// that quarter is right while that is true, and stops
			// being right when it is not.
			d.Verdict = VerdictInlinable
			d.Reason = "inlinable declaration; no function mangler names its symbol to resolve"
			return
		}
		if attr == "async_sig" {
			d.Verdict = VerdictAsync
			d.Reason = "async signature"
			return
		}
		// Entering an actor's executor from a foreign thread is out of
		// reach in v1. See Reachability, section 2.
		if isActorIsolated(attr) {
			d.Verdict = VerdictActorIsolated
			d.Reason = "actor-isolated declaration"
			return
		}
		if attr == "generic_sig" {
			// A requirement is refused by its kind, because the kinds
			// have separate unblock paths and a caller told only
			// "generic signature" cannot tell which one stopped it.
			// The check sits exactly where the unconstrained answer
			// sits: a refusal placed above @inlinable or
			// @_alwaysEmitIntoClient would be reached first by a
			// declaration that carries both, and those two decide the
			// answer for a reason that is about linkage rather than
			// about the signature.
			if r, ok := unhonouredRequirement(d); ok {
				d.Verdict = VerdictGenericRuntime
				d.Reason = requirementReason(r)
				return
			}
			// An unconstrained signature states no requirement, so
			// there is no kind to name: what is missing is the
			// metadata for the parameter itself.
			d.Verdict = VerdictGeneric
			d.Reason = "generic signature"
			return
		}
	}

	// @objc is checked in a second pass rather than inside the loop above,
	// so that an @objc declaration that is also inlinable, async, generic
	// or actor-isolated still reports the reason it shares with every
	// other declaration of that shape. Attribute order on the line would
	// otherwise decide the answer.
	for _, attr := range d.Attributes {
		if !isObjC(attr) {
			continue
		}
		// Measured by demangling a compiled fixture. An @objc member
		// gets a third entry point beside its native one and its
		// dispatch thunk: $s1F3BoxC8objcPingyS2iFTo, demangling to
		// "@objc F.Box.objcPing(Swift.Int) -> Swift.Int". Two things
		// about it, both measured:
		//
		// The "To" thunk is emitted as a local symbol — lowercase t in
		// nm — with and without library evolution. dlsym cannot find
		// it, which is the same wall the @objc async completion-handler
		// thunk hit. The ObjC entry is reachable only by selector
		// through the runtime, which means objc_msgSend and a class
		// object, and nothing measured does either.
		//
		// Its convention is the C one: self in x0 and the selector in
		// x1, not Swift's self in x20. A binding that resolved some
		// other entry for the same declaration and called it as if it
		// were this one, or the reverse, would put the receiver in the
		// wrong register and read the selector as an argument.
		d.Verdict = VerdictObjCEntry
		d.Reason = "@objc declaration; the ObjC entry is a local symbol reached by selector, with self in x0"
		return
	}

	// The enclosing scope is checked after the attributes, so that an
	// inlinable or generic member still reports the more fundamental reason,
	// and before anything about types, which cannot make a member of an
	// unreachable scope reachable.
	switch d.Scope {
	case ScopeActor:
		// Reaching this needs a hop onto the actor's serial executor,
		// which nothing measured does. The attribute check above catches
		// only a declaration that spells its own isolation; a member of
		// an actor body spells nothing, and until Parse tracked scopes it
		// read as an ordinary top-level func. See Concurrency, § 3 and 6.
		d.Verdict = VerdictActorIsolated
		d.Reason = "member of actor " + scopeLabel(d.ScopeName)
		return
	case ScopeExtension:
		// The extended type is knowable — the extension header names it —
		// but knowing it is not enough to name a symbol. An extension may
		// be retroactive, so the type's module is not the module Parse was
		// given: RegexBuilder extends Swift.BidirectionalCollection, and a
		// member's symbol records both the extended context and the
		// extending module. It may also be constrained by a where clause,
		// which specialises the member further. Binding such a member
		// would mean emitting a symbol assembled from a context that was
		// guessed, which is worse than emitting none.
		//
		// ResolveExtensionProvenance is what turns a guess into a read.
		// It runs before this and sets ExtensionResolved only when the
		// extension names a unique local public struct or final class with
		// no where clause and no generic parameters. Conformance extensions
		// resolve only concrete description getters. That
		// is, when every part of the context the symbol records was read
		// off the header rather than assumed. The two module facts the
		// symbol needs are then both in hand: ExtensionManglingModule,
		// which the extension-context component holds, and ExtensionModule,
		// whose difference from it decides whether the component is
		// emitted at all. A member that got that far is left to the
		// ordinary shape checks below, the same ones a member written in
		// the type's own body takes; it is refused here only when the
		// provenance did not resolve, and then the reason says which part
		// was not read.
		if !d.ExtensionResolved {
			d.Verdict = VerdictUnsupportedShape
			why := d.ExtensionResolutionWhy
			if why == "" {
				why = "extension provenance unresolved"
			}
			d.Reason = "member of extension " + scopeLabel(d.ScopeName) + "; " + why
			return
		}
	case ScopeUnknown:
		// Not "no scope": "the scope was not read". A declaration whose
		// context is unread is an unanswered question, and answering it
		// with the default — top level — is how a member of an actor came
		// out bindable.
		d.Verdict = VerdictUnsupportedShape
		d.Reason = "enclosing scope unread"
		return
	}
	// ScopeType is deliberately absent. A member of a struct, class or enum
	// body has the same unbound-symbol problem as an extension member, and
	// the same fix will serve both; its parent is at least unambiguous, so
	// it is left as it was rather than changed by a pass that did not
	// measure it. It remains the largest known overclaim in this file.

	// A property, whatever its accessors. Until this branch existed every
	// var parsed with no name, no parameters and no result, passed every
	// check below and came out a direct call.
	//
	// The reason is not that the interface cannot tell a stored property
	// from a computed one. It can — a bare "public var x: Swift.Int" is
	// stored and "{ get }" is not — and it would not matter if it could
	// not: under library evolution a stored property exports the same
	// getter, setter and modify set as a computed one, so there is no
	// offset a caller may use and both answers lead to the same code.
	//
	// What the branch records is [UnmeasuredPropertyDefault], which names
	// no mechanism because this branch evaluated none. It is taken before
	// a nominal, a module, a result type or an accessor line has been
	// read. Whatever holds the declaration is derived by the path that
	// refuses it, not here.
	//
	// staticGetter records that the declaration is the one property shape
	// that is measured end to end, so that the blanket property refusal
	// above and the blanket static refusal below both step aside for it and
	// for nothing else.
	staticGetter := false
	if d.Kind == KindVar {
		if !d.IsStatic {
			d.Verdict = VerdictUnmeasured
			d.Reason = UnmeasuredPropertyDefault
			return
		}
		if v, why := staticGetterRefusal(d); why != "" {
			d.Verdict, d.Reason = v, why
			return
		}
		staticGetter = true
	}

	// A subscript. Its coroutine form has already been answered above, by
	// the accessor loop and from the interface's own _read and _modify
	// lines: the export table cannot answer it, because swiftc emits
	// working cig and cis thunks around a coroutine-only subscript.
	//
	// The remaining answers are separated because the blockers are
	// separate. The last of them is the one that is not about subscripts at
	// all: swiftmangle names the accessor symbols and swiftcall calls them,
	// against Swift's own oracles for the same operands, but a subscript is
	// a member and nothing here obtains a receiver for one.
	if d.Kind == KindSubscript {
		d.Verdict = VerdictSubscript
		switch {
		case d.ParentGeneric:
			d.Reason = "subscript of a generic type; the nominal's metadata is a hidden argument that is not supplied"
		case d.ParentKind == KindClass && !d.IsFinal && !d.ParentFinal:
			d.Reason = "non-final class subscript; only the dispatch thunk is exported"
		default:
			for _, p := range d.Params {
				if _, ok := variadicElement(p.Type); ok {
					d.Reason = "variadic subscript index; the callee takes one Array, not a word per index"
					return
				}
			}
			d.Reason = "subscript; its accessors are mangled and called, but no receiver is obtained"
		}
		return
	}

	// An allocating failable initializer returns an Optional rather than
	// the direct instance. That return is measured, and it is measured
	// generically: the binding asks the runtime for Optional<T> metadata,
	// allocates through its value witness table, reads the discriminator
	// with getEnumTagSinglePayload and lifts the payload with
	// InitializeCopy. Nothing in that path names a type, so it is not what
	// refuses a row here.
	//
	// What refuses a row here is the ARGUMENT side. swiftgen admits a
	// failable initializer only when its identity is named in
	// Generator.FailableInitializers, because each parameter list is its
	// own lowering and each needs its own differential before it can be
	// called. This clause is the default the opt-in is measured against:
	// it is a refusal for want of that per-identity measurement, not a
	// claim that the Optional return has never been observed.
	if d.Kind == KindInit && d.InitFailability != FailableNone {
		d.Verdict = VerdictFailableInit
		d.Reason = "failable initializer; admission is per identity and each parameter list needs its own measured lowering"
		return
	}

	// Three flags Parse has recorded since it was written and nothing has
	// ever read. Each names a convention the direct path does not
	// implement, so each was reaching VerdictDirect: not a missing binding
	// but a wrong one, latent only because the generator still emits
	// comments. They are separate verdicts because they have separate
	// unblock paths.
	if d.ThrowsType != "" {
		// A typed throw is not a narrower untyped throw; it is a
		// different convention. Measured on tt.tClass(Int) throws(CE):
		// the callee sets w21 to the literal 1 and returns the CE
		// instance in x0, and a cross-module Swift caller reads x0 and
		// calls swift_release on it — not swift_errorRelease(x21).
		// Applying the untyped contract to it dereferences the flag and
		// segfaults. The two are distinguishable only in the mangled
		// name, YK with a preceding error type against a bare K, so
		// they must not share a verdict.
		d.Verdict = VerdictTypedThrows
		d.Reason = "typed throws(" + d.ThrowsType + "); x21 is a flag and the thrown value travels in the result registers, which is not the untyped convention"
		return
	}
	if d.IsThrows && d.Kind != KindFunc && d.Kind != KindInit {
		// The untyped throw is measured for a function: x21 is zeroed
		// before the call and read after it, the box arrives at +1, and
		// exactly one swift_errorRelease destroys it. It is measured
		// for an initializer too: the aex fixture's throwing inits
		// mangle KcfC, carry metadata in x20 and, for a struct, the
		// result buffer in x8, and the generated differential sees x21
		// on the same call, so an initializer goes on to the receiver
		// tier like a non-throwing one. What that does not cover is a
		// throwing accessor, which carries no K at all — measured,
		// $s2m21GV1pSivg is shaped like a non-throwing getter and
		// still uses x21 — so nothing in the symbol says the caller
		// must check, and nothing here has called one.
		d.Verdict = VerdictThrowsUnmeasured
		d.Reason = "throwing " + string(d.Kind) + "; only a throwing function's error register is measured"
		return
	}
	if d.IsMutating {
		// A mutating method takes self inout: the self register holds a
		// pointer to the receiver's storage that the callee writes
		// through, not a value. Nothing here establishes where that
		// storage lives, that it outlives the call, or that Go's copy of
		// the value is refreshed afterwards.
		d.Verdict = VerdictMutatingSelf
		d.Reason = "mutating method; self is inout and its storage is unmeasured"
		return
	}
	if d.IsStatic && !staticGetter {
		// The self register carries type metadata rather than a
		// receiver. Obtaining it means calling the type's metadata
		// accessor, which swiftmangle can name but no measurement has
		// called for this purpose.
		//
		// The exception this does not cover is the getter of a static
		// property of a non-generic struct, which staticGetterRefusal
		// admits above and which is measured: there the self register
		// is provably dead. A static METHOD keeps this refusal, because
		// what was measured is one shape and not a category -- the
		// fixture's static methods were called with four different self
		// words and returned the same answer, but a method's own
		// arguments and its call site are not the getter's and nothing
		// generated calls one.
		d.Verdict = VerdictMetatypeSelf
		d.Reason = "static method; self is type metadata, which is not obtained"
		return
	}

	// Argument count is not a shape. Where each value travels is decided by
	// the two register files and the packed stack area, which is a
	// placement question the caller answers from the parameter types; a
	// declaration whose values do not fit is refused there, by the plan
	// that could not be built, rather than guessed at from an arity here.

	// A String, an Array or a variadic parameter cannot be constructed from
	// Go by anything measured, and one coming back cannot be read. Binding
	// such a declaration as though its type were a pointer is the exact
	// failure this project exists to avoid. Refuse by name until the R2, R3
	// and T1 through T4 gates run. See Stdlib types, section 3.
	// A parameter whose type Parse could not read, as in "func f(:)",
	// reaches every check below as the empty spelling, which names no
	// String, no Array and no float and so passes all of them. Refusing
	// is the direction to err: the type is what decides bindability, so
	// an unread one is an unanswered question, not an answer of no.
	for _, p := range d.Params {
		if strings.TrimSpace(p.Type) == "" {
			d.Verdict = VerdictUnsupportedShape
			d.Reason = "unreadable parameter type"
			return
		}
		// An inout parameter is passed as the address of the caller's
		// storage, which the callee writes through. Measured under
		// controlled variation — the same body with and without the
		// modifier — inoutInt(inout Int) receives one pointer in x0 and
		// does ldr/add/str through it where byValInt(Int) receives the
		// value; each inout consumes exactly one integer register in
		// declaration order, whatever the pointee's size.
		//
		// What is admitted here is the pointee whose storage Go can lay
		// out and read back after measurement: one whole integer word
		// or one Bool byte. Another narrow scalar raises a question
		// this has not answered — the callee writes only its own bytes,
		// so the rest of the word is whatever the caller left there —
		// and a non-trivial pointee raises the copy-in/copy-out
		// question, since assigning through the address destroys the
		// old value and that destroy has to happen exactly once.
		// B4 answers the second of those. A nominal type of this
		// module is admitted here and answered properly by the
		// generator, which is the package that knows whether the type
		// is resilient and whether its initializer is bound. The
		// copy-in/copy-out question is not settled by widening the
		// buffer, it is settled by not copying: the generated handle
		// already owns storage Swift initialized, so the callee is
		// handed THAT address, destroys the old value in place, and
		// leaves one initialized value the handle's Close destroys
		// exactly once.
		pointee := strings.TrimSpace(p.Type)
		// Bool copyback is qualified for synchronous top-level Void calls.
		// Owned, opaque and existential result emitters return through
		// separate paths, so they do not inherit this admission.
		boolInOut := pointee == "Swift.Bool" && d.Kind == KindFunc && d.Scope == ScopeTopLevel && len(d.Results) == 0
		if p.InOut && !boolInOut && !measuredInOutPointee[pointee] && pointee != HasherInOutPointee && !strings.HasPrefix(pointee, d.Module+".") {
			d.Verdict = VerdictUnsupportedShape
			d.Reason = "inout parameter of type " + pointee +
				"; only a whole-word integer pointee's storage is measured"
			return
		}
	}

	// A key path is not a pointer to a field. It is an instance of the
	// KeyPath class — Swift.KeyPath demangles from s7KeyPathC — that the
	// runtime instantiates from a pattern, and it is owned by retain and
	// release rather than by a value witness destroy.
	//
	// The reason is narrower than it was, because the shape is now measured:
	// swiftkeypath builds the pattern for an identity path and for one
	// stored property of a struct root, calls swift_getKeyPath, and reads
	// and writes through swift_getAtKeyPath and swift_setAtWritableKeyPath.
	// The previous reason said the accessors are local symbols, which is
	// true of the TK and Tk thunks a computed component dispatches to and
	// says nothing about a stored one: a stored-property component is a byte
	// offset in the pattern and needs no accessor symbol at all.
	//
	// What remains is that the generator does not construct one. A key path
	// argument is a class reference the caller must own, and no binding here
	// produces or takes one. See the reasons keyPathReason writes.
	for _, p := range d.Params {
		if isKeyPath(p.Type) {
			d.Verdict = VerdictKeyPath
			d.Reason = keyPathReason(p.Type, "parameter")
			return
		}
	}
	for _, r := range d.Results {
		if isKeyPath(r) {
			d.Verdict = VerdictKeyPath
			d.Reason = keyPathReason(r, "result")
			return
		}
	}

	// A function type. One shape is measured — see [measuredClosureParam] —
	// and every other one is refused: a native Swift closure is two words,
	// a function pointer and a context that the callee owns, and outside
	// the measured shape there is no reverse trampoline for Go to be
	// entered through. Such a declaration reached VerdictDirect, which
	// would have bound the closure as though it were a single word.
	//
	// This is checked before the standard library types so that the closure
	// answer wins over a String or an Array inside its signature. The
	// closure is the more fundamental blocker: the argument cannot be
	// constructed at all, whatever its element types.
	//
	// callback-escaping is deliberately not assigned here. Escaping is
	// orthogonal to the convention — it says the registry must outlive the
	// call, not how the value is passed — so which of the two answers a
	// declaration carrying both is a rule Callbacks does not state and this
	// pass did not measure. Parse does not record the modifier either;
	// trimParamModifiers drops it.
	for _, p := range d.Params {
		if measuredClosureParam(p) {
			continue
		}
		if v := callbackVerdict(p.Type); v != "" {
			d.Verdict = v
			d.Reason = "function-type parameter; " + callbackReason(v)
			// A block and a C function pointer are refused for
			// their convention, which is the more fundamental
			// answer; escaping only distinguishes two native
			// Swift closures from each other.
			if p.Escaping && v == VerdictCallbackSwift {
				d.Reason = "escaping function-type parameter; the callee retains the context, which must be a reference-counted heap box"
			}
			return
		}
	}
	for _, r := range d.Results {
		if callbackVerdict(r) != "" {
			d.Verdict = VerdictClosureReturn
			d.Reason = "returns a function; Go cannot invoke it and its lifetime is unstated"
			return
		}
	}

	for _, p := range d.Params {
		if measuredClosureParam(p) {
			continue
		}
		if why := unmeasuredStdlibType(p.Type); why != "" {
			d.Verdict = VerdictUnmeasured
			d.Reason = "unmeasured: " + why
			return
		}
	}
	for _, r := range d.Results {
		if isMeasuredStringArrayResult(r) {
			continue
		}
		if why := unmeasuredStdlibType(r); why != "" {
			d.Verdict = VerdictUnmeasured
			d.Reason = "unmeasured: " + why + " result"
			return
		}
	}

	// Double, Float and SIMD4<Float> are the floating-point shapes with a
	// measured lowering: the two scalars travel in the low bits of a v
	// register, and SIMD4<Float> fills one whole v register. Every wider or
	// aggregate floating-point shape still needs its own measurement. In
	// particular, mentioning Double inside an aggregate or alongside an
	// unsupported float does not make that shape scalar.
	for _, p := range d.Params {
		if isFloatOrVector(p.Type) && !isScalarFloatingPoint(p.Type) && !isMeasuredVector(p.Type) && !isHashedSpelling(p.Type) && !isMeasuredFloatArray(p.Type) {
			d.Verdict = VerdictUnsupportedType
			d.Reason = vectorRefusal(p.Type, "argument")
			return
		}
	}
	for _, r := range d.Results {
		if isFloatOrVector(r) && !isScalarFloatingPoint(r) && !isMeasuredVector(r) && !isMeasuredFloatArray(r) {
			d.Verdict = VerdictUnsupportedType
			d.Reason = vectorRefusal(r, "result")
			return
		}
	}

	if handle != 0 {
		d.Verdict = VerdictStub
		d.Reason = "needs stub"
		return
	}

	d.Verdict = VerdictDirect
	d.Reason = "direct call"
}

// floatTypes are the Swift types lowered to the floating-point and vector
// register file rather than to general-purpose registers.
var floatTypes = map[string]bool{
	"Float":   true,
	"Double":  true,
	"Float16": true,
	"Float32": true,
	"Float64": true,
	"Float80": true,
	"CGFloat": true,
	"CFloat":  true,
	"CDouble": true,
}

// isFloatOrVector reports whether a parameter or result type reaches the
// floating-point and vector registers.
//
// It answers on any mention of such a type anywhere in the spelling, rather
// than on the outermost name, so that Swift.SIMD4<Swift.Float>, [Double],
// (Int, Double) and Optional<CGFloat> are all caught. That over-refuses a type
// that merely names a float in a phantom position, which is the direction to
// err: the cost is a declaration left unbound, against a call that returns a
// stale register's contents as though it were an answer.
func isFloatOrVector(typ string) bool {
	for _, word := range identifiers(typ) {
		if floatTypes[word] || strings.HasPrefix(word, "SIMD") || strings.HasPrefix(word, "simd_") {
			return true
		}
	}
	return false
}

// isMeasuredVector reports whether a type is a vector with a measured register
// lowering. SIMD4<Float> is 16 bytes and travels whole in one v register, which
// is the placement measured against the fixture; SIMD4<Double> is 32 bytes and
// needs two, which nothing here measures.
func isMeasuredVector(typ string) bool {
	switch strings.TrimSpace(typ) {
	case "Swift.SIMD4<Swift.Float>", "SIMD4<Float>":
		return true
	default:
		return false
	}
}

// vectorRefusal names the reason an unmeasured floating-point or vector shape
// is refused, distinguishing a vector from a wide or aggregate scalar so the
// ledger's buckets say which measurement is missing.
func vectorRefusal(typ, position string) string {
	for _, word := range identifiers(typ) {
		if strings.HasPrefix(word, "SIMD") || strings.HasPrefix(word, "simd_") {
			return "vector " + position + " " + strings.TrimSpace(typ) + " has no measured register lowering; only SIMD4<Float> is measured"
		}
	}
	return "float or vector " + position + " beyond scalar Double and Float is unmeasured"
}

// isScalarFloatingPoint reports whether a type is a floating-point scalar
// with a measured register lowering. Double travels in the low 64 bits of a
// v register and Float in the low 32; every wider or aggregate
// floating-point shape needs its own measurement.
func isScalarFloatingPoint(typ string) bool {
	switch strings.TrimSpace(typ) {
	case "Double", "Swift.Double", "Float", "Swift.Float":
		return true
	default:
		return false
	}
}

// isMeasuredFloatArray reports whether a spelling is an Array of a
// floating-point scalar. [Double] and [Float] are measured: the elements live
// in the Array's buffer at the stride their value witness table reports, which
// is a different question from where a float travels in a register, and the
// Array itself travels in one integer register.
func isMeasuredFloatArray(typ string) bool {
	elem, ok := bareArrayElement(typ)
	return ok && isScalarFloatingPoint(elem)
}

// ActorIsolated reports whether the declaration spells actor isolation or is
// written in an actor's body.
//
// It exists because the verdict cannot answer this. [Classify] checks the
// async effect before isolation, so an actor-isolated async declaration is
// reported as [VerdictAsync] and a reader told only the verdict cannot tell it
// from a non-isolated one. A binding that admits async and must still refuse
// isolation needs the fact rather than the decision.
func ActorIsolated(d *Decl) bool {
	if d == nil {
		return false
	}
	if d.Scope == ScopeActor {
		return true
	}
	for _, attr := range d.Attributes {
		if isActorIsolated(attr) {
			return true
		}
	}
	return false
}

// GlobalActorIsolation reports the global actor a declaration is isolated to,
// if it says so with an attribute.
//
// It is not the same question as [ActorIsolated], and the difference is the
// whole of what a caller must do differently. A declaration isolated by an
// ATTRIBUTE — @MainActor, or any custom @globalActor — keeps the callable pair
// it would have had without it: a top-level function's direct symbol and its
// Tu. The hop to that actor's executor is emitted in the callee's own
// prologue, so the caller passes nothing extra and reads nothing extra. A
// declaration written in an ACTOR'S BODY is a different shape: it is a class
// member reached through a dispatch thunk, and this returns false for it.
//
// The second return distinguishes "not isolated" from an actor named the empty
// string, which no attribute can spell.
func GlobalActorIsolation(d *Decl) (string, bool) {
	if d == nil || d.Scope == ScopeActor {
		return "", false
	}
	for _, attr := range d.Attributes {
		if isActorIsolated(attr) {
			ids := identifiers(attr)
			return ids[len(ids)-1], true
		}
	}
	return "", false
}

// MainActorIsolated reports whether the declaration is isolated to the main
// actor specifically. The main actor's executor is libdispatch's main queue,
// which runs only while the process's main thread drains it; every other
// global actor has an ordinary serial executor that the default concurrent
// executor already services. So this is the one isolation whose binding needs
// something of the PROCESS, and a generated package that contains one says so.
func MainActorIsolated(d *Decl) bool {
	name, ok := GlobalActorIsolation(d)
	return ok && name == "MainActor"
}

// isActorIsolated reports whether an attribute spells actor isolation.
//
// The final identifier of @MainActor, of @_Concurrency.MainActor and of any
// custom global actor ends in "Actor". Matching on that suffix also catches
// @globalActor, which marks an actor type rather than isolating a declaration.
// That over-refuses, which is the direction to err: the cost is a declaration
// left unbound, against a call that enters an executor nothing ever entered.
func isActorIsolated(attr string) bool {
	ids := identifiers(attr)
	return len(ids) > 0 && strings.HasSuffix(ids[len(ids)-1], "Actor")
}

// isObjC reports whether an attribute exposes a declaration to the Objective-C
// runtime.
//
// The prefix rather than equality, so that @objc(namedSelector:) and
// @objcMembers — which makes every member of a type @objc without spelling it
// on any of them — are both caught. @nonobjc does not start with @objc and is
// left alone, which is right: it says the opposite.
//
// Matching @objcMembers on a type declaration refuses the type itself as well
// as its members. That over-refuses a declaration that names no entry point of
// its own, which is the direction to err.
func isObjC(attr string) bool {
	return strings.HasPrefix(attr, "@objc")
}

// measuredClosureParam reports whether a parameter is a function type that
// has been measured, and whose two words Go can therefore build and whose
// invocation function Go can supply.
//
// Escaping is no longer the line, but it is still a line: a nonescaping
// callee neither retains nor releases the context, so the context word can be
// an integer token, while an escaping one retains it past the call and needs
// a reference-counted heap object with a destroy hook. C1a measured the
// first, for (Int) -> Int; C2c measured the second, for (Int) -> Int and
// () -> Int. S0's private ABI preparation measures an escaping () -> String
// result through the typed result frame; generated-consumer qualification is
// a separate obligation. A nonescaping () -> Int is still refused: nothing
// measured the token form of it.
//
// @autoclosure needs no exclusion here: an autoclosure takes no parameters,
// so it is never spelled (Int) -> Int, and an autoclosured () -> Int is
// spelled at the call site rather than passed, which the parser records as
// an attribute this does not admit.
func measuredClosureParam(p Param) bool {
	if p.InOut {
		return false
	}
	switch CanonicalTypeSpelling(p.Type) {
	case "(Swift.Int) -> Swift.Int", "(Int) -> Int":
		return true
	case "() -> Swift.Int", "() -> Int":
		return p.Escaping
	case "() -> Swift.String", "() -> String":
		return p.Escaping
	case "(Swift.String) -> Swift.Void", "(String) -> Swift.Void":
		return p.Escaping
	}
	return false
}

// callbackVerdict names the callback tier a type spelling reaches, or "" if the
// spelling holds no function type. The tiers are Callbacks, section 7.
//
// An arrow anywhere in the spelling counts, so a container of closures and a
// closure nested in a tuple are caught as well as a bare one. That over-refuses
// a type that merely names a function in a phantom position, which is the
// direction to err.
func callbackVerdict(typ string) Verdict {
	if !strings.Contains(typ, "->") {
		return ""
	}
	switch {
	case strings.Contains(typ, "@convention(c)"):
		return VerdictCallbackC
	case strings.Contains(typ, "@convention(block)"):
		return VerdictCallbackBlock
	}
	return VerdictCallbackSwift
}

// callbackReason states why a tier is refused.
func callbackReason(v Verdict) string {
	switch v {
	case VerdictCallbackC:
		return "the C convention is the tractable tier and is unmeasured"
	case VerdictCallbackBlock:
		return "a block must be fabricated with its descriptor"
	}
	return "a Swift closure is a function pointer and a context, and no reverse trampoline exists"
}

// isKeyPath reports whether a type spelling reaches one of the key path
// classes: KeyPath, WritableKeyPath, ReferenceWritableKeyPath, PartialKeyPath
// and AnyKeyPath all end in the same word.
//
// Like isFloatOrVector it answers on any mention anywhere in the spelling, so
// that [Swift.KeyPath<A, B>] and Optional<AnyKeyPath> are caught too: a
// container of key paths is no more constructible than a key path.
func isKeyPath(typ string) bool {
	for _, w := range identifiers(typ) {
		if strings.HasSuffix(w, "KeyPath") {
			return true
		}
	}
	return false
}

// keyPathReason names why a key path in the given position is refused, for a
// spelling isKeyPath already answered yes to. role is "parameter" or "result".
//
// The three answers are three different blockers, and separating them is what
// keeps the ledger from saying the same thing about shapes that are not the
// same. Each is produced by a declaration in the fixture.
func keyPathReason(typ, role string) string {
	for _, w := range identifiers(typ) {
		switch w {
		case "AnyKeyPath", "PartialKeyPath":
			// An erased key path carries neither its root nor its
			// value in its own type. Nothing in the signature says
			// what a caller would have to build, and applying one
			// yields Any, whose downcast is not measured here.
			return "erased key path " + role + "; the root and value types are not in the type"
		case "ReferenceWritableKeyPath":
			// A class root's setter is swift_setAtReferenceWritable
			// KeyPath, whose root operand is a reference rather than
			// the storage the writable setter takes. The two have the
			// same register shape and differ only in indirection
			// level, so choosing wrongly writes through the wrong
			// one with no diagnostic. swiftkeypath refuses a class
			// root for the same reason.
			return "reference-writable key path " + role + "; the class-root setter is unmeasured"
		}
	}
	// KeyPath and WritableKeyPath over concrete types. The value is
	// constructible — swiftkeypath builds the pattern and instantiates one —
	// but it is a class reference the caller must own, and no binding here
	// produces or accepts one.
	return "key path " + role + "; the value is a runtime-built class instance no binding constructs"
}

// unmeasuredStdlibType names the standard library type a spelling reaches whose
// construction across the boundary has never been measured, or "" if it reaches
// none. See Stdlib types, section 3.
//
// Like isFloatOrVector it answers on any mention anywhere in the spelling, so
// that Swift.Dictionary<Swift.String, Swift.Int> and [Swift.String] are both
// caught: a container of Strings is measured no better than its container is.
// Qualification is dropped identifier by identifier, so Swift.String.Index —
// a trivial index struct, not a String — is left alone.
func unmeasuredStdlibType(typ string) string {
	// Swift builds an Array at a variadic call site and hands the callee
	// that one Array: measured on darwin/arm64 by the optimizer merging the
	// bodies of f(_ xs: Int...) and f(_ xs: [Int]) into one function, each
	// symbol branching to the other. A C-style variadic call for it would
	// read garbage while looking plausible, and none is emitted; what is
	// emitted is the Array. So a variadic is measured exactly when an Array
	// of the same element is, and an element that is not is refused by
	// name. See the B3e brief.
	if elem, ok := variadicElement(typ); ok {
		return variadicElementReason(elem)
	}
	if strings.Contains(typ, "...") {
		// An ellipsis anywhere else — inside a tuple, inside a closure
		// type — is a shape nothing here measured.
		return "variadic parameter"
	}
	// A String on its own is measured: two integer words, passed at +0
	// guaranteed and returned at +1. Only the bare spelling is admitted.
	// A String inside a container, an optional or a tuple falls through to
	// the scan below, because what is measured is the String, not the
	// thing holding it.
	if isBareString(typ) {
		return ""
	}
	// A Dictionary and a Set whose key, element and value types are the
	// measured ones are measured too: one integer word holding a bridge
	// object, at +0 guaranteed, built through the standard library's own
	// literal initializer. A collection of any other shape falls through to
	// the scan below.
	if isMeasuredHashed(typ) {
		return ""
	}
	// An Array of a measured element is measured: one word addressing a
	// heap buffer, passed at +0 guaranteed and returned at +1. What is
	// measured is the Array of that element, so each element type this
	// slice did not measure is refused for what it is rather than for
	// being an Array.
	if elem, ok := bareArrayElement(typ); ok {
		return arrayElementReason(elem)
	}
	for _, w := range identifiers(typ) {
		switch w {
		case "String", "StaticString", "Substring":
			return "String parameter"
		case "Array", "ContiguousArray", "ArraySlice":
			return "Array parameter"
		}
	}
	if hasArraySugar(typ) {
		return "Array parameter"
	}
	return ""
}

// isMeasuredHashed reports whether a spelling is a Dictionary or a Set whose
// key or element type is Int or String and whose value type is Int, Double or
// String — the shapes swifthashed can build.
//
// Like isBareString this is exact rather than a scan: "[Swift.String :
// Swift.Int]?" and "[Swift.String : [Swift.String : Swift.Int]]" both mention a
// measured collection and neither is one.
func isMeasuredHashed(typ string) bool {
	typ = strings.TrimSpace(typ)
	if !isHashedSpelling(typ) {
		return false
	}
	if key, value, ok := hashedPair(typ); ok {
		return measuredHashedKey(key) && measuredHashedValue(value)
	}
	if elem, ok := hashedElement(typ); ok {
		return measuredHashedKey(elem)
	}
	return false
}

// isHashedSpelling reports whether a spelling is a Dictionary or a Set at its
// outermost level, whatever its key, element and value types are. A spelling
// that is one is left for the shape classifier to admit or refuse by name,
// which says which key or value is unmeasured rather than reporting it as a
// floating-point argument.
func isHashedSpelling(typ string) bool {
	typ = strings.TrimSpace(typ)
	if _, _, ok := hashedPair(typ); ok {
		return true
	}
	_, ok := hashedElement(typ)
	return ok
}

// hashedPair splits "[K : V]" into its key and value spellings. An Array
// spelling has no top-level colon and is not one.
func hashedPair(typ string) (key, value string, ok bool) {
	if !strings.HasPrefix(typ, "[") || !strings.HasSuffix(typ, "]") {
		return "", "", false
	}
	inner := typ[1 : len(typ)-1]
	depth := 0
	for i := 0; i < len(inner); i++ {
		switch inner[i] {
		case '[', '<', '(':
			depth++
		case ']', '>', ')':
			depth--
		case ':':
			if depth == 0 {
				return strings.TrimSpace(inner[:i]), strings.TrimSpace(inner[i+1:]), true
			}
		}
	}
	return "", "", false
}

// hashedElement returns the element spelling of "Swift.Set<E>".
func hashedElement(typ string) (string, bool) {
	for _, prefix := range []string{"Swift.Set<", "Set<"} {
		if strings.HasPrefix(typ, prefix) && strings.HasSuffix(typ, ">") {
			return strings.TrimSpace(typ[len(prefix) : len(typ)-1]), true
		}
	}
	return "", false
}

func measuredHashedKey(typ string) bool {
	switch strings.TrimSpace(typ) {
	case "Int", "Swift.Int", "String", "Swift.String":
		return true
	}
	return false
}

func measuredHashedValue(typ string) bool {
	if measuredHashedKey(typ) {
		return true
	}
	switch strings.TrimSpace(typ) {
	case "Double", "Swift.Double":
		return true
	}
	return false
}

// isBareString reports whether a spelling is Swift.String itself, rather than
// a type that merely holds one. Sugar is not stripped here: "Swift.String?" is
// a different type with a different lowering, and admitting it because it
// mentions String is the mistake this exactness prevents.
func isBareString(typ string) bool {
	switch strings.TrimSpace(typ) {
	case "String", "Swift.String":
		return true
	}
	return false
}

// bareArrayElement returns the element spelling of a type that is itself
// Array sugar, [T]. A spelling that merely holds an Array — an optional of
// one, a tuple with one in it — is not one, and is left to the scan that
// refuses it: what is measured is the Array, not the thing holding it.
//
// A bracket pair holding a top-level colon spells a Dictionary, which is not
// an Array and is not returned here.
func bareArrayElement(typ string) (string, bool) {
	s := strings.TrimSpace(typ)
	if len(s) < 3 || s[0] != '[' || s[len(s)-1] != ']' || strings.Contains(s, "->") {
		return "", false
	}
	inner := s[1 : len(s)-1]
	if len(splitTop(inner, ':')) != 1 {
		return "", false
	}
	return strings.TrimSpace(inner), true
}

// arrayElementReason names why an Array of the given element is refused, or
// "" for the element types measured in [T]: Int, Int64, Double and Float.
//
// A nominal element is refused, and the reason is worth stating because it is
// not the reason a bare nominal parameter would be refused — a bare nominal
// parameter is not refused at all. A struct travels by value at a size the
// runtime reports, and the generator reads that size from metadata. An element
// inside an Array buffer needs its stride to be part of its ABI, and for a
// resilient type it is not: the interface line does not say which kind it has,
// and guessing writes the elements at a spacing Swift does not read them at.
// That is the failure this table exists to prevent, so the interface refuses
// every nominal element and leaves the ones a generator can prove frozen to a
// later slice that has the metadata in hand.
func arrayElementReason(elem string) string {
	switch elem {
	case "Int", "Swift.Int", "Int64", "Swift.Int64", "Double", "Swift.Double", "Float", "Swift.Float":
		return ""
	case "String", "Swift.String", "Substring", "Swift.Substring", "StaticString", "Swift.StaticString":
		return "Array of String parameter"
	case "UInt", "Swift.UInt", "Int8", "Swift.Int8", "UInt8", "Swift.UInt8",
		"Int16", "Swift.Int16", "UInt16", "Swift.UInt16",
		"Int32", "Swift.Int32", "UInt32", "Swift.UInt32",
		"UInt64", "Swift.UInt64", "Bool", "Swift.Bool":
		// A fixed-layout stdlib scalar, whose stride is not in doubt.
		// It is refused because no buffer of it was built and compared,
		// not because the layout is unknowable, and the reason says so
		// rather than borrowing the resilient nominal's reason below.
		return "Array of " + elem + " parameter; the measured elements are Int, Int64, Double and Float"
	}
	if _, ok := bareArrayElement(elem); ok {
		return "Array of Array parameter"
	}
	for _, w := range identifiers(elem) {
		switch w {
		case "Array", "ContiguousArray", "ArraySlice":
			return "Array of Array parameter"
		case "String", "Substring", "StaticString":
			return "Array of String parameter"
		}
	}
	// A nominal element: one qualified name, no sugar and no arguments. Its
	// stride is not part of its ABI unless it is frozen, and nothing in the
	// interface line says whether it is.
	if i := strings.Index(elem, "."); i > 0 && !strings.ContainsAny(elem, "[]<>()?!&:, ") && !strings.Contains(elem[i+1:], ".") {
		return "array of the nominal " + elem + ": its element stride is not part of its ABI"
	}
	return "Array parameter"
}

// variadicElement returns the element spelling of a variadic parameter, T...,
// and whether the spelling is one. The ellipsis must close the spelling: one
// buried inside a tuple or a closure type marks a parameter of that inner
// function, not of this one, and is left to the refusal that names it.
func variadicElement(typ string) (string, bool) {
	s := strings.TrimSpace(typ)
	elem, ok := strings.CutSuffix(s, "...")
	if !ok {
		return "", false
	}
	elem = strings.TrimSpace(elem)
	if elem == "" || strings.Contains(elem, "...") {
		return "", false
	}
	return elem, true
}

// variadicElementReason names why a variadic of the given element is refused,
// or "" for the elements measured in [T]. Swift builds the Array, so the
// element is what decides, and the reason names it rather than the ellipsis.
func variadicElementReason(elem string) string {
	why := arrayElementReason(elem)
	if why == "" {
		return ""
	}
	return "variadic of " + elem + ", which Swift passes as an Array: " + why
}

// hasArraySugar reports whether a type spelling contains [T], the sugar for an
// Array. A bracket pair holding a top-level colon spells a Dictionary instead,
// which section 3 does not name; it is left to the identifier scan above, which
// refuses it when its key or element type is one that is named.
//
// Top-level means at the bracket pair's own nesting depth. A colon nested
// inside the pair labels a tuple element rather than separating a key from a
// value, so [(a: Int, b: Int)] is an Array of tuples, not a Dictionary.
// Reading that colon as a separator left an Array classified as a direct call.
func hasArraySugar(typ string) bool {
	for i := 0; i < len(typ); i++ {
		if typ[i] != '[' {
			continue
		}
		depth := 0
		for j := i; j < len(typ); j++ {
			switch typ[j] {
			case '[', '<', '(':
				depth++
			case ']', '>', ')':
				// The '>' of "->" closes nothing.
				if typ[j] == '>' && j > 0 && typ[j-1] == '-' {
					continue
				}
				depth--
				if depth == 0 {
					if len(splitTop(typ[i+1:j], ':')) == 1 {
						return true
					}
					// A Dictionary. Its key and element
					// are still scanned, by the next
					// bracket the outer loop reaches:
					// [Int : [Int]] is a Dictionary
					// holding an Array. Resuming past
					// the pair hid that Array entirely.
				}
			}
			if depth == 0 {
				break
			}
		}
	}
	return false
}

// identifiers splits a type spelling into its unqualified identifiers, so that
// "Swift.SIMD4<Swift.Float>" yields SIMD4 and Float. Module qualification is
// dropped component by component: a dot separates identifiers rather than
// ending the spelling, which taking the last one would assume.
func identifiers(typ string) []string {
	var out []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			out = append(out, cur.String())
			cur.Reset()
		}
	}
	for _, r := range typ {
		switch {
		case r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9':
			cur.WriteRune(r)
		case r == '.':
			// A qualifier, so the identifier before it is a module or
			// parent type name and the one that matters follows.
			cur.Reset()
		default:
			flush()
		}
	}
	flush()
	return out
}

// matchParen returns the index of the parenthesis closing the one at open, or
// -1 if it is unbalanced. A parameter list may contain a nested function type,
// so the closing parenthesis is not the last one on the line.
func matchParen(s string, open int) int {
	depth := 0
	for i := open; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// splitTop splits on sep at nesting depth zero, so that a comma inside a
// generic argument list, a tuple or a function type does not start a new field.
func splitTop(s string, sep byte) []string {
	var out []string
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(', '[', '<':
			depth++
		case ')', ']', '>':
			// A '>' closes a generic argument list, but the same
			// byte appears in "->". Only descend if something is
			// open, so an arrow at depth zero is left alone.
			if s[i] == '>' && i > 0 && s[i-1] == '-' {
				continue
			}
			if depth > 0 {
				depth--
			}
		case sep:
			if depth == 0 {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	return append(out, s[start:])
}

// parseParams splits a parameter list into its parameters, recording the type
// of each. The type is what decides whether a declaration is bindable, so a
// parameter whose type is left empty silently defeats classification.
func parseParams(list string) []Param { return parseParamList(list, false) }

// parseIndices reads a subscript's index list.
//
// A subscript index carries no argument label unless one is written, which is
// the opposite of a function parameter: "subscript(i: Swift.Int)" declares one
// unlabelled index named i, where "func f(i: Swift.Int)" declares a parameter
// labelled i. The distinction is not cosmetic — it moves the symbol from
// yS2icig to 1iS2i_tcig, and only one of the two exists — so reading a
// subscript's list with the function rule names an entry point that is not
// there. Measured against the compiler in TestMangleSubscriptAgainstCompiler.
func parseIndices(list string) []Param { return parseParamList(list, true) }

func parseParamList(list string, subscript bool) []Param {
	if strings.TrimSpace(list) == "" {
		return nil
	}
	var out []Param
	for _, field := range splitTop(list, ',') {
		field = strings.TrimSpace(field)
		if field == "" {
			continue
		}
		// Split off a default value, which may itself contain a colon.
		var deflt string
		if eq := splitTop(field, '='); len(eq) > 1 {
			field = strings.TrimSpace(eq[0])
			deflt = strings.TrimSpace(strings.Join(eq[1:], "="))
		}
		var p Param
		p.Default = deflt
		if colon := splitTop(field, ':'); len(colon) > 1 {
			names := strings.Fields(colon[0])
			switch len(names) {
			case 1:
				p.Name = names[0]
				if !subscript {
					p.Label = names[0]
				}
			default:
				if len(names) >= 2 {
					p.Label = names[0]
					p.Name = names[1]
				}
			}
			if p.Label == "_" {
				p.Label = ""
			}
			p.Type = strings.TrimSpace(strings.Join(colon[1:], ":"))
		} else {
			// An unlabelled type, as in a function type's own
			// parameter list.
			p.Type = field
		}
		p.InOut = hasParamModifier(p.Type, "inout")
		p.Escaping = hasParamModifier(p.Type, "@escaping")
		p.Ownership = paramOwnership(p.Type)
		p.Type = trimParamModifiers(p.Type)
		out = append(out, p)
	}
	return out
}

// ownershipModifiers are the four ownership spellings, in the order a
// parameter may carry them. inout is not among them: it is a separate
// convention with its own marker, and the two never appear together.
var ownershipModifiers = []string{"__shared", "__owned", "borrowing", "consuming"}

// paramOwnership reports which ownership modifier a parameter spelling
// carries, or "" for none.
func paramOwnership(typ string) string {
	for _, mod := range ownershipModifiers {
		if hasParamModifier(typ, mod) {
			return mod
		}
	}
	return ""
}

// hasParamModifier reports whether a parameter spelling begins with the given
// modifier, before trimParamModifiers removes it.
func hasParamModifier(typ, mod string) bool {
	for {
		typ = strings.TrimSpace(typ)
		rest, ok := strings.CutPrefix(typ, mod)
		if ok && (rest == "" || rest[0] == ' ') {
			return true
		}
		trimmed := trimOneParamModifier(typ)
		if trimmed == typ {
			return false
		}
		typ = trimmed
	}
}

// trimOneParamModifier removes at most one leading modifier.
func trimOneParamModifier(typ string) string {
	for _, mod := range paramModifiers {
		if rest, ok := strings.CutPrefix(typ, mod); ok && (rest == "" || rest[0] == ' ') {
			return strings.TrimSpace(rest)
		}
	}
	return typ
}

// paramModifiers are the ownership and escaping spellings that precede a
// parameter's type without being part of it.
var paramModifiers = []string{"@escaping", "@autoclosure", "@Sendable", "inout", "__owned", "__shared", "borrowing", "consuming", "isolated"}

// trimParamModifiers removes the ownership and escaping spellings that precede
// a parameter's type without being part of it.
func trimParamModifiers(typ string) string {
	typ = strings.TrimSpace(typ)
	for {
		trimmed := typ
		for _, mod := range paramModifiers {
			if rest, ok := strings.CutPrefix(trimmed, mod); ok && (rest == "" || rest[0] == ' ') {
				trimmed = strings.TrimSpace(rest)
			}
		}
		if trimmed == typ {
			return typ
		}
		typ = trimmed
	}
}

// parseResult reads the result types out of what follows a parameter list.
// A tuple result is recorded as one type per element, matching how the
// registers carry it.
func parseResult(rest string) []string {
	arrow := strings.Index(rest, "->")
	if arrow == -1 {
		return nil
	}
	typ := strings.TrimSpace(rest[arrow+2:])
	// A generic signature's constraints follow the result.
	if i := strings.Index(typ, " where "); i != -1 {
		typ = strings.TrimSpace(typ[:i])
	}
	typ = strings.TrimSuffix(strings.TrimSpace(typ), "{")
	typ = strings.TrimSpace(typ)
	if typ == "" || typ == "Swift.Void" || typ == "Void" || typ == "()" {
		return nil
	}
	// Unwrap a tuple result into its elements, but leave a parenthesised
	// function type alone.
	if strings.HasPrefix(typ, "(") && matchParen(typ, 0) == len(typ)-1 && !strings.Contains(typ, "->") {
		inner := typ[1 : len(typ)-1]
		var out []string
		for _, e := range splitTop(inner, ',') {
			e = strings.TrimSpace(e)
			// A labelled tuple element, as in (x: Int, y: Int).
			if c := splitTop(e, ':'); len(c) > 1 {
				e = strings.TrimSpace(strings.Join(c[1:], ":"))
			}
			if e != "" {
				out = append(out, e)
			}
		}
		return out
	}
	return []string{typ}
}

// isMeasuredStringArrayResult reports whether a result spelling is a bare
// Array of String, which [arrayElementReason] refuses for every direction
// with the parameter's reason.
//
// The two directions are not the same measurement and this one is done. A
// returned Array of String arrives in one integer word at +1; each element is
// read at +0 at the element type's own stride, taken from its value witness
// table rather than assumed, and copied out, so the copy outlives the buffer
// and the frame owes exactly one release. That is what swiftgen's arrayShape
// admits and its array reader emits, and Foundation.URL.pathComponents has
// been differentially executed against swiftc on it since.
//
// Building one is still unmeasured: the elements would have to be constructed
// into a buffer the callee borrows, and who owns them when the call returns
// has not been watched. So the parameter direction keeps the refusal, and
// only String is admitted here — Substring and StaticString share the
// parameter reason but no reader has read a buffer of either.
func isMeasuredStringArrayResult(typ string) bool {
	elem, ok := bareArrayElement(strings.TrimSpace(typ))
	if !ok {
		return false
	}
	return elem == "String" || elem == "Swift.String"
}
