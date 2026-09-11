//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"fmt"
	"testing"
	"unsafe"
)

// TestT33TrampolineRegisterUse gates the witness trampolines on the
// instructions they are actually made of. They are entered from Swift and
// tail-jump into a callback, so they run under the C register rules with no
// chance to restore anything: one instruction writing a callee-saved register
// would corrupt the Swift frame that called them, and the corruption would
// surface somewhere else entirely.
//
// R27 is the specific hazard. The Go assembler uses it as its temporary when
// it expands a load of a package symbol, and Go-compiled code may clobber it
// freely because Go's own ABI does not preserve it. `MOVD $·sym(SB), Rd`
// expands through Rd instead, which is why the trampolines are written that
// way — but "is written that way" is not evidence, so this decodes what the
// assembler emitted, at the address Swift will branch to.
//
// The decoder recognizes only the encodings these two stanzas are built from
// and fails on anything else. A trampoline that grew an instruction this does
// not know is a failure here, not a silent pass.
func TestT33TrampolineRegisterUse(t *testing.T) {
	for _, tc := range []struct {
		name string
		addr uintptr
	}{
		{"confNullaryWitnessTramp", confGoNullaryWitness()},
		{"confPoisonWitnessTramp", confGoPoisonWitness()},
	} {
		if tc.addr == 0 {
			t.Fatalf("%s has no address", tc.name)
		}
		decoded, err := confDecodeTrampoline(tc.addr)
		if err != nil {
			t.Fatalf("%s at %#x: %v", tc.name, tc.addr, err)
		}
		for _, line := range decoded {
			t.Logf("%s: %s", tc.name, line)
		}
	}
}

// confDecodeTrampoline walks the instructions at addr until the indirect
// branch that leaves the trampoline, checking that none of them writes a
// register AAPCS makes callee-saved. It follows one direct branch first,
// because the address of a Go func declared in assembly is its ABIInternal
// wrapper, whose whole body is a jump to the ABI0 stanza.
func confDecodeTrampoline(addr uintptr) ([]string, error) {
	// x19 through x28 are callee-saved. x20 is in the list on purpose: it is
	// the self register the nullary trampoline reads, and writing it would
	// destroy the receiver on the way in.
	calleeSaved := func(r uint32) bool { return r >= 19 && r <= 28 }

	var out []string
	followed := false
	for i := 0; i < 16; i++ {
		w := *(*uint32)(unsafe.Pointer(addr + uintptr(i)*4))
		rd := w & 0x1f
		switch {
		case w&0xFC000000 == 0x14000000: // B <label>
			if followed {
				return out, fmt.Errorf("second direct branch at +%d: %#08x", i*4, w)
			}
			followed = true
			imm := int32(w<<6) >> 4 // sign-extend imm26, scale by 4
			out = append(out, fmt.Sprintf("+%-2d %#08x B %+d (ABI0 entry)", i*4, w, imm))
			addr = uintptr(int64(addr) + int64(i)*4 + int64(imm))
			i = -1 // restart at the branch target
			continue
		case w&0xFFFFFC1F == 0xD61F0000: // BR Rn
			out = append(out, fmt.Sprintf("+%-2d %#08x BR x%d", i*4, w, (w>>5)&0x1f))
			return out, nil
		case w&0xFFE0FFE0 == 0xAA0003E0: // ORR Rd, xzr, Rm -- register move
			out = append(out, fmt.Sprintf("+%-2d %#08x MOV x%d, x%d", i*4, w, rd, (w>>16)&0x1f))
		case w&0x9F000000 == 0x90000000: // ADRP Rd, <page>
			out = append(out, fmt.Sprintf("+%-2d %#08x ADRP x%d", i*4, w, rd))
		case w&0xFF800000 == 0x91000000: // ADD Rd, Rn, #imm
			out = append(out, fmt.Sprintf("+%-2d %#08x ADD x%d, x%d", i*4, w, rd, (w>>5)&0x1f))
		case w&0xFFC00000 == 0xF9400000: // LDR Rt, [Rn, #imm]
			out = append(out, fmt.Sprintf("+%-2d %#08x LDR x%d, [x%d]", i*4, w, rd, (w>>5)&0x1f))
		default:
			return out, fmt.Errorf("unrecognized instruction at +%d: %#08x", i*4, w)
		}
		if calleeSaved(rd) {
			return out, fmt.Errorf("instruction at +%d writes callee-saved x%d: %#08x", i*4, rd, w)
		}
	}
	return out, fmt.Errorf("no indirect branch within 16 instructions")
}
