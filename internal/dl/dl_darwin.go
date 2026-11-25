//go:build darwin

package dl

import (
	"errors"
	"fmt"
	"unsafe"
)

const (
	RTLD_LAZY    = 0x1
	RTLD_NOW     = 0x2
	RTLD_LOCAL   = 0x4
	RTLD_GLOBAL  = 0x8
	RTLD_DEFAULT = ^uintptr(1) // -2
)

// Standard C dlopen, dlsym, dlclose from libSystem.B.dylib

//go:cgo_import_dynamic _ _ "/usr/lib/libSystem.B.dylib"
//go:cgo_import_dynamic libc_dlopen dlopen "/usr/lib/libSystem.B.dylib"
//go:cgo_import_dynamic libc_dlsym dlsym "/usr/lib/libSystem.B.dylib"
//go:cgo_import_dynamic libc_dlclose dlclose "/usr/lib/libSystem.B.dylib"
//go:cgo_import_dynamic libc_dlerror dlerror "/usr/lib/libSystem.B.dylib"
//go:linkname libc_dlopen libc_dlopen
//go:linkname libc_dlsym libc_dlsym
//go:linkname libc_dlclose libc_dlclose
//go:linkname libc_dlerror libc_dlerror

type tramp struct{}

var (
	libc_dlopen  tramp
	libc_dlsym   tramp
	libc_dlclose tramp
	libc_dlerror tramp
)

//go:linkname syscall_syscall6 syscall.syscall6
func syscall_syscall6(fn, a1, a2, a3, a4, a5, a6 uintptr) (r1, r2, err uintptr)

func Dlopen(path string, flags int) (uintptr, error) {
	var cpath *byte
	if path != "" {
		b := append([]byte(path), 0)
		cpath = &b[0]
	}
	h, _, _ := syscall_syscall6(uintptr(unsafe.Pointer(&libc_dlopen)), uintptr(unsafe.Pointer(cpath)), uintptr(flags), 0, 0, 0, 0)
	if h == 0 {
		return 0, fmt.Errorf("dlopen %s: %w", path, dlerror())
	}
	return h, nil
}

func Dlsym(handle uintptr, name string) (uintptr, error) {
	if name == "" {
		return 0, errors.New("empty symbol name")
	}
	b := append([]byte(name), 0)
	sym, _, _ := syscall_syscall6(uintptr(unsafe.Pointer(&libc_dlsym)), handle, uintptr(unsafe.Pointer(&b[0])), 0, 0, 0, 0)
	if sym == 0 {
		return 0, fmt.Errorf("dlsym %s: %w", name, dlerror())
	}
	return sym, nil
}

func Dlclose(handle uintptr) error {
	r, _, _ := syscall_syscall6(uintptr(unsafe.Pointer(&libc_dlclose)), handle, 0, 0, 0, 0, 0)
	if r != 0 {
		return dlerror()
	}
	return nil
}

func dlerror() error {
	errPtr, _, _ := syscall_syscall6(uintptr(unsafe.Pointer(&libc_dlerror)), 0, 0, 0, 0, 0, 0)
	if errPtr == 0 {
		return errors.New("unknown error")
	}
	p := rawPointer(errPtr)
	var n int
	for *(*byte)(unsafe.Add(p, n)) != 0 {
		n++
	}
	return errors.New(string(unsafe.Slice((*byte)(p), n)))
}

// rawPointer converts an ABI pointer word to an unsafe.Pointer without pointer
// arithmetic from nil, which -race's checkptr rejects for Go heap addresses.
func rawPointer(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}
