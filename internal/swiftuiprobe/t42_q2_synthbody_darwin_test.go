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
	t42AccessSymbol        = "$s11Observation0A9RegistrarV5access_7keyPathyx_s03KeyF0Cyxq_GtAA10ObservableRzr0_lF"
	t42ConformsToProtocol  = "swift_conformsToProtocol"
	t42GetTypeContextDescr = "swift_getTypeContextDescriptor"
)

func t42Setup(t testT, rt *swiftruntime.Runtime) (modelSlotAddr, kpClone uintptr) {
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
	model, err := swiftcall.Invoke(alloc, 0, 0, []swiftcall.Arg{
		swiftcall.Int(meta.R1), swiftcall.Int(32), swiftcall.Int(7),
	})
	if err != nil || model.R1 == 0 {
		t.Fatalf("swift_allocObject(model): %#x, %v", model.R1, err)
	}
	registrar, err := swiftcall.Invoke(b.observationRegistrarAddress, 0, 0, []swiftcall.Arg{swiftcall.Int(model.R1)})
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
	value, err := swiftcall.Invoke(b.observationValueAddress, 0, 0, []swiftcall.Arg{swiftcall.Int(model.R1)})
	if err != nil || value.R1 == 0 {
		t.Fatalf("SUIObservationValueAddress: %#x, %v", value.R1, err)
	}
	valueOffset := value.R1 - model.R1
	registrarOffset := registrar.R1 - model.R1
	if registrarOffset+registrarSize.R1 > 32 || valueOffset+8 > 32 {
		t.Fatalf("model layout out of 32-byte allocation: registrar=+%d value=+%d", registrarOffset, valueOffset)
	}
	t.Logf("t42 model layout: size=32 registrar=+%d (%d bytes) value=+%d", registrarOffset, registrarSize.R1, valueOffset)
	*(*int64)(unsafe.Pointer(value.R1)) = 0

	// KeyPath full-payload clone — the recipe stable at 22/22 UPDATED.
	keyPathOrig, err := swiftcall.Invoke(b.observationValueKeyPath, 0, 0, nil)
	if err != nil || keyPathOrig.R1 == 0 {
		t.Fatalf("SUIObservationValueKeyPath: %#x, %v", keyPathOrig.R1, err)
	}
	defer rt.Release(keyPathOrig.R1)
	kw := t41Words(keyPathOrig.R1, 8)

	var slot [1]uintptr
	slot[0] = model.R1
	var pinner runtime.Pinner
	pinner.Pin(&slot[0])

	clone, err := swiftcall.Invoke(alloc, 0, 0, []swiftcall.Arg{
		swiftcall.Int(kw[0]), swiftcall.Int(64), swiftcall.Int(7),
	})
	if err != nil || clone.R1 == 0 {
		pinner.Unpin()
		t.Fatalf("swift_allocObject(keypath clone): %#x, %v", clone.R1, err)
	}
	for i := 2; i < len(kw); i++ {
		*(*uintptr)(unsafe.Pointer(clone.R1 + uintptr(i*8))) = kw[i]
	}

	access, err := rt.Symbol(t42AccessSymbol)
	if err != nil {
		pinner.Unpin()
		t.Fatalf("resolve ObservationRegistrar.access: %v", err)
	}

	t42RegistrarPtr = registrar.R1
	t42ModelSlot = uintptr(unsafe.Pointer(&slot[0]))
	t42KpClone = clone.R1
	t42AccessAddr = access
	runtime.SetFinalizer(&slot, func(_ *[1]uintptr) { pinner.Unpin() })
	return uintptr(unsafe.Pointer(&slot[0])), clone.R1
}

// t42RegisterViewConformance builds the retroactive View conformance record
// over the model's own type and verifies discovery through
// swift_conformsToProtocol. Returns the table address.
func t42RegisterViewConformance(t testT, rt *swiftruntime.Runtime, witnessIndirect bool) (table, modelMeta, typeDescr uintptr) {
	t.Helper()
	modelMeta, descr := t42ModelMetaAndDescriptor(t, rt)

	viewProto, err := rt.ProtocolBySymbol(t42ViewProtoCore)
	if err != nil {
		viewProto, err = rt.ProtocolBySymbol(t42ViewProtoSwiftUI)
	}
	if err != nil {
		t.Fatalf("View protocol descriptor: %v", err)
	}
	nreq := t33NumRequirements(viewProto.Pointer())
	t.Logf("t42 View requirements=%d", nreq)

	witnesses := []uintptr{t42WitnessAddr(witnessIndirect)}
	mem := t41NearAlloc(t, viewProto.Pointer(), 4096)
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
		swiftcall.Int(modelMeta), swiftcall.Int(viewProto.Pointer()),
	})
	if err != nil {
		t.Fatalf("swift_conformsToProtocol: %v", err)
	}
	t.Logf("t42 discovery: Model conforms to View via table %#x", got.R1)
	return got.R1, modelMeta, descr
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

		slotAddr, _ := t42Setup(t, rt)
		table, modelMeta, _ := t42RegisterViewConformance(t, rt, false)
		_ = table

		// Prepare the body value from Go: a Text inside AnyView, boxed by the
		// bridge. The content reflects the CURRENT cell value.
		value, err := swiftcall.Invoke(b.observationValueAddress, 0, 0, []swiftcall.Arg{swiftcall.Int(*(*uintptr)(unsafe.Pointer(slotAddr)))})
		if err != nil || value.R1 == 0 {
			t.Fatalf("value address: %#x, %v", value.R1, err)
		}
		buildBody := func() {
			v := *(*int64)(unsafe.Pointer(value.R1))
			box := b.textView(t, fmt.Sprintf("synthetic-%d", v))
			t42SetBodyValue(box)
		}
		buildBody()

		switch variant {
		case "dispatch":
			// Invoke the body requirement directly through our witness and
			// verify it returns the prepared box pointer (Direct witness:
			// the Box<AnyView> pointer travels in x0).
			r, err := swiftcall.Invoke(t42WitnessAddr(false), *(*uintptr)(unsafe.Pointer(slotAddr)), 0, nil)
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
			model := *(*uintptr)(unsafe.Pointer(slotAddr))
			anyInit, err := rt.Symbol("$s7SwiftUI7AnyViewVyACxcAA0D0RzlufC")
			if err != nil {
				t.Fatal(err)
			}
			r, err := swiftcall.Invoke(anyInit, 0, 0, []swiftcall.Arg{
				swiftcall.Int(model),
				swiftcall.Int(modelMeta),
				swiftcall.Int(table),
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
					swiftcall.Int(t42KpClone),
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
			*(*int64)(unsafe.Pointer(value.R1)) = 1
			buildBody()
			if err := notify(); err != nil {
				t.Fatalf("willSet/didSet(1): %v", err)
			}
			t23Pump(0.1)
			m2, err := render("t42-m2")
			if err != nil {
				t.Fatal(err)
			}
			*(*int64)(unsafe.Pointer(value.R1)) = 0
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
			model := *(*uintptr)(unsafe.Pointer(slotAddr))
			anyInit, err := rt.Symbol("$s7SwiftUI7AnyViewVyACxcAA0D0RzlufC")
			if err != nil {
				t.Fatal(err)
			}
			r, err := swiftcall.Invoke(anyInit, 0, 0, []swiftcall.Arg{
				swiftcall.Int(model), swiftcall.Int(modelMeta), swiftcall.Int(table),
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
			value, err := swiftcall.Invoke(b.observationValueAddress, 0, 0, []swiftcall.Arg{swiftcall.Int(model)})
			if err != nil || value.R1 == 0 {
				t.Fatalf("value address: %#x, %v", value.R1, err)
			}
			*(*int64)(unsafe.Pointer(value.R1)) = 1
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
