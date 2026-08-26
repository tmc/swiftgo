//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"unsafe"

	"github.com/ebitengine/purego"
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
	t42GetterAddr   uintptr // model's compiler-generated value getter (inlined access)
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

// t42NearAllocBetween reserves n zeroed bytes within int32 relative range of
// BOTH a and b simultaneously — the two-target constraint that killed the
// naive Model-as-View placement (see synthetic-body record pivot). Walks
// pages downward from the higher target, then upward from the lower, until
// every distance constraint holds.
// t42EnsureMmap makes the mmap function pointer available; safe to call
// repeatedly. Uses RegisterLibFunc — a raw Dlsym address cast to a Go func
// value is the crash class documented in the t41 record.
func t42EnsureMmap(t testT) {
	if m42Mmap == nil {
		lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			t.Fatalf("dlopen libSystem: %v", err)
		}
		purego.RegisterLibFunc(&m42Mmap, lib, "mmap")
	}
}

// t42NearAllocBetween reserves n zeroed bytes within int32 relative range of
// BOTH a and b simultaneously — the two-target constraint that killed the
// naive Model-as-View placement (see synthetic-body record pivot).
func t42NearAllocBetween(t testT, a, b, n uintptr) uintptr {
	t.Helper()
	t42EnsureMmap(t)
	const (
		protRead    = 0x1
		protWrite   = 0x2
		mapPrivate  = 0x0002
		mapAnon     = 0x1000
		failedAddr  = ^uintptr(0)
		pageMask    = ^uintptr(0xfff)
		searchLimit = 1 << 20 // 4GB of page steps: full reach of the constraint
	)
	hi, lo := a, b
	if hi < lo {
		hi, lo = lo, hi
	}
	try := func(want uintptr) uintptr {
		got := m42Mmap(want, n, protRead|protWrite, mapPrivate|mapAnon, -1, 0)
		if got == failedAddr || got == 0 {
			return 0
		}
		return got
	}
	for step := uintptr(0x1000); step <= (1<<31)-n; step += 0x1000 {
		for _, want := range []uintptr{hi - step, lo + step} {
			got := try(want & pageMask)
			if got == 0 {
				continue
			}
			da := int64(got) - int64(lo)
			db := int64(hi) - int64(got)
			if da > 0 && da < (1<<31) && db >= 0 && db < (1<<31) {
				return got
			}
			// wrong side or out of range: release by leaving it mapped
			// (probe-grade leak, recorded)
		}
		if step > (1<<31)/2 {
			break
		}
	}
	t.Fatalf("no anonymous mapping within int32 range of BOTH %#x and %#x", a, b)
	return 0
}

var m42Mmap func(addr, length uintptr, prot, flags, fd int32, offset int64) uintptr
