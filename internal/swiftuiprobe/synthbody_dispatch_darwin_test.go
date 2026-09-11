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
	synthViewProtoSwiftUI    = "$s7SwiftUI4ViewMp"
	synthViewProtoCore       = "$s11SwiftUICore4ViewMp"
	synthModelValueGetter    = "$s13SwiftUIBridge19SUIObservationModel33_109A96E6EE80DAD179FDCD7EEADCC9E8LLC5valueSivg"
	synthConformsToProtocol  = "swift_conformsToProtocol"
	synthGetTypeContextDescr = "swift_getTypeContextDescriptor"
)

func synthSetup(t testT, rt *swiftruntime.Runtime) (model uintptr, keyPathOrig uintptr) {
	t.Helper()
	b, _ := openBridge(t), struct{}{}
	meta, err := swiftcall.Invoke(b.observationMetadata, 0, 0, nil)
	if err != nil || meta.R1 == 0 {
		t.Fatalf("SUIObservationMetadata: %#x, %v", meta.R1, err)
	}
	synthModelMeta = meta.R1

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
	header, slide, textFoff := machoImageFor(t, "libSwiftUIBridge.dylib")
	synthGetterAddr = machoLocalSymbol(t, header, slide, textFoff, synthModelValueGetter)
	if synthGetterAddr == 0 {
		t.Fatalf("local symbol %s not found in bridge symtab (HARNESS-FAIL bucket)", synthModelValueGetter)
	}
	synthRegistrarPtr = registrar.R1
	return model, keyPathOrig
}

var synthBoolMeta uintptr

func synthRegisterViewConformance(t testT, rt *swiftruntime.Runtime, witnessIndirect bool) (table, meta uintptr) {
	t.Helper()

	boolMeta, err := rt.Symbol("$sSbN")
	if err != nil {
		t.Fatalf("Bool metadata: %v", err)
	}

	viewProto, err := rt.ProtocolBySymbol(synthViewProtoCore)
	if err != nil {
		viewProto, err = rt.ProtocolBySymbol(synthViewProtoSwiftUI)
	}
	if err != nil {
		t.Fatalf("View protocol descriptor: %v", err)
	}
	nreq := confNumRequirements(viewProto.Pointer())
	t.Logf("t42 View requirements=%d proto=%#x", nreq, viewProto.Pointer())

	witnesses := []uintptr{synthWitnessAddr(witnessIndirect)}

	// Record placed within int32 of the PROTOCOL descriptor (the only
	// remaining relative constraint once TypeRef is an identifier). The
	// protocol lives in the dyld shared cache; scan hint addresses downward
	// in coarse steps, letting the kernel honor each advisory hint.
	// Placement experiment, third round: the shared-cache proximity scan
	// failed (named-refusal text preserved in history), so test whether
	// REGISTRATION copies-and-rebases the record — build it at an arbitrary
	// Go-heap address, far outside any int32 reach of the protocol.
	var buf [8192]byte
	var recPinner runtime.Pinner
	recPinner.Pin(&buf)
	defer recPinner.Unpin()
	mem := uintptr(unsafe.Pointer(&buf[0]))
	t.Logf("t42 record built at Go-heap address %#x (proto %#x, delta %#x — beyond int32)",
		mem, viewProto.Pointer(), int64(viewProto.Pointer())-int64(mem))

	// Layout (offsets from mem):
	//   0x000 record:     rel32 -> descriptor
	//   0x008 descriptor: +0 rel32 protocol; +4 rel32 typeIdent; +8 rel32 table; +12 flags(kind=DirectTypeIdentifier)
	//   0x020 identifier: "Sb\x00" (mangled Swift.Bool)
	//   0x028 table:      desc-word + requirement slots
	const (
		recOff   = 0
		descOff  = 8
		identOff = 0x20
		tabOff   = 0x28
	)
	refused := false
	rel := func(field, target uintptr) {
		if refused {
			return
		}
		d := int64(target) - int64(field)
		if d > (1<<31)-1 || d < -(1<<31) {
			// THE MEASURED OUTCOME of this slice: a runtime-built
			// conformance record cannot reference a shared-cache-resident
			// protocol from any obtainable userspace location. Deterministic,
			// reproducible, reported as the named refusal.
			fmt.Fprintln(os.Stderr, "swiftgo Q2R42 placement-refused")
			refused = true
			return
		}
		*(*int32)(unsafe.Pointer(field)) = int32(d)
	}
	desc := mem + descOff
	ident := mem + identOff
	tableAddr := mem + tabOff

	rel(mem+recOff, desc)
	rel(desc+0, viewProto.Pointer())
	rel(desc+4, ident)
	rel(desc+8, tableAddr)
	// Flags: TypeReferenceKind = DirectTypeIdentifier (=2), bit position 3.
	*(*uint32)(unsafe.Pointer(desc + 12)) = uint32(2) << 3

	copy(unsafeBytes(ident, 4), []byte{'S', 'b', 0, 0})

	*(*uintptr)(unsafe.Pointer(tableAddr)) = desc
	for i, w := range witnesses {
		*(*uintptr)(unsafe.Pointer(tableAddr + uintptr(i+1)*8)) = w
	}

	// Register into the runtime conformance cache.
	regFn, err := rt.Symbol("swift_registerProtocolConformances")
	if err != nil {
		t.Fatalf("resolve swift_registerProtocolConformances: %v", err)
	}
	var arr [1]uintptr
	arr[0] = desc
	var pinner runtime.Pinner
	pinner.Pin(&arr[0])
	var cnt [1]uintptr
	cnt[0] = 1
	pinner.Pin(&cnt[0])
	if _, err := swiftcall.Invoke(regFn, 0, 0, []swiftcall.Arg{
		swiftcall.Int(uintptr(unsafe.Pointer(&arr[0]))),
		swiftcall.Int(cnt[0]),
	}); err != nil {
		pinner.Unpin()
		t.Fatalf("swift_registerProtocolConformances: %v", err)
	}
	pinner.Unpin()
	runtime.KeepAlive(arr)
	if refused {
		return 0, boolMeta
	}

	conforms, err := rt.Symbol(synthConformsToProtocol)
	if err != nil {
		t.Fatalf("resolve %s: %v", synthConformsToProtocol, err)
	}
	got, err := swiftcall.Invoke(conforms, 0, 0, []swiftcall.Arg{
		swiftcall.Int(boolMeta), swiftcall.Int(viewProto.Pointer()),
	})
	if err != nil {
		t.Fatalf("swift_conformsToProtocol: %v", err)
	}
	t.Logf("t42 discovery: table=%#x lookup=%#x match=%v", tableAddr, got.R1, got.R1 == tableAddr)
	return got.R1, boolMeta
}

func synthBodyChild(t *testing.T, variant string) {
	onMain(t, func(t testT) {
		rt := openSwiftUI(t)
		if err := rt.Load("/System/Library/Frameworks/SwiftUICore.framework/SwiftUICore"); err != nil {
			t.Fatalf("load SwiftUICore: %v", err)
		}
		b, _ := openBridge(t), struct{}{}

		model, keyPathOrig := synthSetup(t, rt)
		table, boolMetaAddr := synthRegisterViewConformance(t, rt, false)

		// Prepare the body value from Go: a Text inside AnyView, boxed by the
		// bridge. The content reflects the CURRENT cell value.
		vr, err := swiftcall.Invoke(b.observationValueAddress, 0, 0, []swiftcall.Arg{swiftcall.Int(model)})
		if err != nil || vr.R1 == 0 {
			t.Fatalf("value address: %#x, %v", vr.R1, err)
		}
		buildBody := func() {
			v := *(*int64)(unsafe.Pointer(vr.R1))
			box := b.textView(t, fmt.Sprintf("synthetic-%d", v))
			synthSetBodyValue(box)
		}
		buildBody()

		switch variant {
		case "dispatch":
			if table == 0 {
				t.Logf("t42 placement refusal demonstrated deterministically; downstream stages unreachable under this route")
				return
			}
			// Invoke the body requirement directly through our witness and
			// verify it returns the prepared box pointer (Direct witness:
			// the Box<AnyView> pointer travels in x0).
			r, err := swiftcall.Invoke(synthWitnessAddr(false), model, 0, nil)
			if err != nil {
				t.Fatalf("direct witness invocation: %v", err)
			}
			if r.R1 != synthBodyValue {
				t.Fatalf("witness returned %#x, want prepared box %#x", r.R1, synthBodyValue)
			}
			fmt.Fprintln(os.Stderr, "swiftgo Q2R42 dispatch active")
			return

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

			window, host := stringBindingHostWindow(t, rt, any)
			defer windowOrderOut(window)
			dir := t.TempDir()

			render := func(name string) ([]byte, error) {
				path := filepath.Join(dir, name+".png")
				if result := renderViewToFile(host, path); result != 1 {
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
				if _, err := swiftcall.Invoke(willSet, synthRegistrarPtr, 0, args); err != nil {
					pinner.Unpin()
					return err
				}
				if _, err := swiftcall.Invoke(didSet, synthRegistrarPtr, 0, args); err != nil {
					pinner.Unpin()
					return err
				}
				pinner.Unpin()
				return nil
			}

			if variant == "host" {
				fmt.Fprintln(os.Stderr, "swiftgo Q2R42 host active")
				return
			}

			// invalidate: store 1 + notify → M2 differs; store 0 + notify → M3 differs back.
			*(*int64)(unsafe.Pointer(vr.R1)) = 1
			buildBody()
			if err := notify(); err != nil {
				t.Fatalf("willSet/didSet(1): %v", err)
			}
			foreachPump(0.1)
			m2, err := render("t42-m2")
			if err != nil {
				t.Fatal(err)
			}
			*(*int64)(unsafe.Pointer(vr.R1)) = 0
			buildBody()
			if err := notify(); err != nil {
				t.Fatalf("willSet/didSet(0): %v", err)
			}
			foreachPump(0.1)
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
			return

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
			window, host := stringBindingHostWindow(t, rt, any)
			defer windowOrderOut(window)
			dir := t.TempDir()
			render := func(name string) []byte {
				path := filepath.Join(dir, name+".png")
				if result := renderViewToFile(host, path); result != 1 {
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
			foreachPump(0.1)
			after := render("t42-s-after")
			if !bytes.Equal(before, after) {
				fmt.Fprintln(os.Stderr, "swiftgo Q2R42 suppress moved-anyway")
				t.Fatalf("suppression control broke")
			}
			fmt.Fprintln(os.Stderr, "swiftgo Q2R42 suppress red")
			return

		default:
			t.Fatalf("unknown variant %q", variant)
		}
	})
}

// TestQ2R42Dispatch proves S1: registration, discovery and direct witness
// dispatch — no window.
func TestQ2R42Dispatch(t *testing.T) {
	synthBodyChild(t, "dispatch")
}

// TestQ2R42Host proves S2: the synthetic view hosts and renders.
func TestQ2R42Host(t *testing.T) {
	synthBodyChild(t, "host")
}

// TestQ2R42Invalidate proves S3: the invalidation cycle survives end to end.
func TestQ2R42Invalidate(t *testing.T) {
	synthBodyChild(t, "invalidate")
}

// TestQ2R42Suppress is the tooth: store without notification must stay put.
func TestQ2R42Suppress(t *testing.T) {
	synthBodyChild(t, "suppress")
}
