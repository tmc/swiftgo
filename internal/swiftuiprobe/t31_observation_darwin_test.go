//go:build darwin && arm64 && cgo && swiftuioracle

package swiftuiprobe

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

// TestT31CompiledObservationControl proves that the image oracle can observe
// SwiftUI invalidation from a compiler-synthesized Observation registrar before
// a hand-built registrar is attempted.
func TestT31CompiledObservationControl(t *testing.T) {
	if os.Getenv("SWIFTUI_T31_CHILD") != "1" {
		t.Skip("run by TestT31CompiledObservationOracle and its mutation")
	}
	onMain(t, func(t testT) {
		b, rt := openBridge(t), openSwiftUI(t)
		anyType, err := rt.TypeByMangledName("7SwiftUI7AnyViewV")
		if err != nil {
			t.Fatal(err)
		}
		value, err := swiftruntime.NewManagedValue(anyType)
		if err != nil {
			t.Fatal(err)
		}
		init := b.observationNew
		if os.Getenv("SWIFTUI_T31_BREAK_ATTACHMENT") == "1" {
			init = b.observationBreakNew
		}
		r, err := swiftcall.Invoke(init, 0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(value.Pointer()))})
		if err != nil || r.R1 == 0 {
			_ = value.Destroy()
			t.Fatalf("SUIObservationNew: %#x, %v", r.R1, err)
		}
		value.SetInitialized()
		model := r.R1
		defer rt.Release(model)
		window := t10HostWindow(t, rt, value)
		host := t10WindowContentView(window)
		if host == 0 {
			t.Fatal("Observation host content view is nil")
		}
		before := t14Render(t, host, "t31-before")
		if _, err := swiftcall.Invoke(b.observationSet, 0, 0, []swiftcall.Arg{swiftcall.Int(model), swiftcall.Int(1)}); err != nil {
			t.Fatalf("SUIObservationSet: %v", err)
		}
		t23Pump(0.1)
		after := t14Render(t, host, "t31-after")
		t10WindowOrderOut(window)
		if bytes.Equal(before, after) {
			if os.Getenv("SWIFTUI_T31_BREAK_ATTACHMENT") == "1" {
				fmt.Fprintln(os.Stderr, "swiftgo T31 attachment-break mutation active")
				os.Exit(1)
			}
			t.Fatalf("compiled Observation mutation did not rerender host: %d bytes", len(before))
		}
		fmt.Fprintln(os.Stderr, "swiftgo T31 compiled Observation control active")
		os.Exit(0)
	})
}

// TestT31DirectRegistrarControl uses the compiler-generated Model metadata and
// conformance, but allocates the instance and drives its registrar entirely
// from Go. It isolates class construction from the still-open question of
// synthesizing an Observable conformance and descriptor.
func TestT31DirectRegistrarControl(t *testing.T) {
	if os.Getenv("SWIFTUI_T31_DIRECT_CHILD") != "1" {
		t.Skip("run by the direct registrar child while Route C is under investigation")
	}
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
		keyPath, err := swiftcall.Invoke(b.observationValueKeyPath, 0, 0, nil)
		if err != nil || keyPath.R1 == 0 {
			t.Fatalf("SUIObservationValueKeyPath: %#x, %v", keyPath.R1, err)
		}
		defer rt.Release(keyPath.R1)
		registrarSize, err := swiftcall.Invoke(b.observationRegistrarSize, 0, 0, nil)
		if err != nil || registrarSize.R1 == 0 {
			t.Fatalf("SUIObservationRegistrarSize: %#x, %v", registrarSize.R1, err)
		}
		if registrarSize.R1 > 16 {
			t.Fatalf("ObservationRegistrar stride %d exceeds direct-probe budget", registrarSize.R1)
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
		if registrar.R1 < model.R1 || registrar.R1+registrarSize.R1 > model.R1+32 || value.R1 < model.R1 || value.R1+8 > model.R1+32 {
			t.Fatalf("Observation model layout registrar=%#x value=%#x lies outside 32-byte allocation %#x", registrar.R1, value.R1, model.R1)
		}
		*(*int64)(unsafe.Pointer(value.R1)) = 0

		anyType, err := rt.TypeByMangledName("7SwiftUI7AnyViewV")
		if err != nil {
			t.Fatal(err)
		}
		view, err := swiftruntime.NewManagedValue(anyType)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := swiftcall.Invoke(b.observationViewForExisting, 0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(view.Pointer())), swiftcall.Int(model.R1)}); err != nil {
			_ = view.Destroy()
			t.Fatalf("SUIObservationViewForExisting: %v", err)
		}
		view.SetInitialized()
		window := t10HostWindow(t, rt, view)
		host := t10WindowContentView(window)
		if host == 0 {
			t.Fatal("direct Observation host content view is nil")
		}
		before := t14Render(t, host, "t31-direct-before")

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
		args := []swiftcall.Arg{swiftcall.Int(uintptr(unsafe.Pointer(&modelSlot))), swiftcall.Int(keyPath.R1), swiftcall.Int(witness)}
		if os.Getenv("SWIFTUI_T31_DIRECT_SKIP_NOTIFICATION") != "1" {
			if _, err := swiftcall.Invoke(willSet, registrar.R1, 0, args); err != nil {
				pinner.Unpin()
				t.Fatalf("ObservationRegistrar.willSet: %v", err)
			}
		}
		*(*int64)(unsafe.Pointer(value.R1)) = 1
		if os.Getenv("SWIFTUI_T31_DIRECT_SKIP_NOTIFICATION") != "1" {
			if _, err := swiftcall.Invoke(didSet, registrar.R1, 0, args); err != nil {
				pinner.Unpin()
				t.Fatalf("ObservationRegistrar.didSet: %v", err)
			}
		}
		pinner.Unpin()
		runtime.KeepAlive(modelSlot)
		t23Pump(0.1)
		after := t14Render(t, host, "t31-direct-after")
		t10WindowOrderOut(window)
		if bytes.Equal(before, after) {
			if os.Getenv("SWIFTUI_T31_DIRECT_SKIP_NOTIFICATION") == "1" {
				fmt.Fprintln(os.Stderr, "swiftgo T31 direct notification mutation active")
				os.Exit(1)
			}
			t.Fatalf("direct registrar mutation did not rerender host: %d bytes", len(before))
		}
		fmt.Fprintln(os.Stderr, "swiftgo T31 direct registrar control active")
		os.Exit(0)
	})
}

func TestT31DirectRegistrarOracle(t *testing.T) {
	t31DirectChild(t, nil, "swiftgo T31 direct registrar control active", false)
}

func TestT31DirectRegistrarMutation(t *testing.T) {
	t31DirectChild(t, []string{"SWIFTUI_T31_DIRECT_SKIP_NOTIFICATION=1"}, "swiftgo T31 direct notification mutation active", true)
}

func t31DirectChild(t *testing.T, extra []string, marker string, wantFailure bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestT31DirectRegistrarControl$", "-test.timeout=20s")
	cmd.Env = append(os.Environ(), "SWIFTUI_T31_DIRECT_CHILD=1")
	cmd.Env = append(cmd.Env, extra...)
	out, err := cmd.CombinedOutput()
	if (wantFailure && err == nil) || (!wantFailure && err != nil) || !bytes.Contains(out, []byte(marker)) || ctx.Err() != nil {
		t.Fatalf("T31 direct registrar child: %v: %s", err, out)
	}
}

func TestT31CompiledObservationOracle(t *testing.T) {
	t31Child(t, nil, "swiftgo T31 compiled Observation control active", false)
}

func TestT31CompiledObservationMutation(t *testing.T) {
	t31Child(t, []string{"SWIFTUI_T31_BREAK_ATTACHMENT=1"}, "swiftgo T31 attachment-break mutation active", true)
}

func t31Child(t *testing.T, extra []string, marker string, wantFailure bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestT31CompiledObservationControl$", "-test.timeout=20s")
	cmd.Env = append(os.Environ(), "SWIFTUI_T31_CHILD=1")
	cmd.Env = append(cmd.Env, extra...)
	out, err := cmd.CombinedOutput()
	if (wantFailure && err == nil) || (!wantFailure && err != nil) || !bytes.Contains(out, []byte(marker)) || ctx.Err() != nil {
		t.Fatalf("T31 compiled Observation child: %v: %s", err, out)
	}
}
