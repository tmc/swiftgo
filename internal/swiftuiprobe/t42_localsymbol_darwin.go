//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"unsafe"

	"github.com/tmc/swiftgo/internal/dl"
)

// t42LocalSymbol resolves a NON-EXPORTED (local) symbol from an already-loaded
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
	t42MhMagic64    = 0xfeedfacf
	t42LCSegment64  = 0x19
	t42LCSymtab     = 0x2
	t42Nlist64Size  = 16
	t42SymNameMax   = 512
	t42TextSegName  = "__TEXT"
	t42NTypeMaskPext = 0xe0 // N_PEXT: symbols stripped from export tables
)

func u32(p uintptr) uint32 { return binary.LittleEndian.Uint32(unsafeBytes(p, 4)) }

func unsafeBytes(p uintptr, n int) []byte {
	return (*(*[1 << 30]byte)(unsafe.Pointer(p)))[:n:n]
}

// t42ImageSlide returns load address minus preferred vmaddr of __TEXT.
func t42ImageSlide(header uintptr) (slide uintptr, err error) {
	if u32(header) != t42MhMagic64 {
		return 0, fmt.Errorf("not a 64-bit Mach-O header at %#x", header)
	}
	ncmds := u32(header + 16)
	cmds := header + 32
	var textVmaddr, textFileOffset uintptr
	for i := uintptr(0); i < uintptr(ncmds); i++ {
		cmd := u32(cmds)
		cmdsize := uintptr(u32(cmds + 4))
		if cmd == t42LCSegment64 {
			segname := unsafeBytes(cmds+8, 16)
			vmaddr := uintptr(binary.LittleEndian.Uint64(unsafeBytes(cmds+24, 8)))
			fileoff := uintptr(binary.LittleEndian.Uint64(unsafeBytes(cmds+32, 8)))
			if bytes.Equal(segname[:len(t42TextSegName)], []byte(t42TextSegName)) {
				textVmaddr, textFileOffset = vmaddr, fileoff
			}
		}
		cmds += cmdsize
	}
	slide = header - textVmaddr
	// stroff/symoff live in file-offset space; for these dylibs file offset of
	// __TEXT is 0, so the same slide applies. Verify rather than assume.
	if textFileOffset != 0 {
		return 0, fmt.Errorf("__TEXT file offset %d != 0; slide arithmetic unproven", textFileOffset)
	}
	return slide, nil
}

// t42LocalSymbol finds name (WITHOUT the darwin leading underscore) in the
// loaded image identified by the dlopen handle and returns its absolute
// address.
func t42LocalSymbol(t testT, handle uintptr, mangled string) uintptr {
	t.Helper()
	header := handle
	slide, err := t42ImageSlide(header)
	if err != nil {
		t.Fatalf("t42LocalSymbol: %v", err)
	}
	if u32(header) != t42MhMagic64 {
		t.Fatal("unreachable")
	}
	ncmds := u32(header + 16)
	cmds := header + 32
	want := append([]byte{'_'}, []byte(mangled)...)
	for i := uintptr(0); i < uintptr(ncmds); i++ {
		cmd := u32(cmds)
		cmdsize := uintptr(u32(cmds + 4))
		if cmd == t42LCSymtab {
			symoff := int32(binary.LittleEndian.Uint32(unsafeBytes(cmds+8, 4)))
			nsyms := int(binary.LittleEndian.Uint32(unsafeBytes(cmds+12, 4)))
			stroff := int32(binary.LittleEndian.Uint32(unsafeBytes(cmds+16, 4)))
			strsize := int(binary.LittleEndian.Uint32(unsafeBytes(cmds+20, 4)))
			syms := header + uintptr(symoff)
			strs := header + uintptr(stroff)
			_ = strsize
			for j := 0; j < nsyms; j++ {
				n := syms + uintptr(j*t42Nlist64Size)
				nstrx := int32(binary.LittleEndian.Uint32(unsafeBytes(n, 4)))
				nvalue := binary.LittleEndian.Uint64(unsafeBytes(n+8, 8))
				if nstrx <= 0 || int(nstrx) >= strsize {
					continue
				}
				sp := strs + uintptr(nstrx)
				lim := t42SymNameMax
				if int(strsize)-int(nstrx) < lim {
					lim = strsize - int(nstrx)
				}
				sb := unsafeBytes(sp, lim)
				if k := bytes.IndexByte(sb, 0); k >= 0 {
					sb = sb[:k]
				}
				if bytes.Equal(sb, want) {
					return uintptr(nvalue) + slide
				}
			}
		}
		cmds += cmdsize
	}
	return 0
}

// t42OpenBridgeHandle returns the dlopen handle of the oracle bridge so local
// symbols can be walked.
func t42OpenBridgeHandle(t testT) uintptr {
	t.Helper()
	h, err := dl.Dlopen(bridgePath(t), dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatalf("dlopen bridge: %v", err)
	}
	return h
}

func t42MustLocalSymbol(t testT, handle uintptr, mangled string) uintptr {
	t.Helper()
	a := t42LocalSymbol(t, handle, mangled)
	if a == 0 {
		t.Fatalf("local symbol %s not found in bridge symtab (HARNESS-FAIL bucket)", mangled)
	}
	return a
}
