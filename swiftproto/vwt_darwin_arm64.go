//go:build darwin && arm64

package swiftproto

import (
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

// fieldRecord holds the resolved layout and VWT for one field of a synthesized
// struct, used by the shared composite VWT callbacks.
type fieldRecord struct {
	name           string
	offset         uintptr
	size           uintptr
	typePtr        uintptr
	vwt            swiftruntime.VWT
	trivial        bool
	bitwiseTakable bool
}

// structRecord is the immutable layout record stored in structRecords keyed by
// the synthesized struct's metadata pointer.
type structRecord struct {
	size           uintptr
	stride         uintptr
	align          uintptr
	trivial        bool
	bitwiseTakable bool
	inline         bool
	descriptorAddr uintptr
	fields         []fieldRecord
}

var (
	// structRecords maps metadata pointer (uintptr) -> *structRecord.
	// Entries are immutable once stored and live for process lifetime.
	structRecords sync.Map

	vwtOnce                sync.Once
	vwtInitBufWithCopyAddr uintptr
	vwtDestroyAddr         uintptr
	vwtInitWithCopyAddr    uintptr
	vwtAssignWithCopyAddr  uintptr
	vwtInitWithTakeAddr    uintptr
	vwtAssignWithTakeAddr  uintptr
	vwtGetEnumTagAddr      uintptr
	vwtStoreEnumTagAddr    uintptr
)

func initVWTCallbacks() {
	vwtOnce.Do(func() {
		vwtInitBufWithCopyAddr = purego.NewCallback(vwtInitBufWithCopyOfBuf)
		vwtDestroyAddr = purego.NewCallback(vwtDestroy)
		vwtInitWithCopyAddr = purego.NewCallback(vwtInitWithCopy)
		vwtAssignWithCopyAddr = purego.NewCallback(vwtAssignWithCopy)
		vwtInitWithTakeAddr = purego.NewCallback(vwtInitWithTake)
		vwtAssignWithTakeAddr = purego.NewCallback(vwtAssignWithTake)
		vwtGetEnumTagAddr = vwtGetEnumTagSinglePayloadPC()
		vwtStoreEnumTagAddr = vwtStoreEnumTagSinglePayloadPC()
	})
}

func lookupStructRecord(metaPtr uintptr) *structRecord {
	if v, ok := structRecords.Load(metaPtr); ok {
		return v.(*structRecord)
	}
	return nil
}

func rawCopy(dst, src, n uintptr)

//go:noescape
func rawCopyToGo(dst unsafe.Pointer, src, n uintptr)

//go:noescape
func rawCopyFromGo(dst uintptr, src unsafe.Pointer, n uintptr)

func rawLoad32(addr uintptr) uint32
func rawLoad64(addr uintptr) uint64
func rawStore64(addr uintptr, v uint64)

// ReadBytes copies len(dst) bytes from raw memory address addr into dst.
// It works safely under -race and -d=checkptr whether addr points into
// Swift/C memory or into a pinned Go buffer (such as a swiftruntime.ManagedValue
// arriving through [Frame.Self] or [Frame.Ret]).
func ReadBytes(addr uintptr, dst []byte) {
	if len(dst) == 0 || addr == 0 {
		return
	}
	rawCopyToGo(unsafe.Pointer(unsafe.SliceData(dst)), addr, uintptr(len(dst)))
}

// WriteBytes copies src into raw memory starting at addr.
// It works safely under -race and -d=checkptr whether addr points into
// Swift/C memory or into a pinned Go buffer (such as a swiftruntime.ManagedValue
// arriving through [Frame.Self] or [Frame.Ret]).
func WriteBytes(addr uintptr, src []byte) {
	if len(src) == 0 || addr == 0 {
		return
	}
	rawCopyFromGo(addr, unsafe.Pointer(unsafe.SliceData(src)), uintptr(len(src)))
}

func copyRawBytes(dst, src, n uintptr) {
	if n == 0 || dst == src {
		return
	}
	rawCopy(dst, src, n)
}

func readRawUintptr(addr uintptr) uintptr {
	return uintptr(rawLoad64(addr))
}

func writeRawUintptr(addr, v uintptr) {
	rawStore64(addr, uint64(v))
}

func vwtDestroy(obj, self uintptr) uintptr {
	rec := lookupStructRecord(self)
	if rec == nil || obj == 0 || rec.trivial {
		return 0
	}
	for i := range rec.fields {
		f := &rec.fields[i]
		if f.trivial || f.vwt.Destroy == 0 {
			continue
		}
		args := [7]uintptr{obj + f.offset, f.typePtr}
		_, _, _, _, _ = swiftcall.Call(f.vwt.Destroy, 0, &args, 2)
	}
	return 0
}

func vwtInitWithCopy(dest, src, self uintptr) uintptr {
	rec := lookupStructRecord(self)
	if rec == nil || rec.size == 0 {
		return dest
	}
	if rec.trivial {
		copyRawBytes(dest, src, rec.size)
		return dest
	}
	for i := range rec.fields {
		f := &rec.fields[i]
		if f.size == 0 {
			continue
		}
		if f.trivial {
			copyRawBytes(dest+f.offset, src+f.offset, f.size)
			continue
		}
		args := [7]uintptr{dest + f.offset, src + f.offset, f.typePtr}
		_, _, _, _, _ = swiftcall.Call(f.vwt.InitializeWithCopy, 0, &args, 3)
	}
	return dest
}

func vwtInitBufWithCopyOfBuf(dest, src, self uintptr) uintptr {
	rec := lookupStructRecord(self)
	if rec == nil {
		return dest
	}
	if rec.inline {
		return vwtInitWithCopy(dest, src, self)
	}
	// Non-inline value buffer: word 0 holds a HeapObject* box. Retain the box,
	// copy its pointer into dest, and project its payload address.
	box := readRawUintptr(src)
	if box == 0 {
		writeRawUintptr(dest, 0)
		return 0
	}
	retainArgs := [7]uintptr{box}
	_, _, _, _, _ = swiftcall.Call(swiftRetainAddr, 0, &retainArgs, 1)
	writeRawUintptr(dest, box)
	projArgs := [7]uintptr{box}
	r1, _, _, _, _ := swiftcall.Call(swiftProjectBoxAddr, 0, &projArgs, 1)
	return r1
}

func vwtAssignWithCopy(dest, src, self uintptr) uintptr {
	if dest == src {
		return dest
	}
	rec := lookupStructRecord(self)
	if rec == nil || rec.size == 0 {
		return dest
	}
	if rec.trivial {
		copyRawBytes(dest, src, rec.size)
		return dest
	}
	for i := range rec.fields {
		f := &rec.fields[i]
		if f.size == 0 {
			continue
		}
		if f.trivial {
			copyRawBytes(dest+f.offset, src+f.offset, f.size)
			continue
		}
		args := [7]uintptr{dest + f.offset, src + f.offset, f.typePtr}
		_, _, _, _, _ = swiftcall.Call(f.vwt.AssignWithCopy, 0, &args, 3)
	}
	return dest
}

func vwtInitWithTake(dest, src, self uintptr) uintptr {
	rec := lookupStructRecord(self)
	if rec == nil || rec.size == 0 {
		return dest
	}
	if rec.bitwiseTakable {
		copyRawBytes(dest, src, rec.size)
		return dest
	}
	for i := range rec.fields {
		f := &rec.fields[i]
		if f.size == 0 {
			continue
		}
		if f.bitwiseTakable {
			copyRawBytes(dest+f.offset, src+f.offset, f.size)
			continue
		}
		args := [7]uintptr{dest + f.offset, src + f.offset, f.typePtr}
		_, _, _, _, _ = swiftcall.Call(f.vwt.InitializeWithTake, 0, &args, 3)
	}
	return dest
}

func vwtAssignWithTake(dest, src, self uintptr) uintptr {
	if dest == src {
		return dest
	}
	rec := lookupStructRecord(self)
	if rec == nil || rec.size == 0 {
		return dest
	}
	if rec.trivial {
		copyRawBytes(dest, src, rec.size)
		return dest
	}
	for i := range rec.fields {
		f := &rec.fields[i]
		if f.size == 0 {
			continue
		}
		if f.trivial {
			copyRawBytes(dest+f.offset, src+f.offset, f.size)
			continue
		}
		args := [7]uintptr{dest + f.offset, src + f.offset, f.typePtr}
		_, _, _, _, _ = swiftcall.Call(f.vwt.AssignWithTake, 0, &args, 3)
	}
	return dest
}
