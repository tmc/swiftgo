//go:build darwin && arm64

package swiftarray

import (
	"errors"
	"fmt"
	"iter"
	"runtime"
	"strings"
	"sync/atomic"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

// A Builder builds Swift Arrays of one element type and adopts ones Swift
// returned. The zero value is not usable; call [NewBuilder] or
// [NewBuilderWithRuntime], or [NewBuilderWithElement].
//
// A Builder is safe for concurrent use.
type Builder struct {
	alloc   *Allocator
	elem    swiftruntime.Type
	array   swiftruntime.Type
	stride  uintptr
	ownedRT atomic.Pointer[swiftruntime.Runtime]
}

// NewBuilder resolves the element type and Array<Element> from the runtime and
// returns a Builder for that element type. elementMangled is the runtime
// mangled name of the element: "Si" for Swift.Int, "Sd" for Swift.Double, and
// the length-prefixed module-and-name form for a module type.
//
// The Array's own mangled name is "Say" + element + "G", the bound generic form
// of the standard library's Array. It is written here rather than taken from
// the caller so that the two types cannot disagree: an Array metadata whose
// argument is not the element type would release each element with the wrong
// witness.
//
// Call [Builder.Close] when the Builder and all Values it produced are no
// longer needed to release the Swift runtime handle opened by NewBuilder, or
// use [NewBuilderWithRuntime] to share an existing runtime.
func NewBuilder(elementMangled string) (*Builder, error) {
	if elementMangled == "" {
		return nil, errors.New("swiftarray: empty element mangled name")
	}
	rt, err := swiftruntime.Open()
	if err != nil {
		return nil, fmt.Errorf("swiftarray: open Swift runtime: %w", err)
	}
	b, err := NewBuilderWithRuntime(rt, elementMangled)
	if err != nil {
		_ = rt.Close()
		return nil, err
	}
	b.ownedRT.Store(rt)
	return b, nil
}

// NewBuilderWithRuntime resolves the element type and Array<Element> using rt
// and returns a Builder for that element type without opening a new runtime
// handle. The caller retains ownership of rt; calling [Builder.Close] on a
// Builder created with NewBuilderWithRuntime does not close rt.
func NewBuilderWithRuntime(rt *swiftruntime.Runtime, elementMangled string) (*Builder, error) {
	if rt == nil {
		return nil, errors.New("swiftarray: nil runtime")
	}
	if elementMangled == "" {
		return nil, errors.New("swiftarray: empty element mangled name")
	}
	elem, err := rt.TypeByMangledName(elementMangled)
	if err != nil {
		return nil, fmt.Errorf("swiftarray: element metadata %s: %w", elementMangled, err)
	}
	normalized := normalizeElementMangled(elementMangled)
	arrayMangled := "Say" + normalized + "G"
	array, err := rt.TypeByMangledName(arrayMangled)
	if err != nil {
		return nil, fmt.Errorf("swiftarray: array metadata %s: %w", arrayMangled, err)
	}
	return newBuilder(elem, array)
}

// NewBuilderWithElement builds arrays from element metadata obtained directly
// from Swift, including types with no resolvable mangled name. The caller must
// keep rt and the image providing element metadata loaded until the Builder
// and all of its Values are no longer used.
func NewBuilderWithElement(rt *swiftruntime.Runtime, elem swiftruntime.Type) (*Builder, error) {
	if rt == nil || !elem.Valid() {
		return nil, errors.New("swiftarray: missing runtime or element metadata")
	}
	accessor, err := rt.Symbol("$sSaMa")
	if err != nil {
		return nil, fmt.Errorf("swiftarray: resolve Array metadata accessor: %w", err)
	}
	array, err := rt.InstantiateGeneric(accessor, elem.Pointer())
	if err != nil {
		return nil, fmt.Errorf("swiftarray: instantiate Array metadata: %w", err)
	}
	return newBuilder(elem, array)
}

func newBuilder(elem, array swiftruntime.Type) (*Builder, error) {
	alloc, err := NewAllocator()
	if err != nil {
		return nil, err
	}
	// The stride is read from the element's value witness table rather than
	// assumed to be the width of the Go type that stands for it: Float is
	// four bytes and Int is eight, and a buffer laid out at the wrong stride
	// is read by Swift as different elements, not as an error.
	stride := elem.Layout().Stride
	if stride == 0 {
		return nil, errors.New("swiftarray: element has a zero stride")
	}
	return &Builder{alloc: alloc, elem: elem, array: array, stride: stride}, nil
}

// Close releases the Swift runtime handle opened by [NewBuilder]. If b was
// created with [NewBuilderWithRuntime], Close is a no-op and leaves the
// caller's runtime open. Close is idempotent and safe to call on a nil Builder.
func (b *Builder) Close() error {
	if b == nil {
		return nil
	}
	rt := b.ownedRT.Swap(nil)
	if rt == nil {
		return nil
	}
	return rt.Close()
}

// MangledName returns the Swift Array type identity resolved by this Builder.
func (b *Builder) MangledName() string {
	if b == nil {
		return ""
	}
	return b.array.MangledName()
}

// Stride is the byte distance between consecutive elements, read from the
// element type's value witness table. It returns 0 for a nil Builder.
func (b *Builder) Stride() uintptr {
	if b == nil {
		return 0
	}
	return b.stride
}

// Build allocates an Array of count elements and calls fill with a pointer to
// the first one, which fill must initialize all count of: the storage comes
// back uninitialized, and the Array's destroy runs over every element.
//
// The Array is at +1 and the caller owns it; release it with [Value.Close].
//
// A count of zero returns the standard library's shared empty-array singleton.
// fill is not called for it, because the pointer that comes back with the
// singleton addresses storage with no element in it. A non-zero count requires
// a non-nil fill callback.
func (b *Builder) Build(count int, fill func(elements unsafe.Pointer)) (*Value, error) {
	if b == nil || b.alloc == nil {
		return nil, errors.New("swiftarray: nil Builder")
	}
	if count < 0 {
		return nil, errors.New("swiftarray: negative count")
	}
	if count > 0 && fill == nil {
		return nil, errors.New("swiftarray: nil fill function for non-empty Array")
	}
	word, elements, err := b.alloc.Allocate(b.elem, count)
	if err != nil {
		return nil, err
	}
	if count > 0 {
		fill(elements)
	}
	return b.Wrap(word), nil
}

// BuildObjCObjects copies borrowed Objective-C object handles into an owned
// Swift Array. The Builder must be for a single-word Objective-C protocol
// existential. Each handle must be live for the call and conform to that
// protocol. A nil slice builds an empty Array. A zero handle is an error.
// Release the returned Array with [Value.Close].
func (b *Builder) BuildObjCObjects(handles []uintptr) (*Value, error) {
	if b == nil || b.alloc == nil || !b.elem.Valid() || !b.array.Valid() {
		return nil, errors.New("swiftarray: uninitialized Builder")
	}
	if !isWordObjectExistential(b.elem) {
		return nil, errors.New("swiftarray: expected a single-word object existential")
	}
	for i, handle := range handles {
		if handle == 0 {
			return nil, fmt.Errorf("swiftarray: nil object at index %d", i)
		}
	}
	return b.buildObjectWords(handles, 0)
}

// BuildOptionalObjCObjects copies borrowed Objective-C object handles into
// an owned Swift Array. The Builder must be for Optional of a single-word
// Objective-C protocol existential. Each nonzero handle must be live for the
// call and conform to that protocol. A zero handle represents Optional.none.
// A nil slice builds an empty Array. Release the result with [Value.Close].
func (b *Builder) BuildOptionalObjCObjects(handles []uintptr) (*Value, error) {
	if b == nil || b.alloc == nil || !b.elem.Valid() || !b.array.Valid() {
		return nil, errors.New("swiftarray: uninitialized Builder")
	}
	payload := b.elem.OptionalPayload()
	const wordSize = unsafe.Sizeof(uintptr(0))
	layout := b.elem.Layout()
	if !isWordObjectExistential(payload) || payload.Layout().ExtraInhabitants == 0 ||
		layout.Size != wordSize || layout.Stride != wordSize {
		return nil, errors.New("swiftarray: expected an optional single-word object existential")
	}
	// With a spare inhabitant and no extra tag storage, .some is the
	// object word itself. Ask the payload witness to encode .none.
	var none uintptr
	var pin runtime.Pinner
	pin.Pin(&none)
	defer pin.Unpin()
	if err := payload.StoreSinglePayloadTag(unsafe.Pointer(&none), 1, 1); err != nil {
		return nil, fmt.Errorf("swiftarray: encode nil object: %w", err)
	}
	if none != 0 {
		for i, handle := range handles {
			if handle == none {
				return nil, fmt.Errorf("swiftarray: object handle at index %d collides with Optional.none tag", i)
			}
		}
	}
	return b.buildObjectWords(handles, none)
}

// TargetExistentialTypeMetadata.Flags constants from
// include/swift/ABI/MetadataValues.h:
//
//	bits 0..23:  NumWitnessTables
//	bits 24..29: SpecialProtocol (0 = None, 1 = Error)
//	bit 31:      ClassConstraint (0 = Class, 1 = Any)
const (
	existentialNumWitnessTablesMask = 0x00ffffff
	existentialSpecialProtocolShift = 24
	existentialSpecialProtocolMask  = 0x3f
	existentialClassConstraintShift = 31
)

func normalizeElementMangled(mangled string) string {
	name := mangled
	name = strings.TrimPrefix(name, "_")
	name = strings.TrimPrefix(name, "$s")
	switch {
	case strings.HasSuffix(name, "Ma"):
		name = strings.TrimSuffix(name, "Ma")
	case strings.HasSuffix(name, "N"):
		name = strings.TrimSuffix(name, "N")
	}
	return name
}

func isWordObjectExistential(typ swiftruntime.Type) bool {
	if !typ.Valid() {
		return false
	}
	const wordSize = unsafe.Sizeof(uintptr(0))
	layout := typ.Layout()
	if typ.Kind() != swiftruntime.KindExistential ||
		layout.Size != wordSize || layout.Stride != wordSize || layout.Trivial {
		return false
	}
	words := (*[2]uintptr)(rawPointer(typ.Pointer()))
	flags := uint32(words[1])
	numWitnessTables := flags & existentialNumWitnessTablesMask
	specialProtocol := (flags >> existentialSpecialProtocolShift) & existentialSpecialProtocolMask
	classConstraint := (flags >> existentialClassConstraintShift) & 1
	return numWitnessTables == 0 && specialProtocol == 0 && classConstraint == 0
}

func (b *Builder) buildObjectWords(handles []uintptr, none uintptr) (*Value, error) {
	vwt, ok := b.elem.VWT()
	if !ok || vwt.InitializeWithCopy == 0 || vwt.Destroy == 0 {
		return nil, errors.New("swiftarray: missing object value witnesses")
	}
	if len(handles) == 0 {
		return b.Build(0, nil)
	}
	const wordSize = unsafe.Sizeof(uintptr(0))
	word, elements, err := b.alloc.Allocate(b.elem, len(handles))
	if err != nil {
		return nil, err
	}
	// Copy through the element witness so the Array acquires one
	// reference per slot, including repeated handles.
	var source uintptr
	var pin runtime.Pinner
	pin.Pin(&source)
	defer pin.Unpin()
	for i, handle := range handles {
		source = handle
		if handle == 0 {
			source = none
		}
		dst := ElementPointer(elements, i, wordSize)
		args := [7]uintptr{uintptr(dst), uintptr(unsafe.Pointer(&source)), b.elem.Pointer()}
		if _, _, _, _, callErr := swiftcall.Call(vwt.InitializeWithCopy, 0, &args, 3); callErr != nil {
			return nil, errors.Join(fmt.Errorf("swiftarray: copy object at index %d: %w", i, callErr), b.releasePrefix(word, i))
		}
	}
	runtime.KeepAlive(&source)
	return b.Wrap(word), nil
}

// Wrap adopts an Array word, taking over one reference: the word Swift returned
// at +1, or one [Builder.Build] produced. It does not retain.
//
// The word must be an Array of this Builder's element type. Nothing here can
// check that, and the release Wrap arranges runs the wrong witness over every
// element if it is not. Wrap returns nil if b is nil or word is zero.
func (b *Builder) Wrap(word uintptr) *Value {
	if b == nil || word == 0 {
		return nil
	}
	return &Value{word: word, typ: b.array, stride: b.stride}
}

// A Value is a Swift Array: the single word that travels in a register, paired
// with the Array metadata that releases it and the element stride that walks
// it. The zero Value is not usable; obtain one from [Builder.Build] or
// [Builder.Wrap], and release it with [Value.Close].
//
// The word is the only thing Swift passes. There is no separate count register:
// the count lives in the buffer the word addresses, at the offset [Header]
// records.
type Value struct {
	word   uintptr
	typ    swiftruntime.Type
	stride uintptr
}

// MangledName returns the array's Swift type identity, for example "SaySiG"
// for Array<Int>. It returns an empty string after Close.
func (v *Value) MangledName() string {
	if v == nil || v.word == 0 {
		return ""
	}
	return v.typ.MangledName()
}

// Word is the single word an Array occupies in a register, or 0 if v is nil or
// closed.
func (v *Value) Word() uintptr {
	if v == nil {
		return 0
	}
	return v.word
}

// Header reads the buffer header. The Array must not have been closed.
func (v *Value) Header() (Header, error) {
	if v == nil || v.word == 0 {
		return Header{}, errors.New("swiftarray: released or zero Array")
	}
	return ReadHeader(rawPointer(v.word))
}

// Len returns the element count of the Array, or 0 if v is nil, zero, closed,
// or backed by non-native bridged storage. Use [Value.Header] to distinguish a
// zero, closed, or bridged Array from an empty native one.
func (v *Value) Len() int {
	if v == nil || v.word == 0 {
		return 0
	}
	h, err := v.Header()
	if err != nil || h.Count < 0 {
		return 0
	}
	return h.Count
}

// Element returns a pointer to element i. It is valid until the Array is
// closed.
func (v *Value) Element(i int) (unsafe.Pointer, error) {
	h, err := v.Header()
	if err != nil {
		return nil, err
	}
	if i < 0 || i >= h.Count {
		return nil, fmt.Errorf("swiftarray: element %d out of range [0, %d)", i, h.Count)
	}
	data := unsafe.Add(rawPointer(v.word), unsafe.Sizeof(Header{}))
	p := ElementPointer(data, i, v.stride)
	if p == nil {
		return nil, fmt.Errorf("swiftarray: element %d offset overflow", i)
	}
	return p, nil
}

// All returns an iterator over the elements of the Array, yielding each index
// and a pointer to its element in order. Yielded pointers are valid until the
// Array is closed.
//
// All yields nothing for a nil, zero, closed, empty, or non-native bridged
// Array and stops immediately when the caller breaks out of the loop. As with
// [Value.Element], callers must not write through yielded pointers if the Array
// buffer may be shared.
func (v *Value) All() iter.Seq2[int, unsafe.Pointer] {
	return func(yield func(int, unsafe.Pointer) bool) {
		if v == nil || v.word == 0 {
			return
		}
		h, err := v.Header()
		if err != nil || h.Count <= 0 {
			return
		}
		buf := rawPointer(v.word)
		data := unsafe.Add(buf, unsafe.Sizeof(Header{}))
		stride := v.stride
		for i := range h.Count {
			if !yield(i, ElementPointer(data, i, stride)) {
				return
			}
		}
	}
}

// Each returns an iterator that decodes each element of the Array with decode
// and yields each decoded value and error in order.
//
// Each yields nothing for a nil, zero, closed, or empty Array. It stops
// immediately when the caller breaks out of the loop or when decode returns a
// non-nil error (yielding the zero value and that error once).
func (v *Value) Each[T any](decode func(unsafe.Pointer) (T, error)) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		var zero T
		for _, ptr := range v.All() {
			if decode == nil {
				yield(zero, errors.New("swiftarray: nil decode callback"))
				return
			}
			val, err := decode(ptr)
			if err != nil {
				yield(zero, err)
				return
			}
			if !yield(val, nil) {
				return
			}
		}
	}
}

// Copy returns a second owned reference to the same Array, by running
// Array<Element>'s copy witness over the word. Both Values must be closed.
//
// The copy shares the buffer: the word is the same and no element is
// duplicated. That is what copy-on-write means at this boundary — a copy is a
// retain, and the buffer is only duplicated when something mutates it while
// more than one reference is alive. Consequently the elements of a Value that
// has been copied, or that Swift still holds, must not be written through
// [Value.Element]: Swift's value semantics assume nothing writes a shared
// buffer behind its back.
func (v *Value) Copy() (*Value, error) {
	if v == nil || v.word == 0 {
		return nil, errors.New("swiftarray: released or zero Array")
	}
	if !v.typ.Valid() {
		return nil, errors.New("swiftarray: Array metadata is not resolved")
	}
	src := v.word
	var dst uintptr
	var pinner runtime.Pinner
	pinner.Pin(&src)
	pinner.Pin(&dst)
	defer pinner.Unpin()
	if err := v.typ.Copy(unsafe.Pointer(&dst), unsafe.Pointer(&src)); err != nil {
		return nil, err
	}
	runtime.KeepAlive(&src)
	return &Value{word: dst, typ: v.typ, stride: v.stride}, nil
}

// Take moves the reference out of v into the returned Value, leaving v
// closed: it runs the take witness, which copies the word without retaining.
// The returned Value owes the one close v owed.
//
// It is the operation a binding performs when it hands an Array it owns to
// something that will own it, and the reason it is not a plain assignment is
// that v must stop naming the buffer: closing both would be a double free.
func (v *Value) Take() (*Value, error) {
	if v == nil || v.word == 0 {
		return nil, errors.New("swiftarray: released or zero Array")
	}
	if !v.typ.Valid() {
		return nil, errors.New("swiftarray: Array metadata is not resolved")
	}
	src := v.word
	var dst uintptr
	var pinner runtime.Pinner
	pinner.Pin(&src)
	pinner.Pin(&dst)
	defer pinner.Unpin()
	if err := v.typ.Take(unsafe.Pointer(&dst), unsafe.Pointer(&src)); err != nil {
		return nil, err
	}
	moved := &Value{word: dst, typ: v.typ, stride: v.stride}
	v.word = 0
	return moved, nil
}

// Close gives up the one reference this Value holds. An Array obtained from
// [Builder.Build], or one Swift returned at +1, must be closed to release its
// buffer. Close is idempotent: calling it on a nil, zero, or already-closed
// Value is a no-op and returns nil.
//
// The release runs Array<Element>'s own destroy witness over the word rather
// than releasing the word as an object reference. The word is a bridge object:
// a Swift caller retains it with swift_bridgeObjectRetain, not swift_retain,
// and the witness is what knows the difference. The witness also releases every
// element, which a bare release of the buffer would not.
//
// Closing the empty-array singleton is allowed and frees nothing: the
// singleton is immortal, and its refcount does not move.
func (v *Value) Close() error {
	if v == nil || v.word == 0 {
		return nil
	}
	if !v.typ.Valid() {
		return errors.New("swiftarray: Array metadata is not resolved")
	}
	word := v.word
	var pinner runtime.Pinner
	pinner.Pin(&word)
	defer pinner.Unpin()
	err := v.typ.Destroy(unsafe.Pointer(&word))
	runtime.KeepAlive(&word)
	v.word = 0
	return err
}
