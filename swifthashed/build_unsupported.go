//go:build !(darwin && arm64)

package swifthashed

import (
	"fmt"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

// errUnsupported is what every construction path reports off darwin/arm64. The
// initializers this package calls were measured there and nowhere else.
var errUnsupported = fmt.Errorf("swifthashed: building a Swift Dictionary or Set is measured on darwin/arm64 only: %w", swiftcall.ErrUnsupportedPlatform)

// HashableWitness reports that witness table lookup requires darwin/arm64.
func HashableWitness(t swiftruntime.Type) (uintptr, error) {
	return 0, errUnsupported
}

// DictionaryBuilder constructs Swift Dictionary<Key, Value> values for one
// concrete (Key, Value) pair. On platforms other than darwin/arm64,
// [NewDictionaryBuilder] fails closed.
type DictionaryBuilder struct{}

// NewDictionaryBuilder reports that Dictionary construction requires darwin/arm64.
func NewDictionaryBuilder(keyType, valType swiftruntime.Type, keyHashableWitness uintptr) (*DictionaryBuilder, error) {
	return nil, errUnsupported
}

// Type returns a zero Type on unsupported platforms.
func (b *DictionaryBuilder) Type() swiftruntime.Type { return swiftruntime.Type{} }

// KeyType returns a zero Type on unsupported platforms.
func (b *DictionaryBuilder) KeyType() swiftruntime.Type { return swiftruntime.Type{} }

// ValueType returns a zero Type on unsupported platforms.
func (b *DictionaryBuilder) ValueType() swiftruntime.Type { return swiftruntime.Type{} }

// Wrap returns nil on unsupported platforms.
func (b *DictionaryBuilder) Wrap(word uintptr) *Value { return nil }

// Build reports that Dictionary construction requires darwin/arm64.
func (b *DictionaryBuilder) Build(count int, fill func(i int, keyDst, valDst unsafe.Pointer) error) (*Value, error) {
	return nil, errUnsupported
}

// BuildFromPointers reports that Dictionary construction requires darwin/arm64.
func (b *DictionaryBuilder) BuildFromPointers(keys, values []unsafe.Pointer) (*Value, error) {
	return nil, errUnsupported
}

// SetBuilder constructs Swift Set<Element> values for one concrete Element
// type. On platforms other than darwin/arm64, [NewSetBuilder] fails closed.
type SetBuilder struct{}

// NewSetBuilder reports that Set construction requires darwin/arm64.
func NewSetBuilder(elemType swiftruntime.Type, elemHashableWitness uintptr) (*SetBuilder, error) {
	return nil, errUnsupported
}

// Type returns a zero Type on unsupported platforms.
func (b *SetBuilder) Type() swiftruntime.Type { return swiftruntime.Type{} }

// ElementType returns a zero Type on unsupported platforms.
func (b *SetBuilder) ElementType() swiftruntime.Type { return swiftruntime.Type{} }

// Wrap returns nil on unsupported platforms.
func (b *SetBuilder) Wrap(word uintptr) *Value { return nil }

// Build reports that Set construction requires darwin/arm64.
func (b *SetBuilder) Build(count int, fill func(i int, elemDst unsafe.Pointer) error) (*Value, error) {
	return nil, errUnsupported
}

// BuildFromPointers reports that Set construction requires darwin/arm64.
func (b *SetBuilder) BuildFromPointers(elements []unsafe.Pointer) (*Value, error) {
	return nil, errUnsupported
}

// NewDictionary reports that construction is unsupported on this platform.
func NewDictionary(key, value ElemType, keys, values []any) (*Value, error) {
	return nil, errUnsupported
}

// NewSet reports that construction is unsupported on this platform.
func NewSet(elem ElemType, elements []any) (*Value, error) {
	return nil, errUnsupported
}
