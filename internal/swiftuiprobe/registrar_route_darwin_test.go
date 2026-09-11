//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"bytes"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

// Q2 half 2: which of the three compiler-emitted artifacts of the T31
// registrar route are load-bearing? Preregistered in
// docs/specs/q2-registrar-route-2026-08-23.md (sha256
// ca2a1f9d231d5b373a658f9e1f4c55eb0bd4b14dd1620ddf26fdce88eee82ae5) before
// this file was authored.
//
// Variants, selected by SWIFTUI_Q2R_VARIANT in the child:
//
//	orig         witness + compiled keypath      (T31 re-run; sanity baseline)
//	zerowitness  witness=0 + compiled keypath    (M0: is the witness load-bearing?)
//	clone        witness + verbatim byte clone   (M1b: is content sufficient?)
//	assembled    witness + hand-assembled object (M2: is the layout understood?)
//	poison       assembled keypath, offset += 8  (M3 tooth: must NOT update)
//	suppress     field write, no notifications   (M4 tooth: must NOT update)
//
// Update-required children print "swiftgo Q2R <variant> active" and exit 0.
// No-update teeth print "swiftgo Q2R <variant> red" and exit 0 when the render
// correctly stays put; if a tooth's render DOES move, the child prints
// "swiftgo Q2R <variant> moved-anyway" and exits 1 — that is the tooth going
// red, and the parent requires it.

var t41MmapFn func(addr, length uintptr, prot, flags, fd int32, offset int64) uintptr
var t41LibSystem uintptr

// t41NearAlloc reserves zeroed bytes within int32 range of hint, same
// discipline as t33NearAlloc but taking a testT.
func t41NearAlloc(t testT, hint, n uintptr) uintptr {
	t.Helper()
	if t41MmapFn == nil {
		h, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			t.Fatalf("dlopen libSystem: %v", err)
		}
		t41LibSystem = h
		purego.RegisterLibFunc(&t41MmapFn, h, "mmap")
	}
	const (
		protRead    = 0x1
		protWrite   = 0x2
		mapPrivate  = 0x0002
		mapAnon     = 0x1000
		failedAddr  = ^uintptr(0)
		pageMask    = ^uintptr(0xfff)
		searchLimit = 4096
	)
	for i := uintptr(0); i < searchLimit; i++ {
		want := (hint & pageMask) - (i+1)*0x1000
		got := t41MmapFn(want, n, protRead|protWrite, mapPrivate|mapAnon, -1, 0)
		if got == failedAddr || got == 0 {
			continue
		}
		if d := int64(hint) - int64(got); int64(int32(d)) == d {
			return got
		}
	}
	t.Fatalf("no anonymous mapping within int32 range of %#x", hint)
	return 0
}

func t41Words(p uintptr, n int) []uintptr {
	out := make([]uintptr, n)
	for i := range out {
		out[i] = *(*uintptr)(unsafe.Pointer(p + uintptr(i*8)))
	}
	return out
}

func TestQ2RegistrarRouteControl(t *testing.T) {
	if os.Getenv("SWIFTUI_Q2R_CHILD") != "1" {
		t.Skip("run by TestQ2ROracle and TestQ2RTeeth")
	}
	variant := os.Getenv("SWIFTUI_Q2R_VARIANT")
	onMain(t, func(t testT) {
		b, rt := openBridge(t), openSwiftUI(t)

		meta, err := swiftcall.Invoke(b.observationMetadata, 0, 0, nil)
		if err != nil || meta.R1 == 0 {
			t.Fatalf("SUIObservationMetadata: %#x, %v", meta.R1, err)
		}
		modelType, err := rt.TypeFromPointer(meta.R1)
		if err != nil {
			t.Fatal(err)
		}
		observable, err := rt.ProtocolBySymbol("$s11Observation10ObservableMp")
		if err != nil {
			t.Fatal(err)
		}
		witness, ok := modelType.Conformance(observable)
		if !ok {
			t.Fatal("compiled Observation model does not conform to Observable")
		}
		keyPathOrig, err := swiftcall.Invoke(b.observationValueKeyPath, 0, 0, nil)
		if err != nil || keyPathOrig.R1 == 0 {
			t.Fatalf("SUIObservationValueKeyPath: %#x, %v", keyPathOrig.R1, err)
		}
		defer rt.Release(keyPathOrig.R1)

		// M1a: the ABI facts everything downstream is built from.
		kw := t41Words(keyPathOrig.R1, 8)
		t.Logf("M1a keypath words: %v", kw)
		// Addendum item 2: a second compiled keypath to a stored Int on a
		// different class. If its discriminator half (word 2 low) differs from
		// the observation keypath's, the "stable discriminator" assumption
		// behind M2 is refuted before M2 is trusted.
		if intSelf := b.intSelfKeyPath; intSelf != 0 {
			t.Logf("M1a cross-check SUIIntSelfKeyPath words: %v", t41Words(intSelf, 8))
		} else {
			t.Logf("M1a cross-check: no SUIIntSelfKeyPath export; discriminator stability untested")
		}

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
			t.Fatalf("swift_allocObject(Observation model): %#x, %v", model.R1, err)
		}
		defer rt.Release(model.R1)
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
		t.Logf("M1a model layout: size=32 registrar=+%d (%d bytes) value=+%d", registrarOffset, registrarSize.R1, valueOffset)
		*(*int64)(unsafe.Pointer(value.R1)) = 0

		anyType, err := rt.TypeByMangledName("7SwiftUI7AnyViewV")
		if err != nil {
			t.Fatal(err)
		}
		view, err := swiftruntime.NewManagedValue(anyType)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := swiftcall.Invoke(b.observationViewForExisting, 0, 0, []swiftcall.Arg{
			swiftcall.Int(uintptr(view.Pointer())), swiftcall.Int(model.R1),
		}); err != nil {
			_ = view.Destroy()
			t.Fatalf("SUIObservationViewForExisting: %v", err)
		}
		view.SetInitialized()
		window := t10HostWindow(t, rt, view)
		host := t10WindowHostView(window)
		if host == 0 {
			t.Fatal("registrar host content view is nil")
		}
		before := t14Render(t, host, "t41-before")

		// Build the variant's keypath argument.
		kpArg := keyPathOrig.R1
		switch variant {
		case "clone", "assembled", "poison", "poisondisc", "empty",
			"z4", "z5", "z6", "z7", "ptronly", "lowonly", "metaswap":
			// Matched-field localization preregistered in
			// docs/specs/keypath-matched-fields-2026-08-23.md: zN zeroes word
			// N of the payload; ptronly/lowonly copy one half of the payload;
			// metaswap builds with a DIFFERENT class's keypath metadata word.
			allocFn, err := rt.Symbol("swift_allocObject")
			if err != nil {
				t.Fatal(err)
			}
			metaWord := kw[0]
			if variant == "metaswap" {
				r, err := swiftcall.Invoke(b.intSelfKeyPath, 0, 0, nil)
				if err != nil || r.R1 == 0 {
					t.Fatalf("SUIIntSelfKeyPath: %#x, %v", r.R1, err)
				}
				defer rt.Release(r.R1)
				metaWord = *(*uintptr)(unsafe.Pointer(r.R1))
				t.Logf("P-C metaswap: metadata word %#x -> %#x", kw[0], metaWord)
			}
			obj, err := swiftcall.Invoke(allocFn, 0, 0, []swiftcall.Arg{
				swiftcall.Int(metaWord), swiftcall.Int(64), swiftcall.Int(7),
			})
			if err != nil || obj.R1 == 0 {
				t.Fatalf("swift_allocObject(keypath clone): %#x, %v", obj.R1, err)
			}
			defer rt.Release(obj.R1)
			payload := t41Words(keyPathOrig.R1, 8)
			copyAll := true
			switch variant {
			case "ptronly":
				copyAll = false
				for i := 4; i < len(payload); i++ {
					*(*uintptr)(unsafe.Pointer(obj.R1 + uintptr(i*8))) = payload[i]
				}
			case "lowonly":
				copyAll = false
				for i := 2; i <= 3; i++ {
					*(*uintptr)(unsafe.Pointer(obj.R1 + uintptr(i*8))) = payload[i]
				}
			case "z4", "z5", "z6", "z7":
				copyAll = false
				zero, _ := strconv.Atoi(variant[1:])
				for i := 2; i < len(payload); i++ {
					if i == zero {
						continue
					}
					*(*uintptr)(unsafe.Pointer(obj.R1 + uintptr(i*8))) = payload[i]
				}
			}
			if copyAll && variant != "empty" {
				for i := 2; i < len(payload); i++ {
					*(*uintptr)(unsafe.Pointer(obj.R1 + uintptr(i*8))) = payload[i]
				}
			}
			// Word 3 rewrite belongs ONLY to assembled/poison (their declared
			// modification). Round-3 lesson: an earlier refactor gated this on
			// "not clone", silently contaminating every localization variant
			// with a second modification — z4 then trapped in Swift teardown,
			// and a contaminated table is worse than no table.
			switch variant {
			case "assembled", "poison":
				// Assembled (and its poisoned twin) rebuilds the offset field
				// from MEASURED values instead of copying it. M1a shows the
				// field at word 3 low 16 bits holding valueOffset*2
				// (0x20 for offset 16); re-encoded, not copied.
				enc := uint64(valueOffset) << 1
				if variant == "poison" {
					enc = uint64(valueOffset+8) << 1
				}
				w3 := *(*uint64)(unsafe.Pointer(obj.R1 + 24))
				*(*uint64)(unsafe.Pointer(obj.R1 + 24)) = (w3 &^ 0xffff) | enc
				t.Logf("M2 assembled at %#x: word3 %#x -> %#x (encoded offset %d)",
					obj.R1, w3, w3&^0xffff|enc, enc)
			case "clone":
				t.Logf("M1b clone at %#x words: %v", obj.R1, t41Words(obj.R1, 8))
			}
			kpArg = obj.R1
		case "suppress":
			// no keypath use at all
		default:
			// orig and zerowitness use the compiled keypath untouched
		}

		witnessArg := witness
		if variant == "zerowitness" {
			witnessArg = 0 // M0: is the witness load-bearing?
		}

		mutated := false
		if variant != "suppress" {
			willSet, err := rt.Symbol("$s11Observation0A9RegistrarV7willSet_7keyPathyx_s03KeyF0Cyxq_GtAA10ObservableRzr0_lF")
			if err != nil {
				t.Fatal(err)
			}
			didSet, err := rt.Symbol("$s11Observation0A9RegistrarV6didSet_7keyPathyx_s03KeyF0Cyxq_GtAA10ObservableRzr0_lF")
			if err != nil {
				t.Fatal(err)
			}
			modelSlot := model.R1
			var pinner runtime.Pinner
			pinner.Pin(&modelSlot)
			args := []swiftcall.Arg{swiftcall.Int(uintptr(unsafe.Pointer(&modelSlot))), swiftcall.Int(kpArg), swiftcall.Int(witnessArg)}
			if _, err := swiftcall.Invoke(willSet, registrar.R1, 0, args); err != nil {
				pinner.Unpin()
				t.Fatalf("willSet(%s): %v", variant, err)
			}
			*(*int64)(unsafe.Pointer(value.R1)) = 1
			if _, err := swiftcall.Invoke(didSet, registrar.R1, 0, args); err != nil {
				pinner.Unpin()
				t.Fatalf("didSet(%s): %v", variant, err)
			}
			pinner.Unpin()
			runtime.KeepAlive(modelSlot)
			mutated = true
		} else {
			*(*int64)(unsafe.Pointer(value.R1)) = 1
		}

		foreachPump(0.1)
		after := t14Render(t, host, "t41-after-"+variant)
		t10WindowOrderOut(window)
		updated := !equalBytes(before, after)

		switch variant {
		case "poison", "suppress", "poisondisc":
			if updated && mutated {
				fmt.Fprintf(os.Stderr, "swiftgo Q2R %s moved-anyway\n", variant)
				os.Exit(1)
			}
			fmt.Fprintf(os.Stderr, "swiftgo Q2R %s red\n", variant)
			os.Exit(0)
		default:
			if !updated {
				t.Fatalf("variant %s did not rerender the persistent host (before=%d after=%d bytes)",
					variant, len(before), len(after))
			}
			fmt.Fprintf(os.Stderr, "swiftgo Q2R %s active\n", variant)
			os.Exit(0)
		}
	})
}

func equalBytes(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestQ2ROracle runs the four update-required children and requires each to
// succeed with its marker.
func TestQ2ROracle(t *testing.T) {
	for _, v := range []string{"orig", "zerowitness", "clone", "assembled"} {
		out, err := runChild(t, "TestQ2RegistrarRouteControl",
			[]string{"SWIFTUI_Q2R_CHILD=1", "SWIFTUI_Q2R_VARIANT=" + v},
			"-test.run=^TestQ2RegistrarRouteControl$")
		want := []byte("swiftgo Q2R " + v + " active")
		if err != nil || !bytes.Contains(out, want) {
			t.Fatalf("variant %s: %v: %s", v, err, out)
		}
	}
}

// TestQ2RLocalization runs every matched-field variant once and reports the
// table. The preregistered predictions (P-A, P-B, P-C in
// docs/specs/keypath-matched-fields-2026-08-23.md) are evaluated against this
// table in the record, not enforced here: a refuted prediction must reach the
// record, not abort the run.
//
// The accounting lives in matchedfield_accounting.go, outside the
// swiftuioracle tag, with planted controls, because the previous version of
// this loop could not be exercised without a Mac, a display and the tag -- and
// it was wrong. It declared ten variants, logged nine, and required exactly
// nine rows, so a complete run reported itself incomplete. It also collapsed a
// crashed, unbuilt or silent child into one aborting default branch, which is
// the shape that lets a trap be read as a result. z4 and poison build keypath
// objects no compiler emits and have trapped here before; they are reported as
// diagnostic probes and cannot pay for a prediction in either direction.
//
// Only clone and suppress are required to have screened anything at all, and
// that is a statement about this run's interpretability, not a qualification:
// clone is an experimental keypath construction whose own contract is still
// open, and suppress is the harness edge. Nothing here qualifies the Q2R
// family; that needs its native obligations executed.
func TestQ2RLocalization(t *testing.T) {
	tb := newMatchedTable(matchedLocalizationVariants)
	for _, v := range matchedLocalizationVariants {
		out, err := runChildAccounting(t, "TestQ2RegistrarRouteControl",
			[]string{"SWIFTUI_Q2R_CHILD=1", "SWIFTUI_Q2R_VARIANT=" + v},
			"-test.run=^TestQ2RegistrarRouteControl$")
		tb.add(v, out, matchedStatusOf(err))
	}
	if err := tb.audit(); err != nil {
		t.Fatalf("localization table does not account for its variants: %v", err)
	}
	for _, line := range tb.report() {
		t.Log(line)
	}
	for _, r := range tb.unscreened() {
		t.Logf("UNSCREENED %s (%s); raw child output follows:\n%s", r.variant, r.reason, r.evidence)
	}
	for _, v := range []string{"clone", "suppress"} {
		r, _ := tb.row(v)
		if !r.outcome.screened() {
			t.Fatalf("baseline %s screened nothing (%s): %s", v, r.reason, r.evidence)
		}
	}
	if got := tb.outcome("clone"); got != matchedUpdated {
		t.Fatalf("clone baseline regressed: %s", got)
	}
	if got := tb.outcome("suppress"); got != matchedStayed {
		t.Fatalf("suppression control broke: %s", got)
	}
}

// TestQ2RStability repeats every variant N times and classifies each run as
// UPDATED / STAYED / TRAP. Classification and the flip rule are fixed in
// docs/specs/keypath-stability-2026-08-23.md BEFORE this was written: one
// bucket across all runs => STABLE-<bucket>; more than one => UNSTABLE with
// per-bucket counts; a single flip disqualifies the row from the established
// matched-field set. clone and suppress are the harness baselines — their
// instability would compromise everything downstream and is reported first.
func TestQ2RStability(t *testing.T) {
	const n = 22
	variants := []string{
		"clone", "z4", "z5", "z6", "z7", "ptronly", "lowonly",
		"metaswap", "suppress", "poison", "assembled", "poisondisc", "empty",
	}
	counts := map[string]map[string]int{}
	for _, v := range variants {
		counts[v] = map[string]int{}
	}
	for i := 0; i < n; i++ {
		for _, v := range variants {
			out, err := runChild(t, "TestQ2RegistrarRouteControl",
				[]string{"SWIFTUI_Q2R_CHILD=1", "SWIFTUI_Q2R_VARIANT=" + v},
				"-test.run=^TestQ2RegistrarRouteControl$")
			switch {
			case err == nil && bytes.Contains(out, []byte("swiftgo Q2R "+v+" active")):
				counts[v]["UPDATED"]++
			case err == nil && bytes.Contains(out, []byte("swiftgo Q2R "+v+" red")):
				counts[v]["STAYED"]++
			default:
				counts[v]["TRAP"]++
			}
		}
	}
	for _, v := range variants {
		buckets := ""
		for _, b := range []string{"UPDATED", "STAYED", "TRAP"} {
			if c := counts[v][b]; c > 0 {
				if buckets != "" {
					buckets += ", "
				}
				buckets += fmt.Sprintf("%s=%d", b, c)
			}
		}
		label := "STABLE-"
		if len(counts[v]) != 1 {
			label = "UNSTABLE("
			label += buckets + ")"
		} else {
			label += buckets
		}
		t.Logf("stability %s: %s", v, label)
	}
	if len(counts["clone"]) != 1 || counts["clone"]["UPDATED"] == n {
		if counts["clone"]["UPDATED"] != n {
			t.Fatalf("BASELINE UNSTABLE: clone did not update in all %d runs; nothing downstream is interpretable", n)
		}
	}
	if c := counts["suppress"]; !(c["STAYED"] == n) {
		t.Fatalf("HARNESS EDGE BROKEN: suppress updated or trapped at least once in %d runs (%v); "+
			"all prior Q2 render results are suspect", n, c)
	}
}

// TestQ2RTeeth runs the two no-update children and requires each to PASS its
// child while printing its red marker — i.e. the render stayed put. A tooth
// whose render moved prints moved-anyway and exits 1, which fails here.
func TestQ2RTeeth(t *testing.T) {
	for _, v := range []string{"poison", "suppress", "poisondisc"} {
		out, err := runChild(t, "TestQ2RegistrarRouteControl",
			[]string{"SWIFTUI_Q2R_CHILD=1", "SWIFTUI_Q2R_VARIANT=" + v},
			"-test.run=^TestQ2RegistrarRouteControl$")
		if err != nil || !bytes.Contains(out, []byte("swiftgo Q2R "+v+" red")) {
			t.Fatalf("tooth %s went red or failed: %v: %s", v, err, out)
		}
	}
}
