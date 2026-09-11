package swiftgen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/format"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftdispatch"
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
	// initlessGroups holds, per nominal, the struct receiver group that
	// formed but built no receiver because the type declares no direct
	// initializer. receiverBindings fills it; ownedValueProperties reads
	// it for a type a call hands back as an owned value.
	initlessGroups map[string]*receiverGroup
	// unwrappedGroups holds every group that formed and built no
	// receiver, init-less or not, so a refusal on a member of an owned
	// value can say which of the two it is.
	unwrappedGroups      map[string]*receiverGroup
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
	foundationData   bool
	iterator         bool
	TypeName         string
	GoName           string
	InitIdentity     string
	Metadata         string
	Initializer      string
	InitParams       []string
	InitLabels       []string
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

// primaryConstructor is the Go name of the constructor the generated tests
// build a receiver with: the first of its initializers, which is the one
// InitParams and InitLabels describe. A type with several initializers
// names each after its labels, so there is no New followed by the type
// name to fall back on; a test that spelled that anyway did not compile.
func (r ReceiverBinding) primaryConstructor() string {
	return r.initializers()[0].GoName
}

// A MethodBinding is one method emitted on a receiver wrapper.
type MethodBinding struct {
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
	// ValueResult and ValueResultGo name the resilient struct this
	// property answers by value, empty when it answers a scalar or a
	// String. The getter writes it through the indirect-result register
	// into storage the generated method allocates, and OwnedValue is how
	// that storage is sized. Type is then "*" + ValueResultGo, and there
	// is never a setter: see [Generator.ownedValuePropertyBinding].
	ValueResult   string
	ValueResultGo string
	OwnedValue    OwnedValue
	// GetterPlan is the plan for the getter call.
	GetterPlan swiftcall.Plan
	// SetterPlan is the plan for the setter call; zero when there is none.
	SetterPlan swiftcall.Plan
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

// Generate produces the binding package and its differential test.
func (g *Generator) Generate() (*Result, error) {
	g.valueChains = nil
	if g.Module == "" {
		return nil, fmt.Errorf("generate: no module")
	}
	if g.Library == "" {
		return nil, fmt.Errorf("generate %s: no library path", g.Module)
	}
	// The header is checked before the probe, so an interface that describes
	// the wrong target is refused for what it says rather than for which of
	// its symbols happen to be present in some image.
	if g.MinimumMacOS == "" {
		return nil, fmt.Errorf("generate %s: no minimum macOS target; availability cannot be decided without one", g.Module)
	}
	require := Requirements(g.Module)
	if g.Require != nil {
		require = *g.Require
	}
	if err := g.Header.Validate(require); err != nil {
		return nil, fmt.Errorf("generate %s: %w", g.Module, err)
	}
	if g.Probe == nil {
		return nil, fmt.Errorf("generate %s: no symbol probe; a mangled symbol is a candidate, not a fact", g.Module)
	}

	pkg := g.Package
	if pkg == "" {
		pkg = strings.ToLower(g.Module)
	}
	fileBase := generatedFileBase(pkg)

	res := &Result{Files: make(map[string][]byte)}
	if g.Selection != nil && g.Selection.Module != g.Module {
		return nil, fmt.Errorf("selection module %q does not match generator module %q", g.Selection.Module, g.Module)
	}
	seen := make(map[string]bool)
	// matched records which substitution names were seen on a declaration.
	// A name that matches none is an error below: a substitution that
	// quietly binds nothing reads as an admission that was made.
	matched := make(map[string]bool, len(g.Substitutions))
	var receivers []ReceiverBinding
	// naming records the member declarations no Go name could be found for,
	// which is a refusal of its own and not a silence.
	var naming map[*swiftinterface.Decl]string
	acceptedReceiver := map[int]bool{}
	failedReceiver := map[int]bool{}
	if g.Selection != nil {
		plans, err := g.selectedReceiverPlans()
		if err != nil {
			return nil, err
		}
		for _, p := range plans {
			if p.binding.TypeName != "" {
				receivers = append(receivers, p.binding)
			}
			for _, i := range p.failed {
				failedReceiver[i] = true
				res.Refused = append(res.Refused, Refusal{Index: i, Identity: declIdentity(&g.Decls[i]), Name: declName(&g.Decls[i]), Reason: "selected receiver symbol unavailable"})
			}
			for _, i := range p.accepted {
				if acceptedReceiver[i] {
					return nil, fmt.Errorf("generate %s: declaration index %d credited twice", g.Module, i)
				}
				acceptedReceiver[i] = true
				res.Accepted = append(res.Accepted, acceptedDeclaration(i, &g.Decls[i], receiverDeclSymbols(p.binding, &g.Decls[i])...))
			}
		}
	} else {
		receivers, naming = g.receiverBindings()
	}
	if err := g.validateSwiftReceiverFactories(receivers); err != nil {
		return nil, err
	}
	// memberNames holds the Go names a receiver wrapper's members take in
	// the generated test's verify helpers, receiver name then member name,
	// which is the same spelling a static method of that receiver gets.
	// Foundation.Locale has an identifier property and a static
	// identifier(fromComponents:) method; both would be verified by one
	// helper name, and the second is refused as the clash it is.
	memberNames := make(map[string]bool)
	for _, receiver := range receivers {
		for _, m := range receiver.Methods {
			memberNames[receiver.GoName+m.GoName] = true
		}
		for _, p := range receiver.Properties {
			memberNames[receiver.GoName+p.GoName] = true
		}
		for _, s := range receiver.Subscripts {
			memberNames[receiver.GoName+s.GoName] = true
		}
	}
	// A static getter the classifier admitted claims its name before any
	// static method of the same type is bound, whatever order the
	// interface lists them in: a static method must not take a getter's
	// name and turn an accepted getter into a name clash. Charts's
	// ScaleType has a symmetricLog method and a symmetricLog property.
	for i := range g.Decls {
		d := &g.Decls[i]
		if !staticGetterOwned(d) {
			continue
		}
		if nominal, _, _, why := g.staticGetterReceiver(d); why == "" {
			memberNames[receiverGoName(nominal)+exportedName(d.Name)] = true
		}
	}
	if g.Selection == nil {
		for i := range g.Decls {
			d := &g.Decls[i]
			if unsupportedNonFinalClassFunction(d) {
				res.Refused = append(res.Refused, Refusal{Index: i, Identity: declIdentity(d), Name: declName(d), Reason: "non-final class function; metatype dispatch is unmeasured"})
				failedReceiver[i] = true
				continue
			}
			name := receiverMemberOf(d)
			if name == "" {
				continue
			}
			for _, receiver := range receivers {
				if receiver.TypeName == name && receiverDeclAccepted(receiver, d) {
					acceptedReceiver[i] = true
					res.Accepted = append(res.Accepted, acceptedDeclaration(i, d, receiverDeclSymbols(receiver, d)...))
					break
				}
			}
		}
	}
	for i := range g.Decls {
		d := &g.Decls[i]
		if acceptedReceiver[i] || failedReceiver[i] {
			continue
		}
		if g.Selection != nil && d.Scope == swiftinterface.ScopeExtension && d.ExtensionResolved && g.selectedNominal(d.ExtensionNominal) {
			reason := "not selected by receiver selection"
			if d.Verdict != swiftinterface.VerdictUnsupportedShape && d.Verdict != swiftinterface.VerdictUnmeasured && d.Verdict != swiftinterface.VerdictDirect {
				reason = verdictReason(d)
			}
			res.Refused = append(res.Refused, Refusal{Index: i, Identity: declIdentity(d), Name: declName(d), Reason: reason})
			continue
		}
		// A static async member admitted by the caller is bound here for
		// the reason a static property is: it has no receiver value.
		// Measured against the compiler's own caller, a static member of
		// a struct or an enum is called with no metatype and no self
		// register at all, so there is nothing for a receiver wrapper to
		// own. One the caller did not admit stays with the receiver
		// path, where its refusal reads as it did before.
		if g.staticAsyncOwned(d) {
			b, why := g.bindStaticAsync(d)
			switch {
			case why != "":
				res.Refused = append(res.Refused, Refusal{Index: i, Identity: declIdentity(d), Name: declName(d), Reason: why})
			case seen[b.GoName]:
				res.Refused = append(res.Refused, Refusal{Index: i, Identity: declIdentity(d),
					Name:   declName(d),
					Reason: "Go name " + b.GoName + " is already bound; an overload set needs a naming scheme this does not have",
				})
			default:
				seen[b.GoName] = true
				res.Bound = append(res.Bound, b)
				res.Accepted = append(res.Accepted, acceptedDeclaration(i, d, b.Symbol, b.AsyncPointer))
			}
			continue
		}
		// A static property the classifier admitted is bound here rather
		// than as a member of a receiver wrapper, because it has no
		// receiver: what its self register carries is the type's
		// metadata. One that the classifier refused is left to the
		// receiver path below, so its refusal reads as it did before.
		if staticGetterOwned(d) {
			b, why := g.bindStaticGetter(d)
			switch {
			case why != "":
				res.Refused = append(res.Refused, Refusal{Index: i, Identity: declIdentity(d), Name: declName(d), Reason: why})
			case seen[b.GoName]:
				res.Refused = append(res.Refused, Refusal{Index: i, Identity: declIdentity(d),
					Name:   declName(d),
					Reason: "Go name " + b.GoName + " is already bound; an overload set needs a naming scheme this does not have",
				})
			default:
				seen[b.GoName] = true
				res.Bound = append(res.Bound, b)
				res.Accepted = append(res.Accepted, acceptedDeclaration(i, d, b.Symbol))
			}
			continue
		}
		// The Objective-C selector route is taken before the receiver
		// route, which is the precedence D2b-1 decides. See
		// objcSelectorOwned: the non-final class refusal that used to
		// answer for these is about the Swift entry point and is still
		// true of it; it is not about a message send.
		if objcSelectorOwned(d) {
			ob, why := g.bindObjCSelector(d)
			switch {
			case why != "":
				res.Refused = append(res.Refused, Refusal{Index: i, Identity: declIdentity(d), Name: declName(d), Reason: why})
			case seen[ob.GoName]:
				res.Refused = append(res.Refused, Refusal{Index: i, Identity: declIdentity(d),
					Name:   declName(d),
					Reason: "Go name " + ob.GoName + " is already bound; an overload set needs a naming scheme this does not have",
				})
			default:
				seen[ob.GoName] = true
				res.ObjC = append(res.ObjC, ob)
				res.Accepted = append(res.Accepted, acceptedDeclaration(i, d, ob.ThunkSymbol))
			}
			continue
		}
		// A static method of a struct or an enum is bound here for the
		// reason a static property is: it has no receiver value, and
		// measured, no self register either. See bindStaticMethod.
		if g.staticMethodOwned(d) {
			b, why := g.bindStaticMethod(d)
			switch {
			case why != "":
				res.Refused = append(res.Refused, Refusal{Index: i, Identity: declIdentity(d), Name: declName(d), Reason: why})
			case seen[b.GoName] || memberNames[b.GoName]:
				res.Refused = append(res.Refused, Refusal{Index: i, Identity: declIdentity(d),
					Name:   declName(d),
					Reason: "Go name " + b.GoName + " is already bound; an overload set needs a naming scheme this does not have",
				})
			default:
				seen[b.GoName] = true
				res.Bound = append(res.Bound, b)
				res.Accepted = append(res.Accepted, acceptedDeclaration(i, d, b.Symbol))
			}
			continue
		}
		if name := receiverMemberOf(d); name != "" {
			// Members are collected as receiver wrappers below. Keeping
			// them out of the top-level binding loop prevents a method from
			// being emitted twice and lets the refusal name say which
			// receiver shape was declined. A member written in an
			// extension of the same type takes the same path: for a type
			// of this module the two mangle alike, and the generator has
			// both module facts the difference would need.
			accepted := false
			for _, receiver := range receivers {
				if receiver.TypeName == name && receiverDeclAccepted(receiver, d) {
					accepted = true
					break
				}
			}
			if !accepted {
				res.Refused = append(res.Refused, Refusal{Index: i, Identity: declIdentity(d), Name: declName(d), Reason: g.receiverRefusalNamed(d, naming)})
			}
			continue
		}
		if subs := g.substitutionsFor(d); len(subs) > 0 {
			matched[d.Name] = true
			bound, why := g.bindSubstitutions(d, subs)
			if why != "" {
				res.Refused = append(res.Refused, Refusal{Index: i, Identity: declIdentity(d), Name: declName(d), Reason: why})
				continue
			}
			clash := ""
			for _, b := range bound {
				if seen[b.GoName] {
					clash = b.GoName
				}
			}
			if clash != "" {
				res.Refused = append(res.Refused, Refusal{Index: i, Identity: declIdentity(d),
					Name:   declName(d),
					Reason: "Go name " + clash + " is already bound; an overload set needs a naming scheme this does not have",
				})
				continue
			}
			for _, b := range bound {
				seen[b.GoName] = true
				res.Bound = append(res.Bound, b)
			}
			// One declaration, however many substitutions: the ledger
			// counts declarations, and the substitutions are call
			// sites of the one it counted.
			symbols := make([]string, 0, len(bound))
			for _, b := range bound {
				symbols = append(symbols, b.Symbol)
			}
			res.Accepted = append(res.Accepted, acceptedDeclaration(i, d, symbols...))
			continue
		}
		b, why := g.bind(d)
		if why != "" {
			res.Refused = append(res.Refused, Refusal{Index: i, Identity: declIdentity(d), Name: declName(d), Reason: why})
			continue
		}
		if seen[b.GoName] {
			res.Refused = append(res.Refused, Refusal{Index: i, Identity: declIdentity(d),
				Name:   declName(d),
				Reason: "Go name " + b.GoName + " is already bound; an overload set needs a naming scheme this does not have",
			})
			continue
		}
		seen[b.GoName] = true
		res.Bound = append(res.Bound, b)
		res.Accepted = append(res.Accepted, acceptedDeclaration(i, d, b.Symbol))
	}
	for _, s := range g.Substitutions {
		if !matched[s.Name] {
			return nil, fmt.Errorf("generate %s: substitution names %q, which is no top-level function of this interface",
				g.Module, s.Name)
		}
	}
	for _, b := range res.Bound {
		if b.GoName == "" || b.Symbol == "" {
			return nil, fmt.Errorf("generate %s: admitted declaration is missing Go name or symbol", g.Module)
		}
	}
	for _, a := range res.Accepted {
		if len(a.Symbols) == 0 {
			return nil, fmt.Errorf("generate %s: admitted declaration %q has no symbol", g.Module, a.Identity)
		}
		for _, sym := range a.Symbols {
			if sym == "" {
				return nil, fmt.Errorf("generate %s: admitted declaration %q has an empty symbol", g.Module, a.Identity)
			}
		}
	}
	res.Metadata = metadataBindings(res.Bound)
	res.Witnesses = witnessBindings(res.Bound)
	for _, receiver := range receivers {
		res.Receivers = append(res.Receivers, receiver)
	}
	iterators, err := g.iteratorBindings(res.Receivers)
	if err != nil {
		return nil, err
	}
	res.Iterators = iterators
	if err := validateGenericValueSources(res); err != nil {
		return nil, err
	}
	res.ConformanceSoleRefusal = g.conformanceSoleRefusal()
	if !g.skipSoleMetrics {
		var err error
		res.ResilientResultSoleRefusal, err = g.resilientResultSoleRefusal(res.Accepted)
		if err != nil {
			return nil, fmt.Errorf("measure resilient result sole refusal: %w", err)
		}
		res.ClassMethodSoleRefusal, err = g.classDispatchSoleRefusal(res.Accepted, classDispatchMethod)
		if err != nil {
			return nil, fmt.Errorf("measure class method sole refusal: %w", err)
		}
		res.ClassPropertySoleRefusal, err = g.classDispatchSoleRefusal(res.Accepted, classDispatchProperty)
		if err != nil {
			return nil, fmt.Errorf("measure class property sole refusal: %w", err)
		}
		res.ClassSubscriptSoleRefusal, err = g.classDispatchSoleRefusal(res.Accepted, classDispatchSubscript)
		if err != nil {
			return nil, fmt.Errorf("measure class subscript sole refusal: %w", err)
		}
		res.ClassMethodReceiverSoleRefusal, err = g.classReceiverSoleRefusal(res.Accepted, classDispatchMethod)
		if err != nil {
			return nil, fmt.Errorf("measure class method receiver sole refusal: %w", err)
		}
		res.ClassPropertyReceiverSoleRefusal, err = g.classReceiverSoleRefusal(res.Accepted, classDispatchProperty)
		if err != nil {
			return nil, fmt.Errorf("measure class property receiver sole refusal: %w", err)
		}
		res.ClassSubscriptReceiverSoleRefusal, err = g.classReceiverSoleRefusal(res.Accepted, classDispatchSubscript)
		if err != nil {
			return nil, fmt.Errorf("measure class subscript receiver sole refusal: %w", err)
		}
	}
	for i := range res.Refused {
		r := &res.Refused[i]
		r.ReceiverReasons = g.receiverRefusalReasons(&g.Decls[r.Index], r.Reason, naming)
	}
	res.OwnedValues = g.ownedValues(res.Bound, res.Receivers)
	g.acceptOwnedValueProperties(res)
	g.relabelReceiverlessScalarProperties(res)
	// Plans in emission order: top-level bindings first, then each receiver's
	// metadata, init, method, and property calls. The generated package
	// declares them in exactly this order, so res.Plans is the deterministic
	// serialization of the package's call surface.
	res.Plans = make([]swiftcall.Plan, 0, len(res.Bound)+len(res.Metadata)+len(res.Receivers)*4)
	for _, m := range res.Metadata {
		res.Plans = append(res.Plans, m.Plan)
	}
	for _, v := range res.OwnedValues {
		res.Plans = append(res.Plans, v.MetadataPlan)
		if receiverNamed(res.Receivers, v.GoName) {
			continue
		}
		for _, p := range v.Properties {
			res.Plans = append(res.Plans, p.GetterPlan)
		}
	}
	for _, bind := range res.Bound {
		if bind.Async {
			res.AsyncPlans = append(res.AsyncPlans, bind.AsyncPlan)
			continue
		}
		res.Plans = append(res.Plans, bind.Plan)
	}
	for _, receiver := range res.Receivers {
		res.Plans = append(res.Plans, receiver.MetadataPlan)
		for _, in := range receiver.initializers() {
			res.Plans = append(res.Plans, in.Plan)
		}
		for _, method := range receiver.Methods {
			if method.Async {
				res.AsyncPlans = append(res.AsyncPlans, method.AsyncPlan)
				continue
			}
			res.Plans = append(res.Plans, method.Plan)
		}
		for _, property := range receiver.Properties {
			res.Plans = append(res.Plans, property.GetterPlan)
			if property.HasSetter {
				res.Plans = append(res.Plans, property.SetterPlan)
			}
		}
		for _, subscript := range receiver.Subscripts {
			res.Plans = append(res.Plans, subscript.GetterPlan)
			if subscript.HasSetter {
				res.Plans = append(res.Plans, subscript.SetterPlan)
			}
		}
	}
	if g.measureOnly {
		return res, nil
	}
	if err := g.validateVerifySamples(res.Receivers, res.Bound); err != nil {
		return nil, err
	}
	if err := validateAccounting(len(g.Decls), res); err != nil {
		return nil, err
	}
	report, err := json.MarshalIndent(struct {
		Module                            string                `json:"module"`
		Total                             int                   `json:"total"`
		Accepted                          []AcceptedDeclaration `json:"accepted"`
		Refused                           []Refusal             `json:"refused"`
		ConformanceSoleRefusal            int                   `json:"conformance_sole_refusal"`
		ResilientResultSoleRefusal        int                   `json:"resilient_result_sole_refusal"`
		ClassMethodSoleRefusal            int                   `json:"class_method_sole_refusal"`
		ClassPropertySoleRefusal          int                   `json:"class_property_sole_refusal"`
		ClassSubscriptSoleRefusal         int                   `json:"class_subscript_sole_refusal"`
		ClassMethodReceiverSoleRefusal    int                   `json:"class_method_receiver_sole_refusal"`
		ClassPropertyReceiverSoleRefusal  int                   `json:"class_property_receiver_sole_refusal"`
		ClassSubscriptReceiverSoleRefusal int                   `json:"class_subscript_receiver_sole_refusal"`
	}{g.Module, len(g.Decls), sortedAccepted(res.Accepted), sortedRefusedByIndex(res.Refused), res.ConformanceSoleRefusal, res.ResilientResultSoleRefusal, res.ClassMethodSoleRefusal, res.ClassPropertySoleRefusal, res.ClassSubscriptSoleRefusal, res.ClassMethodReceiverSoleRefusal, res.ClassPropertyReceiverSoleRefusal, res.ClassSubscriptReceiverSoleRefusal}, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal conformance report: %w", err)
	}
	res.Files["conformance.json"] = append(report, '\n')

	src, err := g.emitPackage(pkg, res)
	if err != nil {
		return nil, err
	}
	res.Files[fileBase+".gen.go"] = src

	// A module with nothing bound gets no differential test. There would be
	// nothing to compare, and a test file that passes over an empty case
	// list is exactly the thing this replaced: it would report success for
	// a package that binds nothing at all.
	if len(res.Bound) > 0 || len(res.Receivers) > 0 {
		test, err := g.emitVerify(pkg, res.Bound, res.Receivers)
		if err != nil {
			return nil, err
		}
		res.Files[fileBase+".gen_test.go"] = test
	}

	return res, nil
}

// generatedFileBase returns a Go-visible base name for files in pkg. Go
// ignores files whose names begin with an underscore, although an underscore
// is valid at the start of a package identifier.
func generatedFileBase(pkg string) string {
	if strings.HasPrefix(pkg, "_") {
		return "swift" + pkg
	}
	return pkg
}

// packageUsesRuntime reports whether the generated package opens a Swift
// runtime handle: a receiver wrapper needs one to copy and destroy a value, and
// a conformance query needs one to ask for a witness table.
func packageUsesRuntime(res *Result) bool {
	// A throwing binding needs one too: the error box arrives at +1 and
	// swift_errorRelease is the runtime's, not the module's.
	return packageUsesThrows(res) || len(res.Receivers) > 0 || len(res.Iterators) > 0 || len(res.OwnedValues) > 0 || len(res.Witnesses) > 0 || packageUsesExistential(res) ||
		packageUsesOpaque(res) || packageUsesOwnedClass(res) || packageUsesAsyncIndirect(res) || packageUsesGenericValues(res)
}

func packageUsesGenericValues(res *Result) bool {
	for _, bind := range res.Bound {
		if bind.GenericValue != "" {
			return true
		}
	}
	return false
}

// packageUsesAsyncIndirect reports whether any async binding returns a value
// through a buffer this package allocates. It needs the runtime for the same
// two reasons a receiver wrapper does: the buffer is sized from the type's own
// value witness table, reached through its metadata, and destroyed through the
// same table.
func packageUsesAsyncIndirect(res *Result) bool {
	for _, bind := range res.Bound {
		if bind.Async && bind.AsyncReceiver != "" {
			return true
		}
	}
	return false
}

// packageUsesMainActor reports whether any binding is isolated to the main
// actor. A package with one needs the process's main thread to drain
// libdispatch's main queue; a package with none needs nothing.
func packageUsesMainActor(res *Result) bool {
	for _, bind := range res.Bound {
		if bind.AsyncMainActor {
			return true
		}
	}
	return false
}

// packageUsesThrows reports whether any binding reads the error register.
func packageUsesThrows(res *Result) bool {
	for _, bind := range res.Bound {
		if bind.Throws {
			return true
		}
	}
	for _, receiver := range res.Receivers {
		for _, method := range receiver.Methods {
			if method.Throws {
				return true
			}
		}
		for _, in := range receiver.Initializers {
			if in.Throws {
				return true
			}
		}
	}
	return false
}

func packageUsesFloatTest(bound []Binding, receivers []ReceiverBinding) bool {
	for _, bind := range bound {
		if containsFloat(bind.Params) || containsFloatShape(bind.ParamShapes) {
			return true
		}
	}
	for _, receiver := range receivers {
		if containsFloat(receiver.InitParams) {
			return true
		}
		for _, method := range receiver.Methods {
			if containsFloat(method.Params) {
				return true
			}
		}
	}
	return false
}

func packageUsesFloat(res *Result) bool {
	if packageUsesVector(res) {
		// The vector renderer is written in terms of math, strconv and
		// strings, the same three the scalar one needs.
		return true
	}
	for _, bind := range res.Bound {
		if bind.Result == "float64" || bind.Result == "float32" || bind.ResultShape.file == swiftcall.KindFloat || containsFloatShape([]shape{bind.ResultShape}) || containsFloat(bind.Params) || containsFloatShape(bind.ParamShapes) {
			return true
		}
	}
	for _, receiver := range res.Receivers {
		if containsFloat(receiver.InitParams) {
			return true
		}
		for _, method := range receiver.Methods {
			if method.Result == "float64" || containsFloat(method.Params) {
				return true
			}
		}
		for _, property := range receiver.Properties {
			if property.Type == "float64" || property.Type == "float32" || property.Type == "OptionalFloat64" || property.Type == "OptionalFloat32" {
				return true
			}
		}
	}
	return false
}

// optionalPayloadKind is the kind of an optional shape's payload, or
// shapeScalar's zero value for a shape that is not an optional.
func optionalPayloadKind(s shape) shapeKind {
	if s.kind == shapeOptional {
		return s.elems[0].kind
	}
	return 0
}

// packageUsesVector reports whether any binding takes or returns a vector, and
// so needs the generated vector renderer.
func packageUsesVector(res *Result) bool {
	for _, bind := range res.Bound {
		if bind.ResultShape.kind == shapeVector {
			return true
		}
		for _, s := range bind.ParamShapes {
			if s.kind == shapeVector {
				return true
			}
		}
	}
	return false
}

// containsFloatShape reports whether any parameter shape lowers to the
// floating-point file or a float-returning tuple.
func containsFloatShape(shapes []shape) bool {
	for _, s := range shapes {
		if s.file == swiftcall.KindFloat || s.file == swiftcall.KindVector {
			return true
		}
		// A Double? or Float? travels in integer words, but its
		// decoder and renderer are written in terms of math.
		if k := optionalPayloadKind(s); k == shapeDouble || k == shapeFloat {
			return true
		}
	}
	return false
}

func containsFloat(types []string) bool {
	for _, typ := range types {
		if typ == "float64" || typ == "float32" {
			return true
		}
	}
	return false
}

func sortedAccepted(in []AcceptedDeclaration) []AcceptedDeclaration {
	out := append([]AcceptedDeclaration(nil), in...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Index < out[j].Index })
	return out
}

func sortedRefusedByIndex(in []Refusal) []Refusal {
	out := append([]Refusal(nil), in...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Index < out[j].Index })
	return out
}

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
	if d.Verdict != swiftinterface.VerdictDirect {
		return verdictReason(d)
	}
	switch d.Kind {
	case swiftinterface.KindVar:
		// swiftmangle.Property carries one module and an extension needs
		// two, so a property of an extension cannot be named even when
		// the extension resolved.
		return "property of extension " + nominal + "; the accessor mangler carries one module and an extension member needs the extended type's as well"
	case swiftinterface.KindInit:
		return "initializer of extension " + nominal + "; the initializer mangler carries one module and an extension member needs the extended type's as well"
	case swiftinterface.KindSubscript:
		return verdictReason(d)
	}
	if d.IsStatic {
		return "static method of extension " + nominal + " is unsupported"
	}
	if d.IsMutating {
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
	return "method of extension " + nominal + " is ambiguous or unsupported"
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
		unsupportedType := len(d.Results) != 1 || !(isEnum || (ok && (goRes == "int" || goRes == "int64" || goRes == "string" || goRes == "bool" || goRes == "float64" || goRes == "float32" || goRes == "OptionalInt" || goRes == "OptionalString" || goRes == "OptionalBool" || goRes == "OptionalFloat64" || goRes == "OptionalFloat32")))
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
	if d.Verdict != swiftinterface.VerdictDirect {
		// The same composition genericSignature uses, and the same
		// function: a fourth site that spelled "verdict: reason" itself
		// is a fourth place for the two to drift apart.
		return verdictReason(d)
	}
	if d.Kind == swiftinterface.KindInit {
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
	if receiver.qualifiedMembers != nil {
		return len(receiver.qualifiedMembers[declIdentity(d)]) > 0
	}
	switch d.Kind {
	case swiftinterface.KindInit:
		if len(receiver.Initializers) > 0 {
			for _, in := range receiver.Initializers {
				if len(d.Params) == len(in.Params) && receiverParamsMatch(d.Params, in.Params, in.Labels) {
					return true
				}
			}
			return false
		}
		if receiver.Initializer == "" || len(d.Params) != len(receiver.InitParams) {
			return false
		}
		return receiverParamsMatch(d.Params, receiver.InitParams, receiver.InitLabels)
	case swiftinterface.KindFunc:
		// One base name may name several methods of the receiver, so the
		// match is against a signature and not against a name: the
		// declaration is the one whose labels and parameter types are
		// this method's. Matching on the name alone would credit an
		// overload the generator refused to the one it bound.
		for _, method := range receiver.Methods {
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
			if receiverParamsMatch(d.Params, method.Params, method.Labels) {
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
	if receiver.qualifiedMembers != nil {
		return receiver.qualifiedMembers[declIdentity(d)]
	}
	switch d.Kind {
	case swiftinterface.KindInit:
		if len(receiver.Initializers) > 0 {
			for _, in := range receiver.Initializers {
				if len(d.Params) == len(in.Params) && receiverParamsMatch(d.Params, in.Params, in.Labels) {
					return []string{in.Symbol}
				}
			}
			return nil
		}
		if receiverDeclAccepted(receiver, d) {
			return []string{receiver.Initializer}
		}
	case swiftinterface.KindFunc:
		for _, method := range receiver.Methods {
			if method.HashInto {
				if isHashInto(d) {
					return []string{method.Symbol, hasherInitSymbol, hasherFinalizeSymbol}
				}
				continue
			}
			if d.Name != method.SwiftName || len(d.Params) != len(method.Params) ||
				!receiverParamsMatch(d.Params, method.Params, method.Labels) {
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

func receiverParamsMatch(params []swiftinterface.Param, types, labels []string) bool {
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
		if !ok {
			t, ok = receiverParamType(p.Type)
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

// bind decides whether a declaration can be called, and returns the reason it
// cannot when it cannot. Every path that is not a full understanding of the
// declaration returns a refusal: the failure this package is designed against
// is emitting a plausible call, not omitting a real one.
func (g *Generator) bind(d *swiftinterface.Decl) (Binding, string) {
	return g.bindFunction(d, nil)
}

func (g *Generator) voidAdmitted(d *swiftinterface.Decl) bool {
	for _, name := range g.VoidFuncs {
		if name == d.Name {
			return true
		}
	}
	return false
}

// bindFunction binds a top-level function, or, when static is not nil, a
// static method of the type static names: the same argument and result
// lowering, with the nominal context added to the symbol and the type's
// metadata placed in the self register.
func (g *Generator) bindFunction(d *swiftinterface.Decl, static *staticContext) (Binding, string) {
	if d.Verdict == "" {
		return Binding{}, "declaration has no classification"
	}
	if d.Kind != swiftinterface.KindFunc {
		if nominalKind(d.Kind) {
			return Binding{}, "not a function; only functions are bound"
		}
		if blockingVerdict(d.Verdict) {
			return Binding{}, verdictReason(d)
		}
		switch d.Kind {
		case swiftinterface.KindInit:
			return Binding{}, "initializer is ambiguous or unsupported"
		case swiftinterface.KindVar:
			return Binding{}, "property is not callable as a top-level function"
		case swiftinterface.KindSubscript:
			return Binding{}, "subscript is unsupported"
		case swiftinterface.KindDeinit:
			return Binding{}, "deinitializer is not callable from Go"
		default:
			return Binding{}, "not a function; only functions are bound"
		}
	}
	// An async declaration reaches a binding only by being named in
	// AsyncFuncs, and even then only if its shape is one A1 measured.
	// Every other async declaration keeps the classifier's refusal.
	if d.IsAsync {
		if !g.asyncAdmitted(d) {
			return Binding{}, verdictReason(d)
		}
		return g.bindAsync(d)
	}
	if static == nil && d.Verdict != swiftinterface.VerdictDirect && !objcBlockOwned(d) {
		return Binding{}, verdictReason(d)
	}
	// A verdict of direct is about the declaration's shape, not about where
	// it lives. A method still needs its receiver in x20, and nothing here
	// obtains one, so anything with an enclosing type is refused whatever
	// its verdict says. A static method is the exception, and only when
	// bindStaticMethod has read its type: it has no receiver value, and
	// the word its self register carries is the metadata static holds.
	if static == nil && (d.ParentType != "" || d.ScopeName != "") {
		return Binding{}, "not a top-level function; self is unmeasured"
	}
	if !goIdentifier(d.Name) {
		return Binding{}, "name is not spellable as a Go identifier"
	}

	labels := make([]string, len(d.Params))
	params := make([]string, len(d.Params))
	goParams := make([]string, len(d.Params))
	paramShapes := make([]shape, len(d.Params))
	inOut := make([]bool, len(d.Params))
	anyInOut := false
	for i, p := range d.Params {
		labels[i] = p.Label
		params[i] = p.Type
		if p.InOut {
			// The modifier is a parameter convention and belongs on
			// the spelling the mangler reads, the way @escaping
			// does: the symbol carries z after the parameter's own
			// type, and a symbol assembled without it names a
			// declaration that does not exist.
			inOut[i], anyInOut = true, true
			params[i] = "inout " + p.Type
		}
		if p.Escaping {
			// The escape kind is part of the mangled type: swiftc
			// writes an escaping thick function c and a nonescaping
			// one XE, so a symbol assembled without it names a
			// declaration that does not exist. The spelling carries
			// it to the mangler; the shape and the identity keep the
			// interface's own spelling.
			params[i] = "@escaping " + p.Type
		}
		if why := paramOwnershipReason(i, p); why != "" {
			return Binding{}, why
		}
		if p.Ownership == "__shared" {
			// __shared carries h after the parameter's own type,
			// where inout carries z. Measured against the compiler:
			// ownShared(_ v: __shared OwnRes) is
			// $s5v1own9ownSharedySiAA6OwnResVhF and the h-less
			// spelling is exported by nothing. borrowing is the same
			// CONVENTION and carries NO marker, so it is deliberately
			// not passed on here: emitting h for it would name
			// nothing.
			params[i] = "__shared " + p.Type
		}
		s, reason := g.paramShapeOf(p)
		if reason != "" {
			return Binding{}, fmt.Sprintf("parameter %d has type %q: %s", i, p.Type, reason)
		}
		if s.kind == shapeStruct && !s.frozen {
			// A resilient struct value exists only as storage Swift
			// initialized. The differential constructs it through the
			// receiver's bound initializer and observes an inout through
			// matching accessors; its stored fields are private layout and
			// are not an input to either operation.
			profile, reason := g.resilientParamShape(s)
			if reason != "" {
				if reason == unboundInitializerReason {
					return Binding{}, fmt.Sprintf("parameter %d type %s %s", i, s.structName, reason)
				}
				return Binding{}, fmt.Sprintf("parameter %d type %s: %s", i, s.structName, reason)
			}
			s = profile
		}
		paramShapes[i] = s
		goParams[i] = s.goType
		if p.InOut {
			// swiftinterface admits a whole-word integer pointee and
			// any nominal type of this module, so this is the second
			// guard rather than the first; it stands because the two
			// packages answer separately and a shape that reached
			// here unadmitted would be bound as a pointer to the
			// wrong thing.
			//
			// Two pointees are lowered, differently, because they are
			// owned differently.
			switch {
			case s.kind == shapeScalar && s.words == 1 && s.file == swiftcall.KindInt && s.width == 8:
				// A word this frame copies in and back out. The
				// value owns nothing, so duplicating its bits
				// owes no destroy.
				goParams[i] = "*" + s.goType
			case s.kind == shapeStruct && !s.frozen:
				// A resilient struct is handed over IN PLACE, and
				// its Go type is already the handle, so goParams
				// stands as the shape left it. The handle owns
				// storage Swift initialized; there is no copy in
				// and no writeback. Copying in would duplicate a
				// value that owns a reference -- two owners, one
				// destroy -- and copying out would overwrite the
				// old value without destroying it, a dropped
				// destroy that is invisible for a word. The callee
				// destroys the old value and leaves a new
				// initialized one at the same address, which the
				// handle's Close destroys exactly once.
			default:
				return Binding{}, fmt.Sprintf("parameter %d is inout of %s, whose storage is neither one whole integer word nor a resilient struct this handle owns", i, p.Type)
			}
		}
	}
	// A value of protocol type has to come from somewhere. The container
	// carries the payload's metadata and its witness table, and nothing on
	// the Go side has a payload to put in one, so the argument is obtained
	// by calling something in this module that returns one.
	var producers [][]ExistentialProducer
	for i, s := range paramShapes {
		if s.kind != shapeExistential {
			continue
		}
		made := g.existentialProducers(s.protoName)
		if len(made) == 0 {
			return Binding{}, fmt.Sprintf("parameter %d has type %q and this module declares nothing that returns one; a container is a value only Swift can build",
				i, d.Params[i].Type)
		}
		if producers == nil {
			producers = make([][]ExistentialProducer, len(paramShapes))
		}
		producers[i] = made
	}

	var result, goResult string
	var resultShape shape
	var ownedResult OwnedValue
	switch len(d.Results) {
	case 0:
		// A function returning Void has no value to compare against
		// Swift, and this package binds nothing it cannot verify: an
		// emitted call whose only evidence is that it did not crash is
		// the specification's section 3.2 hazard with extra steps.
		//
		// Two Void shapes do have something to compare. A throwing call
		// answers threw or did not throw, and that answer lives in x21
		// and nowhere else — measured, the success path of a
		// Void-returning throwing function never writes x0 at all, so
		// x0 is the incoming argument and reading it would look right
		// by accident. An inout call answers with what the callee wrote
		// through the address. Either one is a value Swift can be asked
		// for and Go can be checked against; neither is "it did not
		// crash".
		if !d.IsThrows && !anyInOut && !g.voidAdmitted(d) {
			return Binding{}, "returns Void; there is no result to compare against Swift"
		}
	case 1:
		result = d.Results[0]
		shapeFn := g.shapeOf
		if swiftmangle.OpaqueResult(result) {
			// An opaque result is classified on its own path. It is
			// not a type reference, so shapeOf has nothing to look
			// up, and the same spelling in argument position is a
			// generic parameter rather than this.
			shapeFn = g.opaqueResultShape
		}
		s, reason := shapeFn(result)
		if reason != "" {
			return Binding{}, fmt.Sprintf("result type %q: %s", result, reason)
		}
		if s.kind == shapeDictionary || s.kind == shapeSet {
			// The word itself is the same one word a parameter is, but a
			// result has to be read, and reading a hashed collection means
			// decoding Swift's native storage: a bitmap of occupied buckets
			// and the keys laid out in bucket order. Which bucket a key
			// lands in comes from the per-process hash seed, so a reader
			// built against one run's layout is not built against the next
			// one's. Refused rather than guessed at.
			return Binding{}, fmt.Sprintf("result type %s is a hashed collection; reading one back means decoding native storage whose bucket order comes from the per-process hash seed", result)
		}
		if s.kind == shapeStruct && !s.frozen {
			var ok bool
			ownedResult, ok = g.ownedValueFor(result)
			if !ok {
				return Binding{}, fmt.Sprintf("result type %s is resilient but its metadata accessor is unavailable", s.structName)
			}
			goResult = "*" + ownedResult.GoName
		}
		resultShape = s
		if goResult == "" {
			goResult = s.goType
		}
	default:
		// A tuple result arrives from the parser as its elements. The
		// mangler needs the tuple spelling back, and the shape is derived
		// from the same elements.
		result = "(" + strings.Join(d.Results, ", ") + ")"
		for i, r := range d.Results {
			if swiftmangle.OpaqueResult(r) {
				// One descriptor describes both results, at
				// index 0 and index 1, and the tuple's own
				// lowering — where each opaque element sits in
				// the buffer the indirect result addresses — is
				// a separate measurement.
				return Binding{}, fmt.Sprintf("result element %d is the opaque type %q; a tuple of opaque results shares one descriptor and its element placement is unmeasured", i, r)
			}
		}
		s, reason := g.shapeOf(result)
		if reason != "" {
			return Binding{}, fmt.Sprintf("result type %q: %s", result, reason)
		}
		resultShape = s
		goResult = s.goType
	}

	// The module the symbol names, which is not the module of the file this
	// declaration was parsed from whenever @_originallyDefinedIn moved it.
	// The attribute sits on a top-level function as readily as on an
	// extension block — of the 2,160 blocks carrying it in MacOSX27.0.sdk
	// only 1,216 are extensions — so it is honored here, on the path every
	// top-level function takes, and not inside an extension-member special
	// case that would leave the other 944 emitting a symbol resolving to
	// nothing.
	module := g.manglingModuleOf(d)
	if module == "" {
		return Binding{}, "@_originallyDefinedIn names more than one module; which one the symbol uses was not read"
	}
	fn := swiftmangle.Func{
		Module: module,
		Name:   d.Name,
		Params: params,
		Labels: labels,
		Result: result,
		// K closes the function signature. Measured on the fixture:
		// swifterrorxVoid(_ code: Int) throws is
		// $s12swiftfixture15swifterrorxVoidyySiKF, and the same symbol
		// without the K resolves to nothing.
		Throws:    d.IsThrows,
		TypeKinds: g.typeKinds(append(append([]string{}, params...), d.Results...)),
	}
	if static != nil {
		// The symbol of a static method carries its type and ends in
		// Z after the F; see [swiftmangle.Func.Static]. The module is
		// the one the extension block or the type's body mangles in.
		fn.Module = static.module
		fn.Nominal = static.nominal
		fn.NominalKind = static.kind
		fn.NominalModule = static.nominalModule
		fn.Static = true
	}
	sym, err := swiftmangle.MangleFunc(fn)
	if err != nil {
		return Binding{}, "cannot be mangled: " + err.Error()
	}
	// Availability is checked last of the source facts, so a declaration
	// refused here is one that is otherwise bindable and is out of reach
	// only because of the target. A shape swiftgo cannot call keeps the
	// reason that says so.
	if ok, why := d.MacOSAvailability(g.MinimumMacOS); !ok {
		return Binding{}, "unavailable: " + why
	}
	// The gate of record.
	if err := g.Probe(sym); err != nil {
		return Binding{}, "symbol " + sym + " does not resolve: " + err.Error()
	}

	plan := swiftcall.Plan{Symbol: sym}
	if static != nil {
		plan.Self = swiftcall.SelfMetatype
	}
	alloc := &alloc{}
	plan.Args = make([]swiftcall.ArgSpec, len(paramShapes))
	for i, s := range paramShapes {
		if inOut[i] {
			// Measured under controlled variation: an inout
			// parameter occupies one integer register whatever the
			// pointee's own lowering would be, in the slot an
			// ordinary word-sized scalar would take. mixed(Int,
			// inout S2, Int, inout Int) is x0=a, x1=&b, x2=c,
			// x3=&d, where S2 by value would have taken two.
			plan.Args[i] = alloc.placeInOut()
			continue
		}
		plan.Args[i] = alloc.place(s)
	}
	// x21 is read only where the callee's convention puts an error there.
	plan.Throws = d.IsThrows
	plan.Result = planResultShape(resultShape)
	if len(d.Results) == 0 {
		// Void. The shape of a declaration with no result is the zero
		// shape, which planResultShape reads as one integer register,
		// and a plan that named x0 as a result would say the callee
		// returns something. Measured, the success path of a
		// Void-returning throwing function never writes x0 at all: what
		// is in it is the incoming argument.
		plan.Result = swiftcall.ResultSpec{Kind: swiftcall.ResultNone}
	}
	if plan.Result.Kind == swiftcall.ResultNone &&
		(resultShape.kind == shapeStruct || resultShape.kind == shapeExistential ||
			resultShape.kind == shapeOpaque) {
		// A struct value wider than four words, an existential
		// container of any protocol, and an opaque result of any
		// underlying size: written through x8.
		plan.IndirectResult = true
	}
	// Where each value travels is decided here rather than by an argument
	// count, so a declaration whose values do not fit the register files
	// and the packed stack area is refused by the plan that could not be
	// built.
	if err := plan.Validate(); err != nil {
		return Binding{}, "no executable call plan: " + err.Error()
	}

	binding := Binding{
		GoName:      exportedName(d.Name),
		SwiftName:   d.Name,
		Symbol:      sym,
		Params:      goParams,
		Labels:      labels,
		InOut:       inOut,
		Throws:      d.IsThrows,
		Result:      goResult,
		ParamShapes: paramShapes,
		ResultShape: resultShape,
		Plan:        plan,
		Producers:   producers,
		OwnedValue:  ownedResult,
	}
	if resultShape.kind == shapeStruct && !resultShape.frozen {
		binding.ValueResult = binding.OwnedValue.TypeName
		binding.ValueResultGo = binding.OwnedValue.GoName
	}
	if static != nil {
		binding.GoName = receiverGoName(static.nominal) + exportedName(d.Name)
		binding.SwiftReceiver = static.nominalModule + "." + static.nominal
		binding.SelfMetatype = true
		binding.StaticMethod = true
		binding.Metadata = []MetadataBinding{static.metadata}
	}
	return binding, ""
}

const unboundInitializerReason = "cannot be constructed; its initializer is not bound"

// resilientParamShape derives the values a differential may name for a
// resilient struct parameter. Every initializer argument must have a readable
// integer property of the same name and type. That conjunction gives both
// sides an independent construction and observation path without treating a
// stored-property list as public layout.
func (g *Generator) resilientParamShape(s shape) (shape, string) {
	receivers, _ := g.receiverBindings()
	var receiver *ReceiverBinding
	for i := range receivers {
		if receivers[i].TypeName == s.structName && !receivers[i].IsClass {
			receiver = &receivers[i]
			break
		}
	}
	if receiver == nil {
		return shape{}, unboundInitializerReason
	}
	properties := make(map[string]PropertyBinding, len(receiver.Properties))
	for _, property := range receiver.Properties {
		properties[property.Name] = property
	}
	fields := make([]structField, len(receiver.InitParams))
	for i, goType := range receiver.InitParams {
		label := receiver.InitLabels[i]
		property, ok := properties[label]
		if label == "" || !ok || property.Type != goType || goType != "int" {
			return shape{}, fmt.Sprintf("initializer parameter %q has no matching readable integer property", label)
		}
		fields[i] = structField{name: label, width: 8, offset: 8 * i, goType: goType}
	}
	if len(fields) == 0 {
		return shape{}, "bound initializer has no values for a differential"
	}
	s.fields = fields
	return s, ""
}

// existentialProducers lists the declarations of this module that return a
// container of the named protocol, in the order the interface prints them.
//
// The predicate is the one bind applies to the producer itself: a top-level
// function, direct, spellable, available at the target, taking one Swift.Int
// and returning that protocol's existential, whose symbol resolves. So a
// producer named here is a producer this generator binds, and the generated
// differential can call it by name. TestT2aProducersAreBound holds the two
// halves together.
func (g *Generator) existentialProducers(proto string) []ExistentialProducer {
	var out []ExistentialProducer
	for i := range g.Decls {
		d := &g.Decls[i]
		if d.Kind != swiftinterface.KindFunc || d.Scope != swiftinterface.ScopeTopLevel ||
			d.Verdict != swiftinterface.VerdictDirect || !goIdentifier(d.Name) {
			continue
		}
		if len(d.Params) != 1 || d.Params[0].Type != "Swift.Int" || d.Params[0].InOut {
			continue
		}
		if len(d.Results) != 1 || strings.TrimSpace(d.Results[0]) != "any "+proto {
			continue
		}
		if ok, _ := d.MacOSAvailability(g.MinimumMacOS); !ok {
			continue
		}
		module := g.manglingModuleOf(d)
		if module == "" {
			continue
		}
		sym, err := swiftmangle.MangleFunc(swiftmangle.Func{
			Module: module, Name: d.Name,
			Params: []string{d.Params[0].Type}, Labels: []string{d.Params[0].Label},
			Result: d.Results[0],
		})
		if err != nil || g.Probe(sym) != nil {
			continue
		}
		out = append(out, ExistentialProducer{Protocol: proto, SwiftName: d.Name, GoName: exportedName(d.Name)})
	}
	return out
}

// typeKinds is the nominal kind of every type of this module named in the
// given spellings. The mangler needs a kind to encode a module type, and a
// spelling does not carry one; a type the module does not declare is left out
// so that the mangler refuses it.
func (g *Generator) typeKinds(spellings []string) map[string]swiftmangle.Nominal {
	var kinds map[string]swiftmangle.Nominal
	for _, spelling := range spellings {
		for _, typ := range typeNames(spelling) {
			if !strings.HasPrefix(typ, g.Module+".") {
				continue
			}
			kind, ok := g.nominalKind(strings.TrimPrefix(typ, g.Module+"."))
			if !ok {
				continue
			}
			if kinds == nil {
				kinds = make(map[string]swiftmangle.Nominal)
			}
			kinds[typ] = kind
		}
	}
	return kinds
}

// manglingTypeKinds adds the kinds of nominal and each of its enclosing
// types to the kinds named by spellings. The mangler keys both tables by the
// fully-qualified Swift name.
func (g *Generator) manglingTypeKinds(module, nominal string, spellings []string) map[string]swiftmangle.Nominal {
	kinds := g.typeKinds(spellings)
	parts := strings.Split(nominal, ".")
	for i := 1; i <= len(parts); i++ {
		name := strings.Join(parts[:i], ".")
		kind, ok := g.nominalKind(name)
		if !ok {
			continue
		}
		if kinds == nil {
			kinds = make(map[string]swiftmangle.Nominal)
		}
		kinds[module+"."+name] = kind
	}
	return kinds
}

// typeNames splits a type spelling into the types it names: a tuple names its
// elements, an optional names its payload, anything else names itself.
//
// The optional case is not cosmetic. The mangler asks for the nominal kind of
// every module type a symbol mentions, and it reaches the payload of an
// optional; without unwrapping here, "swiftfixture.SimpleEnum?" named no type
// the map held and the whole declaration was refused as unmangleable.
func typeNames(spelling string) []string {
	s := strings.TrimSpace(spelling)
	// An inout parameter's spelling carries the modifier, and the kind
	// belongs to the pointee. The mangler strips it on its side and asks
	// for the bare type's kind, so a spelling left unstripped here builds
	// a map the mangler cannot find its type in, and the declaration is
	// refused for needing a kind the module does declare. Unreachable
	// until B4, because no inout of a module type was admitted before it.
	if rest, ok := strings.CutPrefix(s, "inout "); ok {
		return typeNames(rest)
	}
	if inner, ok := optionalPayload(s); ok {
		return append(typeNames(inner), s)
	}
	if isTupleType(s) {
		var out []string
		for _, e := range splitTuple(s) {
			out = append(out, typeNames(e)...)
		}
		return out
	}
	if elem, ok := arrayElement(s); ok {
		// The Array itself is a standard library type the mangler
		// knows; what it needs a kind for is the element.
		return append(typeNames(elem), s)
	}
	return []string{s}
}

// nominalKind reports the kind of a type this module declares.
// A generic type is printed with its parameter list, "T1cxBox<T>", and is named
// by the part before it: the kind belongs to the nominal, not to a binding of
// it, and it is the unbound nominal whose metadata accessor is mangled.
func (g *Generator) nominalKind(name string) (swiftmangle.Nominal, bool) {
	for i := range g.Decls {
		d := &g.Decls[i]
		declName := nominalBaseName(d.Name)
		if d.Scope == swiftinterface.ScopeType && d.ParentType != "" {
			declName = d.ParentType + "." + declName
		}
		if declName != name {
			continue
		}
		switch d.Kind {
		case swiftinterface.KindStruct:
			return swiftmangle.Struct, true
		case swiftinterface.KindClass:
			return swiftmangle.Class, true
		case swiftinterface.KindEnum:
			return swiftmangle.Enum, true
		}
	}
	return "", false
}

func (g *Generator) isClassNominal(name string) bool {
	kind, ok := g.nominalKind(name)
	return ok && kind == swiftmangle.Class
}

// receiverBound reports whether the generator emits a receiver wrapper for
// the named type. A resilient struct value can only be passed by pointer to
// storage Swift initialized, so a caller can produce one only when the type's
// initializer is bound.
func (g *Generator) receiverBound(name string) bool {
	receivers, _ := g.receiverBindings()
	for _, r := range receivers {
		if r.TypeName == name && !r.IsClass {
			return true
		}
	}
	return false
}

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

// receiverBindings builds every receiver wrapper this module supports, and
// reports which member declarations no Go name could be found for. The two
// come out of one pass because they are one decision: a member the naming
// scheme could not separate from another is a member the wrapper does not
// carry, and the refusal has to say so by name.
func (g *Generator) receiverBindings() ([]ReceiverBinding, map[*swiftinterface.Decl]string) {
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
	for _, gr := range groups {
		r, refused, ok := g.buildReceiverBinding(gr)
		for d, why := range refused {
			naming[d] = why
		}
		if ok {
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
		if d.Verdict == swiftinterface.VerdictDirect {
			gr.inits = append(gr.inits, d)
		}
	case swiftinterface.KindFunc:
		// A throwing method is admitted on the same terms as a
		// non-throwing one. Its receiver travels in x20 and its error
		// in x21, and the aex fixture measured both on one call: the
		// success branch reads a number only the receiver's storage
		// holds, and the throw branch hands back a box the binding
		// releases. A non-final class's throwing method stays refused
		// with the rest of nonFinalClassThunkMember's exclusions.
		if !unsupportedNonFinalClassFunction(d) && (d.Verdict == swiftinterface.VerdictDirect || (g.nonFinalClassReceiverThunk(d) && ((!g.measureOnly || g.measureClassDispatch == classDispatchMethod) || g.nonFinalThrowingMethodAdmitted(d)))) && !d.IsStatic && !d.IsMutating &&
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
		if d.Verdict == swiftinterface.VerdictMutatingSelf && d.IsMutating && !d.IsStatic &&
			!d.IsThrows && !d.IsAsync && len(d.Results) == 0 &&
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
		if byBaseName[d.Name] > 1 {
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
	for _, name := range order {
		set := proposed[name]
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
	}
	if len(inits) == 0 {
		return ReceiverBinding{}, nil, false
	}
	typeName := receiverNominalName(inits[0])
	module := gr.manglingModule
	if module == "" {
		return ReceiverBinding{}, nil, false
	}
	kinds := g.manglingTypeKinds(module, typeName, nil)
	metadata, err := swiftmangle.MangleMetadataAccessor(module, typeName, gr.kind, kinds)
	if err != nil || g.Probe(metadata) != nil {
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
		initParams, initLabels, _, ok := g.receiverParamShapes(in.Params)
		if !ok {
			continue
		}
		initModule := g.manglingModuleOf(in)
		if initModule == "" {
			continue
		}
		initializer, err := swiftmangle.MangleInitializer(swiftmangle.Init{
			Module: initModule, Nominal: typeName, NominalKind: gr.kind,
			Labels: initLabels, Params: swiftParamTypes(in.Params),
			TypeKinds: g.manglingTypeKinds(module, typeName, swiftParamTypes(in.Params)),
			Throws:    in.IsThrows,
		})
		if err != nil || g.Probe(initializer) != nil {
			continue
		}
		initPlan := swiftcall.Plan{
			Symbol: initializer,
			Self:   swiftcall.SelfMetatype,
			Args:   planPlacements(initParams),
			// x21 is read only where the initializer's convention
			// puts an error there.
			Throws: in.IsThrows,
		}
		result, indirect, refuse := initResult(gr.isClass, in.ParentFrozen, initParams)
		if refuse != "" {
			continue
		}
		initPlan.Result = result
		initPlan.IndirectResult = indirect
		if indirect {
			initPlan.Result = swiftcall.ResultSpec{Kind: swiftcall.ResultNone}
		}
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
			GoName:       goName,
			PlanName:     planName,
			InitIdentity: declIdentity(vi.decl),
			Symbol:       vi.symbol,
			Params:       vi.initParams,
			Labels:       vi.initLabels,
			Plan:         vi.plan,
			Throws:       vi.decl.IsThrows,

			CallerDestroys: initializerCallerDestroys(vi.decl.Params),
		})
	}

	if len(initializers) == 0 {
		return ReceiverBinding{}, namingRefused, false
	}

	sort.Slice(initializers, func(i, j int) bool { return initializers[i].GoName < initializers[j].GoName })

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
		mb, ok := g.methodBinding(method, gr, typeName, goName)
		if !ok {
			continue
		}
		if voidMethod(mb) && len(g.voidWitnesses(properties)) == 0 {
			// A Void method with nothing to read back after the
			// call would be bound on the evidence that it did not
			// crash; see [voidMethod].
			continue
		}
		methods = append(methods, mb)
	}
	sort.Slice(methods, func(i, j int) bool { return methods[i].GoName < methods[j].GoName })
	if len(methods) == 0 && len(properties) == 0 && len(subscripts) == 0 && !gr.iterator {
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
	// A type the caller admitted takes the value-chain path, which is the
	// only path that admits a Void result, an UnsafeRawBufferPointer
	// parameter or a resilient struct answer. It is tried first and falls
	// through: a member of an admitted type that is none of those three is
	// still an ordinary method and must be bound as one.
	if g.valueChain(gr.name) {
		if mb, ok := g.valueChainMethodBinding(d, gr, typeName, goName); ok {
			return mb, true
		}
	}
	if isHashInto(d) {
		// hash(into:) is a Void method with an inout parameter, which
		// neither the receiver path nor the value chain admits; its
		// own arm is in hasher.go.
		return g.hashIntoMethodBinding(d, gr, typeName, goName)
	}
	params, labels, paramShapes, ok := g.receiverMethodParamShapes(d.Params)
	if !ok || len(d.Results) > 1 {
		return MethodBinding{}, false
	}
	if !receiverCallbackMethodAllowed(d) {
		return MethodBinding{}, false
	}
	// A Void result is the empty spelling, which the mangler writes as
	// the bare y before the argument tuple (valueChainMethodBinding
	// measured it on CryptoKit's update(bufferPointer:)).
	var result, swiftResult string
	if len(d.Results) == 1 {
		swiftResult = d.Results[0]
		result, ok = goType(swiftResult)
		if !ok {
			return MethodBinding{}, false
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
		return MethodBinding{}, false
	}
	if d.IsAsync {
		return g.asyncMethodBinding(d, gr, typeName, goName, params, labels, result)
	}
	fromExtension := d.Scope == swiftinterface.ScopeExtension
	module := g.manglingModuleOf(d)
	if fromExtension {
		module = g.extensionManglingModuleOf(d)
	}
	if module == "" {
		return MethodBinding{}, false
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
	})
	if err != nil {
		return MethodBinding{}, false
	}
	if d.ParentKind == swiftinterface.KindClass && !d.IsFinal && !d.ParentFinal {
		symbol = swiftdispatch.ThunkSymbol(symbol)
	}
	admittedThrowingThunk := g.nonFinalThrowingMethodAdmitted(d)
	if admittedThrowingThunk && g.Probe(symbol) != nil {
		return MethodBinding{}, false
	}
	if !admittedThrowingThunk && g.Probe(symbol) != nil &&
		!(d.ParentKind == swiftinterface.KindClass && !d.IsFinal && !d.ParentFinal) {
		return MethodBinding{}, false
	}
	return MethodBinding{
		GoName: goName, SwiftName: d.Name, Symbol: symbol,
		Params: params, Labels: labels, ParamShapes: paramShapes, Result: result,
		FromExtension: fromExtension, ManglingModule: module,
		Throws: d.IsThrows,
		Plan: swiftcall.Plan{
			Symbol: symbol,
			Self:   swiftcall.SelfPointer,
			Args:   planPlacements(params),
			Result: methodPlanResult(result),
			// x21 is read only where the callee's convention puts
			// an error there.
			Throws: d.IsThrows,
		},
	}, true
}

// methodPlanResult is the result convention of a receiver method: the one
// [planResult] gives a Go result type, or no result at all for a Void
// method, whose plan reads nothing back and whose effect is read through the
// receiver's own properties afterwards.
func methodPlanResult(goResult string) swiftcall.ResultSpec {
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
		if p.Name == "hashValue" || p.ValueResult != "" || g.hasExternalPropertyOracle(p) {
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
		return prefix + "init(" + strings.Join(parts, ", ") + ")"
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
			if d.Kind != swiftinterface.KindInit || d.Scope != swiftinterface.ScopeExtension || !d.ExtensionResolved || d.ExtensionModule != g.Module || d.ExtensionNominal != sel.Name {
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
	types := make([]string, len(params))
	labels := make([]string, len(params))
	shapes := make([]shape, len(params))
	for i, p := range params {
		if p.Escaping {
			return nil, nil, nil, false
		}
		t, ok := receiverParamType(p.Type)
		if !ok || p.InOut || (t != "int" && t != "int64" && t != "string" && t != "bool" && t != "float64" && t != "float32" && t != "OptionalInt") {
			return nil, nil, nil, false
		}
		if paramOwnershipReason(i, p) != "" {
			// An @in parameter is destroyed by the callee. The
			// receiver path has no way to say so, so the whole
			// wrapper is declined rather than one member bound with
			// the wrong ownership; see ownership.go.
			return nil, nil, nil, false
		}
		types[i], labels[i] = t, p.Label
	}
	return types, labels, shapes, true
}

// receiverParamType is the Go type of one initializer or method parameter
// of a receiver: [receiverGoType] plus Swift.Int?, which lowers to the
// generated OptionalInt.
//
// The two additions this slice made are placed exactly as the top-level
// shape path places them, and by the same measurements: a Float is the low
// 32 bits of the next s register (mixIntDoubleFloat, abiReturnFloat), and
// an Int? is two consecutive integer words, the payload first and a tag
// second that is 0 for .some and 1 for .none (g1mxOptionalInt, optionalShape
// in shape.go). What this path adds is expressing them on a receiver, whose
// initializer additionally carries the metatype in x20 and, for a resilient
// struct, the result buffer in x8; neither moves an argument register.
func receiverParamType(spelling string) (string, bool) {
	if t, ok := receiverGoType(spelling); ok {
		return t, true
	}
	switch strings.TrimSpace(spelling) {
	case "Swift.Int?", "Int?":
		return "OptionalInt", true
	}
	return "", false
}

// receiverGoType is [goType] plus String, which a wrapper's initializer,
// method or property may carry where a top-level binding always could.
//
// The wider set is the receiver path's alone. String is two consecutive
// integer words at +0 guaranteed — the caller builds the value, the callee
// neither retains nor releases it, and the caller releases after the call —
// and a String RESULT arrives at +1, so the reader copies the bytes out and
// then releases exactly once. Both conventions are the shape-driven path's,
// measured in B3b; what V1 adds is expressing them on a receiver, which is
// what a Foundation.URL built from a path and read back through .path needs.
func receiverGoType(spelling string) (string, bool) {
	if t, ok := goType(spelling); ok {
		return t, true
	}
	switch strings.TrimSpace(spelling) {
	case "Swift.Int64", "Int64":
		return "int64", true
	case "Swift.Int32", "Int32":
		return "int32", true
	case "Swift.Int16", "Int16":
		return "int16", true
	case "Swift.Int8", "Int8":
		return "int8", true
	case "Swift.UInt", "UInt":
		return "uint", true
	case "Swift.UInt64", "UInt64":
		return "uint64", true
	case "Swift.UInt32", "UInt32":
		return "uint32", true
	case "Swift.UInt16", "UInt16":
		return "uint16", true
	case "Swift.UInt8", "UInt8":
		return "uint8", true
	case "CoreFoundation.CGFloat", "CGFloat", "Foundation.TimeInterval", "TimeInterval":
		return "float64", true
	case "Swift.Float", "Float":
		return "float32", true
	case "Swift.String", "String":
		return "string", true
	}
	return "", false
}

// propertyGoType is receiverGoType plus the lowerings only a getter's result
// has: types that come back in the result registers but are not taken as an
// initializer or method parameter. Both the admission in propertyBinding and
// the reason receiverRefusalKind names read this one table, so a type cannot
// be admitted under one name and refused under another.
//
// The optional lowerings name the generated Go type rather than a Go scalar,
// and the ABI for each is recorded where it was measured:
//
//   - OptionalInt is Swift.Int?: a tag-word optional. The payload fills x0
//     and a tag in x1 is 1 for .none, 0 for .some (the same placement the
//     shape path reads for a top-level Int? result).
//   - OptionalString is Swift.String?: a spare-bit optional inside the
//     String's own two words. .some answers count-and-flags in x0 and the
//     object word in x1, which is never zero for a live String (a small or
//     empty String carries its discriminator there); .none answers x0 = 0,
//     x1 = 0. Measured with swiftc -O -emit-assembly, whose test for nil is
//     cmp x1, #0, and on the fixture in TestTypeLowerProperties.
//   - OptionalBool is Swift.Bool?: a spare-bit optional in ONE word. A Bool
//     takes only 0 and 1 in its byte, so .none is the byte 2, the first value
//     the payload cannot take (the placement optionalShape records for a
//     top-level Bool? and b3axOptionalBool measured). The getter answers it
//     in the low byte of x0 and nothing travels in x1.
//   - OptionalFloat64 is Swift.Double? (and CGFloat?, TimeInterval?): a
//     tag-word optional whose payload word is the Double's BITS. The getter
//     answers `fmov x0, d0; mov w1, #0` for .some and `mov x0, #0; mov w1,
//     #1` for .none; d0 carries nothing. Measured with swiftc -O
//     -emit-assembly on TlxOptFloat and in TestTypeLowerProperties; the
//     prediction it refuted (payload in d0, tag in x0) is the mutation arm
//     TL-10.
//   - OptionalFloat32 is Swift.Float?: five bytes packed in ONE word, the
//     Float's bits in the low four and the tag in byte 4 (.none is
//     0x1_0000_0000). Same measurement.
func propertyGoType(spelling string) (string, bool) {
	if t, ok := receiverGoType(spelling); ok {
		return t, true
	}
	switch strings.TrimSpace(spelling) {
	case "Swift.Int?", "Int?":
		return "OptionalInt", true
	case "Swift.String?", "String?":
		return "OptionalString", true
	case "Swift.Bool?", "Bool?":
		return "OptionalBool", true
	case "Swift.Double?", "Double?", "CoreFoundation.CGFloat?", "CoreGraphics.CGFloat?", "CGFloat?", "Foundation.TimeInterval?", "TimeInterval?":
		return "OptionalFloat64", true
	case "Swift.Float?", "Float?":
		return "OptionalFloat32", true
	}
	return "", false
}

// propertyEnumShape is the one property lowering propertyGoType cannot name
// from the spelling alone: a frozen no-payload enum declared at the top level
// of the bound module, or its optional. The shape is the one enumShape and
// optionalShape already measured for a top-level result — one word whose low
// byte is the case's declaration index, with the first index the enum does
// not use standing for .none — and the getter answers it in x0 with nothing
// in x1. Measured on the fixture (swiftc -O: `mov w0, #1` for EpxEnum.fixed
// = .beta, `mov w0, #3` for EpxEnum.never = nil) and read in both directions
// by TestEnumPropProperties.
//
// The spelling must be the module's own: enumShape matches by base name, and
// a property of SwiftUI typed SwiftUICore.Axis names a declaration this
// generator has not parsed, whose case order it therefore cannot know.
func (g *Generator) propertyEnumShape(spelling string) (shape, bool) {
	typ := strings.TrimSpace(spelling)
	base := strings.TrimSuffix(typ, "?")
	if i := strings.LastIndex(base, "."); i >= 0 {
		if base[:i] != g.Module {
			return shape{}, false
		}
	}
	s, reason := g.shapeOf(typ)
	if reason != "" {
		return shape{}, false
	}
	switch {
	case s.kind == shapeEnum:
		return s, true
	case s.kind == shapeOptional && s.spare && s.elems[0].kind == shapeEnum:
		return s, true
	}
	return shape{}, false
}

// propertyGoTypeSupported reports whether the Go type returned by
// [propertyGoType] is in the supported scalar, string, or optional result set
// for property bindings and receiver properties.
func propertyGoTypeSupported(goResult string) bool {
	switch goResult {
	case "int", "int64", "int32", "int16", "int8",
		"uint", "uint64", "uint32", "uint16", "uint8",
		"string", "bool", "float64", "float32",
		"OptionalInt", "OptionalString", "OptionalBool",
		"OptionalFloat64", "OptionalFloat32":
		return true
	default:
		return false
	}
}

// noreturnResultReason is the refusal for a getter whose result type is
// Swift.Never. cmd/sdkcensus marks the prefix unreachable.
const noreturnResultReason = "noreturn result: a Never-typed getter does not return; no call plan can read a result"

func (g *Generator) propertyBinding(d *swiftinterface.Decl, kind swiftmangle.Nominal, isClass bool) (PropertyBinding, bool) {
	pb, why := g.propertyBindingRefusal(d, kind, isClass)
	return pb, why == ""
}

// propertyBindingRefusal is [Generator.propertyBinding] with the reason it
// did not bind: "" when it did. The owned-value accounting reports the
// reason, because "the getter did not bind" named nothing a reader could
// act on.
func (g *Generator) propertyBindingRefusal(d *swiftinterface.Decl, kind swiftmangle.Nominal, isClass bool) (PropertyBinding, string) {
	if d.Name == "" || d.IsStatic || len(d.Results) != 1 {
		return PropertyBinding{}, "not an instance property with one result"
	}
	goResult, ok := propertyGoType(d.Results[0])
	enumResult, isEnum := g.propertyEnumShape(d.Results[0])
	if isEnum {
		goResult, ok = enumResult.goType, true
	}
	if !ok || (!isEnum && !propertyGoTypeSupported(goResult)) {
		// Not a scalar, a String, or a lowered Optional. The one other
		// shape with a measured lowering is a same-module resilient
		// struct read from a value-chain receiver, which comes back
		// through the indirect-result register the way a value-chain
		// method's result does.
		return g.ownedValuePropertyBinding(d, kind, isClass)
	}
	if d.Scope == swiftinterface.ScopeExtension {
		// [swiftmangle.Property] carries one module, so it cannot say
		// that the accessor mangles in one and the extended type is
		// declared in another — the difference an extension-context
		// component is written from. A property of an extension of the
		// same module would mangle correctly and one of a foreign or
		// retargeted extension would not, and nothing here can tell the
		// caller which it got, so both are refused.
		return PropertyBinding{}, "property of an extension; the accessor mangler carries one module"
	}
	module := g.manglingModuleOf(d)
	if module == "" {
		return PropertyBinding{}, "no mangling module for the parent type"
	}
	for _, accessor := range d.Accessors {
		if accessor == "_read" || accessor == "_modify" || accessor == "unsafeAddress" || accessor == "unsafeMutableAddress" {
			return PropertyBinding{}, "coroutine or addressor accessor " + accessor
		}
	}
	if g.propertyBindingVisit != nil {
		g.propertyBindingVisit(d)
	}
	hasGetter := len(d.Accessors) == 0
	hasSetter := len(d.Accessors) == 0 && (!d.IsLet || g.measureStoredLetAsSettable)
	for _, accessor := range d.Accessors {
		if accessor == "get" {
			hasGetter = true
		}
		if accessor == "set" {
			hasSetter = true
		}
	}
	// This slice measures an Int64 stored let: one constructor argument and
	// one getter result. A mutable Int64 property would also need its setter
	// parameter rendered as int64; keep that distinct shape refused. A
	// Float setter is measured (TestTypeLowerProperties) and admitted.
	if (goResult != "int" && goResult != "bool" && goResult != "float64" && goResult != "float32") && hasSetter {
		return PropertyBinding{}, "a setter on a " + goResult + " property is unmeasured"
	}
	if !hasGetter {
		return PropertyBinding{}, "no getter accessor"
	}
	kinds := g.manglingTypeKinds(module, d.ParentType, d.Results)
	getter, err := swiftmangle.MangleAccessor(swiftmangle.Property{Module: module, Nominal: d.ParentType, NominalKind: kind, Name: d.Name, Type: d.Results[0], TypeKinds: kinds}, swiftmangle.Get)
	if err != nil {
		return PropertyBinding{}, "getter mangler: " + err.Error()
	}
	if isClass && !d.IsFinal && !d.ParentFinal {
		getter = swiftdispatch.ThunkSymbol(getter)
	}
	if err := g.Probe(getter); err != nil && !(isClass && !d.IsFinal && !d.ParentFinal) {
		return PropertyBinding{}, "getter symbol " + getter + " did not probe: " + err.Error()
	}
	var setter string
	if hasSetter {
		setter, err = swiftmangle.MangleAccessor(swiftmangle.Property{Module: module, Nominal: d.ParentType, NominalKind: kind, Name: d.Name, Type: d.Results[0], TypeKinds: kinds}, swiftmangle.Set)
		if err != nil {
			return PropertyBinding{}, "setter mangler: " + err.Error()
		}
		if isClass && !d.IsFinal && !d.ParentFinal {
			setter = swiftdispatch.ThunkSymbol(setter)
		}
		if err := g.Probe(setter); err != nil && !(isClass && !d.IsFinal && !d.ParentFinal) {
			return PropertyBinding{}, "setter symbol " + setter + " did not probe: " + err.Error()
		}
	}
	// A String getter answers in TWO registers: the count-and-flags word in
	// x0 and the object word in x1. A plan that declared one would read
	// x0 alone and hand the reader a nil object.
	resultSpec := swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0, Count: 1}
	if goResult == "string" || goResult == "OptionalInt" || goResult == "OptionalString" || goResult == "OptionalFloat64" {
		// An Int? getter answers in two registers as well: the payload
		// in x0 and, because an Int has no spare bits to hold it, a
		// tag in x1 that is 1 for .none. Measured on the fixture in
		// TestTypeLowerProperties, both directions. A Double? is the
		// same two integer words with the Double's bits in x0; a
		// Float? is one word and keeps Count 1.
		resultSpec.Count = 2
	} else if goResult == "float64" || goResult == "float32" {
		resultSpec.Kind = swiftcall.ResultFloat
	}
	pb := PropertyBinding{Identity: declIdentity(d), Name: d.Name, GoName: exportedName(d.Name), Getter: getter, Setter: setter, Type: goResult, SwiftType: strings.TrimSpace(d.Results[0]), HasSetter: hasSetter, IsComputed: len(d.Accessors) > 0,
		GetterPlan: swiftcall.Plan{
			Symbol: getter,
			Self:   swiftcall.SelfPointer,
			Result: resultSpec,
		},
	}
	if isEnum || goResult == "string" || goResult == "int64" || goResult == "int32" || goResult == "int16" || goResult == "int8" || goResult == "uint" || goResult == "uint64" || goResult == "uint32" || goResult == "uint16" || goResult == "uint8" || goResult == "OptionalInt" || goResult == "OptionalString" || goResult == "OptionalBool" || goResult == "OptionalFloat64" || goResult == "OptionalFloat32" {
		// Setters for unmeasured scalar widths stay unmeasured, and so
		// does a setter taking an optional: what the getter answers
		// in two result registers the setter takes in x0 and x1, and
		// that half has not been measured. An enum setter takes the
		// case index in x0, which is not measured either.
		pb.HasSetter, pb.Setter, hasSetter = false, "", false
	}
	if hasSetter {
		setterArg := swiftcall.ArgSpec{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1}
		switch goResult {
		case "float64":
			setterArg.Kind = swiftcall.KindFloat
		case "float32":
			// A Float travels in s0, the low 32 bits of v0, as the
			// getter answers it; the setter takes the same
			// placement. Measured on the fixture in
			// TestTypeLowerProperties, both directions, against a
			// widened Double in the same register (reads 0) and an
			// Int in x0 (reads the stale s0).
			setterArg.Kind, setterArg.Width, setterArg.Align = swiftcall.KindFloat, 4, 4
		}
		pb.SetterPlan = swiftcall.Plan{
			Symbol: setter,
			Self:   swiftcall.SelfPointer,
			Args:   []swiftcall.ArgSpec{setterArg},
		}
	}
	return pb, ""
}

func (g *Generator) subscriptBinding(d *swiftinterface.Decl, kind swiftmangle.Nominal, isClass bool) (SubscriptBinding, bool) {
	if len(d.Results) != 1 || strings.TrimSpace(d.Results[0]) != "Swift.Int" || d.Scope == swiftinterface.ScopeExtension {
		return SubscriptBinding{}, false
	}
	indices := make([]string, len(d.Params))
	labels := make([]string, len(d.Params))
	for i, p := range d.Params {
		t, ok := receiverGoType(p.Type)
		if !ok || (t != "int" && t != "bool") || p.InOut {
			return SubscriptBinding{}, false
		}
		indices[i], labels[i] = t, p.Label
	}
	module := g.manglingModuleOf(d)
	if module == "" {
		return SubscriptBinding{}, false
	}
	sub := swiftmangle.Subscript{Module: module, Nominal: d.ParentType, NominalKind: kind, Indices: swiftParamTypes(d.Params), Labels: labels, Value: d.Results[0]}
	getter, err := swiftmangle.MangleSubscript(sub, swiftmangle.Get)
	if err != nil {
		return SubscriptBinding{}, false
	}
	if isClass && !d.IsFinal && !d.ParentFinal {
		getter = swiftdispatch.ThunkSymbol(getter)
	}
	if g.Probe(getter) != nil && !(isClass && !d.IsFinal && !d.ParentFinal) {
		return SubscriptBinding{}, false
	}
	setter := ""
	hasSetter := len(d.Accessors) == 0
	for _, a := range d.Accessors {
		if a == "set" {
			hasSetter = true
		}
		if a == "_read" || a == "_modify" {
			return SubscriptBinding{}, false
		}
	}
	if hasSetter {
		setter, err = swiftmangle.MangleSubscript(sub, swiftmangle.Set)
		if err != nil {
			return SubscriptBinding{}, false
		}
		if isClass && !d.IsFinal && !d.ParentFinal {
			setter = swiftdispatch.ThunkSymbol(setter)
		}
		if g.Probe(setter) != nil && !(isClass && !d.IsFinal && !d.ParentFinal) {
			return SubscriptBinding{}, false
		}
	}
	return SubscriptBinding{GoName: "At", Indices: indices, Getter: getter, Setter: setter, Type: "int", HasSetter: hasSetter,
		GetterPlan: swiftcall.Plan{Symbol: getter, Self: swiftcall.SelfPointer, Args: planPlacements(indices), Result: planResult("int")},
		SetterPlan: swiftcall.Plan{Symbol: setter, Self: swiftcall.SelfPointer, Args: append([]swiftcall.ArgSpec{{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1}}, shiftPlanPlacements(planPlacements(indices))...)}}, true
}

// swiftParamTypes is the spelling the mangler reads for each parameter: the
// interface's type with the ownership modifier put back in front of it.
//
// The modifier is trimmed from Param.Type at parse time and recorded in
// Param.Ownership, and the mangler needs it: __shared carries h and __owned
// and consuming carry n, after the parameter's own type and before the tuple
// separator, where inout carries z. borrowing carries nothing and is
// deliberately not passed on. Measured against the compiler in
// TestV1OwnershipMarkerAgainstTheCompiler.
//
// This is the difference between naming Foundation.URL's file-path
// initializer and naming nothing: the h-carrying spelling resolves in
// Foundation and the h-less one resolves to nothing.
func swiftParamTypes(params []swiftinterface.Param) []string {
	out := make([]string, len(params))
	for i, p := range params {
		out[i] = p.Type
		if p.Escaping {
			out[i] = "@escaping " + out[i]
		}
		switch p.Ownership {
		case "__shared", "__owned", "consuming":
			out[i] = p.Ownership + " " + p.Type
		}
	}
	return out
}

// goType maps a Swift type spelling to the Go type a binding uses for it.
//
// The map is short on purpose. Int and Bool are the two types that travel in a
// general-purpose register with no construction, no destruction and no witness
// table, which is the whole of what the direct path has measured.
func goType(spelling string) (string, bool) {
	switch strings.TrimSpace(spelling) {
	case "Swift.Int", "Int":
		return "int", true
	case "Swift.Bool", "Bool":
		return "bool", true
	case "Swift.Double", "Double":
		return "float64", true
	}
	return "", false
}

// planForBinding builds the call plan for one top-level binding. Arguments
// are placed exactly as the carrier assigns them: integer words fill x0-x7
// then the stack, floating-point words fill v0-v7 then the stack, each file
// consumed independently in source order. The plan is framework-neutral: it
// names the symbol and the ABI facts, never a module or a declaration.
func planForBinding(bind Binding) swiftcall.Plan {
	return swiftcall.Plan{
		Symbol: bind.Symbol,
		Args:   planPlacements(bind.Params),
		Result: planResult(bind.Result),
	}
}

// planResult is the result convention for a Go result type.
func planResult(goResult string) swiftcall.ResultSpec {
	switch goResult {
	case "float64":
		return swiftcall.ResultSpec{Kind: swiftcall.ResultFloat, Reg: 0}
	default: // int, bool
		return swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0}
	}
}

// planPlacements assigns one ArgSpec per Go parameter type, in source order,
// using the carrier's exact placement rule.
func planPlacements(params []string) []swiftcall.ArgSpec {
	// The stack area is packed to the natural alignment of each value,
	// as [alloc.place] packs it: for the word-wide types every slot
	// begins at a word, and a Float that spills takes the next four
	// aligned bytes rather than a whole word.
	var ints, floats, stack int
	spill := func(spec *swiftcall.ArgSpec, words int) {
		offset := alignUp(stack, spec.Align)
		spec.Stack = offset / 8
		spec.StackByte = offset % 8
		stack = offset + spec.Width*words
	}
	out := make([]swiftcall.ArgSpec, len(params))
	for i, t := range params {
		spec := swiftcall.ArgSpec{Width: 8, Align: 8, Reg: -1, Stack: -1}
		switch t {
		case "float64":
			spec.Kind = swiftcall.KindFloat
			if floats < 8 {
				spec.Reg = floats
				floats++
			} else {
				spill(&spec, 1)
			}
		case "float32":
			// A Float is the low 32 bits of one s register, consuming
			// one index of the float file the way a Double does:
			// mixIntDoubleFloat(Int, Double, Float) is x0, d0, s1.
			// It is the placement the shape path gives a top-level
			// Float (shape.go: width 4, align 4, KindFloat).
			spec.Kind = swiftcall.KindFloat
			spec.Width, spec.Align = 4, 4
			if floats < 8 {
				spec.Reg = floats
				floats++
			} else {
				spill(&spec, 1)
			}
		case "OptionalInt":
			// An Int? is two consecutive integer words, the payload
			// first and the tag second (0 = .some, 1 = .none), the
			// same two words the shape path places for a top-level
			// Int? parameter (optionalShape: words 2, noneTag 1).
			spec.Kind = swiftcall.KindInt
			spec.Count = 2
			if ints+2 <= 8 {
				spec.Reg = ints
				ints += 2
			} else {
				spill(&spec, 2)
			}
		case "string", "*CallbackStringVoid":
			// A String and an escaping String callback each occupy two
			// consecutive integer words. The callback carries its function
			// pointer first and its reference-counted context second.
			spec.Kind = swiftcall.KindInt
			spec.Count = 2
			if ints+2 <= 8 {
				spec.Reg = ints
				ints += 2
			} else {
				spill(&spec, 2)
			}
		default: // int, bool
			spec.Kind = swiftcall.KindInt
			if ints < 8 {
				spec.Reg = ints
				ints++
			} else {
				spill(&spec, 1)
			}
		}
		out[i] = spec
	}
	return out
}

func shiftPlanPlacements(in []swiftcall.ArgSpec) []swiftcall.ArgSpec {
	for i := range in {
		if in[i].Reg >= 0 {
			in[i].Reg++
		}
		if in[i].Stack >= 0 {
			in[i].Stack++
		}
	}
	return in
}

// planVar is the generated variable holding one call plan.
func planVar(goName string) string {
	return "plan" + goName
}

// protocolVar is the generated handle field holding one protocol descriptor.
func protocolVar(goName string) string {
	return "proto" + goName
}

func declName(d *swiftinterface.Decl) string {
	if d.Name != "" {
		return d.Name
	}
	return "(unnamed " + string(d.Kind) + ")"
}

// goIdentifier reports whether name can be used to build a Go identifier. A
// Swift operator such as == parses as a declaration name and cannot.
func goIdentifier(name string) bool {
	if name == "" {
		return false
	}
	for i, r := range name {
		if r == '_' || unicode.IsLetter(r) || (i > 0 && unicode.IsDigit(r)) {
			continue
		}
		return false
	}
	return true
}

// exportedName upper-cases the first letter of a Swift declaration name.
func exportedName(name string) string {
	r := []rune(name)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

// receiverGoName flattens a nested Swift nominal into one Go identifier.
// Dots carry nesting in Swift source but are selectors in Go source, so they
// cannot survive inside a generated type or symbol field name.
func receiverGoName(name string) string {
	parts := strings.Split(name, ".")
	for i := range parts {
		parts[i] = exportedName(parts[i])
	}
	return strings.Join(parts, "")
}

func (g *Generator) emitPackage(pkg string, res *Result) ([]byte, error) {
	for _, receiver := range res.Receivers {
		for _, in := range receiver.initializers() {
			if _, err := receiverInitWords(receiver.IsClass, in.Plan); err != nil {
				return nil, fmt.Errorf("emit %s: %w", in.GoName, err)
			}
		}
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, "// Code generated by swiftgen. DO NOT EDIT.\n\n")
	fmt.Fprintf(&b, "// Package %s binds the Swift module %s.\n//\n", pkg, g.Module)
	fmt.Fprintf(&b, "// Importing the package loads nothing. [Open] resolves one image and\n")
	fmt.Fprintf(&b, "// every symbol the package calls in it, and returns the [Handle] whose\n")
	fmt.Fprintf(&b, "// methods those calls are. A missing image, a missing symbol or a\n")
	fmt.Fprintf(&b, "// missing version is an error from Open, never a panic at import.\n")
	fmt.Fprintf(&b, "package %s\n\n", pkg)

	b.WriteString("import (\n")
	if packageUsesAsync(res) {
		b.WriteString("\t\"context\"\n")
	}
	if packageUsesCallbackValue(res) {
		b.WriteString("\t\"errors\"\n")
	}
	b.WriteString("\t\"fmt\"\n")
	// An owned value's getters need what a receiver property's do: the
	// float renderer for a Double or Float answer and swiftstring for a
	// String one. The predicates below read receivers and bindings, so
	// the owned values are asked beside them.
	ownedFloat := ownedPropertiesUse(res, "float64", "float32")
	if packageUsesFloat(res) || packageUsesFloat32Render(res) || ownedFloat || len(res.Receivers) > 0 || (packageUsesRuntime(res) && len(handleSymbols(res)) > 0) {
		if packageUsesFloat(res) || packageUsesFloat32Render(res) || ownedFloat {
			b.WriteString("\t\"math\"\n\t\"strconv\"\n")
		}
		if len(res.Receivers) > 0 || (packageUsesRuntime(res) && len(handleSymbols(res)) > 0) {
			b.WriteString("\t\"strings\"\n")
		}
	}
	if len(res.Receivers) > 0 || packageUsesKeepAlive(res) || packageUsesUnsafe(res) {
		b.WriteString("\t\"runtime\"\n")
	}
	b.WriteString("\t\"sync/atomic\"\n")
	if packageUsesUnsafe(res) {
		b.WriteString("\t\"unsafe\"\n")
	}
	b.WriteString("\n\t\"github.com/tmc/swiftgo/swiftcall\"\n")
	if packageUsesClosure(res) || packageUsesEscaping(res) {
		b.WriteString("\t\"github.com/tmc/swiftgo/swiftclosure\"\n")
	}
	if packageUsesObjC(res) || packageUsesBlock(res) || packageUsesDelegate(res) {
		b.WriteString("\t\"github.com/tmc/swiftgo/swiftobjc\"\n")
	}
	// Even a nonthrowing scalar async binding opens the concurrency runtime.
	if packageUsesRuntime(res) || packageUsesAsync(res) {
		b.WriteString("\t\"github.com/tmc/swiftgo/swiftruntime\"\n")
	}
	if packageUsesArray(res) {
		b.WriteString("\t\"github.com/tmc/swiftgo/swiftarray\"\n")
	}
	if packageUsesExistential(res) {
		b.WriteString("\t\"github.com/tmc/swiftgo/swiftexistential\"\n")
	}
	if packageUsesOpaque(res) {
		b.WriteString("\t\"github.com/tmc/swiftgo/swiftopaque\"\n")
	}
	if packageUsesHashed(res) {
		b.WriteString("\t\"github.com/tmc/swiftgo/swifthashed\"\n")
	}
	if packageUsesString(res) || ownedPropertiesUse(res, "string", "OptionalString") {
		b.WriteString("\t\"github.com/tmc/swiftgo/swiftstring\"\n")
	}
	b.WriteString(")\n\n")

	if packageUsesFloat(res) || ownedPropertiesUse(res, "float64") {
		b.WriteString("// swiftFloat renders a Double the way Swift's print does, so the\n")
		b.WriteString("// differential compares a Go value against a Swift one byte for byte.\n")
		b.WriteString("//\n")
		b.WriteString("// Swift's Double.description leaves fixed notation for exponent\n")
		b.WriteString("// notation at the two ends of a band, so the same switch is made\n")
		b.WriteString("// here: above 2^53, and below 1e-4 without being zero. The upper\n")
		b.WriteString("// end is a power of two rather than of ten because it is where a\n")
		b.WriteString("// Double's ulp passes 1, past which fixed notation would claim\n")
		b.WriteString("// digits the value does not carry. Go's 'g' cannot stand in for\n")
		b.WriteString("// it, holding fixed notation until 1e21.\n")
		b.WriteString("func swiftFloat(v float64) string {\n")
		b.WriteString("\tif math.IsNaN(v) { return \"nan\" }\n")
		b.WriteString("\tif math.IsInf(v, 1) { return \"inf\" }\n")
		b.WriteString("\tif math.IsInf(v, -1) { return \"-inf\" }\n")
		b.WriteString("\tif a := math.Abs(v); v != 0 && (a > 1<<53 || a < 1e-4) {\n")
		b.WriteString("\t\treturn strconv.FormatFloat(v, 'e', -1, 64)\n")
		b.WriteString("\t}\n")
		b.WriteString("\ts := strconv.FormatFloat(v, 'f', -1, 64)\n")
		b.WriteString("\tif !strings.Contains(s, \".\") { s += \".0\" }\n")
		b.WriteString("\treturn s\n}\n\n")
	}

	if packageUsesVector(res) {
		b.WriteString("// swiftSIMD4Float renders a four-lane float vector the way Swift's print\n")
		b.WriteString("// does, lane 0 first, so the differential compares the whole register.\n")
		b.WriteString("//\n")
		b.WriteString("// A lane renders exactly as a bare Float does, exponent band included:\n")
		b.WriteString("// exponent notation above 1<<24 and below 1e-4. See swiftFloat32.\n")
		b.WriteString("func swiftSIMD4Float(v [4]float32) string {\n")
		b.WriteString("\tparts := make([]string, len(v))\n")
		b.WriteString("\tfor i, lane := range v {\n")
		b.WriteString("\t\tswitch f := float64(lane); {\n")
		b.WriteString("\t\tcase math.IsNaN(f):\n\t\t\tparts[i] = \"nan\"\n")
		b.WriteString("\t\tcase math.IsInf(f, 1):\n\t\t\tparts[i] = \"inf\"\n")
		b.WriteString("\t\tcase math.IsInf(f, -1):\n\t\t\tparts[i] = \"-inf\"\n")
		b.WriteString("\t\tcase lane != 0 && (float32(math.Abs(f)) > 1<<24 || float32(math.Abs(f)) < 1e-4):\n")
		b.WriteString("\t\t\tparts[i] = strconv.FormatFloat(f, 'e', -1, 32)\n")
		b.WriteString("\t\tdefault:\n")
		b.WriteString("\t\t\tparts[i] = strconv.FormatFloat(f, 'f', -1, 32)\n")
		b.WriteString("\t\t\tif !strings.Contains(parts[i], \".\") { parts[i] += \".0\" }\n")
		b.WriteString("\t\t}\n\t}\n")
		b.WriteString("\treturn \"SIMD4<Float>(\" + strings.Join(parts, \", \") + \")\"\n}\n\n")
	}

	if packageUsesFloat32Render(res) || ownedPropertiesUse(res, "float32") {
		b.WriteString("// swiftFloat32 renders a Float the way Swift's print does, at Float's own\n")
		b.WriteString("// precision: formatting it as a Double prints the error the widening\n")
		b.WriteString("// introduced.\n")
		b.WriteString("//\n")
		b.WriteString("// Swift's Float.description leaves fixed notation for exponent notation\n")
		b.WriteString("// at the two ends of the band, and Float's band is not Double's: the\n")
		b.WriteString("// upper end is 1<<24, past which a Float's ulp exceeds 1 and fixed\n")
		b.WriteString("// notation would claim digits the value does not carry. Go's 'g' cannot\n")
		b.WriteString("// stand in for it, holding fixed notation until 1e21. The lower end is\n")
		b.WriteString("// 1e-4, and the comparison is made in float32 so that the nearest Float\n")
		b.WriteString("// to 1e-4, which is below 1e-4 as a Double, still renders fixed the way\n")
		b.WriteString("// Swift renders it.\n")
		b.WriteString("func swiftFloat32(v float32) string {\n")
		b.WriteString("\tf := float64(v)\n")
		b.WriteString("\tif math.IsNaN(f) { return \"nan\" }\n")
		b.WriteString("\tif math.IsInf(f, 1) { return \"inf\" }\n")
		b.WriteString("\tif math.IsInf(f, -1) { return \"-inf\" }\n")
		b.WriteString("\tif a := float32(math.Abs(f)); v != 0 && (a > 1<<24 || a < 1e-4) {\n")
		b.WriteString("\t\treturn strconv.FormatFloat(f, 'e', -1, 32)\n")
		b.WriteString("\t}\n")
		b.WriteString("\ts := strconv.FormatFloat(f, 'f', -1, 32)\n")
		b.WriteString("\tif !strings.Contains(s, \".\") { s += \".0\" }\n")
		b.WriteString("\treturn s\n}\n\n")
	}

	if packageUsesBoolWord(res) {
		b.WriteString("// boolWord is the word a Bool travels in: Swift reads the low bit and\n")
		b.WriteString("// leaves the rest of the register alone.\n")
		b.WriteString("func boolWord(v bool) uintptr {\n\tif v { return 1 }\n\treturn 0\n}\n\n")
	}

	g.emitHandle(&b, pkg, res)
	g.emitCallbackTypes(&b, pkg, res)
	g.emitBlockTypes(&b, pkg, res)
	g.emitDelegateTypes(&b, pkg, res)

	for _, m := range res.Metadata {
		emitPlan(&b, planVar("Metadata"+m.GoName), m.Plan)
	}
	for _, v := range res.OwnedValues {
		emitPlan(&b, planVar("OwnedMetadata"+v.GoName), v.MetadataPlan)
		if receiverNamed(res.Receivers, v.GoName) {
			continue
		}
		for _, property := range v.Properties {
			emitPlan(&b, planVar(v.GoName+property.GoName+"Getter"), property.GetterPlan)
		}
	}
	for _, bind := range res.Bound {
		if bind.Async {
			emitAsyncPlan(&b, planVar(bind.GoName), bind.AsyncPlan)
			continue
		}
		emitPlan(&b, planVar(bind.GoName), bind.Plan)
	}
	if packageUsesHashInto(res) {
		// The two stdlib calls around every bound hash(into:), emitted
		// once: the plans are the same for every receiver.
		emitPlan(&b, planVar(hasherInitPlanName), hasherInitPlan())
		emitPlan(&b, planVar(hasherFinalizePlanName), hasherFinalizePlan())
	}
	for _, receiver := range res.Receivers {
		emitPlan(&b, planVar(receiver.GoName+"Metadata"), receiver.MetadataPlan)
		for _, in := range receiver.initializers() {
			emitPlan(&b, planVar(in.PlanName), in.Plan)
		}
		for _, method := range receiver.Methods {
			if method.Async {
				emitAsyncPlan(&b, planVar(receiver.GoName+method.GoName), method.AsyncPlan)
				continue
			}
			emitPlan(&b, planVar(receiver.GoName+method.GoName), method.Plan)
		}
		for _, property := range receiver.Properties {
			emitPlan(&b, planVar(receiver.GoName+property.GoName+"Getter"), property.GetterPlan)
			if property.HasSetter {
				emitPlan(&b, planVar(receiver.GoName+property.GoName+"Setter"), property.SetterPlan)
			}
		}
		for _, subscript := range receiver.Subscripts {
			emitPlan(&b, planVar(receiver.GoName+subscript.GoName+"Getter"), subscript.GetterPlan)
			if subscript.HasSetter {
				emitPlan(&b, planVar(receiver.GoName+subscript.GoName+"Setter"), subscript.SetterPlan)
			}
		}
	}

	g.emitValueTypes(&b, res)
	g.emitOwnedValues(&b, pkg, res)
	g.emitGenericValues(&b, pkg, res)
	g.emitOwnedClasses(&b, pkg, res)
	g.emitArrayHelpers(&b, res)
	g.emitExistentialTypes(&b, pkg, res)
	g.emitOpaqueTypes(&b, pkg, res)

	for _, bind := range res.Bound {
		if bind.Async {
			g.emitAsyncFunc(&b, pkg, bind)
			continue
		}
		g.emitFunc(&b, pkg, bind)
	}
	for _, receiver := range res.Receivers {
		g.emitReceiver(&b, pkg, receiver)
	}
	g.emitIterators(&b, pkg, res)
	for _, ob := range res.ObjC {
		g.emitObjCFunc(&b, pkg, ob)
	}

	if len(res.Refused) > 0 {
		b.WriteString("// Declarations this package does not bind, and why. Each is a\n")
		b.WriteString("// declaration the generator understood well enough to decline; a call\n")
		b.WriteString("// for one of them would be a guess.\n//\n")
		for _, r := range sortedRefusals(res.Refused) {
			fmt.Fprintf(&b, "//\t%s: %s\n", r.Name, r.Reason)
		}
	}

	src, err := format.Source(b.Bytes())
	if err != nil {
		return nil, fmt.Errorf("format generated package %s: %w", pkg, err)
	}
	return src, nil
}

// sortedRefusals orders the refusal comment block so that regenerating an
// unchanged module produces an unchanged file.
func sortedRefusals(in []Refusal) []Refusal {
	out := append([]Refusal(nil), in...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].Reason < out[j].Reason
	})
	return out
}

// handleSymbol is one symbol the handle resolves: the mangled name in the
// image and the Handle field its address is stored in.
type handleSymbol struct{ name, field string }

// handleSymbols lists every symbol a generated package resolves, in the order
// Open resolves them, so that the fields and the resolution table cannot drift
// apart.
func handleSymbols(res *Result) []handleSymbol {
	var out []handleSymbol
	if packageUsesHashInto(res) {
		// libswiftCore's, not the image's: Open resolves a $ss symbol
		// through the runtime.
		out = append(out, handleSymbol{hasherInitSymbol, symbolVar(hasherInitPlanName)}, handleSymbol{hasherFinalizeSymbol, symbolVar(hasherFinalizePlanName)})
	}
	for _, m := range res.Metadata {
		out = append(out, handleSymbol{m.Symbol, symbolVar("Metadata" + m.GoName)})
	}
	for _, v := range res.OwnedValues {
		out = append(out, handleSymbol{v.Metadata, symbolVar("OwnedMetadata" + v.GoName)})
		if receiverNamed(res.Receivers, v.GoName) {
			continue
		}
		for _, property := range v.Properties {
			out = append(out, handleSymbol{property.Getter, symbolVar(v.GoName + property.GoName + "Getter")})
		}
	}
	for _, bind := range res.Bound {
		out = append(out, handleSymbol{bind.Symbol, symbolVar(bind.GoName)})
		if bind.Async {
			// Both symbols, resolved in one table. The frame size
			// lives only in the second one.
			out = append(out, handleSymbol{bind.AsyncPointer, asyncPointerVar(bind.GoName)})
		}
	}
	for _, receiver := range res.Receivers {
		out = append(out, handleSymbol{receiver.Metadata, symbolVar(receiver.GoName + "Metadata")})
		for _, in := range receiver.initializers() {
			out = append(out, handleSymbol{in.Symbol, symbolVar(in.PlanName)})
		}
		for _, method := range receiver.Methods {
			out = append(out, handleSymbol{method.Symbol, symbolVar(receiver.GoName + method.GoName)})
			if method.Async {
				// Both symbols, resolved in one table. The frame
				// size lives only in the second one.
				out = append(out, handleSymbol{method.AsyncPointer, asyncPointerVar(receiver.GoName + method.GoName)})
			}
		}
		for _, property := range receiver.Properties {
			out = append(out, handleSymbol{property.Getter, symbolVar(receiver.GoName + property.GoName + "Getter")})
			if property.HasSetter {
				out = append(out, handleSymbol{property.Setter, symbolVar(receiver.GoName + property.GoName + "Setter")})
			}
		}
		for _, subscript := range receiver.Subscripts {
			out = append(out, handleSymbol{subscript.Getter, symbolVar(receiver.GoName + subscript.GoName + "Getter")})
			if subscript.HasSetter {
				out = append(out, handleSymbol{subscript.Setter, symbolVar(receiver.GoName + subscript.GoName + "Setter")})
			}
		}
	}
	return out
}

// emitHandle writes the handle contract: the type that owns the image, the
// Swift runtime and every resolved symbol; the Open that resolves them; and
// the one check every call, constructor and owned value is refused by.
//
// Nothing here runs at import. A generated package that resolved a symbol in
// an init would report a missing image by panicking in a package the caller
// only imported, which is the failure this shape exists to remove.
func (g *Generator) emitHandle(b *bytes.Buffer, pkg string, res *Result) {
	builders := arrayBuilderShapes(res)
	symbols := handleSymbols(res)

	b.WriteString("// A Handle is one open image, the Swift runtime state that goes with it,\n")
	b.WriteString("// and every symbol this package calls. The package's calls and\n")
	b.WriteString("// constructors are its methods: there are no package-level symbols, so\n")
	b.WriteString("// two handles over the same image share nothing.\n")
	b.WriteString("//\n")
	b.WriteString("// One rule governs every operation, and it is the only one:\n")
	b.WriteString("//\n")
	b.WriteString("//\tan operation is refused unless the handle it runs on still holds the\n")
	b.WriteString("//\tgeneration it was opened with, and every value it touches was created\n")
	b.WriteString("//\tby that same handle in that same generation.\n")
	b.WriteString("//\n")
	b.WriteString("// [Open] takes a generation no other handle in the process holds and\n")
	b.WriteString("// [Handle.Close] drops it. A call after Close, a new value after Close, a\n")
	b.WriteString("// value handed to another handle and a value outliving the handle that\n")
	b.WriteString("// owns it are all that one check failing, reported as\n")
	b.WriteString("// [swiftcall.ErrClosed] or [swiftcall.ErrForeignHandle]. A second Close\n")
	b.WriteString("// finds the generation already dropped and reports nothing.\n")
	b.WriteString("//\n")
	b.WriteString("// A Handle is not safe for concurrent use.\n")
	b.WriteString("type Handle struct {\n")
	b.WriteString("\timage *swiftcall.Image\n")
	if packageUsesRuntime(res) {
		b.WriteString("\truntime *swiftruntime.Runtime\n")
	}
	if packageUsesAsync(res) {
		b.WriteString("\t// async holds the Swift concurrency entry points every async\n")
		b.WriteString("\t// call needs. They are resolved at Open, where a missing one is\n")
		b.WriteString("\t// an error a caller can see, rather than at the first call.\n")
		b.WriteString("\tasync *swiftcall.AsyncRuntime\n")
	}
	for _, w := range res.Witnesses {
		fmt.Fprintf(b, "\t%s swiftruntime.Protocol\n", protocolVar(w.GoName))
	}
	b.WriteString("\tgen uint64\n")
	if packageUsesCallbackValue(res) {
		b.WriteString("\t// callbacks are the callback values this handle issued: escaping\n")
		b.WriteString("\t// Swift closures and Objective-C blocks. Each outlives the call it\n")
		b.WriteString("\t// was passed to, so Close has to revoke it: nothing else will.\n")
		b.WriteString("\tcallbacks []callback\n")
	}
	for _, s := range symbols {
		fmt.Fprintf(b, "\t%s uintptr\n", s.field)
	}
	for _, s := range builders {
		fmt.Fprintf(b, "\t%s *swiftarray.Builder\n", arrayBuilderVar(s))
	}
	for _, s := range existentialShapes(res) {
		fmt.Fprintf(b, "\t%s *swiftexistential.Builder\n", existentialBuilderVar(s))
	}
	for _, bind := range opaqueBindings(res) {
		fmt.Fprintf(b, "\t%s *swiftopaque.Function\n", opaqueFunctionVar(bind))
	}
	b.WriteString("}\n\n")

	b.WriteString("// handleGen hands out one generation per open. A generation is never\n")
	b.WriteString("// reused, so a value cannot be mistaken for a later handle's.\n")
	b.WriteString("var handleGen atomic.Uint64\n\n")

	b.WriteString("// libraryPath is the image every symbol was resolved against at generation\n")
	b.WriteString("// time. It is the argument Open expects; it is not opened by this package\n")
	b.WriteString("// on its own account.\n")
	fmt.Fprintf(b, "const libraryPath = %q\n\n", g.Library)

	b.WriteString("// minimumMacOS is the deployment target this package was generated for.\n")
	b.WriteString("// Availability was decided against it at generation time, which decides\n")
	b.WriteString("// what is bound and nothing about the host that runs it; Open compares it\n")
	b.WriteString("// with the running system before it loads anything.\n")
	fmt.Fprintf(b, "const minimumMacOS = %q\n\n", g.MinimumMacOS)

	b.WriteString("// Open loads the image at path and resolves every symbol this package\n")
	b.WriteString("// calls in it. A host older than the deployment target, a missing image,\n")
	b.WriteString("// and a missing symbol are errors here; this package does no image or\n")
	b.WriteString("// runtime work anywhere else.\n")
	b.WriteString("func Open(path string) (*Handle, error) {\n")
	b.WriteString("\tif err := swiftcall.RequireMacOS(minimumMacOS); err != nil {\n")
	fmt.Fprintf(b, "\t\treturn nil, fmt.Errorf(%q, err)\n", pkg+": open: %w")
	b.WriteString("\t}\n")
	b.WriteString("\timage, err := swiftcall.Open(path)\n\tif err != nil {\n")
	fmt.Fprintf(b, "\t\treturn nil, fmt.Errorf(%q, err)\n", pkg+": open: %w")
	b.WriteString("\t}\n")
	b.WriteString("\tlib := &Handle{image: image, gen: handleGen.Add(1)}\n")
	if packageUsesRuntime(res) {
		b.WriteString("\tlib.runtime, err = swiftruntime.Open()\n\tif err != nil {\n")
		fmt.Fprintf(b, "\t\treturn nil, fmt.Errorf(%q, err)\n", pkg+": open Swift runtime: %w")
		b.WriteString("\t}\n")
	}
	if packageUsesAsync(res) {
		b.WriteString("\tconcurrency, err := swiftruntime.OpenConcurrency()\n\tif err != nil {\n")
		fmt.Fprintf(b, "\t\treturn nil, fmt.Errorf(%q, err)\n", pkg+": open Swift concurrency runtime: %w")
		b.WriteString("\t}\n")
		b.WriteString("\tlib.async = &swiftcall.AsyncRuntime{\n")
		b.WriteString("\t\tTaskCreate:        concurrency.TaskCreate(),\n")
		b.WriteString("\t\tTaskEnqueueGlobal: concurrency.TaskEnqueueGlobal(),\n")
		b.WriteString("\t\tTaskAlloc:         concurrency.TaskAlloc(),\n")
		b.WriteString("\t\tTaskDealloc:       concurrency.TaskDealloc(),\n")
		b.WriteString("\t\tTaskCancel:        concurrency.TaskCancel(),\n")
		b.WriteString("\t}\n")
		b.WriteString("\tif err := lib.async.Validate(); err != nil {\n")
		fmt.Fprintf(b, "\t\treturn nil, fmt.Errorf(%q, err)\n", pkg+": open Swift concurrency runtime: %w")
		b.WriteString("\t}\n")
	}
	if packageUsesThrows(res) {
		// swift_errorRelease is an optional symbol of the runtime
		// binding, and swiftruntime.ErrorRelease returns silently when
		// it is absent. For a package with a throwing binding that
		// silence would be a leaked error box on every thrown call,
		// with nothing to read: the release this package's contract
		// rests on would simply not happen. It is required here, at
		// open, where a missing symbol is still an error a caller can
		// see.
		b.WriteString("\tfor _, sym := range lib.runtime.Missing() {\n")
		b.WriteString("\t\tif sym == \"swift_errorRelease\" {\n")
		fmt.Fprintf(b, "\t\t\treturn nil, fmt.Errorf(%q)\n",
			pkg+": open Swift runtime: swift_errorRelease is not exported, so a thrown error's box could not be released")
		b.WriteString("\t\t}\n\t}\n")
	}
	// A protocol descriptor is a symbol and resolves here. The witness
	// table is not: a conditional conformance emits no table, so the
	// descriptor is as far as generation time reaches and the table is
	// asked for per call.
	for _, w := range res.Witnesses {
		fmt.Fprintf(b, "\tlib.%s, err = lib.runtime.ProtocolBySymbol(%q)\n", protocolVar(w.GoName), w.Descriptor)
		b.WriteString("\tif err != nil {\n")
		fmt.Fprintf(b, "\t\treturn nil, fmt.Errorf(%q, err)\n", pkg+": protocol "+w.Protocol+": %w")
		b.WriteString("\t}\n")
	}
	for _, s := range builders {
		fmt.Fprintf(b, "\tlib.%s, err = swiftarray.NewBuilder(%q)\n", arrayBuilderVar(s), s.elemMangled)
		b.WriteString("\tif err != nil {\n")
		fmt.Fprintf(b, "\t\treturn nil, fmt.Errorf(%q, err)\n", pkg+": Array element metadata: %w")
		b.WriteString("\t}\n")
	}
	// The existential type's own metadata, resolved once per protocol. The
	// builder checks the container's shape against the forty-byte opaque
	// form, so a protocol whose container is a different shape is an error
	// from Open rather than a wrong forty bytes written at call time.
	for _, s := range existentialShapes(res) {
		fmt.Fprintf(b, "\tlib.%s, err = swiftexistential.NewBuilder(lib.runtime, %q)\n",
			existentialBuilderVar(s), s.existMangled)
		b.WriteString("\tif err != nil {\n")
		fmt.Fprintf(b, "\t\treturn nil, fmt.Errorf(%q, err)\n", pkg+": existential "+s.swift+": %w")
		b.WriteString("\t}\n")
	}
	// One opaque type descriptor per binding, resolved as a symbol beside
	// the function's own. The count of opaque results is stated from the
	// signature, which is what makes the conformance entry that follows the
	// underlying types unreachable as an index.
	for _, bind := range opaqueBindings(res) {
		fmt.Fprintf(b, "\tlib.%s, err = swiftopaque.Open(lib.runtime, image, %q, 1)\n",
			opaqueFunctionVar(bind), bind.Symbol)
		b.WriteString("\tif err != nil {\n")
		fmt.Fprintf(b, "\t\treturn nil, fmt.Errorf(%q, err)\n", pkg+": opaque result of "+bind.SwiftName+": %w")
		b.WriteString("\t}\n")
	}
	if len(symbols) > 0 {
		b.WriteString("\tfor _, s := range []struct {\n\t\tname string\n\t\taddr *uintptr\n\t}{\n")
		for _, s := range symbols {
			fmt.Fprintf(b, "\t\t{%q, &lib.%s},\n", s.name, s.field)
		}
		b.WriteString("\t} {\n")
		b.WriteString("\t\tvar addr uintptr\n\t\tvar err error\n")
		if packageUsesRuntime(res) {
			// A $ss symbol is the standard library's (Hasher.init and
			// Hasher.finalize) and is resolved through the runtime,
			// which is libswiftCore; the image is not asked for it.
			b.WriteString("\t\tif strings.HasPrefix(s.name, \"$ss\") {\n\t\t\taddr, err = lib.runtime.Symbol(s.name)\n\t\t} else if strings.HasSuffix(s.name, \"Tj\") {\n\t\t\taddr, err = lib.runtime.Symbol(s.name)\n\t\t\tif err != nil {\n\t\t\t\taddr, err = image.Symbol(strings.TrimSuffix(s.name, \"Tj\"))\n\t\t\t}\n\t\t} else {\n\t\t\taddr, err = image.Symbol(s.name)\n\t\t}\n")
		} else {
			b.WriteString("\t\taddr, err = image.Symbol(s.name)\n")
		}
		b.WriteString("\t\tif err != nil {\n")
		fmt.Fprintf(b, "\t\t\treturn nil, fmt.Errorf(%q, err)\n", pkg+": %w")
		b.WriteString("\t\t}\n\t\t*s.addr = addr\n\t}\n")
	}
	b.WriteString("\treturn lib, nil\n}\n\n")

	b.WriteString("// check is the one rule, applied to the handle itself.\n")
	b.WriteString("func (lib *Handle) check() error {\n")
	b.WriteString("\tif lib == nil || lib.gen == 0 {\n")
	fmt.Fprintf(b, "\t\treturn fmt.Errorf(%q, swiftcall.ErrClosed)\n", pkg+": %w")
	b.WriteString("\t}\n\treturn nil\n}\n\n")

	if len(res.Witnesses) > 0 {
		b.WriteString("// witness is the protocol witness table for the type md describes,\n")
		b.WriteString("// asked of the Swift runtime rather than resolved as a symbol.\n")
		b.WriteString("//\n")
		b.WriteString("// A conditional conformance emits a conformance descriptor and no\n")
		b.WriteString("// table: the table exists only for the substitutions whose condition\n")
		b.WriteString("// holds, and the runtime instantiates and caches it on demand. So\n")
		b.WriteString("// there is nothing to dlsym, and an absent conformance is a nil\n")
		b.WriteString("// answer here rather than a wrong table handed to the callee.\n")
		b.WriteString("//\n")
		b.WriteString("// The table is runtime-owned and process-lifetime: it is neither\n")
		b.WriteString("// released nor cached here, because a second cache can go stale\n")
		b.WriteString("// against the runtime's and would outlive this handle's Close.\n")
		b.WriteString("func (lib *Handle) witness(md uintptr, p swiftruntime.Protocol, typ, proto string) (uintptr, error) {\n")
		b.WriteString("\tty, err := lib.runtime.TypeFromPointer(md)\n\tif err != nil {\n")
		fmt.Fprintf(b, "\t\treturn 0, fmt.Errorf(%q, typ, err)\n", "metadata for %s: %w")
		b.WriteString("\t}\n")
		b.WriteString("\twt, ok := ty.Conformance(p)\n\tif !ok {\n")
		fmt.Fprintf(b, "\t\treturn 0, fmt.Errorf(%q, typ, proto)\n",
			"%s does not conform to %s; the runtime has no witness table for this substitution, and a call that passed a nil one would read whatever the callee found there")
		b.WriteString("\t}\n\treturn wt, nil\n}\n\n")
	}

	b.WriteString("// Close drops the handle's generation, which is what every operation is\n")
	b.WriteString("// checked against: the handle and the values it owns are refused from\n")
	b.WriteString("// here on. It is idempotent — a second Close finds the generation already\n")
	b.WriteString("// dropped and reports nothing — and it does not unload the image, which\n")
	b.WriteString("// swiftcall keeps mapped for the life of the process because addresses\n")
	b.WriteString("// resolved out of it may still be held.\n")
	b.WriteString("func (lib *Handle) Close() error {\n")
	b.WriteString("\tif lib == nil || lib.gen == 0 {\n\t\treturn nil\n\t}\n")
	if packageUsesCallbackValue(res) {
		b.WriteString("\t// Revoke before the generation drops. Each callback gives up\n")
		b.WriteString("\t// this package's reference to its context; a callee that still\n")
		b.WriteString("\t// holds one keeps the context alive, and an invocation through\n")
		b.WriteString("\t// it is revoked rather than a use after free.\n")
		b.WriteString("\tfor _, c := range lib.callbacks {\n\t\t_ = c.Close()\n\t}\n")
		b.WriteString("\tlib.callbacks = nil\n")
	}
	b.WriteString("\tlib.gen = 0\n\treturn nil\n}\n\n")
}

func symbolVar(goName string) string {
	return "sym" + goName
}

// emitPlan writes one plan as a package-level variable, in a form gofmt
// leaves alone. The plan is data, emitted once per call site; the function
// bodies only reference the variable, so a mutation of the plan literal is a
// mutation of every call it drives.
func emitPlan(b *bytes.Buffer, name string, p swiftcall.Plan) {
	fmt.Fprintf(b, "var %s = swiftcall.Plan{\n", name)
	fmt.Fprintf(b, "\tSymbol: %q,\n", p.Symbol)
	if p.Self != swiftcall.SelfNone {
		fmt.Fprintf(b, "\tSelf:   swiftcall.%s,\n", selfKindName(p.Self))
	}
	if p.IndirectResult {
		b.WriteString("\tIndirectResult: true,\n")
	}
	if len(p.Args) > 0 {
		b.WriteString("\tArgs: []swiftcall.ArgSpec{\n")
		for _, a := range p.Args {
			fmt.Fprintf(b, "\t\t{Kind: swiftcall.%s, Width: %d, Align: %d, Reg: %d, Stack: %d",
				kindName(a.Kind), a.Width, a.Align, a.Reg, a.Stack)
			if a.StackByte != 0 {
				fmt.Fprintf(b, ", StackByte: %d", a.StackByte)
			}
			if a.Count > 1 {
				fmt.Fprintf(b, ", Count: %d", a.Count)
			}
			if a.InOut {
				// The word in this register is an address the
				// callee writes through, not a value. Dropping
				// it here would leave a plan that validates and
				// executes and is a different call.
				b.WriteString(", InOut: true")
			}
			b.WriteString("},\n")
		}
		b.WriteString("\t},\n")
	}
	if len(p.Hidden) > 0 {
		// The hidden placements are written after the explicit ones,
		// which is the order they take their registers in. Swapping two
		// of these lines is the order mistake the swap gate catches.
		b.WriteString("\tHidden: []swiftcall.ArgSpec{\n")
		for _, h := range p.Hidden {
			fmt.Fprintf(b, "\t\t{Kind: swiftcall.%s, Width: %d, Align: %d, Reg: %d, Stack: %d},\n",
				kindName(h.Kind), h.Width, h.Align, h.Reg, h.Stack)
		}
		b.WriteString("\t},\n")
	}
	if p.Result.Kind == swiftcall.ResultNone {
		b.WriteString("\tResult: swiftcall.ResultSpec{Kind: swiftcall.ResultNone},\n")
	} else {
		fmt.Fprintf(b, "\tResult: swiftcall.ResultSpec{Kind: swiftcall.%s, Reg: %d",
			resultKindName(p.Result.Kind), p.Result.Reg)
		if p.Result.Count > 1 {
			fmt.Fprintf(b, ", Count: %d", p.Result.Count)
		}
		b.WriteString("},\n")
	}
	if p.Throws {
		// x21 is read only where the plan says the callee's convention
		// puts an error there.
		b.WriteString("\tThrows: true,\n")
	}
	b.WriteString("}\n\n")
}

func selfKindName(k swiftcall.SelfKind) string {
	switch k {
	case swiftcall.SelfPointer:
		return "SelfPointer"
	case swiftcall.SelfMetatype:
		return "SelfMetatype"
	default:
		return "SelfNone"
	}
}

func kindName(k swiftcall.Kind) string {
	switch k {
	case swiftcall.KindFloat:
		return "KindFloat"
	case swiftcall.KindVector:
		return "KindVector"
	default:
		return "KindInt"
	}
}

func resultKindName(k swiftcall.ResultKind) string {
	switch k {
	case swiftcall.ResultFloat:
		return "ResultFloat"
	case swiftcall.ResultVector:
		return "ResultVector"
	default:
		return "ResultInt"
	}
}

// emitReceiver writes one owned value type: the wrapper, the constructor that
// is a method of the handle, the value's own methods, and the check that is
// the handle rule applied to a value.
func (g *Generator) emitReceiver(b *bytes.Buffer, pkg string, receiver ReceiverBinding) {
	typeName := receiver.GoName
	storage, empty := "value", "nil"
	if receiver.IsClass {
		storage, empty = "object", "0"
	}
	fmt.Fprintf(b, "// %s owns one initialized %s value. It belongs to the handle that\n", typeName, receiver.TypeName)
	fmt.Fprintf(b, "// created it, and it is not safe for concurrent use.\n")
	fmt.Fprintf(b, "type %s struct {\n\tlib *Handle\n\tgen uint64\n", typeName)
	if receiver.IsClass {
		b.WriteString("\tobject uintptr\n}\n\n")
	} else {
		b.WriteString("\tvalue *swiftruntime.ManagedValue\n}\n\n")
	}

	closed := pkg + ": " + typeName + ": %w"
	fmt.Fprintf(b, "// check is the handle rule applied to this value. A binding handed the\n")
	fmt.Fprintf(b, "// value passes its own handle, which is how a value from another handle\n")
	fmt.Fprintf(b, "// is refused; a method of the value passes nil, which asks only that the\n")
	fmt.Fprintf(b, "// handle that created it still holds the generation it was created in.\n")
	fmt.Fprintf(b, "func (v *%s) check(lib *Handle) error {\n", typeName)
	fmt.Fprintf(b, "\tif v == nil || v.lib == nil || v.%s == %s {\n", storage, empty)
	fmt.Fprintf(b, "\t\treturn fmt.Errorf(%q, swiftcall.ErrClosed)\n\t}\n", closed)
	b.WriteString("\tif lib != nil && v.lib != lib {\n")
	fmt.Fprintf(b, "\t\treturn fmt.Errorf(%q, swiftcall.ErrForeignHandle)\n\t}\n", closed)
	b.WriteString("\tif v.lib.gen == 0 || v.gen != v.lib.gen {\n")
	fmt.Fprintf(b, "\t\treturn fmt.Errorf(%q, swiftcall.ErrClosed)\n\t}\n", closed)
	b.WriteString("\treturn nil\n}\n\n")

	if receiver.IsClass {
		emitClassInspectionMethods(b, pkg, typeName)
	}

	for _, in := range receiver.initializers() {
		words, _ := receiverInitWords(receiver.IsClass, in.Plan)
		fmt.Fprintf(b, "func (lib *Handle) %s(", in.GoName)
		for i, typ := range in.Params {
			if i > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(b, "a%d %s", i, typ)
		}
		fmt.Fprintf(b, ") (*%s, error) {\n", typeName)
		b.WriteString("\tif err := lib.check(); err != nil { return nil, err }\n")
		for _, i := range in.nonnegative {
			fmt.Fprintf(b, "\tif a%d < 0 { return nil, fmt.Errorf(%q) }\n", i, pkg+": "+in.GoName+": negative count")
		}
		b.WriteString("\tmeta, err := " + planVar(typeName+"Metadata") + ".Execute(lib." + symbolVar(typeName+"Metadata") + ", 0, 0, nil)\n\tif err != nil { return nil, err }\n")
		b.WriteString("\targs := make([]swiftcall.Arg, 0, " + strconv.Itoa(len(in.Params)) + ")\n")
		emitReceiverArgs(b, in.Params, "a", "nil", in.CallerDestroys)
		thrownErr := fmt.Sprintf("%q", pkg+": "+in.GoName+": %w")
		if receiver.IsClass {
			fmt.Fprintf(b, "\tobject, err := %s.Execute(lib.%s, meta.R1, 0, args)\n", planVar(in.PlanName), symbolVar(in.PlanName))
			b.WriteString("\tif err != nil { return nil, err }\n")
			if in.Throws {
				// A failing allocating initializer has already
				// released the instance it allocated, so x0 is
				// not an object and is not read; the box in x21
				// is the caller's at +1 and one release destroys
				// it.
				b.WriteString("\tif object.Err != 0 {\n")
				b.WriteString("\t\tthrown := swiftruntime.ExtractError(object.Err)\n")
				b.WriteString("\t\tlib.runtime.ErrorRelease(object.Err)\n")
				fmt.Fprintf(b, "\t\treturn nil, fmt.Errorf(%s, thrown)\n\t}\n", thrownErr)
			}
			fmt.Fprintf(b, "\treturn &%s{lib: lib, gen: lib.gen, object: object.R1}, nil\n}\n\n", typeName)
		} else {
			b.WriteString("\ttyp, err := lib.runtime.TypeFromPointer(meta.R1)\n\tif err != nil { return nil, err }\n")
			if words > 0 {
				fmt.Fprintf(b, "\tif layout := typ.Layout(); layout.Size != %d || layout.Alignment > 8 { return nil, fmt.Errorf(%q, layout) }\n", words*8, pkg+": "+in.GoName+": direct result layout mismatch: %v")
			}
			b.WriteString("\tvalue, err := swiftruntime.NewManagedValue(typ)\n\tif err != nil { return nil, err }\n")
			if in.Throws {
				// Only the returning path initializes a value. A
				// throw discards storage without a witness and
				// releases the box in x21 before any result read.
				fmt.Fprintf(b, "\tresult, err := %s.Execute(lib.%s, meta.R1, uintptr(value.Pointer()), args)\n", planVar(in.PlanName), symbolVar(in.PlanName))
				b.WriteString("\tif err != nil { value.Discard(); return nil, err }\n")
				b.WriteString("\tif result.Err != 0 {\n")
				b.WriteString("\t\tvalue.Discard()\n")
				b.WriteString("\t\tthrown := swiftruntime.ExtractError(result.Err)\n")
				b.WriteString("\t\tlib.runtime.ErrorRelease(result.Err)\n")
				fmt.Fprintf(b, "\t\treturn nil, fmt.Errorf(%s, thrown)\n\t}\n", thrownErr)
			} else {
				result := "_, err ="
				if words > 0 {
					result = "result, err :="
				}
				fmt.Fprintf(b, "\t%s %s.Execute(lib.%s, meta.R1, uintptr(value.Pointer()), args)\n", result, planVar(in.PlanName), symbolVar(in.PlanName))
				b.WriteString("\tif err != nil { value.Discard(); return nil, err }\n")
			}
			if words > 0 {
				fmt.Fprintf(b, "\t*(*[%d]uintptr)(value.Pointer()) = [%d]uintptr{", words, words)
				for i := 1; i <= words; i++ {
					fmt.Fprintf(b, "result.R%d,", i)
				}
				b.WriteString("}\n")
			}
			b.WriteString("\tvalue.SetInitialized()\n")
			if words > 0 {
				b.WriteString("\truntime.KeepAlive(value)\n")
			}
			fmt.Fprintf(b, "\treturn &%s{lib: lib, gen: lib.gen, value: value}, nil\n}\n\n", typeName)
		}
	}
	self := "uintptr(v.object)"
	if !receiver.IsClass {
		self = "uintptr(v.value.Pointer())"
	}
	for _, method := range receiver.Methods {
		if receiver.foundationData && method.GoName == "Append" {
			emitDataAppend(b)
			continue
		}
		if method.Async {
			g.emitAsyncMethod(b, pkg, typeName, method)
			continue
		}
		if method.Mutating || method.ValueResult != "" {
			g.emitValueChainMethod(b, pkg, receiver, method, self)
			continue
		}
		if method.HashInto {
			g.emitHashIntoMethod(b, pkg, receiver, method, self)
			continue
		}
		if voidMethod(method) {
			emitVoidMethod(b, receiver, method, self)
			continue
		}
		// The doc comment names the Swift declaration this method calls
		// and the module its symbol is mangled in. An overload set is
		// several methods of one Swift name, so the Go name alone does
		// not say which signature was bound, and a member moved by
		// @_originallyDefinedIn names a module the package's own is not.
		fmt.Fprintf(b, "// %s calls %s.%s(%s).\n", method.GoName, receiver.TypeName, method.SwiftName, swiftSelector(method.Labels))
		if method.FromExtension {
			fmt.Fprintf(b, "// It is declared in an extension of %s.\n", receiver.TypeName)
		}
		fmt.Fprintf(b, "// Its symbol is mangled in module %s.\n", method.ManglingModule)
		fmt.Fprintf(b, "func (v *%s) %s(", typeName, method.GoName)
		for i, typ := range method.Params {
			if i > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(b, "a%d %s", i, typ)
		}
		zero := zeroValue(method.Result)
		fmt.Fprintf(b, ") (%s, error) {\n", method.Result)
		fmt.Fprintf(b, "\tif err := v.check(nil); err != nil { return %s, err }\n", zero)
		for i, shape := range method.ParamShapes {
			if shape.kind != shapeEscaping {
				continue
			}
			fmt.Fprintf(b, "\tif err := a%d.use(v.lib); err != nil { return %s, fmt.Errorf(%q, err) }\n", i, zero, pkg+": "+typeName+"."+method.GoName+": parameter "+strconv.Itoa(i)+": %w")
		}
		b.WriteString("\targs := make([]swiftcall.Arg, 0, " + strconv.Itoa(len(method.Params)) + ")\n")
		emitReceiverArgs(b, method.Params, "a", zero, callerDestroysAll(method.Params))
		fmt.Fprintf(b, "\tresult, err := %s.Execute(v.lib.%s, %s, 0, args)\n\truntime.KeepAlive(v)\n", planVar(typeName+method.GoName), symbolVar(typeName+method.GoName), self)
		fmt.Fprintf(b, "\tif err != nil { return %s, err }\n", zero)
		if method.Throws {
			// The same contract emitThrowCheck writes for a
			// top-level function: the box in x21 is the caller's
			// at +1, exactly one release destroys it, and nothing
			// is read out of the result registers before the
			// check, because a thrown call leaves them holding
			// whatever the callee last spilled.
			b.WriteString("\tif result.Err != 0 {\n")
			b.WriteString("\t\tthrown := swiftruntime.ExtractError(result.Err)\n")
			b.WriteString("\t\tv.lib.runtime.ErrorRelease(result.Err)\n")
			fmt.Fprintf(b, "\t\treturn %s, fmt.Errorf(%q, thrown)\n\t}\n", zero, pkg+": "+typeName+"."+method.GoName+": %w")
		}
		b.WriteString(receiverResultExpr(method.Result))
	}
	for _, property := range receiver.Properties {
		if property.ValueResult != "" {
			g.emitOwnedValueProperty(b, receiver, property, self)
			continue
		}
		typ := property.Type
		if typ == "" {
			typ = "int"
		}
		zero, resultExpr := zeroValue(typ), receiverResultExpr(typ)
		if s, ok := g.propertyEnumShape(property.SwiftType); ok {
			zero, resultExpr = enumPropertyZero(s), enumPropertyResultExpr(s)
		}
		fmt.Fprintf(b, "func (v *%s) %s() (%s, error) {\n", typeName, property.GoName, typ)
		fmt.Fprintf(b, "\tif err := v.check(nil); err != nil { return %s, err }\n", zero)
		propertySelf, args := self, "nil"
		if receiver.directSelfWords > 0 {
			fmt.Fprintf(b, "\targs := make([]swiftcall.Arg, 0, %d)\n", receiver.directSelfWords)
			emitDirectSelf(b, receiver.directSelfWords)
			propertySelf, args = "0", "args"
		}
		fmt.Fprintf(b, "\tresult, err := %s.Execute(v.lib.%s, %s, 0, %s)\n\truntime.KeepAlive(v)\n", planVar(typeName+property.GoName+"Getter"), symbolVar(typeName+property.GoName+"Getter"), propertySelf, args)
		fmt.Fprintf(b, "\tif err != nil { return %s, err }\n", zero)
		b.WriteString(resultExpr)
		if property.HasSetter {
			fmt.Fprintf(b, "func (v *%s) Set%s(x %s) error {\n", typeName, property.GoName, setterParamType(typ))
			b.WriteString("\tif err := v.check(nil); err != nil { return err }\n")
			fmt.Fprintf(b, "\t_, err := %s.Execute(v.lib.%s, %s, 0, []swiftcall.Arg{%s})\n\truntime.KeepAlive(v)\n\treturn err\n}\n\n", planVar(typeName+property.GoName+"Setter"), symbolVar(typeName+property.GoName+"Setter"), self, setterArgExpr(typ))
		}
	}
	for _, subscript := range receiver.Subscripts {
		fmt.Fprintf(b, "func (v *%s) %s(", typeName, subscript.GoName)
		for i, typ := range subscript.Indices {
			if i > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(b, "a%d %s", i, typ)
		}
		resultType := subscript.Type
		if resultType == "" {
			resultType = "int"
		}
		fmt.Fprintf(b, ") (%s, error) {\n\tif err := v.check(nil); err != nil { return 0, err }\n", resultType)
		if subscript.boundsCount != "" {
			fmt.Fprintf(b, "\tcount, err := v.%s()\n\tif err != nil { return 0, err }\n\tif a0 < 0 || a0 >= count { return 0, fmt.Errorf(%q, a0, count) }\n", subscript.boundsCount, pkg+": "+typeName+"."+subscript.GoName+": index %d outside [0,%d)")
		}
		fmt.Fprintf(b, "\targs := make([]swiftcall.Arg, 0, %d)\n", len(subscript.Indices)+receiver.directSelfWords)
		emitReceiverArgs(b, subscript.Indices, "a", "0", callerDestroysAll(subscript.Indices))
		subscriptSelf := self
		if receiver.directSelfWords > 0 {
			emitDirectSelf(b, receiver.directSelfWords)
			subscriptSelf = "0"
		}
		fmt.Fprintf(b, "\tresult, err := %s.Execute(v.lib.%s, %s, 0, args)\n\truntime.KeepAlive(v)\n\tif err != nil { return 0, err }\n", planVar(typeName+subscript.GoName+"Getter"), symbolVar(typeName+subscript.GoName+"Getter"), subscriptSelf)
		b.WriteString(receiverResultExpr(resultType))
		if subscript.HasSetter {
			fmt.Fprintf(b, "func (v *%s) Set%s(", typeName, subscript.GoName)
			for i, typ := range subscript.Indices {
				if i > 0 {
					b.WriteString(", ")
				}
				fmt.Fprintf(b, "a%d %s", i, typ)
			}
			if len(subscript.Indices) > 0 {
				b.WriteString(", ")
			}
			b.WriteString("x int) error {\n\tif err := v.check(nil); err != nil { return err }\n\targs := make([]swiftcall.Arg, 0, ")
			fmt.Fprintf(b, "%d)\n", len(subscript.Indices)+1)
			b.WriteString("args = append(args, swiftcall.Int(uintptr(x)))\n")
			emitReceiverArgs(b, subscript.Indices, "a", "0", callerDestroysAll(subscript.Indices))
			fmt.Fprintf(b, "\t_, err := %s.Execute(v.lib.%s, %s, 0, args)\n\truntime.KeepAlive(v)\n\treturn err\n}\n\n", planVar(typeName+subscript.GoName+"Setter"), symbolVar(typeName+subscript.GoName+"Setter"), self)
		}
	}
	fmt.Fprintf(b, "// Close ends this value's life, exactly once. Destruction is the one\n")
	fmt.Fprintf(b, "// operation exempt from the generation check every other method makes:\n")
	fmt.Fprintf(b, "// a value whose handle was closed first still owns a live Swift object,\n")
	fmt.Fprintf(b, "// and the image stays mapped for the life of the process, so the entry\n")
	fmt.Fprintf(b, "// point that ends it is still callable. Close in either order therefore\n")
	fmt.Fprintf(b, "// ends the value; ordinary calls on it stay [swiftcall.ErrClosed].\n")
	fmt.Fprintf(b, "// A value that holds nothing — closed once before — reports nothing.\n")
	fmt.Fprintf(b, "func (v *%s) Close() error {\n", typeName)
	fmt.Fprintf(b, "\tif v == nil || v.lib == nil || v.%s == %s { return nil }\n", storage, empty)
	if receiver.IsClass {
		b.WriteString("\tv.lib.runtime.Release(v.object)\n\tv.object = 0\n\treturn nil\n}\n\n")
	} else {
		b.WriteString("\terr := v.value.Destroy()\n\tv.value = nil\n\treturn err\n}\n\n")
	}
}

// emitVoidMethod writes one Void method of a receiver: the same call an
// ordinary method makes, with no result register read. What the call did is
// read back through the receiver's properties, which is how the differential
// compares it (see [voidMethod]).
func emitVoidMethod(b *bytes.Buffer, receiver ReceiverBinding, method MethodBinding, self string) {
	typeName := receiver.GoName
	fmt.Fprintf(b, "// %s calls %s.%s(%s), which answers Void; its effect is read back\n", method.GoName, receiver.TypeName, method.SwiftName, swiftSelector(method.Labels))
	fmt.Fprintf(b, "// through the value's properties.\n")
	if method.FromExtension {
		fmt.Fprintf(b, "// It is declared in an extension of %s.\n", receiver.TypeName)
	}
	fmt.Fprintf(b, "// Its symbol is mangled in module %s.\n", method.ManglingModule)
	fmt.Fprintf(b, "func (v *%s) %s(", typeName, method.GoName)
	for i, typ := range method.Params {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(b, "a%d %s", i, typ)
	}
	b.WriteString(") error {\n")
	b.WriteString("\tif err := v.check(nil); err != nil { return err }\n")
	b.WriteString("\targs := make([]swiftcall.Arg, 0, " + strconv.Itoa(len(method.Params)) + ")\n")
	emitReceiverArgs(b, method.Params, "a", "", callerDestroysAll(method.Params))
	fmt.Fprintf(b, "\t_, err := %s.Execute(v.lib.%s, %s, 0, args)\n\truntime.KeepAlive(v)\n\treturn err\n}\n\n", planVar(typeName+method.GoName), symbolVar(typeName+method.GoName), self)
}

// emitReceiverArgs builds the argument words. callerDestroys says, per
// parameter, whether a String temporary is released after the call: a
// method or subscript argument always is (+0 guaranteed), an initializer
// argument only when the interface spells it __shared or borrowing; a
// plain initializer parameter is consumed by the callee and releasing it
// here destroys storage the value now owns. The two String words go in one
// Arg, count-and-flags first. An empty fail is a method that answers only an
// error.
func emitReceiverArgs(b *bytes.Buffer, params []string, prefix, fail string, callerDestroys []bool) {
	ret := "return " + fail + ", err"
	if fail == "" {
		ret = "return err"
	}
	for i, typ := range params {
		name := fmt.Sprintf("%s%d", prefix, i)
		switch typ {
		case "string":
			fmt.Fprintf(b, "\t%s, err := swiftstring.FromUTF8(%s)\n", stringVar(i), name)
			fmt.Fprintf(b, "\tif err != nil { %s }\n", ret)
			if i < len(callerDestroys) && callerDestroys[i] {
				fmt.Fprintf(b, "\tdefer func() { _ = %s.Release() }()\n", stringVar(i))
			}
			fmt.Fprintf(b, "\targs = append(args, swiftcall.Arg{Lo: uintptr(%s.CountAndFlags), Hi: %s.Object, Kind: swiftcall.KindInt})\n",
				stringVar(i), stringVar(i))
		case "int", "int64", "uint8":
			fmt.Fprintf(b, "\targs = append(args, swiftcall.Int(uintptr(%s)))\n", name)
		case "bool":
			fmt.Fprintf(b, "\tif %s { args = append(args, swiftcall.Int(1)) } else { args = append(args, swiftcall.Int(0)) }\n", name)
		case "float64":
			fmt.Fprintf(b, "\targs = append(args, swiftcall.Float(math.Float64bits(%s)))\n", name)
		case "float32":
			// The bits of the Float in the low 32 of its s register,
			// as emitArg writes a top-level one.
			fmt.Fprintf(b, "\targs = append(args, swiftcall.Float(uint64(math.Float32bits(%s))))\n", name)
		case "OptionalInt":
			// Two words: the payload, then a tag word that is 0 for
			// .some and 1 for .none, as emitArg writes a top-level
			// Int? (the shape path's optional of a one-word payload).
			fmt.Fprintf(b, "\tpay%d, tag%d := uintptr(0), uintptr(1)\n", i, i)
			fmt.Fprintf(b, "\tif %s.Some {\n\t\tpay%d, tag%d = uintptr(%s.Value), 0\n\t}\n", name, i, i, name)
			fmt.Fprintf(b, "\targs = append(args, swiftcall.Arg{Lo: pay%d, Hi: tag%d, Kind: swiftcall.KindInt})\n", i, i)
		case "*CallbackStringVoid":
			fmt.Fprintf(b, "\targs = append(args, swiftcall.Arg{Lo: %s.esc.Function(), Hi: %s.esc.Context(), Kind: swiftcall.KindInt})\n", name, name)
		}
	}
}

// setterParamType is the Go parameter type of a property setter. A Float
// setter takes a float32; every other admitted setter takes the Int the
// setter suite writes.
func setterParamType(goType string) string {
	switch goType {
	case "float32", "float64":
		return goType
	}
	return "int"
}

// setterArgExpr renders the one swiftcall.Arg a property setter passes: the
// bits of a Float in the low 32 of a v register, the bits of a Double in d0,
// or an Int in x0. The setter's plan names the register class, and the
// wrapper has to agree with it; before the symbol-resolution slice no
// settable Double property reached the emitter, so the plan said KindFloat
// while the wrapper took an int, and nothing ran either.
func setterArgExpr(goType string) string {
	switch goType {
	case "float32":
		return "swiftcall.Float(uint64(math.Float32bits(x)))"
	case "float64":
		return "swiftcall.Float(math.Float64bits(x))"
	}
	return "swiftcall.Int(uintptr(x))"
}

// receiverResultExpr renders the tail of a receiver member: how the words the
// call answered in become the member's Go result, and the closing brace.
//
// Every case reads the SAME `result`, so the register the value comes back in
// is the plan's business and not this function's. What differs is the decode
// and, for a String, the release: a String result arrives at +1, so its bytes
// are copied into Go memory first and the one reference is released after,
// which is the order the shape-driven path measured.
func receiverResultExpr(goType string) string {
	switch goType {
	case "OptionalInt":
		return "\treturn OptionalIntFromTag(result.R1, result.R2), nil\n}\n\n"
	case "OptionalBool":
		// One word: the low byte is 0, 1 or the .none byte 2.
		return "\treturn OptionalBoolFromSpare(result.R1), nil\n}\n\n"
	case "OptionalFloat64":
		// The Double's bits in x0 and the tag in x1; d0 carries nothing.
		return "\treturn OptionalFloat64FromTag(result.R1, result.R2), nil\n}\n\n"
	case "OptionalFloat32":
		// One packed word: the Float's bits low, the tag in byte 4.
		return "\treturn OptionalFloat32FromWord(result.R1), nil\n}\n\n"
	case "OptionalString":
		// .none is the one two-word value whose object word is zero.
		return "\tif result.R2 == 0 {\n\t\treturn OptionalString{}, nil\n\t}\n" +
			"\tret := swiftstring.String{CountAndFlags: uint64(result.R1), Object: result.R2}\n" +
			"\ttext, err := ret.GoString()\n\tif err != nil { return OptionalString{}, err }\n" +
			"\tif err := ret.Release(); err != nil { return OptionalString{}, err }\n" +
			"\treturn OptionalString{Value: text, Some: true}, nil\n}\n\n"
	case "string":
		return "\tret := swiftstring.String{CountAndFlags: uint64(result.R1), Object: result.R2}\n" +
			"\ttext, err := ret.GoString()\n\tif err != nil { return \"\", err }\n" +
			"\tif err := ret.Release(); err != nil { return \"\", err }\n" +
			"\treturn text, nil\n}\n\n"
	case "bool":
		// Swift answers a Bool in the low byte of the word.
		return "\treturn result.R1&1 != 0, nil\n}\n\n"
	case "float64":
		return "\treturn math.Float64frombits(uint64(result.F[0][0])), nil\n}\n\n"
	case "float32":
		return "\treturn math.Float32frombits(uint32(result.F[0][0])), nil\n}\n\n"
	case "int64":
		return "\treturn int64(result.R1), nil\n}\n\n"
	case "int32":
		return "\treturn int32(result.R1), nil\n}\n\n"
	case "int16":
		return "\treturn int16(result.R1), nil\n}\n\n"
	case "int8":
		return "\treturn int8(result.R1), nil\n}\n\n"
	case "uint":
		return "\treturn uint(result.R1), nil\n}\n\n"
	case "uint64":
		return "\treturn uint64(result.R1), nil\n}\n\n"
	case "uint32":
		return "\treturn uint32(result.R1), nil\n}\n\n"
	case "uint16":
		return "\treturn uint16(result.R1), nil\n}\n\n"
	case "uint8":
		return "\treturn uint8(result.R1), nil\n}\n\n"
	default:
		return "\treturn int(result.R1), nil\n}\n\n"
	}
}

// zeroValue is the Go zero literal for a receiver member's result type, which
// an early error return in a generated method has to name.
func zeroValue(goType string) string {
	switch goType {
	case "string":
		return `""`
	case "OptionalInt", "OptionalString", "OptionalBool", "OptionalFloat64", "OptionalFloat32":
		return goType + "{}"
	case "bool":
		return "false"
	case "float64", "float32":
		return "0"
	default:
		return "0"
	}
}

// paramNames returns Go parameter names a, b, c ... for a parameter list.
// Swift parameter names are not used: they are frequently Go keywords, and a
// positional name cannot collide with anything the generator emits.
func paramNames(n int) []string {
	out := make([]string, n)
	for i := range out {
		if i < 26 {
			out[i] = string(rune('a' + i))
			continue
		}
		out[i] = "a" + strconv.Itoa(i)
	}
	return out
}

// generatedTestUsesErrors reports whether emitVerify writes errors.Is or
// errors.As for this package. Keeping the import tied to those gates lets a
// Void-only package compile its generated differential test.
func generatedTestUsesErrors(bound []Binding, receivers []ReceiverBinding) bool {
	if packageUsesThrows(&Result{Bound: bound, Receivers: receivers}) || len(receivers) != 0 {
		return true
	}
	if _, _, ok := plainBinding(bound); ok {
		return true
	}
	if len(closureBindings(bound)) != 0 {
		return true
	}
	_, _, _, ok := ownedBinding(bound)
	return ok
}

// plainBinding is a binding whose Go call takes no owned value, used by the
// handle gates as a call that either succeeds or reports the handle rule.
// It returns the binding and the Go argument list for sample row 0.
func plainBinding(bound []Binding) (Binding, string, bool) {
	for _, bind := range bound {
		if bind.Result == "" || bindingHasResilientParam(bind) {
			continue
		}
		_, goArgs := sampleArgs(bind, 0)
		return bind, goArgs, true
	}
	return Binding{}, "", false
}

// ownedBinding is a binding that takes a value another handle could have
// created. It returns the binding, the owned value's type name, and the
// arguments its constructor takes for sample row 0.
func ownedBinding(bound []Binding) (bind Binding, typeName, ctorArgs string, ok bool) {
	for _, b := range bound {
		// The gate's template spells one argument and one result, so
		// the binding it picks has to have exactly that. The constraint
		// used to be incidental -- every binding with a resilient
		// struct parameter took only that parameter and returned a
		// value -- and B4's inout is the first that does not: it takes
		// the value plus two scalars and answers with an effect.
		if len(b.ParamShapes) != 1 || b.Result == "" {
			continue
		}
		for i, s := range b.ParamShapes {
			if s.kind == shapeStruct && !s.frozen {
				return b, s.structName, structGoFields(s, 0, i), true
			}
		}
	}
	return Binding{}, "", "", false
}

// emitHandleGates writes the tests that hold the handle contract: that
// importing the package loads nothing, that a missing image and a missing
// symbol are errors rather than panics, that two handles over one image are
// independent, and that a call after Close, a second Close and a value used
// across handles each land where the one rule puts them.
func (g *Generator) emitHandleGates(b *bytes.Buffer, bound []Binding, receivers []ReceiverBinding) {
	b.WriteString("// lib is the handle every case in this file runs on. It is opened in\n")
	b.WriteString("// TestMain rather than at import, which is the whole of the contract\n")
	b.WriteString("// TestImportOpensNothing measures.\n")
	b.WriteString("var (\n\tlib *Handle\n\timageErr error\n\timportImageOpens int64\n")
	b.WriteString("\t// hashSeedFromEnv records whether the RUN asked for a\n")
	b.WriteString("\t// deterministic Hasher seed, read before TestMain sets the\n")
	b.WriteString("\t// variable for this process.\n\thashSeedFromEnv bool\n")
	if len(receivers) > 0 {
		b.WriteString("\timportRuntimeOpens int64\n")
	}
	b.WriteString(")\n\n")

	if packageUsesMainActor(&Result{Bound: bound}) {
		b.WriteString("// mainLoop drains libdispatch's main queue for the @MainActor\n")
		b.WriteString("// bindings in this package. init locks this goroutine to the main\n")
		b.WriteString("// thread before anything can move it off.\n")
		b.WriteString("var mainLoop *swiftmainloop.Loop\n\n")
		b.WriteString("func init() { runtime.LockOSThread() }\n\n")
	} else if packageReadsAmbientThreadState(&Result{Bound: bound}) {
		// A binding that reads ambient thread state is compared against
		// an oracle that is on its own process's main thread. Pinning
		// the main goroutine here takes the main thread out of the
		// scheduler's pool, so no test goroutine can land on it and the
		// comparison stops depending on which thread the scheduler
		// happened to pick. See emitAmbientThreadDifferential.
		b.WriteString("// init locks the main goroutine to the main OS thread, which takes\n")
		b.WriteString("// that thread out of the pool the scheduler draws test goroutines\n")
		b.WriteString("// from. TestAmbientThreadStateDifferential rests on that: it is what\n")
		b.WriteString("// makes this process's answer about the main thread a constant\n")
		b.WriteString("// rather than a race with the scheduler.\n")
		b.WriteString("func init() { runtime.LockOSThread() }\n\n")
	}
	b.WriteString("func TestMain(m *testing.M) {\n")
	if packageUsesMainActor(&Result{Bound: bound}) {
		b.WriteString("\truntime.LockOSThread()\n")
		b.WriteString("\tvar loopErr error\n\tmainLoop, loopErr = swiftmainloop.New()\n")
		b.WriteString("\tif loopErr != nil {\n\t\tfmt.Fprintln(os.Stderr, loopErr)\n\t\tos.Exit(1)\n\t}\n")
	}
	// Swift's Hasher reads SWIFT_DETERMINISTIC_HASHING once, when
	// libswiftCore loads, and without it seeds the process from random
	// bytes. Anything the stdlib prints in a Set's or Dictionary's
	// iteration order then renders differently here and in the oracle
	// process, which is a fact about two seeds rather than about the
	// binding. Setting it here, before Open brings libswiftCore in, fixes
	// this process's seed; the oracle inherits the variable through the
	// environment Verify gives its subprocess, so both sides iterate in
	// one order. The hash differential is the one test that wants the
	// seeds to differ by default, and it reads hashSeedFromEnv rather
	// than the environment this line has just written.
	b.WriteString("\t_, hashSeedFromEnv = os.LookupEnv(\"SWIFT_DETERMINISTIC_HASHING\")\n")
	b.WriteString("\tos.Setenv(\"SWIFT_DETERMINISTIC_HASHING\", \"1\")\n")
	b.WriteString("\t// Read before opening anything: TestMain runs after every package\n")
	b.WriteString("\t// init, so a non-zero count here is init-time loading.\n")
	b.WriteString("\timportImageOpens = swiftcall.OpenCount()\n")
	if len(receivers) > 0 {
		b.WriteString("\timportRuntimeOpens = swiftruntime.OpenCount()\n")
	}
	b.WriteString("\tvar err error\n\tlib, err = Open(libraryPath)\n")
	// A host without the image is not a failure of this package and it is
	// not a pass either. Exiting non-zero would report a broken package on
	// every host that does not ship the library; exiting zero in silence
	// would report success for a package that called nothing. So the
	// failure is recorded, printed once, and turned into a skip in every
	// test that needs the image -- a skip go test counts and prints.
	b.WriteString("\tif err != nil {\n\t\timageErr = err\n")
	fmt.Fprintf(b, "\t\tfmt.Fprintf(os.Stderr, %q, libraryPath, err)\n",
		"swiftgen: the image this package binds is not on this host, so every test that calls it is skipped: %s: %v\n")
	b.WriteString("\t}\n")
	if packageUsesMainActor(&Result{Bound: bound}) {
		// This package binds at least one @MainActor declaration. Its
		// executor is libdispatch's main queue, and a call to one in a
		// process whose main thread does not drain that queue does not
		// fail: it never resumes. So the suite runs on another
		// goroutine and this thread — the main one — drains.
		b.WriteString("\tdone := make(chan int, 1)\n")
		b.WriteString("\tgo func() {\n\t\tc := m.Run()\n\t\tmainLoop.Stop()\n\t\tdone <- c\n\t}()\n")
		b.WriteString("\tif err := mainLoop.Run(); err != nil {\n\t\tfmt.Fprintln(os.Stderr, err)\n\t\tos.Exit(1)\n\t}\n")
		b.WriteString("\tcode := <-done\n")
	} else {
		b.WriteString("\tcode := m.Run()\n")
	}
	b.WriteString("\tif lib != nil {\n\t\tif err := lib.Close(); err != nil {\n\t\t\tfmt.Fprintln(os.Stderr, err)\n\t\t\tos.Exit(1)\n\t\t}\n\t}\n")
	b.WriteString("\tos.Exit(code)\n}\n\n")

	if packageUsesMainActor(&Result{Bound: bound}) {
		b.WriteString("// TestMainActorPumpIsRunning is the control for every @MainActor row\n")
		b.WriteString("// in this package's differential. Those rows do not fail without the\n")
		b.WriteString("// pump, they hang, and a hang is a timeout with no name attached.\n")
		b.WriteString("func TestMainActorPumpIsRunning(t *testing.T) {\n")
		b.WriteString("\tran := make(chan bool, 1)\n")
		b.WriteString("\tmainLoop.Do(func() { ran <- swiftmainloop.OnMainThread() })\n")
		b.WriteString("\tselect {\n\tcase onMain := <-ran:\n")
		b.WriteString("\t\tif !onMain {\n\t\t\tt.Fatal(\"the pump ran a block off the main thread\")\n\t\t}\n")
		b.WriteString("\tcase <-time.After(60 * time.Second):\n")
		b.WriteString("\t\tt.Fatal(\"the main-thread pump did not run a block; every @MainActor row in this package would hang\")\n\t}\n}\n\n")
	}

	b.WriteString("// requireImage skips a test that cannot run without the image this\n")
	b.WriteString("// package was generated against. The skip names the image and the error\n")
	b.WriteString("// Open gave, so a run on a host that does not have it is loud: a test\n")
	b.WriteString("// that reported success there would be reporting that it did nothing.\n")
	b.WriteString("func requireImage(t *testing.T) {\n\tt.Helper()\n")
	if g.Module == "CoreAIDelegates" {
		b.WriteString("\tif lib == nil {\n\t\tfixture.Foreign(t, \"%s did not open on this host, so no call in this package can be made: %v\", libraryPath, imageErr)\n\t}\n}\n\n")
	} else {
		b.WriteString("\tif lib == nil {\n\t\tt.Skipf(\"%s did not open on this host, so no call in this package can be made: %v\", libraryPath, imageErr)\n\t}\n}\n\n")
	}

	b.WriteString("// TestImportOpensNothing requires that importing this package opened no\n")
	b.WriteString("// image and did no runtime work. A generated package that resolved its\n")
	b.WriteString("// symbols in an init would report a missing image by panicking inside a\n")
	b.WriteString("// package the caller only imported.\n")
	b.WriteString("func TestImportOpensNothing(t *testing.T) {\n\trequireImage(t)\n")
	b.WriteString("\tif importImageOpens != 0 {\n\t\tt.Errorf(\"importing this package opened %d images, want 0\", importImageOpens)\n\t}\n")
	if len(receivers) > 0 {
		b.WriteString("\tif importRuntimeOpens != 0 {\n\t\tt.Errorf(\"importing this package opened the Swift runtime %d times, want 0\", importRuntimeOpens)\n\t}\n")
	}
	b.WriteString("}\n\n")

	b.WriteString("// TestOpenMissingImage requires a missing image to be an error from Open.\n")
	b.WriteString("func TestOpenMissingImage(t *testing.T) {\n")
	b.WriteString("\th, err := Open(filepath.Join(t.TempDir(), \"libnotthere.dylib\"))\n")
	b.WriteString("\tif err == nil {\n\t\th.Close()\n\t\tt.Fatal(\"Open of a missing image returned no error\")\n\t}\n}\n\n")

	b.WriteString("// TestOpenRefusesAHostBelowTheDeploymentTarget requires the version check\n")
	b.WriteString("// Open makes to have both directions: this host satisfies the target this\n")
	b.WriteString("// package was generated for, and a target above the host is refused. A\n")
	b.WriteString("// check that refused everything would satisfy the second alone.\n")
	b.WriteString("func TestOpenRefusesAHostBelowTheDeploymentTarget(t *testing.T) {\n")
	b.WriteString("\tif err := swiftcall.RequireMacOS(minimumMacOS); err != nil {\n")
	b.WriteString("\t\tt.Skipf(\"foreign environment: this host does not satisfy the target this package was generated for: %v\", err)\n\t}\n")
	b.WriteString("\tif err := swiftcall.RequireMacOS(\"99.0\"); err == nil {\n")
	b.WriteString("\t\tt.Fatal(\"a target of macOS 99.0 was accepted on this host, so Open compares nothing\")\n\t}\n}\n\n")

	b.WriteString("// TestOpenMissingSymbol requires an image that opens but does not hold\n")
	b.WriteString("// this module's symbols to be an error from Open, not a call that faults\n")
	b.WriteString("// later against a null address.\n")
	b.WriteString("func TestOpenMissingSymbol(t *testing.T) {\n")
	b.WriteString("\tif err := swiftcall.RequireMacOS(minimumMacOS); err != nil {\n")
	b.WriteString("\t\tt.Skipf(\"foreign environment: this host does not satisfy the target this package was generated for: %v\", err)\n\t}\n")
	b.WriteString("\th, err := Open(\"/usr/lib/libSystem.B.dylib\")\n")
	b.WriteString("\tif err == nil {\n\t\th.Close()\n\t\tt.Fatal(\"Open of an image without this module returned no error\")\n\t}\n")
	b.WriteString("\tif !strings.Contains(err.Error(), \"resolve \") {\n\t\tt.Fatalf(\"Open reported %v, want a symbol resolution failure\", err)\n\t}\n}\n\n")

	bind, goArgs, hasCall := plainBinding(bound)
	if hasCall {
		call := fmt.Sprintf("%s(%s)", bind.GoName, goArgs)
		b.WriteString("// TestHandlesAreIndependent requires two handles over the same image to\n")
		b.WriteString("// share no state: distinct generations, and closing one leaves the other\n")
		b.WriteString("// calling.\n")
		b.WriteString("func TestHandlesAreIndependent(t *testing.T) {\n\trequireImage(t)\n")
		b.WriteString("\tfirst, err := Open(libraryPath)\n\tif err != nil {\n\t\tt.Fatal(err)\n\t}\n")
		b.WriteString("\tsecond, err := Open(libraryPath)\n\tif err != nil {\n\t\tt.Fatal(err)\n\t}\n")
		b.WriteString("\tif first.gen == second.gen {\n\t\tt.Fatalf(\"two handles share generation %d\", first.gen)\n\t}\n")
		b.WriteString("\tif err := first.Close(); err != nil {\n\t\tt.Fatal(err)\n\t}\n")
		fmt.Fprintf(b, "\tif _, err := second.%s; err != nil {\n\t\tt.Fatalf(\"closing one handle broke another: %%v\", err)\n\t}\n", call)
		fmt.Fprintf(b, "\tif _, err := first.%s; !errors.Is(err, swiftcall.ErrClosed) {\n\t\tt.Fatalf(\"call on the closed handle = %%v, want swiftcall.ErrClosed\", err)\n\t}\n", call)
		b.WriteString("\tif err := second.Close(); err != nil {\n\t\tt.Fatal(err)\n\t}\n}\n\n")

		b.WriteString("// TestCallAfterClose requires a call on a closed handle to report\n")
		b.WriteString("// swiftcall.ErrClosed, and a new value from one to be refused by the\n")
		b.WriteString("// same rule.\n")
		b.WriteString("func TestCallAfterClose(t *testing.T) {\n\trequireImage(t)\n")
		b.WriteString("\th, err := Open(libraryPath)\n\tif err != nil {\n\t\tt.Fatal(err)\n\t}\n")
		b.WriteString("\tif err := h.Close(); err != nil {\n\t\tt.Fatal(err)\n\t}\n")
		fmt.Fprintf(b, "\tif _, err := h.%s; !errors.Is(err, swiftcall.ErrClosed) {\n\t\tt.Fatalf(\"call after Close = %%v, want swiftcall.ErrClosed\", err)\n\t}\n", call)
		if len(receivers) > 0 {
			r := receivers[0]
			ctor := "New" + r.GoName
			if len(r.Initializers) > 0 {
				ctor = r.Initializers[0].GoName
			}
			fmt.Fprintf(b, "\tif _, err := h.%s(%s); !errors.Is(err, swiftcall.ErrClosed) {\n\t\tt.Fatalf(\"new value after Close = %%v, want swiftcall.ErrClosed\", err)\n\t}\n",
				ctor, g.receiverPropertyGoArgs(r, 0))
		}
		b.WriteString("}\n\n")
	}

	b.WriteString("// TestDoubleClose requires the second Close to report nothing: the rule\n")
	b.WriteString("// finds the generation already dropped.\n")
	b.WriteString("func TestDoubleClose(t *testing.T) {\n\trequireImage(t)\n")
	b.WriteString("\th, err := Open(libraryPath)\n\tif err != nil {\n\t\tt.Fatal(err)\n\t}\n")
	b.WriteString("\tif err := h.Close(); err != nil {\n\t\tt.Fatal(err)\n\t}\n")
	b.WriteString("\tif err := h.Close(); err != nil {\n\t\tt.Fatalf(\"second Close = %v, want nil\", err)\n\t}\n}\n\n")

	if len(receivers) > 0 {
		r := receivers[0]
		ctor := "New" + r.GoName
		if len(r.Initializers) > 0 {
			ctor = r.Initializers[0].GoName
		}
		read := ""
		switch {
		case len(r.Properties) > 0:
			read = r.Properties[0].GoName + "()"
		case len(r.Methods) > 0:
			read = r.Methods[0].GoName + "(" + receiverMethodGoArgs(r, r.Methods[0], 0) + ")"
		}
		if read != "" {
			b.WriteString("// TestValueOutlivesItsHandle requires a borrowed value to stop working\n")
			b.WriteString("// when the handle that owns it is closed: the value's generation no\n")
			b.WriteString("// longer matches its handle's.\n")
			b.WriteString("func TestValueOutlivesItsHandle(t *testing.T) {\n\trequireImage(t)\n")
			b.WriteString("\th, err := Open(libraryPath)\n\tif err != nil {\n\t\tt.Fatal(err)\n\t}\n")
			fmt.Fprintf(b, "\tv, err := h.%s(%s)\n\tif err != nil {\n\t\tt.Fatal(err)\n\t}\n", ctor, g.receiverPropertyGoArgs(r, 0))
			// The value deliberately outlives its handle, and it
			// still owns Swift storage. Dropping it leaks, and for
			// a resilient struct the leak is loud: the buffer is
			// pinned, so the next collection panics the process
			// with "runtime.Pinner: found leaking pinned pointer".
			// Close is exempt from the generation check for
			// exactly this case, which is what makes closing it
			// after the handle legal.
			//
			// This was invisible until K2. The only receivers this
			// gate had ever been emitted for were classes, whose
			// value holds a reference and no pinner; the first
			// resilient-struct receiver turned the same omission
			// into a panic.
			b.WriteString("\tdefer func() {\n\t\tif err := v.Close(); err != nil {\n\t\t\tt.Error(err)\n\t\t}\n\t}()\n")
			b.WriteString("\tif err := h.Close(); err != nil {\n\t\tt.Fatal(err)\n\t}\n")
			fmt.Fprintf(b, "\tif _, err := v.%s; !errors.Is(err, swiftcall.ErrClosed) {\n\t\tt.Fatalf(\"value read after its handle closed = %%v, want swiftcall.ErrClosed\", err)\n\t}\n}\n\n", read)
		}
	}

	if closures := closureBindings(bound); len(closures) > 0 {
		b.WriteString("// TestClosureAfterHandleClosed requires a closure whose handle was\n")
		b.WriteString("// closed while Swift held it not to run the caller's func again. The\n")
		b.WriteString("// callee is nonescaping, so the only way to reach that state is from\n")
		b.WriteString("// inside the closure: Swift calls Go, and Go closes the handle.\n")
		b.WriteString("//\n")
		b.WriteString("// A callee that invokes the closure once has nothing to suppress and\n")
		b.WriteString("// answers normally; one that invokes it again must not reach the\n")
		b.WriteString("// caller's func, and must say so with swiftcall.ErrClosed.\n")
		b.WriteString("func TestClosureAfterHandleClosed(t *testing.T) {\n\trequireImage(t)\n")
		for _, c := range closures {
			fmt.Fprintf(b, "\tt.Run(%q, func(t *testing.T) {\n", c.bind.GoName)
			b.WriteString("\t\th, err := Open(libraryPath)\n\t\tif err != nil {\n\t\t\tt.Fatal(err)\n\t\t}\n")
			b.WriteString("\t\tdefer h.Close()\n")
			b.WriteString("\t\tcalls, after := 0, 0\n")
			fmt.Fprintf(b, "\t\t_, err = h.%s(%s)\n", c.bind.GoName, closureCallArgs(c.bind, c.param,
				"func(x int) int {\n\t\t\tif calls > 0 {\n\t\t\t\tafter++\n\t\t\t}\n\t\t\tcalls++\n\t\t\tif err := h.Close(); err != nil {\n\t\t\t\tt.Error(err)\n\t\t\t}\n\t\t\treturn x\n\t\t}"))
			b.WriteString("\t\tif calls == 0 {\n\t\t\tt.Fatal(\"the closure never ran\")\n\t\t}\n")
			b.WriteString("\t\tif after != 0 {\n\t\t\tt.Fatalf(\"the closure ran %d times after its handle was closed\", after)\n\t\t}\n")
			b.WriteString("\t\tif err != nil && !errors.Is(err, swiftcall.ErrClosed) {\n\t\t\tt.Fatalf(\"call with a closed handle = %v, want nil or swiftcall.ErrClosed\", err)\n\t\t}\n")
			b.WriteString("\t})\n")
		}
		b.WriteString("}\n\n")

		b.WriteString("// TestClosureLoansAreReturned requires every closure a binding lends\n")
		b.WriteString("// to be returned when that binding returns. A leaked loan keeps a Go\n")
		b.WriteString("// func reachable from a token Swift no longer holds, which is the\n")
		b.WriteString("// nonescaping contract read backwards.\n")
		b.WriteString("func TestClosureLoansAreReturned(t *testing.T) {\n\trequireImage(t)\n")
		b.WriteString("\tbefore := swiftclosure.Loans()\n")
		for _, c := range closures {
			fmt.Fprintf(b, "\tif _, err := lib.%s(%s); err != nil {\n\t\tt.Fatal(err)\n\t}\n",
				c.bind.GoName, closureCallArgs(c.bind, c.param, "func(x int) int { return x }"))
		}
		b.WriteString("\tif after := swiftclosure.Loans(); after != before {\n")
		b.WriteString("\t\tt.Fatalf(\"live loans went from %d to %d\", before, after)\n\t}\n}\n\n")
	}

	if ob, typeName, ctorArgs, ok := ownedBinding(bound); ok {
		b.WriteString("// TestCrossHandleValue requires a value created by one handle to be\n")
		b.WriteString("// refused by another. Two handles over one image resolve the same\n")
		b.WriteString("// symbols, so nothing about the call would fault; only the rule\n")
		b.WriteString("// separates them.\n")
		b.WriteString("func TestCrossHandleValue(t *testing.T) {\n\trequireImage(t)\n")
		b.WriteString("\tother, err := Open(libraryPath)\n\tif err != nil {\n\t\tt.Fatal(err)\n\t}\n")
		ctor := "New" + typeName
		for _, r := range receivers {
			if r.GoName == typeName {
				ctor = r.primaryConstructor()
				break
			}
		}
		fmt.Fprintf(b, "\tv, err := other.%s(%s)\n\tif err != nil {\n\t\tt.Fatal(err)\n\t}\n", ctor, ctorArgs)
		fmt.Fprintf(b, "\tif _, err := lib.%s(v); !errors.Is(err, swiftcall.ErrForeignHandle) {\n\t\tt.Fatalf(\"another handle's value = %%v, want swiftcall.ErrForeignHandle\", err)\n\t}\n", ob.GoName)
		fmt.Fprintf(b, "\tif _, err := other.%s(v); err != nil {\n\t\tt.Fatalf(\"its own handle's value = %%v, want no error\", err)\n\t}\n", ob.GoName)
		b.WriteString("\tif err := v.Close(); err != nil {\n\t\tt.Fatal(err)\n\t}\n")
		b.WriteString("\tif err := other.Close(); err != nil {\n\t\tt.Fatal(err)\n\t}\n}\n\n")
	}
}

// A closureBinding is a binding that lends one closure, and which parameter
// that is.
type closureBinding struct {
	bind  Binding
	param int
}

// closureBindings are the bindings whose lifetime gate can be written: one
// closure parameter, and every other parameter one the sample rows can
// spell.
func closureBindings(bound []Binding) []closureBinding {
	var out []closureBinding
	for _, bind := range bound {
		found := -1
		ok := true
		for i, s := range bind.ParamShapes {
			switch {
			case s.kind == shapeClosure && found < 0:
				found = i
			case s.kind == shapeScalar || s.kind == shapeSubword || s.kind == shapeDouble || s.kind == shapeFloat:
			default:
				ok = false
			}
		}
		if ok && found >= 0 {
			out = append(out, closureBinding{bind: bind, param: found})
		}
	}
	return out
}

// closureCallArgs renders a call's Go arguments for sample row 0 with the
// closure at index k replaced by the given expression.
func closureCallArgs(bind Binding, k int, fn string) string {
	var out []string
	for i, s := range bind.ParamShapes {
		if i == k {
			out = append(out, fn)
			continue
		}
		_, goLit := sampleShape(s, 0, i)
		out = append(out, goLit)
	}
	return strings.Join(out, ", ")
}

// receiverMethodSampleSwift and receiverMethodSampleGo render the sample
// value of a method's parameter i in row r, as a Swift and as a Go literal.
//
// A throwing method's integer parameters follow throwSampleInt rather than
// the ordinary schedule, so that both branches of the method's predicate are
// taken across the rows; a differential that only ever saw the success
// branch would agree with a binding that never read x21.
func receiverMethodSampleSwift(receiver ReceiverBinding, method MethodBinding, row, i int) string {
	typ := method.Params[i]
	if method.Throws && (typ == "int" || typ == "int64") {
		return strconv.Itoa(throwSampleInt(row, i))
	}
	return receiverSampleSwift(typ, row, i+len(receiver.InitParams))
}

func receiverMethodSampleGo(receiver ReceiverBinding, method MethodBinding, row, i int) string {
	typ := method.Params[i]
	if method.Throws && (typ == "int" || typ == "int64") {
		return strconv.Itoa(throwSampleInt(row, i))
	}
	return receiverSampleGo(typ, row, i+len(receiver.InitParams))
}

// receiverMethodGoArgs renders the Go arguments of one method of a receiver for
// one sample row.
func receiverMethodGoArgs(receiver ReceiverBinding, method MethodBinding, row int) string {
	var out []string
	for i := range method.Params {
		out = append(out, receiverMethodSampleGo(receiver, method, row, i))
	}
	return strings.Join(out, ", ")
}

// swiftSelector renders an argument label list the way Swift writes a
// declaration's selector: "a:b:" for two labelled arguments, "_:" for a
// wildcard. It is what distinguishes the members of an overload set from one
// another, so it is what the generated doc comment names them by.
func swiftSelector(labels []string) string {
	var b strings.Builder
	for _, label := range labels {
		if label == "" {
			b.WriteString("_:")
			continue
		}
		b.WriteString(label)
		b.WriteString(":")
	}
	return b.String()
}

// emitVerify writes the differential test: every binding, on every argument
// row, compared against the same declaration compiled by Swift.
//
// The generated test holds no expected values of its own. The expectation is
// what Swift prints, so a binding and its test cannot agree with each other
// while both being wrong about the ABI.
func (g *Generator) emitVerify(pkg string, bound []Binding, receivers []ReceiverBinding) ([]byte, error) {
	var b bytes.Buffer
	fmt.Fprintf(&b, "// Code generated by swiftgen. DO NOT EDIT.\n\n")
	fmt.Fprintf(&b, "package %s\n\n", pkg)
	// math is written only when a sample argument needs it. Every other
	// import here is used by the handle gates, which every generated test
	// file carries; math is used only by the float rows, and a package with
	// no float binding would not compile with it. Measured on
	// CoreAIDelegates, whose one binding takes no arguments at all.
	//
	// packageUsesFloatTest predicts the need from the bindings, but the rows
	// that spell math. are emitted later and any of them can be skipped: on
	// Symbols every float consumer was routed away and the package failed to
	// build with "math" imported and not used, so its hash differential had
	// never once executed. A prediction cannot see that. The import is
	// speculative here and settled against the rendered body below.
	b.WriteString("import (\n")
	if packageUsesAsync(&Result{Bound: bound, Receivers: receivers}) {
		b.WriteString("\t\"context\"\n")
	}
	if generatedTestUsesErrors(bound, receivers) {
		b.WriteString("\t\"errors\"\n")
	}
	b.WriteString("\t\"fmt\"\n")
	if packageUsesFloatTest(bound, receivers) {
		b.WriteString("\t\"math\"\n")
	}
	b.WriteString("\t\"os\"\n\t\"path/filepath\"\n\t\"strings\"\n\t\"testing\"\n")
	if packageUsesArray(&Result{Bound: bound}) {
		b.WriteString("\t\"unsafe\"\n")
	}
	if packageUsesMainActor(&Result{Bound: bound}) {
		b.WriteString("\t\"runtime\"\n")
		b.WriteString("\t\"time\"\n")
	} else if packageReadsAmbientThreadState(&Result{Bound: bound}) {
		// The ambient-thread differential's contract holds only while
		// the main goroutine is pinned, which init does; see
		// emitAmbientThreadDifferential.
		b.WriteString("\t\"runtime\"\n")
	}
	b.WriteString("\n\t\"github.com/tmc/swiftgo/swiftcall\"\n")
	if g.Module == "CoreAIDelegates" {
		b.WriteString("\t\"github.com/tmc/swiftgo/internal/fixture\"\n")
	}
	if packageUsesClosure(&Result{Bound: bound}) {
		b.WriteString("\t\"github.com/tmc/swiftgo/swiftclosure\"\n")
	}
	b.WriteString("\t\"github.com/tmc/swiftgo/swiftgen\"\n")
	if packageUsesMainActor(&Result{Bound: bound}) || packageReadsAmbientThreadState(&Result{Bound: bound}) {
		b.WriteString("\t\"github.com/tmc/swiftgo/swiftmainloop\"\n")
	}
	if packageUsesHashed(&Result{Bound: bound}) {
		b.WriteString("\t\"github.com/tmc/swiftgo/swifthashed\"\n")
	}
	if len(receivers) > 0 || packageUsesThrows(&Result{Bound: bound}) {
		// A throwing row tells a Swift throw from a handle failure by
		// the concrete error type, which is the runtime's.
		b.WriteString("\t\"github.com/tmc/swiftgo/swiftruntime\"\n")
	}
	if packageUsesString(&Result{Bound: bound}) {
		b.WriteString("\t\"github.com/tmc/swiftgo/swiftstring\"\n")
	}
	b.WriteString(")\n\n")

	for _, s := range escapingShapes(&Result{Bound: bound, Receivers: receivers}) {
		name := callbackTypeName(s)
		fmt.Fprintf(&b, "// sample%s issues a callback on the package handle for one\n", name)
		b.WriteString("// differential row. It is not closed here: the handle revokes every\n")
		b.WriteString("// callback it issued when TestMain closes it, which is the contract\n")
		b.WriteString("// under test rather than a shortcut around it.\n")
		fmt.Fprintf(&b, "func sample%s(fn %s) *%s {\n", name, s.callbackFunc, name)
		fmt.Fprintf(&b, "\tc, err := lib.New%s(fn)\n\tif err != nil {\n\t\tpanic(err)\n\t}\n\treturn c\n}\n\n", name)
	}

	for _, s := range blockShapes(&Result{Bound: bound}) {
		name := blockTypeName(s)
		fmt.Fprintf(&b, "// sample%s issues an Objective-C block on the package handle for\n", name)
		b.WriteString("// one differential row. It is not closed here: the handle revokes every\n")
		b.WriteString("// callback value it issued when TestMain closes it, which is the\n")
		b.WriteString("// contract under test rather than a shortcut around it.\n")
		fmt.Fprintf(&b, "func sample%s(fn %s) *%s {\n", name, s.callbackFunc, name)
		fmt.Fprintf(&b, "\tc, err := lib.New%s(fn)\n\tif err != nil {\n\t\tpanic(err)\n\t}\n\treturn c\n}\n\n", name)
	}

	for _, s := range delegateShapes(&Result{Bound: bound}) {
		name := delegateTypeName(s.structName)
		fmt.Fprintf(&b, "// sample%s realizes an Objective-C delegate on the package\n", name)
		b.WriteString("// handle for one differential row, whose requirements answer from the\n")
		b.WriteString("// row's value. Each requirement adds its own printed position, so a\n")
		b.WriteString("// binding that wired two requirements to one func computes with the\n")
		b.WriteString("// wrong one. It matches the Swift conformer the differential program\n")
		b.WriteString("// declares, which adds the same offsets.\n")
		b.WriteString("//\n")
		b.WriteString("// It is not closed here: the handle revokes every callback value it\n")
		b.WriteString("// issued when TestMain closes it, which is the contract under test\n")
		b.WriteString("// rather than a shortcut around it.\n")
		fmt.Fprintf(&b, "func sample%s(v int) *%s {\n", name, name)
		fmt.Fprintf(&b, "\tc, err := lib.New%s(", name)
		for i := range s.delegate {
			if i > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(&b, "func() int { return v + %d }", i)
		}
		b.WriteString(")\n\tif err != nil {\n\t\tpanic(err)\n\t}\n\treturn c\n}\n\n")
	}

	for _, receiver := range receivers {
		if receiver.foundationData {
			emitDataVerifyHelper(&b)
			continue
		}
		for _, property := range receiver.Properties {
			if g.hasExternalPropertyOracle(property) {
				continue
			}
			if property.ValueResult != "" {
				for _, witness := range g.ownedPropertyWitnesses(receivers, property) {
					emitOwnedPropertyVerifyHelper(&b, receiver, property, witness)
				}
				continue
			}
			primaryConstructor := receiver.primaryConstructor()
			fmt.Fprintf(&b, "func swiftVerify%s%s(", receiver.GoName, property.GoName)
			for i, typ := range receiver.InitParams {
				if i > 0 {
					b.WriteString(", ")
				}
				fmt.Fprintf(&b, "a%d %s", i, typ)
			}
			b.WriteString(") string {\n\tv, err := lib." + primaryConstructor + "(")
			for i := range receiver.InitParams {
				if i > 0 {
					b.WriteString(", ")
				}
				fmt.Fprintf(&b, "a%d", i)
			}
			if receiver.InitThrows {
				// The constructor's throw is "threw" and
				// nothing else is, as for a throwing method.
				b.WriteString(")\n\tif err != nil {\n")
				b.WriteString("\t\tvar thrown *swiftruntime.SwiftError\n")
				b.WriteString("\t\tif !errors.As(err, &thrown) { panic(err) }\n")
				b.WriteString("\t\treturn \"threw\"\n\t}\n")
				fmt.Fprintf(&b, "\tgot, err := v.%s()\n\tif err != nil { panic(err) }\n\tif err := v.Close(); err != nil { panic(err) }\n\treturn \"ok:\" + %s\n}\n\n", property.GoName, verifyRender(property.Type))
				continue
			}
			b.WriteString(")\n\tif err != nil { panic(err) }\n")
			fmt.Fprintf(&b, "\tgot, err := v.%s()\n\tif err != nil { panic(err) }\n\tif err := v.Close(); err != nil { panic(err) }\n\treturn %s\n}\n\n", property.GoName, verifyRender(property.Type))
		}
	}
	fmt.Fprintf(&b, "// TestDifferential runs every binding in this package and the same\n")
	fmt.Fprintf(&b, "// declaration compiled by Swift on identical arguments, and requires the\n")
	fmt.Fprintf(&b, "// two to produce the same value.\n")
	b.WriteString("func TestDifferential(t *testing.T) {\n\trequireImage(t)\n")
	// The oracle configuration, written once and reused by the hash(into:)
	// differential below so that the two tests compile the same program
	// against the same flags.
	var cfgHead bytes.Buffer
	fmt.Fprintf(&cfgHead, "\t\tModule: %q,\n", g.Module)
	if len(g.SwiftImports) > 0 {
		fmt.Fprintf(&cfgHead, "\t\tImports: %s,\n", stringSlice(g.SwiftImports))
	}
	fmt.Fprintf(&cfgHead, "\t\tFlags:  %s,\n", stringSlice(g.SwiftFlags))
	// A value of @objc protocol type has no Swift literal: the row's Swift
	// side needs a conforming TYPE, and no expression declares one. The
	// program declares it ahead of the expectations.
	var cfgTail bytes.Buffer
	if pre := delegateConformers(&Result{Bound: bound}); pre != "" {
		fmt.Fprintf(&cfgTail, "\t\tPreamble: %q,\n", pre)
	}
	baseEnv := stringSlice(g.SwiftEnv)
	var cfg bytes.Buffer
	cfg.Write(cfgHead.Bytes())
	fmt.Fprintf(&cfg, "\t\tEnv:    %s,\n", baseEnv)
	cfg.Write(cfgTail.Bytes())
	// The hash(into:) differential below compiles the same program against
	// the same flags, but chooses the oracle's Hasher seed at run time, so
	// its Env is a variable rather than a literal.
	var hashCfg bytes.Buffer
	hashCfg.Write(cfgHead.Bytes())
	hashCfg.WriteString("\t\tEnv:    hashOracleEnv,\n")
	hashCfg.Write(cfgTail.Bytes())
	b.WriteString("\tswiftgen.Verify(t, swiftgen.Config{\n")
	b.Write(cfg.Bytes())
	b.WriteString("\t}, []swiftgen.Case{\n")
	// hash(into:) rows are collected apart: they agree across the two
	// processes only under one seed, so they are a separate test with its
	// own contract (see hasher.go). Nondeterministic hash cases (clock / random)
	// are verified to differ across processes even when deterministic hashing is set.
	var hashCases, nondetHashCases bytes.Buffer
	// A binding that reads ambient thread state answers about the process
	// it runs in, so it cannot equal an oracle running in another one. Its
	// rows are a separate test with the contract that is true of them; see
	// ambientthread.go.
	var ambientCases bytes.Buffer
	owned := g.ownedValues(bound, receivers)
	for _, bind := range bound {
		// Managed generic values need construction and destruction around the
		// call, which the ordinary literal-based differential cannot express.
		// Their generated-consumer gate supplies that complete lifecycle.
		if bind.GenericValue != "" {
			continue
		}
		if bind.ValueResult != "" {
			// The witnesses of an answered value are the scalar
			// properties of its receiver wrapper, or, for a type no
			// wrapper stands for, the getters bound on the owned
			// value itself: Swift's own call(args).prop against Go's
			// read of the same through the value a call handed back.
			var properties []PropertyBinding
			if receiver, ok := receiverForValueResult(receivers, bind.ValueResult); ok {
				properties = receiver.Properties
			} else {
				properties = ownedValuePropertiesFor(owned, bind.ValueResult)
			}
			rows := sampleRows
			if bind.SelfMetatype && !bind.StaticMethod {
				rows = 1
			}
			for _, property := range properties {
				if g.hasExternalPropertyOracle(property) || property.ValueResult != "" {
					// An owned-value property of a value result is
					// two indirect results deep; its witness rows are
					// emitted for the receiver alone, below.
					continue
				}
				target := &b
				switch {
				case property.Name == "hashValue":
					target = &hashCases
					if processLocalValueName(bind.SwiftReceiver, bind.SwiftName) {
						target = &nondetHashCases
					}
				case staticPropertyIsUndifferentiated(bind.SwiftReceiver, bind.SwiftName, property.Name):
					// The oracle process and this one read two different
					// values here, so equality is not a property of the
					// binding. See nondeterministic.go.
					continue
				}
				for row := 0; row < rows; row++ {
					swiftArgs, goArgs := sampleArgs(bind, row)
					swiftExpr := bind.SwiftName + "(" + swiftArgs + ")"
					if bind.SelfMetatype {
						swiftExpr = staticSwiftExpr(bind, swiftArgs)
					}
					fmt.Fprintf(target, "\t\t{ Name: %q, Swift: %q, Go: func() string { return swiftVerify%s%s(%s) } },\n",
						bind.SwiftName+"."+property.Name, swiftExpr+"."+property.Name, bind.GoName, property.GoName, goArgs)
				}
			}
			continue
		}
		rows := sampleRows
		if len(bind.Metatypes) > 0 {
			// A metatype call takes no value, so every row would be
			// the same comparison. One row is the whole binding.
			rows = 1
		}
		if bind.SelfMetatype && !bind.StaticMethod {
			// A static property takes no argument either, so the
			// rows would be six copies of one comparison.
			rows = 1
		}
		for row := 0; row < rows; row++ {
			if len(bind.Substitution) > 0 {
				swiftCall, goCall := substitutedCase(bind, row)
				fmt.Fprintf(&b, "\t\t{\n")
				fmt.Fprintf(&b, "\t\t\tName:  %q,\n", fmt.Sprintf("%s<%s>/%d", bind.SwiftName, strings.Join(bind.Substitution, ", "), row))
				fmt.Fprintf(&b, "\t\t\tSwift: %q,\n", swiftCall)
				fmt.Fprintf(&b, "\t\t\tGo:    func() string { return %s },\n", goCall)
				fmt.Fprintf(&b, "\t\t},\n")
				continue
			}
			swiftArgs, goArgs := sampleArgs(bind, row)
			swiftExpr := bind.SwiftName + "(" + swiftArgs + ")"
			if bind.SelfMetatype {
				swiftExpr = staticSwiftExpr(bind, swiftArgs)
			}
			if bindingIsEffect(bind) {
				swiftExpr = effectSwiftExpr(bind, row)
			}
			if bind.Async {
				// An async row is awaited. Swift's own answer is
				// still the expectation, and it is produced by
				// suspending the same way the Go binding does,
				// which is what makes the comparison a
				// comparison rather than two spellings of one
				// arithmetic expression.
				swiftExpr = asyncSwiftExpr(bind, row)
			}
			if bind.ResultShape.kind == shapeOpaque {
				// An opaque value has no printed form either,
				// and its identity is the whole question: Go
				// reads the underlying type out of the
				// descriptor and Swift reports the same type
				// through its own reflection.
				swiftExpr = "String(reflecting: type(of: " + swiftExpr + "))"
			}
			if bind.ResultShape.kind == shapeClassRef {
				// A reference has no printed form to compare
				// and its address is a property of one
				// process. What both sides can name is the
				// instance's dynamic type: Go reads it through
				// swift_getObjectType and Swift through its
				// own reflection.
				swiftExpr = "String(reflecting: type(of: " + swiftExpr + "))"
			}
			if bind.ResultShape.kind == shapeExistential {
				// A container has no printed form to compare, and
				// its payload is opaque. What the two sides can
				// both name is the dynamic type the container
				// carries, which is the metadata word Go reads out
				// of it and the type Swift's own reflection reports.
				swiftExpr = "String(reflecting: type(of: " + swiftExpr + "))"
			}
			target := &b
			if bindingReadsAmbientThreadState(bind) {
				target = &ambientCases
			}
			fmt.Fprintf(target, "\t\t{\n")
			fmt.Fprintf(target, "\t\t\tName:  %q,\n", fmt.Sprintf("%s/%d", bind.SwiftName, row))
			fmt.Fprintf(target, "\t\t\tSwift: %q,\n", swiftExpr)
			fmt.Fprintf(target, "\t\t\tGo:    func() string { return %s },\n", goClosure(bind, goArgs))
			fmt.Fprintf(target, "\t\t},\n")
		}
	}
	for _, receiver := range receivers {
		if receiver.foundationData {
			emitDataVerifyCases(&b)
			continue
		}
		// One case per method per row. A receiver with an overload set
		// has several methods of one Swift name, and each is a separate
		// symbol and a separate comparison: a differential that ran only
		// the first would pass while the rest named nothing.
		for _, method := range receiver.Methods {
			if valueChainUndifferentiated(method) {
				continue
			}
			if method.HashInto {
				target := &hashCases
				if receiverHashIsProcessLocal(receiver.TypeName) {
					target = &nondetHashCases
				}
				for row := 0; row < g.receiverSampleRows(receiver); row++ {
					swiftArgs := g.receiverSwiftArgs(receiver, row)
					fmt.Fprintf(target, "\t\t{\n")
					fmt.Fprintf(target, "\t\t\tName: %q,\n", fmt.Sprintf("%s.hash(into:)/%d", receiver.TypeName, row))
					fmt.Fprintf(target, "\t\t\tSwift: %q,\n", hashIntoSwiftValueExpr(receiver, g.receiverSwiftExpr(receiver, swiftArgs)))
					fmt.Fprintf(target, "\t\t\tGo: func() string { return verify%s%s(%s) },\n", receiver.GoName, method.GoName, g.receiverGoArgs(receiver, method, row))
					fmt.Fprintf(target, "\t\t},\n")
				}
				continue
			}
			for row := 0; row < g.receiverSampleRows(receiver); row++ {
				swiftArgs := g.receiverSwiftArgs(receiver, row)
				swiftExpr := g.receiverSwiftExpr(receiver, swiftArgs) + "." + method.SwiftName + "(" + receiverMethodSwiftArgs(receiver, method, row) + ")"
				if voidMethod(method) {
					// A Void method's row is the receiver's
					// state after the call: Swift constructs
					// the value, calls the method, and renders
					// every witness property joined by "|";
					// the Go side arrives at the same string
					// through the binding and the getters.
					var reads []string
					for _, w := range g.voidWitnesses(receiver.Properties) {
						reads = append(reads, "\\(v."+w.Name+")")
					}
					state := "\"" + strings.Join(reads, "|") + "\""
					call := "v." + method.SwiftName + "(" + receiverMethodSwiftArgs(receiver, method, row) + ")"
					if receiver.InitThrows {
						swiftExpr = "{ () -> String in do { let v = try " + g.receiverSwiftExpr(receiver, swiftArgs) + "; " + call + "; return \"ok:\" + " + state + " } catch { return \"threw\" } }()"
					} else {
						swiftExpr = "{ () -> String in let v = " + g.receiverSwiftExpr(receiver, swiftArgs) + "; " + call + "; return " + state + " }()"
					}
					fmt.Fprintf(&b, "\t\t{\n")
					fmt.Fprintf(&b, "\t\t\tName: %q,\n", fmt.Sprintf("%s.%s(%s)/%d", receiver.TypeName, method.SwiftName, swiftSelector(method.Labels), row))
					fmt.Fprintf(&b, "\t\t\tSwift: %q,\n", swiftExpr)
					fmt.Fprintf(&b, "\t\t\tGo: func() string { return verify%s%s(%s) },\n", receiver.GoName, method.GoName, g.receiverGoArgs(receiver, method, row))
					fmt.Fprintf(&b, "\t\t},\n")
					continue
				}
				if method.Async {
					// An async member is awaited, and Swift's
					// own awaited answer is still the
					// expectation: the receiver goes in x20
					// on both sides, and the comparison is
					// against a value Swift produced by
					// suspending the same way the binding
					// does.
					swiftExpr = "await { () async -> Int in return await " + swiftExpr + " }()"
				}
				if method.Throws || receiver.InitThrows {
					// A throwing member's row is the string
					// effectSwiftExpr renders for a top-level
					// one: Swift decides what "ok:<value>" and
					// "threw" mean, and the Go side arrives at
					// the same string by its own route. A
					// throwing initializer puts every row of
					// its receiver in the same form, since the
					// construction is part of the expression.
					swiftExpr = "{ () -> String in do { let r = try " + swiftExpr + "; return \"ok:\\(r)\" } catch { return \"threw\" } }()"
				}
				fmt.Fprintf(&b, "\t\t{\n")
				fmt.Fprintf(&b, "\t\t\tName: %q,\n", fmt.Sprintf("%s.%s(%s)/%d", receiver.TypeName, method.SwiftName, swiftSelector(method.Labels), row))
				fmt.Fprintf(&b, "\t\t\tSwift: %q,\n", swiftExpr)
				fmt.Fprintf(&b, "\t\t\tGo: func() string { return verify%s%s(%s) },\n", receiver.GoName, method.GoName, g.receiverGoArgs(receiver, method, row))
				fmt.Fprintf(&b, "\t\t},\n")
			}
		}
		for _, property := range receiver.Properties {
			if g.hasExternalPropertyOracle(property) {
				continue
			}
			if property.Name == "hashValue" {
				// A hashValue is seeded per process, so it cannot go in
				// TestDifferential, where Swift's answer is expected to
				// equal Go's. It goes to TestHashIntoDifferential, which
				// asserts agreement only when both processes were started
				// with SWIFT_DETERMINISTIC_HASHING and asserts
				// disagreement otherwise. A throwing initializer renders
				// "ok:" and "threw" on the Swift side alone here, which
				// no hash row matches, so those stay out rather than
				// compare two encodings.
				if receiver.InitThrows {
					continue
				}
				// A receiver built from the clock or from process
				// randomness is a different value in each process, so
				// its hash must differ however the Hasher was seeded.
				target := &hashCases
				if receiverHashIsProcessLocal(receiver.TypeName) {
					target = &nondetHashCases
				}
				for row := 0; row < g.receiverSampleRows(receiver); row++ {
					args := g.receiverPropertyGoArgs(receiver, row)
					fmt.Fprintf(target, "\t\t{ Name: %q, Swift: %q, Go: func() string { return fmt.Sprint(swiftVerify%s%s(%s)) } },\n", fmt.Sprintf("%s.%s/%d", receiver.TypeName, property.Name, row), g.receiverSwiftExpr(receiver, g.receiverSwiftArgs(receiver, row))+"."+property.Name, receiver.GoName, property.GoName, args)
				}
				continue
			}
			if receiverPropertyIsUndifferentiated(receiver.TypeName, property.Name) {
				// A receiver built from the clock or from process
				// randomness, or a property read relative to the moment
				// of the call: the two processes hold different inputs.
				// See nondeterministic.go.
				continue
			}
			if property.ValueResult != "" {
				// One row per scalar witness of the answered value:
				// Swift's own value.prop.witness against Go's read
				// of the same through the owned value.
				for _, witness := range g.ownedPropertyWitnesses(receivers, property) {
					for row := 0; row < g.receiverSampleRows(receiver); row++ {
						args := g.receiverPropertyGoArgs(receiver, row)
						fmt.Fprintf(&b, "\t\t{ Name: %q, Swift: %q, Go: func() string { return %s(%s) } },\n", receiver.TypeName+"."+property.Name+"."+witness.Name, g.receiverSwiftExpr(receiver, g.receiverSwiftArgs(receiver, row))+"."+property.Name+"."+witness.Name, ownedPropertyVerifyName(receiver, property, witness), args)
					}
				}
				continue
			}
			for row := 0; row < g.receiverSampleRows(receiver); row++ {
				args := g.receiverPropertyGoArgs(receiver, row)
				swiftExpr := g.receiverSwiftExpr(receiver, g.receiverSwiftArgs(receiver, row)) + "." + property.Name
				if receiver.InitThrows {
					swiftExpr = "{ () -> String in do { let r = try " + swiftExpr + "; return \"ok:\\(r)\" } catch { return \"threw\" } }()"
				}
				fmt.Fprintf(&b, "\t\t{ Name: %q, Swift: %q, Go: func() string { return fmt.Sprint(swiftVerify%s%s(%s)) } },\n", receiver.TypeName+"."+property.Name, swiftExpr, receiver.GoName, property.GoName, args)
			}
		}
	}
	b.WriteString("\t})\n}\n")
	if hashCases.Len() > 0 || nondetHashCases.Len() > 0 {
		emitHashIntoDifferential(&b, hashCfg.String(), baseEnv, hashCases.String(), nondetHashCases.String())
	}
	if ambientCases.Len() > 0 {
		emitAmbientThreadDifferential(&b, cfg.String(), ambientCases.String())
	}
	for _, bind := range bound {
		if bind.GenericValue != "" {
			continue
		}
		if bind.ValueResult != "" {
			properties := ownedValuePropertiesFor(owned, bind.ValueResult)
			if receiver, ok := receiverForValueResult(receivers, bind.ValueResult); ok {
				properties = receiver.Properties
			}
			for _, property := range properties {
				if g.hasExternalPropertyOracle(property) || property.ValueResult != "" {
					continue
				}
				emitValueResultVerifyHelper(&b, bind, property)
			}
			continue
		}
		switch {
		case bind.Async:
			emitAsyncVerifyHelper(&b, bind)
		case len(bind.Substitution) > 0:
			emitSubstitutedVerifyHelper(&b, bind)
		case bind.ResultShape.kind == shapeOpaque:
			emitOpaqueVerifyHelper(&b, bind)
		case bind.ResultShape.kind == shapeClassRef:
			emitClassRefVerifyHelper(&b, bind)
		case bindingUsesExistential(bind):
			emitExistentialVerifyHelper(&b, bind)
		case bindingIsEffect(bind):
			emitEffectVerifyHelper(&b, bind)
		case bindingHasResilientParam(bind):
			emitVerifyHelper(&b, bind)
		default:
			emitFallibleVerifyHelper(&b, bind)
		}
	}
	emitStringBalance(&b, bound)
	emitHashedBalance(&b, bound)
	emitArrayBalance(&b, bound)
	for _, receiver := range receivers {
		if receiver.foundationData {
			continue
		}
		for _, method := range receiver.Methods {
			if valueChainUndifferentiated(method) {
				continue
			}
			fmt.Fprintf(&b, "\nfunc verify%s%s(", receiver.GoName, method.GoName)
			first := true
			for i, typ := range receiver.InitParams {
				if !first {
					b.WriteString(", ")
				}
				first = false
				fmt.Fprintf(&b, "init%d %s", i, typ)
			}
			for i, typ := range method.Params {
				if !first {
					b.WriteString(", ")
				}
				first = false
				fmt.Fprintf(&b, "method%d %s", i, typ)
			}
			b.WriteString(") string {\n")
			fmt.Fprintf(&b, "\tv, err := lib.%s(", receiver.primaryConstructor())
			for i := range receiver.InitParams {
				if i > 0 {
					b.WriteString(", ")
				}
				fmt.Fprintf(&b, "init%d", i)
			}
			if receiver.InitThrows {
				// The constructor's throw is "threw" and
				// nothing else is; there is no receiver to
				// close on that path.
				b.WriteString(")\n\tif err != nil {\n")
				b.WriteString("\t\tvar thrown *swiftruntime.SwiftError\n")
				b.WriteString("\t\tif !errors.As(err, &thrown) { panic(err) }\n")
				b.WriteString("\t\treturn \"threw\"\n\t}\n")
			} else {
				b.WriteString(")\n\tif err != nil { panic(err) }\n")
			}
			if voidMethod(method) {
				emitVoidVerifyTail(&b, g.voidWitnesses(receiver.Properties), method, receiver.InitThrows)
				continue
			}
			fmt.Fprintf(&b, "\tgot, err := v.%s(", method.GoName)
			first = true
			if method.Async {
				b.WriteString("context.Background()")
				first = false
			}
			for i := range method.Params {
				if !first {
					b.WriteString(", ")
				}
				first = false
				fmt.Fprintf(&b, "method%d", i)
			}
			if method.Throws || receiver.InitThrows {
				// A Swift throw is "threw" and nothing else is:
				// a handle or plan failure is a generator bug
				// and panics, so a binding that never runs
				// cannot agree with a Swift expression that
				// threw. The receiver is closed on both paths.
				b.WriteString(")\n\tif err != nil {\n")
				b.WriteString("\t\tvar thrown *swiftruntime.SwiftError\n")
				b.WriteString("\t\tif !errors.As(err, &thrown) { panic(err) }\n")
				b.WriteString("\t\tif err := v.Close(); err != nil { panic(err) }\n")
				b.WriteString("\t\treturn \"threw\"\n\t}\n")
				b.WriteString("\tif err := v.Close(); err != nil { panic(err) }\n")
				fmt.Fprintf(&b, "\treturn \"ok:\" + %s\n}\n", verifyRender(method.Result))
				continue
			}
			b.WriteString(")\n\tif err != nil { panic(err) }\n")
			b.WriteString("\tif err := v.Close(); err != nil { panic(err) }\n")
			fmt.Fprintf(&b, "\treturn %s\n}\n", verifyRender(method.Result))
		}
	}
	// The lifetime suites below are selected by CAPABILITY, not by fixture
	// type name. A name switch here (it read `case "AccS1"`, `"AccComputed"`,
	// `"AccClass"`) meant that renaming a fixture type silently stopped
	// emitting the tooth: no failure, no signal, the expectation simply
	// disappeared. Each predicate is a conjunction of what its test body
	// USES, so a module that satisfies the predicate can always compile the
	// body that follows.
	//
	// Each selector takes the FIRST receiver satisfying its predicate, in the
	// order the generator recorded them (alphabetical by type name). That
	// keeps emission deterministic if a module later gains a second
	// satisfying type.
	lifetimeRecv, lifetimeMethod, hasLifetime := lifetimeReceiver(receivers)
	if hasLifetime {
		fmt.Fprintf(&b, `
func TestReceiverLifetime(t *testing.T) {
	requireImage(t)
	v, err := lib.%s(%d)
	if err != nil { t.Fatal(err) }
	if _, err := v.%s(%d); err != nil { t.Fatal(err) }
	if err := v.Close(); err != nil { t.Fatal(err) }
	if _, err := v.%s(%d); err == nil { t.Fatal("call after Close returned no error") }
	if err := v.Close(); err != nil { t.Fatal(err) }
}

`, lifetimeRecv.primaryConstructor(), lifetimeSampleInt(0),
			lifetimeMethod.GoName, lifetimeSampleInt(1),
			lifetimeMethod.GoName, lifetimeSampleInt(1))
	}
	// The setter suite contrasts a STORED property, which returns what was
	// written, against a COMPUTED one, which returns what its getter makes of
	// it. Selecting the two by capability needs PropertyBinding.IsComputed:
	// before that fact was recorded this gate was a switch on the fixture's
	// own type names, because HasSetter alone cannot tell the computed
	// `AccComputed.v` from the stored `AccS1.a` and emitting the computed
	// expectation against a stored property would emit a test that is wrong.
	//
	// The expectation itself is measured rather than derived -- see
	// setterComputedWant -- and a narrower-but-true gate beats a
	// general-but-wrong one, which is why the predicate demands the exact
	// shape the body writes rather than anything weaker.
	setters, hasSetters := settersReceivers(receivers)
	if hasSetters {
		fmt.Fprintf(&b, `
func TestReceiverPropertySetters(t *testing.T) {
	requireImage(t)
	v, err := lib.%s(%d)
	if err != nil { t.Fatal(err) }
	if err := v.Set%s(%d); err != nil { t.Fatal(err) }
	got, err := v.%s()
	if err != nil || got != %d { t.Fatalf("%s.%s after Set%s = %%d, %%v; want %d", got, err) }
	if err := v.Close(); err != nil { t.Fatal(err) }
	a, err := lib.%s(%d)
	if err != nil { t.Fatal(err) }
	if err := a.Set%s(%d); err != nil { t.Fatal(err) }
	got, err = a.%s()
	if err != nil || got != %d { t.Fatalf("%s.%s after Set%s = %%d, %%v; want %d", got, err) }
	if err := a.Close(); err != nil { t.Fatal(err) }
}
`, setters.Computed.primaryConstructor(), setterInitArg,
			setters.ComputedProp.GoName, setterComputedSet,
			setters.ComputedProp.GoName, setterComputedWant,
			setters.Computed.TypeName, setters.ComputedProp.Name, setters.ComputedProp.GoName, setterComputedWant,
			setters.Stored.primaryConstructor(), setterInitArg,
			setters.StoredProp.GoName, setterStoredSet,
			setters.StoredProp.GoName, setterStoredSet,
			setters.Stored.TypeName, setters.StoredProp.Name, setters.StoredProp.GoName, setterStoredSet)
	}
	classRecv, deinitCounter, hasClassLifetime := classLifetimeReceiver(receivers, bound, g.deinitObservers())
	if hasClassLifetime {
		fmt.Fprintf(&b, `
func TestClassReceiverLifetime(t *testing.T) {
	requireImage(t)
	before, err := lib.%s()
	if err != nil { t.Fatal(err) }
	v, err := lib.%s(%s)
	if err != nil { t.Fatal(err) }
	if err := v.Close(); err != nil { t.Fatal(err) }
	after, err := lib.%s()
	if err != nil { t.Fatal(err) }
	if after != before+1 { t.Fatalf("%s deinit count = %%d, want %%d", after, before+1) }
	if err := v.Close(); err != nil { t.Fatal(err) }
	afterClose, err := lib.%s()
	if err != nil { t.Fatal(err) }
	if afterClose != after { t.Fatalf("%s deinit count after second Close = %%d, want %%d", afterClose, after) }
}
`, deinitCounter.GoName, classRecv.primaryConstructor(), lifetimeSampleArgs(len(classRecv.InitParams)),
			deinitCounter.GoName, classRecv.TypeName,
			deinitCounter.GoName, classRecv.TypeName)
	}

	// The handle gates go last. A mutation elsewhere in the package can
	// fault rather than disagree, and a fault in a gate that ran first
	// would stop the differential from running at all, which reads as a
	// build error rather than as a caught mutation.
	g.emitHandleGates(&b, bound, receivers)

	// Settle the speculative math import against what was actually
	// rendered. The import line spells "math"; every use spells math., so
	// the absence of that substring is exactly the unused-import build
	// failure, caught here instead of by the compiler.
	out := b.Bytes()
	if !bytes.Contains(out, []byte("math.")) {
		out = bytes.Replace(out, []byte("\t\"math\"\n"), nil, 1)
	}

	src, err := format.Source(out)
	if err != nil {
		return nil, fmt.Errorf("format generated test for %s: %w", pkg, err)
	}
	return src, nil
}

// staticSwiftExpr spells a static member on its type. A property is read, not
// called, and a method is called with the row's arguments. The type is spelled
// module-qualified so that the expectation names the same declaration the
// symbol does.
func staticSwiftExpr(bind Binding, swiftArgs string) string {
	expr := bind.SwiftReceiver + "." + bind.SwiftName
	if bind.StaticMethod {
		expr += "(" + swiftArgs + ")"
	}
	return expr
}

// ownedValuePropertiesFor answers the getters bound on the owned value of
// that nominal, or nil when no owned value of that name carries any.
func ownedValuePropertiesFor(owned []OwnedValue, name string) []PropertyBinding {
	for _, v := range owned {
		if v.TypeName == name {
			return v.Properties
		}
	}
	return nil
}

func receiverForValueResult(receivers []ReceiverBinding, name string) (ReceiverBinding, bool) {
	for _, receiver := range receivers {
		if receiver.TypeName == name {
			return receiver, true
		}
	}
	return ReceiverBinding{}, false
}

func emitValueResultVerifyHelper(b *bytes.Buffer, bind Binding, property PropertyBinding) {
	fmt.Fprintf(b, "func swiftVerify%s%s(", bind.GoName, property.GoName)
	for i, typ := range bind.Params {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(b, "a%d %s", i, typ)
	}
	b.WriteString(") string {\n")
	fmt.Fprintf(b, "\tv, err := lib.%s(", bind.GoName)
	for i := range bind.Params {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(b, "a%d", i)
	}
	b.WriteString(")\n\tif err != nil { panic(err) }\n")
	fmt.Fprintf(b, "\tgot, err := v.%s()\n\tif err != nil { panic(err) }\n", property.GoName)
	b.WriteString("\tif err := v.Close(); err != nil { panic(err) }\n")
	fmt.Fprintf(b, "\treturn %s\n}\n\n", verifyRender(property.Type))
}

// emitVoidVerifyTail finishes the verify helper of a Void method: the call,
// one read per witness property, and the "|"-joined rendering the Swift side
// of the row builds by interpolation. The receiver has been constructed and
// bound to v by the caller.
func emitVoidVerifyTail(b *bytes.Buffer, witnesses []PropertyBinding, method MethodBinding, initThrows bool) {
	fmt.Fprintf(b, "\tif err := v.%s(", method.GoName)
	for i := range method.Params {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(b, "method%d", i)
	}
	b.WriteString("); err != nil { panic(err) }\n")
	var parts []string
	for i, w := range witnesses {
		name := fmt.Sprintf("w%d", i)
		fmt.Fprintf(b, "\t%s, err := v.%s()\n\tif err != nil { panic(err) }\n", name, w.GoName)
		parts = append(parts, renderValue(w.Type, name))
	}
	b.WriteString("\tif err := v.Close(); err != nil { panic(err) }\n")
	state := strings.Join(parts, " + \"|\" + ")
	if initThrows {
		state = "\"ok:\" + " + state
	}
	fmt.Fprintf(b, "\treturn %s\n}\n", state)
}

// verifyRender is the Go expression a verify helper returns for a value
// of the given Go type, rendered the way Swift's print renders it. A
// Double prints as 9.0 where fmt.Sprint prints 9, so a float result goes
// through the package's swiftFloat renderer.
func verifyRender(goType string) string {
	return renderValue(goType, "got")
}

// renderValue is [verifyRender] for a named Go expression.
func renderValue(goType, expr string) string {
	switch goType {
	case "float64":
		return "swiftFloat(" + expr + ")"
	case "float32":
		// At Float's own precision: widening 3.14159 to a Double and
		// printing that gives 3.141590118408203, which Swift never
		// prints (TestNarrowIntegerE2EWithPolarityProof).
		return "swiftFloat32(" + expr + ")"
	}
	return "fmt.Sprint(" + expr + ")"
}

func (g *Generator) receiverSwiftArgs(receiver ReceiverBinding, row int) string {
	var out []string
	for i, label := range receiver.InitLabels {
		lit, _ := g.receiverSample(receiver, row, i)
		if label != "" {
			lit = label + ": " + lit
		}
		out = append(out, lit)
	}
	return strings.Join(out, ", ")
}

func receiverMethodSwiftArgs(receiver ReceiverBinding, method MethodBinding, row int) string {
	var out []string
	for i, label := range method.Labels {
		lit := receiverMethodSampleSwift(receiver, method, row, i)
		if label != "" {
			lit = label + ": " + lit
		}
		out = append(out, lit)
	}
	return strings.Join(out, ", ")
}

func (g *Generator) receiverGoArgs(receiver ReceiverBinding, method MethodBinding, row int) string {
	var out []string
	for i := range receiver.InitParams {
		_, lit := g.receiverSample(receiver, row, i)
		out = append(out, lit)
	}
	for i := range method.Params {
		out = append(out, receiverMethodSampleGo(receiver, method, row, i))
	}
	return strings.Join(out, ", ")
}

func (g *Generator) receiverPropertyGoArgs(receiver ReceiverBinding, row int) string {
	var out []string
	for i := range receiver.InitParams {
		_, lit := g.receiverSample(receiver, row, i)
		out = append(out, lit)
	}
	return strings.Join(out, ", ")
}

// receiverSampleSwift and receiverSampleGo render one sample value twice, as
// Swift spells it and as Go spells it. Every type [receiverGoType] admits has a
// case here; the default is unreachable, and it is "0" rather than a panic
// because a generator that crashed on an unexpected type would be worse than
// one whose differential disagrees.
func receiverSampleSwift(typ string, row, i int) string {
	switch typ {
	case "int", "int64":
		return strconv.Itoa(sampleInt(row, i))
	case "bool":
		return strconv.FormatBool(sampleBool(row, i))
	case "float64":
		return sampleFloat(row, i)
	case "float32":
		// The Double schedule narrowed to a Float on both sides, as
		// sampleShape spells a top-level Float.
		return "Float(" + sampleFloat(row, i) + ")"
	case "OptionalInt":
		return receiverSampleOptionalInt(row, i, true)
	case "string":
		// Swift source is UTF-8, so the same bytes appear on both
		// sides: this writes the sample out as a Swift literal and
		// receiverSampleGo writes the identical bytes as a Go one.
		return swiftStringLiteral(receiverSampleText(row, i))
	case "*CallbackStringVoid":
		return "{ _ in }"
	default:
		panic(fmt.Sprintf("unhandled receiver sample type for Swift: %s", typ))
	}
}

// receiverSampleOptionalInt is the Int? sample at position i of row row,
// spelled for Swift or for Go. Three of every four rows are .some and one is
// .none, the schedule sampleShape uses for a top-level optional, so a binding
// that confuses the two is wrong on some row whichever way it confuses them.
func receiverSampleOptionalInt(row, i int, swift bool) string {
	if (row+i)%4 == 3 {
		if swift {
			return "nil"
		}
		return "OptionalInt{}"
	}
	v := strconv.Itoa(sampleInt(row, i))
	if swift {
		return v
	}
	return "OptionalInt{Value: " + v + ", Some: true}"
}

// receiverSampleText is the sample String at position i of row row.
//
// It is a PATH rather than an arbitrary word, because the receiver this was
// added for is Foundation.URL and a URL built from a path is what the
// comparison is about. The rows differ in depth, in extension and in whether
// the last component is empty, so a binding that dropped a component, kept the
// trailing slash or lost the extension is a different string on some row.
func receiverSampleText(row, i int) string {
	switch row % 4 {
	case 0:
		return "/tmp/swiftgo-v1"
	case 1:
		return "/usr/share/a long component name/file.txt"
	case 2:
		return "/private/var/tmp"
	default:
		return "/tmp/" + strconv.Itoa(1000*i+row) + "/leaf.dat"
	}
}

func receiverSampleGo(typ string, row, i int) string {
	switch typ {
	case "int", "int64":
		return strconv.Itoa(sampleInt(row, i))
	case "bool":
		return strconv.FormatBool(sampleBool(row, i))
	case "float64":
		return sampleGoFloat(row, i)
	case "float32":
		return "float32(" + sampleGoFloat(row, i) + ")"
	case "OptionalInt":
		return receiverSampleOptionalInt(row, i, false)
	case "string":
		return strconv.Quote(receiverSampleText(row, i))
	case "*CallbackStringVoid":
		return "sampleCallbackStringVoid(func(string) {})"
	default:
		panic(fmt.Sprintf("unhandled receiver sample type for Go: %s", typ))
	}
}

// sampleArgs renders one argument row twice: as Swift spells the call, with
// argument labels, and as Go spells it, without them.
func sampleArgs(bind Binding, row int) (swift, goCall string) {
	var sw, gc []string
	for i, s := range bind.ParamShapes {
		if s.kind == shapeObjCDelegate {
			// The Swift side builds the conformer the preamble
			// declared; the Go side realizes a class whose method
			// answers the same number. The two conformers are
			// DIFFERENT implementations of one protocol -- Swift's
			// compiled class and Go's runtime-realized one -- so
			// the row compares the boundary's treatment of them
			// rather than two spellings of a literal.
			n := sampleInt(row, i)
			sw = append(sw, delegateConformerName(s)+"("+strconv.Itoa(n)+")")
			gc = append(gc, "sample"+delegateTypeName(s.structName)+"("+strconv.Itoa(n)+")")
			continue
		}
		if s.kind == shapeExistential {
			// A container is not a literal: it is obtained by calling
			// something that returns one. Rotating through the
			// producers by row is what puts both residencies through
			// the same generated binding, since which one a payload
			// lands in is the payload's property and not the call's.
			made := bind.Producers[i]
			p := made[row%len(made)]
			n := sampleInt(row, i)
			sw = append(sw, p.SwiftName+"("+strconv.Itoa(n)+")")
			gc = append(gc, existentialProducerCall(s, p, n))
			continue
		}
		lit, goLit := sampleShape(s, row, i)
		if bind.Throws && s.kind == shapeScalar && s.goType != "bool" {
			// sampleInt is negative in row 1 and the same positive
			// value in every other row, which for a throwing
			// declaration means whichever branch its predicate takes
			// on a positive argument is the only branch five of the
			// six rows exercise, and a zero — the argument
			// swifterrorxNative succeeds on — is never tried at all.
			// A differential that only ever saw the thrown path
			// would agree with Swift about the error and never once
			// compare a returned value.
			v := strconv.Itoa(throwSampleInt(row, i))
			lit, goLit = v, v
		}
		gc = append(gc, goLit)
		if s.variadic && lit == "" {
			// A variadic passed no elements is written by leaving
			// the argument out altogether. Rendering it as an empty
			// literal, or as a label with nothing after it, is not
			// Swift; the Go side still passes an empty slice, and
			// the Array Swift builds for the call is the empty
			// singleton either way.
			continue
		}
		if label := bind.Labels[i]; label != "" {
			sw = append(sw, label+": "+lit)
		} else {
			sw = append(sw, lit)
		}
	}
	return strings.Join(sw, ", "), strings.Join(gc, ", ")
}

// throwSampleInt is the integer argument a throwing declaration is compared on
// at parameter position i in row r.
//
// The schedule is chosen so that both branches of every throwing predicate in
// the fixture are taken. Zero is included because swifterrorxNative throws on
// any non-zero code and succeeds only there; the negatives are included
// because swifterrorxVoid and swifterrorxBoxed throw on a negative code and
// succeed on zero and above. Which branch a given declaration takes is not
// this function's business — Swift's own answer is the expectation — but a
// schedule that never crossed a predicate would compare one branch six times.
func throwSampleInt(r, i int) int {
	schedule := [...]int{0, -1, 3, -7, 11, -13}
	v := schedule[r%len(schedule)]
	if v == 0 {
		return 0
	}
	// The position shifts the magnitude so that two arguments delivered to
	// the wrong registers are different numbers, without crossing zero.
	if v < 0 {
		return v - i
	}
	return v + i
}

// effectSwiftExpr renders the Swift side of a differential row for a binding
// whose answer is an effect: whether it threw, and what it wrote back through
// an inout address.
//
// It is a closure expression rather than a call because both facts need
// statements. An inout argument needs a var to take the address of, and a
// throw needs a do/catch — and the rendered string is the whole point of the
// comparison: Swift decides what "ok:42" and "threw" mean for this
// declaration, and Go has to arrive at the same string by its own route.
func effectSwiftExpr(bind Binding, row int) string {
	var pre, args, tail strings.Builder
	pre.WriteString("{ () -> String in ")
	tail.WriteString("\"ok")
	for i, s := range bind.ParamShapes {
		if i > 0 {
			args.WriteString(", ")
		}
		lit, _ := sampleShape(s, row, i)
		if bind.Throws && s.kind == shapeScalar && s.goType != "bool" {
			lit = strconv.Itoa(throwSampleInt(row, i))
		}
		spelling := lit
		if bindingInOut(bind, i) {
			fmt.Fprintf(&pre, "var a%d = %s; ", i, lit)
			spelling = fmt.Sprintf("&a%d", i)
			if s.kind == shapeStruct && !s.frozen {
				// Field by field, because the Go side reads the
				// value back through the type's accessors and
				// cannot render a resilient struct whole. The
				// alternative is comparing against Swift's
				// description, which is not part of the ABI.
				for _, f := range s.fields {
					fmt.Fprintf(&tail, ":\\(a%d.%s)", i, f.name)
				}
			} else {
				fmt.Fprintf(&tail, ":\\(a%d)", i)
			}
		}
		if label := bind.Labels[i]; label != "" {
			args.WriteString(label + ": " + spelling)
		} else {
			args.WriteString(spelling)
		}
	}
	call := bind.SwiftName + "(" + args.String() + ")"
	var body strings.Builder
	if bind.Throws {
		body.WriteString("do { ")
		if bind.Result != "" {
			fmt.Fprintf(&body, "let r = try %s; ", call)
		} else {
			fmt.Fprintf(&body, "try %s; ", call)
		}
	} else if bind.Result != "" {
		fmt.Fprintf(&body, "let r = %s; ", call)
	} else {
		fmt.Fprintf(&body, "%s; ", call)
	}
	if bind.Result != "" {
		tail.WriteString(":\\(r)")
	}
	tail.WriteString("\"")
	fmt.Fprintf(&body, "return %s", tail.String())
	if bind.Throws {
		body.WriteString(" } catch { return \"threw\" }")
	}
	return pre.String() + body.String() + " }()"
}

// bindingIsEffect reports whether a binding's differential answer is an effect
// rather than a plain value.
func bindingIsEffect(bind Binding) bool {
	if bind.Throws || bind.Result == "" {
		return true
	}
	for _, io := range bind.InOut {
		if io {
			return true
		}
	}
	return false
}

// sampleShape renders one argument's sample value as a Swift literal and a
// Go literal for the same row. A resilient struct parameter is rendered by
// the binding's verify helper, whose arguments are the struct's field values;
// sampleArgs returns the field values and the caller routes them through the
// helper.
func sampleShape(s shape, row, i int) (swift, goLit string) {
	switch s.kind {
	case shapeScalar:
		if s.goType == "bool" {
			b := sampleBool(row, i)
			return strconv.FormatBool(b), strconv.FormatBool(b)
		}
		v := sampleInt(row, i)
		return strconv.Itoa(v), strconv.Itoa(v)
	case shapeDouble:
		return sampleFloat(row, i), sampleGoFloat(row, i)
	case shapeFloat:
		v := sampleFloat(row, i)
		return "Float(" + v + ")", "float32(" + sampleGoFloat(row, i) + ")"
	case shapeSubword:
		v := sampleInt(row, i)
		return s.swift + "(" + strconv.Itoa(v) + ")", s.goType + "(" + strconv.Itoa(v) + ")"
	case shapeVector:
		// Each lane gets its own sample so that a lane delivered to the
		// wrong half of the register is a wrong number, not the same one.
		var sw, gc []string
		for lane := 0; lane < 4; lane++ {
			s, g := sampleFloatLane(row, i*4+lane)
			sw = append(sw, s)
			gc = append(gc, g)
		}
		return "SIMD4<Float>(" + strings.Join(sw, ", ") + ")",
			"[4]float32{" + strings.Join(gc, ", ") + "}"
	case shapeArray:
		// The lengths run 0 through 3 across the rows, so the empty
		// Array — which is Swift's shared singleton rather than an
		// allocation — is compared as well as the allocating cases.
		n := (row + i) % 4
		var sw, gc []string
		for k := 0; k < n; k++ {
			es, eg := sampleArrayElement(s.elems[0], row, i, k)
			sw = append(sw, es)
			gc = append(gc, eg)
		}
		if s.variadic {
			// A variadic takes its elements loose: f(1, 2, 3),
			// never f([1, 2, 3]), which does not compile.
			return strings.Join(sw, ", "),
				s.goType + "{" + strings.Join(gc, ", ") + "}"
		}
		return "[" + strings.Join(sw, ", ") + "]",
			s.goType + "{" + strings.Join(gc, ", ") + "}"
	case shapeClosure:
		// The body differs by row and by position, so a binding that
		// lends the wrong loan, or the same loan twice, computes with
		// the wrong one. Swift's &* and &+ wrap, which is what Go's
		// arithmetic does, so the two sides agree on overflow too.
		m, a := 3+row, 7+i
		return fmt.Sprintf("{ x in x &* %d &+ %d }", m, a),
			fmt.Sprintf("func(x int) int { return x*%d + %d }", m, a)
	case shapeEscaping:
		// The Swift side is a closure literal, as it is for a
		// nonescaping one; the Go side is a callback value, because
		// that is what the generated signature takes. The helper is
		// emitted into the generated test file and registers the
		// callback with the handle, which revokes it at Close.
		m, a := 3+row, 7+i
		if s.callbackFunc == "func() int" {
			return fmt.Sprintf("{ %d }", m*1000+a),
				fmt.Sprintf("sample%s(func() int { return %d })", callbackTypeName(s), m*1000+a)
		}
		if s.callbackFunc == "func() string" {
			v := sampleString(row, i)
			return "{ " + swiftStringLiteral(v) + " }",
				fmt.Sprintf("sample%s(func() string { return %s })", callbackTypeName(s), strconv.Quote(v))
		}
		if s.callbackFunc == "func(string)" {
			return "{ _ in }",
				fmt.Sprintf("sample%s(func(string) {})", callbackTypeName(s))
		}
		return fmt.Sprintf("{ x in x &* %d &+ %d }", m, a),
			fmt.Sprintf("sample%s(func(x int) int { return x*%d + %d })", callbackTypeName(s), m, a)
	case shapeBlock:
		// Swift writes a block argument as an ordinary closure literal
		// and converts it at the call site, so the Swift side of the
		// row is spelled exactly as the closure tiers are; what differs
		// is the object the Go side builds. The body varies by row and
		// by position, so a binding that passed the wrong block, or the
		// same block twice, computes with the wrong one.
		m, a := 3+row, 7+i
		return fmt.Sprintf("{ x in x &* %d &+ %d }", m, a),
			fmt.Sprintf("sample%s(func(x int) int { return x*%d + %d })", blockTypeName(s), m, a)
	case shapeString:
		v := sampleString(row, i)
		// The same bytes on both sides: Swift source is UTF-8, so the
		// literal is written out as it is, and strconv.Quote escapes
		// the non-ASCII scalars into the identical Go bytes.
		return swiftStringLiteral(v), strconv.Quote(v)
	case shapeEnum:
		// Every case is reached across the rows, so a tag read from the
		// wrong byte or offset by one is a different case.
		c := s.enumCases[row%len(s.enumCases)]
		return s.enumName + "." + c, s.goType + exportName(c)
	case shapeOptional:
		// Three of every four rows are .some and one is .none, so a
		// binding that confuses the two is wrong on some row whichever
		// way it confuses them, and the .some rows still reach every
		// case of an enum payload.
		if (row+i)%4 == 3 {
			return "nil", s.goType + "{}"
		}
		sw, gc := sampleShape(s.elems[0], row, i)
		return sw, s.goType + "{Value: " + gc + ", Some: true}"
	case shapeDictionary:
		return sampleDictionary(s, row, i)
	case shapeSet:
		return sampleSet(s, row, i)
	case shapeStruct:
		if !s.frozen {
			// The Swift side constructs the value; the Go side routes the
			// same field values through the verify helper.
			return structSwiftLiteral(s, row), structGoFields(s, row, i)
		}
		return structSwiftLiteral(s, row), structGoLiteral(s, row, i)
	}
	return "0", "0"
}

// hashedCounts is how many distinct entries each row's hashed collection
// holds. Row 0 is empty, because an empty collection is the one the array
// intrinsic answers with a shared singleton rather than a buffer.
var hashedCounts = [sampleRows]int{0, 1, 2, 3, 2, 3}

// sampleDictionary renders a Dictionary argument. The keys are distinct: a
// dictionary literal with a repeated key does not replace the value, it traps,
// so a duplicate belongs in the Set rows and in b3dxUpsertCount rather than
// here.
func sampleDictionary(s shape, row, pos int) (swift, goLit string) {
	n := hashedCounts[row]
	if n == 0 {
		return "[:]", s.goType + "{}"
	}
	var sw, gc []string
	for j := 0; j < n; j++ {
		ks, kg := hashedKeySample(s.elems[0], row, pos, j)
		vs, vg := hashedValueSample(s.elems[1], row, pos, j)
		sw = append(sw, ks+": "+vs)
		gc = append(gc, kg+": "+vg)
	}
	return "[" + strings.Join(sw, ", ") + "]",
		s.goType + "{" + strings.Join(gc, ", ") + "}"
}

// sampleSet renders a Set argument. Every non-empty row repeats its first
// element, so the differential itself asks Swift what an equal element does to
// the count. A row of distinct elements alone would pass against a lowering
// that appended, which is the wrong implementation this repetition catches.
func sampleSet(s shape, row, pos int) (swift, goLit string) {
	n := hashedCounts[row]
	if n == 0 {
		return "[]", s.goType + "{}"
	}
	var sw, gc []string
	for j := 0; j < n; j++ {
		es, eg := hashedKeySample(s.elems[0], row, pos, j)
		sw = append(sw, es)
		gc = append(gc, eg)
	}
	sw = append(sw, sw[0])
	gc = append(gc, gc[0])
	return "[" + strings.Join(sw, ", ") + "]",
		s.goType + "{" + strings.Join(gc, ", ") + "}"
}

// hashedKeySample is entry j's key or element. Row 3 makes its last String
// long enough to be heap-backed, so the rows cover both String storage forms.
func hashedKeySample(s shape, row, pos, j int) (swift, goLit string) {
	if s.kind == shapeString {
		text := fmt.Sprintf("k%d-%d", pos, j)
		if row == 3 && j == hashedCounts[row]-1 {
			text = fmt.Sprintf("a key %d-%d comfortably past the inline limit", pos, j)
		}
		return swiftStringLiteral(text), strconv.Quote(text)
	}
	v := strconv.Itoa(100*pos + 3*j + row)
	return v, v
}

// hashedValueSample is entry j's value.
func hashedValueSample(s shape, row, pos, j int) (swift, goLit string) {
	switch s.kind {
	case shapeString:
		text := fmt.Sprintf("v%d-%d-%d", pos, row, j)
		return swiftStringLiteral(text), strconv.Quote(text)
	case shapeDouble:
		// Plain finite values: a Dictionary's value is only ever compared
		// through a lookup here, and infinity and NaN belong to the rows
		// that measure Double itself.
		v := strconv.FormatFloat(1.5+float64(j)+float64(row)/4, 'f', -1, 64)
		return v, v
	default:
		v := strconv.Itoa(1000*pos + 11*j + row)
		return v, v
	}
}

// sampleArrayElement renders element k of the Array at parameter position i in
// row r, as a Swift literal and as a Go literal for the same value.
//
// The values vary with k so that an element written at the wrong stride, or
// read back from the wrong offset, is a different number rather than the same
// one repeated. Infinities and NaN are left to the scalar rows: what an Array
// turns on is the buffer, not the encoding of one float.
func sampleArrayElement(e shape, row, i, k int) (swift, goLit string) {
	switch e.kind {
	case shapeDouble:
		v := 1.25 + float64(k)/4
		if row%2 == 1 {
			v = -v
		}
		lit := strconv.FormatFloat(v, 'f', -1, 64)
		return lit, lit
	case shapeFloat:
		v := float32(1.5 + float64(k)/4)
		if row%2 == 1 {
			v = -v
		}
		lit := strconv.FormatFloat(float64(v), 'f', -1, 32)
		return "Float(" + lit + ")", "float32(" + lit + ")"
	default:
		v := sampleInt(row, i) + 11*k
		return strconv.Itoa(v), strconv.Itoa(v)
	}
}

// structSwiftLiteral renders a struct value as Swift constructs it:
// TypeName(field: value, ...).
func structSwiftLiteral(s shape, row int) string {
	var parts []string
	for _, f := range s.fields {
		parts = append(parts, f.name+": "+structFieldSample(f, row))
	}
	return s.structName + "(" + strings.Join(parts, ", ") + ")"
}

// structGoLiteral renders a frozen struct value as a Go composite literal.
func structGoLiteral(s shape, row, pos int) string {
	var parts []string
	for _, f := range s.fields {
		parts = append(parts, exportName(f.name)+": "+structFieldSample(f, row))
	}
	return s.structName + "{" + strings.Join(parts, ", ") + "}"
}

// structGoFields renders the field values of a struct parameter, used as the
// arguments of a verify helper that constructs the value through its
// initializer.
func structGoFields(s shape, row, pos int) string {
	var parts []string
	for _, f := range s.fields {
		parts = append(parts, structFieldSample(f, row))
	}
	return strings.Join(parts, ", ")
}

// structFieldSample is the sample value for one stored field.
func structFieldSample(f structField, row int) string {
	v := sampleInt(row, f.offset/8)
	if f.goType != "int" {
		return f.goType + "(" + strconv.Itoa(v) + ")"
	}
	return strconv.Itoa(v)
}

// stringSlice renders a []string as a Go composite literal, using nil for an
// empty one so that gofmt has nothing to complain about.
func stringSlice(in []string) string {
	if len(in) == 0 {
		return "nil"
	}
	var b strings.Builder
	b.WriteString("[]string{")
	for i, s := range in {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "%q", s)
	}
	b.WriteString("}")
	return b.String()
}

// asyncSwiftExpr renders the Swift side of a differential row for an async
// binding.
//
// It is a closure expression for the reason effectSwiftExpr is: a throwing
// async call needs a do/catch, and the rendered string is the comparison.
// Swift decides what "ok:22" and "threw" mean for this declaration, and Go has
// to arrive at the same string by its own route -- through a task it created,
// a frame it allocated, and a resume funclet it wrote.
func asyncSwiftExpr(bind Binding, row int) string {
	var args strings.Builder
	for i, s := range bind.ParamShapes {
		if i > 0 {
			args.WriteString(", ")
		}
		lit, _ := sampleShape(s, row, i)
		if bind.Throws {
			lit = strconv.Itoa(throwSampleInt(row, i))
		}
		if label := bind.Labels[i]; label != "" {
			args.WriteString(label + ": " + lit)
		} else {
			args.WriteString(lit)
		}
	}
	call := bind.SwiftName + "(" + args.String() + ")"
	if bind.AsyncStatic {
		// A static member is written on its type, module-qualified, so
		// the expectation names the same declaration the symbol does.
		call = bind.SwiftReceiver + "." + call
	}
	// What the two sides compare for an indirect result is one of the
	// value's own properties. A resilient struct has no printed form Go
	// could reproduce and no layout Go is entitled to decode, so Swift
	// reads the property on both sides: here directly, and on the Go side
	// through the same getter on the buffer this package owns.
	read := "\\(r)"
	if len(bind.AsyncWitnessSwift) > 0 {
		var parts []string
		for _, p := range bind.AsyncWitnessSwift {
			parts = append(parts, "\\(r."+p+")")
		}
		read = strings.Join(parts, "|")
	}
	if bind.Throws {
		return "await { () async -> String in do { let r = try await " + call +
			"; return \"ok:" + read + "\" } catch { return \"threw\" } }()"
	}
	return "await { () async -> String in let r = await " + call + "; return \"ok:" + read + "\" }()"
}

// emitAsyncVerifyHelper writes the Go side of an async differential row.
//
// A Swift throw becomes the string "threw" and nothing else does, for the
// reason emitEffectVerifyHelper gives: any other error is a handle, plan or
// task failure, which is a bug in the generator rather than an answer this row
// is entitled to render, and turning it into "threw" would let a binding that
// never ran agree with a Swift expression that threw.
func emitAsyncVerifyHelper(b *bytes.Buffer, bind Binding) {
	fmt.Fprintf(b, "func swiftVerify%s(", bind.GoName)
	for i, t := range bind.Params {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(b, "a%d %s", i, t)
	}
	b.WriteString(") string {\n")
	var args []string
	for i := range bind.Params {
		args = append(args, fmt.Sprintf("a%d", i))
	}
	call := "context.Background()"
	if len(args) > 0 {
		call += ", " + strings.Join(args, ", ")
	}
	fmt.Fprintf(b, "\tgot, err := lib.%s(%s)\n", bind.GoName, call)
	b.WriteString("\tif err != nil {\n")
	if bind.Throws {
		b.WriteString("\t\tvar thrown *swiftruntime.SwiftError\n")
		b.WriteString("\t\tif !errors.As(err, &thrown) { panic(err) }\n")
		b.WriteString("\t\treturn \"threw\"\n")
	} else {
		b.WriteString("\t\tpanic(err)\n")
	}
	b.WriteString("\t}\n")
	if len(bind.AsyncWitnessGo) > 0 {
		// The value the buffer holds, read back by Swift through the
		// type's own property, and then destroyed through the type's
		// own witness. Dropping it instead would leak the buffer, and
		// a differential row is run six times.
		var parts []string
		for i, name := range bind.AsyncWitnessGo {
			fmt.Fprintf(b, "\tv%d, err := got.%s()\n\tif err != nil { panic(err) }\n", i, name)
			parts = append(parts, fmt.Sprintf("fmt.Sprint(v%d)", i))
		}
		b.WriteString("\tif err := got.Close(); err != nil { panic(err) }\n")
		fmt.Fprintf(b, "\treturn \"ok:\" + %s\n}\n\n", strings.Join(parts, ` + "|" + `))
		return
	}
	b.WriteString("\treturn \"ok:\" + fmt.Sprint(got)\n}\n\n")
}
