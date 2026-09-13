//go:build darwin && arm64

package swifthashed

import (
	"fmt"
	"runtime"
	"unsafe"

	"github.com/tmc/swiftgo/swiftruntime"
)

// NewOptionalURLResourceKeySet builds Optional<Set<Foundation.URLResourceKey>>.
// A nil slice produces none; a non-nil empty slice produces some(empty Set).
// Key names follow NewURLResourceKeySet. The caller must Close the result.
// The returned Word is the measured one-word, borrowed Swift argument.
func NewOptionalURLResourceKeySet(keys []string) (Value, error) {
	if err := loadResourceKeys(); err != nil {
		return Value{}, err
	}
	optional, err := stdlib.rt.OptionalType(resourceKeys.set)
	if err != nil {
		return Value{}, err
	}
	if layout := optional.Layout(); layout.Size != 8 || layout.Stride != 8 || layout.Alignment > 8 {
		return Value{}, fmt.Errorf("unmeasured optional URLResourceKey Set layout: %+v", layout)
	}
	var value *swiftruntime.ManagedValue
	if keys == nil {
		value, err = stdlib.rt.NewOptionalNone(resourceKeys.set)
	} else {
		set, e := NewURLResourceKeySet(keys)
		if e != nil {
			return Value{}, e
		}
		defer set.Close()
		payload, e := swiftruntime.NewManagedValue(resourceKeys.set)
		if e != nil {
			return Value{}, e
		}
		var pin runtime.Pinner
		pin.Pin(&set.word)
		e = payload.InitializeCopy(unsafe.Pointer(&set.word))
		pin.Unpin()
		runtime.KeepAlive(set)
		if e != nil {
			payload.Discard()
			return Value{}, e
		}
		value, err = stdlib.rt.NewOptionalSomeTake(payload)
		if err != nil {
			_ = payload.Destroy()
			return Value{}, err
		}
	}
	if err != nil {
		return Value{}, err
	}
	// The compiler measures one direct optional Set word. Optional metadata
	// constructs its tag and owns destruction; this does not assume nil bits.
	word := *(*uintptr)(value.Pointer())
	value.Discard() // Transfer the complete +1 optional into Value.
	return Value{word: word, typ: swiftType{optional}, desc: "Swift.Optional<Swift.Set<Foundation.URLResourceKey>>"}, nil
}
