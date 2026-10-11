package swiftgen

import (
	"fmt"
	"slices"
	"strings"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

// A Generator produces a Go package for one Swift module.
//
// The zero value is not usable: Module, Library and Probe are required.
type Generator struct {
	// Module is the Swift module name, as it appears in an import.
	Module string

	// Package is the generated Go package name. Empty means the module
	// name lower-cased.
	Package string

	// Library is the path the generated package's Open expects. It is also
	// the image [Generator.Probe] is expected to resolve against. The
	// generated package opens nothing on its own account: the path is
	// emitted as a constant for a caller to pass back to Open.
	Library string

	// Header is what the interface said about itself. Generation refuses a
	// header that states no provenance, a target swiftgo does not implement,
	// or a module built without library evolution, because the generated
	// package's calls are only valid for the target the interface describes.
	Header swiftinterface.Header

	// MinimumMacOS is the oldest macOS the generated package is for, as a
	// dotted version. It is required: a declaration's eligibility depends
	// on it, so generating without one would bind whatever the host
	// happens to have and call it portable.
	MinimumMacOS string

	// Interface is the path Decls were read from. Generation does not read
	// it: it is recorded in the [Manifest], with the hash of its bytes, so
	// that generated output says what it was produced against. [Write]
	// requires it: output nobody can say what it came from is output nobody
	// can regenerate or check.
	Interface string

	// Require states what Header must say. Nil means [Requirements] for
	// Module, the target swiftgo generates for. A caller that is counting
	// declarations rather than binding them relaxes the target fields:
	// what an interface contains does not depend on being able to call it.
	Require *swiftinterface.Requirements

	// Decls are the declarations to consider, already classified by
	// [swiftinterface.Classify].
	Decls []swiftinterface.Decl

	// Protocols are the protocol declarations the same interface printed.
	// They are not candidates for binding -- a protocol declares no entry
	// point -- but a value of protocol type is lowered from them: whether
	// the protocol is class-constrained, refines another, or has an
	// associated type each decides a different container. An empty
	// Protocols admits no existential at all, which is the safe reading of
	// "the protocols were not read".
	Protocols []swiftinterface.Protocol

	// Typealiases is the interface's alias table, as
	// [swiftinterface.File.Typealiases] records it. A member's signature
	// may be printed in either spelling and only one of them mangles: an
	// empty table resolves nothing, which refuses such a member rather
	// than naming a symbol that does not exist.
	Typealiases map[string]string

	// Probe resolves a candidate symbol. A nil error means the symbol is
	// present in the image; any error refuses the declaration. Use
	// [ProbeImage] for the ordinary case.
	Probe func(symbol string) error

	// SwiftFlags are the swiftc flags the generated differential test needs
	// to compile a program importing Module: -I, -L and -l for a local
	// library, and nothing at all for an SDK framework.
	SwiftFlags []string

	// SwiftEnv are extra environment entries that program needs to run,
	// such as DYLD_LIBRARY_PATH for a library outside the standard paths.
	SwiftEnv []string

	// SwiftImports are the modules that program imports, when they are not
	// Module. A module marked as an implementation detail of another cannot
	// be imported by name; see [Config.Imports].
	SwiftImports []string

	// SwiftReceiverFactories maps a receiver type to a Swift expression used
	// only to construct its differential oracle value. It supports bound,
	// non-throwing, zero-argument receivers whose initializer a Swift client
	// cannot name. The expression must produce the same state as that
	// initializer. Native binding calls are unchanged; a passing comparison
	// does not independently witness the initializer or the factory.
	SwiftReceiverFactories map[string]string

	// Imports are the interfaces read for their public nominal kinds, so
	// that an extension of a type another module owns can bind. They are
	// consumed before a Generator exists -- classify reads them to build
	// Decls -- so they are carried here only to be recorded, and the
	// manifest is the reason this field exists. A generation that used them
	// and does not name them is a generation nobody can reproduce.
	//
	// Digests are not set by the caller; [Generator.Write] reads each file.
	Imports []Import

	// SelectionFile and SubstitutionsFile are where Selection and
	// Substitutions were read from. The parsed values above are what the
	// generation used; these are what a regeneration passes on the command
	// line, and recording them by content is what makes the replay honest.
	SelectionFile     string
	SubstitutionsFile string
	VerifySamplesFile string

	Selection *Selection

	// Substitutions are the generic declarations to bind and the concrete
	// types to bind each one's type parameters to. It is empty by default,
	// and an empty Substitutions admits no generic declaration at all: an
	// interface has no call site, so nothing in it says which types a
	// generic declaration should be instantiated at, and choosing on the
	// caller's behalf would widen the admitted set to every generic
	// function in every module this is ever pointed at. A name that matches
	// no declaration is an error from [Generator.Generate] rather than a
	// substitution silently dropped.
	Substitutions []Substitution

	// VerifySamples replaces the generic differential rows for declarations
	// whose documented input domain excludes every generic sample. The input
	// is explicit and provenance-carrying: an accepted binding cannot choose
	// the values that grade it inside the generated test.
	VerifySamples *VerifySamples

	// AsyncFuncs names the async declarations this generator may bind. It
	// is empty by default, and an empty AsyncFuncs admits no async
	// declaration at all.
	//
	// The opt-in is the admission, not a filter over one. The classifier
	// still gives every async declaration [swiftinterface.VerdictAsync], so
	// nothing in the SDK-wide accounting moves and no framework starts
	// emitting async bindings because a slice landed. A name listed here
	// is still refused, by name, unless its shape is one A1 measured; see
	// [Generator.bindAsync]. A name that matches no async declaration
	// simply binds nothing, the same way a receiver selection that matches
	// nothing does.
	AsyncFuncs []string

	// NonFinalThrowingMethods names the declaration identities of synchronous
	// non-final class methods whose dispatch thunks have been qualified. It is
	// empty by default. A class method is not admitted merely because it is
	// throwing: the exported thunk is a separate call boundary from its body.
	//
	// Each identity still passes the ordinary receiver checks and its thunk
	// symbol must resolve. This is deliberately an identity list rather than a
	// class or method-name switch: an overload, a final class, an async member,
	// or another module's similarly named member has no admission here.
	NonFinalThrowingMethods []string

	// FailableInitializers names the declaration identities of failable
	// initializers whose ABI and lifetime contract have been measured. It is
	// empty by default: failable initializers remain refused unless explicitly
	// admitted here.
	//
	// This is an identity list (e.g. "Foundation.URL.init?(string: Swift.String)"):
	// an overload, a generic initializer, or another module's similarly named
	// type has no admission here.
	//
	// An entry naming no initializer of the interface is an error, the
	// position [Generator.Substitutions] takes and deliberately not the one
	// [Generator.AsyncFuncs] takes. The list is surgical, one exact identity
	// per measured initializer, so an unmatched entry is a typo and never a
	// deliberate no-op. An initializer that exists but fails the measured
	// contract is a different answer: it is refused by name in the ledger.
	FailableInitializers []string

	// VoidFuncs names non-throwing top-level Void declarations whose caller
	// supplies an explicit lifecycle witness. It is empty by default, so a
	// bare successful call remains insufficient evidence for admission.
	VoidFuncs []string

	// IteratorTypes names concrete IteratorProtocol structs whose next witness
	// has been qualified. It is empty by default: conforming, mutating structs
	// remain refused unless this exact witness route is requested.
	IteratorTypes []string

	// ConformingReceivers names the resilient structs whose conformance
	// list this generator may look past when building a receiver wrapper.
	// It is empty by default, and an empty ConformingReceivers admits none,
	// so a struct that conforms to anything keeps the "receiver parent has
	// inheritance or conformance" refusal it has always had.
	//
	// The blanket refusal was conservative rather than measured, and it is
	// what stood between this package and every interesting Foundation
	// type: Foundation.URL conforms to Equatable, Sendable and Hashable and
	// is otherwise an ordinary resilient struct. What a conformance changes
	// is measured in TestV1ConformanceDoesNotMoveTheSymbols — it changes
	// neither the metadata accessor, nor the value witness Size, Stride and
	// alignment, nor the initializer and getter symbols, all of which is
	// what a receiver wrapper depends on — and this field is the admission
	// of that measurement, by name and no wider.
	//
	// It is an admission and not a filter: a name listed here is still
	// refused for every other reason, and a name that matches nothing binds
	// nothing. Nothing in the SDK-wide accounting moves on account of it.
	ConformingReceivers []string

	// ReceiverInitializers picks, per receiver type name, the argument
	// labels of the one initializer a wrapper is built from, for a type
	// that declares more than one.
	//
	// A receiver wrapper owns Swift-initialized storage, so it needs an
	// initializer; a type declaring several offers no basis for choosing,
	// and choosing arbitrarily is the wrong-answer failure rather than the
	// loud one, so a type with several has always been refused as
	// "initializer is ambiguous or unsupported". This names one instead.
	// It selects among the initializers the classifier already admits; it
	// admits nothing the classifier refused.
	//
	// Foundation.URL declares seven, of which init(fileURLWithPath:) is the
	// one that builds a URL from a path.
	ReceiverInitializers map[string][]string

	skipSoleMetrics bool
	measureOnly     bool
	// valueChainsOff is the sole-cause counterfactual for the value chain:
	// with it set the generator admits no chain at all, which is what it did
	// before admission was by shape. It exists for the tests that measure
	// what the chain moves and for nothing else.
	valueChainsOff bool
	// valueChains is [Generator.valueChain]'s answer for every nominal that
	// has a member written in its body, computed on first use.
	valueChains map[string]bool
	// dataBinding caches [Generator.foundationDataBinding]'s answer, which
	// walks every declaration and which the result-direction admission in
	// [Generator.foundationDataResult] asks about once per candidate
	// property. dataBindingDone distinguishes "not asked yet" from
	// "asked, and the answer was no".
	dataBinding     *ReceiverBinding
	dataBindingDone bool
	// selectedReceivers are the receiver wrappers a [Selection] planned,
	// which are the only wrappers its package declares. Generate sets it
	// before any binding is admitted; receiverBindings answers it.
	selectedReceivers []ReceiverBinding
	// valueChainStructParams is [Generator.valueChainStructParam]'s answer
	// per nominal, the empty string for a refusal, computed on first use.
	valueChainStructParams map[string]string
	// initlessGroups holds, per nominal, the struct receiver group that
	// formed but built no receiver because the type declares no direct
	// initializer. receiverBindings fills it; ownedValueProperties reads
	// it for a type a call hands back as an owned value.
	initlessGroups map[string]*receiverGroup
	// optionFactories is [Generator.ownedOptionFactories]'s answer per
	// option type, computed on first use.
	optionFactories map[string][]optionFactory
	// unwrappedGroups holds every group that formed and built no
	// receiver, init-less or not, so a refusal on a member of an owned
	// value can say which of the two it is.
	unwrappedGroups map[string]*receiverGroup
	// declined holds, per member a receiver group was offered and did not
	// carry, the check that turned it down. receiverBindings fills it; the
	// refusal path reads it where it would otherwise report a default.
	declined             map[*swiftinterface.Decl]string
	measureClassDispatch classDispatchSole
	measureClassReceiver bool
	// measureReceiverPropertyType lifts only receiverRefusalKind's
	// Swift.Int result restriction. It is a counterfactual instrument: the
	// receiver has already failed construction before that function is
	// called, so this switch can expose the next named blocker but cannot by
	// itself make a binding.
	measureReceiverPropertyType bool
	// measureReceiverlessScalarProperty is the Slice D sole counterfactual:
	// it admits a scalar property when the getter symbol resolves and the parent
	// is value-chain reachable, even though no constructible receiver was built.
	measureReceiverlessScalarProperty bool
	// measureStoredLetAsSettable restores the former, incorrect inference that
	// an empty accessor block gives every stored property a setter. It exists
	// only to measure the decision-site effect of the IsLet distinction.
	measureStoredLetAsSettable bool
	// propertyBindingVisit observes declarations that reach accessor
	// derivation. Tests use it to state the population at that decision site;
	// it must not influence the result.
	propertyBindingVisit func(*swiftinterface.Decl)
}

type classDispatchSole uint8

const (
	classDispatchNone classDispatchSole = iota
	classDispatchMethod
	classDispatchProperty
	classDispatchSubscript
)

// conformingReceiverAdmitted reports whether name is one of the types whose
// conformance list this generator may look past.
func (g *Generator) conformingReceiverAdmitted(name string) bool {
	for _, n := range g.ConformingReceivers {
		if n == name {
			return true
		}
	}
	return false
}

func (g *Generator) iteratorAdmitted(name string) bool {
	for _, n := range g.IteratorTypes {
		if n == name {
			return true
		}
	}
	return false
}

func (g *Generator) iteratorBindings(receivers []ReceiverBinding) ([]IteratorBinding, error) {
	if len(g.IteratorTypes) == 0 {
		return nil, nil
	}
	byName := make(map[string]ReceiverBinding, len(receivers))
	for _, receiver := range receivers {
		byName[receiver.TypeName] = receiver
	}
	seen := make(map[string]bool, len(g.IteratorTypes))
	out := make([]IteratorBinding, 0, len(g.IteratorTypes))
	for _, name := range g.IteratorTypes {
		if seen[name] {
			return nil, fmt.Errorf("iterator %s: duplicate admission", name)
		}
		seen[name] = true
		receiver, ok := byName[name]
		if !ok || receiver.IsClass || !receiver.iterator {
			return nil, fmt.Errorf("iterator %s: constructible receiver is unavailable", name)
		}
		element, ok := g.Typealiases[g.Module+"."+name+".Element"]
		if !ok || element == "" {
			return nil, fmt.Errorf("iterator %s: Element typealias is unavailable", name)
		}
		wantResult := element + "?"
		found := 0
		for i := range g.Decls {
			d := &g.Decls[i]
			if d.Scope == swiftinterface.ScopeType && d.ParentType == name && d.ParentKind == swiftinterface.KindStruct && d.Kind == swiftinterface.KindFunc && d.Name == "next" && !d.IsStatic && !d.IsAsync && !d.IsThrows && !d.ParentGeneric && len(d.GenericParams) == 0 && !d.GenericParamsUnread && len(d.Params) == 0 && d.IsMutating && len(d.Results) == 1 && d.Results[0] == wantResult {
				found++
			}
		}
		if found != 1 {
			return nil, fmt.Errorf("iterator %s: want one mutating next() -> %s, found %d", name, wantResult, found)
		}
		out = append(out, IteratorBinding{Receiver: name, Element: element})
	}
	return out, nil
}

// valueChain reports whether typeName names a resilient struct of this
// module: a non-frozen, non-generic struct with a member written in its own
// body. That shape is the value chain, and admission is by shape alone. The
// comparison is on the bare nominal name, which is what the interface prints
// on a member's parent, so a nested type is its dotted name.
//
// Admission was an opt-in name list from K2 until the same three facts were
// measured on a second framework. K2 measured them on CryptoKit's hashers;
// docs/specs/value-chain-by-shape-2026-09-02.md measures them on
// Foundation.URL, which shares nothing with a hasher but the shape: the self
// register carries the address of the caller's storage, a same-module
// resilient struct comes back through the indirect-result register into
// storage sized from its own value witness table, and a member written in a
// conforming struct's body keeps its direct symbol. None of the three is a
// fact about a particular type, so a list of names recorded where the author
// had looked rather than what the convention is. What the chain refuses is
// unchanged, and still by shape: see [Generator.valueChainMethodBinding].
//
// The answer is computed once from Decls, so Decls must not change between
// calls on one Generator; [Generator.Generate] starts afresh.
func (g *Generator) valueChain(typeName string) bool {
	if g.valueChainsOff || typeName == "" {
		return false
	}
	if g.valueChains == nil {
		g.valueChains = map[string]bool{}
		for i := range g.Decls {
			d := &g.Decls[i]
			if d.Scope != swiftinterface.ScopeType || d.ScopeName != d.ParentType {
				continue
			}
			if _, seen := g.valueChains[d.ParentType]; seen {
				continue
			}
			g.valueChains[d.ParentType] = d.ParentKind == swiftinterface.KindStruct && !d.ParentFrozen && !d.ParentGeneric
		}
	}
	return g.valueChains[typeName]
}

// valueChainType reports whether typeName is a value-chain receiver or an
// owned result one of those receivers returns. The latter is part of the same
// admission: a finalize call cannot be emitted without the result's metadata
// and static shape facts, but parsing an unrelated nested nominal is not
// permission to build a receiver for it.
func (g *Generator) valueChainType(typeName string) bool {
	if g.valueChain(typeName) {
		return true
	}
	for i := range g.Decls {
		d := &g.Decls[i]
		if d.Scope != swiftinterface.ScopeType || !g.valueChain(d.ParentType) {
			continue
		}
		for _, result := range d.Results {
			name := strings.TrimPrefix(g.resolveAlias(result), g.Module+".")
			if name == typeName {
				return true
			}
		}
	}
	return false
}

type Selection struct {
	Module    string              `json:"module"`
	Receivers []ReceiverSelection `json:"receivers"`
}

type ReceiverSelection struct {
	Kind         swiftinterface.DeclKind `json:"kind"`
	Name         string                  `json:"name"`
	Initializers []Signature             `json:"initializers"`
	Members      []MemberSelection       `json:"members"`
}

type Signature struct {
	Labels []string `json:"labels"`
	Params []string `json:"params"`
}

type MemberSelection struct {
	Kind swiftinterface.DeclKind `json:"kind"`
	Name string                  `json:"name"`
}

// A Binding is one declaration the generator emitted a call for.
type Binding struct {
	bookmarkWrite          bool
	bookmarkRead           bool
	bookmarkResourceValues bool
	// equalityReceiver supplies independent constructor samples for both operands.
	equalityReceiver *ReceiverBinding
	// GoName is the exported Go function name.
	GoName string
	// SwiftName is the declaration's base name.
	SwiftName string
	// SwiftReceiver is the module-qualified type a member is a static
	// member of, empty for a top-level function. It is what the
	// differential's Swift side writes before the name: a static property
	// is spelled CoreAIRuntime.AIModel.deviceArchitectureName and not as a
	// call.
	SwiftReceiver string
	// SelfMetatype records that the call places type metadata in the self
	// register, and that Metadata[0] is the acquisition producing it. Only
	// a static member sets it.
	SelfMetatype bool
	// StaticMethod records that the binding is a static method rather than
	// a static property's getter: it takes arguments, and the generated
	// test spells it as a call on the type.
	StaticMethod bool
	// Symbol is the mangled symbol, which resolved at generation time.
	Symbol string
	// Params are the Go parameter types in order.
	Params []string
	// Labels are the Swift argument labels, parallel to Params. An empty
	// string is the wildcard label.
	Labels []string
	// mapRows are the differential's argument rows from a map_rows verify
	// sample, replacing the generic schedule. See attachMapSamples.
	mapRows [][]map[string]string
	// InOut marks the parameters the callee writes through, parallel to
	// Params. An inout parameter's Go type is a pointer to the pointee's Go
	// type, and the generated binding copies the value into pinned storage,
	// hands the callee that storage's address, and copies it back once
	// after the call.
	InOut []bool
	// Throws is the declaration's own untyped throws effect. A throwing
	// binding's plan zeroes and reads x21, and the generated function turns
	// a non-zero one into its error return after releasing the box exactly
	// once.
	Throws bool
	// Result is the Go result type. It is empty only when the declaration
	// returns Void AND the call has something else to compare against
	// Swift: whether a throwing call threw, or what an inout call wrote
	// back. A Void non-throwing call with no inout parameter is refused,
	// because its only evidence would be that it did not crash.
	Result string
	// ParamShapes and ResultShape are the ABI shapes of the parameters and
	// the result; they drive placement, packing and rendering.
	ParamShapes []shape
	ResultShape shape
	// ValueResult names a resilient struct returned through x8. OwnedValue
	// supplies the metadata used to size and destroy its storage at run time.
	ValueResult   string
	ValueResultGo string
	// OptionalValue uses metadata-backed Optional storage for an owned result.
	OptionalValue bool
	OwnedValue    OwnedValue
	// Plan is the call plan the generated function executes: where every
	// argument goes, where the result comes back, and how self is assigned.
	Plan swiftcall.Plan
	// Substitution is the concrete type bound to each of the declaration's
	// type parameters, in order. It is empty for a non-generic binding. A
	// binding that has one carries trailing words, described by Hidden: one
	// metadata pointer per entry here, and one witness table per conformance
	// requirement after them.
	Substitution []string
	// Metatypes are the substituted type spellings of the formal parameters,
	// in declaration order, when every parameter is spelled P.Type. A
	// metatype argument carries no Go value: its runtime value is the type's
	// metadata pointer, so Params and ParamShapes are empty and the
	// argument words are described by Hidden.
	Metatypes []string
	// Metadata is every type-metadata acquisition this binding needs, in
	// dependency order: md(T1cxBox<Swift.Int>) is the answer T1cxBox's
	// accessor gives when handed md(Swift.Int), so md(Swift.Int) comes
	// first.
	Metadata []MetadataBinding
	// Witnesses is every conformance the call carries a witness table for,
	// in the canonical requirement order the interface prints.
	Witnesses []WitnessBinding
	// Hidden says what each word of Plan.Hidden carries and where its value
	// comes from. Its length is Plan.Hidden's.
	Hidden []HiddenWord
	// Constructors is how the differential builds each argument, parallel to
	// ParamShapes. A zero entry is a value written as a literal; a populated
	// one is a resilient struct, which exists only as storage its wrapper's
	// constructor produces. It is empty for a non-generic binding.
	Constructors []Constructor
	// GenericValue is the generated managed-value wrapper for an opted-in
	// generic substitution. Its pointer is the indirect argument a generic
	// callee reads, and GenericValueMetadata identifies its runtime type.
	GenericValue         string
	GenericValueType     string
	GenericValueMetadata int
	// GenericResult says the callee initializes a GenericValue through x8.
	GenericResult bool
	// Producers is how a value of protocol type is obtained, parallel to
	// ParamShapes: for an existential parameter, every declaration of this
	// module that returns a container of that protocol. It is nil for every
	// other parameter.
	Producers [][]ExistentialProducer
	// Async marks a binding of an async declaration. Its call is not the
	// synchronous one with a suspension added: the task context travels in
	// x22, the caller allocates the callee's frame at a size read from the
	// callee's own async function pointer, and a throwing async callee
	// returns its error in x20 rather than x21. Plan is unused for such a
	// binding and AsyncPlan describes the call instead.
	Async bool
	// AsyncPlan is the async call shape. It is the zero value for a
	// synchronous binding.
	AsyncPlan swiftcall.AsyncPlan
	// AsyncPointer is the symbol of the callee's async function pointer:
	// the declaration's own symbol with Tu appended. Both symbols are
	// resolved, because they are used for different things -- the call
	// branches to the direct entry and the frame size is read from this
	// one -- and a binding that resolved only the first would have to
	// hardcode the second.
	AsyncPointer string
	// AsyncMainActor is whether the callee is isolated to the MAIN actor.
	//
	// It changes nothing about the call — the hop is emitted in the
	// callee's prologue and the caller passes nothing extra — and
	// everything about the PROCESS. The main actor's executor is
	// libdispatch's main queue, which runs only while the main thread
	// drains it, so a call to one in a process that does not never
	// resumes. It is recorded here so the generated test main can drain
	// it, and so a reader can see which bindings carry that requirement.
	AsyncMainActor bool
	// AsyncSelf records that the callee takes a receiver in x20 at entry.
	// It is set only for an async member of a final class; a static member
	// of a struct takes no self register at all.
	AsyncSelf bool
	// AsyncStatic records that the binding is a static member called
	// without a receiver value. It is what makes the differential's Swift
	// side write the type before the name.
	AsyncStatic bool
	// AsyncReceiver is the Go type name of the wrapper an indirect async
	// result is delivered as, empty for a result that comes back in a
	// register. The wrapper owns the buffer the callee wrote, which this
	// package allocated from the result type's own value witness Size.
	AsyncReceiver string
	// AsyncWitnessGo and AsyncWitnessSwift are the properties a
	// differential row compares for an indirect result: a resilient struct
	// has no printed form the two sides could compare and no layout Go is
	// entitled to decode, so both sides read every property this package
	// bound on it.
	AsyncWitnessGo    []string
	AsyncWitnessSwift []string
}

// An ExistentialProducer is a declaration that returns a value of one protocol
// type.
//
// A container is a value only Swift can build: it holds the payload's metadata
// and its witness table, and nothing on the Go side has a payload to put in it.
// So a binding that takes one is admitted only when this module also declares
// something that returns one. Without that there is no way to obtain the
// argument, and no way to compare the call against Swift either.
type ExistentialProducer struct {
	// Protocol is the module-qualified protocol whose container it returns.
	Protocol string
	// SwiftName is the declaration's base name, which the differential's
	// Swift side calls.
	SwiftName string
	// GoName is the generated binding's name, which its Go side calls.
	GoName string
}

// ReceiverBinding describes one owning wrapper for a Swift class or struct. The
// wrapper owns Swift-initialized storage; callers never receive a borrowed
// pointer whose alignment or destruction they would have to guess.
type ReceiverBinding struct {
	// directSelfWords is a compiler-qualified nonmutating self convention.
	// Zero retains the ordinary pointer receiver convention.
	directSelfWords  int
	qualifiedMembers map[string][]string
	// init and arm name the constructor this view of the binding measures,
	// and distinguish its generated names. Both are zero for the view that
	// measures the first constructor. See [ReceiverBinding.withInitializer].
	init           *InitializerBinding
	arm            string
	foundationData bool
	iterator       bool
	TypeName       string
	GoName         string
	InitIdentity   string
	Metadata       string
	Initializer    string
	InitParams     []string
	InitLabels     []string
	// InitCallerDestroys is the primary initializer's CallerDestroys.
	InitCallerDestroys []bool
	Initializers       []InitializerBinding
	// InitThrows is whether the primary initializer is declared throws,
	// in which case the generated differential draws its arguments from
	// the throwing sample schedule and renders every row through
	// Swift's own do/catch.
	InitThrows bool
	Kind       swiftmangle.Nominal
	IsClass    bool
	// Methods are the wrapper's methods, ordered by GoName. A type's own
	// body and any extension of it that resolved contribute to one list:
	// for a receiver of the module's own type the two mangle alike, and
	// which one a member was written in is recorded on the method rather
	// than kept as a second list.
	Methods    []MethodBinding
	Properties []PropertyBinding
	Subscripts []SubscriptBinding
	// MetadataPlan is the plan for the metatype accessor call.
	MetadataPlan swiftcall.Plan
	// InitPlan is the plan for the initializer call.
	InitPlan swiftcall.Plan
}

// An InitializerBinding is one constructor emitted on *Handle for an owning wrapper.
type InitializerBinding struct {
	templateVariables        bool
	searchPath               bool
	fileSystemRepresentation bool
	templateArrayShape       shape
	bookmarkResolution       bool
	// nonnegative names count parameters whose Swift domain excludes negatives.
	nonnegative  []int
	GoName       string
	PlanName     string
	InitIdentity string
	Symbol       string
	Params       []string
	Labels       []string
	Plan         swiftcall.Plan
	// Throws is whether the initializer is declared throws. The
	// constructor then reads x21 after the call: a non-zero box is
	// released once and returned as the error, the storage is discarded
	// without running a witness on it, and nothing is read out of the
	// result registers or the buffer.
	Throws bool
	// CallerDestroys records, per parameter, whether the argument is still
	// the caller's to destroy after the call. A plain initializer
	// parameter is consumed by the callee; a __shared or borrowing one is
	// borrowed, so the caller releases it. Read from the interface's
	// ownership modifier (see ownership.go), never from the type or the
	// framework.
	CallerDestroys []bool
	// Failable is whether the initializer was declared with init?,
	// returning an Optional rather than the direct instance. A failable
	// initializer returns (*Receiver, nil) for .some and (nil, nil) for .none.
	Failable bool
}

// initializers returns the constructors the wrapper emits. A binding the
// generator produced carries them in Initializers. One built by hand from the
// single-initializer fields is given the one constructor those fields
// describe, under the plan name the generator gives a type with one
// initializer, so that the plan, the symbol table and the constructor body
// name the same variable.
func (r ReceiverBinding) initializers() []InitializerBinding {
	if len(r.Initializers) > 0 {
		return r.Initializers
	}
	return []InitializerBinding{{
		GoName:   "New" + r.GoName,
		PlanName: r.GoName + "Init",
		Symbol:   r.Initializer,
		Params:   r.InitParams,
		Labels:   r.InitLabels,
		Plan:     r.InitPlan,

		CallerDestroys: r.InitCallerDestroys,
	}}
}

// differentialInitializer is the constructor the generated differential builds
// this receiver with. It is the first initializer unless [ReceiverBinding.withInitializer]
// named another, and it is the one InitParams and InitLabels describe.
//
// Which initializer is first is alphabetical order on the Go name
// (see the sort in receiverBinding), which is not a statement about the type:
// Foundation.URL sorts NewURLWithFileURLWithPath ahead of NewURLWithString
// because F precedes S, so a differential that only ever builds the first
// compares every URL against a file URL. That is why the constructor is named
// here rather than assumed at each emitter.
func (r ReceiverBinding) differentialInitializer() InitializerBinding {
	if r.init != nil {
		return *r.init
	}
	return r.initializers()[0]
}

// primaryConstructor is the Go name of the constructor the generated tests
// build a receiver with. A type with several initializers names each after its
// labels, so there is no New followed by the type name to fall back on; a test
// that spelled that anyway did not compile.
func (r ReceiverBinding) primaryConstructor() string {
	return r.differentialInitializer().GoName
}

// withInitializer returns the binding as the differential sees it when it
// builds the receiver with init rather than with the first constructor. Only
// the fields describing the constructor under measurement change: the wrapper
// still emits every initializer, and its Go type is unchanged, so this is a
// second view of one binding and not a second binding.
//
// arm distinguishes one view's generated names from another's. It is empty for
// the constructor the differential would have used anyway, so a receiver
// measured through one constructor emits exactly the names it emitted before
// there were arms.
func (r ReceiverBinding) withInitializer(init InitializerBinding, arm string) ReceiverBinding {
	r.init = &init
	r.arm = arm
	r.InitIdentity = init.InitIdentity
	r.Initializer = init.Symbol
	r.InitParams = init.Params
	r.InitLabels = init.Labels
	r.InitThrows = init.Throws
	r.InitCallerDestroys = init.CallerDestroys
	r.InitPlan = init.Plan
	return r
}

// differentialArms is the receiver once per constructor the differential
// builds it with.
//
// A type's initializers are separate bindings that reach separate values, and
// binding one of them says nothing about the others: before there were arms,
// six of Foundation.URL's seven constructors were emitted into the package and
// then called by no differential case at all. They also decide what the
// receiver's members can answer -- a URL built with fileURLWithPath has scheme
// "file" and no host whatever path it is given -- so a member read through one
// constructor is not the same measurement as the same member read through
// another.
//
// The first arm is the receiver unchanged, so a type with one initializer
// emits exactly what it emitted before there were arms.
func differentialArms(r ReceiverBinding) []ReceiverBinding {
	inits := r.initializers()
	// Bookmark resolution requires a filesystem fixture and mutable stale output;
	// its native oracle lives in TestURLBookmarkResolution.
	inits = slices.DeleteFunc(append([]InitializerBinding(nil), inits...), func(in InitializerBinding) bool { return in.bookmarkResolution })
	if len(inits) == 0 {
		return nil
	}
	if r.differentialInitializer().bookmarkResolution {
		r = r.withInitializer(inits[0], r.GoName)
	}
	if len(inits) < 2 {
		return []ReceiverBinding{r}
	}
	arms := make([]ReceiverBinding, 0, len(inits))
	arms = append(arms, r)
	for _, init := range inits[1:] {
		if init.InitIdentity == aliasResolutionIdentity {
			continue
		}
		arms = append(arms, r.withInitializer(init, armName(r, init)))
	}
	return arms
}

// armName distinguishes one arm's generated names from another's. It is what
// the constructor's Go name adds to "New" and the receiver's own name, which
// is how the generator already told two constructors apart:
// NewURLWithString on receiver URL gives "WithString".
func armName(r ReceiverBinding, init InitializerBinding) string {
	if suffix := strings.TrimPrefix(init.GoName, "New"+r.GoName); suffix != init.GoName {
		return suffix
	}
	return init.GoName
}

// verifyPrefix is what the differential's Go helpers for this receiver are
// named. An arm that builds the receiver with a different constructor adds
// that constructor to the name, because one receiver then has one helper per
// member per arm.
func (r ReceiverBinding) verifyPrefix() string {
	return "swiftVerify" + r.GoName + r.arm
}

// caseName is how a differential case over this receiver names one member.
// Two arms read the same member through different constructors, so the arm is
// part of the name: a reader given two rows called URL.scheme cannot tell
// which value each was measuring.
func (r ReceiverBinding) caseName(member string) string {
	if r.arm == "" {
		return r.TypeName + "." + member
	}
	return r.TypeName + "[" + r.arm + "]." + member
}

// A MethodBinding is one method emitted on a receiver wrapper.
type MethodBinding struct {
	bookmarkCreation   bool
	appendingPath      bool
	appendingComponent bool
	appendScalar       bool
	appendComponents   bool
	// URLResourceKeys selects the qualified Foundation Set argument route.
	URLResourceKeys bool
	// URLResourceKey selects the qualified Foundation single-key argument
	// route, where one bare Foundation.URLResourceKey travels as one word
	// rather than as a Set of them.
	URLResourceKey bool
	// URLComponentsURL selects the qualified URLComponents.url(relativeTo:) route.
	URLComponentsURL bool
	// formatURLRows are the URL strings a URL.FormatStyle.format(_:) row
	// formats; see [Generator.formatStyleURLParam]. Empty for every other
	// method.
	formatURLRows []string
	// builderURLRows are the URL strings a row of one of URL.FormatStyle's
	// component builders formats its answer on; see
	// [Generator.formatStyleBuilderBinding]. Empty for every other method.
	builderURLRows []string
	// GoName is the Go method name. It is unique within the receiver, which
	// SwiftName is not: an overload set is one Swift name and several
	// signatures, and Go has no overloading to spend on it. See
	// [receiverMethodGoNames] for how the two are held apart.
	GoName string
	// SwiftName is the declaration's base name, which the differential's
	// Swift side calls.
	SwiftName string
	// Symbol is the mangled symbol, which resolved at generation time.
	Symbol string
	// Params are the Go parameter types in order, and Labels the Swift
	// argument labels parallel to them. The labels are what an overload set
	// differs in, so they are what the Swift call in the differential must
	// write.
	Params []string
	Labels []string
	// ParamShapes records the ABI shape of each parameter. Receiver methods
	// use it for parameters whose Go spelling alone does not describe their
	// calling convention, such as an escaping callback.
	ParamShapes []shape
	// Result is the Go result type. It is empty for a mutating method,
	// whose declaration answers Void and whose whole effect is what it
	// wrote through the self register.
	Result string
	// Mutating records that the callee STORES through the self register.
	// The wrapper's own buffer is the storage it stores into, so nothing
	// is copied back; the field is here because a reader of a plan cannot
	// tell the two apart — a resilient struct's non-mutating method is
	// called with the same address in the same register.
	Mutating bool
	// Throws records that the callee's convention carries an error box in
	// x21. The self register and the error register are one call: the
	// aex fixture measured a method that reads self AND throws
	// conditionally, so a binding that delivers the receiver in x20 while
	// zeroing and reading x21 is what the plan below describes. Void
	// throwing methods are not admitted here, because a Void method's
	// only answer is whether it threw and the receiver path compares
	// values.
	Throws bool
	// HashInto marks a bound hash(into: inout Swift.Hasher). The Go method
	// takes no parameters and answers the finalized Int: the Hasher is
	// storage the method allocates, initializes with Hasher.init(), lends
	// to the callee through the inout address in x0, and consumes with
	// Hasher.finalize(). See hasher.go. Params and Labels are empty; Plan
	// is the callee's own call, and the two stdlib calls have package-wide
	// plans.
	HashInto bool
	// ValueResult and ValueResultGo name the resilient struct this method
	// answers by value, empty when it answers Void or a scalar. The call
	// writes it through the indirect-result register into storage the
	// generated method allocates, and OwnedValue is how that storage is
	// sized.
	ValueResult   string
	ValueResultGo string
	OwnedValue    OwnedValue
	// FromExtension records that the declaration was written in an
	// extension of the receiver's type rather than in its body. It changes
	// nothing about the call; it is retained because the ledger and the
	// refusal reasons distinguish the two.
	FromExtension bool
	// ManglingModule is the module the method's symbol names, which is the
	// declaring module unless @_originallyDefinedIn moved it. It is kept
	// beside the symbol so that a wrong module is a readable fact rather
	// than something only a demangler can recover.
	ManglingModule string
	// Plan is the call plan the generated method executes.
	Plan swiftcall.Plan
	// Async marks a method of an async declaration. Its receiver travels
	// in x20 at ENTRY, which is the register a throwing async callee's
	// error comes back in on RESUME; they are different phases of one
	// call. Plan is unused for such a method and AsyncPlan describes the
	// call instead.
	Async bool
	// AsyncPlan is the async call shape, and AsyncPointer the symbol of
	// the callee's async function pointer: the method's own symbol with Tu
	// appended, which is where the frame size comes from.
	AsyncPlan    swiftcall.AsyncPlan
	AsyncPointer string
}

type PropertyBinding struct {
	// ImportedRawType is the measured NSString-backed imported payload.
	ImportedRawType string
	// queryItems is the qualified Foundation Optional<Array<URLQueryItem>> route.
	queryItems bool
	// urlParseStrategy is URL.FormatStyle.parseStrategy, whose answer
	// carries parse(_:) and is compared through it.
	urlParseStrategy bool
	// resourceTagNames is the qualified Foundation Optional<Array<String>> route.
	resourceTagNames bool
	// resourceDateSetter is the consuming Optional<Date> URLResourceValues route.
	resourceDateSetter bool
	// Identity is the declaration identity recorded in conformance output.
	// It lets an explicit verification policy name one property without
	// applying to every property of the same receiver.
	Identity string
	Name     string
	GoName   string
	Getter   string
	Setter   string
	Type     string
	// SwiftType is the property's type as the interface spelled it. Type
	// is the Go lowering; where that lowering is a generated value type
	// named after a declaration of the module (a frozen no-payload enum
	// or its optional), the emitter reads the shape back from this
	// spelling rather than from a fixed table of Go names.
	SwiftType string
	HasSetter bool
	// IsComputed records that the declaration printed an accessor block,
	// which is how a .swiftinterface spells a property whose value is
	// produced by code rather than read from storage. A stored property
	// prints no block at all -- measured on the fixture, where `var a:
	// Swift.Int` carries `Accessors=[]` and the computed `var v: Swift.Int {
	// get set }` carries `[get set]`.
	//
	// The distinction is not cosmetic: setting a stored property and reading
	// it back returns what was written, while a computed one returns
	// whatever its getter computes. A test that asserts a value round-trips
	// is true of the first and false of the second, so anything choosing
	// between those assertions needs this fact.
	IsComputed bool
	// ValueResult and ValueResultGo name the struct this property answers
	// by value, empty when it answers a scalar or a String. OwnedValue is
	// how the storage the generated method allocates for the answer is
	// sized. Type is then "*" + ValueResultGo, and there is never a
	// setter: see [Generator.ownedValuePropertyBinding].
	ValueResult   string
	ValueResultGo string
	OwnedValue    OwnedValue
	// DirectResultWords is how many integer result registers carry the
	// answered value. Zero means the getter writes the answer through the
	// indirect-result register, which is what a resilient answer does;
	// a positive count means the answer comes back directly in that many
	// words and the generated method stores them into storage it sized
	// from the answer's own value witness table. Only a shape measured by
	// name sets it: see [Generator.foundationDataResult].
	DirectResultWords int
	// OptionalValue records that the getter answers
	// Optional<ValueResult> rather than ValueResult. The buffer still
	// travels through the indirect-result register; .none is tag 1 read
	// by the PAYLOAD type's getEnumTagSinglePayload with one empty case,
	// which is the same read the failable initializer's result takes.
	// See docs/specs/optional-owned-value-result-2026-09-12.md.
	OptionalValue bool
	// GetterPlan is the plan for the getter call.
	GetterPlan swiftcall.Plan
	// SetterPlan is the plan for the setter call; zero when there is none.
	SetterPlan swiftcall.Plan
	// arrayShape is the Array shape a getter typed [Swift.String] answers,
	// zero for every other property. It carries the element's mangled
	// name, which is what the generated Open resolves the Array metadata
	// and the element stride from. See [Generator.propertyArrayShape].
	arrayShape shape
}

// SubscriptBinding is one ordinary getter/setter subscript on a receiver.
type SubscriptBinding struct {
	// boundsCount names the count getter for a zero-based integer subscript.
	boundsCount string
	GoName      string
	Indices     []string
	Getter      string
	Setter      string
	Type        string
	HasSetter   bool
	GetterPlan  swiftcall.Plan
	SetterPlan  swiftcall.Plan
}

// A Refusal is one declaration the generator emitted nothing for.
type Refusal struct {
	Index    int    `json:"index"`
	Identity string `json:"identity"`
	// Name is the declaration's base name, or a placeholder when it has
	// none.
	Name string `json:"name"`
	// Reason says why nothing was emitted.
	Reason string `json:"reason"`
	// ReceiverReasons is the independently evaluated receiver blocker set.
	// Reason remains the first blocker for compatibility with the ledger.
	ReceiverReasons []string `json:"receiver_reasons,omitempty"`
}

// A Result is what [Generator.Generate] produced.
type Result struct {
	// Files maps a file name to its formatted contents.
	Files map[string][]byte
	// Bound lists the emitted bindings, in emission order.
	Bound []Binding
	// Receivers lists generated owning class and struct wrappers.
	Receivers []ReceiverBinding
	// Iterators are the concrete IteratorProtocol witness routes emitted for
	// selected receiver wrappers.
	Iterators []IteratorBinding
	// OwnedValues lists the resilient struct types a call hands back by
	// value, ordered by Go name.
	OwnedValues []OwnedValue
	// Metadata is every distinct type-metadata accessor the bindings call,
	// in first-use order. Two substitutions naming the same type share one.
	Metadata []MetadataBinding
	// Witnesses is every distinct protocol whose descriptor the bindings
	// resolve, in first-use order.
	Witnesses []WitnessBinding
	// ObjC lists the @objc methods bound through a typed Objective-C
	// selector plan, in emission order. They are kept apart from Bound
	// because their call is not SwiftCC: the receiver goes in x0 and the
	// selector in x1, so they have no [swiftcall.Plan] and appear in
	// neither Plans nor AsyncPlans.
	ObjC []ObjCBinding
	// Refused lists every declaration that was considered and declined.
	Refused []Refusal
	// ConformanceSoleRefusal is the count for the one counterfactual this
	// generator can evaluate independently: lifting receiver conformance
	// admission while retaining all downstream receiver construction checks.
	// It is an accounting metric, not an admission.
	ConformanceSoleRefusal int `json:"conformance_sole_refusal"`
	// ResilientResultSoleRefusal is the number newly accepted when only the
	// resilient-result-size refusal is lifted.
	ResilientResultSoleRefusal        int `json:"resilient_result_sole_refusal"`
	ClassMethodSoleRefusal            int `json:"class_method_sole_refusal"`
	ClassPropertySoleRefusal          int `json:"class_property_sole_refusal"`
	ClassSubscriptSoleRefusal         int `json:"class_subscript_sole_refusal"`
	ClassMethodReceiverSoleRefusal    int `json:"class_method_receiver_sole_refusal"`
	ClassPropertyReceiverSoleRefusal  int `json:"class_property_receiver_sole_refusal"`
	ClassSubscriptReceiverSoleRefusal int `json:"class_subscript_receiver_sole_refusal"`
	Accepted                          []AcceptedDeclaration
	// Plans is one call plan per emitted call site, in the order the
	// generated package declares them. Every call in the generated package
	// routes through a plan, so the plans are the complete ABI description
	// of the package; they serialize deterministically.
	Plans []swiftcall.Plan
	// AsyncPlans is one async call plan per emitted async call site, in the
	// same order. An async binding has no [swiftcall.Plan] -- its call is a
	// different ABI, not the synchronous one with a suspension added -- so
	// it is not in Plans, and a reader that walked Plans looking for every
	// call site would miss it. Both lists together are the package's call
	// surface.
	AsyncPlans []swiftcall.AsyncPlan
}

type IteratorBinding struct {
	Receiver string
	Element  string
}

type AcceptedDeclaration struct {
	Index    int    `json:"index"`
	Identity string `json:"identity"`
	// Symbols lists every mangled entry point emitted for the declaration.
	// Keeping it beside the identity makes an accepted-to-accepted symbol
	// change visible to the same element-wise artifact comparison that sees
	// an admission change.
	Symbols []string `json:"symbols"`
}

func acceptedDeclaration(index int, d *swiftinterface.Decl, symbols ...string) AcceptedDeclaration {
	nonempty := symbols[:0]
	for _, symbol := range symbols {
		if symbol != "" {
			nonempty = append(nonempty, symbol)
		}
	}
	return AcceptedDeclaration{Index: index, Identity: declIdentity(d), Symbols: nonempty}
}

type declView struct {
	index int
	decl  swiftinterface.Decl
}

type receiverPlan struct {
	binding  ReceiverBinding
	accepted []int
	failed   []int
}

// ProbeImage returns a probe that resolves candidate symbols against the
// library at path.
func ProbeImage(path string) (func(string) error, error) {
	im, err := swiftcall.Open(path)
	if err != nil {
		return nil, fmt.Errorf("probe image: %w", err)
	}
	return func(symbol string) error {
		_, err := im.Symbol(symbol)
		return err
	}, nil
}

// The target swiftgo implements. The Swift calling convention is measured for
// arm64 only, and the runtime images are looked up as Mach-O, so an interface
// describing anything else is refused rather than bound with the wrong rules.
const (
	targetArchitecture = "arm64"
	targetPlatform     = "macosx"
)

// Requirements are the header facts generation demands of an interface for
// module.
func Requirements(module string) swiftinterface.Requirements {
	return swiftinterface.Requirements{
		Architecture: targetArchitecture,
		Platform:     targetPlatform,
		Module:       module,
	}
}

// RequirementsFor is [Requirements] for an interface whose header names arch.
//
// Only two architectures are spellable and they do not mean the same thing.
// arm64 is what swiftgo generates and what its calling convention was measured
// on. arm64e is admitted because some system modules ship no other slice --
// every CoreAI interface is arm64e-only -- and admitting it is a statement
// about the interface, which describes the same declarations either way, and
// not about the call. What arm64e adds at the call is pointer authentication,
// which nothing in this project signs or authenticates; a generated package
// built from an arm64e interface is an arm64 caller reaching arm64e code, and
// whether that holds is a measurement its gate must make rather than something
// this function certifies.
func RequirementsFor(module, arch string) (swiftinterface.Requirements, error) {
	switch arch {
	case targetArchitecture, "arm64e":
	default:
		return swiftinterface.Requirements{}, fmt.Errorf("architecture %q: swiftgo reads arm64 and arm64e interfaces only", arch)
	}
	return swiftinterface.Requirements{
		Architecture: arch,
		Platform:     targetPlatform,
		Module:       module,
	}, nil
}
