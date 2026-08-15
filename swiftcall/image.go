package swiftcall

import (
	"errors"
	"fmt"
	"sync/atomic"

	"github.com/tmc/swiftgo/internal/dl"
)

// The errors a generated package's handle contract reports. They are named
// here rather than in each generated package so that a caller can test for
// them across packages, and so that a generated call site cannot invent a
// spelling of its own.
var (
	// ErrClosed is reported by an operation whose handle has been closed,
	// and by an operation on a value whose owning handle has been closed.
	ErrClosed = errors.New("handle closed")

	// ErrForeignHandle is reported when a value created by one handle is
	// passed to another.
	ErrForeignHandle = errors.New("value belongs to another handle")
)

// opens counts the images this process has opened.
var opens atomic.Int64

// OpenCount reports how many times [Open] has been called in this process.
//
// It exists for one assertion a generated package makes about itself: that
// importing it opens nothing. A test reads the count before opening a handle,
// and a non-zero reading is init-time loading, which the handle contract
// forbids.
func OpenCount() int64 { return opens.Load() }

// An Image is a loaded dynamic library that symbols are resolved against.
//
// It exists so that generated packages, which live outside this module and so
// cannot import internal/dl, can name the two operations they need. It adds
// nothing to the loader beyond a name and an error.
//
// The zero value is not usable; obtain one from [Open].
type Image struct {
	handle uintptr
}

// Open loads the library at path and keeps it loaded for the life of the
// process.
//
// There is no Close. An address returned by [Image.Symbol] stays valid only
// while the image is mapped, and nothing here tracks which addresses a caller
// still holds, so unloading would leave call sites pointing into unmapped
// memory. A process that no longer wants the library exits.
func Open(path string) (*Image, error) {
	h, err := dl.Dlopen(path, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		return nil, fmt.Errorf("open image: %w", err)
	}
	opens.Add(1)
	return &Image{handle: h}, nil
}

// Symbol returns the address of name in the image.
//
// The name is the mangled symbol, without the leading underscore the assembler
// prints: "$s12swiftfixture3addyS2i_SitF", not "_$s...".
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
