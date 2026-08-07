//go:build darwin && arm64

package swiftcall

import (
	"errors"
	"runtime"
	"unsafe"
)

const maxArguments = 7

type callArgs struct {
	fn         uintptr
	self       uintptr
	resultPtr  uintptr
	a          [maxArguments]uintptr
	r1, r2, r3 uintptr
	err        uintptr
}

//go:linkname runtime_cgocall runtime.cgocall
func runtime_cgocall(fn uintptr, arg unsafe.Pointer) int32

var swiftcallABI0 uintptr

// Call invokes a Swift symbol with self placed in x20 and x21 zeroed.
func Call(fn, self uintptr, args *[maxArguments]uintptr, arguments int) (r1, r2, r3, swiftErr uintptr, err error) {
	return CallIndirect(fn, self, 0, args, arguments)
}

// CallIndirect invokes a Swift symbol with self in x20, resultPtr in x8, and x21 zeroed.
//
// Only the argument block is pinned. Any Go memory an argument or resultPtr
// addresses must be pinned and kept alive by the caller; see the package doc.
func CallIndirect(fn, self, resultPtr uintptr, args *[maxArguments]uintptr, arguments int) (r1, r2, r3, swiftErr uintptr, err error) {
	if fn == 0 {
		return 0, 0, 0, 0, errors.New("nil Swift target")
	}
	if arguments < 0 || arguments > maxArguments {
		return 0, 0, 0, 0, errors.New("swiftcall supports 0 to 7 arguments")
	}
	if arguments != 0 && args == nil {
		return 0, 0, 0, 0, errors.New("nil arguments pointer")
	}
	c := &callArgs{fn: fn, self: self, resultPtr: resultPtr}
	if args != nil {
		c.a = *args
	}
	var pinner runtime.Pinner
	pinner.Pin(c)
	runtime_cgocall(swiftcallABI0, unsafe.Pointer(c))
	pinner.Unpin()
	return c.r1, c.r2, c.r3, c.err, nil
}
