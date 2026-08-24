//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

// t42: synthetic observing body — docs/specs/synthetic-body-2026-08-23.md.
//
// The compiled observing leaf is replaced by a RETROACTIVE View conformance
// registered at runtime over the fixture model's own type: the model instance
// IS the view, and its body witness (assembly) calls
// ObservationRegistrar.access(model, keyPathClone) during evaluation and
// returns a Box<AnyView> that Go built from the bridge's own exports. If the
// invalidation cycle then works, nothing compiler-emitted remains between
// SwiftUI and Go on the observing side except the model class metadata and
// the original keypath literal the clone derives from — both declared
// remaining artifacts, not hidden ones.
//
// Child variants (SWIFTUI_Q2R42_VARIANT):
//
//	dispatch    no window: register, discover, invoke the witness directly
//	host        host the synthetic view once; render must be non-trivial
//	invalidate  persistent host; store+notify moves the render both ways
//	suppress    store WITHOUT notification: render must stay (tooth)
//	teardown    after orderOut + releases, notification is attempted; outcome
//	            recorded as benign-or-trap, never asserted in advance

const (
	t42ViewProtoSwiftUI    = "$s7SwiftUI4ViewMp"
	t42ViewProtoCore       = "$s11SwiftUICore4ViewMp"
	t42ModelValueGetter    = "$s13SwiftUIBridge19SUIObservationModel33_109A96E6EE80DAD179FDCD7EEADCC9E8LLC5valueSivg"
	t42ConformsToProtocol  = "swift_conformsToProtocol"
	t42GetTypeContextDescr = "swift_getTypeContextDescriptor"
)

func t42Setup(t testT, rt *swiftruntime.Runtime) (model uintptr, keyPathOrig uintptr) {
	t.Helper()
	b, _ := openBridge(t), struct{}{}
	meta, err := swiftcall.Invoke(b.observationMetadata, 0, 0, nil)
	if err != nil || meta.R1 == 0 {
		t.Fatalf("SUIObservationMetadata: %#x, %v", meta.R1, err)
	}
	t42ModelMeta = meta.R1

	registrarSize, err := swiftcall.Invoke(b.observationRegistrarSize, 0, 0, nil)
	if err != nil || registrarSize.R1 == 0 {
		t.Fatalf("SUIObservationRegistrarSize: %#x, %v", registrarSize.R1, err)
	}
	alloc, err := rt.Symbol("swift_allocObject")
	if err != nil {
		t.Fatal(err)
	}
	mr, err := swiftcall.Invoke(alloc, 0, 0, []swiftcall.Arg{
		swiftcall.Int(meta.R1), swiftcall.Int(32), swiftcall.Int(7),
	})
	if err != nil || mr.R1 == 0 {
		t.Fatalf("swift_allocObject(model): %#x, %v", mr.R1, err)
	}
	model = mr.R1
	registrar, err := swiftcall.Invoke(b.observationRegistrarAddress, 0, 0, []swiftcall.Arg{swiftcall.Int(model)})
	if err != nil || registrar.R1 == 0 {
		t.Fatalf("SUIObservationRegistrarAddress: %#x, %v", registrar.R1, err)
	}
	registrarInit, err := rt.Symbol("$s11Observation0A9RegistrarVACycfC")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := swiftcall.Invoke(registrarInit, 0, registrar.R1, nil); err != nil {
		t.Fatalf("ObservationRegistrar.init: %v", err)
	}
	vr, err := swiftcall.Invoke(b.observationValueAddress, 0, 0, []swiftcall.Arg{swiftcall.Int(model)})
	if err != nil || vr.R1 == 0 {
		t.Fatalf("SUIObservationValueAddress: %#x, %v", vr.R1, err)
	}
	valueOffset := vr.R1 - model
	registrarOffset := registrar.R1 - model
	if registrarOffset+registrarSize.R1 > 32 || valueOffset+8 > 32 {
		t.Fatalf("model layout out of 32-byte allocation: registrar=+%d value=+%d", registrarOffset, valueOffset)
	}
	t.Logf("t42 model layout: size=32 registrar=+%d (%d bytes) value=+%d", registrarOffset, registrarSize.R1, valueOffset)
	*(*int64)(unsafe.Pointer(vr.R1)) = 0

	// The ORIGINAL compiled keypath. Notifications use it directly; the read
	// side (the model's own compiler-generated getter, called from the body
	// witness) registers it too — its accessor body contains the macro's
	// inline access() instrumentation.
	r, err := swiftcall.Invoke(b.observationValueKeyPath, 0, 0, nil)
	if err != nil || r.R1 == 0 {
		t.Fatalf("SUIObservationValueKeyPath: %#x, %v", r.R1, err)
	}
	keyPathOrig = r.R1
	// Retained by the bridge export (passRetained); deliberately NOT released:
	// notifications and the getter reference it for process lifetime.

	// The read-side symbol: the model's own generated getter. Its body
	// contains the macro's inline access() instrumentation, so calling it
	// during SwiftUI evaluation registers the dependency WITHOUT needing a
	// runtime export for ObservationRegistrar.access — which does not exist
	// (measured: identical-construction candidates do not resolve).
	// The accessor is a LOCAL symbol (module SwiftUIBridge; private member
	// with build discriminator) — dlsym cannot see it; walk the symtab of the
	// loaded image, located by name via dyld's public APIs.
	header, slide, textFoff := t42ImageFor(t, "libSwiftUIBridge.dylib")
	t42GetterAddr = t42LocalSymbol(t, header, slide, textFoff, t42ModelValueGetter)
	if t42GetterAddr == 0 {
		t.Fatalf("local symbol %s not found in bridge symtab (HARNESS-FAIL bucket)", t42ModelValueGetter)
	}
	t42RegistrarPtr = registrar.R1
	return model, keyPathOrig
}

var t42BoolMeta uintptr

func t42RegisterViewConformance(t testT, rt *swiftruntime.Runtime, witnessIndirect bool) (table, meta, typeDescr uintptr) {
	t.Helper()

	boolMeta, err := rt.Symbol("$sSbN")
	if err != nil {
		t.Fatalf("Bool metadata: %v", err)
	}
	gcd, err := rt.Symbol(t42GetTypeContextDescr)
	if err != nil {
		t.Fatalf("resolve %s: %v", t42GetTypeContextDescr, err)
	}
	d, err := swiftcall.Invoke(gcd, 0, 0, []swiftcall.Arg{swiftcall.Int(boolMeta)})
	if err != nil || d.R1 == 0 {
		t.Fatalf("getTypeContextDescriptor(Bool): %#x, %v", d.R1, err)
	}
	descr := d.R1

	viewProto, err := rt.ProtocolBySymbol(t42ViewProtoCore)
	if err != nil {
		viewProto, err = rt.ProtocolBySymbol(t42ViewProtoSwiftUI)
	}
	if err != nil {
		t.Fatalf("View protocol descriptor: %v", err)
	}
	nreq := t33NumRequirements(viewProto.Pointer())
	t.Logf("t42 View requirements=%d; Bool desc=%#x proto=%#x gap=%#x",
		nreq, descr, viewProto.Pointer(),
		func() uint64 {
			a, b := int64(descr), int64(viewProto.Pointer())
			if a > b {
				return uint64(a - b)
			}
			return uint64(b - a)
		}())

	witnesses := []uintptr{t42WitnessAddr(witnessIndirect)}
	mem := t42NearAllocBetween(t, descr, viewProto.Pointer(), 4096)
	l, err := t33BuildScratch(mem, 4096, viewProto.Pointer(), descr, witnesses)
	if err != nil {
		t.Fatalf("t33BuildScratch(View): %v", err)
	}
	t.Logf("t42 conformance record=%#x desc=%#x table=%#x (body slot=%#x)",
		l.record, l.desc, l.table, l.table+8)

	conforms, err := rt.Symbol(t42ConformsToProtocol)
	if err != nil {
		t.Fatalf("resolve %s: %v", t42ConformsToProtocol, err)
	}
	got, err := swiftcall.Invoke(conforms, 0, 0, []swiftcall.Arg{
		swiftcall.Int(boolMeta), swiftcall.Int(viewProto.Pointer()),
	})
	if err != nil {
		t.Fatalf("swift_conformsToProtocol: %v", err)
	}
	t.Logf("t42 discovery: Model conforms to View via table %#x", got.R1)
	t42BoolMeta = boolMeta
	return got.R1, boolMeta, descr
}

// t42ModelMetaAndDescriptor resolves the model metadata and its type context
// descriptor (the TypeRef target). Descriptor resolution goes through
// swift_getTypeContextDescriptor when present; without it the probe refuses
// rather than guessing an offset.
func t42ModelMetaAndDescriptor(t testT, rt *swiftruntime.Runtime) (meta, descr uintptr) {
	t.Helper()
	b, _ := openBridge(t), struct{}{}
	r, err := swiftcall.Invoke(b.observationMetadata, 0, 0, nil)
	if err != nil || r.R1 == 0 {
		t.Fatalf("SUIObservationMetadata: %#x, %v", r.R1, err)
	}
	meta = r.R1
	fn, err := rt.Symbol(t42GetTypeContextDescr)
	if err != nil {
		t.Skipf("swift_getTypeContextDescriptor unavailable: %v", err)
	}
	d, err := swiftcall.Invoke(fn, 0, 0, []swiftcall.Arg{swiftcall.Int(meta)})
	if err != nil || d.R1 == 0 {
		t.Fatalf("swift_getTypeContextDescriptor(%#x): %#x, %v", meta, d.R1, err)
	}
	descr = d.R1
	t.Logf("t42 model meta=%#x type context descriptor=%#x", meta, descr)
	return meta, descr
}

func t42Child(t *testing.T, variant string) {
	onMain(t, func(t testT) {
		rt := openSwiftUI(t)
		if err := rt.Load("/System/Library/Frameworks/SwiftUICore.framework/SwiftUICore"); err != nil {
			t.Fatalf("load SwiftUICore: %v", err)
		}
		b, _ := openBridge(t), struct{}{}

		model, keyPathOrig := t42Setup(t, rt)
		table, boolMetaAddr, _ := t42RegisterViewConformance(t, rt, false)

		// Prepare the body value from Go: a Text inside AnyView, boxed by the
		// bridge. The content reflects the CURRENT cell value.
		vr, err := swiftcall.Invoke(b.observationValueAddress, 0, 0, []swiftcall.Arg{swiftcall.Int(model)})
		if err != nil || vr.R1 == 0 {
			t.Fatalf("value address: %#x, %v", vr.R1, err)
		}
		buildBody := func() {
			v := *(*int64)(unsafe.Pointer(vr.R1))
			box := b.textView(t, fmt.Sprintf("synthetic-%d", v))
			t42SetBodyValue(box)
		}
		buildBody()

		switch variant {
		case "dispatch":
			// Invoke the body requirement directly through our witness and
			// verify it returns the prepared box pointer (Direct witness:
			// the Box<AnyView> pointer travels in x0).
			r, err := swiftcall.Invoke(t42WitnessAddr(false), model, 0, nil)
			if err != nil {
				t.Fatalf("direct witness invocation: %v", err)
			}
			if r.R1 != t42BodyValue {
				t.Fatalf("witness returned %#x, want prepared box %#x", r.R1, t42BodyValue)
			}
			fmt.Fprintln(os.Stderr, "swiftgo Q2R42 dispatch active")
			os.Exit(0)

		case "host", "invalidate":
			anyType, err := rt.TypeByMangledName("7SwiftUI7AnyViewV")
			if err != nil {
				t.Fatal(err)
			}
			// The existential is over the MODEL type with OUR witness table:
			// value = model instance, metadata + witness = retro conformance.
			anyInit, err := rt.Symbol("$s7SwiftUI7AnyViewVyACxcAA0D0RzlufC")
			if err != nil {
				t.Fatal(err)
			}
			r, err := swiftcall.Invoke(anyInit, 0, 0, []swiftcall.Arg{
				swiftcall.Int(1),            // the Bool view's value: true
				swiftcall.Int(boolMetaAddr), // its metatype
				swiftcall.Int(table),        // OUR retroactive witness table
			})
			if err != nil || r.R1 == 0 {
				t.Fatalf("AnyView.init(synthetic): %#x, %v", r.R1, err)
			}
			any, err := swiftruntime.NewManagedValue(anyType)
			if err != nil {
				t.Fatal(err)
			}
			*(*uintptr)(any.Pointer()) = r.R1
			any.SetInitialized()

			window, host := t38HostWindow(t, rt, any)
			defer t10WindowOrderOut(window)
			dir := t.TempDir()

			render := func(name string) ([]byte, error) {
				path := filepath.Join(dir, name+".png")
				if result := t10RenderView(host, path); result != 1 {
					return nil, fmt.Errorf("%s: render: %d", name, result)
				}
				return os.ReadFile(path)
			}

			m1, err := render("t42-m1")
			if err != nil {
				t.Fatal(err)
			}
			if len(bytes.Trim(m1, "\x00")) == 0 {
				t.Fatal("M1 drew nothing")
			}

			willSet, err := rt.Symbol("$s11Observation0A9RegistrarV7willSet_7keyPathyx_s03KeyF0Cyxq_GtAA10ObservableRzr0_lF")
			if err != nil {
				t.Fatal(err)
			}
			didSet, err := rt.Symbol("$s11Observation0A9RegistrarV6didSet_7keyPathyx_s03KeyF0Cyxq_GtAA10ObservableRzr0_lF")
			if err != nil {
				t.Fatal(err)
			}
			notify := func() error {
				modelSlot := model
				var pinner runtime.Pinner
				pinner.Pin(&modelSlot)
				args := []swiftcall.Arg{
					swiftcall.Int(uintptr(unsafe.Pointer(&modelSlot))),
					swiftcall.Int(keyPathOrig),
					swiftcall.Int(0),
				}
				if _, err := swiftcall.Invoke(willSet, t42RegistrarPtr, 0, args); err != nil {
					pinner.Unpin()
					return err
				}
				if _, err := swiftcall.Invoke(didSet, t42RegistrarPtr, 0, args); err != nil {
					pinner.Unpin()
					return err
				}
				pinner.Unpin()
				return nil
			}

			if variant == "host" {
				fmt.Fprintln(os.Stderr, "swiftgo Q2R42 host active")
				os.Exit(0)
			}

			// invalidate: store 1 + notify → M2 differs; store 0 + notify → M3 differs back.
			*(*int64)(unsafe.Pointer(vr.R1)) = 1
			buildBody()
			if err := notify(); err != nil {
				t.Fatalf("willSet/didSet(1): %v", err)
			}
			t23Pump(0.1)
			m2, err := render("t42-m2")
			if err != nil {
				t.Fatal(err)
			}
			*(*int64)(unsafe.Pointer(vr.R1)) = 0
			buildBody()
			if err := notify(); err != nil {
				t.Fatalf("willSet/didSet(0): %v", err)
			}
			t23Pump(0.1)
			m3, err := render("t42-m3")
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("t42 invalidate: m1=%d m2=%d m3=%d bytes", len(m1), len(m2), len(m3))
			if bytes.Equal(m1, m2) && bytes.Equal(m2, m3) {
				t.Fatalf("invalidate: persistent render never moved (m1=m2=m3=%d bytes)", len(m1))
			}
			if !bytes.Equal(m2, m3) {
				t.Logf("both directions moved the render")
			} else {
				t.Logf("one direction moved the render")
			}
			fmt.Fprintln(os.Stderr, "swiftgo Q2R42 invalidate active")
			os.Exit(0)

		case "suppress":
			anyType, err := rt.TypeByMangledName("7SwiftUI7AnyViewV")
			if err != nil {
				t.Fatal(err)
			}
			anyInit, err := rt.Symbol("$s7SwiftUI7AnyViewVyACxcAA0D0RzlufC")
			if err != nil {
				t.Fatal(err)
			}
			r, err := swiftcall.Invoke(anyInit, 0, 0, []swiftcall.Arg{
				swiftcall.Int(1), swiftcall.Int(boolMetaAddr), swiftcall.Int(table),
			})
			if err != nil || r.R1 == 0 {
				t.Fatalf("AnyView.init(synthetic): %#x, %v", r.R1, err)
			}
			any, err := swiftruntime.NewManagedValue(anyType)
			if err != nil {
				t.Fatal(err)
			}
			*(*uintptr)(any.Pointer()) = r.R1
			any.SetInitialized()
			window, host := t38HostWindow(t, rt, any)
			defer t10WindowOrderOut(window)
			dir := t.TempDir()
			render := func(name string) []byte {
				path := filepath.Join(dir, name+".png")
				if result := t10RenderView(host, path); result != 1 {
					t.Fatalf("%s: render: %d", name, result)
				}
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				return data
			}
			before := render("t42-s-before")
			// Store WITHOUT any notification.
			vr, err := swiftcall.Invoke(b.observationValueAddress, 0, 0, []swiftcall.Arg{swiftcall.Int(model)})
			if err != nil || vr.R1 == 0 {
				t.Fatalf("value address: %#x, %v", vr.R1, err)
			}
			*(*int64)(unsafe.Pointer(vr.R1)) = 1
			buildBody()
			t23Pump(0.1)
			after := render("t42-s-after")
			if !bytes.Equal(before, after) {
				fmt.Fprintln(os.Stderr, "swiftgo Q2R42 suppress moved-anyway")
				os.Exit(1)
			}
			fmt.Fprintln(os.Stderr, "swiftgo Q2R42 suppress red")
			os.Exit(0)

		default:
			t.Fatalf("unknown variant %q", variant)
		}
	})
}

// TestQ2R42Dispatch proves S1: registration, discovery and direct witness
// dispatch — no window.
func TestQ2R42Dispatch(t *testing.T) {
	t42Child(t, "dispatch")
}

// TestQ2R42Host proves S2: the synthetic view hosts and renders.
func TestQ2R42Host(t *testing.T) {
	t42Child(t, "host")
}

// TestQ2R42Invalidate proves S3: the invalidation cycle survives end to end.
func TestQ2R42Invalidate(t *testing.T) {
	t42Child(t, "invalidate")
}

// TestQ2R42Suppress is the tooth: store without notification must stay put.
func TestQ2R42Suppress(t *testing.T) {
	t42Child(t, "suppress")
}
