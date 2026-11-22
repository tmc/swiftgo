//go:build darwin && arm64

package swiftproto

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"sync"
	"unsafe"
)

// Static __NOPTRBSS descriptor slab and trampoline slot tables.
//
// In a darwin/arm64 Go binary, package-level non-pointer globals live in
// __NOPTRBSS within a few tens of megabytes of __TEXT — well inside the ±2 GiB
// range required by Swift's signed 32-bit relative pointers — and are never
// scanned or moved by the Go garbage collector.
const (
	staticSlabWords   = 65536 // 512 KiB demand-paged BSS
	maxMetadataSlots  = 256
	maxAssocConfSlots = 256
	maxWitnessSlots   = 512
)

var (
	staticSlab        [staticSlabWords]uint64
	structMetaTable   [maxMetadataSlots]uintptr
	assocWitnessTable [maxAssocConfSlots]uintptr

	allocMu       sync.Mutex
	slabOff       int
	metaNext      int
	assocConfNext int
	witnessNext   int
)

func slabBytes() []byte {
	return unsafe.Slice((*byte)(unsafe.Pointer(&staticSlab[0])), len(staticSlab)*8)
}

func slabBaseAddr() uintptr {
	return uintptr(unsafe.Pointer(&staticSlab[0]))
}

// slabAlloc reserves n bytes aligned to align (a power of two, 1..8) in the
// static slab. Caller must hold allocMu.
func slabAlloc(n, align int) (off int, addr uintptr, err error) {
	if align < 1 || align > 8 || align&(align-1) != 0 {
		return 0, 0, fmt.Errorf("swiftproto: invalid slab alignment %d", align)
	}
	aligned := (slabOff + align - 1) &^ (align - 1)
	if aligned+n > len(staticSlab)*8 {
		return 0, 0, errors.New("swiftproto: static descriptor slab exhausted")
	}
	slabOff = aligned + n
	return aligned, slabBaseAddr() + uintptr(aligned), nil
}

func slabPutU16(off int, v uint16) {
	binary.LittleEndian.PutUint16(slabBytes()[off:off+2], v)
}

func slabPutU32(off int, v uint32) {
	binary.LittleEndian.PutUint32(slabBytes()[off:off+4], v)
}

func slabPutU64(off int, v uint64) {
	binary.LittleEndian.PutUint64(slabBytes()[off:off+8], v)
}

func slabPutPtr(off int, v uintptr) {
	binary.LittleEndian.PutUint64(slabBytes()[off:off+8], uint64(v))
}

// slabPutRel32 writes a signed 32-bit relative pointer at off targeting
// targetAddr. If indirect is true, bit 0 is set (RelativeIndirectablePointer).
func slabPutRel32(off int, targetAddr uintptr, indirect bool) error {
	slotAddr := slabBaseAddr() + uintptr(off)
	diff := int64(targetAddr) - int64(slotAddr)
	if diff < math.MinInt32 || diff > math.MaxInt32 {
		return fmt.Errorf("swiftproto: 32-bit relative pointer overflow from %#x to %#x (diff=%d)", slotAddr, targetAddr, diff)
	}
	v := uint32(int32(diff))
	if indirect {
		if v&1 != 0 {
			return fmt.Errorf("swiftproto: indirect relative pointer target %#x is not 2-byte aligned relative to %#x", targetAddr, slotAddr)
		}
		v |= 1
	}
	slabPutU32(off, v)
	return nil
}

// slabPutCString writes s followed by a NUL byte at 2-byte alignment so it can
// also be referenced as a +1-tagged mangled type name. Caller must hold allocMu.
func slabPutCString(s string) (off int, addr uintptr, err error) {
	off, addr, err = slabAlloc(len(s)+1, 2)
	if err != nil {
		return 0, 0, err
	}
	buf := slabBytes()[off : off+len(s)+1]
	copy(buf, s)
	buf[len(s)] = 0
	return off, addr, nil
}

// slabPutGOT writes an 8-byte GOT pointer slot in the static slab. Caller must
// hold allocMu.
func slabPutGOT(target uintptr) (off int, addr uintptr, err error) {
	off, addr, err = slabAlloc(8, 8)
	if err != nil {
		return 0, 0, err
	}
	slabPutPtr(off, target)
	return off, addr, nil
}

// slabPutDirectSymRef writes \x01 <rel32 to targetAddr> \x00 at 2-byte alignment.
// Caller must hold allocMu.
func slabPutDirectSymRef(targetAddr uintptr) (off int, addr uintptr, err error) {
	off, addr, err = slabAlloc(6, 2)
	if err != nil {
		return 0, 0, err
	}
	b := slabBytes()
	b[off] = 0x01
	if err := slabPutRel32(off+1, targetAddr, false); err != nil {
		return 0, 0, err
	}
	b[off+5] = 0
	return off, addr, nil
}

// slabPutIndirectSymRef writes a GOT slot holding nominalDescAddr and a 2-byte
// aligned symbolic reference: \x02 <rel32 to GOT> <suffix> \x00.
// Caller must hold allocMu.
func slabPutIndirectSymRef(nominalDescAddr uintptr, suffix string) (off int, addr uintptr, err error) {
	_, gotAddr, err := slabPutGOT(nominalDescAddr)
	if err != nil {
		return 0, 0, err
	}
	off, addr, err = slabAlloc(5+len(suffix)+1, 2)
	if err != nil {
		return 0, 0, err
	}
	b := slabBytes()
	b[off] = 0x02
	if err := slabPutRel32(off+1, gotAddr, false); err != nil {
		return 0, 0, err
	}
	copy(b[off+5:off+5+len(suffix)], suffix)
	b[off+5+len(suffix)] = 0
	return off, addr, nil
}

// slabPutAssocConfRecord writes \xff \x07 <rel32 to fnAddr> \x00 at 2-byte
// alignment (Swift's MangledAssociatedConformanceAccessFunction record).
// Caller must hold allocMu.
func slabPutAssocConfRecord(fnAddr uintptr) (off int, addr uintptr, err error) {
	off, addr, err = slabAlloc(7, 2)
	if err != nil {
		return 0, 0, err
	}
	b := slabBytes()
	b[off] = 0xff
	b[off+1] = 0x07
	if err := slabPutRel32(off+2, fnAddr, false); err != nil {
		return 0, 0, err
	}
	b[off+6] = 0
	return off, addr, nil
}

// Assembly PC getters (ABI0, immune to -cover and -fuzz wrappers).
func metadataSlot0PC() uintptr
func metadataSlot1PC() uintptr
func assocConfSlot0PC() uintptr
func assocConfSlot1PC() uintptr
func witnessSlot0PC() uintptr
func witnessSlot1PC() uintptr
func vwtGetEnumTagSinglePayloadPC() uintptr
func vwtStoreEnumTagSinglePayloadPC() uintptr

func metadataSlotPC(slot int) uintptr {
	stride := metadataSlot1PC() - metadataSlot0PC()
	return metadataSlot0PC() + uintptr(slot)*stride
}

func assocConfSlotPC(slot int) uintptr {
	stride := assocConfSlot1PC() - assocConfSlot0PC()
	return assocConfSlot0PC() + uintptr(slot)*stride
}

func witnessSlotPC(slot int) uintptr {
	stride := witnessSlot1PC() - witnessSlot0PC()
	return witnessSlot0PC() + uintptr(slot)*stride
}
