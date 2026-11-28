//go:build darwin || linux

package swiftexistential

import (
	"errors"
	"fmt"
	"runtime"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

// Layout of a single-protocol opaque existential container on 64-bit Darwin:
//
//	+0  .. +24  inline value buffer (three words)
//	+24         const Metadata *      the payload's dynamic type
//	+32         const WitnessTable *  payload : P
//
// A class-constrained protocol's existential is 16 bytes (a reference and its
// witness table, with no inline value buffer), and a protocol composition
// carries one extra witness table word per additional protocol. [NewBuilder]
// and [NewBuilderForProtocol] reject both by checking the metadata's size.
const (
	metadataOffset = 24
	witnessOffset  = 32

	// ContainerSize is the byte size of a single-protocol opaque existential
	// container on 64-bit Darwin (40 bytes).
	ContainerSize = witnessOffset + 8
)

// Protocol descriptor and existential metadata flags from
// include/swift/ABI/MetadataValues.h:
//
//	ContextDescriptorFlags bits 0..4   = ContextDescriptorKind (3 = Protocol)
//	ContextDescriptorFlags bits 16..31 = ProtocolContextDescriptorFlags
//	  bit 0 (overall bit 16): HasClassConstraint (0 = Class, 1 = Any)
//
//	ExistentialTypeFlags bits 0..23    = NumWitnessTables
//	ExistentialTypeFlags bits 24..29   = SpecialProtocol (0 = None, 1 = Error)
//	ExistentialTypeFlags bit 30        = HasSuperclassConstraint
//	ExistentialTypeFlags bit 31        = ClassConstraint (0 = Class, 1 = Any)
const (
	contextDescriptorKindMask       = 0x1f
	contextDescriptorKindProtocol   = 3
	protocolClassConstraintShift    = 16
	protocolClassConstraintMask     = 1
	existentialNumWitnessTablesMask = 0x00ffffff
	existentialSpecialProtocolShift = 24
	existentialSpecialProtocolMask  = 0x3f
	existentialHasSuperclassBit     = 1 << 30
	existentialClassConstraintShift = 31
	existentialClassConstraintAny   = 1
)

// A Builder resolves one existential type and allocates containers of it. The
// zero value is not usable; call [NewBuilder] or [NewBuilderForProtocol].
//
// A Builder holds no state that changes, so it is safe for concurrent use.
type Builder struct {
	rt         *swiftruntime.Runtime
	typ        swiftruntime.Type
	proto      uintptr
	projectBox uintptr
	allocBox   uintptr
	deallocBox uintptr
}

// NewBuilder resolves the existential type named by its runtime mangled name
// (such as "SH_p" for any Swift.Hashable or "4Demo5Value_p" for any Demo.Value)
// and returns a [Builder] for it.
//
// The metadata is validated to be a [swiftruntime.KindExistential] of size
// [ContainerSize]: class-constrained protocols resolve to a 16-byte class
// container and protocol compositions to a wider container, and both are
// refused.
//
// The caller remains responsible for keeping rt open for as long as the
// returned Builder and any [Value] created from it are in use.
func NewBuilder(rt *swiftruntime.Runtime, mangled string) (*Builder, error) {
	if rt == nil {
		return nil, errors.New("swiftexistential: nil runtime")
	}
	if mangled == "" {
		return nil, errors.New("swiftexistential: empty mangled name")
	}
	typ, err := rt.TypeByMangledName(mangled)
	if err != nil {
		return nil, fmt.Errorf("swiftexistential: existential metadata %s: %w", mangled, err)
	}
	return newBuilder(rt, typ, mangled, 0)
}

// NewBuilderForProtocol instantiates the single-protocol opaque existential
// metadata for proto via swift_getExistentialTypeMetadata and returns a Builder
// for it, without requiring a mangled existential type name.
//
// Class-constrained protocols resolve to a 16-byte class existential container
// and are refused just as in [NewBuilder].
func NewBuilderForProtocol(rt *swiftruntime.Runtime, proto swiftruntime.Protocol) (*Builder, error) {
	if rt == nil {
		return nil, errors.New("swiftexistential: nil runtime")
	}
	if !proto.Valid() {
		return nil, errors.New("swiftexistential: invalid protocol")
	}
	getEx, err := rt.Symbol("swift_getExistentialTypeMetadata")
	if err != nil {
		return nil, fmt.Errorf("swiftexistential: resolve swift_getExistentialTypeMetadata: %w", err)
	}
	protoPtr := proto.Pointer()
	// Read TargetProtocolDescriptor::Flags (+0, uint32) to verify this is a
	// Swift protocol descriptor and extract its ProtocolClassConstraint
	// (0 = Class/AnyObject, 1 = Any). swift_getExistentialTypeMetadata trusts
	// the caller's classConstraint argument rather than re-reading the flag.
	descFlags := *(*uint32)(rawPointer(protoPtr))
	if kind := descFlags & contextDescriptorKindMask; kind != contextDescriptorKindProtocol {
		return nil, fmt.Errorf("swiftexistential: %s is not a Swift protocol descriptor (kind %d)", proto, kind)
	}
	classConstraint := uintptr((descFlags >> protocolClassConstraintShift) & protocolClassConstraintMask)

	var pinner runtime.Pinner
	pinner.Pin(&protoPtr)
	defer pinner.Unpin()
	args := [7]uintptr{
		classConstraint,
		0, // no superclass constraint
		1, // one protocol
		uintptr(unsafe.Pointer(&protoPtr)),
	}
	r1, _, _, _, err := swiftcall.Call(getEx, 0, &args, 4)
	runtime.KeepAlive(&protoPtr)
	if err != nil {
		return nil, fmt.Errorf("swiftexistential: swift_getExistentialTypeMetadata(%s): %w", proto, err)
	}
	typ, err := rt.TypeFromPointer(r1)
	if err != nil {
		return nil, fmt.Errorf("swiftexistential: existential metadata %s: %w", proto, err)
	}
	return newBuilder(rt, typ, proto.String(), proto.Pointer())
}

// IsNativeType reports whether typ has the supported five-word layout of a
// native, non-class-constrained single-protocol existential.
func IsNativeType(typ swiftruntime.Type) bool {
	_, err := nativeProtocol(typ, "type")
	return err == nil
}

func nativeProtocol(typ swiftruntime.Type, label string) (uintptr, error) {
	if !typ.Valid() {
		return 0, fmt.Errorf("swiftexistential: invalid type %s", label)
	}
	if kind := typ.Kind(); kind != swiftruntime.KindExistential {
		return 0, fmt.Errorf("swiftexistential: %s resolves to a %v, not an existential", label, kind)
	}
	layout := typ.Layout()
	if layout.Size != ContainerSize {
		return 0, fmt.Errorf("swiftexistential: %s has a %d-byte container; only the %d-byte single-protocol opaque container is measured",
			label, layout.Size, ContainerSize)
	}
	if layout.Stride != ContainerSize || layout.Alignment != 8 {
		return 0, fmt.Errorf("swiftexistential: %s has unsupported stride or alignment", label)
	}
	// TargetExistentialTypeMetadata layout on 64-bit Darwin:
	//   +0   Kind (KindExistential == 0x303)
	//   +8   Flags (uint32) | NumProtocols (uint32)
	//   +16  Protocols[0] (ProtocolDescriptorRef, when no superclass constraint)
	words := (*[3]uintptr)(rawPointer(typ.Pointer()))
	flags := uint32(words[1])
	numProtos := uint32(words[1] >> 32)
	numWitnessTables := flags & existentialNumWitnessTablesMask
	specialProtocol := (flags >> existentialSpecialProtocolShift) & existentialSpecialProtocolMask
	hasSuperclass := flags&existentialHasSuperclassBit != 0
	classConstraint := (flags >> existentialClassConstraintShift) & 1
	if classConstraint != existentialClassConstraintAny {
		return 0, fmt.Errorf("swiftexistential: %s is class-constrained; only single-protocol opaque existentials are supported", label)
	}
	if hasSuperclass {
		return 0, fmt.Errorf("swiftexistential: %s has a superclass constraint; only single-protocol opaque existentials are supported", label)
	}
	if specialProtocol != 0 {
		return 0, fmt.Errorf("swiftexistential: %s is a special protocol existential (kind %d); only single-protocol opaque existentials are supported", label, specialProtocol)
	}
	if numWitnessTables != 1 || numProtos != 1 {
		return 0, fmt.Errorf("swiftexistential: %s has %d protocols and %d witness tables; only single-protocol opaque existentials are supported",
			label, numProtos, numWitnessTables)
	}
	protoPtr := words[2]
	if protoPtr == 0 || protoPtr&1 != 0 {
		return 0, fmt.Errorf("swiftexistential: %s has no Swift protocol descriptor", label)
	}
	return protoPtr, nil
}

func newBuilder(rt *swiftruntime.Runtime, typ swiftruntime.Type, label string, protoPtr uintptr) (*Builder, error) {
	protocol, err := nativeProtocol(typ, label)
	if err != nil {
		return nil, err
	}
	if protoPtr == 0 {
		protoPtr = protocol
	}
	projectBox, err := rt.Symbol("swift_projectBox")
	if err != nil {
		return nil, fmt.Errorf("swiftexistential: resolve swift_projectBox: %w", err)
	}
	allocBox, _ := rt.Symbol("swift_allocBox")
	deallocBox, _ := rt.Symbol("swift_deallocBox")
	return &Builder{
		rt:         rt,
		typ:        typ,
		proto:      protoPtr,
		projectBox: projectBox,
		allocBox:   allocBox,
		deallocBox: deallocBox,
	}, nil
}

// Type is the existential type's own metadata. Its value witnesses are what
// copy, take and destroy a container, and they are correct for a boxed payload
// and an inline one alike.
func (b *Builder) Type() swiftruntime.Type {
	if b == nil {
		return swiftruntime.Type{}
	}
	return b.typ
}

// New allocates uninitialized storage for one container.
//
// Nothing has written a value into it yet, so it is not a container: destroying
// it would run the witness over zeroes. Whatever fills it — a Swift call that
// returns any P through the indirect-result register, [Value.Copy], or
// [Value.Take] — calls [Value.SetInitialized] afterwards.
func (b *Builder) New() (*Value, error) {
	if b == nil {
		return nil, errors.New("swiftexistential: nil Builder")
	}
	mv, err := swiftruntime.NewManagedValue(b.typ)
	if err != nil {
		return nil, fmt.Errorf("swiftexistential: allocate container: %w", err)
	}
	return &Value{b: b, mv: mv}, nil
}

// Pack constructs an owned 5-word opaque existential container holding a copy
// of val and its protocol witness table for proto. The caller continues to own
// val and must destroy both val and the returned [Value] independently.
//
// Payload residency follows the concrete type's value witness flag
// ([swiftruntime.Layout.Inline]): inline payloads are copied directly into the
// three-word inline buffer; non-inline payloads are copied into a Swift heap
// box allocated with swift_allocBox whose pointer is stored in word 0.
func (b *Builder) Pack(val *swiftruntime.ManagedValue, proto swiftruntime.Protocol) (*Value, error) {
	if b == nil {
		return nil, errors.New("swiftexistential: nil Builder")
	}
	if b.rt == nil || !b.typ.Valid() || b.proto == 0 {
		return nil, errors.New("swiftexistential: uninitialized Builder")
	}
	if val == nil || val.Pointer() == nil || !val.Initialized() {
		return nil, errors.New("swiftexistential: uninitialized value")
	}
	if !proto.Valid() {
		return nil, errors.New("swiftexistential: invalid protocol")
	}
	if proto.Pointer() != b.proto {
		return nil, fmt.Errorf("swiftexistential: protocol %s does not match builder's protocol", proto)
	}
	typ := val.Type()
	witness, err := typ.WitnessTable(proto)
	if err != nil {
		return nil, fmt.Errorf("swiftexistential: pack %s: %w", typ.Name(), err)
	}

	v, err := b.New()
	if err != nil {
		return nil, err
	}
	words := (*[5]uintptr)(v.mv.Pointer())
	layout := typ.Layout()
	if layout.Inline {
		if layout.Size > metadataOffset {
			v.mv.Discard()
			return nil, fmt.Errorf("swiftexistential: inline payload %s size %d exceeds %d-byte inline buffer",
				typ.Name(), layout.Size, metadataOffset)
		}
		if err := typ.Copy(v.mv.Pointer(), val.Pointer()); err != nil {
			v.mv.Discard()
			return nil, fmt.Errorf("swiftexistential: copy inline payload %s: %w", typ.Name(), err)
		}
		runtime.KeepAlive(val)
	} else {
		if b.allocBox == 0 {
			v.mv.Discard()
			return nil, errors.New("swiftexistential: swift_allocBox is not resolved")
		}
		args := [7]uintptr{typ.Pointer()}
		box, buf, _, _, err := swiftcall.Call(b.allocBox, 0, &args, 1)
		if err != nil {
			v.mv.Discard()
			return nil, fmt.Errorf("swiftexistential: alloc box for %s: %w", typ.Name(), err)
		}
		if box == 0 || buf == 0 {
			v.mv.Discard()
			return nil, fmt.Errorf("swiftexistential: swift_allocBox(%s) returned nil", typ.Name())
		}
		if err := typ.Copy(rawPointer(buf), val.Pointer()); err != nil {
			if b.deallocBox != 0 {
				deallocArgs := [7]uintptr{box}
				_, _, _, _, _ = swiftcall.Call(b.deallocBox, 0, &deallocArgs, 1)
			}
			v.mv.Discard()
			return nil, fmt.Errorf("swiftexistential: copy boxed payload %s: %w", typ.Name(), err)
		}
		runtime.KeepAlive(val)
		words[0] = box
	}
	words[metadataOffset/8] = typ.Pointer()
	words[witnessOffset/8] = witness
	v.SetInitialized()
	return v, nil
}

// A Value is one existential container the caller owns: storage for the
// forty bytes, pinned for as long as Swift may hold its address.
//
// It must be destroyed exactly once, with [Value.Destroy].
type Value struct {
	b  *Builder
	mv *swiftruntime.ManagedValue
}

// Pointer is the container's address, which is what an "any P" argument
// travels as: the parameter is passed as a pointer to the container in one
// integer register, and the convention is +0 guaranteed, so the callee neither
// consumes nor releases it and this Value stays the caller's to destroy.
func (v *Value) Pointer() unsafe.Pointer {
	if v == nil || v.mv == nil {
		return nil
	}
	return v.mv.Pointer()
}

// SetInitialized records that a container has been written into the storage,
// so that Destroy runs the existential type's destroy witness over it.
func (v *Value) SetInitialized() {
	if v != nil && v.mv != nil {
		v.mv.SetInitialized()
	}
}

// words reads the container as five words, after checking it holds a value.
func (v *Value) words() (*[5]uintptr, error) {
	if v == nil || v.b == nil || v.b.rt == nil || v.mv == nil || v.mv.Pointer() == nil {
		return nil, errors.New("swiftexistential: destroyed or zero container")
	}
	if !v.mv.Initialized() {
		return nil, errors.New("swiftexistential: container holds no value")
	}
	return (*[5]uintptr)(v.mv.Pointer()), nil
}

// ValidateAs checks the initialized container's exact static existential type,
// payload metadata and protocol witness. Boxed payloads must have a box address.
// The container must come from Pack or a Swift initializer. The caller must
// keep the container and its runtime alive and must not change it while it is
// being checked or used.
func (v *Value) ValidateAs(typ swiftruntime.Type) error {
	words, err := v.words()
	if err != nil {
		return err
	}
	if !typ.Valid() || typ.Pointer() != v.b.typ.Pointer() {
		return errors.New("swiftexistential: wrong static existential type")
	}
	payload, err := v.b.rt.TypeFromPointer(words[metadataOffset/8])
	if err != nil {
		return fmt.Errorf("swiftexistential: payload metadata: %w", err)
	}
	witness, err := payload.WitnessTable(swiftruntime.ProtocolFromPointer(v.b.proto))
	if err != nil {
		return err
	}
	if words[witnessOffset/8] != witness {
		return errors.New("swiftexistential: payload witness does not match its conformance")
	}
	if !payload.Layout().Inline && words[0] == 0 {
		return errors.New("swiftexistential: nil box pointer")
	}
	runtime.KeepAlive(v)
	return nil
}

// PayloadType is the dynamic type of the value in the container, read out of
// the metadata word the container carries. It is what makes the container
// self-describing: the static type says only which protocol was satisfied.
func (v *Value) PayloadType() (swiftruntime.Type, error) {
	w, err := v.words()
	if err != nil {
		return swiftruntime.Type{}, err
	}
	t, err := v.b.rt.TypeFromPointer(w[metadataOffset/8])
	if err != nil {
		return swiftruntime.Type{}, fmt.Errorf("swiftexistential: payload metadata: %w", err)
	}
	return t, nil
}

// WitnessTable is the protocol witness table the container carries, which is
// how the callee dispatches the protocol's requirements on the payload.
func (v *Value) WitnessTable() (uintptr, error) {
	w, err := v.words()
	if err != nil {
		return 0, err
	}
	return w[witnessOffset/8], nil
}

// Boxed reports whether the payload lives in a separately allocated box rather
// than in the container's inline buffer.
//
// The answer comes from the payload type's value witness flag
// ([swiftruntime.Layout.Inline]), not from a size comparison: two 16-byte
// structs can land on opposite sides if one is trivial and the other holds a
// weak reference, which is not bitwise-takable and must be boxed.
func (v *Value) Boxed() (bool, error) {
	t, err := v.PayloadType()
	if err != nil {
		return false, err
	}
	return !t.Layout().Inline, nil
}

// Words returns a copy of the container's five ABI words: three payload/box
// words, the payload's type metadata, and the protocol witness table.
func (v *Value) Words() ([5]uintptr, error) {
	w, err := v.words()
	if err != nil {
		return [5]uintptr{}, err
	}
	out := *w
	runtime.KeepAlive(v)
	return out, nil
}

// Unpack copies the container's concrete payload into a fresh owned
// [*swiftruntime.ManagedValue] and returns it alongside its dynamic
// [swiftruntime.Type]. The returned value is independent of v and remains valid
// after [Value.Destroy].
func (v *Value) Unpack() (*swiftruntime.ManagedValue, swiftruntime.Type, error) {
	typ, err := v.PayloadType()
	if err != nil {
		return nil, swiftruntime.Type{}, err
	}
	ptr, err := v.Payload()
	if err != nil {
		return nil, swiftruntime.Type{}, err
	}
	mv, err := swiftruntime.NewManagedValue(typ)
	if err != nil {
		return nil, swiftruntime.Type{}, fmt.Errorf("swiftexistential: allocate unpacked %s: %w", typ.Name(), err)
	}
	if err := mv.InitializeCopy(ptr); err != nil {
		mv.Discard()
		return nil, swiftruntime.Type{}, fmt.Errorf("swiftexistential: unpack %s: %w", typ.Name(), err)
	}
	runtime.KeepAlive(v)
	return mv, typ, nil
}

// Payload returns the address of the value inside the container: the container
// buffer itself when the payload is inline, or the projected heap box address
// (via swift_projectBox) when it is boxed. The pointer is valid until
// [Value.Destroy] is called.
//
// Always obtain the payload address through Payload rather than reading word 0
// directly: reading a boxed container's first word as a value yields the box
// pointer, and projecting an inline container treats inline data as a pointer.
func (v *Value) Payload() (unsafe.Pointer, error) {
	w, err := v.words()
	if err != nil {
		return nil, err
	}
	boxed, err := v.Boxed()
	if err != nil {
		return nil, err
	}
	if !boxed {
		return v.mv.Pointer(), nil
	}
	if v.b.projectBox == 0 {
		return nil, errors.New("swiftexistential: swift_projectBox is not resolved")
	}
	if w[0] == 0 {
		return nil, errors.New("swiftexistential: nil box pointer")
	}
	args := [7]uintptr{w[0]}
	r1, _, _, _, err := swiftcall.Call(v.b.projectBox, 0, &args, 1)
	if err != nil {
		return nil, fmt.Errorf("swiftexistential: project box: %w", err)
	}
	runtime.KeepAlive(v)
	if r1 == 0 {
		return nil, errors.New("swiftexistential: swift_projectBox returned nil")
	}
	return rawPointer(r1), nil
}

// rawPointer converts an ABI pointer word to an unsafe.Pointer without pointer
// arithmetic from nil, which -race's checkptr rejects for Go heap addresses.
func rawPointer(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}

// Copy returns a second owned container holding the same value, by running the
// existential type's initializeWithCopy witness. Both containers must be
// destroyed.
//
// The witness is the runtime's own and is correct for both residencies with no
// branch here: an inline payload is copied with its own copy witness, and a
// boxed one is shared by retaining the box. A boxed copy therefore has the same
// first word as its source, which is what copy-on-write means at this boundary.
func (v *Value) Copy() (*Value, error) {
	if _, err := v.words(); err != nil {
		return nil, err
	}
	dst, err := v.b.New()
	if err != nil {
		return nil, err
	}
	if err := v.b.typ.Copy(dst.mv.Pointer(), v.mv.Pointer()); err != nil {
		dst.mv.Discard()
		return nil, fmt.Errorf("swiftexistential: copy: %w", err)
	}
	runtime.KeepAlive(v)
	dst.SetInitialized()
	return dst, nil
}

// Take moves the value out of v into a new container, leaving v holding
// nothing. The returned container owes the one destroy v owed.
//
// It is not a plain copy of the forty bytes: v must stop naming the value, or
// destroying both would be a double free. It is not a Copy either — nothing is
// retained — so a caller that copied when it meant to take leaks and one that
// took when it meant to copy over-releases.
func (v *Value) Take() (*Value, error) {
	if _, err := v.words(); err != nil {
		return nil, err
	}
	dst, err := v.b.New()
	if err != nil {
		return nil, err
	}
	if err := v.b.typ.Take(dst.mv.Pointer(), v.mv.Pointer()); err != nil {
		dst.mv.Discard()
		return nil, fmt.Errorf("swiftexistential: take: %w", err)
	}
	runtime.KeepAlive(v)
	dst.SetInitialized()
	// The value moved: v names storage that no longer holds one, so its
	// buffer is released without running the destroy witness.
	v.mv.Discard()
	v.mv = nil
	return dst, nil
}

// Destroy runs the existential type's destroy witness over the container and
// releases its storage. It must be called exactly once for every container the
// caller owns, and is a no-op for one already destroyed or taken from.
//
// The witness releases a boxed payload's box and destroys an inline payload in
// place; which one it does is its business, not this package's.
func (v *Value) Destroy() error {
	if v == nil || v.mv == nil {
		return nil
	}
	err := v.mv.Destroy()
	v.mv = nil
	if err != nil {
		return fmt.Errorf("swiftexistential: destroy: %w", err)
	}
	return nil
}
