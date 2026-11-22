//go:build darwin

package machoexport

import (
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/internal/dl"
)

const rtldNoload = 0x10 // RTLD_NOLOAD from <dlfcn.h>

var dyld struct {
	once        sync.Once
	err         error
	imageCount  func() uint32
	imageName   func(uint32) uintptr
	imageHeader func(uint32) uintptr
	imageSlide  func(uint32) int64
}

func initDyld() error {
	dyld.once.Do(func() {
		lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			dyld.err = fmt.Errorf("machoexport: dlopen libSystem: %w", err)
			return
		}
		purego.RegisterLibFunc(&dyld.imageCount, lib, "_dyld_image_count")
		purego.RegisterLibFunc(&dyld.imageName, lib, "_dyld_get_image_name")
		purego.RegisterLibFunc(&dyld.imageHeader, lib, "_dyld_get_image_header")
		purego.RegisterLibFunc(&dyld.imageSlide, lib, "_dyld_get_image_vmaddr_slide")
	})
	return dyld.err
}

// ReadImage locates the already-loaded 64-bit Mach-O image for path, reads its
// in-memory export trie, and returns all exported symbols whose raw trie name
// starts with prefix, sorted by Name.
//
// ReadImage matches both on-disk dynamic libraries (including symlinks) and
// libraries residing in the dyld shared cache. Normal exports have Address
// populated with their resolved runtime address; re-exports and
// stub-and-resolver entries leave Address set to 0.
func ReadImage(path, prefix string) ([]Export, error) {
	if path == "" {
		return nil, errors.New("machoexport: empty image path")
	}
	if err := initDyld(); err != nil {
		return nil, err
	}

	header, slide, err := findLoadedImage(path)
	if err != nil {
		return nil, err
	}

	hdrBytes := copyForeignBytes(header, machHeader64Size)
	ncmds, sizeofcmds, err := parseMachO64Header(hdrBytes)
	if err != nil {
		return nil, fmt.Errorf("machoexport: %s: %w", path, err)
	}
	cmds := copyForeignBytes(header+machHeader64Size, int(sizeofcmds))
	layout, err := parseMachO64LoadCommands(cmds, ncmds)
	if err != nil {
		return nil, fmt.Errorf("machoexport: %s: %w", path, err)
	}

	trieAddr, trieSize, err := layout.trieAddress(header, slide)
	if err != nil {
		return nil, fmt.Errorf("machoexport: %s: %w", path, err)
	}
	if trieSize == 0 {
		return nil, nil
	}

	trieBuf := copyForeignBytes(trieAddr, trieSize)
	exports, err := ParseTrie(trieBuf, prefix)
	if err != nil {
		return nil, fmt.Errorf("machoexport: %s: %w", path, err)
	}

	for i := range exports {
		if exports[i].Reexport || exports[i].StubAndResolver {
			exports[i].Address = 0
			continue
		}
		if exports[i].Flags&exportFlagKindMask == exportFlagKindAbsolute {
			exports[i].Address = uintptr(exports[i].Offset)
			continue
		}
		exports[i].Address = header + uintptr(exports[i].Offset)
	}
	return exports, nil
}

func findLoadedImage(path string) (header uintptr, slide int64, err error) {
	cleanPath := filepath.Clean(path)
	realPath, realErr := resolveRealPath(path)

	count := dyld.imageCount()

	// Fast path: direct string match against the requested path, its cleaned
	// form, or its canonical on-disk path. Avoids dlopen probes in the common
	// case for both shared-cache paths and canonical on-disk dylibs.
	for i := range count {
		namePtr := dyld.imageName(i)
		if namePtr == 0 {
			continue
		}
		name := readCString(namePtr)
		if name == path || name == cleanPath || (realErr == nil && name == realPath) {
			hdr := dyld.imageHeader(i)
			if hdr == 0 {
				continue
			}
			return hdr, dyld.imageSlide(i), nil
		}
	}

	// Slow path: match via RTLD_NOLOAD handle equality. This resolves
	// framework symlinks inside the dyld shared cache (where EvalSymlinks fails
	// because the files do not exist on disk) as well as aliased on-disk
	// symlinks whose recorded dyld path differs from realPath.
	targetHandle, err := dl.Dlopen(path, dl.RTLD_LAZY|rtldNoload)
	if err != nil || targetHandle == 0 {
		return 0, 0, fmt.Errorf("machoexport: loaded image %q not found", path)
	}
	defer func() { _ = dl.Dlclose(targetHandle) }()

	// Re-read image count in case images were loaded concurrently.
	count = dyld.imageCount()
	for i := range count {
		namePtr := dyld.imageName(i)
		if namePtr == 0 {
			continue
		}
		name := readCString(namePtr)
		if h, err := dl.Dlopen(name, dl.RTLD_LAZY|rtldNoload); err == nil && h != 0 {
			_ = dl.Dlclose(h)
			if h == targetHandle {
				if hdr := dyld.imageHeader(i); hdr != 0 {
					return hdr, dyld.imageSlide(i), nil
				}
			}
		}
		if realErr == nil {
			if candReal, err := resolveRealPath(name); err == nil && candReal == realPath {
				if hdr := dyld.imageHeader(i); hdr != 0 {
					return hdr, dyld.imageSlide(i), nil
				}
			}
		}
	}

	return 0, 0, fmt.Errorf("machoexport: loaded image %q not found in dyld image list", path)
}

func resolveRealPath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(abs)
}

// copyForeignBytes copies n bytes from the foreign address addr into a newly
// allocated Go byte slice.
func copyForeignBytes(addr uintptr, n int) []byte {
	if n <= 0 {
		return nil
	}
	dst := make([]byte, n)
	src := unsafe.Slice((*byte)(unsafe.Add(nil, addr)), n)
	copy(dst, src)
	return dst
}

// readCString copies a NUL-terminated C string from foreign memory into a Go
// string.
func readCString(addr uintptr) string {
	if addr == 0 {
		return ""
	}
	p := unsafe.Add(nil, addr)
	var n int
	for *(*byte)(unsafe.Add(p, n)) != 0 {
		n++
	}
	return string(unsafe.Slice((*byte)(p), n))
}
