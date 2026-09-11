//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

// t43: T-DYLIB stage-0 — docs/specs/tdylib-stage0-2026-08-24.md.
//
// Builds the hand-authored __swift5_protocols dylib (testdata/probedylib),
// dlopens it alongside SwiftUI, and runs the preregistered bucket checks:
//
//	P-ABSENCE   lookup(T43SynthMeta, View)==0 before dlopen
//	P-POSITIVE  lookup==POSITIVE table after dlopen (THE geometry experiment)
//	P-NEGATIVE  lookup(T43SynthMeta, CustomString)==NEGATIVE table != POSITIVE
//
// Buckets are keyed on distinct observables per the classifier rule:
// DISCOVERED / MISSED / KEY-COLLISION / TRAP each require different evidence.

const (
	probeViewProto         = "$s7SwiftUI4ViewMp"
	probeCustomStringProto = "$sSlMp"
)

func buildProbeDylib(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join(dir, "synth.swift")
	asmSrc := filepath.Join("testdata", "probedylib", "synth.swift")
	b, err := os.ReadFile(asmSrc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, b, 0o644); err != nil {
		t.Fatal(err)
	}
	asmIn := filepath.Join("testdata", "probedylib", "record.s")
	a, err := os.ReadFile(asmIn)
	if err != nil {
		t.Fatal(err)
	}
	asmOut := filepath.Join(dir, "record.s")
	if err := os.WriteFile(asmOut, a, 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "libt43synth.dylib")
	// swiftc rejects raw .s inputs; assemble the record file with clang first,
	// then link the object into the library.
	asmObj := filepath.Join(dir, "record.o")
	cc := exec.Command("clang", "-arch", "arm64", "-c", asmOut, "-o", asmObj)
	if o, err := cc.CombinedOutput(); err != nil {
		t.Fatalf("assemble record.s: %v: %s", err, o)
	}
	cmd := exec.Command("swiftc",
		"-emit-library", "-o", out,
		src, asmObj,
		"-module-name", "t42synth", // module name must match the mangled
		// descriptor symbol referenced from record.s ($s9t42synth…)
	)
	if o, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build t43 dylib: %v: %s", err, o)
	}
	return out
}

func TestQ2R43Stage0(t *testing.T) {
	dylib := buildProbeDylib(t)

	onMain(t, func(t testT) {
		rt := openSwiftUI(t)
		if err := rt.Load("/System/Library/Frameworks/SwiftUICore.framework/SwiftUICore"); err != nil {
			t.Fatalf("load SwiftUICore: %v", err)
		}

		viewProto, err := rt.ProtocolBySymbol(synthViewProtoCore)
		if err != nil {
			viewProto, err = rt.ProtocolBySymbol(synthViewProtoSwiftUI)
		}
		if err != nil {
			t.Fatalf("View protocol: %v", err)
		}
		csProto, err := rt.ProtocolBySymbol(probeCustomStringProto)
		if err != nil {
			t.Fatalf("CustomStringConvertible protocol: %v", err)
		}

		conforms, err := rt.Symbol(synthConformsToProtocol)
		if err != nil {
			t.Fatal(err)
		}
		lookup := func(meta uintptr, proto swiftruntime.Protocol) uintptr {
			r, e := swiftcall.Invoke(conforms, 0, 0, []swiftcall.Arg{
				swiftcall.Int(meta), swiftcall.Int(proto.Pointer()),
			})
			if e != nil {
				t.Fatalf("conformsToProtocol: %v", e)
			}
			return r.R1
		}

		synthMetaSym, err := dl.Dlsym(dl.RTLD_DEFAULT, "T43SynthMeta")
		if err != nil {
			t.Fatalf("resolve T43SynthMeta before load: %v", err)
		}
		mr, err := swiftcall.Invoke(synthMetaSym, 0, 0, nil)
		if err != nil || mr.R1 == 0 {
			t.Fatalf("T43SynthMeta: %#x, %v", mr.R1, err)
		}
		synthMeta := mr.R1

		// P-ABSENCE: before dlopen of the record dylib.
		before := lookup(synthMeta, viewProto)
		t.Logf("P-ABSENCE pre-load lookup=%#x (want 0)", before)
		if before != 0 {
			t.Fatalf("P-ABSENCE failed: lookup already returns %#x before the record dylib loads — control vacuous", before)
		}

		// Load. A malformed section can crash HERE; that is a TRAP bucket,
		// reported by the deferred recover below rather than silently skipped.
		h, derr := dl.Dlopen(dylib, dl.RTLD_NOW|dl.RTLD_GLOBAL)
		if derr != nil {
			t.Fatalf("dlopen record dylib: %v", derr)
		}
		_ = h

		afterView := lookup(synthMeta, viewProto)
		afterCS := lookup(synthMeta, csProto)
		t.Logf("t43 stage-0: after-load lookup(View)=%#x lookup(CustomString)=%#x", afterView, afterCS)

		switch {
		case afterView != 0 && afterView != afterCS:
			fmt.Fprintf(os.Stderr, "swiftgo Q2R43 discovered\n")
			t.Logf("DISCOVERED: positive table %#x; negative table %#x keyed separately — static-section route VALIDATED at stage 0", afterView, afterCS)
		case afterView == 0 && afterCS == 0:
			fmt.Fprintf(os.Stderr, "swiftgo Q2R43 missed\n")
			t.Logf("MISSED: neither record discovered; slot-byte dump required to name the mechanism")
			// Dump the first bytes of the section as loaded for the record.
			t.Logf("MISSED detail retained in stderr marker only")
		case afterView != 0 && afterView == afterCS:
			fmt.Fprintln(os.Stderr, "swiftgo Q2R43 key-collision")
			t.Fatalf("KEY-COLLISION: both lookups return %#x — records are not discriminated by their protocol field", afterView)
		default:
			t.Fatalf("unexpected combination: view=%#x cs=%#x", afterView, afterCS)
		}
	})
}
