//go:build darwin || linux

package swiftdispatch

import (
	"errors"
	"fmt"
	"strings"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

// requirementSize is sizeof(ProtocolRequirement) on a 64-bit target: a 4-byte
// ProtocolRequirementFlags followed by a 4-byte relative pointer union. It is
// also the stride of the method descriptors the linker lays out after the
// requirements base descriptor, which is what makes the subtraction below an
// index rather than a byte offset.
//
// TargetProtocolDescriptor layout from include/swift/ABI/Metadata.h:
//
//	+0x00  uint32  Flags (bits 0..4 = ContextDescriptorKind, 3 = Protocol)
//	+0x04  int32   Parent
//	+0x08  int32   Name
//	+0x0c  uint32  NumRequirementsInSignature
//	+0x10  uint32  NumRequirements
const (
	requirementSize               = 8
	protocolDescriptorKindMask    = 0x1f
	protocolDescriptorKind        = 3
	protocolNumRequirementsOffset = 0x10
)

// A Route says where a call's function pointer comes from.
type Route string

const (
	// RouteDirect is an exported mangled symbol.
	RouteDirect Route = "direct"
	// RouteThunk is the exported dispatch thunk, <mangled>Tj, which reads
	// the entry out of a table hanging off the receiver.
	RouteThunk Route = "thunk"
	// RouteWitness is a word read out of a witness table the caller
	// supplies. It has no symbol; see [Conformance.Entry].
	RouteWitness Route = "witness"
)

// An Entry is a resolved entry point: the address to call, how it was reached,
// and what the self register must carry.
type Entry struct {
	// Addr is the address to call.
	Addr uintptr
	// Route is how Addr was obtained.
	Route Route
	// Symbol is the symbol Addr was resolved from, and is empty for a
	// witness, which has none.
	Symbol string
	// Self says what the self register carries: [swiftcall.SelfNone] for a
	// call that reads no receiver, [swiftcall.SelfPointer] for an instance,
	// [swiftcall.SelfMetatype] for a static or class member.
	Self swiftcall.SelfKind
}

// Resolve determines how a class or top-level member must be called by
// inspecting the loaded image's symbol table.
//
// Whenever a dispatch thunk (<mangled>Tj) is exported, Resolve chooses it over
// the direct symbol: an __allocating_init exports both symbols, and calling the
// direct symbol bypasses subclass overrides; other thunked members export no
// public direct symbol. The Swift declaration's "final", "open", or "public"
// spelling is not consulted because under -enable-library-evolution the symbol
// table is the sole authority.
//
// self specifies what the caller passes in the self register. Resolve does not
// infer it because instance and class member thunks have identical symbol-table
// forms.
func Resolve(rt *swiftruntime.Runtime, mangled string, self swiftcall.SelfKind) (Entry, error) {
	if rt == nil {
		return Entry{}, errors.New("swiftdispatch: nil runtime")
	}
	if mangled == "" {
		return Entry{}, errors.New("swiftdispatch: empty symbol")
	}
	if strings.IndexByte(mangled, 0) >= 0 {
		return Entry{}, fmt.Errorf("swiftdispatch: symbol %q contains NUL byte", mangled)
	}
	thunk := ThunkSymbol(mangled)
	if addr, err := rt.Symbol(thunk); err == nil && addr != 0 {
		return Entry{Addr: addr, Route: RouteThunk, Symbol: thunk, Self: self}, nil
	}
	if addr, err := rt.Symbol(mangled); err == nil && addr != 0 {
		return Entry{Addr: addr, Route: RouteDirect, Symbol: mangled, Self: self}, nil
	}
	return Entry{}, fmt.Errorf("swiftdispatch: neither %s nor %s is exported, so there is no route to this declaration", thunk, mangled)
}

// ThunkSymbol is the dispatch thunk's symbol for a member's mangled symbol.
func ThunkSymbol(mangled string) string { return mangled + "Tj" }

// Call invokes e with self in the swiftself register.
//
// A zero self register is refused whenever e.Self is [swiftcall.SelfMetatype]
// or [swiftcall.SelfPointer]: an overridable class member's dispatch thunk
// dereferences the metatype in swiftself to load its vtable, even though a
// final class's static method might ignore it.
func Call(e Entry, self uintptr, args []swiftcall.Arg) (swiftcall.Result, error) {
	if e.Addr == 0 {
		return swiftcall.Result{}, errors.New("swiftdispatch: call of an unresolved entry")
	}
	if e.Self == swiftcall.SelfMetatype && self == 0 {
		return swiftcall.Result{}, fmt.Errorf("swiftdispatch: %s: a metatype call with a zero self register; the dispatch thunk reads the vtable out of that register and would fault or jump to whatever it found", e.Symbol)
	}
	if e.Self == swiftcall.SelfPointer && self == 0 {
		return swiftcall.Result{}, fmt.Errorf("swiftdispatch: %s: an instance call with a zero self register", e.Symbol)
	}
	return swiftcall.Invoke(e.Addr, self, 0, args)
}

// CallStatic invokes a static or class member with type metadata in the self
// register.
//
// It is a distinct entry point rather than a flag on [Call] because the two
// have different failure modes and only one of them is visible: an instance
// call with a wrong self register reads the wrong object, while a class
// member's thunk indexes the metadata directly, so a receiver handed where the
// metatype belongs is loaded from and branched to.
func CallStatic(e Entry, metadata uintptr, args []swiftcall.Arg) (swiftcall.Result, error) {
	e.Self = swiftcall.SelfMetatype
	return Call(e, metadata, args)
}

// A Requirement describes one member declared inside a protocol body.
//
// Requirements are retained as source metadata (for example, in printed
// declaration order). They are never used as witness table indices;
// [Protocol.Slot] derives every slot from the loaded image's symbols.
type Requirement struct {
	// Name is the member's base name, or empty for a subscript.
	Name string
	// Kind is the member's declaration kind (for example "func", "var",
	// "subscript", "init", or "associatedtype").
	Kind string
}

// A ProtocolSpec describes a protocol's name and declared requirements for
// [OpenProtocol].
//
// If RequirementOrderWhy is non-empty, [OpenProtocol] refuses the protocol
// with that reason rather than opening a protocol whose requirement set is
// known to be incomplete (for example, a refining or @_marker protocol).
type ProtocolSpec struct {
	Name                string
	Requirements        []Requirement
	RequirementOrderWhy string
}

// A Protocol holds a protocol's requirements base descriptor and retained
// requirement metadata resolved against a loaded image. The zero value is not
// usable; call [OpenProtocol].
type Protocol struct {
	rt      *swiftruntime.Runtime
	mangled string
	base    uintptr
	desc    swiftruntime.Protocol
	numReqs uint32
	order   []Requirement
}

// OpenProtocol resolves a protocol's requirements base descriptor and its
// protocol descriptor, and retains the requirement order spec carries.
//
// mangled is the protocol's mangled name without a suffix, such as
// "$s4Demo7Greeter"; the TL and Mp symbols are formed from it.
//
// A protocol whose RequirementOrderWhy is non-empty is refused by name. That
// is a refusal and not a fallback on purpose: a witness table is positional,
// and a missing entry does not make a call fail, it makes it call something
// else.
func OpenProtocol(rt *swiftruntime.Runtime, mangled string, spec ProtocolSpec) (*Protocol, error) {
	if rt == nil {
		return nil, errors.New("swiftdispatch: nil runtime")
	}
	if spec.RequirementOrderWhy != "" {
		return nil, fmt.Errorf("swiftdispatch: protocol %s: %s", spec.Name, spec.RequirementOrderWhy)
	}
	if mangled == "" {
		return nil, errors.New("swiftdispatch: empty protocol symbol")
	}
	if strings.IndexByte(mangled, 0) >= 0 {
		return nil, fmt.Errorf("swiftdispatch: protocol symbol %q contains NUL byte", mangled)
	}
	base, err := rt.Symbol(mangled + "TL")
	if err != nil {
		return nil, fmt.Errorf("swiftdispatch: protocol %s: requirements base descriptor %sTL: %w", spec.Name, mangled, err)
	}
	desc, err := rt.ProtocolBySymbol(mangled + "Mp")
	if err != nil {
		return nil, fmt.Errorf("swiftdispatch: protocol %s: descriptor %sMp: %w", spec.Name, mangled, err)
	}
	descFlags := *(*uint32)(rawPointer(desc.Pointer()))
	if kind := descFlags & protocolDescriptorKindMask; kind != protocolDescriptorKind {
		return nil, fmt.Errorf("swiftdispatch: protocol %s: %sMp is not a Swift protocol descriptor (kind %d)", spec.Name, mangled, kind)
	}
	numReqs := *(*uint32)(rawPointer(desc.Pointer() + protocolNumRequirementsOffset))
	order := append([]Requirement(nil), spec.Requirements...)
	return &Protocol{rt: rt, mangled: mangled, base: base, desc: desc, numReqs: numReqs, order: order}, nil
}

// Requirements is the protocol's declared requirement order, retained.
//
// It is not an index. Nothing in this package derives a slot from a position
// in this slice; [Protocol.Slot] reads the symbols.
func (p *Protocol) Requirements() []Requirement {
	if p == nil {
		return nil
	}
	return append([]Requirement(nil), p.order...)
}

// Slot is the requirement's index in a witness table for this protocol.
//
// requirement is the requirement's mangled symbol without the Tq suffix.
func (p *Protocol) Slot(requirement string) (int, error) {
	if p == nil || p.rt == nil || p.base == 0 {
		return 0, errors.New("swiftdispatch: nil or uninitialized protocol")
	}
	if requirement == "" {
		return 0, errors.New("swiftdispatch: empty requirement symbol")
	}
	if strings.IndexByte(requirement, 0) >= 0 {
		return 0, fmt.Errorf("swiftdispatch: requirement symbol %q contains NUL byte", requirement)
	}
	addr, err := p.rt.Symbol(requirement + "Tq")
	if err != nil {
		return 0, fmt.Errorf("swiftdispatch: method descriptor %sTq: %w", requirement, err)
	}
	if addr < p.base {
		return 0, fmt.Errorf("swiftdispatch: method descriptor %sTq at %#x precedes %sTL at %#x", requirement, addr, p.mangled, p.base)
	}
	delta := addr - p.base
	if delta == 0 {
		return 0, fmt.Errorf("swiftdispatch: method descriptor %sTq coincides with %sTL (slot 0 is the conformance descriptor)", requirement, p.mangled)
	}
	if delta%requirementSize != 0 {
		return 0, fmt.Errorf("swiftdispatch: %sTq is %d bytes past %sTL, which is not a multiple of %d", requirement, delta, p.mangled, requirementSize)
	}
	slot := delta / requirementSize
	if slot > uintptr(p.numReqs) {
		return 0, fmt.Errorf("swiftdispatch: method descriptor %sTq is at slot %d, exceeding %s's %d requirements", requirement, slot, p.mangled, p.numReqs)
	}
	return int(slot), nil
}

// A Conformance pairs one conforming type's witness table for one protocol
// with that type's metadata. The zero Conformance is not usable; obtain one
// from [Protocol.Conformance].
type Conformance struct {
	proto    *Protocol
	table    uintptr
	metadata uintptr
	typ      string
}

// Conformance asks the runtime for typ's witness table for this protocol.
//
// The table is a query and not a symbol. A conditional conformance emits a
// pattern rather than a table and has no witness-table symbol at all, and a
// resilient cross-module conformance emits none either, so a caller that
// dlsym'd a WP symbol would work for some conformances and silently find
// nothing for others.
func (p *Protocol) Conformance(typ swiftruntime.Type) (Conformance, error) {
	if p == nil || p.rt == nil || !p.desc.Valid() {
		return Conformance{}, errors.New("swiftdispatch: nil or uninitialized protocol")
	}
	if !typ.Valid() {
		return Conformance{}, errors.New("swiftdispatch: invalid type metadata")
	}
	table, err := typ.WitnessTable(p.desc)
	if err != nil {
		if errors.Is(err, swiftruntime.ErrNoConformance) {
			return Conformance{}, fmt.Errorf("swiftdispatch: %s does not conform to %s; the runtime has no witness table for it: %w", typ.Name(), p.mangled, err)
		}
		if name := typ.Name(); name != "" {
			return Conformance{}, fmt.Errorf("swiftdispatch: conformance of %s to %s: %w", name, p.mangled, err)
		}
		return Conformance{}, fmt.Errorf("swiftdispatch: conformance to %s: %w", p.mangled, err)
	}
	return Conformance{proto: p, table: table, metadata: typ.Pointer(), typ: typ.Name()}, nil
}

// Table is the witness table's address.
func (c Conformance) Table() uintptr { return c.table }

// Metadata is the conforming type's metadata.
func (c Conformance) Metadata() uintptr { return c.metadata }

// Entry reads the function pointer at a slot of the witness table.
//
// Slot 0 is the protocol conformance descriptor, not a requirement, so a slot
// of zero is refused: it is what an index computed against the first
// requirement rather than against the biased base descriptor produces, and
// calling it would branch to a descriptor.
func (c Conformance) Entry(slot int) (Entry, error) {
	if c.table == 0 || c.proto == nil {
		return Entry{}, errors.New("swiftdispatch: no witness table")
	}
	if slot <= 0 {
		return Entry{}, fmt.Errorf("swiftdispatch: witness slot %d is not a requirement; slot 0 is the conformance descriptor", slot)
	}
	if uint64(slot) > uint64(c.proto.numReqs) {
		return Entry{}, fmt.Errorf("swiftdispatch: witness slot %d exceeds %s's %d requirements", slot, c.proto.mangled, c.proto.numReqs)
	}
	word := *(*uintptr)(rawPointer(c.table + uintptr(slot)*unsafe.Sizeof(uintptr(0))))
	if word == 0 {
		return Entry{}, fmt.Errorf("swiftdispatch: witness slot %d of %s is empty", slot, c.typ)
	}
	return Entry{Addr: word, Route: RouteWitness, Self: swiftcall.SelfPointer}, nil
}

// rawPointer converts an ABI pointer word to an unsafe.Pointer without pointer
// arithmetic from nil, which -race's checkptr rejects for Go heap addresses.
func rawPointer(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}

// Call invokes the requirement at slot with self in the swiftself register.
//
// self is the address of the receiver. For a struct conformer that is the
// address of the value; for a class conformer of a protocol that is not
// AnyObject-constrained it is the address of the class reference (not the
// object pointer itself), because the witness begins by loading the reference
// through swiftself.
//
// Self type metadata and the Self witness table are appended after every
// formal argument, in that order, and [swiftcall.Invoke] places them in
// registers or on the stack according to formal arity.
func (c Conformance) Call(slot int, self uintptr, args []swiftcall.Arg) (swiftcall.Result, error) {
	e, err := c.Entry(slot)
	if err != nil {
		return swiftcall.Result{}, err
	}
	if self == 0 {
		return swiftcall.Result{}, errors.New("swiftdispatch: witness call with a zero self register")
	}
	if c.metadata == 0 {
		return swiftcall.Result{}, errors.New("swiftdispatch: witness call with zero type metadata")
	}
	return swiftcall.Invoke(e.Addr, self, 0, c.hidden(args))
}

// CallStatic invokes a static requirement at slot, whose self register carries
// the conforming type's metadata rather than a receiver address.
func (c Conformance) CallStatic(slot int, args []swiftcall.Arg) (swiftcall.Result, error) {
	e, err := c.Entry(slot)
	if err != nil {
		return swiftcall.Result{}, err
	}
	if c.metadata == 0 {
		return swiftcall.Result{}, errors.New("swiftdispatch: static witness call with zero type metadata")
	}
	return swiftcall.Invoke(e.Addr, c.metadata, 0, c.hidden(args))
}

// hidden appends the two trailing witness_method arguments to the formals.
func (c Conformance) hidden(args []swiftcall.Arg) []swiftcall.Arg {
	all := make([]swiftcall.Arg, 0, len(args)+2)
	all = append(all, args...)
	all = append(all, swiftcall.Int(c.metadata), swiftcall.Int(c.table))
	return all
}
