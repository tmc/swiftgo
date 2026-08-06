//go:build darwin || linux

package swiftruntime

import (
	"errors"
	"fmt"
	"sync"

	"github.com/ebitengine/purego"
)

// A Demangler is the toolchain's libswiftDemangle. Unlike [Runtime.Demangle]
// it also reports the simplified name and the module name, at the cost of
// requiring an installed toolchain. Its methods are safe for concurrent use.
type Demangler struct {
	mu    sync.Mutex
	api   demangleLibrary
	close sync.Once
}

func openDemangleLibrary(path string) (*Demangler, error) {
	lib, err := purego.Dlopen(path, purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		return nil, fmt.Errorf("open libswiftDemangle %s: %w", path, err)
	}
	d := &Demangler{api: demangleLibrary{lib: lib}}
	if err := d.api.bind(); err != nil {
		purego.Dlclose(lib)
		return nil, err
	}
	return d, nil
}

// Close releases the demangler's dylib. It is safe to call more than once.
func (d *Demangler) Close() {
	if d == nil {
		return
	}
	d.close.Do(func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		purego.Dlclose(d.api.lib)
		d.api = demangleLibrary{}
	})
}

// Name returns the full demangled name, such as
// "Swift.Array.append(__owned A) -> ()".
func (d *Demangler) Name(mangled string) (string, error) {
	return d.call(d.api.demangledName, mangled, "demangled name")
}

// SimplifiedName returns the demangled name with argument labels, types, and
// other detail elided, such as "Swift.Array.append(_:)".
func (d *Demangler) SimplifiedName(mangled string) (string, error) {
	return d.call(d.api.simplifiedName, mangled, "simplified name")
}

// ModuleName returns the module a mangled symbol belongs to, such as "Swift".
func (d *Demangler) ModuleName(mangled string) (string, error) {
	return d.call(d.api.moduleName, mangled, "module name")
}

// IsSwiftSymbol reports whether mangled is a Swift symbol using the Swift
// calling convention.
func (d *Demangler) IsSwiftSymbol(mangled string) bool {
	if mangled == "" {
		return false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.api.swiftConvention == nil {
		return false
	}
	return d.api.swiftConvention(mangled) != 0
}

// call runs one libswiftDemangle entry point, growing the buffer once if the
// first attempt would have truncated. A zero length means the symbol is not
// Swift, which the entry points report as no output rather than an error.
func (d *Demangler) call(fn func(string, []byte, uint64) uint64, mangled, what string) (string, error) {
	if mangled == "" {
		return "", errors.New("empty symbol")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if fn == nil {
		return "", fmt.Errorf("libswiftDemangle does not provide the %s", what)
	}
	buf := make([]byte, 256)
	n := fn(mangled, buf, uint64(len(buf)))
	if n == 0 {
		return "", fmt.Errorf("%s of %q: %w", what, mangled, ErrNotSwiftSymbol)
	}
	if n+1 > uint64(len(buf)) {
		buf = make([]byte, n+1)
		n = fn(mangled, buf, uint64(len(buf)))
		if n == 0 {
			return "", fmt.Errorf("%s of %q: %w", what, mangled, ErrNotSwiftSymbol)
		}
		if n+1 > uint64(len(buf)) {
			return "", fmt.Errorf("%s of %q: libswiftDemangle wants %d bytes after a %d-byte buffer", what, mangled, n+1, len(buf))
		}
	}
	return string(buf[:n]), nil
}

// ErrNotSwiftSymbol reports that libswiftDemangle produced no output for a
// symbol, which it does for anything that is not a Swift symbol.
var ErrNotSwiftSymbol = errors.New("not a Swift symbol")
