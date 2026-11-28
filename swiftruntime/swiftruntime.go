//go:build darwin || linux

package swiftruntime

import (
	"errors"
	"fmt"
	"io"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
)

var _ io.Closer = (*Runtime)(nil)

// A Runtime is a loaded libswiftCore. The zero value is not usable; call [Open]
// or [OpenPath]. Its methods are safe for concurrent use.
type Runtime struct {
	mu     sync.Mutex
	api    library
	close  sync.Once
	closed atomic.Bool
	// types caches metadata lookups. Swift metadata is process-global and
	// permanent, so a successful lookup remains valid for the Runtime's life.
	types map[string]*byte

	loaded []uintptr // dylibs opened by Load, closed with the Runtime
}

func (rt *Runtime) isClosed() bool {
	return rt == nil || rt.closed.Load()
}

// A Type is Swift type metadata. The zero Type is invalid. Metadata is
// process-global and permanent, so a Type stays valid for the life of the
// process.
type Type struct {
	rt  *Runtime
	ptr *byte
}

// A Protocol is a Swift protocol descriptor, obtained from
// [Runtime.ProtocolBySymbol] or [ProtocolFromPointer]. The zero Protocol is
// invalid.
type Protocol struct {
	ptr    *byte
	symbol string
}

// ErrNotFound reports that a mangled name or symbol does not name anything the
// loaded images define. It is not a malformed-input error: a name may be
// well-formed yet belong to an image this process has not loaded.
var ErrNotFound = errors.New("swiftruntime: not found in loaded images")

// ErrNoConformance reports that a type does not conform to a protocol in the
// images currently loaded, including conditional conformances whose generic
// constraints are not satisfied.
var ErrNoConformance = errors.New("swiftruntime: does not conform to protocol")

// ErrClosed reports that an operation was attempted on a closed [Runtime].
var ErrClosed = fmt.Errorf("swiftruntime: %w", swiftcall.ErrClosed)

func openLibrary(path string) (*Runtime, error) {
	lib, err := dl.Dlopen(path, dl.RTLD_LAZY|dl.RTLD_LOCAL)
	if err != nil {
		return nil, fmt.Errorf("swiftruntime: open libswiftCore %s: %w", path, err)
	}
	rt := &Runtime{api: library{lib: lib}, types: make(map[string]*byte)}
	if err := rt.api.bind(); err != nil {
		dl.Dlclose(lib)
		return nil, err
	}
	opens.Add(1)
	return rt, nil
}

// opens counts the runtimes this process has opened.
var opens atomic.Int64

// OpenCount reports how many times the Swift runtime has been opened in this
// process. It exists for the assertion a generated package makes about
// itself: that importing it does no runtime work.
func OpenCount() int64 { return opens.Load() }

// Close releases the runtime's dylib along with every dylib opened by
// [Runtime.Load]. Types and Protocols obtained from it must not be used
// afterwards. It is safe to call more than once and implements [io.Closer].
func (rt *Runtime) Close() error {
	if rt == nil {
		return nil
	}
	var closeErr error
	rt.close.Do(func() {
		rt.mu.Lock()
		defer rt.mu.Unlock()
		rt.closed.Store(true)
		for _, lib := range rt.loaded {
			if err := dl.Dlclose(lib); err != nil && closeErr == nil {
				closeErr = fmt.Errorf("swiftruntime: close loaded library: %w", err)
			}
		}
		rt.loaded = nil
		rt.types = nil
		if rt.api.lib != 0 {
			if err := dl.Dlclose(rt.api.lib); err != nil && closeErr == nil {
				closeErr = fmt.Errorf("swiftruntime: close libswiftCore: %w", err)
			}
		}
		rt.api = library{}
	})
	return closeErr
}

// Missing lists the optional libswiftCore symbols this runtime does not
// export. Methods that need one report it in their error.
func (rt *Runtime) Missing() []string {
	if rt == nil {
		return nil
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	return append([]string(nil), rt.api.missing...)
}

// Load opens a dylib so that the type metadata and conformance records it
// carries become visible to lookups. Frameworks are named by their binary,
// such as /System/Library/Frameworks/SwiftUI.framework/SwiftUI. Loading is
// permanent for the process: the image stays mapped, and its conformances stay
// registered, even after [Runtime.Close].
func (rt *Runtime) Load(path string) error {
	if rt == nil {
		return errors.New("nil runtime")
	}
	if rt.closed.Load() {
		return ErrClosed
	}
	lib, err := dl.Dlopen(path, dl.RTLD_LAZY|dl.RTLD_LOCAL)
	if err != nil {
		return fmt.Errorf("load %s: %w", path, err)
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.api.lib == 0 {
		dl.Dlclose(lib)
		return ErrClosed
	}
	rt.loaded = append(rt.loaded, lib)
	return nil
}

// TypeByMangledName returns the metadata for a mangled type name, such as "Si"
// for Swift.Int or "SaySSG" for Swift.Array<Swift.String>. A leading "$s" or
// "_$s" symbol prefix and a trailing "N" or "Ma" metadata suffix are accepted
// and stripped.
//
// The name must not contain a symbolic reference, which encodes a relative
// pointer only meaningful within the image that emitted it. Names holding one
// are rejected rather than resolved against the wrong image.
func (rt *Runtime) TypeByMangledName(mangled string) (Type, error) {
	if rt == nil {
		return Type{}, errors.New("nil runtime")
	}
	name, err := normalizeMangledName(mangled)
	if err != nil {
		return Type{}, err
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.api.lib == 0 {
		return Type{}, ErrClosed
	}
	if ptr := rt.types[name]; ptr != nil {
		return Type{rt: rt, ptr: ptr}, nil
	}
	ptr := func() *byte {
		b := append([]byte(name), 0)
		var pinner runtime.Pinner
		pinner.Pin(unsafe.SliceData(b))
		defer pinner.Unpin()
		args := [7]uintptr{uintptr(unsafe.Pointer(unsafe.SliceData(b))), uintptr(len(name)), 0, 0}
		r1, _, _, _, _ := swiftcall.Call(rt.api.getTypeByMangledNameInContext, 0, &args, 4)
		runtime.KeepAlive(b)
		return toBytePtr(r1)
	}()
	if ptr == nil {
		return Type{}, fmt.Errorf("type %q: %w", mangled, ErrNotFound)
	}
	rt.types[name] = ptr
	return Type{rt: rt, ptr: ptr}, nil
}

// TypeBySymbol returns the metadata a full-metadata symbol names directly,
// such as "$sSiN". Unlike [Runtime.TypeByMangledName] it performs no
// instantiation, so it resolves only types whose metadata some loaded image
// already emitted.
func (rt *Runtime) TypeBySymbol(symbol string) (Type, error) {
	ptr, err := rt.lookupSymbol(symbol)
	if err != nil {
		return Type{}, err
	}
	return Type{rt: rt, ptr: ptr}, nil
}

// TypeFromPointer returns the type metadata at ptr.
//
// ptr must be a non-nil metadata pointer returned by the Swift runtime.
func (rt *Runtime) TypeFromPointer(ptr uintptr) (Type, error) {
	if rt == nil {
		return Type{}, errors.New("nil runtime")
	}
	if ptr == 0 {
		return Type{}, errors.New("nil type metadata")
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.api.lib == 0 {
		return Type{}, ErrClosed
	}
	return Type{rt: rt, ptr: toBytePtr(ptr)}, nil
}

// TypeForObjCClass returns the Swift metadata for an Objective-C class
// pointer, as obtained from objc_getClass. A Swift class is its own metadata;
// a pure Objective-C class is wrapped, giving a Type of kind
// [KindObjCClassWrapper].
func (rt *Runtime) TypeForObjCClass(class uintptr) (Type, error) {
	if rt == nil {
		return Type{}, errors.New("nil runtime")
	}
	if class == 0 {
		return Type{}, errors.New("nil Objective-C class")
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.api.lib == 0 {
		return Type{}, ErrClosed
	}
	if rt.api.getObjCClassMetadata == 0 {
		return Type{}, errors.New("libswiftCore does not export swift_getObjCClassMetadata")
	}
	ptr := func() *byte {
		args := [7]uintptr{class}
		r1, _, _, _, _ := swiftcall.Call(rt.api.getObjCClassMetadata, 0, &args, 1)

		return toBytePtr(r1)
	}()
	if ptr == nil {
		return Type{}, fmt.Errorf("class %#x: %w", class, ErrNotFound)
	}
	return Type{rt: rt, ptr: ptr}, nil
}

// ProtocolBySymbol returns the protocol descriptor a mangled symbol names,
// such as "$sSHMp" for Swift.Hashable. Descriptor symbols end in "Mp".
//
// Marker protocols such as Swift.Sendable emit no descriptor and are reported
// as [ErrNotFound]; they carry no runtime conformance to query.
func (rt *Runtime) ProtocolBySymbol(symbol string) (Protocol, error) {
	ptr, err := rt.lookupSymbol(symbol)
	if err != nil {
		return Protocol{}, err
	}
	return Protocol{ptr: ptr, symbol: symbol}, nil
}

// ProtocolFromPointer wraps a non-zero Swift protocol descriptor address as a
// [Protocol], for descriptors resolved outside [Runtime.ProtocolBySymbol]
// (such as from a privately opened image). A zero ptr returns an invalid zero
// Protocol.
func ProtocolFromPointer(ptr uintptr) Protocol {
	if ptr == 0 {
		return Protocol{}
	}
	return Protocol{ptr: toBytePtr(ptr)}
}

// Symbol returns the address of symbol in libswiftCore or an image previously
// loaded with [Runtime.Load]. The returned address has no ownership and stays
// valid until [Runtime.Close].
//
// Symbol is for callers that have independently measured a Swift entry point's
// ABI and need to call it with [swiftcall.Invoke]. It does not infer an ABI
// from the symbol name.
func (rt *Runtime) Symbol(symbol string) (uintptr, error) {
	ptr, err := rt.lookupSymbol(symbol)
	if err != nil {
		return 0, err
	}
	return uintptr(unsafe.Pointer(ptr)), nil
}

// InstantiateGeneric invokes a Swift nominal type metadata accessor symbol
// (ending in "Ma") with a complete MetadataRequest and returns the instantiated
// [Type].
//
// args carries generic type metadata pointers followed by any required
// protocol witness tables in the accessor's ABI order. Per the Swift ABI, up
// to three generic arguments are passed directly in registers; four or more
// are passed indirectly via a pinned pointer to a contiguous argument buffer.
// Zero arguments are accepted for non-generic resilient type accessors.
func (rt *Runtime) InstantiateGeneric(accessor uintptr, args ...uintptr) (Type, error) {
	if rt == nil {
		return Type{}, errors.New("nil runtime")
	}
	if accessor == 0 {
		return Type{}, errors.New("nil metadata accessor")
	}
	for i, arg := range args {
		if arg == 0 {
			return Type{}, fmt.Errorf("instantiate generic: nil argument at index %d", i)
		}
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.api.lib == 0 {
		return Type{}, ErrClosed
	}

	var r1, r2 uintptr
	var err error
	if len(args) <= 3 {
		var callArgs [7]uintptr
		// callArgs[0] = 0 (MetadataRequest::Complete, blocking).
		copy(callArgs[1:], args)
		r1, r2, _, _, err = swiftcall.Call(accessor, 0, &callArgs, 1+len(args))
	} else {
		var pinner runtime.Pinner
		pinner.Pin(&args[0])
		defer pinner.Unpin()
		callArgs := [7]uintptr{0, uintptr(unsafe.Pointer(&args[0]))}
		r1, r2, _, _, err = swiftcall.Call(accessor, 0, &callArgs, 2)
		runtime.KeepAlive(args)
	}
	if err != nil {
		return Type{}, fmt.Errorf("instantiate generic accessor %#x: %w", accessor, err)
	}
	if r1 == 0 {
		return Type{}, fmt.Errorf("instantiate generic accessor %#x: %w", accessor, ErrNotFound)
	}
	if r2 != 0 {
		return Type{}, fmt.Errorf("instantiate generic accessor %#x: incomplete metadata state %#x", accessor, r2)
	}
	return Type{rt: rt, ptr: toBytePtr(r1)}, nil
}

// OpaqueType returns the metadata of an opaque result type described by
// descriptor. arguments holds the generic metadata and witness-table
// arguments in the descriptor's measured ABI order. index selects the opaque
// result in that descriptor.
//
// The descriptor and its argument order are ABI details of the Swift symbol
// that emitted it. OpaqueType does not derive them from a mangled name.
func (rt *Runtime) OpaqueType(descriptor uintptr, arguments []uintptr, index uintptr) (Type, error) {
	if rt == nil {
		return Type{}, errors.New("nil runtime")
	}
	if descriptor == 0 {
		return Type{}, errors.New("nil opaque type descriptor")
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.api.lib == 0 {
		return Type{}, ErrClosed
	}
	if rt.api.getOpaqueTypeMetadata == 0 {
		return Type{}, errors.New("libswiftCore does not export swift_getOpaqueTypeMetadata")
	}

	var argumentsPtr uintptr
	var pinner runtime.Pinner
	if len(arguments) != 0 {
		pinner.Pin(&arguments[0])
		defer pinner.Unpin()
		argumentsPtr = uintptr(unsafe.Pointer(&arguments[0]))
	}
	args := []swiftcall.Arg{
		swiftcall.Int(0), // MetadataRequest::Complete
		swiftcall.Int(argumentsPtr),
		swiftcall.Int(descriptor),
		swiftcall.Int(index),
	}
	result, err := swiftcall.Invoke(rt.api.getOpaqueTypeMetadata, 0, 0, args)
	runtime.KeepAlive(arguments)
	if err != nil {
		return Type{}, fmt.Errorf("get opaque type metadata: %w", err)
	}
	if result.R1 == 0 {
		return Type{}, fmt.Errorf("opaque type descriptor %#x index %d: %w", descriptor, index, ErrNotFound)
	}
	if result.R2 != 0 {
		return Type{}, fmt.Errorf("opaque type descriptor %#x index %d: incomplete metadata state %#x", descriptor, index, result.R2)
	}
	return Type{rt: rt, ptr: toBytePtr(result.R1)}, nil
}

// lookupSymbol resolves symbol in libswiftCore first, then across every image
// loaded into the process.
func (rt *Runtime) lookupSymbol(symbol string) (*byte, error) {
	if rt == nil {
		return nil, errors.New("nil runtime")
	}
	if symbol == "" {
		return nil, errors.New("empty symbol")
	}
	if strings.IndexByte(symbol, 0) >= 0 {
		return nil, fmt.Errorf("symbol %q contains NUL byte", symbol)
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.api.lib == 0 {
		return nil, ErrClosed
	}
	b := append([]byte(symbol), 0)
	var pinner runtime.Pinner
	pinner.Pin(&b[0])
	defer pinner.Unpin()
	lookup := func(handle uintptr) *byte {
		args := [7]uintptr{handle, uintptr(unsafe.Pointer(&b[0]))}
		r1, _, _, _, _ := swiftcall.Call(rt.api.dlsym, 0, &args, 2)
		runtime.KeepAlive(b)
		return toBytePtr(r1)
	}
	if ptr := lookup(rt.api.lib); ptr != nil {
		return ptr, nil
	}
	// Load uses RTLD_LOCAL, so its images are absent from RTLD_DEFAULT.
	for _, handle := range rt.loaded {
		if ptr := lookup(handle); ptr != nil {
			return ptr, nil
		}
	}
	if ptr := lookup(dl.RTLD_DEFAULT); ptr != nil {
		return ptr, nil
	}
	return nil, fmt.Errorf("symbol %q: %w", symbol, ErrNotFound)
}

// normalizeMangledName strips the symbol prefix and metadata suffix that
// surround a mangled type name in a symbol, and rejects names carrying a
// symbolic reference.
func normalizeMangledName(mangled string) (string, error) {
	name := mangled
	name = strings.TrimPrefix(name, "_")
	name = strings.TrimPrefix(name, "$s")
	switch {
	case strings.HasSuffix(name, "Ma"):
		name = strings.TrimSuffix(name, "Ma")
	case strings.HasSuffix(name, "N"):
		name = strings.TrimSuffix(name, "N")
	}
	if name == "" {
		return "", errors.New("empty mangled name")
	}
	for i := 0; i < len(name); i++ {
		if name[i] < 0x20 {
			return "", fmt.Errorf("mangled name %q holds a symbolic reference at byte %d", mangled, i)
		}
		// Reject '$' remaining after stripping the leading "$s" prefix: in
		// Swift 6+ mangling, '$' encodes value-generic integer literals
		// ($<n>_, $n<n>_, or bare "$"), which libswiftCore's TypeDecoder casts
		// to Metadata* and dereferences (SIGSEGV on even integers such as
		// "$1_" -> 0x2 or bare "$" -> 0xfffffffffffffc18) when placed outside
		// a matching value-generic parameter slot.
		if name[i] == '$' {
			return "", fmt.Errorf("mangled name %q holds an unsupported '$' marker at byte %d", mangled, i)
		}
	}
	return name, nil
}

// Valid reports whether t refers to metadata.
func (t Type) Valid() bool { return t.rt != nil && t.ptr != nil }

// Pointer returns the address of the type metadata.
func (t Type) Pointer() uintptr { return uintptr(unsafe.Pointer(t.ptr)) }

// Kind returns the metadata kind. A class reports [KindClass] whether its
// first word is the enumerated value or an Objective-C isa pointer.
func (t Type) Kind() Kind {
	if !t.Valid() {
		return KindClass
	}
	word := *(*uintptr)(unsafe.Pointer(t.ptr))
	if word > uintptr(KindLastEnumerated) {
		return KindClass
	}
	return Kind(word)
}

// IsSubtypeOf reports whether class t is super itself or inherits from it.
// Swift class metadata and Objective-C class wrappers are accepted. Both types
// must belong to the same open Runtime. Nonclass types return false.
func (t Type) IsSubtypeOf(super Type) (bool, error) {
	if !t.Valid() || !super.Valid() {
		return false, errors.New("invalid class type")
	}
	rt := t.rt
	if super.rt != rt {
		return false, errors.New("class types belong to different runtimes")
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.api.lib == 0 {
		return false, ErrClosed
	}
	for _, typ := range [2]Type{t, super} {
		switch typ.Kind() {
		case KindClass, KindObjCClassWrapper:
		default:
			return false, nil
		}
	}
	if rt.api.dynamicCastMetatype == 0 {
		return false, errors.New("libswiftCore does not export swift_dynamicCastMetatype")
	}
	args := [7]uintptr{t.Pointer(), super.Pointer()}
	result, _, _, _, err := swiftcall.Call(rt.api.dynamicCastMetatype, 0, &args, 2)
	return result != 0, err
}

// Name returns the module-qualified name, such as "Swift.Int".
func (t Type) Name() string { return t.name(true) }

// UnqualifiedName returns the name without its module, such as "Int".
func (t Type) UnqualifiedName() string { return t.name(false) }

func (t Type) name(qualified bool) string {
	if !t.Valid() {
		return ""
	}
	flag := int32(0)
	if qualified {
		flag = 1
	}
	t.rt.mu.Lock()
	defer t.rt.mu.Unlock()
	if t.rt.api.getTypeName == 0 {
		return ""
	}
	return goString(func() typeNamePair {
		args := [7]uintptr{uintptr(unsafe.Pointer(t.ptr)), uintptr(flag)}
		r1, r2, _, _, _ := swiftcall.Call(t.rt.api.getTypeName, 0, &args, 2)

		return typeNamePair{toBytePtr(r1), uint64(r2)}
	}())
}

// MangledName returns the runtime's mangled spelling of the type, the form
// [Runtime.TypeByMangledName] accepts. It is empty when libswiftCore does not
// export swift_getMangledTypeName.
func (t Type) MangledName() string {
	if !t.Valid() {
		return ""
	}
	t.rt.mu.Lock()
	defer t.rt.mu.Unlock()
	if t.rt.api.getMangledTypeName == 0 {
		return ""
	}
	return goString(func() typeNamePair {
		args := [7]uintptr{uintptr(unsafe.Pointer(t.ptr))}
		r1, r2, _, _, _ := swiftcall.Call(t.rt.api.getMangledTypeName, 0, &args, 1)

		return typeNamePair{toBytePtr(r1), uint64(r2)}
	}())
}

// String returns the type's name and kind.
func (t Type) String() string {
	if !t.Valid() {
		return "<invalid type>"
	}
	return fmt.Sprintf("%s (%s)", t.Name(), t.Kind())
}

// Valid reports whether p refers to a protocol descriptor.
func (p Protocol) Valid() bool { return p.ptr != nil }

// Pointer returns the address of the protocol descriptor.
func (p Protocol) Pointer() uintptr { return uintptr(unsafe.Pointer(p.ptr)) }

// Symbol returns the mangled symbol the descriptor was found under.
func (p Protocol) Symbol() string { return p.symbol }

// String returns the protocol's symbol, or its address if constructed with
// [ProtocolFromPointer].
func (p Protocol) String() string {
	if !p.Valid() {
		return "<invalid protocol>"
	}
	if p.symbol != "" {
		return p.symbol
	}
	return fmt.Sprintf("<protocol %#x>", p.Pointer())
}

// Conformance returns the witness table proving t conforms to p, and whether
// one exists. The address identifies the conformance; the table's contents are
// ABI-private.
//
// The answer covers the images loaded right now, including conditional
// conformances instantiated on demand by the Swift runtime. A conformance
// declared by an unloaded framework is absent until [Runtime.Load] maps it.
func (t Type) Conformance(p Protocol) (uintptr, bool) {
	witness, err := t.lookupWitnessTable(p)
	if err != nil || witness == 0 {
		return 0, false
	}
	return witness, true
}

// WitnessTable returns the protocol witness table proving t conforms to p,
// instantiating conditional conformance tables on demand through the Swift
// runtime.
//
// It returns an error wrapping [ErrNoConformance] when t does not conform to p
// in the currently loaded images (including when a conditional conformance's
// constraints are unsatisfied), and a descriptive error for invalid inputs or
// a closed runtime.
func (t Type) WitnessTable(p Protocol) (uintptr, error) {
	witness, err := t.lookupWitnessTable(p)
	if err != nil {
		return 0, err
	}
	if witness == 0 {
		return 0, fmt.Errorf("%s to %s: %w", t.Name(), p.String(), ErrNoConformance)
	}
	return witness, nil
}

func (t Type) lookupWitnessTable(p Protocol) (uintptr, error) {
	if !t.Valid() {
		return 0, errors.New("invalid type")
	}
	if !p.Valid() {
		return 0, errors.New("invalid protocol")
	}
	t.rt.mu.Lock()
	defer t.rt.mu.Unlock()
	if t.rt.api.lib == 0 {
		return 0, ErrClosed
	}
	fn := t.rt.api.conformsToProtocol2
	if fn == 0 {
		fn = t.rt.api.conformsToProtocol
	}
	if fn == 0 {
		return 0, errors.New("libswiftCore does not export swift_conformsToProtocol")
	}
	args := [7]uintptr{uintptr(unsafe.Pointer(t.ptr)), uintptr(unsafe.Pointer(p.ptr))}
	r1, _, _, _, err := swiftcall.Call(fn, 0, &args, 2)
	if err != nil {
		return 0, fmt.Errorf("conformance lookup: %w", err)
	}
	return r1, nil
}

// Conforms reports whether t conforms to p.
func (t Type) Conforms(p Protocol) bool {
	_, ok := t.Conformance(p)
	return ok
}

// Demangle returns the human-readable spelling of a mangled Swift symbol using
// libswiftCore's own demangler, which needs no toolchain. Symbols that are not
// Swift are returned unchanged, matching the runtime's behavior. For the
// simplified name or the module name, use package swiftruntime/demangle.
func (rt *Runtime) Demangle(mangled string) (string, error) {
	if rt == nil {
		return "", errors.New("nil runtime")
	}
	if mangled == "" {
		return "", errors.New("empty symbol")
	}
	// A symbol containing an embedded NUL cannot be a valid Swift symbol;
	// passing it to swift_demangle can produce a NUL-leading output buffer
	// that cString truncates to "". Return it unchanged like other non-Swift
	// inputs.
	if strings.IndexByte(mangled, 0) >= 0 {
		rt.mu.Lock()
		closed := rt.api.lib == 0
		noDemangle := rt.api.demangle == 0
		rt.mu.Unlock()
		if closed {
			return "", ErrClosed
		}
		if noDemangle {
			return "", errors.New("libswiftCore does not export swift_demangle")
		}
		return mangled, nil
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.api.lib == 0 {
		return "", ErrClosed
	}
	if rt.api.demangle == 0 {
		return "", errors.New("libswiftCore does not export swift_demangle")
	}
	// scratch and size are heap-allocated and pinned, not stack slots:
	// libswiftCore writes into them, and pinned heap objects are the only Go
	// memory whose addresses stay valid across the call. Passing a caller-owned
	// buffer avoids C malloc/free entirely; if the demangled output is longer
	// than scratch, swift_demangle writes the required length into *size and we
	// retry once with a right-sized Go buffer.
	b := append([]byte(mangled), 0)
	callDemangle := func(buf []byte) (*byte, uint64, error) {
		bufPtr := unsafe.SliceData(buf)
		size := new(uint64)
		*size = uint64(len(buf))
		var pinner runtime.Pinner
		pinner.Pin(unsafe.SliceData(b))
		pinner.Pin(bufPtr)
		pinner.Pin(size)
		defer pinner.Unpin()
		args := [7]uintptr{
			uintptr(unsafe.Pointer(unsafe.SliceData(b))),
			uintptr(len(mangled)),
			uintptr(unsafe.Pointer(bufPtr)),
			uintptr(unsafe.Pointer(size)),
			0,
		}
		r1, _, _, _, err := swiftcall.Call(rt.api.demangle, 0, &args, 5)
		runtime.KeepAlive(b)
		runtime.KeepAlive(buf)
		return toBytePtr(r1), *size, err
	}

	buf := make([]byte, 512)
	out, need, callErr := callDemangle(buf)
	if callErr != nil {
		return "", fmt.Errorf("demangle: %w", callErr)
	}
	if out == nil {
		return mangled, nil
	}
	if need >= uint64(len(buf)) {
		if out != unsafe.SliceData(buf) {
			args := [7]uintptr{uintptr(unsafe.Pointer(out))}
			swiftcall.Call(rt.api.free, 0, &args, 1)
		}
		buf = make([]byte, need+1)
		out, _, callErr = callDemangle(buf)
		if callErr != nil {
			return "", fmt.Errorf("demangle: %w", callErr)
		}
		if out == nil {
			return mangled, nil
		}
	}
	if out != unsafe.SliceData(buf) {
		defer func() {
			args := [7]uintptr{uintptr(unsafe.Pointer(out))}
			swiftcall.Call(rt.api.free, 0, &args, 1)
		}()
	}
	if s := cString(out); s != "" {
		return s, nil
	}
	return mangled, nil
}

// goString copies a runtime-owned name into Go memory.
func goString(pair typeNamePair) string {
	if pair.data == nil || pair.length == 0 {
		return ""
	}
	return string(unsafe.Slice(pair.data, pair.length))
}

// cString copies a NUL-terminated C string into Go memory.
func cString(p *byte) string {
	if p == nil {
		return ""
	}
	var n int
	for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
		n++
	}
	return string(unsafe.Slice(p, n))
}

// Layout describes the size, alignment, and ABI value-semantics properties of a
// Swift [Type], decoded from its [VWT].
type Layout struct {
	Size             uintptr
	Stride           uintptr
	Alignment        uintptr
	Trivial          bool
	BitwiseTakable   bool
	ExtraInhabitants uint32
	// Inline reports whether a value of this type fits in the fixed-size inline
	// buffer of an existential container and similar runtime structures rather
	// than requiring a heap-allocated box.
	//
	// This flag is the runtime's own authority and must not be replaced by a
	// size comparison: two 16-byte structs can land on opposite sides if one is
	// trivial and the other contains a weak reference, which is not
	// bitwise-takable and therefore cannot live inline.
	Inline bool
}

// Value witness flags, from ValueWitnessFlags in
// include/swift/ABI/MetadataValues.h. The polarity is negative throughout: a
// set bit denies the property. Note that isNonInline sits between the two that
// matter here and is easy to reach for by mistake — it says the value does not
// fit a fixed-size buffer, which is not a statement about taking it bitwise.
const (
	alignmentMask       = 0x000000FF
	isNonPOD            = 0x00010000
	isNonInline         = 0x00020000
	isNonBitwiseTakable = 0x00100000
	hasEnumWitnesses    = 0x00200000
)

// VWT mirrors the Swift runtime's ValueWitnessTable layout for a type: function
// pointers for copying, moving, destroying, and single-payload enum tagging,
// followed by size, stride, flags, and extra-inhabitant count.
type VWT struct {
	InitializeBufferWithCopyOfBuffer uintptr
	Destroy                          uintptr
	InitializeWithCopy               uintptr
	AssignWithCopy                   uintptr
	InitializeWithTake               uintptr
	AssignWithTake                   uintptr
	GetEnumTagSinglePayload          uintptr
	StoreEnumTagSinglePayload        uintptr
	Size                             uintptr
	Stride                           uintptr
	Flags                            uint32
	ExtraInhabitantCount             uint32
}

// VWT returns the type's value witness table and whether one is present.
func (t Type) VWT() (VWT, bool) {
	if !t.Valid() {
		return VWT{}, false
	}
	vwtPtrPtr := (*unsafe.Pointer)(unsafe.Add(unsafe.Pointer(t.ptr), -int(unsafe.Sizeof(uintptr(0)))))
	if *vwtPtrPtr == nil {
		return VWT{}, false
	}
	return *(*VWT)(*vwtPtrPtr), true
}

// Layout returns the type's decoded [Layout] properties from its value witness
// table, or the zero Layout if t is invalid or has no VWT.
func (t Type) Layout() Layout {
	vwt, ok := t.VWT()
	if !ok {
		return Layout{}
	}
	return Layout{
		Size:             vwt.Size,
		Stride:           vwt.Stride,
		Alignment:        uintptr(vwt.Flags&alignmentMask) + 1,
		Trivial:          vwt.Flags&isNonPOD == 0,
		BitwiseTakable:   vwt.Flags&isNonBitwiseTakable == 0,
		ExtraInhabitants: vwt.ExtraInhabitantCount,
		Inline:           vwt.Flags&isNonInline == 0,
	}
}

// Copy runs the type's InitializeWithCopy witness, initializing dst with a copy
// of the value at src. It does not destroy the value at dst, which must be
// uninitialized.
//
// The caller owns both buffers. Whichever of them is Go memory must be pinned
// with a [runtime.Pinner] and kept alive across the call, as [swiftcall]
// requires: the addresses reach Swift as uintptr, so the collector will neither
// keep them alive nor hold them still. Buffers Swift owns need none of this.
// [NewManagedValue] allocates and pins a buffer for you and is the safer path.
func (t Type) Copy(dst, src unsafe.Pointer) error {
	if !t.Valid() {
		return errors.New("no VWT")
	}
	if t.rt.isClosed() {
		return ErrClosed
	}
	vwt, ok := t.VWT()
	if !ok {
		return errors.New("no VWT")
	}
	if vwt.InitializeWithCopy == 0 {
		return errors.New("no InitializeWithCopy")
	}
	if dst == nil || src == nil {
		return errors.New("nil copy buffer")
	}
	args := [7]uintptr{uintptr(dst), uintptr(src), uintptr(unsafe.Pointer(t.ptr))}
	_, _, _, _, err := swiftcall.Call(vwt.InitializeWithCopy, 0, &args, 3)
	return err
}

// Assign runs the type's AssignWithCopy witness. It replaces the initialized
// value at dst with a copy of src, releasing the old destination value.
// Both buffers must hold initialized values of t. Assigning a value to itself
// leaves it unchanged. Otherwise the buffers must not overlap.
//
// The caller owns both buffers and must pin and keep alive any Go memory
// across the call, as for [Type.Copy]. The source remains initialized.
func (t Type) Assign(dst, src unsafe.Pointer) error {
	if !t.Valid() {
		return errors.New("no VWT")
	}
	if t.rt.isClosed() {
		return ErrClosed
	}
	vwt, ok := t.VWT()
	if !ok {
		return errors.New("no VWT")
	}
	if vwt.AssignWithCopy == 0 {
		return errors.New("no AssignWithCopy")
	}
	if dst == nil || src == nil {
		return errors.New("nil assignment buffer")
	}
	if dst == src {
		return nil
	}
	args := [7]uintptr{uintptr(dst), uintptr(src), uintptr(unsafe.Pointer(t.ptr))}
	_, _, _, _, err := swiftcall.Call(vwt.AssignWithCopy, 0, &args, 3)
	return err
}

// Destroy runs the type's destroy witness over the value at p, releasing
// whatever it holds. The value must be initialized; a zeroed buffer is not one,
// and destroying it hands the witness a null reference to release.
//
// The caller owns the buffer. If it is Go memory it must be pinned with a
// [runtime.Pinner] and kept alive across the call, as [swiftcall] requires.
// Unpin only after the witness returns, never before: the witness reads the
// value out of the buffer, and a buffer unpinned first may be moved or
// reclaimed under it, so the witness releases whatever now sits at that
// address. [ManagedValue.Destroy] observes that order.
func (t Type) Destroy(p unsafe.Pointer) error {
	if !t.Valid() {
		return errors.New("no VWT")
	}
	if t.rt.isClosed() {
		return ErrClosed
	}
	vwt, ok := t.VWT()
	if !ok {
		return errors.New("no VWT")
	}
	if vwt.Destroy == 0 {
		return errors.New("no Destroy")
	}
	if p == nil {
		return errors.New("nil destroy buffer")
	}
	args := [7]uintptr{uintptr(p), uintptr(unsafe.Pointer(t.ptr))}
	_, _, _, _, err := swiftcall.Call(vwt.Destroy, 0, &args, 2)
	return err
}

// SinglePayloadTag runs the type's getEnumTagSinglePayload witness over the
// storage at p, which holds a single-payload enum whose payload is this type
// and which has emptyCases cases carrying no payload. It answers 0 when the
// storage holds the payload case and index+1 for the index'th empty case, so
// for an Optional — one empty case — 0 is .some and 1 is .none.
//
// This is the only reliable way to inspect a single-payload enum tag. The
// encoding is decided by the payload's extra inhabitants and cannot be
// predicted from its size or resilience: a resilient struct with one Int field
// is nine bytes with a separate tag byte at offset eight, while a resilient
// struct with one class reference is eight bytes with no tag byte at all, whose
// .none is the null pointer. Hard-coding either a trailing tag byte or an
// all-zero nil check misreads one of those cases.
//
// The value must be initialized storage the callee wrote. On the thrown path
// of a throwing call the callee writes nothing at all, and this witness read
// over an untouched buffer answers confidently and wrongly in whichever
// direction the poison happens to fall.
//
// The caller owns the buffer and must pin it as [Type.Copy] requires.
func (t Type) SinglePayloadTag(p unsafe.Pointer, emptyCases uint32) (uint32, error) {
	if !t.Valid() {
		return 0, errors.New("no VWT")
	}
	if t.rt.isClosed() {
		return 0, ErrClosed
	}
	vwt, ok := t.VWT()
	if !ok {
		return 0, errors.New("no VWT")
	}
	if vwt.GetEnumTagSinglePayload == 0 {
		return 0, errors.New("no GetEnumTagSinglePayload")
	}
	if p == nil {
		return 0, errors.New("nil enum value pointer")
	}
	args := [7]uintptr{uintptr(p), uintptr(emptyCases), uintptr(unsafe.Pointer(t.ptr))}
	r1, _, _, _, err := swiftcall.Call(vwt.GetEnumTagSinglePayload, 0, &args, 3)
	if err != nil {
		return 0, err
	}
	return uint32(r1), nil
}

// StoreSinglePayloadTag runs the type's storeEnumTagSinglePayload witness,
// writing whichCase into the storage at p under the same numbering
// [Type.SinglePayloadTag] reads: 0 is the payload case and index+1 is the
// index'th empty case.
//
// The caller owns the buffer and must pin it as [Type.Copy] requires.
func (t Type) StoreSinglePayloadTag(p unsafe.Pointer, whichCase, emptyCases uint32) error {
	if !t.Valid() {
		return errors.New("no VWT")
	}
	if t.rt.isClosed() {
		return ErrClosed
	}
	vwt, ok := t.VWT()
	if !ok {
		return errors.New("no VWT")
	}
	if vwt.StoreEnumTagSinglePayload == 0 {
		return errors.New("no StoreEnumTagSinglePayload")
	}
	if p == nil {
		return errors.New("nil enum value pointer")
	}
	if whichCase > emptyCases {
		return fmt.Errorf("single-payload case %d exceeds emptyCases %d", whichCase, emptyCases)
	}
	args := [7]uintptr{uintptr(p), uintptr(whichCase), uintptr(emptyCases), uintptr(unsafe.Pointer(t.ptr))}
	_, _, _, _, err := swiftcall.Call(vwt.StoreEnumTagSinglePayload, 0, &args, 4)
	return err
}

// Take runs the type's InitializeWithTake witness, moving the value at src into
// an uninitialized dst. The value at src is consumed: it must not be used or
// destroyed afterwards.
//
// The caller owns both buffers, with the same pinning and lifetime obligation
// as [Type.Copy]. [NewManagedValue] allocates and pins a buffer for you and is
// the safer path.
func (t Type) Take(dst, src unsafe.Pointer) error {
	if !t.Valid() {
		return errors.New("no VWT")
	}
	if t.rt.isClosed() {
		return ErrClosed
	}
	vwt, ok := t.VWT()
	if !ok {
		return errors.New("no VWT")
	}
	if vwt.InitializeWithTake == 0 {
		return errors.New("no InitializeWithTake")
	}
	if dst == nil || src == nil {
		return errors.New("nil take buffer")
	}
	args := [7]uintptr{uintptr(dst), uintptr(src), uintptr(unsafe.Pointer(t.ptr))}
	_, _, _, _, err := swiftcall.Call(vwt.InitializeWithTake, 0, &args, 3)
	return err
}

// rawPointer converts an ABI pointer word to an unsafe.Pointer without pointer
// arithmetic from nil, which -race's checkptr rejects for Go heap addresses.
func rawPointer(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}

func toBytePtr(p uintptr) *byte {
	if p == 0 {
		return nil
	}
	return (*byte)(rawPointer(p))
}
