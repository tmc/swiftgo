//go:build darwin

package machoexport

import (
	"cmp"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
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

// Image identifies an already-loaded 64-bit Mach-O image in dyld by its
// in-memory mach_header_64 address and ASLR slide. Locating an Image while the
// process working directory still matches a relative library path allows lazy
// export-trie reads to succeed even after os.Chdir.
type Image struct {
	path   string
	header uintptr
	slide  int64
}

// FindImage locates the already-loaded 64-bit Mach-O image for path without
// parsing its export trie.
func FindImage(path string) (Image, error) {
	if path == "" {
		return Image{}, errors.New("machoexport: empty image path")
	}
	if err := initDyld(); err != nil {
		return Image{}, err
	}
	header, slide, err := findLoadedImage(path)
	if err != nil {
		return Image{}, err
	}
	return Image{path: path, header: header, slide: slide}, nil
}

// ReadExports reads img's in-memory export trie and returns all exported
// symbols whose raw trie name starts with prefix, sorted by Name.
func (img Image) ReadExports(prefix string) ([]Export, error) {
	if img.header == 0 {
		return nil, errors.New("machoexport: empty image")
	}

	hdrBytes := copyForeignBytes(img.header, machHeader64Size)
	ncmds, sizeofcmds, err := parseMachO64Header(hdrBytes)
	if err != nil {
		return nil, fmt.Errorf("machoexport: %s: %w", img.path, err)
	}
	cmds := copyForeignBytes(img.header+machHeader64Size, int(sizeofcmds))
	layout, err := parseMachO64LoadCommands(cmds, ncmds)
	if err != nil {
		return nil, fmt.Errorf("machoexport: %s: %w", img.path, err)
	}

	trieAddr, trieSize, err := layout.trieAddress(img.header, img.slide)
	if err != nil {
		return nil, fmt.Errorf("machoexport: %s: %w", img.path, err)
	}
	if trieSize == 0 {
		return nil, nil
	}

	trieBuf := copyForeignBytes(trieAddr, trieSize)
	exports, err := ParseTrie(trieBuf, prefix)
	if err != nil {
		return nil, fmt.Errorf("machoexport: %s: %w", img.path, err)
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
		exports[i].Address = img.header + uintptr(exports[i].Offset)
	}
	return exports, nil
}

// ReadImage locates the already-loaded 64-bit Mach-O image for path, reads its
// in-memory export trie, and returns all exported symbols whose raw trie name
// starts with prefix, sorted by Name.
//
// ReadImage matches both on-disk dynamic libraries (including symlinks) and
// libraries residing in the dyld shared cache. Normal exports have Address
// populated with their resolved runtime address; re-exports and
// stub-and-resolver entries leave Address set to 0.
// Reexports returns the LC_REEXPORT_DYLIB install paths declared by img.
func (img Image) Reexports() ([]string, error) {
	if img.header == 0 {
		return nil, errors.New("machoexport: empty image")
	}
	hdrBytes := copyForeignBytes(img.header, machHeader64Size)
	ncmds, sizeofcmds, err := parseMachO64Header(hdrBytes)
	if err != nil {
		return nil, fmt.Errorf("machoexport: %s: %w", img.path, err)
	}
	cmds := copyForeignBytes(img.header+machHeader64Size, int(sizeofcmds))
	paths, err := parseMachO64Reexports(cmds, ncmds)
	if err != nil {
		return nil, fmt.Errorf("machoexport: %s: %w", img.path, err)
	}
	return paths, nil
}

// ReadExportsWithReexports reads exports matching prefix from img and
// recursively from every loaded LC_REEXPORT_DYLIB image it re-exports.
// Earlier images win on duplicate symbol names; unloaded re-exports are
// skipped gracefully. The returned slice is sorted by Name.
func (img Image) ReadExportsWithReexports(prefix string) ([]Export, error) {
	if img.header == 0 {
		return nil, errors.New("machoexport: empty image")
	}
	visited := map[uintptr]struct{}{img.header: {}}
	queue := []Image{img}
	seenName := make(map[string]struct{})
	var all []Export

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]

		exports, err := cur.ReadExports(prefix)
		if err != nil {
			if cur.header == img.header {
				return nil, err
			}
			continue
		}
		for _, exp := range exports {
			if _, dup := seenName[exp.Name]; dup {
				continue
			}
			seenName[exp.Name] = struct{}{}
			all = append(all, exp)
		}

		reexports, err := cur.Reexports()
		if err != nil {
			continue
		}
		for _, rp := range reexports {
			rimg, err := FindImage(rp)
			if err != nil || rimg.header == 0 {
				continue
			}
			if _, ok := visited[rimg.header]; ok {
				continue
			}
			visited[rimg.header] = struct{}{}
			queue = append(queue, rimg)
		}
	}

	slices.SortFunc(all, func(a, b Export) int {
		return cmp.Compare(a.Name, b.Name)
	})
	return all, nil
}

// SectionAddress locates the in-memory address and byte size of section
// (segName, sectName) in img (for example "__TEXT", "__swift5_proto").
// It returns ok=false with a nil error when the image has no such section.
func (img Image) SectionAddress(segName, sectName string) (addr uintptr, size uint64, ok bool, err error) {
	if img.header == 0 {
		return 0, 0, false, errors.New("machoexport: empty image")
	}
	hdrBytes := copyForeignBytes(img.header, machHeader64Size)
	ncmds, sizeofcmds, err := parseMachO64Header(hdrBytes)
	if err != nil {
		return 0, 0, false, fmt.Errorf("machoexport: %s: %w", img.path, err)
	}
	cmds := copyForeignBytes(img.header+machHeader64Size, int(sizeofcmds))
	vmaddr, sz, found, err := parseMachO64Section(cmds, ncmds, segName, sectName)
	if err != nil {
		return 0, 0, false, fmt.Errorf("machoexport: %s: %w", img.path, err)
	}
	if !found {
		return 0, 0, false, nil
	}
	return uintptr(int64(vmaddr) + img.slide), sz, true, nil
}

func ReadImage(path, prefix string) ([]Export, error) {
	img, err := FindImage(path)
	if err != nil {
		return nil, err
	}
	return img.ReadExports(prefix)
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
	src := unsafe.Slice((*byte)(rawPointer(addr)), n)
	copy(dst, src)
	return dst
}

// readCString copies a NUL-terminated C string from foreign memory into a Go
// string.
func readCString(addr uintptr) string {
	if addr == 0 {
		return ""
	}
	p := rawPointer(addr)
	var n int
	for *(*byte)(unsafe.Add(p, n)) != 0 {
		n++
	}
	return string(unsafe.Slice((*byte)(p), n))
}

// rawPointer converts an ABI pointer word to an unsafe.Pointer without pointer
// arithmetic from nil, which -race's checkptr rejects for Go heap addresses.
func rawPointer(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}
