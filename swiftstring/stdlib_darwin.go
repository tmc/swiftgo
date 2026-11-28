//go:build darwin && (arm64 || amd64)

package swiftstring

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"unsafe"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftarray"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

// The two stdlib entry points the large-string paths need, and what is known
// about them.
//
// String._tryFromUTF8(_:) builds a native String from an
// UnsafeBufferPointer<UInt8>, returning nil for input that is not well-formed.
// It takes the pointer and count in the first two integer argument registers
// and returns Optional<String> in two integer result registers. Optional<String>
// is sixteen bytes, the same as String. It uses an extra inhabitant for nil,
// encoded as sixteen zero bytes.
//
// String.utf8CString is a computed property whose getter takes the String in
// two integer argument registers and returns an owned ContiguousArray<Int8>
// in the first integer result register, which the caller releases with
// swift_release. The array holds the UTF-8 bytes followed by a NUL, and the
// stdlib produces it for a bridged String as readily as for a native one,
// which is why extraction goes through it rather than through the storage
// layout.
//
// Neither symbol is stable ABI. _tryFromUTF8 is declared `public //
// SPI(Foundation)`, exported for Foundation's use and promised to nobody
// else; utf8CString is ordinary public API, but its symbol is the one the
// stdlib emits for the getter. The loader reports a missing symbol.
const (
	tryFromUTF8Sym = "$sSS12_tryFromUTF8ySSSgSRys5UInt8VGFZ"
	utf8CStringSym = "$sSS11utf8CStrings15ContiguousArrayVys4Int8VGvg"
)

// corePath is the Swift runtime's install name. No such file exists on disk on
// current macOS; dyld resolves it out of the shared cache.
const corePath = "/usr/lib/swift/libswiftCore.dylib"

var stdlib struct {
	once        sync.Once
	err         error
	tryFromUTF8 uintptr
	utf8CString uintptr
	stringType  swiftruntime.Type
	rt          *swiftruntime.Runtime
}

// loadStdlib resolves the entry points once. The dylib handle and the runtime
// are deliberately never closed: a resolved symbol and type metadata stay
// valid only while the image is mapped, and both outlive any one call.
func loadStdlib() error {
	stdlib.once.Do(func() {
		handle, err := dl.Dlopen(corePath, dl.RTLD_NOW|dl.RTLD_GLOBAL)
		if err != nil {
			stdlib.err = fmt.Errorf("swiftstring: load Swift runtime: %w", err)
			return
		}
		if stdlib.tryFromUTF8, err = dl.Dlsym(handle, tryFromUTF8Sym); err != nil {
			stdlib.err = fmt.Errorf("swiftstring: String._tryFromUTF8 not exported by this runtime: %w", err)
			return
		}
		if stdlib.utf8CString, err = dl.Dlsym(handle, utf8CStringSym); err != nil {
			stdlib.err = fmt.Errorf("swiftstring: String.utf8CString not exported by this runtime: %w", err)
			return
		}
		rt, err := swiftruntime.Open()
		if err != nil {
			stdlib.err = fmt.Errorf("swiftstring: open Swift runtime: %w", err)
			return
		}
		stdlib.rt = rt
		if stdlib.stringType, err = rt.TypeByMangledName("SS"); err != nil {
			stdlib.err = fmt.Errorf("swiftstring: resolve Swift.String metadata: %w", err)
			return
		}
	})
	return stdlib.err
}

// largeFromUTF8 builds a heap-backed String from s by calling the standard
// library. The returned String is at +1.
func largeFromUTF8(s string) (String, error) {
	if err := loadStdlib(); err != nil {
		return String{}, err
	}

	// Swift reads the bytes at this address while the call is in flight, so
	// the buffer must not move. A Go string's backing array cannot be
	// pinned, and its address cannot be taken without unsafe aliasing, so
	// the bytes are copied into a slice that can be.
	buf := []byte(s)
	var pinner runtime.Pinner
	pinner.Pin(&buf[0])
	defer pinner.Unpin()

	args := [7]uintptr{uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf))}
	r1, r2, _, _, err := swiftcall.Call(stdlib.tryFromUTF8, 0, &args, 2)
	runtime.KeepAlive(buf)
	if err != nil {
		return String{}, fmt.Errorf("swiftstring: call String._tryFromUTF8: %w", err)
	}
	// nil is sixteen zero bytes. A well-formed String never is: even the
	// empty one carries the 0xE0 tag in its object word.
	if r1 == 0 && r2 == 0 {
		return String{}, errors.New("swiftstring: String._tryFromUTF8 rejected the input as ill-formed UTF-8")
	}
	return String{CountAndFlags: uint64(r1), Object: r2}, nil
}

// largeUTF8 copies the UTF-8 bytes of a heap-backed or bridged String into
// Go memory. s is borrowed: the caller keeps ownership and must still release
// it.
func largeUTF8(s String) (string, error) {
	if err := loadStdlib(); err != nil {
		return "", err
	}

	args := [7]uintptr{uintptr(s.CountAndFlags), s.Object}
	r1, _, _, _, err := swiftcall.Call(stdlib.utf8CString, 0, &args, 2)
	if err != nil {
		return "", fmt.Errorf("swiftstring: call String.utf8CString: %w", err)
	}
	if r1 == 0 {
		return "", errors.New("swiftstring: String.utf8CString returned no buffer")
	}

	// The ContiguousArray is owned by this frame. Everything below reads
	// through it, so the release comes last; until it runs, the reference
	// held here keeps the buffer alive.
	defer func() {
		stdlib.rt.Release(r1)
	}()

	buffer := rawPointer(r1)
	hdr, err := swiftarray.ReadHeader(buffer)
	if err != nil {
		return "", fmt.Errorf("swiftstring: read utf8CString buffer: %w", err)
	}
	// The array is NUL-terminated, so its count is one more than the text.
	if hdr.Count < 1 {
		return "", fmt.Errorf("swiftstring: utf8CString buffer holds %d elements, want at least the terminator", hdr.Count)
	}
	data := unsafe.Add(buffer, unsafe.Sizeof(swiftarray.Header{}))
	return string(unsafe.Slice((*byte)(data), hdr.Count)[:hdr.Count-1]), nil
}

// rawPointer converts an ABI pointer word to an unsafe.Pointer without pointer
// arithmetic from nil, which -race's checkptr rejects for Go heap addresses.
func rawPointer(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}

// largeRelease releases the storage behind a heap-backed or bridged String
// through Swift.String's own destroy witness. The word is tagged, so releasing
// it directly as an object reference would be wrong.
func largeRelease(s String) error {
	if err := loadStdlib(); err != nil {
		return err
	}
	value := s
	var pinner runtime.Pinner
	pinner.Pin(&value)
	defer pinner.Unpin()
	err := stdlib.stringType.Destroy(unsafe.Pointer(&value))
	runtime.KeepAlive(value)
	return err
}
