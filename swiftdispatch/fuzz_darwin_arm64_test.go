//go:build darwin && arm64

package swiftdispatch_test

import (
	"runtime"
	"strings"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/internal/dl"
	fixturebuild "github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftdispatch"
	"github.com/tmc/swiftgo/swiftruntime"
)

func FuzzProtocolSpecAndDispatchGuards(f *testing.F) {
	if fixtureErr != nil {
		fixturebuild.SkipOrFail(f, "fixture build: %v", fixtureErr)
		return
	}
	rt, err := swiftruntime.Open()
	if err != nil {
		f.Fatalf("swiftruntime.Open: %v", err)
	}
	if _, err := dl.Dlopen(fixtureLib, dl.RTLD_NOW|dl.RTLD_GLOBAL); err != nil {
		f.Fatalf("dlopen fixture: %v", err)
	}
	if err := rt.Load(fixtureLib); err != nil {
		f.Fatalf("rt.Load: %v", err)
	}

	closedRT, err := swiftruntime.Open()
	if err != nil {
		f.Fatalf("swiftruntime.Open (closed): %v", err)
	}
	closedRT.Close()

	shapesP, err := swiftdispatch.OpenProtocol(rt, shapesProtocol, fixtureProtocols["SwiftwitnessyShapes"])
	if err != nil {
		f.Fatalf("OpenProtocol: %v", err)
	}
	implType, err := rt.TypeByMangledName(shapesImplType)
	if err != nil {
		f.Fatalf("TypeByMangledName: %v", err)
	}
	shapesC, err := shapesP.Conformance(implType)
	if err != nil {
		f.Fatalf("Conformance: %v", err)
	}
	intType, err := rt.TypeByMangledName("Si")
	if err != nil {
		f.Fatalf("TypeByMangledName(Si): %v", err)
	}

	f.Add(shapesProtocol, "SwiftwitnessyShapes", "", "func", "nullary", shapesNullary, 1)
	f.Add("$s12swiftfixture11T2axRefined", "T2axRefined", "refines T2axValue", "func", "f", "", 0)
	f.Add("", "", "", "", "", "", -1)
	f.Add(shapesProtocol+"\x00bad", "Bad", "", "var", "x", shapesNullary+"\x00bad", -100)
	f.Add("NoSuchProtocol", "NoSuch", "", "associatedtype", "T", "NoSuchReq", 0)
	f.Add(shapesProtocol, "N", "marker", "subscript", "", shapesProtocol, 0)

	f.Fuzz(func(t *testing.T, mangled, name, why, reqKind, reqName, reqSym string, slotNum int) {
		if len(mangled) > 1024 {
			mangled = mangled[:1024]
		}
		if len(name) > 256 {
			name = name[:256]
		}
		if len(why) > 256 {
			why = why[:256]
		}
		if len(reqSym) > 1024 {
			reqSym = reqSym[:1024]
		}

		// 1. ThunkSymbol invariant.
		thunk := swiftdispatch.ThunkSymbol(mangled)
		if !strings.HasSuffix(thunk, "Tj") || strings.TrimSuffix(thunk, "Tj") != mangled {
			t.Fatalf("ThunkSymbol(%q) = %q", mangled, thunk)
		}

		// 2. ProtocolSpec validation via OpenProtocol.
		spec := swiftdispatch.ProtocolSpec{
			Name: name,
			Requirements: []swiftdispatch.Requirement{
				{Kind: reqKind, Name: reqName},
			},
			RequirementOrderWhy: why,
		}
		if _, err := swiftdispatch.OpenProtocol(nil, mangled, spec); err == nil {
			t.Fatal("OpenProtocol(nil rt) succeeded")
		}
		if _, err := swiftdispatch.OpenProtocol(closedRT, mangled, spec); err == nil {
			t.Fatal("OpenProtocol(closedRT) succeeded")
		}
		p, err := swiftdispatch.OpenProtocol(rt, mangled, spec)
		if why != "" {
			if err == nil {
				t.Fatalf("OpenProtocol(%q, why=%q) succeeded, want refusal", mangled, why)
			}
			if !strings.Contains(err.Error(), why) {
				t.Fatalf("OpenProtocol refusal %q does not include reason %q", err.Error(), why)
			}
		} else if mangled == "" || strings.IndexByte(mangled, 0) >= 0 {
			if err == nil {
				t.Fatalf("OpenProtocol(%q) succeeded, want error", mangled)
			}
		} else if err == nil {
			// Mutating the slice returned by Requirements() must not affect internal state.
			reqs := p.Requirements()
			if len(reqs) != 1 || reqs[0].Kind != reqKind || reqs[0].Name != reqName {
				t.Fatalf("Requirements() = %v, want [{%q %q}]", reqs, reqName, reqKind)
			}
			reqs[0].Name = "mutated"
			if p.Requirements()[0].Name != reqName {
				t.Fatal("Requirements() exposed internal slice to mutation")
			}
		}

		// 3. Resolve guards on arbitrary symbols + nil/closed runtime.
		if _, err := swiftdispatch.Resolve(nil, mangled, swiftcall.SelfNone); err == nil {
			t.Fatal("Resolve(nil) succeeded")
		}
		if _, err := swiftdispatch.Resolve(closedRT, mangled, swiftcall.SelfNone); err == nil {
			t.Fatal("Resolve(closedRT) succeeded")
		}
		if e, err := swiftdispatch.Resolve(rt, mangled, swiftcall.SelfPointer); err == nil {
			if e.Addr == 0 || (e.Route != swiftdispatch.RouteThunk && e.Route != swiftdispatch.RouteDirect) {
				t.Fatalf("Resolve(%q) returned invalid Entry %+v", mangled, e)
			}
			// SelfPointer with self==0 must be refused before invoking.
			if _, err := swiftdispatch.Call(e, 0, nil); err == nil {
				t.Fatal("Call(SelfPointer, self=0) succeeded")
			}
			if _, err := swiftdispatch.CallStatic(e, 0, nil); err == nil {
				t.Fatal("CallStatic(metadata=0) succeeded")
			}
		} else if mangled == "" || strings.IndexByte(mangled, 0) >= 0 {
			// Expected refusal.
		}

		// 4. Protocol.Slot and Conformance guards.
		if s, err := shapesP.Slot(reqSym); err == nil {
			if s <= 0 {
				t.Fatalf("Slot(%q) = %d, want > 0", reqSym, s)
			}
		}
		if slotNum <= 0 {
			if _, err := shapesC.Entry(slotNum); err == nil {
				t.Fatalf("Conformance.Entry(%d) succeeded, want error", slotNum)
			}
			if _, err := shapesC.Call(slotNum, 1, nil); err == nil {
				t.Fatalf("Conformance.Call(%d) succeeded, want error", slotNum)
			}
			if _, err := shapesC.CallStatic(slotNum, nil); err == nil {
				t.Fatalf("Conformance.CallStatic(%d) succeeded, want error", slotNum)
			}
		}
		// Zero self on a valid slot must be refused!
		if _, err := shapesC.Call(1, 0, nil); err == nil {
			t.Fatal("Conformance.Call(1, self=0) succeeded")
		}

		// Non-conforming and invalid types must fail cleanly.
		if _, err := shapesP.Conformance(swiftruntime.Type{}); err == nil {
			t.Fatal("Conformance(invalid type) succeeded")
		}
		if _, err := shapesP.Conformance(intType); err == nil {
			t.Fatal("Conformance(Int) succeeded for SwiftwitnessyShapes")
		}

		// 5. Nil / zero receiver guards.
		var nilP *swiftdispatch.Protocol
		if nilP.Requirements() != nil {
			t.Fatal("nil Protocol.Requirements() != nil")
		}
		if _, err := nilP.Slot(shapesNullary); err == nil {
			t.Fatal("nil Protocol.Slot succeeded")
		}
		if _, err := nilP.Conformance(implType); err == nil {
			t.Fatal("nil Protocol.Conformance succeeded")
		}
		var zeroP swiftdispatch.Protocol
		if _, err := zeroP.Slot(shapesNullary); err == nil {
			t.Fatal("zero Protocol.Slot succeeded")
		}
		if _, err := zeroP.Conformance(implType); err == nil {
			t.Fatal("zero Protocol.Conformance succeeded")
		}
		var zeroC swiftdispatch.Conformance
		if zeroC.Table() != 0 || zeroC.Metadata() != 0 {
			t.Fatal("zero Conformance non-zero")
		}
		if _, err := zeroC.Entry(1); err == nil {
			t.Fatal("zero Conformance.Entry succeeded")
		}
		if _, err := zeroC.Call(1, 0x1000, nil); err == nil {
			t.Fatal("zero Conformance.Call succeeded")
		}
		if _, err := zeroC.CallStatic(1, nil); err == nil {
			t.Fatal("zero Conformance.CallStatic succeeded")
		}
		if _, err := swiftdispatch.Call(swiftdispatch.Entry{}, 0, nil); err == nil {
			t.Fatal("Call(zero Entry) succeeded")
		}
	})
}

func TestDispatchGuardsAndBalance(t *testing.T) {
	rt := open(t)
	p, c := shapesConformance(t, rt)
	fallibleSlot := slot(t, p, shapesFallible)

	var self int64 = 10
	var pin runtime.Pinner
	defer pin.Unpin()
	pin.Pin(&self)
	selfAddr := uintptr(unsafe.Pointer(&self))

	// Zero self on a live conformance must fail cleanly.
	if _, err := c.Call(fallibleSlot, 0, []swiftcall.Arg{swiftcall.Int(1)}); err == nil {
		t.Fatal("Conformance.Call with zero self succeeded")
	}

	// Malloc-zone balance across throwing witness dispatch (releasing error box vs leaking).
	fixturebuild.Balance(t, 400,
		func(n int) {
			for i := 0; i < n; i++ {
				res, err := c.Call(fallibleSlot, selfAddr, []swiftcall.Arg{swiftcall.Int(^uintptr(0))})
				if err != nil || res.Err == 0 {
					t.Fatalf("fallible(-1) = (%+v, %v)", res, err)
				}
				rt.ErrorRelease(res.Err)
			}
		},
		func(n int) {
			for i := 0; i < n; i++ {
				res, err := c.Call(fallibleSlot, selfAddr, []swiftcall.Arg{swiftcall.Int(^uintptr(0))})
				if err != nil || res.Err == 0 {
					t.Fatalf("fallible(-1) = (%+v, %v)", res, err)
				}
				// Deliberately leak error box as balance control.
			}
		},
	)
}
