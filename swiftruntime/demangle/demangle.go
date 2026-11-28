//go:build darwin || linux

package demangle

import (
	"errors"
	"fmt"
	"io"
	"runtime"
	"strings"
	"sync"
	"unsafe"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
)

var _ io.Closer = (*Demangler)(nil)

// ErrNotSwiftSymbol reports that libswiftDemangle produced no output for a
// symbol, which it does for anything that is not a Swift symbol.
var ErrNotSwiftSymbol = errors.New("not a Swift symbol")

// demangleLibrary mirrors the toolchain's libswiftDemangle. Each entry point
// writes at most length bytes into out and returns the length of the full
// demangled name, excluding the terminating NUL.
type demangleLibrary struct {
	lib             uintptr
	demangledName   uintptr
	simplifiedName  uintptr
	moduleName      uintptr
	swiftConvention uintptr
}

func (l *demangleLibrary) bind() error {
	var missing []string
	reg := func(fptr *uintptr, name string) {
		ptr, _ := dl.Dlsym(l.lib, name)
		if ptr == 0 {
			missing = append(missing, name)
			return
		}
		*fptr = ptr
	}
	reg(&l.demangledName, "swift_demangle_getDemangledName")
	reg(&l.simplifiedName, "swift_demangle_getSimplifiedDemangledName")
	reg(&l.moduleName, "swift_demangle_getModuleName")
	reg(&l.swiftConvention, "swift_demangle_hasSwiftCallingConvention")
	if len(missing) > 0 {
		return fmt.Errorf("bind libswiftDemangle: missing required symbols: %s", strings.Join(missing, ", "))
	}
	return nil
}

// A Demangler wraps the toolchain's libswiftDemangle library. The zero value
// is not usable; call [Open] or [OpenPath], and release the handle with
// [Demangler.Close]. Its methods are safe for concurrent use.
type Demangler struct {
	mu    sync.Mutex
	api   demangleLibrary
	close sync.Once
}

func openLibrary(path string) (*Demangler, error) {
	lib, err := dl.Dlopen(path, dl.RTLD_LAZY|dl.RTLD_LOCAL)
	if err != nil {
		return nil, fmt.Errorf("open libswiftDemangle %s: %w", path, err)
	}
	d := &Demangler{api: demangleLibrary{lib: lib}}
	if err := d.api.bind(); err != nil {
		dl.Dlclose(lib)
		return nil, err
	}
	return d, nil
}

// Close releases the demangler's dylib. It is safe to call more than once and
// implements [io.Closer].
func (d *Demangler) Close() error {
	if d == nil {
		return nil
	}
	var closeErr error
	d.close.Do(func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		if d.api.lib != 0 {
			if err := dl.Dlclose(d.api.lib); err != nil {
				closeErr = fmt.Errorf("demangle: close libswiftDemangle: %w", err)
			}
		}
		d.api = demangleLibrary{}
	})
	return closeErr
}

// Name returns the full demangled name, such as
// "Swift.Array.append(__owned A) -> ()". It returns an error wrapping
// [ErrNotSwiftSymbol] if mangled is not a Swift symbol.
func (d *Demangler) Name(mangled string) (string, error) {
	return d.call(func(api *demangleLibrary) uintptr { return api.demangledName }, mangled, "demangled name")
}

// SimplifiedName returns the demangled name with argument labels, types, and
// other detail elided, such as "Swift.Array.append(_:)". It returns an error
// wrapping [ErrNotSwiftSymbol] if mangled is not a Swift symbol.
func (d *Demangler) SimplifiedName(mangled string) (string, error) {
	return d.call(func(api *demangleLibrary) uintptr { return api.simplifiedName }, mangled, "simplified name")
}

// ModuleName returns the module a mangled symbol belongs to, such as "Swift".
// It returns an error wrapping [ErrNotSwiftSymbol] if mangled is not a Swift
// symbol.
func (d *Demangler) ModuleName(mangled string) (string, error) {
	return d.call(func(api *demangleLibrary) uintptr { return api.moduleName }, mangled, "module name")
}

// maxDemangledBytes caps the buffer allocated in response to a length reported
// by libswiftDemangle, guarding against overflow in n+1 and pathological inputs.
const maxDemangledBytes = 4 << 20

// IsSwiftSymbol reports whether mangled is a Swift symbol using the Swift
// calling convention.
func (d *Demangler) IsSwiftSymbol(mangled string) bool {
	if d == nil || mangled == "" || strings.IndexByte(mangled, 0) >= 0 {
		return false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.api.swiftConvention == 0 {
		return false
	}
	r, err := func() (int32, error) {
		b := append([]byte(mangled), 0)
		var pinner runtime.Pinner
		pinner.Pin(&b[0])
		defer pinner.Unpin()
		args := [7]uintptr{uintptr(unsafe.Pointer(&b[0]))}
		r1, _, _, _, err := swiftcall.Call(d.api.swiftConvention, 0, &args, 1)
		runtime.KeepAlive(b)
		return int32(r1), err
	}()
	return err == nil && r != 0
}

// call runs one libswiftDemangle entry point, growing the buffer once if the
// first attempt would have truncated. A zero length means the symbol is not
// Swift, which the entry points report as no output rather than an error.
func (d *Demangler) call(selectFn func(*demangleLibrary) uintptr, mangled, what string) (string, error) {
	if d == nil {
		return "", errors.New("demangler is nil")
	}
	if mangled == "" {
		return "", errors.New("empty symbol")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.api.lib == 0 {
		return "", errors.New("demangler is closed")
	}
	if strings.IndexByte(mangled, 0) >= 0 {
		return "", fmt.Errorf("%s of %q: %w", what, mangled, ErrNotSwiftSymbol)
	}
	fn := selectFn(&d.api)
	if fn == 0 {
		return "", fmt.Errorf("libswiftDemangle does not provide the %s", what)
	}
	// into pins both the mangled name libswiftDemangle reads and the buffer it
	// writes into: swiftcall pins only the argument block, not the memory the
	// uintptr arguments point at.
	into := func(buf []byte) (uint64, error) {
		b := append([]byte(mangled), 0)
		var pinner runtime.Pinner
		pinner.Pin(unsafe.SliceData(b))
		pinner.Pin(unsafe.SliceData(buf))
		defer pinner.Unpin()
		args := [7]uintptr{uintptr(unsafe.Pointer(unsafe.SliceData(b))), uintptr(unsafe.Pointer(unsafe.SliceData(buf))), uintptr(len(buf))}
		r1, _, _, _, err := swiftcall.Call(fn, 0, &args, 3)
		runtime.KeepAlive(b)
		runtime.KeepAlive(buf)
		return uint64(r1), err
	}
	buf := make([]byte, 256)
	n, err := into(buf)
	if err != nil {
		return "", fmt.Errorf("%s of %q: %w", what, mangled, err)
	}
	if n == 0 {
		return "", fmt.Errorf("%s of %q: %w", what, mangled, ErrNotSwiftSymbol)
	}
	if n >= maxDemangledBytes {
		return "", fmt.Errorf("%s of %q: demangled length %d exceeds limit %d", what, mangled, n, maxDemangledBytes)
	}
	if n+1 > uint64(len(buf)) {
		buf = make([]byte, n+1)
		n, err = into(buf)
		if err != nil {
			return "", fmt.Errorf("%s of %q: %w", what, mangled, err)
		}
		if n == 0 {
			return "", fmt.Errorf("%s of %q: %w", what, mangled, ErrNotSwiftSymbol)
		}
		if n >= maxDemangledBytes || n+1 > uint64(len(buf)) {
			return "", fmt.Errorf("%s of %q: libswiftDemangle wants %d bytes after a %d-byte buffer", what, mangled, n+1, len(buf))
		}
	}
	return string(buf[:n]), nil
}
