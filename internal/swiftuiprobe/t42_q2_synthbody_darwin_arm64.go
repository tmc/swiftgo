//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"unsafe"
)

// State for the t42 synthetic observing body
// (docs/specs/synthetic-body-2026-08-23.md).
//
// The body witness (assembly, same file stem) reads these globals on every
// evaluation: it calls ObservationRegistrar.access through t42AccessAddr with
// the pinned model reference and the FULL-PAYLOAD CLONE keypath (never a
// poison-style rewrite — carry-in constraint), then returns the prepared
// body value: a pointer to the retained Box<AnyView> the Go host built from
// the bridge's own exports. The Box pointer travels in x0 (Direct witness);
// Text-layout measurement is unnecessary because the body type is AnyView,
// whose value is one word.

var (
	t42RegistrarPtr uintptr // registrar embedded in the model instance (+24)
	t42ModelSlot    uintptr // address of one pinned word holding the model
	t42KpClone      uintptr // full-payload keypath clone (stable recipe)
	t42AccessAddr   uintptr // resolved ObservationRegistrar.access
	t42BodyValue    uintptr // prepared body: retained *Box<AnyView>

	t42WitnessIndirectAddr uintptr
	t42WitnessDirectAddr   uintptr

	// t42ModelMeta / t42Table record what registration produced, for logs.
	t42ModelMeta uintptr
	t42Table     uintptr
)

func t42BodyWitnessIndirect()
func t42BodyWitnessDirect()

func initT42Witnesses() {
	if t42WitnessDirectAddr != 0 {
		return
	}
	fnI := t42BodyWitnessIndirect
	t42WitnessIndirectAddr = **(**uintptr)(unsafe.Pointer(&fnI))
	fnD := t42BodyWitnessDirect
	t42WitnessDirectAddr = **(**uintptr)(unsafe.Pointer(&fnD))
}

func t42WitnessAddr(indirect bool) uintptr {
	initT42Witnesses()
	if indirect {
		return t42WitnessIndirectAddr
	}
	return t42WitnessDirectAddr
}

func t42SetBodyValue(boxPtr uintptr) { t42BodyValue = boxPtr }
