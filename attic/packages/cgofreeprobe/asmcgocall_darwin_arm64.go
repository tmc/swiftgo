//go:build darwin && arm64 && swiftgoasmcgocall

package cgofreeprobe

import (
	"fmt"
	"reflect"
	"unsafe"

	"github.com/tmc/swiftgo/internal/dl"
)

// runtimeAsmcgocall invokes fn(arg) on the runtime's system stack.
//
//go:linkname runtimeAsmcgocall runtime.asmcgocall
func runtimeAsmcgocall(fn, arg unsafe.Pointer) int32

type callFrame struct {
	fn        uintptr
	arguments [3]uintptr
	result    uintptr
}

const (
	// Swift.Int metadata accessor.
	swiftIntMetadataSymbol = "$sSiN"
	// nominal type descriptor for SwiftUI.Binding.
	bindingDescriptorSymbol = "$s7SwiftUI7BindingVMn"
)

// asmCall invokes the function and stores its first register result in a
// callFrame. It has the C ABI expected by runtime.asmcgocall.
func asmCall()

func asmCallPC() unsafe.Pointer {
	return unsafe.Pointer(reflect.ValueOf(asmCall).Pointer())
}

func call3(fn uintptr, arguments ...uintptr) (uintptr, error) {
	if fn == 0 {
		return 0, fmt.Errorf("nil foreign function")
	}
	if len(arguments) > 3 {
		return 0, fmt.Errorf("foreign call has %d arguments, want at most 3", len(arguments))
	}
	frame := callFrame{fn: fn}
	copy(frame.arguments[:], arguments)
	if status := runtimeAsmcgocall(asmCallPC(), unsafe.Pointer(&frame)); status != 0 {
		return 0, fmt.Errorf("runtime.asmcgocall = %d", status)
	}
	return frame.result, nil
}

// Call0Runtime invokes a C-ABI leaf through runtime.asmcgocall.
func Call0Runtime(fn uintptr) (uintptr, error) {
	return call3(fn)
}

// Call3Runtime invokes a C-ABI function with three uintptr arguments through
// runtime.asmcgocall.
func Call3Runtime(fn, a0, a1, a2 uintptr) (uintptr, error) {
	return call3(fn, a0, a1, a2)
}

// GetpidRuntime resolves and calls getpid through runtime.asmcgocall.
func GetpidRuntime() (int, error) {
	h, err := dl.Dlopen("/usr/lib/libSystem.B.dylib", dl.RTLD_NOW)
	if err != nil {
		return 0, err
	}
	fn, err := dl.Dlsym(h, "getpid")
	if err != nil {
		return 0, err
	}
	pid, err := Call0Runtime(fn)
	if err != nil {
		return 0, err
	}
	if pid == 0 {
		return 0, fmt.Errorf("getpid returned zero")
	}
	return int(pid), nil
}

// BindingIntMetadata instantiates SwiftUI.Binding<Swift.Int> through the
// exported Swift runtime metadata entry. The argument vector lives through
// the call and is not retained by the runtime entry.
func BindingIntMetadata() (uintptr, error) {
	core, err := dl.Dlopen("/usr/lib/swift/libswiftCore.dylib", dl.RTLD_NOW)
	if err != nil {
		return 0, err
	}
	swiftUI, err := dl.Dlopen("/System/Library/Frameworks/SwiftUI.framework/SwiftUI", dl.RTLD_NOW)
	if err != nil {
		return 0, err
	}
	metadata, err := dl.Dlsym(core, "swift_getGenericMetadata")
	if err != nil {
		return 0, err
	}
	intMetadata, err := dl.Dlsym(core, swiftIntMetadataSymbol)
	if err != nil {
		return 0, err
	}
	descriptor, err := dl.Dlsym(swiftUI, bindingDescriptorSymbol)
	if err != nil {
		return 0, err
	}
	arguments := [1]uintptr{intMetadata}
	result, err := Call3Runtime(metadata, 0, uintptr(unsafe.Pointer(&arguments[0])), descriptor)
	if err != nil {
		return 0, fmt.Errorf("Binding<Int> metadata: %w", err)
	}
	if result == 0 {
		return 0, fmt.Errorf("Binding<Int> metadata is nil")
	}
	return result, nil
}
