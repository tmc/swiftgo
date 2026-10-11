package swiftgen

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftdispatch"
	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

// receiverGroup collects the declarations of one nominal type that a receiver
// wrapper could be built from.
type receiverGroup struct {
	inits      []*swiftinterface.Decl
	methods    []*swiftinterface.Decl
	properties []*swiftinterface.Decl
	subscripts []*swiftinterface.Decl
	kind       swiftmangle.Nominal
	isClass    bool
	iterator   bool
	// manglingModule is the module the nominal itself mangles in, read off
	// the type's own declaration rather than assumed to be the parsed
	// file's. A whole type may be moved by @_originallyDefinedIn — of the
	// 2,160 blocks carrying it in MacOSX27.0.sdk only 1,216 are extensions
	// — and its metadata accessor, its initializer and its accessors then
	// all name the module the attribute gives.
	manglingModule string
	// name is the nominal's own name, which decides whether the caller
	// admitted this type's value chain. Before K2 the group had no need to
	// know what it was called.
	name string
	// declined holds, per member this group was offered and did not
	// carry, the check that turned it down, in the words of the check.
	// The refusal path reads it where it would otherwise fall through to
	// a default sentence; it decides nothing.
	declined map[*swiftinterface.Decl]string
}

// decline records why the group did not carry d. The first check to refuse a
// member is the one recorded: a later check of the same member saw a
// declaration that was already out.
func (gr *receiverGroup) decline(d *swiftinterface.Decl, why string) {
	if why == "" {
		return
	}
	if gr.declined == nil {
		gr.declined = make(map[*swiftinterface.Decl]string)
	}
	if _, ok := gr.declined[d]; !ok {
		gr.declined[d] = why
	}
}

// declineAll records why for every member the group was offered, for a check
// that refuses the whole wrapper.
func (gr *receiverGroup) declineAll(why string) {
	for _, list := range [][]*swiftinterface.Decl{gr.inits, gr.methods, gr.properties, gr.subscripts} {
		for _, d := range list {
			gr.decline(d, why)
		}
	}
}

// nominalManglingModules maps each nominal of this module to the module its
// own symbols name. Nested nominals use their qualified spelling.
func (g *Generator) nominalManglingModules() map[string]string {
	out := make(map[string]string)
	for i := range g.Decls {
		d := &g.Decls[i]
		switch d.Kind {
		case swiftinterface.KindStruct, swiftinterface.KindClass, swiftinterface.KindEnum:
			if m := g.manglingModuleOf(d); m != "" {
				name := d.Name
				if d.Scope == swiftinterface.ScopeType && d.ParentType != "" {
					name = d.ParentType + "." + name
				}
				out[name] = m
			}
		}
	}
	return out
}

// manglingModuleOf is the module a declaration's own symbol names.
//
// It is the parser's answer and not the generator's: taking it from the
// interface file that was parsed is exactly the rule that emits
// _$s19CoreAIDelegates7AIModelV12loadFunction... for a declaration whose
// symbol names 13CoreAIRuntime, and dlsym answers that with a null address and
// no error. A declaration whose clauses named more than one module is refused
// rather than guessed at, which is the difference between "no override" and
// "the override was not read".
func (g *Generator) manglingModuleOf(d *swiftinterface.Decl) string {
	if d.ManglingModuleUnread {
		return ""
	}
	if d.ManglingModule != "" {
		return d.ManglingModule
	}
	return g.Module
}

// extensionManglingModuleOf is the module an extension member's own symbol
// names, which is the module of the extension block holding it. It differs
// from the extended type's module exactly when the member carries an
// extension-context component.
func (g *Generator) extensionManglingModuleOf(d *swiftinterface.Decl) string {
	if d.ManglingModuleUnread {
		return ""
	}
	if d.ExtensionManglingModule != "" {
		return d.ExtensionManglingModule
	}
	return g.Module
}

// receiverBindings reports the receiver wrappers the generated package
// declares, and which member declarations no Go name could be found for.
//
// Under a [Selection] the package carries the selected receivers and no
// others, so the answer is those: every caller is asking which wrapper the
// package it is binding into will have, and a static method, operator or
// bookmark call admitted against a wrapper the selection left out names a
// type the package does not declare.
func (g *Generator) receiverBindings() ([]ReceiverBinding, map[*swiftinterface.Decl]string) {
	if g.Selection != nil {
		return g.selectedReceivers, nil
	}
	return g.allReceiverBindings()
}

// allReceiverBindings builds every receiver wrapper this module supports, and
// reports which member declarations no Go name could be found for. The two
// come out of one pass because they are one decision: a member the naming
// scheme could not separate from another is a member the wrapper does not
// carry, and the refusal has to say so by name. It also records the groups
// that formed and built no receiver, which the owned-value path reads.
func (g *Generator) allReceiverBindings() ([]ReceiverBinding, map[*swiftinterface.Decl]string) {
	groups := make(map[string]*receiverGroup)
	naming := make(map[*swiftinterface.Decl]string)
	nominalModules := g.nominalManglingModules()

	// Pass one: the members written in the type's own body. These carry the
	// facts about the enclosing nominal — its kind, whether it is frozen,
	// generic or inherits — so a group exists only when a body member said
	// the type is one this package may wrap.
	for i := range g.Decls {
		d := &g.Decls[i]
		if d.Scope != swiftinterface.ScopeType || d.ParentGeneric || d.ParentType == "" || d.ScopeName == "" {
			continue
		}
		if d.ParentKind != swiftinterface.KindStruct && d.ParentKind != swiftinterface.KindClass {
			continue
		}
		// A conforming parent is a group only when the caller admitted
		// this type's value chain, and then only for a struct. What the
		// refusal was protecting against is that a conforming type's
		// member may be reached through a witness table rather than a
		// symbol; the probe below still decides that, because a member
		// with no direct entry point does not resolve and is refused.
		// Either opt-in admits a conforming parent: V1's receiver
		// wrapper, or K2's value chain (struct only). Both are
		// admissions by name and neither widens the other.
		if (d.ParentHasClassInheritance || d.ParentHasInheritance && d.ParentKind != swiftinterface.KindStruct) &&
			!g.conformingReceiverAdmitted(d.ParentType) &&
			!g.iteratorAdmitted(d.ParentType) &&
			!(d.ParentKind == swiftinterface.KindStruct && g.valueChain(d.ParentType)) &&
			!((!g.measureOnly || g.measureClassReceiver || g.nonFinalThrowingMethodAdmitted(d)) && g.nonFinalClassReceiverThunk(d) && g.isClassNominal(d.ParentType) && !d.ParentHasClassInheritance) {
			continue
		}
		if d.ParentKind == swiftinterface.KindStruct && d.ParentFrozen {
			continue
		}
		// A member out of reach at the target is not a member of a
		// receiver this package may build, for the same reason a
		// top-level function out of reach is not bound.
		if ok, why := d.MacOSAvailability(g.MinimumMacOS); !ok {
			naming[d] = "unavailable: " + why
			continue
		}
		gr := groups[d.ParentType]
		if gr == nil {
			gr = &receiverGroup{kind: swiftmangle.Struct, isClass: d.ParentKind == swiftinterface.KindClass}
			if gr.isClass {
				gr.kind = swiftmangle.Class
			}
			gr.manglingModule = nominalModules[d.ParentType]
			gr.name = d.ParentType
			gr.iterator = g.iteratorAdmitted(d.ParentType)
			groups[d.ParentType] = gr
		}
		g.addReceiverMember(gr, d)
	}

	// Pass two: the members written in an extension of one of those types.
	//
	// An extension member joins an existing group and never creates one. A
	// receiver wrapper is storage this package owns, and owning it needs
	// the type's initializer and the facts a body member carries about the
	// nominal; an extension header says neither. So a type reachable only
	// through extensions stays unwrapped, and its members are refused with
	// the reason the group could not be formed rather than bound against a
	// receiver that was assumed.
	for i := range g.Decls {
		d := &g.Decls[i]
		if d.Scope != swiftinterface.ScopeExtension || !d.ExtensionResolved || d.ExtensionNominal == "" {
			continue
		}
		if ok, _ := d.MacOSAvailability(g.MinimumMacOS); !ok {
			continue
		}
		if gr := groups[d.ExtensionNominal]; gr != nil {
			g.addReceiverMember(gr, d)
		}
	}

	var out []ReceiverBinding
	g.initlessGroups = make(map[string]*receiverGroup)
	g.unwrappedGroups = make(map[string]*receiverGroup)
	g.declined = make(map[*swiftinterface.Decl]string)
	for _, gr := range groups {
		r, refused, ok := g.buildReceiverBinding(gr)
		for d, why := range refused {
			naming[d] = why
		}
		for d, why := range gr.declined {
			g.declined[d] = why
		}
		if ok {
			g.addTemplateVariables(&r)
			g.addTemplateArrayLiteral(&r)
			g.addFileSystemRepresentation(&r)
			g.addSearchPath(&r)
			out = append(out, r)
			continue
		}
		g.unwrappedGroups[gr.name] = gr
		// A struct group with no direct initializer builds no
		// receiver, and before this its members could only be refused.
		// The group is kept: a value of the type that a call hands back
		// is storage this package owns, and its scalar getters take the
		// same self-pointer call a receiver property does. See
		// [Generator.ownedValueProperties].
		if !gr.isClass && len(gr.inits) == 0 {
			g.initlessGroups[gr.name] = gr
		}
	}
	if template, ok := g.foundationTemplateBinding(); ok {
		exists := false
		for _, r := range out {
			if r.TypeName == template.TypeName {
				exists = true
			}
		}
		if !exists {
			out = append(out, template)
		}
	}
	if data, ok := g.foundationDataBinding(); ok {
		out = append(out, data)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].GoName < out[j].GoName })
	return out, naming
}

// addReceiverMember files one declaration under the shape it contributes.
func (g *Generator) addReceiverMember(gr *receiverGroup, d *swiftinterface.Decl) {
	switch d.Kind {
	case swiftinterface.KindInit:
		if d.Verdict == swiftinterface.VerdictDirect && d.InitFailability == swiftinterface.FailableNone || g.urlQueryItemInitializer(d) || g.urlBookmarkResolutionInitializer(d) {
			gr.inits = append(gr.inits, d)
		} else if d.InitFailability == swiftinterface.FailableOptional && g.failableInitializerAdmitted(d) {
			gr.inits = append(gr.inits, d)
		} else {
			gr.decline(d, initNotFiledReason(d))
		}
	case swiftinterface.KindFunc:
		filed := len(gr.methods)
		defer func() {
			if len(gr.methods) == filed {
				gr.decline(d, g.methodNotFiledReason(gr, d))
			}
		}()
		// A throwing method is admitted on the same terms as a
		// non-throwing one. Its receiver travels in x20 and its error
		// in x21, and the aex fixture measured both on one call: the
		// success branch reads a number only the receiver's storage
		// holds, and the throw branch hands back a box the binding
		// releases. A non-final class's throwing method stays refused
		// with the rest of nonFinalClassThunkMember's exclusions.
		if !unsupportedNonFinalClassFunction(d) && (d.Verdict == swiftinterface.VerdictDirect || appendingPathDecl(d) || appendingComponentDecl(d) || appendComponentsDecl(d) || g.urlQueryMethod(d) || urlEncodedStringMethod(d) || (g.nonFinalClassReceiverThunk(d) && ((!g.measureOnly || g.measureClassDispatch == classDispatchMethod) || g.nonFinalThrowingMethodAdmitted(d)))) && !d.IsStatic && !d.IsMutating &&
			(!nonFinalClassThrowingMethod(d) || g.nonFinalThrowingMethodAdmitted(d)) && goIdentifier(d.Name) {
			gr.methods = append(gr.methods, d)
		}
		// An async method reaches VerdictAsync, never VerdictDirect, and
		// is admitted only by name. Its receiver travels in x20 at
		// entry, which the synchronous path also uses — but the async
		// call is not the synchronous one with a suspension added, and
		// a method admitted here is refused below unless its enclosing
		// class is final: a non-final class's async member is reached
		// through the dispatch thunk pair Tj and TjTu, whose declared
		// frame is the thunk's own and not the callee's.
		if d.Verdict == swiftinterface.VerdictAsync && d.IsAsync && !d.IsStatic && !d.IsMutating &&
			goIdentifier(d.Name) && g.asyncAdmitted(d) {
			gr.methods = append(gr.methods, d)
		}
		// A mutating method reaches VerdictMutatingSelf, never
		// VerdictDirect, and is admitted only by name and only in the
		// shape K2 measured: a Void result, so the whole answer of the
		// call is what it wrote through the self register.
		//
		// Measured on the shipped framework: the caller of
		// CryptoKit.SHA256.update(bufferPointer:) is `mov x20, x0` with
		// the inout address in x0, which is the same placement a
		// non-mutating method of a resilient struct uses. What differs
		// is that the callee STORES through it, so the wrapper's own
		// buffer must be the storage — which it is, because the wrapper
		// passes the address of the value it owns and never a copy.
		//
		// A THROWING mutating method reaches the same clause. What the
		// throw adds is x21, which [swiftcall.Plan.Throws] spends and
		// [Generator.valueChainMethodBinding] now sets; measured
		// caller-side on URL.setResourceValues(_:), where self is in
		// x20, the argument in x0, and x21 is zeroed before the branch
		// and read after. Nothing else moves, so refusing the shape
		// here would have been refusing a register.
		if (d.Verdict == swiftinterface.VerdictMutatingSelf || appendScalarDecl(d) || appendComponentsDecl(d)) && d.IsMutating && !d.IsStatic &&
			!d.IsAsync && len(d.Results) == 0 &&
			goIdentifier(d.Name) && g.valueChain(gr.name) {
			gr.methods = append(gr.methods, d)
		}
	case swiftinterface.KindVar:
		if d.ParentKind != swiftinterface.KindClass || d.Verdict == swiftinterface.VerdictDirect || d.IsFinal || d.ParentFinal || (nonFinalClassThunkMember(d) && (!g.measureOnly || g.measureClassDispatch == classDispatchProperty)) {
			gr.properties = append(gr.properties, d)
		}
	case swiftinterface.KindSubscript:
		if d.Verdict == swiftinterface.VerdictDirect || (d.ParentKind == swiftinterface.KindClass && !d.IsFinal && !d.ParentFinal && (!g.measureOnly || g.measureClassDispatch == classDispatchSubscript)) {
			gr.subscripts = append(gr.subscripts, d)
		}
	}
}

// initNotFiledReason says which clause of addReceiverMember kept an
// initializer out of its group. The clauses are asked in the order they are
// written there.
func initNotFiledReason(d *swiftinterface.Decl) string {
	switch {
	case d.Verdict != swiftinterface.VerdictDirect:
		return verdictReason(d)
	case d.InitFailability == swiftinterface.FailableOptional:
		return "failable initializer; admitted only by exact identity with a measured parameter contract"
	case d.InitFailability != swiftinterface.FailableNone:
		return "implicitly unwrapped failable initializer; only init and init? are measured"
	}
	return ""
}

// methodNotFiledReason says which clause of addReceiverMember kept a method
// out of its group, asked in the order the clauses are written there.
func (g *Generator) methodNotFiledReason(gr *receiverGroup, d *swiftinterface.Decl) string {
	switch {
	case unsupportedNonFinalClassFunction(d):
		return "non-final class function; metatype dispatch is unmeasured"
	case d.IsStatic:
		return "static method; a receiver wrapper carries instance members"
	case !goIdentifier(d.Name):
		return "name is not spellable as a Go identifier"
	case d.Verdict == swiftinterface.VerdictMutatingSelf && d.IsMutating:
		switch {
		case !g.valueChain(gr.name):
			return "mutating method of " + gr.name + "; a mutation is bound only on a type whose value chain is admitted"
		case d.IsAsync:
			return "async mutating method; only a synchronous mutation is measured"
		case len(d.Results) != 0:
			return "mutating method that answers a value; only a Void mutation is measured"
		}
	case d.Verdict == swiftinterface.VerdictAsync && d.IsAsync:
		return "async method not admitted by -async"
	case d.IsMutating:
		return "mutating method; only a Void mutation of a value-chain type is measured"
	case nonFinalClassThrowingMethod(d):
		return "throwing method of a non-final class; whether the dispatch thunk relays x21 is unmeasured"
	case d.Verdict != swiftinterface.VerdictDirect:
		return verdictReason(d)
	}
	return ""
}

// namesInitializer reports whether some initializer of the interface has this
// identity.
//
// [Generator.FailableInitializers] is surgical: one exact identity, parameter
// types spelled out, per initializer the caller has measured. An entry matching
// no declaration is therefore a typo or a mangled flag value and never a
// deliberate no-op, so [Generator.generate] rejects it — the position
// [Generator.Substitutions] takes, and deliberately not the one
// [Generator.AsyncFuncs] takes, where a list spanning frameworks expects most
// of its names to be absent from any single interface.
//
// Matching here is existence, not admission. An initializer that exists but
// fails the measured contract below is refused by name in the ledger, which is
// a different and already-loud answer.
func (g *Generator) namesInitializer(identity string) bool {
	for i := range g.Decls {
		if d := &g.Decls[i]; d.Kind == swiftinterface.KindInit && declIdentity(d) == identity {
			return true
		}
	}
	return false
}

func (g *Generator) failableInitializerAdmitted(d *swiftinterface.Decl) bool {
	if d.InitFailability != swiftinterface.FailableOptional {
		return false
	}
	// Initializer must not be generic, throwing, or async.
	if len(d.GenericParams) > 0 || d.IsThrows || d.IsAsync {
		return false
	}
	// Parent must be a resilient, non-generic, non-frozen struct.
	if d.ParentKind != swiftinterface.KindStruct || d.ParentFrozen || d.ParentGeneric {
		return false
	}
	// Bound to an explicitly admitted measured failable initializer identity.
	identity := declIdentity(d)
	admitted := false
	for _, id := range g.FailableInitializers {
		if id == identity {
			admitted = true
			break
		}
	}
	if !admitted {
		return false
	}
	// Measured contract: at least one parameter, and every parameter
	// non-inout, non-escaping, of a type [valueChainParamType] answers for,
	// and annotated as that type's words require.
	//
	// The predicate is the value chain's rather than the wider
	// [receiverParamType] because the set that matters here is the same one:
	// types whose words are integer words, spent in integer registers.
	// receiverParamType also answers for Swift.Double, which travels in the
	// float file, and admitting one here would place it in x0 and call that
	// a measurement.
	//
	// Ownership is annotation-checked, not assumed. A parameter carrying a
	// reference is printed __shared, which is +0 guaranteed: the callee does
	// not consume it and the caller releases after the call. A trivial
	// parameter is printed bare, because it has no reference to transfer.
	// __owned on either would mean the callee consumes the argument, which
	// is not the contract the emitted call keeps.
	//
	// The parameter list is not restricted to one. Foundation prints
	//
	//	public init?(string: __shared Swift.String, encodingInvalidCharacters: Swift.Bool)
	//	public init(fileURLWithPath path: __shared Swift.String, isDirectory: Swift.Bool)
	//
	// which are the same parameter shape down to the ownership annotations,
	// and the second has been bound and differentially verified since V1. The
	// placement of (String, Bool) is therefore already measured; what the
	// failable initializer adds is the Optional return, which
	// init?(string:) measured on its own. The V1 oracle exercises the
	// intersection directly rather than leaving it to that argument.
	if len(d.Params) == 0 {
		return false
	}
	typeName := receiverNominalName(d)
	for i, p := range d.Params {
		if p.InOut || p.Escaping {
			return false
		}
		t, ok := valueChainParamType(p.Type)
		if !ok && identity == urlDataRepresentationInitIdentity {
			// Two integer words, measured for this identity alone;
			// see [Generator.urlDataRepresentationParam].
			t, ok = g.urlDataRepresentationParam(typeName, i, p)
		}
		if !ok {
			// An Optional of the receiver's own type is the one
			// nominal-typed parameter that stays inside the set:
			// it is passed indirectly, so its one word is the
			// ADDRESS of a caller-owned buffer and it is spent in
			// an integer register exactly as an Int is. A Double
			// still does not qualify, and neither does a plain
			// nominal, for the reasons above.
			if t, ok = receiverSelfOptionalParamType(g.Module, typeName, p.Type); !ok {
				return false
			}
		}
		want := ""
		if t == "string" || strings.HasPrefix(t, "*") {
			// A parameter carrying a reference is printed __shared:
			// the callee borrows it and the caller releases, or for
			// the indirect Optional destroys, after the call.
			want = "__shared"
		}
		if p.Ownership != want {
			return false
		}
	}
	if labels, ok := g.ReceiverInitializers[typeName]; ok {
		if len(labels) != len(d.Params) {
			return false
		}
		for i, p := range d.Params {
			if labels[i] != p.Label {
				return false
			}
		}
	}
	return true
}

// receiverNominalName is the type name a member names its receiver by.
func receiverNominalName(d *swiftinterface.Decl) string {
	if d.Scope == swiftinterface.ScopeExtension {
		return d.ExtensionNominal
	}
	return d.ParentType
}

// reservedReceiverMethodNames are the Go names the wrapper itself declares on
// the value. A method that wanted one of them would shadow the wrapper's own
// contract, and the plan and symbol variables the package declares are keyed
// by the same string, so the collision would be silent at two levels.
var reservedReceiverMethodNames = map[string]bool{
	"Close": true, "Init": true, "Metadata": true,
}

// receiverMethodGoNames assigns each method of one receiver its Go name, and
// reports which methods must be refused because no name distinguishes them.
//
// Go has no overloading, and Swift's overload sets are not a corner case:
// CoreAIDelegates' loadFunction has five exported symbols, and
// BinaryGenerator.compile has three that differ only in later parameters. A
// resolver keyed on the base name alone picks an arbitrary one of those, which
// is the wrong-answer failure rather than the loud one.
//
// The scheme: a base name that occurs once in the receiver keeps its plain
// exported spelling, so the ordinary case reads as it always did. A base name
// that occurs more than once takes a suffix built from the argument labels,
// which is what Swift itself distinguishes an overload set by —
// e1xOverloaded(a:) becomes E1xOverloadedA and e1xOverloaded(a:b:) becomes
// E1xOverloadedAB. A wildcard label has nothing to contribute, so it writes
// its position instead.
//
// Two overloads differing only in parameter *types* produce the same suffix.
// That is not disambiguated by inventing a type spelling; both are refused, by
// name, so a set this scheme cannot separate is a stated refusal rather than
// one binding that quietly won.
func receiverMethodGoNames(methods []*swiftinterface.Decl, properties []PropertyBinding) (names map[*swiftinterface.Decl]string, refused map[*swiftinterface.Decl]string) {
	names = make(map[*swiftinterface.Decl]string, len(methods))
	refused = make(map[*swiftinterface.Decl]string, len(methods))
	byBaseName := make(map[string]int, len(methods))
	for _, d := range methods {
		if appendingPathDecl(d) || appendingComponentDecl(d) || appendScalarDecl(d) || appendComponentsDecl(d) {
			continue
		}
		byBaseName[d.Name]++
	}
	// taken is every Go name already spoken for on the wrapper: its own
	// contract, and one accessor pair per property.
	taken := make(map[string]bool, len(properties)*2+len(reservedReceiverMethodNames))
	for name := range reservedReceiverMethodNames {
		taken[name] = true
	}
	for _, p := range properties {
		taken[p.GoName] = true
		if p.HasSetter {
			taken["Set"+p.GoName] = true
		}
	}
	proposed := make(map[string][]*swiftinterface.Decl, len(methods))
	order := make([]string, 0, len(methods))
	for _, d := range methods {
		name := exportedName(d.Name)
		if appendingPathDecl(d) {
			name = "AppendingPath"
		} else if appendingComponentDecl(d) {
			name = "AppendingComponent"
		} else if appendScalarDecl(d) {
			if d.Params[0].Label == "path" {
				name = "AppendPath"
			} else {
				name = "AppendComponent"
			}
		} else if appendComponentsDecl(d) {
			if d.IsMutating {
				name = "AppendComponents"
			} else {
				name = "AppendingComponents"
			}
		} else if byBaseName[d.Name] > 1 || (taken[name] && (urlEncodedStringMethod(d) || urlComponentsURLMethod(d))) {
			name += overloadSuffix(d.Params)
		}
		if _, ok := proposed[name]; !ok {
			order = append(order, name)
		}
		proposed[name] = append(proposed[name], d)
	}
	for _, name := range order {
		set := proposed[name]
		switch {
		case taken[name]:
			for _, d := range set {
				refused[d] = "Go name " + name + " is already declared on receiver " +
					receiverNominalName(d) + "; the method cannot be named without shadowing it"
			}
		case len(set) > 1:
			for _, d := range set {
				refused[d] = "Go name " + name + " does not distinguish the " +
					strconv.Itoa(len(set)) + " declarations of " + d.Name +
					" on receiver " + receiverNominalName(d) +
					"; they differ in parameter types, which the label-suffix scheme does not spell"
			}
		default:
			names[set[0]] = name
			taken[name] = true
		}
	}
	return names, refused
}

// overloadSuffix renders an argument label list as a Go name suffix.
func overloadSuffix(params []swiftinterface.Param) string {
	var b strings.Builder
	for i, p := range params {
		if p.Label == "" {
			// A wildcard label names nothing, so the position does.
			fmt.Fprintf(&b, "Arg%d", i)
			continue
		}
		b.WriteString(exportedName(p.Label))
	}
	return b.String()
}

// buildReceiverBinding turns one group into a wrapper, or reports that no
// wrapper could be built from it.
// selectInitializer keeps the initializers whose argument labels are exactly
// labels. A nil labels selects nothing, so a type not named in
// [Generator.ReceiverInitializers] keeps the ambiguity it had.
func selectInitializer(inits []*swiftinterface.Decl, labels []string) []*swiftinterface.Decl {
	if labels == nil {
		return inits
	}
	var out []*swiftinterface.Decl
	for _, d := range inits {
		if len(d.Params) != len(labels) {
			continue
		}
		match := true
		for i, p := range d.Params {
			if p.Label != labels[i] {
				match = false
			}
		}
		if match {
			out = append(out, d)
		}
	}
	return out
}

// receiverConstructorGoNames resolves unique Go constructor names for a receiver's
// admitted initializers. If only one initializer is admitted, its Go name is "New" + typeName.
// If multiple initializers are admitted, their Go names are "New" + typeName + "With" + overloadSuffix.
// If two initializers produce identical names (label collision), it appends the parameter type suffix.
// If an initializer cannot be uniquely named, it is recorded in refused.
func receiverConstructorGoNames(typeName string, inits []*swiftinterface.Decl) (map[*swiftinterface.Decl]string, map[*swiftinterface.Decl]string) {
	names := make(map[*swiftinterface.Decl]string, len(inits))
	refused := make(map[*swiftinterface.Decl]string, len(inits))
	if len(inits) == 1 {
		names[inits[0]] = "New" + receiverGoName(typeName)
		return names, refused
	}

	proposed := make(map[string][]*swiftinterface.Decl, len(inits))
	order := make([]string, 0, len(inits))
	for _, d := range inits {
		name := "New" + receiverGoName(typeName) + "With"
		if len(d.Params) == 0 {
			name += "Default"
		} else {
			name += overloadSuffix(d.Params)
		}
		if _, ok := proposed[name]; !ok {
			order = append(order, name)
		}
		proposed[name] = append(proposed[name], d)
	}

	taken := make(map[string]bool, len(inits))
	// Keep a receiver's zero-argument initializer at the historical
	// NewType name when overloads are admitted. Adding a labelled overload
	// must not rename the constructor callers already use.
	for _, d := range inits {
		if len(d.Params) == 0 {
			name := "New" + receiverGoName(typeName)
			names[d] = name
			taken[name] = true
			break
		}
	}
	for _, name := range order {
		set := proposed[name]
		if len(set) == 1 {
			if _, alreadyNamed := names[set[0]]; alreadyNamed {
				continue
			}
		}
		if len(set) == 1 {
			names[set[0]] = name
			taken[name] = true
			continue
		}
		// Label collision: disambiguate by appending parameter types
		typeDisambiguated := make(map[string][]*swiftinterface.Decl, len(set))
		typeOrder := make([]string, 0, len(set))
		for _, d := range set {
			var b strings.Builder
			b.WriteString(name)
			for _, p := range d.Params {
				pTyp, _ := receiverGoType(p.Type)
				b.WriteString(exportedName(pTyp))
			}
			tName := b.String()
			if _, ok := typeDisambiguated[tName]; !ok {
				typeOrder = append(typeOrder, tName)
			}
			typeDisambiguated[tName] = append(typeDisambiguated[tName], d)
		}
		for _, tName := range typeOrder {
			tSet := typeDisambiguated[tName]
			if len(tSet) == 1 && !taken[tName] {
				names[tSet[0]] = tName
				taken[tName] = true
			} else {
				for _, d := range tSet {
					refused[d] = "initializer constructor name collision: " + tName
				}
			}
		}
	}
	return names, refused
}

func (g *Generator) buildReceiverBinding(gr *receiverGroup) (ReceiverBinding, map[*swiftinterface.Decl]string, bool) {
	inits := gr.inits
	if len(inits) > 1 && len(g.ReceiverInitializers) > 0 {
		inits = selectInitializer(inits, g.ReceiverInitializers[receiverNominalName(inits[0])])
		for _, in := range gr.inits {
			if !containsDecl(inits, in) {
				gr.decline(in, "initializer not selected for the receiver by its argument labels")
			}
		}
	}
	if len(inits) == 0 {
		gr.declineAll("receiver " + gr.name + " has no initializer the wrapper can construct its storage with")
		return ReceiverBinding{}, nil, false
	}
	typeName := receiverNominalName(inits[0])
	module := gr.manglingModule
	if module == "" {
		gr.declineAll("receiver " + gr.name + "; the module its symbols mangle in is unread")
		return ReceiverBinding{}, nil, false
	}
	kinds := g.manglingTypeKinds(module, typeName, nil)
	metadata, err := swiftmangle.MangleMetadataAccessor(module, typeName, gr.kind, kinds)
	if err != nil || g.Probe(metadata) != nil {
		gr.declineAll("receiver " + gr.name + "; its metadata accessor is not mangled or does not resolve")
		return ReceiverBinding{}, nil, false
	}

	type validInit struct {
		decl       *swiftinterface.Decl
		initParams []string
		initLabels []string
		symbol     string
		plan       swiftcall.Plan
	}
	var validInits []validInit
	var initDecls []*swiftinterface.Decl

	for _, in := range inits {
		if params, labels, plan, ok := g.aliasResolutionInitializer(in, gr); ok {
			validInits = append(validInits, validInit{decl: in, initParams: params, initLabels: labels, symbol: plan.Symbol, plan: plan})
			initDecls = append(initDecls, in)
			continue
		}
		initParams, initLabels, _, why := g.receiverParamShapeWhy(typeName, in.Params)
		bookmarkResolution := g.urlBookmarkResolutionInitializer(in)
		if bookmarkResolution {
			initParams = []string{"*Data", "uint64", "*URL", "*bool"}
			initLabels = []string{"resolvingBookmarkData", "options", "relativeTo", "bookmarkDataIsStale"}
			why = ""
		}
		if why != "" {
			gr.decline(in, g.receiverParamIndexedWhy(typeName, in.Params))
			if receiverInitTrace != nil {
				// Every refused parameter, not just the first:
				// the detail is what a widening is sized off.
				receiverInitTrace(typeName, in, "param shapes refused",
					strings.Join(g.receiverParamRefusals(typeName, in.Params), "; "))
			}
			continue
		}
		initModule := g.manglingModuleOf(in)
		if initModule == "" {
			gr.decline(in, "initializer; the module its symbol mangles in is unread")
			receiverInitDropped(typeName, in, "init mangling module unread", "")
			continue
		}
		isFailable := in.InitFailability == swiftinterface.FailableOptional
		initKinds := g.manglingTypeKinds(module, typeName, swiftParamTypes(in.Params))
		if slices.Contains(initParams, "*Data") && initKinds != nil {
			// The spelling carries __shared, which typeNames does not
			// strip, so Data's kind is named here for the one
			// parameter [Generator.urlDataRepresentationParam] admits.
			maps.Copy(initKinds, g.typeKinds([]string{"Foundation.Data"}))
		}
		initializer, err := swiftmangle.MangleInitializer(swiftmangle.Init{
			Module: initModule, Nominal: typeName, NominalKind: gr.kind,
			Labels: initLabels, Params: swiftParamTypes(in.Params),
			TypeKinds: initKinds,
			Throws:    in.IsThrows,
			Failable:  isFailable,
		})
		if bookmarkResolution {
			initializer, err = urlBookmarkResolutionSymbol, nil
		}
		if err != nil {
			gr.decline(in, "initializer symbol not mangled: "+err.Error())
			receiverInitDropped(typeName, in, "initializer symbol not mangled", err.Error())
			continue
		}
		if g.Probe(initializer) != nil {
			gr.decline(in, "initializer symbol does not resolve in the image")
			receiverInitDropped(typeName, in, "initializer symbol does not resolve", "")
			continue
		}
		var initArgs []swiftcall.ArgSpec
		if !bookmarkResolution {
			initArgs = planPlacements(initParams)
		}
		initPlan := swiftcall.Plan{
			Symbol: initializer,
			Self:   swiftcall.SelfMetatype,
			Args:   initArgs,
			// x21 is read only where the initializer's convention
			// puts an error there.
			Throws: in.IsThrows,
		}
		if bookmarkResolution {
			initPlan.Args = []swiftcall.ArgSpec{
				{Kind: swiftcall.KindInt, Width: 8, Count: 2, Align: 8, Reg: 0, Stack: -1},
				{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 2, Stack: -1},
				{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 3, Stack: -1},
				{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 4, Stack: -1},
			}
		}
		if isFailable {
			initPlan.Self = swiftcall.SelfNone
		}
		result, indirect, refuse := initResult(gr.isClass, in.ParentFrozen, initParams)
		if refuse != "" {
			gr.decline(in, "initializer result: "+refuse)
			receiverInitDropped(typeName, in, "init result refused", refuse)
			continue
		}
		initPlan.Result = result
		initPlan.IndirectResult = indirect
		if indirect {
			initPlan.Result = swiftcall.ResultSpec{Kind: swiftcall.ResultNone}
		}
		receiverInitDropped(typeName, in, "", "")
		validInits = append(validInits, validInit{
			decl:       in,
			initParams: initParams,
			initLabels: initLabels,
			symbol:     initializer,
			plan:       initPlan,
		})
		initDecls = append(initDecls, in)
	}

	if len(validInits) == 0 {
		gr.declineAll("receiver " + gr.name + " has no initializer whose parameters and symbol the wrapper can call")
		return ReceiverBinding{}, nil, false
	}

	constructorNames, namingRefused := receiverConstructorGoNames(typeName, initDecls)

	var initializers []InitializerBinding
	for _, vi := range validInits {
		goName, ok := constructorNames[vi.decl]
		if !ok {
			continue
		}
		planName := goName
		if len(validInits) == 1 {
			planName = receiverGoName(typeName) + "Init"
		}
		initializers = append(initializers, InitializerBinding{
			bookmarkResolution: g.urlBookmarkResolutionInitializer(vi.decl),
			GoName:             goName,
			PlanName:           planName,
			InitIdentity:       declIdentity(vi.decl),
			Symbol:             vi.symbol,
			Params:             vi.initParams,
			Labels:             vi.initLabels,
			Plan:               vi.plan,
			Throws:             vi.decl.IsThrows,
			Failable:           vi.decl.InitFailability == swiftinterface.FailableOptional,

			CallerDestroys: initializerCallerDestroys(vi.decl.Params),
		})
	}

	if len(initializers) == 0 {
		gr.declineAll("receiver " + gr.name + " has no initializer with a unique Go name")
		return ReceiverBinding{}, namingRefused, false
	}

	// An initializer taking a Data sorts last. Its rows build their Data
	// argument through another of URL's constructors, and the first
	// initializer is the one every unarmed URL case is built with, so
	// sorting it by name alone (D before F) would rebuild every existing
	// URL row through it.
	sort.Slice(initializers, func(i, j int) bool {
		di, dj := slices.Contains(initializers[i].Params, "*Data"), slices.Contains(initializers[j].Params, "*Data")
		if di != dj {
			return dj
		}
		return initializers[i].GoName < initializers[j].GoName
	})

	var properties []PropertyBinding
	for _, property := range gr.properties {
		pb, ok := g.propertyBinding(property, gr.kind, gr.isClass)
		if ok {
			properties = append(properties, pb)
		}
	}
	var subscripts []SubscriptBinding
	for _, subscript := range gr.subscripts {
		if sb, ok := g.subscriptBinding(subscript, gr.kind, gr.isClass); ok {
			subscripts = append(subscripts, sb)
		}
	}
	names, naming := receiverMethodGoNames(gr.methods, properties)
	for d, why := range namingRefused {
		naming[d] = why
	}
	var methods []MethodBinding
	for _, method := range gr.methods {
		goName, ok := names[method]
		if !ok {
			continue
		}
		mb, why := g.methodBindingWhy(method, gr, typeName, goName)
		if why != "" {
			gr.decline(method, why)
			continue
		}
		if voidMethod(mb) && len(g.voidWitnesses(properties)) == 0 {
			// A Void method with nothing to read back after the
			// call would be bound on the evidence that it did not
			// crash; see [voidMethod].
			gr.decline(method, "Void method; "+gr.name+" has no property to read its effect back through")
			continue
		}
		methods = append(methods, mb)
	}
	sort.Slice(methods, func(i, j int) bool { return methods[i].GoName < methods[j].GoName })
	if len(methods) == 0 && len(properties) == 0 && len(subscripts) == 0 && !gr.iterator {
		gr.declineAll("receiver " + gr.name + " binds no member, so no wrapper is built")
		return ReceiverBinding{}, naming, false
	}

	primaryInit := initializers[0]
	r := ReceiverBinding{
		iterator:     gr.iterator,
		TypeName:     typeName,
		GoName:       receiverGoName(typeName),
		InitIdentity: primaryInit.InitIdentity,
		Metadata:     metadata,
		Initializer:  primaryInit.Symbol,
		InitParams:   primaryInit.Params,
		InitLabels:   primaryInit.Labels,
		Initializers: initializers,
		InitThrows:   primaryInit.Throws,

		InitCallerDestroys: primaryInit.CallerDestroys,
		Kind:               gr.kind,
		IsClass:            gr.isClass,
		Methods:            methods,
		Properties:         properties,
		Subscripts:         subscripts,
		InitPlan:           primaryInit.Plan,
	}
	r.MetadataPlan = swiftcall.Plan{
		Symbol: metadata,
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	}
	return r, naming, true
}

// methodBinding mangles and resolves one method of a receiver.
//
// The two module facts are separate inputs and neither is inferred from the
// other. Module is the module the declaration mangles in — the extension
// block's for an extension member, the declaration's own otherwise — and
// NominalModule is the module the extended type is declared in. Their
// difference is what decides whether the symbol carries an extension-context
// component, and it is measured in both directions: swiftfixture.E1xHost moved
// to E1xMoved keeps the component and Foundation.UUID moved to Foundation
// loses it, so neither "always emit it" nor "never emit it" names a symbol
// that exists.
func (g *Generator) methodBinding(d *swiftinterface.Decl, gr *receiverGroup, typeName, goName string) (MethodBinding, bool) {
	mb, why := g.methodBindingWhy(d, gr, typeName, goName)
	return mb, why == ""
}

// methodBindingWhy is [Generator.methodBinding] with the refusal spelled out:
// it reports "" where that reports true, and otherwise the check that
// stopped the method, in the order the checks are made.
func (g *Generator) methodBindingWhy(d *swiftinterface.Decl, gr *receiverGroup, typeName, goName string) (MethodBinding, string) {
	// A type the caller admitted takes the value-chain path, which is the
	// only path that admits a Void result, an UnsafeRawBufferPointer
	// parameter or a resilient struct answer. It is tried first and falls
	// through: a member of an admitted type that is none of those three is
	// still an ordinary method and must be bound as one.
	if mb, ok := g.appendComponentsBinding(d, gr, goName); ok {
		return mb, ""
	}
	if mb, ok := g.appendScalarBinding(d, gr, goName); ok {
		return mb, ""
	}
	if mb, ok := g.appendingComponentBinding(d, gr, goName); ok {
		return mb, ""
	}
	if mb, ok := g.appendingPathBinding(d, gr, goName); ok {
		return mb, ""
	}
	if mb, ok := g.bookmarkCreationBinding(d, gr, goName); ok {
		return mb, ""
	}
	var valueChainWhy string
	if g.valueChain(gr.name) {
		mb, why := g.valueChainMethodWhy(d, gr, typeName, goName)
		if why == "" {
			return mb, ""
		}
		valueChainWhy = "value chain: " + why
	}
	if mb, ok := g.formatStyleBuilderBinding(d, gr, typeName, goName); ok {
		return mb, ""
	}
	if isHashInto(d) {
		// hash(into:) is a Void method with an inout parameter, which
		// neither the receiver path nor the value chain admits; its
		// own arm is in hasher.go.
		mb, ok := g.hashIntoMethodBinding(d, gr, typeName, goName)
		if !ok {
			return mb, "hash(into:) binding refused"
		}
		return mb, ""
	}
	// A mutation that the value chain turned down is reported for what
	// the value chain said: the ordinary path below is not a route for a
	// mutating Void method, and names only its own clause.
	fail := func(why string) (MethodBinding, string) {
		if d.IsMutating && valueChainWhy != "" {
			return MethodBinding{}, valueChainWhy
		}
		return MethodBinding{}, why
	}
	params, labels, paramShapes, ok := g.receiverMethodParamShapes(d.Params)
	formatURLRows, formatStyle := g.formatStyleURLParam(typeName, d)
	if formatStyle {
		params, labels, paramShapes, ok = []string{"*URL"}, []string{d.Params[0].Label}, make([]shape, 1), true
	}
	if !ok {
		return fail(g.receiverMethodParamIndexedWhy(d.Params))
	}
	if len(d.Results) > 1 {
		return fail("method answers more than one result")
	}
	if !receiverCallbackMethodAllowed(d) {
		return fail("method with an escaping callback; only a synchronous, non-throwing one answering Swift.Int is measured")
	}
	// A Void result is the empty spelling, which the mangler writes as
	// the bare y before the argument tuple (valueChainMethodBinding
	// measured it on CryptoKit's update(bufferPointer:)).
	var result, swiftResult string
	if len(d.Results) == 1 {
		swiftResult = d.Results[0]
		result, ok = goType(swiftResult)
		if urlEncodedStringMethod(d) || g.urlFormattedStringMethod(d) || formatStyle {
			result, ok = propertyGoType(swiftResult)
		}
		if !ok {
			return fail(fmt.Sprintf("result type %q has no receiver-method Go lowering", swiftResult))
		}
	} else if d.IsThrows || d.IsAsync || d.IsMutating {
		// A Void method answers with what it did to the receiver, and
		// the row that reads that back is written for the plain
		// convention: x20 self, no result register. Combining it with
		// the error box in x21 or with a suspension is unmeasured on
		// this path, so those stay refused by the arms above rather
		// than bound on the strength of a non-throwing measurement.
		// A mutating Void method is K2's shape, admitted only by the
		// value-chain route above, which records Mutating on the
		// binding; falling through here would bind it as a plain
		// method and misdescribe what the callee does with x20.
		return fail("Void method that throws, suspends or mutates; the readback is measured for the plain convention only")
	}
	if d.IsAsync {
		mb, ok := g.asyncMethodBinding(d, gr, typeName, goName, params, labels, result)
		if !ok {
			return fail("async method binding refused")
		}
		return mb, ""
	}
	fromExtension := d.Scope == swiftinterface.ScopeExtension
	module := g.manglingModuleOf(d)
	if fromExtension {
		module = g.extensionManglingModuleOf(d)
	}
	if module == "" {
		return fail("method; the module its symbol mangles in is unread")
	}
	symbol, err := swiftmangle.MangleFunc(swiftmangle.Func{
		Module:        module,
		NominalModule: gr.manglingModule,
		Name:          d.Name,
		Nominal:       typeName,
		NominalKind:   gr.kind,
		Params:        swiftParamTypes(d.Params),
		Labels:        labels,
		Result:        swiftResult,
		// K closes the signature, as it does for a top-level
		// function: AexThrower.fallible(_: Int) throws -> Int is
		// $s12swiftfixture10AexThrowerV8fallibleyS2iKF.
		Throws: d.IsThrows,
		// A nested receiver such as URL.FormatStyle is written as an
		// entity under its enclosing declaration, so the mangler needs
		// the kind of each enclosing type and a type spelling does not
		// carry one. Without this the mangler refuses the row naming
		// the ENCLOSING type -- `type "Foundation.URL" needs a nominal
		// kind` for a method on URL.FormatStyle. Pass the unqualified
		// typeName: manglingTypeKinds prefixes the module to each
		// prefix of the nominal itself.
		TypeKinds: g.manglingTypeKinds(gr.manglingModule, typeName, append(append([]string{}, swiftParamTypes(d.Params)...), swiftResult)),
	})
	if err != nil {
		return fail("method symbol not mangled: " + err.Error())
	}
	if d.ParentKind == swiftinterface.KindClass && !d.IsFinal && !d.ParentFinal {
		symbol = swiftdispatch.ThunkSymbol(symbol)
	}
	admittedThrowingThunk := g.nonFinalThrowingMethodAdmitted(d)
	if admittedThrowingThunk && g.Probe(symbol) != nil {
		return fail("method dispatch thunk does not resolve in the image")
	}
	if !admittedThrowingThunk && g.Probe(symbol) != nil &&
		!(d.ParentKind == swiftinterface.KindClass && !d.IsFinal && !d.ParentFinal) {
		return fail("method symbol does not resolve in the image")
	}
	return MethodBinding{
		GoName: goName, SwiftName: d.Name, Symbol: symbol,
		Params: params, Labels: labels, ParamShapes: paramShapes, Result: result,
		FromExtension: fromExtension, ManglingModule: module,
		Throws:        d.IsThrows,
		formatURLRows: formatURLRows,
		Plan: swiftcall.Plan{
			Symbol: symbol,
			Self:   swiftcall.SelfPointer,
			Args:   planPlacements(params),
			Result: methodPlanResult(result),
			// x21 is read only where the callee's convention puts
			// an error there.
			Throws: d.IsThrows,
		},
	}, ""
}

// methodPlanResult is the result convention of a receiver method: the one
// [planResult] gives a Go result type, or no result at all for a Void
// method, whose plan reads nothing back and whose effect is read through the
// receiver's own properties afterwards.
func methodPlanResult(goResult string) swiftcall.ResultSpec {
	if goResult == "OptionalString" || goResult == "string" {
		return swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0, Count: 2}
	}
	if goResult == "" {
		return swiftcall.ResultSpec{Kind: swiftcall.ResultNone}
	}
	return planResult(goResult)
}

// voidMethod reports whether a bound method answers Void on the ordinary
// receiver path: not the value chain's mutating call, whose Void answer is
// what it wrote through x20, and not an async one.
//
// Such a method is admitted only where its receiver exposes a property the
// differential can read after the call ([Generator.voidWitnesses]): the
// package binds nothing it cannot verify, and "it did not crash" is not a
// verification (the same rule [Generator.bind] applies to a top-level Void
// function). The witness is the receiver's state, which is what a
// non-mutating Void method of a struct that holds a reference, or of a
// class, changes.
func voidMethod(m MethodBinding) bool {
	return m.Result == "" && !m.Mutating && !m.Async && m.ValueResult == ""
}

// voidWitnesses are the properties of a receiver that a Void method's
// differential row reads after the call: every scalar or String getter the
// property rows already compare on their own, in the order the wrapper
// declares them. An owned-value property is a second indirect result and an
// externally-oracled one has no Swift expression, so neither is a witness.
func (g *Generator) voidWitnesses(properties []PropertyBinding) []PropertyBinding {
	var out []PropertyBinding
	for _, p := range properties {
		if p.queryItems || p.Name == "hashValue" || p.ValueResult != "" || g.hasExternalPropertyOracle(p) {
			continue
		}
		out = append(out, p)
	}
	return out
}

// receiverParamTypes lists every Go parameter type a receiver's initializers
// and methods take, so the generated value types they name (OptionalInt) are
// declared whether or not any property or top-level binding names them.
func receiverParamTypes(r ReceiverBinding) []string {
	var out []string
	for _, in := range r.initializers() {
		out = append(out, in.Params...)
	}
	for _, m := range r.Methods {
		out = append(out, m.Params...)
	}
	return out
}

// accessorIdentity renders the accessors a property or subscript declares, in
// the order the interface printed them. A declaration with no accessor block is
// a stored one, which exports a getter.
func accessorIdentity(d *swiftinterface.Decl) string {
	if len(d.Accessors) == 0 {
		return "getter"
	}
	parts := make([]string, len(d.Accessors))
	for i, a := range d.Accessors {
		switch a {
		case "get":
			parts[i] = "getter"
		case "set":
			parts[i] = "setter"
		default:
			parts[i] = a
		}
	}
	return strings.Join(parts, ",")
}

func declIdentity(d *swiftinterface.Decl) string {
	prefix := d.Module + "." + d.ParentType + "."
	if d.Scope == swiftinterface.ScopeExtension {
		// An extension's nominal is retained module-qualified, so the
		// identity qualifies it once rather than twice. The scope is part
		// of the identity: a protocol requirement and the extension that
		// provides its default implementation are two declarations with
		// one name, and the ledger must count them separately.
		prefix = d.Module + ".ext:" + strings.TrimPrefix(d.ExtensionNominal, d.Module+".") + "."
	}
	switch d.Kind {
	case swiftinterface.KindInit:
		parts := make([]string, len(d.Params))
		for i, p := range d.Params {
			label := p.Label
			if label == "" {
				label = "_"
			}
			parts[i] = label + ": " + p.Type
		}
		return prefix + "init" + string(d.InitFailability) + "(" + strings.Join(parts, ", ") + ")"
	case swiftinterface.KindVar:
		return prefix + d.Name + "." + accessorIdentity(d)
	case swiftinterface.KindSubscript:
		// A subscript has no name, so its identity is everything that
		// distinguishes one from another in the same type: the argument
		// labels, the index types and the value type. Two subscripts of
		// one type differing only in a label are two declarations and
		// two symbols, and the ledger must count them separately.
		parts := make([]string, len(d.Params))
		for i, p := range d.Params {
			label := p.Label
			if label == "" {
				label = "_"
			}
			parts[i] = label + ": " + p.Type
		}
		value := ""
		if len(d.Results) > 0 {
			value = d.Results[0]
		}
		return prefix + "subscript(" + strings.Join(parts, ", ") + ")->" + value + "." + accessorIdentity(d)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s%s", prefix, d.Name)
	for _, p := range d.Params {
		fmt.Fprintf(&b, ":%s=%s#%t", p.Label, p.Type, p.InOut)
	}
	for _, r := range d.Results {
		fmt.Fprintf(&b, "->%s", r)
	}
	return b.String()
}

func (g *Generator) selectedReceiverPlans() ([]receiverPlan, error) {
	var plans []receiverPlan
	seenNames := map[string]bool{}
	for _, sel := range g.Selection.Receivers {
		if seenNames[sel.Name] {
			return nil, fmt.Errorf("receiver %s: duplicate selection", sel.Name)
		}
		seenNames[sel.Name] = true
		if sel.Kind == swiftinterface.KindStruct {
			plan, err := g.selectedStructReceiverPlan(sel)
			if err != nil {
				return nil, err
			}
			plans = append(plans, plan)
			continue
		}
		if sel.Kind != swiftinterface.KindClass {
			return nil, fmt.Errorf("receiver %s: only final classes are supported", sel.Name)
		}
		if len(sel.Initializers) != 1 {
			return nil, fmt.Errorf("receiver %s: want exactly one initializer signature", sel.Name)
		}
		for _, m := range sel.Members {
			if m.Kind != swiftinterface.KindVar {
				return nil, fmt.Errorf("receiver %s member %s: only properties are supported", sel.Name, m.Name)
			}
		}
		var initView declView
		var matchedView declView
		matchedDirect := false
		initMatches := 0
		for i := range g.Decls {
			d := &g.Decls[i]
			if d.Kind != swiftinterface.KindInit || d.InitFailability != swiftinterface.FailableNone || d.Scope != swiftinterface.ScopeExtension || !d.ExtensionResolved || d.ExtensionModule != g.Module || d.ExtensionNominal != sel.Name {
				continue
			}
			for _, sig := range sel.Initializers {
				if len(sig.Params) == len(d.Params) && len(sig.Labels) == len(d.Params) {
					ok := true
					for j, p := range d.Params {
						if p.Label != sig.Labels[j] || p.Type != sig.Params[j] {
							ok = false
						}
					}
					if ok {
						initMatches++
						v := *d
						v.Scope = swiftinterface.ScopeType
						v.ScopeName = sel.Name
						v.ParentType = sel.Name
						v.ParentKind = swiftinterface.KindClass
						v.ParentFinal = true
						swiftinterface.Classify(&v, 0)
						matchedView = declView{i, v}
						if v.Verdict == swiftinterface.VerdictDirect {
							initView, matchedDirect = declView{i, v}, true
						}
					}
				}
			}
		}
		if initMatches != 1 {
			return nil, fmt.Errorf("receiver %s: initializer selection matched %d declarations", sel.Name, initMatches)
		}
		var props []declView
		seenMembers := make(map[string]bool)
		for _, m := range sel.Members {
			memberKey := string(m.Kind) + ":" + m.Name
			if seenMembers[memberKey] {
				return nil, fmt.Errorf("receiver %s member %s: duplicate selection", sel.Name, m.Name)
			}
			seenMembers[memberKey] = true
			matches := 0
			var view declView
			for i := range g.Decls {
				d := &g.Decls[i]
				if d.Scope == swiftinterface.ScopeType && d.ParentType == sel.Name && d.Kind == m.Kind && d.Name == m.Name {
					matches++
					view = declView{i, *d}
				}
			}
			if matches != 1 {
				return nil, fmt.Errorf("receiver %s member %s matched %d declarations", sel.Name, m.Name, matches)
			}
			props = append(props, view)
		}
		if !matchedDirect {
			indexes := []int{matchedView.index}
			for _, p := range props {
				indexes = append(indexes, p.index)
			}
			plans = append(plans, receiverPlan{failed: indexes})
			continue
		}
		binding, ok := g.buildReceiver(initView, props)
		indexes := []int{initView.index}
		for _, p := range props {
			indexes = append(indexes, p.index)
		}
		if ok {
			plans = append(plans, receiverPlan{binding: binding, accepted: indexes})
		} else {
			plans = append(plans, receiverPlan{failed: indexes})
		}
	}
	return plans, nil
}

// selectedStructReceiverPlan routes one explicitly selected nonfrozen struct
// through the ordinary receiver builder. That builder owns opaque storage for
// a resilient result; the selected-class builder below instead owns an object
// reference and must remain separate.
func (g *Generator) selectedStructReceiverPlan(sel ReceiverSelection) (receiverPlan, error) {
	if len(sel.Initializers) != 1 {
		return receiverPlan{}, fmt.Errorf("receiver %s: want exactly one initializer signature", sel.Name)
	}
	var init *swiftinterface.Decl
	initIndex := -1
	for i := range g.Decls {
		d := &g.Decls[i]
		if d.Scope != swiftinterface.ScopeType || d.ParentType != sel.Name || d.ParentKind != swiftinterface.KindStruct || d.Kind != swiftinterface.KindInit {
			continue
		}
		if d.InitFailability != swiftinterface.FailableNone && d.InitFailability != swiftinterface.FailableOptional {
			continue
		}
		if d.InitFailability == swiftinterface.FailableOptional && !g.failableInitializerAdmitted(d) {
			continue
		}
		for _, sig := range sel.Initializers {
			if len(sig.Params) != len(d.Params) || len(sig.Labels) != len(d.Params) {
				continue
			}
			matched := true
			for j, p := range d.Params {
				if p.Label != sig.Labels[j] || p.Type != sig.Params[j] {
					matched = false
				}
			}
			if matched {
				if init != nil {
					return receiverPlan{}, fmt.Errorf("receiver %s: initializer selection matched more than one declaration", sel.Name)
				}
				init, initIndex = d, i
			}
		}
	}
	if init == nil {
		return receiverPlan{}, fmt.Errorf("receiver %s: initializer selection matched 0 declarations", sel.Name)
	}
	if init.ParentFrozen || init.ParentGeneric {
		return receiverPlan{}, fmt.Errorf("receiver %s: only nonfrozen nongeneric structs are supported", sel.Name)
	}

	group := &receiverGroup{name: sel.Name, kind: swiftmangle.Struct, manglingModule: g.manglingModuleOf(init)}
	group.inits = []*swiftinterface.Decl{init}
	indexes := []int{initIndex}
	seenMembers := make(map[string]bool)
	for _, member := range sel.Members {
		if member.Kind != swiftinterface.KindVar {
			return receiverPlan{}, fmt.Errorf("receiver %s member %s: only properties are supported", sel.Name, member.Name)
		}
		key := string(member.Kind) + ":" + member.Name
		if seenMembers[key] {
			return receiverPlan{}, fmt.Errorf("receiver %s member %s: duplicate selection", sel.Name, member.Name)
		}
		seenMembers[key] = true
		var property *swiftinterface.Decl
		propertyIndex := -1
		for i := range g.Decls {
			d := &g.Decls[i]
			if d.Scope == swiftinterface.ScopeType && d.ParentType == sel.Name && d.ParentKind == swiftinterface.KindStruct && d.Kind == member.Kind && d.Name == member.Name {
				if property != nil {
					return receiverPlan{}, fmt.Errorf("receiver %s member %s matched more than one declaration", sel.Name, member.Name)
				}
				property, propertyIndex = d, i
			}
		}
		if property == nil {
			return receiverPlan{}, fmt.Errorf("receiver %s member %s matched 0 declarations", sel.Name, member.Name)
		}
		if property.ParentFrozen || property.ParentGeneric {
			return receiverPlan{}, fmt.Errorf("receiver %s: only nonfrozen nongeneric structs are supported", sel.Name)
		}
		group.properties = append(group.properties, property)
		indexes = append(indexes, propertyIndex)
	}

	binding, _, ok := g.buildReceiverBinding(group)
	if !ok {
		return receiverPlan{failed: indexes}, nil
	}
	return receiverPlan{binding: binding, accepted: indexes}, nil
}

func (g *Generator) selectedNominal(name string) bool {
	for _, r := range g.Selection.Receivers {
		if r.Name == name {
			return true
		}
	}
	return false
}

func (g *Generator) buildReceiver(init declView, props []declView) (ReceiverBinding, bool) {
	params, labels, _, ok := g.receiverParamShapes(init.decl.Params)
	if !ok {
		return ReceiverBinding{}, false
	}
	kind := swiftmangle.Class
	// The type's own mangling module and the initializer's are separate
	// facts and both are read rather than taken from the parsed file. They
	// coincide for every measured selection; where they would not, the
	// probe below is what says so.
	nominalModule := g.Module
	if m, ok := g.nominalManglingModules()[init.decl.ParentType]; ok {
		nominalModule = m
	}
	initModule := g.manglingModuleOf(&init.decl)
	if initModule == "" {
		return ReceiverBinding{}, false
	}
	kinds := g.manglingTypeKinds(nominalModule, init.decl.ParentType, nil)
	meta, e := swiftmangle.MangleMetadataAccessor(nominalModule, init.decl.ParentType, kind, kinds)
	if e != nil || g.Probe(meta) != nil {
		return ReceiverBinding{}, false
	}
	sym, e := swiftmangle.MangleInitializer(swiftmangle.Init{
		Module: initModule, Nominal: init.decl.ParentType, NominalKind: kind,
		Labels: labels, Params: swiftParamTypes(init.decl.Params),
		TypeKinds: g.manglingTypeKinds(nominalModule, init.decl.ParentType, swiftParamTypes(init.decl.Params)),
	})
	if e != nil || g.Probe(sym) != nil {
		return ReceiverBinding{}, false
	}
	var pbs []PropertyBinding
	for _, p := range props {
		pb, ok := g.propertyBinding(&p.decl, kind, true)
		if !ok {
			return ReceiverBinding{}, false
		}
		pbs = append(pbs, pb)
	}
	return ReceiverBinding{TypeName: init.decl.ParentType, GoName: receiverGoName(init.decl.ParentType), InitIdentity: declIdentity(&init.decl), Metadata: meta, Initializer: sym, Kind: kind, IsClass: true, Properties: pbs, InitParams: params, InitLabels: labels, InitCallerDestroys: initializerCallerDestroys(init.decl.Params),
		MetadataPlan: swiftcall.Plan{
			Symbol: meta,
			Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
		},
		InitPlan: swiftcall.Plan{
			Symbol: sym,
			Self:   swiftcall.SelfMetatype,
			Args:   planPlacements(params),
			Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
		},
	}, true
}

// initializerCallerDestroys reports, per initializer parameter, whether the
// caller destroys the argument after the call. A parameter without an
// ownership modifier is consumed by the callee; __shared and borrowing make
// it borrowed, so the caller keeps ownership. __owned and consuming never
// reach here: receiverParams refuses them through paramOwnershipReason.
//
// Measured in both directions on this branch: a plain `init(pemRepresentation:
// Swift.String) throws` on CryptoKit.P256.KeyAgreement.PublicKey faulted in
// swiftstring.String.Release after the call when the constructor released
// its argument (Type.Destroy on freed storage, see
// docs/specs/abi-edge-throwing-init-2026-09-02.md), and Foundation.URL's
// `init(fileURLWithPath: __shared Swift.String)` leaks one block per
// construction when it does not.
func initializerCallerDestroys(params []swiftinterface.Param) []bool {
	out := make([]bool, len(params))
	for i, p := range params {
		out[i] = p.Ownership == "__shared" || p.Ownership == "borrowing"
	}
	return out
}

// callerDestroysAll is the method and subscript convention: every argument
// is passed at +0 guaranteed and stays the caller's to release.
func callerDestroysAll(params []string) []bool {
	out := make([]bool, len(params))
	for i := range out {
		out[i] = true
	}
	return out
}

func receiverParams(params []swiftinterface.Param) ([]string, []string, bool) {
	types, labels, _, ok := (&Generator{}).receiverParamShapes(params)
	return types, labels, ok
}

func receiverHasEscaping(params []swiftinterface.Param) bool {
	for _, p := range params {
		if p.Escaping {
			return true
		}
	}
	return false
}

func receiverCallbackMethodAllowed(d *swiftinterface.Decl) bool {
	if !receiverHasEscaping(d.Params) {
		return true
	}
	return !d.IsThrows && !d.IsAsync && len(d.Results) == 1 && strings.TrimSpace(d.Results[0]) == "Swift.Int"
}

// receiverMethodParamShapes is the receiver-method subset that has an
// emitted callback lifetime and call plan. Constructors use receiverParamShapes
// and therefore refuse escaping closures: no constructor callback lifecycle is
// qualified here.
func (g *Generator) receiverMethodParamShapes(params []swiftinterface.Param) ([]string, []string, []shape, bool) {
	types := make([]string, len(params))
	labels := make([]string, len(params))
	shapes := make([]shape, len(params))
	for i, p := range params {
		if p.Escaping {
			s, why := g.paramShapeOf(p)
			if why != "" || s.kind != shapeEscaping || s.callbackFunc != "func(string)" || p.InOut || paramOwnershipReason(i, p) != "" {
				return nil, nil, nil, false
			}
			types[i], labels[i], shapes[i] = s.goType, p.Label, s
			continue
		}
		types1, labels1, shapes1, ok := g.receiverParamShapes([]swiftinterface.Param{p})
		if !ok {
			return nil, nil, nil, false
		}
		types[i], labels[i], shapes[i] = types1[0], labels1[0], shapes1[0]
	}
	return types, labels, shapes, true
}

func (g *Generator) receiverParamShapes(params []swiftinterface.Param) ([]string, []string, []shape, bool) {
	return g.receiverParamShapesOf("", params)
}

// receiverParamShapesOf is receiverParamShapes for a member of a named
// nominal. nominal is the receiver's Swift type name where an Optional of that
// type is an admitted parameter, and empty everywhere else.
//
// It is passed only on the initializer path. A .none needs the payload's
// metadata and there is no value to read it from, so the emitted code reads
// the receiver's own metadata plan -- which an initializer has already
// executed for its result buffer and a method has not.
func (g *Generator) receiverParamShapesOf(nominal string, params []swiftinterface.Param) ([]string, []string, []shape, bool) {
	types, labels, shapes, why := g.receiverParamShapeWhy(nominal, params)
	return types, labels, shapes, why == ""
}

// receiverParamShapeWhy is [Generator.receiverParamShapesOf] with the refusal
// spelled out: it reports "" where that reports true, and otherwise the
// specific parameter shape that stopped it. The reason names the shape and
// never the declaration, so counting it decomposes a population by cause.
func (g *Generator) receiverParamShapeWhy(nominal string, params []swiftinterface.Param) ([]string, []string, []shape, string) {
	types := make([]string, len(params))
	labels := make([]string, len(params))
	shapes := make([]shape, len(params))
	for i, p := range params {
		t, why := g.receiverParamWhy(nominal, i, p)
		if why != "" {
			return nil, nil, nil, why
		}
		types[i], labels[i] = t, p.Label
	}
	return types, labels, shapes, ""
}

// receiverParamRefusals reports the refusal of every parameter that has one,
// in order, rather than stopping at the first. Two parameters refused for two
// reasons are two shapes to lower, and a lever sized off the first alone
// counts a row it would not have unlocked.
func (g *Generator) receiverParamRefusals(nominal string, params []swiftinterface.Param) []string {
	var out []string
	for i, p := range params {
		if _, why := g.receiverParamWhy(nominal, i, p); why != "" {
			out = append(out, why)
		}
	}
	return out
}

// receiverParamWhy lowers one parameter of a receiver member, or names the
// shape that stopped it. The parameter's index is part of the question: an
// ownership convention is read against the position.
func (g *Generator) receiverParamWhy(nominal string, i int, p swiftinterface.Param) (string, string) {
	if p.Escaping {
		return "", "escaping closure parameter"
	}
	t, ok := receiverParamType(p.Type)
	if !ok && urlQueryItemOptionalString(g.Module, nominal, p.Type) && p.Ownership == "__shared" {
		t, ok = "OptionalString", true
	}
	if !ok {
		if t, ok := g.receiverOwnedOptionParam(nominal, i, p); ok {
			return t, ""
		}
		if t, ok := g.urlDataRepresentationParam(nominal, i, p); ok {
			// Borrowed as two direct words; see
			// [Generator.urlDataRepresentationParam].
			return t, ""
		}
		if v, ok := g.ownedEnumFor(p.Type); ok {
			// An owned enum travels as the address of its storage,
			// borrowed or consumed as an owned value wrapper is; see
			// [emitReceiverArgs].
			if p.InOut || paramOwnershipReason(i, p) != "" {
				return "", "owned enum parameter with an unsupported ownership"
			}
			return "*" + v.GoName, ""
		}
		// An Optional of the receiver's own type: one integer word
		// holding the address of a buffer the call builds. A borrowed
		// one is destroyed after the call; a plain initializer
		// parameter is consumed, and its buffer is only freed once the
		// call is made, because the callee has destroyed or moved the
		// value in it. See [emitReceiverArgs].
		if t, ok = receiverSelfOptionalParamType(g.Module, nominal, p.Type); !ok {
			return "", "parameter type " + paramShapeFamily(p.Type)
		}
		if !g.valueChain(nominal) {
			return "", "self-Optional parameter on a nominal with no value chain"
		}
		if p.InOut || paramOwnershipReason(i, p) != "" {
			return "", "self-Optional parameter with an unsupported ownership"
		}
		return t, ""
	}
	if p.InOut {
		return "", "inout parameter"
	}
	if t != "int" && t != "int64" && t != "string" && t != "bool" && t != "float64" && t != "float32" && t != "OptionalInt" && t != "OptionalString" {
		return "", "narrow scalar parameter " + t
	}
	if why := paramOwnershipReason(i, p); why != "" {
		// An @in parameter is destroyed by the callee. The receiver
		// path has no way to say so, so the whole wrapper is declined
		// rather than one member bound with the wrong ownership; see
		// ownership.go.
		return "", "ownership: " + why
	}
	return t, ""
}

// receiverParamIndexedWhy names the first parameter of a receiver
// constructor that [Generator.receiverParamWhy] refuses. It never answers ""
// because it is asked only of a list already refused.
func (g *Generator) receiverParamIndexedWhy(nominal string, params []swiftinterface.Param) string {
	for i, p := range params {
		if _, why := g.receiverParamWhy(nominal, i, p); why != "" {
			return fmt.Sprintf("parameter %d has type %q: %s", i, p.Type, why)
		}
	}
	return "parameter list has no receiver lowering"
}

// receiverMethodParamIndexedWhy names the first parameter
// [Generator.receiverMethodParamShapes] refuses, asking what it asks in the
// order it asks it.
func (g *Generator) receiverMethodParamIndexedWhy(params []swiftinterface.Param) string {
	for i, p := range params {
		if p.Escaping {
			s, why := g.paramShapeOf(p)
			switch {
			case why != "":
				return fmt.Sprintf("parameter %d has type %q: %s", i, p.Type, why)
			case s.kind != shapeEscaping || s.callbackFunc != "func(string)":
				return fmt.Sprintf("parameter %d has type %q: escaping closure other than func(string)", i, p.Type)
			case p.InOut:
				return fmt.Sprintf("parameter %d has type %q: inout escaping closure", i, p.Type)
			case paramOwnershipReason(i, p) != "":
				return fmt.Sprintf("parameter %d has type %q: ownership: %s", i, p.Type, paramOwnershipReason(i, p))
			}
			continue
		}
		// receiverMethodParamShapes asks each parameter alone, as the
		// first of a one-element list; ask it the same way.
		if _, why := g.receiverParamWhy("", 0, p); why != "" {
			return fmt.Sprintf("parameter %d has type %q: %s", i, p.Type, why)
		}
	}
	return "parameter list has no receiver-method lowering"
}

func containsDecl(list []*swiftinterface.Decl, d *swiftinterface.Decl) bool {
	for _, x := range list {
		if x == d {
			return true
		}
	}
	return false
}

// paramShapeFamily buckets a parameter spelling receiverParamType does not
// lower into the family that would have to be lowered to admit it. The
// spelling itself is too various to count: there are hundreds of them and one
// lowering answers many at once.
func paramShapeFamily(spelling string) string {
	s := strings.TrimSpace(spelling)
	optional := strings.HasSuffix(s, "?")
	base := strings.TrimSuffix(s, "?")
	suffix := ""
	if optional {
		suffix = " (Optional)"
	}
	switch {
	case strings.HasPrefix(base, "["), strings.HasPrefix(base, "Swift.Array<"):
		return "Array" + suffix
	case strings.Contains(base, "->"):
		return "function" + suffix
	case strings.HasPrefix(base, "("):
		return "tuple" + suffix
	case strings.HasPrefix(base, "any "), strings.HasPrefix(base, "some "):
		return "existential" + suffix
	case strings.Contains(base, "<"):
		return "generic nominal" + suffix
	case base == "Swift.Float", base == "Float", base == "Swift.Double", base == "Double":
		return "floating point" + suffix
	}
	if optional {
		if _, ok := receiverGoType(base); ok {
			return "Optional of " + base
		}
		return "Optional nominal"
	}
	return "nominal " + base
}
