//go:build darwin && arm64 && swiftstringprobe

package swiftclosure

import (
	"os"
	"runtime"
	"strings"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
	"github.com/tmc/swiftgo/swiftstring"
)

type stringOwnerWitness struct{ watch, alive uintptr }

func stringOwnerProbe(t *testing.T) stringOwnerWitness {
	t.Helper()
	path := os.Getenv("SWIFTGO_STRING_LIBRARY")
	if path == "" {
		t.Fatal("missing matched SWIFTGO_STRING_LIBRARY")
	}
	h, err := dl.Dlopen(path, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	sym := func(name string) uintptr {
		t.Helper()
		p, err := dl.Dlsym(h, name)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	return stringOwnerWitness{sym("$s10stringprep11watchStringySuSPySSG_SitF"), sym("$s10stringprep10ownerAliveySbSiF")}
}

func (w stringOwnerWitness) record(t *testing.T, value *swiftstring.String, slot int) uintptr {
	t.Helper()
	var pin runtime.Pinner
	pin.Pin(value)
	defer pin.Unpin()
	r, err := swiftcall.Invoke(w.watch, 0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(unsafe.Pointer(value))), swiftcall.Int(uintptr(slot))})
	runtime.KeepAlive(value)
	if err != nil {
		t.Fatal(err)
	}
	if r.R1 == 0 {
		t.Fatal("HOLD: String representation is unsupported by native-owner witness")
	}
	return r.R1
}

func (w stringOwnerWitness) live(t *testing.T, slot int) bool {
	t.Helper()
	r, err := swiftcall.Invoke(w.alive, 0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(slot))})
	if err != nil {
		t.Fatal(err)
	}
	return r.R1 != 0
}

func calibrateStringOwner(t *testing.T, w stringOwnerWitness) {
	t.Helper()
	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	typ, err := rt.TypeBySymbol("$sSSN")
	if err != nil {
		t.Fatal(err)
	}
	source, err := swiftstring.FromUTF8(strings.Repeat("calibrate-世界", 64))
	if err != nil {
		t.Fatal(err)
	}
	var copy swiftstring.String
	var pin runtime.Pinner
	pin.Pin(&source)
	pin.Pin(&copy)
	defer pin.Unpin()
	first := w.record(t, &source, 0)
	if !w.live(t, 0) {
		t.Fatal("HOLD: initial owner not live")
	}
	if err := typ.Copy(unsafe.Pointer(&copy), unsafe.Pointer(&source)); err != nil {
		t.Fatal(err)
	}
	second := w.record(t, &copy, 1)
	if first != second {
		t.Fatal("HOLD: VWT copy changed owner identity")
	}
	if !w.live(t, 0) || !w.live(t, 1) {
		t.Fatal("HOLD: copied owner not live")
	}
	if err := typ.Destroy(unsafe.Pointer(&source)); err != nil {
		t.Fatal(err)
	}
	source = swiftstring.String{}
	if !w.live(t, 0) || !w.live(t, 1) {
		t.Fatal("HOLD: owner died after dropping only one VWT ownership unit")
	}
	if err := typ.Destroy(unsafe.Pointer(&copy)); err != nil {
		t.Fatal(err)
	}
	copy = swiftstring.String{}
	if w.live(t, 0) || w.live(t, 1) {
		t.Fatal("HOLD: final VWT destroy did not clear weak owner; observer may retain")
	}
	runtime.KeepAlive(source)
	runtime.KeepAlive(copy)
	t.Log("owner calibration: identities=1 vwt_copies=1 drops=2 initial=live after_one=live after_final=nil")
}

func TestStringOwnerCalibration(t *testing.T) {
	calibrateStringOwner(t, stringOwnerProbe(t))
}
