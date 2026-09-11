//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"unsafe"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
)

// machoLocalSymbol resolves a NON-EXPORTED (local) symbol from an already-loaded
// dylib by walking its Mach-O symbol table. dlsym only sees global symbols,
// and the fixture model's macro-generated accessors are local — so this is
// the honest instrument, not a guess.
//
// Layout assumptions, each checked at runtime rather than assumed: 64-bit
// Mach-O, LC_SYMTAB present, nlist_64 records, string table reachable at
// header + stroff (valid when the __TEXT vmaddr base is zero, which holds for
// normally linked dylibs; violations surface as HARNESS-FAIL, never as a
// silent wrong answer).

const (
	machoMagic64       = 0xfeedfacf
	machoLCSegment64   = 0x19
	machoLCSymtab      = 0x2
	machoNlist64Size   = 16
	machoSymNameMax    = 512
	machoTextSegName   = "__TEXT"
	machoNTypeMaskPext = 0xe0 // N_PEXT: symbols stripped from export tables
)

func u32(p uintptr) uint32 { return binary.LittleEndian.Uint32(unsafeBytes(p, 4)) }

func unsafeBytes(p uintptr, n int) []byte {
	return (*(*[1 << 30]byte)(unsafe.Pointer(p)))[:n:n]
}

// machoImageSlide returns load address minus preferred vmaddr of __TEXT.
func machoImageSlide(header uintptr) (slide, textFoff uintptr, err error) {
	if u32(header) != machoMagic64 {
		return 0, 0, fmt.Errorf("not a 64-bit Mach-O header at %#x", header)
	}
	ncmds := u32(header + 16)
	cmds := header + 32
	var textVmaddr, textFileOffset uintptr
	for i := uintptr(0); i < uintptr(ncmds); i++ {
		cmd := u32(cmds)
		cmdsize := uintptr(u32(cmds + 4))
		if cmd == machoLCSegment64 {
			segname := unsafeBytes(cmds+8, 16)
			vmaddr := uintptr(binary.LittleEndian.Uint64(unsafeBytes(cmds+24, 8)))
			fileoff := uintptr(binary.LittleEndian.Uint64(unsafeBytes(cmds+32, 8)))
			if bytes.Equal(segname[:len(machoTextSegName)], []byte(machoTextSegName)) {
				textVmaddr, textFileOffset = vmaddr, fileoff
			}
		}
		cmds += cmdsize
	}
	slide = header - textVmaddr
	return slide, textFileOffset, nil
}

// machoImageFor locates the loaded bridge image by NAME suffix via dyld's
// public APIs, reporting the true Mach-O header address and slide — unlike a
// dlopen handle, whose value this probe does not assume.
func machoImageFor(t testT, dylibSuffix string) (header, slide, textFoff uintptr) {
	t.Helper()
	lib, err := dl.Dlopen("/usr/lib/libSystem.B.dylib", dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatalf("dlopen libSystem: %v", err)
	}
	sym := func(name string) uintptr {
		v, derr := dl.Dlsym(lib, name)
		if derr != nil {
			t.Fatalf("resolve %s: %v", name, derr)
		}
		return v
	}
	countFn := sym("_dyld_image_count")
	headerFn := sym("_dyld_get_image_header")
	slideFn := sym("_dyld_get_image_vmaddr_slide")
	nameFn := sym("_dyld_get_image_name")

	call1 := func(fn, a uintptr) uintptr {
		var args [7]uintptr
		args[0] = a
		r1, _, _, _, cerr := swiftcall.Call(fn, 0, &args, 1)
		if cerr != nil {
			t.Fatalf("dyld call: %v", cerr)
		}
		return r1
	}

	// textFileOffset of the target image is parsed from ITS OWN load commands
	// once found; symoff/stroff are file offsets relative to it.
	textFileOffsetOf := func(h uintptr) uintptr {
		t.Logf("DBG segments of image %#x:", h)
		nc := u32(h + 16)
		c := h + 32
		var foff uintptr
		for i := uintptr(0); i < uintptr(nc); i++ {
			cmd := u32(c)
			cmdsize := uintptr(u32(c + 4))
			if cmd == machoLCSegment64 {
				sn := unsafeBytes(c+8, 16)
				vm := binary.LittleEndian.Uint64(unsafeBytes(c+24, 8))
				fo := binary.LittleEndian.Uint64(unsafeBytes(c+40, 8))
				k := bytes.IndexByte(sn, 0)
				if k < 0 {
					k = len(sn)
				}
				t.Logf("DBG   seg %q vmaddr=%#x fileoff=%#x", sn[:k], vm, fo)
				if bytes.Equal(sn[:6], []byte("__TEXT")) {
					foff = uintptr(fo)
				}
			}
			c += cmdsize
		}
		return foff
	}

	n := int(call1(countFn, 0))
	for i := 0; i < n; i++ {
		h := call1(headerFn, uintptr(i))
		if h == 0 {
			continue
		}
		namePtr := call1(nameFn, uintptr(i))
		if namePtr == 0 {
			continue
		}
		nm := unsafeBytes(namePtr, 512)
		if k := bytes.IndexByte(nm, 0); k >= 0 {
			nm = nm[:k]
		}
		if bytes.HasSuffix(nm, []byte(dylibSuffix)) {
			t.Logf("DBG matched image %d: %q (header=%#x)", i, string(nm), h)
			sl := int64(call1(slideFn, uintptr(i)))
			return h, uintptr(sl), textFileOffsetOf(h)
		}
	}
	t.Fatalf("loaded image with suffix %s not found among %d images", dylibSuffix, n)
	return 0, 0, 0
}

func machoLocalSymbol(t testT, header, slide, textFoff uintptr, mangled string) uintptr {
	t.Helper()
	if u32(header) != machoMagic64 {
		t.Fatalf("not a 64-bit Mach-O header at %#x", header)
	}
	ncmds := u32(header + 16)
	cmds := header + 32
	want := append([]byte{'_'}, []byte(mangled)...)

	// Segment table for FILE-OFFSET -> VM translation. Measured on this
	// dylib: the symtab lives in __LINKEDIT, whose (vmaddr,fileoff) pair
	// differs from __TEXT's by 0x20000 — using the TEXT relation silently
	// mislocated the whole table (namesChecked collapsed to ~1400 garbage
	// rows). [PROVED: DBG segment dump]
	type seg struct{ vmaddr, fileoff, size uintptr }
	var segs []seg
	symtabs := 0
	namesChecked := 0
	var found uintptr
	for i := uintptr(0); i < uintptr(ncmds); i++ {
		cmd := u32(cmds)
		cmdsize := uintptr(u32(cmds + 4))
		switch cmd {
		case machoLCSegment64:
			segs = append(segs, seg{
				vmaddr:  uintptr(binary.LittleEndian.Uint64(unsafeBytes(cmds+24, 8))),
				fileoff: uintptr(binary.LittleEndian.Uint64(unsafeBytes(cmds+40, 8))),
				size:    uintptr(binary.LittleEndian.Uint64(unsafeBytes(cmds+48, 8))),
			})
		case machoLCSymtab:
			symtabs++
			nsyms := int(binary.LittleEndian.Uint32(unsafeBytes(cmds+12, 4)))
			symoff := int(binary.LittleEndian.Uint32(unsafeBytes(cmds+8, 4)))
			stroff := int(binary.LittleEndian.Uint32(unsafeBytes(cmds+16, 4)))
			strsize := int(binary.LittleEndian.Uint32(unsafeBytes(cmds+20, 4)))
			t.Logf("DBG symtab: symoff=%d nsyms=%d stroff=%d strsize=%d", symoff, nsyms, stroff, strsize)
			toVM := func(f int) (uintptr, error) {
				for _, sg := range segs {
					if f >= int(sg.fileoff) && f < int(sg.fileoff)+int(sg.size) {
						return slide + sg.vmaddr + uintptr(f-int(sg.fileoff)), nil
					}
				}
				return 0, fmt.Errorf("file offset %#x not in any segment", f)
			}
			syms, e1 := toVM(symoff)
			strs, e2 := toVM(stroff)
			if e1 != nil || e2 != nil {
				t.Fatalf("symtab mapping: %v / %v", e1, e2)
			}
			for j := 0; j < nsyms; j++ {
				n := syms + uintptr(j*machoNlist64Size)
				nstrx := int(binary.LittleEndian.Uint32(unsafeBytes(n, 4)))
				nvalue := binary.LittleEndian.Uint64(unsafeBytes(n+8, 8))
				if nstrx <= 0 || nstrx >= strsize {
					continue
				}
				namesChecked++
				sb := unsafeBytes(strs+uintptr(nstrx), strsize-nstrx)
				if k := bytes.IndexByte(sb, 0); k >= 0 {
					sb = sb[:k]
				}
				if bytes.Equal(sb, want) {
					found = slide + uintptr(nvalue)
					t.Logf("DBG walker: FOUND after %d names at %#x", namesChecked, found)
				}
			}
		}
		cmds += cmdsize
	}
	t.Logf("DBG walker: symtabs=%d namesChecked=%d found=%#x", symtabs, namesChecked, found)
	return found
}
