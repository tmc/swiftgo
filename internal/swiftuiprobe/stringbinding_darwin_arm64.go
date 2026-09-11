//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"errors"
	"unsafe"

	"github.com/tmc/swiftgo/swiftstring"
)

func stringBindingGet()
func stringBindingSet()

var (
	stringBindingGetTrampolineAddr uintptr
	stringBindingSetTrampolineAddr uintptr

	// stringBindingCell is the Go-owned state under test: one Swift String in its
	// inline form. It is a package-level variable so its address is stable
	// for the lifetime of the process; the Binding's closures hold that
	// address and nothing else.
	stringBindingCell [2]uintptr

	stringBindingContextMetadata stringClosureMetadata
)

// stringClosureMetadata is the metadata record a Swift closure context needs,
// laid out as swiftui's binding context does.
type stringClosureMetadata struct {
	destroy      uintptr
	pad          uint64
	kind         uint64
	firstCapture uint32
	pad2         uint32
	reflection   uintptr
}

func initStringBinding() {
	if stringBindingGetTrampolineAddr != 0 {
		return
	}
	get := stringBindingGet
	stringBindingGetTrampolineAddr = **(**uintptr)(unsafe.Pointer(&get))
	set := stringBindingSet
	stringBindingSetTrampolineAddr = **(**uintptr)(unsafe.Pointer(&set))
	stringBindingContextMetadata = stringClosureMetadata{
		kind:         0x400,
		firstCapture: 32,
	}
}

func stringBindingContextISA() uintptr {
	initStringBinding()
	return uintptr(unsafe.Pointer(&stringBindingContextMetadata.kind))
}

// stringBindingContextFill writes the closure context's captures: a nil isolation and
// the cell address.
func stringBindingContextFill(object, payload uintptr) {
	words := (*[5]uintptr)(unsafe.Pointer(object))
	words[2] = 0
	words[3] = 0
	words[4] = payload
}

func stringBindingCellAddress() uintptr { return uintptr(unsafe.Pointer(&stringBindingCell)) }

// stringBindingStoreCell writes s into the Go-owned cell. It refuses a string that would
// not be inline: the trampolines move both words without retaining, which is
// correct only for the form that owns nothing.
func stringBindingStoreCell(s string) error {
	if len(s) > 15 {
		return errors.New("string binding cell holds only the inline String form (at most 15 bytes)")
	}
	v, err := swiftstring.FromUTF8(s)
	if err != nil {
		return err
	}
	stringBindingCell[0] = uintptr(v.CountAndFlags)
	stringBindingCell[1] = v.Object
	return nil
}

// stringBindingLoadCell reads the cell back as a Go string, so a test can assert what
// Swift would see without going through Swift.
func stringBindingLoadCell() string {
	s := swiftstring.String{CountAndFlags: uint64(stringBindingCell[0]), Object: stringBindingCell[1]}
	out, err := s.GoString()
	if err != nil {
		return ""
	}
	return out
}
