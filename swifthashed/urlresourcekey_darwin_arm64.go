//go:build darwin && arm64

package swifthashed

import (
	"fmt"
	"sync"
	"unsafe"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
	"github.com/tmc/swiftgo/swiftstring"
)

var resourceKeys struct {
	once             sync.Once
	err              error
	bridge           uintptr
	elem, array, set swiftruntime.Type
	witness          uintptr
}

func loadResourceKeys() error {
	resourceKeys.once.Do(func() {
		if err := loadStdlib(); err != nil {
			resourceKeys.err = err
			return
		}
		handle, err := dl.Dlopen("/System/Library/Frameworks/Foundation.framework/Foundation", dl.RTLD_NOW|dl.RTLD_GLOBAL)
		if err != nil {
			resourceKeys.err = err
			return
		}
		// Like the standard-library handle, Foundation stays loaded while its
		// metadata, witness and String bridge are cached.
		resourceKeys.bridge, err = dl.Dlsym(handle, "$sSS10FoundationE19_bridgeToObjectiveCSo8NSStringCyF")
		if err != nil {
			resourceKeys.err = err
			return
		}
		for _, item := range []struct {
			name string
			typ  *swiftruntime.Type
		}{
			{"So16NSURLResourceKeya", &resourceKeys.elem},
			{"SaySo16NSURLResourceKeyaG", &resourceKeys.array},
			{"ShySo16NSURLResourceKeyaG", &resourceKeys.set},
		} {
			*item.typ, err = stdlib.rt.TypeByMangledName(item.name)
			if err != nil {
				resourceKeys.err = err
				return
			}
		}
		// The imported newtype contains one owned NSString, not Swift.String.
		// Native SIL constructs it with struct URLResourceKey(NSString).
		for _, typ := range []swiftruntime.Type{resourceKeys.elem, resourceKeys.array, resourceKeys.set} {
			layout := typ.Layout()
			if layout.Size != 8 || layout.Stride != 8 || layout.Alignment > 8 {
				resourceKeys.err = fmt.Errorf("unmeasured URLResourceKey collection layout: %+v", layout)
				return
			}
		}
		var ok bool
		resourceKeys.witness, ok = resourceKeys.elem.Conformance(stdlib.hashable)
		if !ok {
			resourceKeys.err = fmt.Errorf("URLResourceKey has no loaded Hashable witness")
		}
	})
	return resourceKeys.err
}

// NewURLResourceKeySet builds Set<Foundation.URLResourceKey> from raw key names.
// Unknown names are preserved and duplicate names are deduplicated by Swift.
// Invalid UTF-8 names are rejected before an array is handed to Swift.
// It uses the imported key's metadata and Hashable witness, and Foundation's
// Swift String bridge to construct each owned NSString payload. The returned
// collection is owned by the caller and must be closed.
func NewURLResourceKeySet(keys []string) (Value, error) {
	if err := loadResourceKeys(); err != nil {
		return Value{}, fmt.Errorf("swifthashed: load URLResourceKey: %w", err)
	}
	// Construct every payload before allocating the array, so a construction
	// error cannot leave partially initialized array storage behind.
	words := make([]uintptr, len(keys))
	defer func() {
		for i := range words {
			if words[i] != 0 {
				_ = resourceKeys.elem.Destroy(unsafe.Pointer(&words[i]))
			}
		}
	}()
	for i, key := range keys {
		s, err := swiftstring.FromUTF8(key)
		if err != nil {
			return Value{}, err
		}
		args := [7]uintptr{uintptr(s.CountAndFlags), s.Object}
		word, _, _, _, callErr := swiftcall.Call(resourceKeys.bridge, 0, &args, 2)
		releaseErr := s.Release()
		words[i] = word
		if callErr != nil {
			return Value{}, fmt.Errorf("swifthashed: bridge key %d: %w", i, callErr)
		}
		if releaseErr != nil {
			return Value{}, releaseErr
		}
		if word == 0 {
			return Value{}, fmt.Errorf("swifthashed: bridge key %d returned nil", i)
		}
	}
	array, slots, err := stdlib.alloc.Allocate(resourceKeys.elem, len(keys))
	if err != nil {
		return Value{}, err
	}
	for i, word := range words {
		*(*uintptr)(unsafe.Add(slots, uintptr(i)*8)) = word
		words[i] = 0
	}
	args := [7]uintptr{array, resourceKeys.elem.Pointer(), resourceKeys.witness}
	word, _, _, _, err := swiftcall.Call(stdlib.setInit, 0, &args, 3)
	if err != nil {
		_ = resourceKeys.array.Destroy(unsafe.Pointer(&array))
		return Value{}, err
	}
	// Set.init(arrayLiteral:) consumes the complete +1 array.
	return Value{word: word, typ: swiftType{resourceKeys.set}, desc: "Swift.Set<Foundation.URLResourceKey>"}, nil
}
