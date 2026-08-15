//go:build darwin && arm64

package swifthashed

import (
	"errors"
	"fmt"
	"math"
	"sync"
	"unsafe"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftarray"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
	"github.com/tmc/swiftgo/swiftstring"
)

// The two standard-library entry points that build a hashed collection, and
// what was measured about them.
//
// Dictionary.init(dictionaryLiteral:) takes the variadic argument — an
// Array<(Key, Value)> — in x0, the Key metadata in x1, the Value metadata in
// x2 and the Key: Hashable witness table in x3, and returns the Dictionary
// word in x0. Set.init(arrayLiteral:) takes Array<Element> in x0, the Element
// metadata in x1 and the Element: Hashable witness table in x2.
//
// Both consume the array: a Swift caller hands over the +1 array
// _finalizeUninitializedArray returned and emits no release afterwards.
// Measured by disassembling a -Onone caller of each on this machine.
//
// Dictionary.init(dictionaryLiteral:) traps on a repeated key rather than
// replacing the value — "Fatal error: Dictionary literal contains duplicate
// keys" — which is why NewDictionary rejects one before the call.
const (
	dictionaryLiteralSym = "$sSD17dictionaryLiteralSDyxq_Gx_q_td_tcfC"
	setArrayLiteralSym   = "$sSh12arrayLiteralShyxGxd_tcfC"
	hashableProtocolSym  = "$sSHMp"
)

// corePath is the Swift runtime's install name. No such file exists on disk on
// current macOS; dyld resolves it out of the shared cache.
const corePath = "/usr/lib/swift/libswiftCore.dylib"

var stdlib struct {
	once     sync.Once
	err      error
	dictInit uintptr
	setInit  uintptr
	hashable swiftruntime.Protocol
	rt       *swiftruntime.Runtime
	alloc    *swiftarray.Allocator
}

// loadStdlib resolves the entry points once. The handle, the runtime and the
// allocator are deliberately never closed: a resolved symbol and its metadata
// stay valid only while the image is mapped, and all three outlive any call.
func loadStdlib() error {
	stdlib.once.Do(func() {
		handle, err := dl.Dlopen(corePath, dl.RTLD_NOW|dl.RTLD_GLOBAL)
		if err != nil {
			stdlib.err = fmt.Errorf("swifthashed: load Swift runtime: %w", err)
			return
		}
		if stdlib.dictInit, err = dl.Dlsym(handle, dictionaryLiteralSym); err != nil {
			stdlib.err = fmt.Errorf("swifthashed: Dictionary.init(dictionaryLiteral:) not exported by this runtime: %w", err)
			return
		}
		if stdlib.setInit, err = dl.Dlsym(handle, setArrayLiteralSym); err != nil {
			stdlib.err = fmt.Errorf("swifthashed: Set.init(arrayLiteral:) not exported by this runtime: %w", err)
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

func (t swiftType) destroy(word *uintptr) error { return t.typ.Destroy(unsafe.Pointer(word)) }

// NewDictionary builds a Swift Dictionary whose keys and values have the given
// measured types. keys and values are parallel: keys[i] maps to values[i].
//
// Each element must be the Go value of its declared type — an int for [Int], a
// float64 for [Double], a string for [String] — and a key type must be
// hashable. A repeated key is refused: the standard library's literal
// initializer traps on one rather than replacing the value, so letting it
// through would kill the process. To replace the value for a key that is
// already present, call a Swift function that does the update; that is what
// Dictionary's replace-on-insert rule means and it is not reachable from here.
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
	if err := noDuplicates(key, keys); err != nil {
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
	pairType, err := stdlib.rt.TypeByMangledName(key.mangled() + "_" + value.mangled() + "t")
	if err != nil {
		return Value{}, fmt.Errorf("swifthashed: (%s, %s) metadata: %w", key, value, err)
	}
	// The pair is written word by word, so the layout this code assumes is
	// asserted against the one the runtime reports rather than trusted.
	want := uintptr(8 * (key.words() + value.words()))
	if got := pairType.Layout().Stride; got != want {
		return Value{}, fmt.Errorf("swifthashed: (%s, %s) has stride %d, want %d", key, value, got, want)
	}
	array, elems, err := stdlib.alloc.Allocate(pairType, len(keys))
	if err != nil {
		return Value{}, fmt.Errorf("swifthashed: allocate pair array: %w", err)
	}
	for i := range keys {
		slot := unsafe.Add(elems, uintptr(i)*want)
		if err := writeElem(slot, key, keys[i]); err != nil {
			return Value{}, fmt.Errorf("swifthashed: key %d: %w", i, err)
		}
		if err := writeElem(unsafe.Add(slot, 8*key.words()), value, values[i]); err != nil {
			return Value{}, fmt.Errorf("swifthashed: value %d: %w", i, err)
		}
	}
	witness, ok := keyType.Conformance(stdlib.hashable)
	if !ok {
		return Value{}, fmt.Errorf("swifthashed: %s does not conform to Hashable in the loaded images", key)
	}
	args := [7]uintptr{array, keyType.Pointer(), valueType.Pointer(), witness}
	word, _, _, _, err := swiftcall.Call(stdlib.dictInit, 0, &args, 4)
	if err != nil {
		return Value{}, fmt.Errorf("swifthashed: call Dictionary.init(dictionaryLiteral:): %w", err)
	}
	return adopt(word, "SDy"+key.mangled()+value.mangled()+"G",
		fmt.Sprintf("[%s : %s]", key, value))
}

// NewSet builds a Swift Set of the given measured element type.
//
// Repeated elements are allowed and are the point: Set's insert is a no-op for
// an element that is already present, so the Set this returns has one entry per
// distinct element and its count is smaller than len(elements) when they
// repeat. That is measured, not assumed; see TestSetDeduplicates.
//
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
	stride := uintptr(8 * elem.words())
	if got := elemType.Layout().Stride; got != stride {
		return Value{}, fmt.Errorf("swifthashed: %s has stride %d, want %d", elem, got, stride)
	}
	array, slots, err := stdlib.alloc.Allocate(elemType, len(elements))
	if err != nil {
		return Value{}, fmt.Errorf("swifthashed: allocate element array: %w", err)
	}
	for i, e := range elements {
		if err := writeElem(unsafe.Add(slots, uintptr(i)*stride), elem, e); err != nil {
			return Value{}, fmt.Errorf("swifthashed: element %d: %w", i, err)
		}
	}
	witness, ok := elemType.Conformance(stdlib.hashable)
	if !ok {
		return Value{}, fmt.Errorf("swifthashed: %s does not conform to Hashable in the loaded images", elem)
	}
	args := [7]uintptr{array, elemType.Pointer(), witness}
	word, _, _, _, err := swiftcall.Call(stdlib.setInit, 0, &args, 3)
	if err != nil {
		return Value{}, fmt.Errorf("swifthashed: call Set.init(arrayLiteral:): %w", err)
	}
	return adopt(word, "Shy"+elem.mangled()+"G", fmt.Sprintf("Swift.Set<%s>", elem))
}

// adopt wraps a word Swift handed over at +1 in a Value that will release it.
func adopt(word uintptr, mangled, desc string) (Value, error) {
	typ, err := stdlib.rt.TypeByMangledName(mangled)
	if err != nil {
		return Value{}, fmt.Errorf("swifthashed: %s metadata: %w", desc, err)
	}
	return Value{word: word, typ: swiftType{typ}, desc: desc}, nil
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

// noDuplicates reports a repeated key. Only Int and String reach here, so the
// comparison is on the Go value, which is what Swift's == compares too.
func noDuplicates(t ElemType, keys []any) error {
	seen := make(map[any]bool, len(keys))
	for i, k := range keys {
		if _, ok := k.(int); !ok {
			if _, ok := k.(string); !ok {
				return fmt.Errorf("swifthashed: key %d: want a %s, got %T", i, t, k)
			}
		}
		if seen[k] {
			return errDuplicateKey(i)
		}
		seen[k] = true
	}
	return nil
}
