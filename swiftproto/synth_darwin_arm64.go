//go:build darwin && arm64

package swiftproto

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

// Swift ABI descriptor constants (include/swift/ABI/MetadataValues.h).
const (
	swiftKindStruct            = 0x200
	structDescriptorFlags      = 0x51 // ContextDescriptorKind::Struct (17) | IsUnique (0x40)
	fieldDescriptorKindStruct  = 0
	fieldRecordSize            = 12
	fieldRecordFlagIsVar       = 2
	conformanceFlagsResilient  = 0x00030000 // HasResilientWitnesses | HasGenericWitnessTable
	vwtFlagIsNonPOD            = 0x00010000
	vwtFlagIsNonInline         = 0x00020000
	vwtFlagIsNonBitwiseTakable = 0x00100000
	contextKindMask            = 0x1f
	contextKindStruct          = 17
	contextKindEnum            = 18
	contextFlagIsGeneric       = 0x80
	maxInlineBufferSize        = 24
	maxInlineBufferAlign       = 8
)

const coreLibPath = "/usr/lib/swift/libswiftCore.dylib"

var (
	runtimeOnce                  sync.Once
	runtimeInitErr               error
	swiftRegisterConformancesPtr uintptr
	swiftRetainAddr              uintptr
	swiftProjectBoxAddr          uintptr
	swiftGetEnumTagGenericAddr   uintptr
	swiftStoreEnumTagGenericAddr uintptr

	witnessCallback   uintptr
	assocConfCallback uintptr
)

func initRuntime() error {
	runtimeOnce.Do(func() {
		h, err := dl.Dlopen(coreLibPath, dl.RTLD_LAZY|dl.RTLD_LOCAL)
		if err != nil {
			runtimeInitErr = fmt.Errorf("swiftproto: open libswiftCore: %w", err)
			return
		}
		for _, sym := range []struct {
			name string
			dst  *uintptr
		}{
			{"swift_registerProtocolConformances", &swiftRegisterConformancesPtr},
			{"swift_retain", &swiftRetainAddr},
			{"swift_projectBox", &swiftProjectBoxAddr},
			{"swift_getEnumTagSinglePayloadGeneric", &swiftGetEnumTagGenericAddr},
			{"swift_storeEnumTagSinglePayloadGeneric", &swiftStoreEnumTagGenericAddr},
		} {
			p, err := dl.Dlsym(h, sym.name)
			if err != nil {
				runtimeInitErr = fmt.Errorf("swiftproto: resolve %s: %w", sym.name, err)
				return
			}
			*sym.dst = p
		}
		initVWTCallbacks()
		witnessCallback = purego.NewCallback(invokeWitness)
		assocConfCallback = purego.NewCallback(invokeAssocConf)
	})
	return runtimeInitErr
}

// StructType is a synthesized Swift nominal struct registered in static memory.
// Its metadata, descriptors, and value witness table remain valid for the
// lifetime of the process.
//
// The zero value is not usable; call [DefineStruct]. All methods are safe for
// concurrent use.
type StructType struct {
	typ        swiftruntime.Type
	descriptor uintptr
	layout     swiftruntime.Layout
	offsets    []uintptr
	byName     map[string]uintptr
}

// Type returns the synthesized struct's [swiftruntime.Type] metadata.
func (s *StructType) Type() swiftruntime.Type {
	if s == nil {
		return swiftruntime.Type{}
	}
	return s.typ
}

// Descriptor returns the address of the synthesized TargetStructDescriptor.
func (s *StructType) Descriptor() uintptr {
	if s == nil {
		return 0
	}
	return s.descriptor
}

// Layout returns the synthesized struct's decoded [swiftruntime.Layout].
func (s *StructType) Layout() swiftruntime.Layout {
	if s == nil {
		return swiftruntime.Layout{}
	}
	return s.layout
}

// FieldOffsets returns a copy of the struct's stored-property byte offsets in
// declaration order.
func (s *StructType) FieldOffsets() []uintptr {
	if s == nil || len(s.offsets) == 0 {
		return nil
	}
	out := make([]uintptr, len(s.offsets))
	copy(out, s.offsets)
	return out
}

// FieldOffset returns the byte offset of the named stored property and whether
// a field with that name exists.
func (s *StructType) FieldOffset(name string) (uintptr, bool) {
	if s == nil {
		return 0, false
	}
	off, ok := s.byName[name]
	return off, ok
}

// DefineStruct synthesizes a Swift nominal struct described by spec in static
// memory and returns its [*StructType].
//
// The returned struct metadata lives for the lifetime of the process because
// Swift caches type metadata globally.
func DefineStruct(rt *swiftruntime.Runtime, spec StructSpec) (*StructType, error) {
	if rt == nil {
		return nil, errors.New("swiftproto: nil runtime")
	}
	if err := initRuntime(); err != nil {
		return nil, err
	}
	modName := spec.Module
	if modName == "" {
		modName = "SwiftGo"
	}
	if strings.IndexByte(modName, 0) >= 0 {
		return nil, fmt.Errorf("swiftproto: module name %q contains NUL byte", modName)
	}
	if spec.Name == "" {
		return nil, errors.New("swiftproto: empty struct name")
	}
	if strings.IndexByte(spec.Name, 0) >= 0 {
		return nil, fmt.Errorf("swiftproto: struct name %q contains NUL byte", spec.Name)
	}

	// Validate all fields and compute struct layout before touching static slab.
	type preparedField struct {
		field          Field
		rec            fieldRecord
		resolvedMangle string
		resolvedDesc   uintptr
		directDesc     uintptr
	}
	prepared := make([]preparedField, len(spec.Fields))
	seen := make(map[string]struct{}, len(spec.Fields))

	var (
		curOff         uintptr
		maxAlign       uintptr = 1
		isTrivial              = true
		bitwiseTakable         = true
	)
	for i, f := range spec.Fields {
		if f.Name == "" {
			return nil, fmt.Errorf("swiftproto: field %d has empty name", i)
		}
		if strings.IndexByte(f.Name, 0) >= 0 {
			return nil, fmt.Errorf("swiftproto: field %q contains NUL byte", f.Name)
		}
		if _, dup := seen[f.Name]; dup {
			return nil, fmt.Errorf("swiftproto: duplicate field name %q", f.Name)
		}
		seen[f.Name] = struct{}{}
		if !f.Type.Valid() {
			return nil, fmt.Errorf("swiftproto: field %q has invalid type", f.Name)
		}
		if strings.IndexByte(f.MangledType, 0) >= 0 {
			return nil, fmt.Errorf("swiftproto: field %q mangled type contains NUL byte", f.Name)
		}
		vwt, ok := f.Type.VWT()
		if !ok {
			return nil, fmt.Errorf("swiftproto: field %q type %s has no value witness table", f.Name, f.Type)
		}
		layout := f.Type.Layout()
		align := layout.Alignment
		if align == 0 {
			align = 1
		}
		if align > maxAlign {
			maxAlign = align
		}
		off := alignUpUintptr(curOff, align)
		curOff = off + layout.Size

		if !layout.Trivial {
			isTrivial = false
		}
		if !layout.BitwiseTakable {
			bitwiseTakable = false
		}

		pf := preparedField{
			field: f,
			rec: fieldRecord{
				name:           f.Name,
				offset:         off,
				size:           layout.Size,
				typePtr:        f.Type.Pointer(),
				vwt:            vwt,
				trivial:        layout.Trivial,
				bitwiseTakable: layout.BitwiseTakable,
			},
		}
		if f.TypeDescriptor != 0 {
			pf.resolvedDesc = f.TypeDescriptor
			pf.resolvedMangle = f.MangledType
		} else if f.MangledType != "" {
			pf.resolvedMangle = f.MangledType
		} else if syn := lookupStructRecord(f.Type.Pointer()); syn != nil {
			pf.directDesc = syn.descriptorAddr
		} else if desc := nonGenericNominalDescriptor(f.Type); desc != 0 {
			pf.resolvedDesc = desc
		} else if m := f.Type.MangledName(); m != "" {
			pf.resolvedMangle = m
		} else {
			return nil, fmt.Errorf("swiftproto: field %q type %s has no mangled name; set Field.MangledType or Field.TypeDescriptor", f.Name, f.Type)
		}
		prepared[i] = pf
	}

	size := curOff
	stride := uintptr(1)
	if size > 0 {
		stride = alignUpUintptr(size, maxAlign)
	}
	isInline := size <= maxInlineBufferSize && maxAlign <= maxInlineBufferAlign && bitwiseTakable

	vwtFlags := uint32(maxAlign - 1)
	if !isTrivial {
		vwtFlags |= vwtFlagIsNonPOD
	}
	if !isInline {
		vwtFlags |= vwtFlagIsNonInline
	}
	if !bitwiseTakable {
		vwtFlags |= vwtFlagIsNonBitwiseTakable
	}

	// Allocate and populate static slab structures atomically under allocMu.
	allocMu.Lock()
	defer allocMu.Unlock()

	if metaNext >= maxMetadataSlots {
		return nil, fmt.Errorf("swiftproto: metadata accessor slot table exhausted (limit %d)", maxMetadataSlots)
	}
	savedOff := slabOff
	rollback := func(err error) (*StructType, error) {
		slabOff = savedOff
		return nil, err
	}

	slot := metaNext
	accessorPC := metadataSlotPC(slot)

	// 1. Module name & type name C-strings.
	_, modNameAddr, err := slabPutCString(modName)
	if err != nil {
		return rollback(err)
	}
	_, typeNameAddr, err := slabPutCString(spec.Name)
	if err != nil {
		return rollback(err)
	}

	// 2. Field names and field type mangled/symbolic references.
	fieldNameAddrs := make([]uintptr, len(prepared))
	fieldTypeAddrs := make([]uintptr, len(prepared))
	for i, pf := range prepared {
		_, fieldNameAddrs[i], err = slabPutCString(pf.field.Name)
		if err != nil {
			return rollback(err)
		}
		switch {
		case pf.directDesc != 0:
			_, fieldTypeAddrs[i], err = slabPutDirectSymRef(pf.directDesc)
		case pf.resolvedDesc != 0:
			_, fieldTypeAddrs[i], err = slabPutIndirectSymRef(pf.resolvedDesc, pf.resolvedMangle)
		default:
			_, fieldTypeAddrs[i], err = slabPutCString(pf.resolvedMangle)
		}
		if err != nil {
			return rollback(err)
		}
	}

	// 3. TargetModuleContextDescriptor (12 bytes).
	modDescOff, modDescAddr, err := slabAlloc(12, 4)
	if err != nil {
		return rollback(err)
	}
	slabPutU32(modDescOff+0, 0) // Flags: Module
	slabPutU32(modDescOff+4, 0) // Parent: nil
	if err := slabPutRel32(modDescOff+8, modNameAddr, false); err != nil {
		return rollback(err)
	}

	// 4. TargetStructDescriptor (28 bytes) — allocated now so symSelf can target it.
	structDescOff, structDescAddr, err := slabAlloc(28, 4)
	if err != nil {
		return rollback(err)
	}

	// 5. Direct symbolic reference to this struct: \x01 <rel32 to structDesc> \x00.
	_, symSelfAddr, err := slabPutDirectSymRef(structDescAddr)
	if err != nil {
		return rollback(err)
	}

	// 6. FieldDescriptor (16 + 12*NumFields bytes).
	fieldDescSize := 16 + fieldRecordSize*len(prepared)
	fieldDescOff, fieldDescAddr, err := slabAlloc(fieldDescSize, 4)
	if err != nil {
		return rollback(err)
	}
	if err := slabPutRel32(fieldDescOff+0, symSelfAddr, false); err != nil {
		return rollback(err)
	}
	slabPutU32(fieldDescOff+4, 0) // Superclass
	slabPutU16(fieldDescOff+8, fieldDescriptorKindStruct)
	slabPutU16(fieldDescOff+10, fieldRecordSize)
	slabPutU32(fieldDescOff+12, uint32(len(prepared)))
	for i, pf := range prepared {
		recOff := fieldDescOff + 16 + i*fieldRecordSize
		var flags uint32 = fieldRecordFlagIsVar
		if pf.field.ReadOnly {
			flags = 0
		}
		slabPutU32(recOff+0, flags)
		if err := slabPutRel32(recOff+4, fieldTypeAddrs[i], false); err != nil {
			return rollback(err)
		}
		if err := slabPutRel32(recOff+8, fieldNameAddrs[i], false); err != nil {
			return rollback(err)
		}
	}

	// Populate TargetStructDescriptor now that fieldDescAddr is known.
	slabPutU32(structDescOff+0, structDescriptorFlags)
	if err := slabPutRel32(structDescOff+4, modDescAddr, false); err != nil {
		return rollback(err)
	}
	if err := slabPutRel32(structDescOff+8, typeNameAddr, false); err != nil {
		return rollback(err)
	}
	if err := slabPutRel32(structDescOff+12, accessorPC, false); err != nil {
		return rollback(err)
	}
	if err := slabPutRel32(structDescOff+16, fieldDescAddr, false); err != nil {
		return rollback(err)
	}
	slabPutU32(structDescOff+20, uint32(len(prepared)))
	slabPutU32(structDescOff+24, 2) // FieldOffsetVectorOffset in words from StructMetadata

	// 7. ValueWitnessTable (96 bytes, 8-byte aligned).
	vwtOff, vwtAddr, err := slabAlloc(96, 8)
	if err != nil {
		return rollback(err)
	}
	slabPutPtr(vwtOff+0, vwtInitBufWithCopyAddr)
	slabPutPtr(vwtOff+8, vwtDestroyAddr)
	slabPutPtr(vwtOff+16, vwtInitWithCopyAddr)
	slabPutPtr(vwtOff+24, vwtAssignWithCopyAddr)
	slabPutPtr(vwtOff+32, vwtInitWithTakeAddr)
	slabPutPtr(vwtOff+40, vwtAssignWithTakeAddr)
	slabPutPtr(vwtOff+48, vwtGetEnumTagAddr)
	slabPutPtr(vwtOff+56, vwtStoreEnumTagAddr)
	slabPutPtr(vwtOff+64, size)
	slabPutPtr(vwtOff+72, stride)
	slabPutU32(vwtOff+80, vwtFlags)
	slabPutU32(vwtOff+84, 0) // ExtraInhabitantCount

	// 8. Full StructMetadata: [unused, VWT*, Kind=0x200, Descriptor*, uint32 fieldOffsets...].
	metaBytes := 32 + ((len(prepared)*4 + 7) &^ 7)
	fullMetaOff, fullMetaAddr, err := slabAlloc(metaBytes, 8)
	if err != nil {
		return rollback(err)
	}
	slabPutPtr(fullMetaOff+0, 0)
	slabPutPtr(fullMetaOff+8, vwtAddr)
	slabPutPtr(fullMetaOff+16, swiftKindStruct)
	slabPutPtr(fullMetaOff+24, structDescAddr)
	for i, pf := range prepared {
		slabPutU32(fullMetaOff+32+i*4, uint32(pf.rec.offset))
	}
	metaPtr := fullMetaAddr + 16

	// Publish layout record before registering metadata accessor slot.
	fields := make([]fieldRecord, len(prepared))
	offsets := make([]uintptr, len(prepared))
	byName := make(map[string]uintptr, len(prepared))
	for i, pf := range prepared {
		fields[i] = pf.rec
		offsets[i] = pf.rec.offset
		byName[pf.rec.name] = pf.rec.offset
	}
	structRecords.Store(metaPtr, &structRecord{
		size:           size,
		stride:         stride,
		align:          maxAlign,
		trivial:        isTrivial,
		bitwiseTakable: bitwiseTakable,
		inline:         isInline,
		descriptorAddr: structDescAddr,
		fields:         fields,
	})
	structMetaTable[slot] = metaPtr
	metaNext++

	typ, err := rt.TypeFromPointer(metaPtr)
	if err != nil {
		return nil, fmt.Errorf("swiftproto: wrap metadata: %w", err)
	}
	return &StructType{
		typ:        typ,
		descriptor: structDescAddr,
		layout:     typ.Layout(),
		offsets:    offsets,
		byName:     byName,
	}, nil
}

// nonGenericNominalDescriptor returns the nominal type descriptor address for a
// non-generic Swift struct or enum type, or 0 otherwise.
func nonGenericNominalDescriptor(t swiftruntime.Type) uintptr {
	k := t.Kind()
	if k != swiftruntime.KindStruct && k != swiftruntime.KindEnum {
		return 0
	}
	desc := readRawUintptr(t.Pointer() + 8)
	if desc == 0 {
		return 0
	}
	flags := rawLoad32(desc)
	kind := flags & contextKindMask
	if kind != contextKindStruct && kind != contextKindEnum {
		return 0
	}
	if flags&contextFlagIsGeneric != 0 {
		return 0
	}
	return desc
}

func alignUpUintptr(n, align uintptr) uintptr {
	return (n + align - 1) &^ (align - 1)
}

// Witness slot dispatch state.
type methodSlotEntry struct {
	mu       sync.RWMutex
	conf     *Conformance
	reqAddr  uintptr
	handler  func(*Frame)
	fallback func(*Frame)
	revoked  bool
}

var (
	methodSlots    [maxWitnessSlots]methodSlotEntry
	assocConfFuncs [maxAssocConfSlots]func(assocMeta, selfMeta, selfPWT uintptr) uintptr
	revokedCount   atomic.Uint64
)

// Revoked reports how many protocol method witness invocations arrived after
// their [Conformance] was closed.
func Revoked() uint64 { return revokedCount.Load() }

// rawPointer converts an ABI pointer word to an unsafe.Pointer without pointer
// arithmetic from nil, which -race's checkptr rejects for Go heap addresses.
func rawPointer(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}

func invokeWitness(framePtr uintptr) uintptr {
	f := (*Frame)(rawPointer(framePtr))
	slot := int(f.slot)
	if slot < 0 || slot >= maxWitnessSlots {
		revokedCount.Add(1)
		f.X = [8]uintptr{}
		f.F = [8]uint64{}
		return 0
	}
	entry := &methodSlots[slot]
	entry.mu.RLock()
	handler := entry.handler
	fallback := entry.fallback
	conf := entry.conf
	revoked := entry.revoked
	entry.mu.RUnlock()

	if revoked || handler == nil {
		revokedCount.Add(1)
		if conf != nil {
			conf.fail(ErrRevoked)
		}
		runFallback(conf, fallback, f)
		return 0
	}
	runWitnessHandler(conf, handler, fallback, f)
	return 0
}

func runWitnessHandler(conf *Conformance, handler, fallback func(*Frame), f *Frame) {
	defer func() {
		if v := recover(); v != nil {
			var err error
			if e, ok := v.(error); ok {
				err = fmt.Errorf("swiftproto: panic in protocol witness: %w", e)
			} else {
				err = fmt.Errorf("swiftproto: panic in protocol witness: %v", v)
			}
			if conf != nil {
				conf.fail(err)
			}
			runFallback(conf, fallback, f)
		}
	}()
	handler(f)
}

func runFallback(conf *Conformance, fallback func(*Frame), f *Frame) {
	if fallback == nil {
		f.X = [8]uintptr{}
		f.F = [8]uint64{}
		return
	}
	defer func() {
		if v := recover(); v != nil {
			if conf != nil {
				conf.fail(fmt.Errorf("swiftproto: panic in witness fallback: %v", v))
			}
			f.X = [8]uintptr{}
			f.F = [8]uint64{}
		}
	}()
	fallback(f)
}

func invokeAssocConf(slot, assocMeta, selfMeta, selfPWT uintptr) uintptr {
	idx := int(slot)
	if idx < 0 || idx >= maxAssocConfSlots {
		return 0
	}
	fn := assocConfFuncs[idx]
	if fn == nil {
		return 0
	}
	var out uintptr
	func() {
		defer func() {
			if recover() != nil {
				out = 0
			}
		}()
		out = fn(assocMeta, selfMeta, selfPWT)
	}()
	return out
}

// Conformance represents a resilient Swift protocol conformance registered
// with swift_registerProtocolConformances.
//
// The underlying Swift conformance descriptor and witness table remain
// registered for the lifetime of the process because Swift's conformance cache
// cannot unload them. Call [Conformance.Close] to revoke all Go method witness
// callbacks so their closures can be garbage-collected.
//
// The zero value is not usable; call [RegisterConformance]. All methods are
// safe for concurrent use.
type Conformance struct {
	structType   *StructType
	proto        swiftruntime.Protocol
	witnessTable uintptr
	descriptor   uintptr
	methodByReq  map[uintptr]int
	methodSlotID []int

	mu     sync.Mutex
	closed bool
	err    error
}

// Type returns the conforming [*StructType].
func (c *Conformance) Type() *StructType {
	if c == nil {
		return nil
	}
	return c.structType
}

// Protocol returns the target [swiftruntime.Protocol].
func (c *Conformance) Protocol() swiftruntime.Protocol {
	if c == nil {
		return swiftruntime.Protocol{}
	}
	return c.proto
}

// WitnessTable returns the instantiated Swift protocol witness table address.
func (c *Conformance) WitnessTable() uintptr {
	if c == nil {
		return 0
	}
	return c.witnessTable
}

// Descriptor returns the address of the synthesized
// ProtocolConformanceDescriptor.
func (c *Conformance) Descriptor() uintptr {
	if c == nil {
		return 0
	}
	return c.descriptor
}

// Err returns the first error recorded by this conformance's method witnesses
// (such as a recovered panic or [ErrRevoked]).
func (c *Conformance) Err() error {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}

func (c *Conformance) fail(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err == nil {
		c.err = err
	}
}

// SetHandler replaces the Go callback bound to the method witness for reqAddr.
// It returns an error if the conformance is nil, closed, fn is nil, or reqAddr
// was not registered as a [WitnessMethod] on this conformance.
func (c *Conformance) SetHandler(reqAddr uintptr, fn func(*Frame)) error {
	if c == nil {
		return errors.New("swiftproto: nil conformance")
	}
	if fn == nil {
		return errors.New("swiftproto: nil method witness handler")
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return ErrRevoked
	}
	slot, ok := c.methodByReq[reqAddr]
	c.mu.Unlock()
	if !ok {
		return fmt.Errorf("swiftproto: requirement %#x not registered on conformance", reqAddr)
	}
	entry := &methodSlots[slot]
	entry.mu.Lock()
	if entry.revoked {
		entry.mu.Unlock()
		return ErrRevoked
	}
	entry.handler = fn
	entry.mu.Unlock()
	return nil
}

// Close revokes all Go method witness callbacks registered on this conformance
// so their closures can be garbage-collected. The Swift conformance descriptor
// remains in static memory for the lifetime of the process. Close is idempotent
// and safe to call on a nil receiver.
func (c *Conformance) Close() error {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	c.closed = true
	slots := c.methodSlotID
	c.mu.Unlock()

	for _, slot := range slots {
		entry := &methodSlots[slot]
		entry.mu.Lock()
		entry.revoked = true
		entry.handler = nil
		entry.mu.Unlock()
	}
	return nil
}

// RegisterConformance builds a resilient ProtocolConformanceDescriptor for
// spec, registers it with libswiftCore via swift_registerProtocolConformances,
// and verifies via swift_conformsToProtocol that Swift instantiates a valid
// witness table.
func RegisterConformance(rt *swiftruntime.Runtime, spec ConformanceSpec) (*Conformance, error) {
	if rt == nil {
		return nil, errors.New("swiftproto: nil runtime")
	}
	if err := initRuntime(); err != nil {
		return nil, err
	}
	if spec.Type == nil || !spec.Type.Type().Valid() || spec.Type.Descriptor() == 0 {
		return nil, errors.New("swiftproto: invalid StructType")
	}
	if !spec.Protocol.Valid() {
		return nil, errors.New("swiftproto: invalid Protocol")
	}

	// Validate witnesses before allocating any static slab bytes or slots.
	type preparedWitness struct {
		w              Witness
		resolvedMangle string
		resolvedDesc   uintptr
		directDesc     uintptr
	}
	prepared := make([]preparedWitness, len(spec.Witnesses))
	seenReq := make(map[uintptr]struct{}, len(spec.Witnesses))
	var needMethodSlots, needAssocConfSlots int

	for i, w := range spec.Witnesses {
		if w.Requirement == 0 {
			return nil, fmt.Errorf("swiftproto: witness %d has zero requirement descriptor", i)
		}
		if _, dup := seenReq[w.Requirement]; dup {
			return nil, fmt.Errorf("swiftproto: duplicate witness for requirement %#x", w.Requirement)
		}
		seenReq[w.Requirement] = struct{}{}

		pw := preparedWitness{w: w}
		switch w.Kind {
		case WitnessMethod:
			if w.Handler == nil {
				return nil, fmt.Errorf("swiftproto: method witness %d has nil handler", i)
			}
			needMethodSlots++
		case WitnessAssociatedType:
			if strings.IndexByte(w.MangledType, 0) >= 0 {
				return nil, fmt.Errorf("swiftproto: associated type witness %d mangled type contains NUL byte", i)
			}
			switch {
			case w.TypeDescriptor != 0:
				pw.resolvedDesc = w.TypeDescriptor
				pw.resolvedMangle = w.MangledType
			case w.MangledType != "":
				pw.resolvedMangle = w.MangledType
			case w.AssociatedType.Valid():
				if w.AssociatedType.Kind() == swiftruntime.KindObjCClassWrapper {
					name := w.AssociatedType.Name()
					if name == "" {
						return nil, fmt.Errorf("swiftproto: associated type witness %d ObjC class has empty name", i)
					}
					pw.resolvedMangle = fmt.Sprintf("So%d%sC", len(name), name)
				} else if syn := lookupStructRecord(w.AssociatedType.Pointer()); syn != nil {
					pw.directDesc = syn.descriptorAddr
				} else if desc := nonGenericNominalDescriptor(w.AssociatedType); desc != 0 {
					pw.resolvedDesc = desc
				} else if m := w.AssociatedType.MangledName(); m != "" {
					pw.resolvedMangle = m
				} else {
					return nil, fmt.Errorf("swiftproto: associated type witness %d (%s) has no mangled name; use AssociatedTypeMangledWitness or AssociatedTypeSymbolicWitness", i, w.AssociatedType)
				}
			default:
				return nil, fmt.Errorf("swiftproto: associated type witness %d has no type, mangled name, or type descriptor", i)
			}
		case WitnessAssociatedConformance:
			if w.WitnessTable == 0 && w.AssociatedConformanceFunc == nil {
				return nil, fmt.Errorf("swiftproto: associated conformance witness %d has neither witness table nor callback", i)
			}
			needAssocConfSlots++
		case WitnessBaseProtocol:
			if w.WitnessTable == 0 {
				return nil, fmt.Errorf("swiftproto: base protocol witness %d has zero witness table", i)
			}
			needAssocConfSlots++
		default:
			return nil, fmt.Errorf("swiftproto: witness %d has invalid kind %d", i, w.Kind)
		}
		prepared[i] = pw
	}

	conf := &Conformance{
		structType:  spec.Type,
		proto:       spec.Protocol,
		methodByReq: make(map[uintptr]int, needMethodSlots),
	}

	allocMu.Lock()
	if witnessNext+needMethodSlots > maxWitnessSlots {
		allocMu.Unlock()
		return nil, fmt.Errorf("swiftproto: method witness slot table exhausted (limit %d)", maxWitnessSlots)
	}
	if assocConfNext+needAssocConfSlots > maxAssocConfSlots {
		allocMu.Unlock()
		return nil, fmt.Errorf("swiftproto: associated conformance slot table exhausted (limit %d)", maxAssocConfSlots)
	}

	savedOff := slabOff
	savedWitnessNext := witnessNext
	savedAssocConfNext := assocConfNext
	rollback := func(err error) (*Conformance, error) {
		slabOff = savedOff
		for s := savedWitnessNext; s < witnessNext; s++ {
			methodSlots[s] = methodSlotEntry{}
		}
		for s := savedAssocConfNext; s < assocConfNext; s++ {
			assocWitnessTable[s] = 0
			assocConfFuncs[s] = nil
		}
		witnessNext = savedWitnessNext
		assocConfNext = savedAssocConfNext
		allocMu.Unlock()
		return nil, err
	}

	// 1. GOT slot for target protocol descriptor.
	_, gotProtoAddr, err := slabPutGOT(spec.Protocol.Pointer())
	if err != nil {
		return rollback(err)
	}

	// 2. Private cache for swift_getWitnessTable (16 zeroed words, 8-byte aligned).
	_, privCacheAddr, err := slabAlloc(16*8, 8)
	if err != nil {
		return rollback(err)
	}

	// 3. Per-witness GOT requirement slots and implementation targets.
	reqGOTAddrs := make([]uintptr, len(prepared))
	implTargets := make([]uintptr, len(prepared))
	for i, pw := range prepared {
		_, reqGOTAddrs[i], err = slabPutGOT(pw.w.Requirement)
		if err != nil {
			return rollback(err)
		}
		switch pw.w.Kind {
		case WitnessMethod:
			slot := witnessNext
			witnessNext++
			entry := &methodSlots[slot]
			entry.conf = conf
			entry.reqAddr = pw.w.Requirement
			entry.handler = pw.w.Handler
			entry.fallback = pw.w.Fallback
			entry.revoked = false
			conf.methodByReq[pw.w.Requirement] = slot
			conf.methodSlotID = append(conf.methodSlotID, slot)
			implTargets[i] = witnessSlotPC(slot)

		case WitnessAssociatedType:
			var symAddr uintptr
			switch {
			case pw.directDesc != 0:
				_, symAddr, err = slabPutDirectSymRef(pw.directDesc)
			case pw.resolvedDesc != 0:
				_, symAddr, err = slabPutIndirectSymRef(pw.resolvedDesc, pw.resolvedMangle)
			default:
				_, symAddr, err = slabPutCString(pw.resolvedMangle)
			}
			if err != nil {
				return rollback(err)
			}
			// Bit 0 = 1 tags the resilient witness implementation as a mangled
			// type name (symAddr is 2-byte aligned, so symAddr+1 sets bit 0).
			implTargets[i] = symAddr + 1

		case WitnessAssociatedConformance:
			slot := assocConfNext
			assocConfNext++
			if pw.w.WitnessTable != 0 {
				assocWitnessTable[slot] = pw.w.WitnessTable
			} else {
				assocWitnessTable[slot] = 0
				assocConfFuncs[slot] = pw.w.AssociatedConformanceFunc
			}
			_, recAddr, err := slabPutAssocConfRecord(assocConfSlotPC(slot))
			if err != nil {
				return rollback(err)
			}
			// Bit 0 = 1 tags the resilient witness implementation as a mangled
			// associated conformance record (recAddr is 2-byte aligned).
			implTargets[i] = recAddr + 1

		case WitnessBaseProtocol:
			// An inherited base-protocol resilient witness uses an accessor
			// slot in __TEXT returning the base protocol's witness table.
			slot := assocConfNext
			assocConfNext++
			assocWitnessTable[slot] = pw.w.WitnessTable
			_, recAddr, err := slabPutAssocConfRecord(assocConfSlotPC(slot))
			if err != nil {
				return rollback(err)
			}
			implTargets[i] = recAddr + 1
		}
	}

	// 4. Resilient ProtocolConformanceDescriptor:
	//    16B header + 4B ResilientWitnessesHeader + 8B*N witnesses + 12B GenericWitnessTable.
	confDescSize := 16 + 4 + 8*len(prepared) + 12
	confDescOff, confDescAddr, err := slabAlloc(confDescSize, 4)
	if err != nil {
		return rollback(err)
	}
	if err := slabPutRel32(confDescOff+0, gotProtoAddr, true); err != nil {
		return rollback(err)
	}
	if err := slabPutRel32(confDescOff+4, spec.Type.Descriptor(), false); err != nil {
		return rollback(err)
	}
	slabPutU32(confDescOff+8, 0) // WitnessTablePattern
	slabPutU32(confDescOff+12, conformanceFlagsResilient)
	slabPutU32(confDescOff+16, uint32(len(prepared)))
	for i := range prepared {
		wOff := confDescOff + 20 + i*8
		if err := slabPutRel32(wOff+0, reqGOTAddrs[i], true); err != nil {
			return rollback(err)
		}
		if err := slabPutRel32(wOff+4, implTargets[i], false); err != nil {
			return rollback(err)
		}
	}
	gwtOff := confDescOff + 20 + len(prepared)*8
	slabPutU16(gwtOff+0, 0) // WitnessTableSizeInWords (populated from protocol descriptor)
	slabPutU16(gwtOff+2, 1) // RequiresInstantiation = 1, PrivateSize = 0
	slabPutU32(gwtOff+4, 0) // Instantiator = nil
	if err := slabPutRel32(gwtOff+8, privCacheAddr, false); err != nil {
		return rollback(err)
	}

	// 5. ProtocolConformanceRecord (4 bytes): rel32 to confDescAddr.
	protoRecOff, protoRecAddr, err := slabAlloc(4, 4)
	if err != nil {
		return rollback(err)
	}
	if err := slabPutRel32(protoRecOff, confDescAddr, false); err != nil {
		return rollback(err)
	}

	allocMu.Unlock()

	// 6. Register with libswiftCore and verify lookup.
	regArgs := [7]uintptr{protoRecAddr, protoRecAddr + 4}
	if _, _, _, _, err := swiftcall.Call(swiftRegisterConformancesPtr, 0, &regArgs, 2); err != nil {
		conf.Close()
		return nil, fmt.Errorf("swiftproto: swift_registerProtocolConformances: %w", err)
	}

	pwt, err := spec.Type.Type().WitnessTable(spec.Protocol)
	if err != nil {
		conf.Close()
		return nil, fmt.Errorf("swiftproto: verify conformance %s: %w", spec.Protocol, err)
	}
	conf.witnessTable = pwt
	conf.descriptor = confDescAddr
	return conf, nil
}
