//go:build darwin && arm64

package swifthashed

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"sync"
	"unsafe"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftarray"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
	"github.com/tmc/swiftgo/swiftstring"
)

// Standard-library entry points used to construct and type hashed collections.
//
// Dictionary.init(dictionaryLiteral:) takes Array<(Key, Value)> in x0, Key
// metadata in x1, Value metadata in x2, and the Key: Hashable witness table in
// x3, returning the Dictionary word in x0. Set.init(arrayLiteral:) takes
// Array<Element> in x0, Element metadata in x1, and the Element: Hashable
// witness table in x2. Both consume the input array at +1.
//
// Metadata accessors ($sSaMa, $sSDMa, $sShMa, swift_getTupleTypeMetadata2)
// instantiate generic Array, Dictionary, Set, and 2-tuple metadata directly
// from Type metadata pointers and Hashable witness tables, so construction
// works for arbitrary resilient and non-builtin Swift types without building
// mangled-name strings.
const (
	dictionaryLiteralSym = "$sSD17dictionaryLiteralSDyxq_Gx_q_td_tcfC"
	setArrayLiteralSym   = "$sSh12arrayLiteralShyxGxd_tcfC"
	setCountSym          = "$sSh5countSivg"
	hashableProtocolSym  = "$sSHMp"
	arrayMetaSym         = "$sSaMa"
	dictionaryMetaSym    = "$sSDMa"
	setMetaSym           = "$sShMa"
	tuple2MetaSym        = "swift_getTupleTypeMetadata2"
)

// corePath is the Swift runtime's install name. No such file exists on disk on
// current macOS; dyld resolves it out of the shared cache.
const corePath = "/usr/lib/swift/libswiftCore.dylib"

var stdlib struct {
	once       sync.Once
	err        error
	dictInit   uintptr
	setInit    uintptr
	setCount   uintptr
	arrayMeta  uintptr
	dictMeta   uintptr
	setMeta    uintptr
	tuple2Meta uintptr
	hashable   swiftruntime.Protocol
	rt         *swiftruntime.Runtime
	alloc      *swiftarray.Allocator
}

// loadStdlib resolves the entry points once. The handle, the runtime, and the
// allocator are deliberately never closed: resolved symbols and metadata stay
// valid only while the image is mapped, and all three outlive any call.
func loadStdlib() error {
	stdlib.once.Do(func() {
		handle, err := dl.Dlopen(corePath, dl.RTLD_NOW|dl.RTLD_GLOBAL)
		if err != nil {
			stdlib.err = fmt.Errorf("swifthashed: load Swift runtime: %w", err)
			return
		}
		resolve := func(dst *uintptr, sym, label string) bool {
			p, err := dl.Dlsym(handle, sym)
			if err != nil {
				stdlib.err = fmt.Errorf("swifthashed: %s (%s) not exported by this runtime: %w", label, sym, err)
				return false
			}
			*dst = p
			return true
		}
		if !resolve(&stdlib.dictInit, dictionaryLiteralSym, "Dictionary.init(dictionaryLiteral:)") ||
			!resolve(&stdlib.setInit, setArrayLiteralSym, "Set.init(arrayLiteral:)") ||
			!resolve(&stdlib.setCount, setCountSym, "Set.count") ||
			!resolve(&stdlib.arrayMeta, arrayMetaSym, "Array metadata accessor") ||
			!resolve(&stdlib.dictMeta, dictionaryMetaSym, "Dictionary metadata accessor") ||
			!resolve(&stdlib.setMeta, setMetaSym, "Set metadata accessor") ||
			!resolve(&stdlib.tuple2Meta, tuple2MetaSym, "tuple metadata accessor") {
			return
		}
		rt, err := swiftruntime.Open()
		if err != nil {
			stdlib.err = fmt.Errorf("swifthashed: open Swift runtime: %w", err)
			return
		}
		stdlib.rt = rt
		if stdlib.hashable, err = rt.ProtocolBySymbol(hashableProtocolSym); err != nil {
			stdlib.err = fmt.Errorf("swifthashed: Swift.Hashable descriptor: %w", err)
			return
		}
		if stdlib.alloc, err = swiftarray.NewAllocator(); err != nil {
			stdlib.err = fmt.Errorf("swifthashed: array allocator: %w", err)
			return
		}
	})
	return stdlib.err
}

// swiftType is the release path for a Value: the collection's own metadata.
type swiftType struct{ typ swiftruntime.Type }

func (t swiftType) destroy(word *uintptr) error {
	var pinner runtime.Pinner
	pinner.Pin(word)
	defer pinner.Unpin()
	err := t.typ.Destroy(unsafe.Pointer(word))
	runtime.KeepAlive(word)
	return err
}

// HashableWitness returns the Swift.Hashable protocol witness table for t from
// the currently loaded images, or an error if t does not conform to Hashable.
func HashableWitness(t swiftruntime.Type) (uintptr, error) {
	if !t.Valid() {
		return 0, errors.New("swifthashed: invalid type")
	}
	if err := loadStdlib(); err != nil {
		return 0, err
	}
	witness, ok := t.Conformance(stdlib.hashable)
	if !ok || witness == 0 {
		return 0, fmt.Errorf("swifthashed: %s does not conform to Swift.Hashable in the loaded images", t.Name())
	}
	return witness, nil
}

// DictionaryBuilder constructs Swift Dictionary<Key, Value> values for one
// concrete (Key, Value) pair and adopts Dictionary words returned by Swift.
// The zero value is not usable; call [NewDictionaryBuilder].
//
// A DictionaryBuilder holds no mutable state and is safe for concurrent use.
type DictionaryBuilder struct {
	keyType    swiftruntime.Type
	valType    swiftruntime.Type
	pairType   swiftruntime.Type
	arrayType  swiftruntime.Type
	dictType   swiftruntime.Type
	keyWitness uintptr
	pairStride uintptr
	valOffset  uintptr
	desc       string

	keySetOnce  sync.Once
	keySetErr   error
	keyArrType  swiftruntime.Type
	keySetType  swiftruntime.Type
	keyStride   uintptr
}

// NewDictionaryBuilder resolves the (Key, Value) tuple, Array<(Key, Value)>,
// and Dictionary<Key, Value> metadata for keyType, valType, and
// keyHashableWitness.
//
// keyType and valType must be valid Swift type metadata and keyHashableWitness
// must be a non-zero Swift.Hashable witness table for keyType (for example from
// [HashableWitness] or [swiftruntime.Type.Conformance]).
func NewDictionaryBuilder(keyType, valType swiftruntime.Type, keyHashableWitness uintptr) (*DictionaryBuilder, error) {
	if !keyType.Valid() {
		return nil, errors.New("swifthashed: invalid Dictionary key type")
	}
	if !valType.Valid() {
		return nil, errors.New("swifthashed: invalid Dictionary value type")
	}
	if keyHashableWitness == 0 {
		return nil, fmt.Errorf("swifthashed: nil Hashable witness table for Dictionary key %s", keyType.Name())
	}
	if err := loadStdlib(); err != nil {
		return nil, err
	}

	pairType, valOffset, err := tuple2Metadata(keyType, valType)
	if err != nil {
		return nil, err
	}
	arrayType, err := arrayMetadata(pairType)
	if err != nil {
		return nil, fmt.Errorf("swifthashed: Array<(%s, %s)> metadata: %w", keyType.Name(), valType.Name(), err)
	}
	dictType, err := dictionaryMetadata(keyType, valType, keyHashableWitness)
	if err != nil {
		return nil, fmt.Errorf("swifthashed: [%s : %s] metadata: %w", keyType.Name(), valType.Name(), err)
	}

	return &DictionaryBuilder{
		keyType:    keyType,
		valType:    valType,
		pairType:   pairType,
		arrayType:  arrayType,
		dictType:   dictType,
		keyWitness: keyHashableWitness,
		pairStride: pairType.Layout().Stride,
		valOffset:  valOffset,
		desc:       fmt.Sprintf("[%s : %s]", keyType.Name(), valType.Name()),
	}, nil
}

// Type returns the Dictionary<Key, Value> metadata resolved by this builder.
func (b *DictionaryBuilder) Type() swiftruntime.Type {
	if b == nil {
		return swiftruntime.Type{}
	}
	return b.dictType
}

// KeyType returns the Dictionary's key metadata.
func (b *DictionaryBuilder) KeyType() swiftruntime.Type {
	if b == nil {
		return swiftruntime.Type{}
	}
	return b.keyType
}

// ValueType returns the Dictionary's value metadata.
func (b *DictionaryBuilder) ValueType() swiftruntime.Type {
	if b == nil {
		return swiftruntime.Type{}
	}
	return b.valType
}

// Wrap adopts a Dictionary word Swift returned at +1. The caller must release
// it once with [Value.Close]. Wrap returns a zero Value if b is nil,
// uninitialized, or word is zero.
func (b *DictionaryBuilder) Wrap(word uintptr) Value {
	if b == nil || !b.dictType.Valid() || word == 0 {
		return Value{}
	}
	return Value{word: word, typ: swiftType{b.dictType}, desc: b.desc}
}

// Build constructs a Dictionary with count entries by invoking fill for each
// entry i in [0, count) with uninitialized storage pointers keyDst and valDst.
//
// fill must initialize both slots at +1 (for example via KeyType().Copy and
// ValueType().Copy). If fill returns a non-nil error, it must leave both
// keyDst and valDst uninitialized; Build destroys entries [0, i) and releases
// the staging array before returning the error.
//
// Duplicate keys are rejected before invoking Dictionary.init(dictionaryLiteral:),
// which would otherwise trap the process, and all staged entries are destroyed
// cleanly on refusal.
func (b *DictionaryBuilder) Build(count int, fill func(i int, keyDst, valDst unsafe.Pointer) error) (Value, error) {
	return b.build(count, fill, true)
}

func (b *DictionaryBuilder) build(count int, fill func(i int, keyDst, valDst unsafe.Pointer) error, verifyUnique bool) (Value, error) {
	if b == nil || !b.dictType.Valid() {
		return Value{}, errors.New("swifthashed: nil DictionaryBuilder")
	}
	if count < 0 {
		return Value{}, fmt.Errorf("swifthashed: negative Dictionary count %d", count)
	}
	if count > 0 && fill == nil {
		return Value{}, errors.New("swifthashed: nil fill function for non-empty Dictionary")
	}

	array, elems, err := stdlib.alloc.Allocate(b.pairType, count)
	if err != nil {
		return Value{}, fmt.Errorf("swifthashed: allocate pair array: %w", err)
	}
	for i := range count {
		slot := unsafe.Add(elems, uintptr(i)*b.pairStride)
		if err := fill(i, slot, unsafe.Add(slot, b.valOffset)); err != nil {
			destroyPartialArray(b.arrayType, array, i)
			return Value{}, err
		}
	}

	if verifyUnique && count > 1 {
		dup, err := b.hasDuplicateKeys(elems, count)
		if err != nil {
			destroyPartialArray(b.arrayType, array, count)
			return Value{}, err
		}
		if dup {
			destroyPartialArray(b.arrayType, array, count)
			return Value{}, errors.New("swifthashed: duplicate Dictionary key; the Dictionary literal initializer traps on that")
		}
	}

	args := [7]uintptr{array, b.keyType.Pointer(), b.valType.Pointer(), b.keyWitness}
	word, _, _, _, err := swiftcall.Call(stdlib.dictInit, 0, &args, 4)
	if err != nil {
		destroyPartialArray(b.arrayType, array, count)
		return Value{}, fmt.Errorf("swifthashed: call Dictionary.init(dictionaryLiteral:): %w", err)
	}
	if word == 0 {
		return Value{}, errors.New("swifthashed: Dictionary.init(dictionaryLiteral:) returned nil")
	}
	return b.Wrap(word), nil
}

// hasDuplicateKeys checks whether the count keys laid out at stride b.pairStride
// starting at pairElems contain any duplicates under Swift's Key: Hashable
// equality (including Unicode canonical equivalence for Swift.String) by
// building and immediately destroying a temporary Set<Key>.
func (b *DictionaryBuilder) hasDuplicateKeys(pairElems unsafe.Pointer, count int) (bool, error) {
	b.keySetOnce.Do(func() {
		b.keyArrType, b.keySetErr = arrayMetadata(b.keyType)
		if b.keySetErr != nil {
			b.keySetErr = fmt.Errorf("swifthashed: Array<%s> metadata: %w", b.keyType.Name(), b.keySetErr)
			return
		}
		b.keySetType, b.keySetErr = setMetadata(b.keyType, b.keyWitness)
		if b.keySetErr != nil {
			b.keySetErr = fmt.Errorf("swifthashed: Set<%s> metadata: %w", b.keyType.Name(), b.keySetErr)
			return
		}
		b.keyStride = b.keyType.Layout().Stride
	})
	if b.keySetErr != nil {
		return false, b.keySetErr
	}

	keyArray, keySlots, err := stdlib.alloc.Allocate(b.keyType, count)
	if err != nil {
		return false, fmt.Errorf("swifthashed: allocate key check array: %w", err)
	}
	for i := range count {
		src := unsafe.Add(pairElems, uintptr(i)*b.pairStride)
		dst := unsafe.Add(keySlots, uintptr(i)*b.keyStride)
		if err := b.keyType.Copy(dst, src); err != nil {
			destroyPartialArray(b.keyArrType, keyArray, i)
			return false, fmt.Errorf("swifthashed: copy key %d for uniqueness check: %w", i, err)
		}
	}

	initArgs := [7]uintptr{keyArray, b.keyType.Pointer(), b.keyWitness}
	setWord, _, _, _, err := swiftcall.Call(stdlib.setInit, 0, &initArgs, 3)
	if err != nil {
		destroyPartialArray(b.keyArrType, keyArray, count)
		return false, fmt.Errorf("swifthashed: call Set.init for key uniqueness check: %w", err)
	}
	if setWord == 0 {
		return false, errors.New("swifthashed: Set.init returned nil during key uniqueness check")
	}

	countArgs := [7]uintptr{setWord, b.keyType.Pointer(), b.keyWitness}
	uniqueCount, _, _, _, countErr := swiftcall.Call(stdlib.setCount, 0, &countArgs, 3)

	word := setWord
	var pin runtime.Pinner
	pin.Pin(&word)
	_ = b.keySetType.Destroy(unsafe.Pointer(&word))
	runtime.KeepAlive(word)
	pin.Unpin()

	if countErr != nil {
		return false, fmt.Errorf("swifthashed: call Set.count for key uniqueness check: %w", countErr)
	}
	return int(uniqueCount) != count, nil
}

// BuildFromPointers builds a Dictionary by copying initialized Swift values
// from parallel keys and values pointer slices through each type's
// InitializeWithCopy value witness.
//
// Each pointer must address an initialized value of KeyType / ValueType and
// remain pinned for the duration of the call (pointers into Swift memory or
// [swiftruntime.ManagedValue.Pointer] satisfy this automatically). Callers
// retain ownership of the source values; the Dictionary receives independent
// +1 copies. Keys must be unique.
func (b *DictionaryBuilder) BuildFromPointers(keys, values []unsafe.Pointer) (Value, error) {
	if b == nil || !b.dictType.Valid() {
		return Value{}, errors.New("swifthashed: nil DictionaryBuilder")
	}
	if len(keys) != len(values) {
		return Value{}, fmt.Errorf("swifthashed: %d keys and %d values", len(keys), len(values))
	}
	return b.Build(len(keys), func(i int, keyDst, valDst unsafe.Pointer) error {
		if keys[i] == nil {
			return fmt.Errorf("swifthashed: key %d is nil", i)
		}
		if values[i] == nil {
			return fmt.Errorf("swifthashed: value %d is nil", i)
		}
		if err := b.keyType.Copy(keyDst, keys[i]); err != nil {
			return fmt.Errorf("swifthashed: copy key %d: %w", i, err)
		}
		if err := b.valType.Copy(valDst, values[i]); err != nil {
			_ = b.keyType.Destroy(keyDst)
			return fmt.Errorf("swifthashed: copy value %d: %w", i, err)
		}
		return nil
	})
}

// SetBuilder constructs Swift Set<Element> values for one concrete Element type
// and adopts Set words returned by Swift. The zero value is not usable; call
// [NewSetBuilder].
//
// A SetBuilder holds no mutable state and is safe for concurrent use.
type SetBuilder struct {
	elemType    swiftruntime.Type
	arrayType   swiftruntime.Type
	setType     swiftruntime.Type
	elemWitness uintptr
	elemStride  uintptr
	desc        string
}

// NewSetBuilder resolves the Array<Element> and Set<Element> metadata for
// elemType and elemHashableWitness.
//
// elemType must be valid Swift type metadata and elemHashableWitness must be a
// non-zero Swift.Hashable witness table for elemType (for example from
// [HashableWitness] or [swiftruntime.Type.Conformance]).
func NewSetBuilder(elemType swiftruntime.Type, elemHashableWitness uintptr) (*SetBuilder, error) {
	if !elemType.Valid() {
		return nil, errors.New("swifthashed: invalid Set element type")
	}
	if elemHashableWitness == 0 {
		return nil, fmt.Errorf("swifthashed: nil Hashable witness table for Set element %s", elemType.Name())
	}
	if err := loadStdlib(); err != nil {
		return nil, err
	}

	arrayType, err := arrayMetadata(elemType)
	if err != nil {
		return nil, fmt.Errorf("swifthashed: Array<%s> metadata: %w", elemType.Name(), err)
	}
	setType, err := setMetadata(elemType, elemHashableWitness)
	if err != nil {
		return nil, fmt.Errorf("swifthashed: Swift.Set<%s> metadata: %w", elemType.Name(), err)
	}

	return &SetBuilder{
		elemType:    elemType,
		arrayType:   arrayType,
		setType:     setType,
		elemWitness: elemHashableWitness,
		elemStride:  elemType.Layout().Stride,
		desc:        fmt.Sprintf("Swift.Set<%s>", elemType.Name()),
	}, nil
}

// Type returns the Set<Element> metadata resolved by this builder.
func (b *SetBuilder) Type() swiftruntime.Type {
	if b == nil {
		return swiftruntime.Type{}
	}
	return b.setType
}

// ElementType returns the Set's element metadata.
func (b *SetBuilder) ElementType() swiftruntime.Type {
	if b == nil {
		return swiftruntime.Type{}
	}
	return b.elemType
}

// Wrap adopts a Set word Swift returned at +1. The caller must release it once
// with [Value.Close]. Wrap returns a zero Value if b is nil, uninitialized, or
// word is zero.
func (b *SetBuilder) Wrap(word uintptr) Value {
	if b == nil || !b.setType.Valid() || word == 0 {
		return Value{}
	}
	return Value{word: word, typ: swiftType{b.setType}, desc: b.desc}
}

// Build constructs a Set from count elements by invoking fill for each index i
// in [0, count) with an uninitialized element slot elemDst.
//
// fill must initialize elemDst at +1 (for example via ElementType().Copy). If
// fill returns a non-nil error, it must leave elemDst uninitialized; Build
// destroys elements [0, i) and releases the staging array before returning the
// error. Duplicate elements are deduplicated by Swift's Set.init(arrayLiteral:).
func (b *SetBuilder) Build(count int, fill func(i int, elemDst unsafe.Pointer) error) (Value, error) {
	if b == nil || !b.setType.Valid() {
		return Value{}, errors.New("swifthashed: nil SetBuilder")
	}
	if count < 0 {
		return Value{}, fmt.Errorf("swifthashed: negative Set count %d", count)
	}
	if count > 0 && fill == nil {
		return Value{}, errors.New("swifthashed: nil fill function for non-empty Set")
	}

	array, slots, err := stdlib.alloc.Allocate(b.elemType, count)
	if err != nil {
		return Value{}, fmt.Errorf("swifthashed: allocate element array: %w", err)
	}
	for i := range count {
		if err := fill(i, unsafe.Add(slots, uintptr(i)*b.elemStride)); err != nil {
			destroyPartialArray(b.arrayType, array, i)
			return Value{}, err
		}
	}

	args := [7]uintptr{array, b.elemType.Pointer(), b.elemWitness}
	word, _, _, _, err := swiftcall.Call(stdlib.setInit, 0, &args, 3)
	if err != nil {
		destroyPartialArray(b.arrayType, array, count)
		return Value{}, fmt.Errorf("swifthashed: call Set.init(arrayLiteral:): %w", err)
	}
	if word == 0 {
		return Value{}, errors.New("swifthashed: Set.init(arrayLiteral:) returned nil")
	}
	return b.Wrap(word), nil
}

// BuildFromPointers builds a Set by copying initialized Swift values from
// elements through ElementType's InitializeWithCopy value witness.
//
// Each pointer must address an initialized value of ElementType and remain
// pinned for the duration of the call. Callers retain ownership of the source
// values; the Set receives independent +1 copies.
func (b *SetBuilder) BuildFromPointers(elements []unsafe.Pointer) (Value, error) {
	return b.Build(len(elements), func(i int, elemDst unsafe.Pointer) error {
		if elements[i] == nil {
			return fmt.Errorf("swifthashed: element %d is nil", i)
		}
		if err := b.elemType.Copy(elemDst, elements[i]); err != nil {
			return fmt.Errorf("swifthashed: copy element %d: %w", i, err)
		}
		return nil
	})
}

// NewDictionary builds a Swift Dictionary whose keys and values have the given
// built-in types. keys and values are parallel: keys[i] maps to values[i].
//
// Each element must be the Go value of its declared type — an int for [Int], a
// float64 for [Double], a string for [String] — and a key type must be
// hashable. A repeated key is refused: the standard library's literal
// initializer traps on one rather than replacing the value, so letting it
// through would kill the process.
//
// The returned Value is at +1 and the caller must Close it.
func NewDictionary(key, value ElemType, keys, values []any) (Value, error) {
	if !key.hashable() {
		return Value{}, fmt.Errorf("swifthashed: %s is not a measured Dictionary key; Int and String are", key)
	}
	if key.mangled() == "" || value.mangled() == "" {
		return Value{}, fmt.Errorf("swifthashed: unmeasured key or value type")
	}
	if len(keys) != len(values) {
		return Value{}, fmt.Errorf("swifthashed: %d keys and %d values", len(keys), len(values))
	}
	allASCII, err := noDuplicates(key, keys)
	if err != nil {
		return Value{}, err
	}
	if err := loadStdlib(); err != nil {
		return Value{}, err
	}
	keyType, err := stdlib.rt.TypeByMangledName(key.mangled())
	if err != nil {
		return Value{}, fmt.Errorf("swifthashed: %s metadata: %w", key, err)
	}
	valueType, err := stdlib.rt.TypeByMangledName(value.mangled())
	if err != nil {
		return Value{}, fmt.Errorf("swifthashed: %s metadata: %w", value, err)
	}
	witness, err := HashableWitness(keyType)
	if err != nil {
		return Value{}, err
	}
	b, err := NewDictionaryBuilder(keyType, valueType, witness)
	if err != nil {
		return Value{}, err
	}
	return b.build(len(keys), func(i int, keyDst, valDst unsafe.Pointer) error {
		if err := writeElem(keyDst, key, keys[i]); err != nil {
			return fmt.Errorf("swifthashed: key %d: %w", i, err)
		}
		if err := writeElem(valDst, value, values[i]); err != nil {
			_ = keyType.Destroy(keyDst)
			return fmt.Errorf("swifthashed: value %d: %w", i, err)
		}
		return nil
	}, !allASCII)
}

// NewSet builds a Swift Set of the given built-in element type.
//
// Repeated elements are deduplicated by Swift's Set.init(arrayLiteral:).
// The returned Value is at +1 and the caller must Close it.
func NewSet(elem ElemType, elements []any) (Value, error) {
	if !elem.hashable() {
		return Value{}, fmt.Errorf("swifthashed: %s is not a measured Set element; Int and String are", elem)
	}
	if err := loadStdlib(); err != nil {
		return Value{}, err
	}
	elemType, err := stdlib.rt.TypeByMangledName(elem.mangled())
	if err != nil {
		return Value{}, fmt.Errorf("swifthashed: %s metadata: %w", elem, err)
	}
	witness, err := HashableWitness(elemType)
	if err != nil {
		return Value{}, err
	}
	b, err := NewSetBuilder(elemType, witness)
	if err != nil {
		return Value{}, err
	}
	return b.Build(len(elements), func(i int, elemDst unsafe.Pointer) error {
		if err := writeElem(elemDst, elem, elements[i]); err != nil {
			return fmt.Errorf("swifthashed: element %d: %w", i, err)
		}
		return nil
	})
}

// tuple2Metadata instantiates Swift's 2-tuple metadata (first, second) and
// reads the runtime-computed byte offset of the second element out of the
// TargetTupleTypeMetadata record:
//
//	+0   Kind (KindTuple == 0x301)
//	+8   NumElements (2)
//	+16  Labels (nil)
//	+24  Elements[0].Type
//	+32  Elements[0].Offset (0)
//	+40  Elements[1].Type
//	+48  Elements[1].Offset
func tuple2Metadata(first, second swiftruntime.Type) (swiftruntime.Type, uintptr, error) {
	args := [7]uintptr{0, first.Pointer(), second.Pointer(), 0, 0}
	r1, r2, _, _, err := swiftcall.Call(stdlib.tuple2Meta, 0, &args, 5)
	if err != nil {
		return swiftruntime.Type{}, 0, fmt.Errorf("swifthashed: tuple metadata (%s, %s): %w", first.Name(), second.Name(), err)
	}
	if r1 == 0 || r2 != 0 {
		return swiftruntime.Type{}, 0, fmt.Errorf("swifthashed: tuple metadata (%s, %s) incomplete: ptr=%#x state=%#x", first.Name(), second.Name(), r1, r2)
	}
	pairType, err := stdlib.rt.TypeFromPointer(r1)
	if err != nil {
		return swiftruntime.Type{}, 0, fmt.Errorf("swifthashed: tuple metadata (%s, %s): %w", first.Name(), second.Name(), err)
	}
	if kind := pairType.Kind(); kind != swiftruntime.KindTuple {
		return swiftruntime.Type{}, 0, fmt.Errorf("swifthashed: tuple metadata has kind %v, want tuple", kind)
	}
	words := (*[7]uintptr)(unsafe.Add(nil, r1))
	if words[1] != 2 {
		return swiftruntime.Type{}, 0, fmt.Errorf("swifthashed: tuple metadata reports %d elements, want 2", words[1])
	}
	if words[3] != first.Pointer() || words[4] != 0 || words[5] != second.Pointer() {
		return swiftruntime.Type{}, 0, fmt.Errorf("swifthashed: tuple metadata element descriptors do not match (%s, %s)", first.Name(), second.Name())
	}
	secondOff := words[6]
	layout := pairType.Layout()
	if secondOff < first.Layout().Size || secondOff+second.Layout().Size > layout.Stride {
		return swiftruntime.Type{}, 0, fmt.Errorf("swifthashed: tuple (%s, %s) element 1 offset %d out of bounds for stride %d", first.Name(), second.Name(), secondOff, layout.Stride)
	}
	return pairType, secondOff, nil
}

func arrayMetadata(elem swiftruntime.Type) (swiftruntime.Type, error) {
	args := [7]uintptr{0, elem.Pointer()}
	r1, r2, _, _, err := swiftcall.Call(stdlib.arrayMeta, 0, &args, 2)
	if err != nil {
		return swiftruntime.Type{}, err
	}
	if r1 == 0 || r2 != 0 {
		return swiftruntime.Type{}, fmt.Errorf("incomplete metadata: ptr=%#x state=%#x", r1, r2)
	}
	return stdlib.rt.TypeFromPointer(r1)
}

func dictionaryMetadata(key, val swiftruntime.Type, keyWitness uintptr) (swiftruntime.Type, error) {
	args := [7]uintptr{0, key.Pointer(), val.Pointer(), keyWitness}
	r1, r2, _, _, err := swiftcall.Call(stdlib.dictMeta, 0, &args, 4)
	if err != nil {
		return swiftruntime.Type{}, err
	}
	if r1 == 0 || r2 != 0 {
		return swiftruntime.Type{}, fmt.Errorf("incomplete metadata: ptr=%#x state=%#x", r1, r2)
	}
	return stdlib.rt.TypeFromPointer(r1)
}

func setMetadata(elem swiftruntime.Type, elemWitness uintptr) (swiftruntime.Type, error) {
	args := [7]uintptr{0, elem.Pointer(), elemWitness}
	r1, r2, _, _, err := swiftcall.Call(stdlib.setMeta, 0, &args, 3)
	if err != nil {
		return swiftruntime.Type{}, err
	}
	if r1 == 0 || r2 != 0 {
		return swiftruntime.Type{}, fmt.Errorf("incomplete metadata: ptr=%#x state=%#x", r1, r2)
	}
	return stdlib.rt.TypeFromPointer(r1)
}

// destroyPartialArray adjusts a uniquely-owned freshly allocated Array's
// header count to initializedCount and destroys it through Array's destroy
// witness so that elements [0, initializedCount) are destroyed and uninitialized
// tail slots are never touched.
func destroyPartialArray(arrayType swiftruntime.Type, array uintptr, initializedCount int) {
	if array == 0 || !arrayType.Valid() {
		return
	}
	hdr := (*swiftarray.Header)(unsafe.Add(nil, array))
	hdr.Count = initializedCount
	word := array
	var pinner runtime.Pinner
	pinner.Pin(&word)
	defer pinner.Unpin()
	_ = arrayType.Destroy(unsafe.Pointer(&word))
	runtime.KeepAlive(word)
}

// writeElem writes one Go value into a slot of Swift storage. A String is
// stored at +1, because the array's destroy releases every element it holds.
func writeElem(slot unsafe.Pointer, t ElemType, v any) error {
	switch t {
	case Int:
		n, ok := v.(int)
		if !ok {
			return fmt.Errorf("want int, got %T", v)
		}
		*(*uintptr)(slot) = uintptr(n)
	case Double:
		f, ok := v.(float64)
		if !ok {
			return fmt.Errorf("want float64, got %T", v)
		}
		*(*uintptr)(slot) = uintptr(math.Float64bits(f))
	case String:
		s, ok := v.(string)
		if !ok {
			return fmt.Errorf("want string, got %T", v)
		}
		built, err := swiftstring.FromUTF8(s)
		if err != nil {
			return err
		}
		*(*uintptr)(slot) = uintptr(built.CountAndFlags)
		*(*uintptr)(unsafe.Add(slot, 8)) = built.Object
	default:
		return errors.New("unmeasured element type")
	}
	return nil
}

// noDuplicates validates each key's Go type against t and reports exact Go-level
// duplicates. It also returns allASCII=true when Go equality is guaranteed to
// match Swift's Hashable equality (all Int keys, or all pure-ASCII String keys);
// non-ASCII String keys can still be canonically equivalent in Swift (e.g.
// "\u00e9" and "e\u0301") and require a Swift-side uniqueness check.
func noDuplicates(t ElemType, keys []any) (bool, error) {
	switch t {
	case Int:
		seen := make(map[int]struct{}, len(keys))
		for i, k := range keys {
			n, ok := k.(int)
			if !ok {
				return false, fmt.Errorf("swifthashed: key %d: want a %s, got %T", i, t, k)
			}
			if _, dup := seen[n]; dup {
				return false, errDuplicateKey(i)
			}
			seen[n] = struct{}{}
		}
		return true, nil
	case String:
		seen := make(map[string]struct{}, len(keys))
		allASCII := true
		for i, k := range keys {
			s, ok := k.(string)
			if !ok {
				return false, fmt.Errorf("swifthashed: key %d: want a %s, got %T", i, t, k)
			}
			if _, dup := seen[s]; dup {
				return false, errDuplicateKey(i)
			}
			seen[s] = struct{}{}
			if allASCII {
				for j := 0; j < len(s); j++ {
					if s[j] >= 0x80 {
						allASCII = false
						break
					}
				}
			}
		}
		return allASCII, nil
	default:
		return false, fmt.Errorf("swifthashed: %s is not a measured Dictionary key; Int and String are", t)
	}
}
