package swiftcall

import (
	"errors"
	"fmt"
	"sync/atomic"

	"github.com/tmc/swiftgo/internal/dl"
)

var (
	// ErrClosed is reported by an operation whose owning handle has been closed,
	// or on a value whose owning handle has been closed.
	ErrClosed = errors.New("handle closed")

	// ErrForeignHandle is reported when a value created by one handle is
	// passed to another.
	ErrForeignHandle = errors.New("value belongs to another handle")
)

// opens counts the images this process has opened.
var opens atomic.Int64

// OpenCount reports how many times [Open] has succeeded in this process.
func OpenCount() int64 { return opens.Load() }

// Image is a loaded dynamic library against which symbols can be resolved.
//
// The zero value is not usable; obtain one from [Open]. Its methods are safe
// for concurrent use.
type Image struct {
	handle uintptr
}

// Open loads the dynamic library at path (with RTLD_NOW|RTLD_GLOBAL) and keeps
// it mapped for the lifetime of the process. Images are not unloaded because
// symbol addresses returned by [Image.Symbol] remain in use across callers.
func Open(path string) (*Image, error) {
	h, err := dl.Dlopen(path, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		return nil, fmt.Errorf("open image: %w", err)
	}
	opens.Add(1)
	return &Image{handle: h}, nil
}

// Symbol resolves name in im and returns its address.
//
// Pass the mangled Swift symbol name without the Mach-O leading underscore
// (for example, "$sSS5countSivg", not "_$sSS5countSivg").
func (im *Image) Symbol(name string) (uintptr, error) {
	if im == nil || im.handle == 0 {
		return 0, fmt.Errorf("resolve %s: image not open", name)
	}
	addr, err := dl.Dlsym(im.handle, name)
	if err != nil {
		return 0, fmt.Errorf("resolve %s: %w", name, err)
	}
	return addr, nil
}
