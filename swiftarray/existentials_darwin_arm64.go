//go:build darwin && arm64

package swiftarray

import (
	"errors"
	"fmt"
	"runtime"
	"unsafe"

	"github.com/tmc/swiftgo/swiftexistential"
)

// BuildNativeExistentials builds an owned Array of five-word native Swift
// existentials. Each initialized input must have the Builder's exact element
// type. Each slot owns its own copy, including when inputs repeat. A nil
// slice builds an empty Array and a nil element is an error.
//
// The caller keeps ownership of the inputs and must keep them alive and
// unchanged until the call returns. Close the result with [Value.Close].
func (b *Builder) BuildNativeExistentials(values []*swiftexistential.Value) (*Value, error) {
	if b == nil || b.alloc == nil {
		return nil, errors.New("swiftarray: nil Builder")
	}
	if !swiftexistential.IsNativeType(b.elem) {
		return nil, errors.New("swiftarray: expected a five-word native existential element")
	}
	vwt, ok := b.elem.VWT()
	if !ok || vwt.InitializeWithCopy == 0 || vwt.Destroy == 0 {
		return nil, errors.New("swiftarray: missing existential value witnesses")
	}
	for i, v := range values {
		if err := v.ValidateAs(b.elem); err != nil {
			return nil, fmt.Errorf("swiftarray: existential at index %d: %w", i, err)
		}
	}
	return b.buildCopies(len(values), func(dst unsafe.Pointer, i int) error {
		err := b.elem.Copy(dst, values[i].Pointer())
		runtime.KeepAlive(values[i])
		return err
	})
}

func (b *Builder) buildCopies(count int, copyElement func(unsafe.Pointer, int) error) (*Value, error) {
	word, elements, err := b.alloc.Allocate(b.elem, count)
	if err != nil {
		return nil, err
	}
	for i := range count {
		if err := copyElement(ElementPointer(elements, i, b.stride), i); err != nil {
			return nil, errors.Join(fmt.Errorf("swiftarray: copy element at index %d: %w", i, err), b.releasePrefix(word, i))
		}
	}
	return b.Wrap(word), nil
}

// releasePrefix truncates the buffer to the initialized elements before
// handing it to the Array destroy witness.
func (b *Builder) releasePrefix(word uintptr, initialized int) error {
	(*Header)(rawPointer(word)).Count = initialized
	return b.Wrap(word).Close()
}
