//go:build darwin && arm64

package swiftui

import "unsafe"

// foreignPointer converts an address returned by a native API into a Go
// pointer for the duration of the operation that owns that address.
func foreignPointer(address uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&address))
}
