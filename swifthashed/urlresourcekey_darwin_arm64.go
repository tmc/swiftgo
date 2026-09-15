//go:build darwin && arm64

package swifthashed

import (
	"errors"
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
		word, err := bridgeResourceKey(key)
		if err != nil {
			return Value{}, fmt.Errorf("swifthashed: key %d: %w", i, err)
		}
		words[i] = word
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

// bridgeResourceKey builds the payload of one Foundation.URLResourceKey: the
// owned NSString the imported newtype wraps. The key's metadata reports one
// eight-byte word, and native SIL constructs the value with
// struct URLResourceKey(NSString), so the payload IS the whole value and no
// separate construction call exists to make. The returned word is at +1.
func bridgeResourceKey(key string) (uintptr, error) {
	s, err := swiftstring.FromUTF8(key)
	if err != nil {
		return 0, err
	}
	args := [7]uintptr{uintptr(s.CountAndFlags), s.Object}
	word, _, _, _, callErr := swiftcall.Call(resourceKeys.bridge, 0, &args, 2)
	releaseErr := s.Release()
	if callErr != nil {
		if word != 0 {
			_ = resourceKeys.elem.Destroy(unsafe.Pointer(&word))
		}
		return 0, fmt.Errorf("bridge to NSString: %w", callErr)
	}
	if releaseErr != nil {
		if word != 0 {
			_ = resourceKeys.elem.Destroy(unsafe.Pointer(&word))
		}
		return 0, releaseErr
	}
	if word == 0 {
		return 0, errors.New("bridge to NSString returned nil")
	}
	return word, nil
}

// NewURLResourceKey builds one Foundation.URLResourceKey from its raw name.
//
// This is the value-not-set constructor: a member taking a bare key, such as
// URL.removeCachedResourceValue(forKey:), passes one word and not a Set. An
// unknown name is preserved rather than rejected, because Foundation decides
// what it recognizes; an invalid UTF-8 name is rejected before Swift sees it.
// The returned value is owned by the caller and must be closed.
func NewURLResourceKey(key string) (Value, error) {
	if err := loadResourceKeys(); err != nil {
		return Value{}, fmt.Errorf("swifthashed: load URLResourceKey: %w", err)
	}
	word, err := bridgeResourceKey(key)
	if err != nil {
		return Value{}, fmt.Errorf("swifthashed: %w", err)
	}
	return Value{word: word, typ: swiftType{resourceKeys.elem}, desc: "Foundation.URLResourceKey"}, nil
}
