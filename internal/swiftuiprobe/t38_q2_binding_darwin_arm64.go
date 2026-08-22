//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"errors"
	"unsafe"

	"github.com/tmc/swiftgo/swiftstring"
)

func t38StringBindingGet()
func t38StringBindingSet()

var (
	t38GetTrampolineAddr uintptr
	t38SetTrampolineAddr uintptr

	// t38Cell is the Go-owned state under test: one Swift String in its
	// inline form. It is a package-level variable so its address is stable
	// for the lifetime of the process; the Binding's closures hold that
	// address and nothing else.
	t38Cell [2]uintptr

	t38ContextMetadata t38ClosureMetadata
)

// t38ClosureMetadata is the metadata record a Swift closure context needs,
// laid out as swiftui's binding context does.
type t38ClosureMetadata struct {
	destroy      uintptr
	pad          uint64
	kind         uint64
	firstCapture uint32
	pad2         uint32
	reflection   uintptr
}

func initT38() {
	if t38GetTrampolineAddr != 0 {
		return
	}
	get := t38StringBindingGet
	t38GetTrampolineAddr = **(**uintptr)(unsafe.Pointer(&get))
	set := t38StringBindingSet
	t38SetTrampolineAddr = **(**uintptr)(unsafe.Pointer(&set))
	t38ContextMetadata = t38ClosureMetadata{
		kind:         0x400,
		firstCapture: 32,
	}
}

func t38ContextISA() uintptr {
	initT38()
	return uintptr(unsafe.Pointer(&t38ContextMetadata.kind))
}

// t38ContextFill writes the closure context's captures: a nil isolation and
// the cell address.
func t38ContextFill(object, payload uintptr) {
	words := (*[5]uintptr)(unsafe.Pointer(object))
	words[2] = 0
	words[3] = 0
	words[4] = payload
}

func t38CellAddress() uintptr { return uintptr(unsafe.Pointer(&t38Cell)) }

// t38StoreCell writes s into the Go-owned cell. It refuses a string that would
// not be inline: the trampolines move both words without retaining, which is
// correct only for the form that owns nothing.
func t38StoreCell(s string) error {
	if len(s) > 15 {
		return errors.New("t38 cell holds only the inline String form (at most 15 bytes)")
	}
	v, err := swiftstring.FromUTF8(s)
	if err != nil {
		return err
	}
	t38Cell[0] = uintptr(v.CountAndFlags)
	t38Cell[1] = v.Object
	return nil
}

// t38LoadCell reads the cell back as a Go string, so a test can assert what
// Swift would see without going through Swift.
func t38LoadCell() string {
	s := swiftstring.String{CountAndFlags: uint64(t38Cell[0]), Object: t38Cell[1]}
	out, err := s.GoString()
	if err != nil {
		return ""
	}
	return out
}
