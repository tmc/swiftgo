//go:build darwin || linux

package swiftkeypath

import (
	"encoding/binary"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"unicode/utf8"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

// The key path pattern, measured field by field on five compiler-emitted
// patterns and then reproduced from Go. Every offset is four-byte granular and
// every pointer field is a signed 32-bit displacement from the address of the
// field itself.
//
//	+0   int32   displacement to an eight-byte writable instantiation cache
//	+4   int32   displacement to the generic environment, zero when there is none
//	+8   int32   displacement to the Root type's mangled name, low bit set
//	+12  int32   displacement to the Value type's mangled name, low bit set
//	+16  int32   displacement to the ObjC key-path string, zero when there is none
//	+20  uint32  buffer header: trivial flag, then the component bytes
//	+24  uint32  the one component, absent for the identity path
//
// The cache is the reason a pattern outlives the key path built from it. The
// runtime instantiates in place and stores the object in that word, keeping a
// reference there for as long as the pattern is mapped, so a Builder holds
// every pattern it has built and hands the same one back rather than leaving a
// reference behind in freed memory.
const (
	patternCacheField   = 0
	patternEnvField     = 4
	patternRootField    = 8
	patternValueField   = 12
	patternObjCField    = 16
	patternHeaderField  = 20
	patternComponent    = 24
	patternIdentitySize = 24
)

// Buffer header and component encodings, from KeyPathComponentHeader in
// include/swift/ABI/KeyPath.h and confirmed against the compiler's own objects:
// swiftfixture's \AccS1.a instantiates to 0x01800000 and \AccS5.e to
// 0x01800020, which is the tag, the mutable flag and the byte offset.
const (
	// bufferTrivial says the key path captures nothing that needs
	// destroying. Every path this package builds captures nothing.
	bufferTrivial = 0x80000000

	// componentStructTag is the discriminator for a stored property of a
	// struct, in the top byte.
	componentStructTag = 1 << 24

	// Class stored-property component with a relative reference to a
	// pointer-sized field offset. Swift 6.3 emitted this word for the
	// NSObject stored KVC properties in the native compiler oracle.
	componentClassIndirect = 0x037ffffd

	// componentMutable says the component is settable. It is what the
	// runtime reads to choose the key path class, so clearing it over a var
	// yields a different class and a different component word, not the same
	// object; TestT3WriteThroughAReadOnlyPathIsPrevented asserts both.
	componentMutable = 0x00800000

	// componentOffsetMax is the largest byte offset the payload holds once
	// the mutable flag is taken out of it.
	componentOffsetMax = componentMutable - 1
)

// The runtime entry points. Their register shapes are measured, not inferred:
// swift_getAtKeyPath takes no metadata and no witness tables at all, because
// the Root and Value types are inside the key path object.
const (
	symGetKeyPath    = "swift_getKeyPath"
	symGetAt         = "swift_getAtKeyPath"
	symSetAt         = "swift_setAtWritableKeyPath"
	symRetainCount   = "swift_retainCount"
	symObjectRetain  = "swift_retain"
	symObjectRelease = "swift_release"
)

// Access reports whether a stored property may be written through the key path.
//
// It reflects the property's var/let mutability bit in the component header,
// not the static Swift spelling: KeyPath<T, U> over a var instantiates to the
// same runtime object as WritableKeyPath<T, U>. [Path.Set] rejects [ReadOnly]
// paths because their component carries a null setter.
type Access int

const (
	// ReadOnly builds a path that may only be read through.
	ReadOnly Access = iota
	// Writable builds a path over a var, which may also be written through.
	Writable
)

// String returns "writable" for [Writable] and "read-only" for [ReadOnly].
func (a Access) String() string {
	if a == Writable {
		return "writable"
	}
	return "read-only"
}

// A Builder resolves the key path runtime entry points once. The zero value is
// not usable; call [New].
//
// A Builder is safe for concurrent use.
type Builder struct {
	rt      *swiftruntime.Runtime
	get     uintptr
	getAt   uintptr
	setAt   uintptr
	count   uintptr
	retain  uintptr
	release uintptr
}

// The patterns this process has built, keyed by their contents.
//
// They are package-level and permanent, and both properties are required.
// swift_getKeyPath instantiates in place and stores the object in the pattern's
// cache word, keeping a reference there: a pattern that were freed would leave
// that reference in reclaimed memory, and a pattern that were per-Builder would
// be pinned by a [runtime.Pinner] the collector could reach before the runtime
// was done with it. Reuse also makes the reference count arithmetic
// deterministic, because one pattern instantiates one object.
var (
	patternMu    sync.Mutex
	patternCache = make(map[string]*pattern)
)

// New resolves the key path entry points in libswiftCore and returns a Builder.
//
// The runtime is deliberately never closed by this package: a key path object
// and the metadata inside it are valid only while libswiftCore is mapped, and a
// Builder outlives this call.
func New(rt *swiftruntime.Runtime) (*Builder, error) {
	if rt == nil {
		return nil, errors.New("swiftkeypath: nil runtime")
	}
	b := &Builder{rt: rt}
	for _, res := range []struct {
		name string
		into *uintptr
	}{
		{symGetKeyPath, &b.get},
		{symGetAt, &b.getAt},
		{symSetAt, &b.setAt},
		{symRetainCount, &b.count},
		{symObjectRetain, &b.retain},
		{symObjectRelease, &b.release},
	} {
		addr, err := rt.Symbol(res.name)
		if err != nil {
			return nil, fmt.Errorf("swiftkeypath: resolve %s: %w", res.name, err)
		}
		*res.into = addr
	}
	return b, nil
}

// Identity returns the key path that names the whole root value, which is
// \Root.self.
//
// Its buffer holds no components at all, so it is the one path whose Value type
// is its Root type. The runtime still instantiates a class instance for it, and
// it is owned exactly as a field path is.
func (b *Builder) Identity(root swiftruntime.Type) (*Path, error) {
	if b == nil {
		return nil, errors.New("swiftkeypath: nil Builder")
	}
	if b.rt == nil || b.get == 0 {
		return nil, errors.New("swiftkeypath: uninitialized Builder")
	}
	rootName, err := mangledName(root, "root")
	if err != nil {
		return nil, err
	}
	return b.instantiate(rootName, rootName, root, root, nil, Writable, "", 0)
}

// Field returns the key path that names one stored property of a struct root.
//
// index is the property's position in the root's field-offset vector and value
// is its type; the byte offset is read from the root's metadata at run time,
// which is the only way it can be right for a resilient struct. access says
// whether the property is a var.
//
// Use [Builder.ClassField] for a read-only class stored property with a
// compiler-verified KVC key and byte offset.
func (b *Builder) Field(root swiftruntime.Type, index int, value swiftruntime.Type, access Access) (*Path, error) {
	if b == nil {
		return nil, errors.New("swiftkeypath: nil Builder")
	}
	if b.rt == nil || b.get == 0 {
		return nil, errors.New("swiftkeypath: uninitialized Builder")
	}
	if access != ReadOnly && access != Writable {
		return nil, fmt.Errorf("swiftkeypath: invalid access %d", access)
	}
	if !root.Valid() {
		return nil, errors.New("swiftkeypath: invalid root type")
	}
	if kind := root.Kind(); kind != swiftruntime.KindStruct {
		return nil, fmt.Errorf("swiftkeypath: %s is a %v root; only a struct root's stored property is measured",
			root.Name(), kind)
	}
	offsets, err := root.FieldOffsets()
	if err != nil {
		return nil, fmt.Errorf("swiftkeypath: %w", err)
	}
	if index < 0 || index >= len(offsets) {
		return nil, fmt.Errorf("swiftkeypath: %s has %d stored properties; index %d names none",
			root.Name(), len(offsets), index)
	}
	offset := offsets[index]
	if offset > componentOffsetMax {
		return nil, fmt.Errorf("swiftkeypath: %s field %d is at offset %d; the component payload holds at most %d",
			root.Name(), index, offset, componentOffsetMax)
	}
	rootName, err := mangledName(root, "root")
	if err != nil {
		return nil, err
	}
	valueName, err := mangledName(value, "value")
	if err != nil {
		return nil, err
	}
	component := uint32(componentStructTag) | uint32(offset)
	if access == Writable {
		component |= componentMutable
	}
	return b.instantiate(rootName, valueName, root, value, []uint32{component}, access, "", 0)
}

// ClassField builds an owned, read-only KVC key path to a stored property of
// a Swift NSObject subclass on darwin/arm64. The caller must supply the exact
// compiler-verified root and value types, KVC key, and byte offset from a
// realized class. An incorrect field offset or type can corrupt memory.
// Close the result when done.
func (b *Builder) ClassField(root, value swiftruntime.Type, offset uintptr, key string) (*Path, error) {
	if b == nil || b.rt == nil || b.get == 0 {
		return nil, errors.New("swiftkeypath: uninitialized Builder")
	}
	if runtime.GOARCH != "arm64" {
		return nil, errors.New("swiftkeypath: class field requires darwin/arm64")
	}
	if !root.Valid() || root.Kind() != swiftruntime.KindClass {
		return nil, errors.New("swiftkeypath: invalid class root type")
	}
	if key == "" || strings.ContainsAny(key, "\x00.") || !utf8.ValidString(key) {
		return nil, errors.New("swiftkeypath: invalid KVC property name")
	}
	valueName, err := mangledName(value, "value")
	if err != nil {
		return nil, err
	}
	align := value.Layout().Alignment
	if offset < 8 || offset > uintptr(^uint32(0)) || align == 0 || offset%align != 0 {
		return nil, fmt.Errorf("swiftkeypath: invalid class field offset %d for %s", offset, valueName)
	}
	rootName, err := mangledName(root, "root")
	if err != nil {
		return nil, err
	}
	return b.instantiate(rootName, valueName, root, value, []uint32{componentClassIndirect, 0}, ReadOnly, key, offset)
}

// mangledName is the runtime's own spelling of a type, which is what the
// pattern carries and what the runtime resolves back to metadata. A type whose
// spelling libswiftCore will not produce cannot go in a pattern at all.
func mangledName(t swiftruntime.Type, role string) (string, error) {
	if !t.Valid() {
		return "", fmt.Errorf("swiftkeypath: invalid %s type", role)
	}
	name := t.MangledName()
	if name == "" {
		return "", fmt.Errorf("swiftkeypath: %s type %s has no runtime mangled name", role, t.Name())
	}
	return name, nil
}

// instantiate builds or reuses the pattern and asks the runtime for the object.
func (b *Builder) instantiate(rootName, valueName string, root, value swiftruntime.Type, components []uint32, access Access, kvc string, offset uintptr) (*Path, error) {
	key := rootName + "\x00" + valueName
	for _, c := range components {
		key += fmt.Sprintf("\x00%08x", c)
	}

	if kvc != "" {
		key += fmt.Sprintf("\x00%s\x00%x", kvc, offset)
	}

	patternMu.Lock()
	pat, ok := patternCache[key]
	if !ok {
		var err error
		pat, err = newPattern(rootName, valueName, components, kvc, offset)
		if err != nil {
			patternMu.Unlock()
			return nil, err
		}
		patternCache[key] = pat
	}
	patternMu.Unlock()

	res, err := swiftcall.Invoke(b.get, 0, 0, []swiftcall.Arg{swiftcall.Int(pat.base), swiftcall.Int(0)})
	if err != nil {
		return nil, fmt.Errorf("swiftkeypath: swift_getKeyPath: %w", err)
	}
	runtime.KeepAlive(pat)
	if res.R1 == 0 {
		return nil, errors.New("swiftkeypath: swift_getKeyPath returned nil")
	}
	return &Path{b: b, obj: res.R1, root: root, value: value, access: access}, nil
}

// A pattern is the record swift_getKeyPath reads, together with the Go memory
// it lives in. It is pinned and never unpinned, and patternCache holds it for
// the life of the process, which is the lifetime the runtime's in-place
// instantiation cache assumes.
type pattern struct {
	// buf is the whole backing array. base points into it, so the slice is
	// kept here to keep that interior pointer's allocation reachable.
	buf    []byte
	pinner runtime.Pinner
	// base is the address of the record's first field, which is what
	// swift_getKeyPath is given and what every displacement is measured
	// from.
	base uintptr
}

// newPattern lays out the cache word, the record and the two mangled names in
// one eight-byte-aligned backing array.
//
// Other pattern storage shares the same backing array. Mangled names in separate small allocations
// produced "Swift/UnsafeRawPointer.swift:1288: Fatal error: load from
// misaligned raw pointer" from inside the runtime, because the cache word is
// read atomically and must be eight-byte aligned.
func newPattern(rootName, valueName string, components []uint32, kvc string, offset uintptr) (*pattern, error) {
	record := patternIdentitySize + 4*len(components)

	// cache word, then the record, then each name eight-byte aligned.
	rootOff := align8(8 + record)
	valueOff := align8(rootOff + len(rootName) + 1)
	total := valueOff + len(valueName) + 1
	var kvcOff, offsetOff int
	if kvc != "" {
		kvcOff = total
		offsetOff = align8(kvcOff + len(kvc) + 1)
		total = offsetOff + 8
	}

	// Over-allocate by seven so the cache word can start at the first
	// eight-byte boundary inside the slice, and keep the whole slice
	// referenced so the interior pointer stays alive.
	raw := make([]byte, total+7)
	skew := (8 - uintptr(unsafe.Pointer(&raw[0]))%8) % 8
	buf := raw[skew:]

	p := &pattern{buf: raw}
	p.pinner.Pin(&raw[0])
	start := uintptr(unsafe.Pointer(&buf[0]))
	p.base = start + 8

	copy(buf[rootOff:], rootName)
	copy(buf[valueOff:], valueName)

	set := func(field int, target uintptr, tag uintptr) error {
		at := p.base + uintptr(field)
		delta := int64(target) - int64(at)
		if delta < -0x7fffffff || delta > 0x7fffffff {
			return fmt.Errorf("swiftkeypath: pattern field %d is %d bytes from its target, which a 32-bit displacement cannot reach", field, delta)
		}
		if tag != 0 && delta%2 != 0 {
			return fmt.Errorf("swiftkeypath: pattern field %d has an odd displacement %d, which the tag bit would corrupt", field, delta)
		}
		binary.LittleEndian.PutUint32(buf[8+field:], uint32(int32(delta))|uint32(tag))
		return nil
	}
	for _, f := range []struct {
		field  int
		target uintptr
		tag    uintptr
	}{
		{patternCacheField, start, 0},
		{patternRootField, start + uintptr(rootOff), 1},
		{patternValueField, start + uintptr(valueOff), 1},
	} {
		if err := set(f.field, f.target, f.tag); err != nil {
			// The record is not going to the runtime, so the pin
			// goes back: a Pinner collected with pins outstanding
			// panics the process at the next collection.
			p.pinner.Unpin()
			return nil, err
		}
	}
	binary.LittleEndian.PutUint32(buf[8+patternEnvField:], 0)
	binary.LittleEndian.PutUint32(buf[8+patternObjCField:], 0)
	binary.LittleEndian.PutUint32(buf[8+patternHeaderField:], bufferTrivial|uint32(len(components)*4))
	for i, c := range components {
		binary.LittleEndian.PutUint32(buf[8+patternComponent+i*4:], c)
	}
	if kvc != "" {
		copy(buf[kvcOff:], kvc)
		binary.LittleEndian.PutUint64(buf[offsetOff:], uint64(offset))
		for _, ref := range [2]struct{ field, target int }{
			{patternObjCField, kvcOff},
			{patternComponent + 4, offsetOff},
		} {
			if err := set(ref.field, start+uintptr(ref.target), 0); err != nil {
				p.pinner.Unpin()
				return nil, err
			}
		}
	}
	return p, nil
}

func align8(n int) int { return (n + 7) &^ 7 }

// A Path is one key path object the caller owns.
//
// swift_getKeyPath returns the object at +1 and also stores it in the pattern's
// cache, so a fresh Path's reference count is two and not one. The one this
// Path owns must be given back exactly once, with [Path.Close]; the cache's is
// the pattern's and is never released.
type Path struct {
	b      *Builder
	obj    uintptr
	root   swiftruntime.Type
	value  swiftruntime.Type
	access Access
}

// Object is the address of the key path instance. It is what a KeyPath
// parameter travels as: one word, a class reference.
func (p *Path) Object() uintptr {
	if p == nil {
		return 0
	}
	return p.obj
}

// Root is the type the key path is rooted in.
func (p *Path) Root() swiftruntime.Type {
	if p == nil {
		return swiftruntime.Type{}
	}
	return p.root
}

// Value is the type the key path names.
func (p *Path) Value() swiftruntime.Type {
	if p == nil {
		return swiftruntime.Type{}
	}
	return p.value
}

// Access reports whether the path may be written through.
func (p *Path) Access() Access {
	if p == nil {
		return ReadOnly
	}
	return p.access
}

// Words returns the first n words of the instantiated KeyPath heap object for
// low-level inspection. Word 0 is the class isa, word 1 is the reference count
// word, word 3 is the instantiated buffer header, and word 4 onward hold the
// component descriptors. Requests exceeding the object's allocated word count
// return an error.
func (p *Path) Words(n int) ([]uintptr, error) {
	if err := p.check(); err != nil {
		return nil, err
	}
	if n < 0 {
		return nil, fmt.Errorf("swiftkeypath: %d words", n)
	}
	// Word 3 holds the instantiated buffer header, whose low 24 bits give the
	// component byte length. Bound n to the object's allocated words (at least
	// 5, covering header + first component word) so oversized requests cannot
	// read past the Swift heap allocation.
	header := *(*uintptr)(rawPointer(p.obj + 3*8))
	bufBytes := header & 0x00ffffff
	maxWords := 4 + int((bufBytes+7)/8)
	if maxWords < 5 {
		maxWords = 5
	}
	if n > maxWords {
		return nil, fmt.Errorf("swiftkeypath: %d words exceeds key path object size %d", n, maxWords)
	}
	out := make([]uintptr, n)
	for i := range out {
		out[i] = *(*uintptr)(rawPointer(p.obj + uintptr(i)*8))
	}
	return out, nil
}

// rawPointer converts an ABI pointer word to an unsafe.Pointer without pointer
// arithmetic from nil, which -race's checkptr rejects for Go heap addresses.
func rawPointer(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}

func (p *Path) check() error {
	if p == nil || p.b == nil || p.b.rt == nil || p.obj == 0 {
		return errors.New("swiftkeypath: closed or zero key path")
	}
	return nil
}

// Get reads the value the key path names out of the root at root, into a new
// buffer of the value's type which the caller owns and must destroy.
//
// The result arrives at +1. For a class-valued key path that is the whole of
// the ownership question: dropping the buffer without running the destroy
// witness leaks a reference, and the read answers correctly either way.
//
// root must point at an initialized value of the path's root type, pinned and
// kept alive by the caller for the duration of the call.
func (p *Path) Get(root unsafe.Pointer) (*swiftruntime.ManagedValue, error) {
	if err := p.check(); err != nil {
		return nil, err
	}
	if root == nil {
		return nil, errors.New("swiftkeypath: nil root")
	}
	mv, err := swiftruntime.NewManagedValue(p.value)
	if err != nil {
		return nil, fmt.Errorf("swiftkeypath: allocate value of %s: %w", p.value.Name(), err)
	}
	_, err = swiftcall.Invoke(p.b.getAt, 0, uintptr(mv.Pointer()), []swiftcall.Arg{
		swiftcall.Int(uintptr(root)),
		swiftcall.Int(p.obj),
	})
	if err != nil {
		mv.Discard()
		return nil, fmt.Errorf("swiftkeypath: swift_getAtKeyPath: %w", err)
	}
	runtime.KeepAlive(p)
	mv.SetInitialized()
	return mv, nil
}

// Set writes value through the key path into the root at root, consuming value.
//
// The setter is __owned: it takes the caller's +1 and releases whatever the
// property held. value is therefore discarded rather than destroyed here — its
// buffer goes back but its destroy witness does not run, because the value has
// moved into the root. A caller that destroyed it too would over-release.
//
// A read-only path is refused. The runtime does not check the component's
// mutable flag against the entry point: the instantiated component's setter is
// null and the call jumps to zero, which is a crash rather than a wrong answer,
// so the check belongs here.
func (p *Path) Set(root unsafe.Pointer, value *swiftruntime.ManagedValue) error {
	if err := p.check(); err != nil {
		return err
	}
	if p.access != Writable {
		return fmt.Errorf("swiftkeypath: key path over %s is %v; its component carries no setter",
			p.root.Name(), p.access)
	}
	if root == nil {
		return errors.New("swiftkeypath: nil root")
	}
	if value == nil || value.Pointer() == nil || !value.Initialized() {
		return errors.New("swiftkeypath: no value to set")
	}
	if got, want := value.Type().Pointer(), p.value.Pointer(); got != want {
		return fmt.Errorf("swiftkeypath: value is a %s, not the key path's %s",
			value.Type().Name(), p.value.Name())
	}
	_, err := swiftcall.Invoke(p.b.setAt, 0, 0, []swiftcall.Arg{
		swiftcall.Int(uintptr(root)),
		swiftcall.Int(p.obj),
		swiftcall.Int(uintptr(value.Pointer())),
	})
	if err != nil {
		return fmt.Errorf("swiftkeypath: swift_setAtWritableKeyPath: %w", err)
	}
	runtime.KeepAlive(p)
	value.Discard()
	return nil
}

// RetainCount returns the key path object's strong reference count via
// swift_retainCount.
//
// Because every pattern constructed by this package has no captured arguments,
// swift_getKeyPath caches the instantiated object inside the permanent pattern
// record, giving a baseline count of 1. A freshly returned [Path] therefore
// starts at 2 and returns to 1 after [Path.Close]; callers checking reference
// balance should compare deltas across a scope rather than expecting zero.
func (p *Path) RetainCount() (int, error) {
	if err := p.check(); err != nil {
		return 0, err
	}
	res, err := swiftcall.Invoke(p.b.count, 0, 0, []swiftcall.Arg{swiftcall.Int(p.obj)})
	if err != nil {
		return 0, fmt.Errorf("swiftkeypath: swift_retainCount: %w", err)
	}
	runtime.KeepAlive(p)
	return int(res.R1), nil
}

// Retain increments the key path object's strong reference count via
// swift_retain. [Path.Close] releases only the single reference owned by p;
// callers that call Retain are responsible for releasing the extra reference
// (for example via [swiftruntime.Runtime.Release] on [Path.Object]).
func (p *Path) Retain() error {
	if err := p.check(); err != nil {
		return err
	}
	_, err := swiftcall.Invoke(p.b.retain, 0, 0, []swiftcall.Arg{swiftcall.Int(p.obj)})
	if err != nil {
		return fmt.Errorf("swiftkeypath: swift_retain: %w", err)
	}
	runtime.KeepAlive(p)
	return nil
}

// Close gives back the one reference this Path owns. It must be called exactly
// once, and is a no-op for a Path already closed.
//
// It does not destroy the object. The pattern's cache still names it, which is
// why this is a release and not a destroy: a key path is a class instance and
// its lifetime is the runtime's arithmetic, not this package's.
func (p *Path) Close() error {
	if p == nil || p.b == nil || p.obj == 0 {
		return nil
	}
	obj := p.obj
	p.obj = 0
	if p.b.release == 0 {
		return errors.New("swiftkeypath: swift_release is not resolved")
	}
	if _, err := swiftcall.Invoke(p.b.release, 0, 0, []swiftcall.Arg{swiftcall.Int(obj)}); err != nil {
		return fmt.Errorf("swiftkeypath: swift_release: %w", err)
	}
	return nil
}
