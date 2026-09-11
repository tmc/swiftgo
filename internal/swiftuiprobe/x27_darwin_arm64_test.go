//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/swiftcall"
)

// The x27 probe.
//
// callback_trampolines_darwin_arm64.s materialises a Go global's address with
// ADRP into R27 and then tail-jumps to the callback, never saving R27. Under
// AAPCS64 x27 is callee-saved, so a caller holding a live value there gets it
// destroyed.
//
// Go cannot witness this. Go's arm64 assembler reserves R27 as REGTMP
// (cmd/internal/obj/arm64: REGTMP = REG_R27), so Go compiler-generated code
// never keeps a live value in x27 across a call -- which is why every attempt
// to build a Go probe with "real register pressure" was vacuous, and why the
// risk sat unmeasured. The callers that matter are Swift, which is AAPCS64.
// testdata/x27probe.c is that caller.

// x27TrampolineUnderTest names one trampoline and the callback global it
// jumps through. The callback is swapped for a no-op during the probe: the
// real ones write through the pointer in x8, and the probe passes a scratch
// word rather than a real Swift indirect result.
type x27TrampolineUnderTest struct {
	name string
	addr func() uintptr
	cb   *uintptr
}

func x27Trampolines() []x27TrampolineUnderTest {
	initCallbacks()
	return []x27TrampolineUnderTest{
		{"genericTrampoline", func() uintptr { return genericTrampolineAddr }, &genericCb},
		{"badGenericTrampoline", func() uintptr { return badGenericTrampolineAddr }, &badGenericCb},
		{"anyViewTrampoline", func() uintptr { return anyViewTrampolineAddr }, &anyViewCb},
		{"badAnyViewTrampoline", func() uintptr { return badAnyViewTrampolineAddr }, &badAnyViewCb},
		{"t1TupleTrampoline", func() uintptr { return t1TupleTrampolineAddr }, &t1TupleCb},
		{"t1SwapTrampoline", func() uintptr { return t1SwapTrampolineAddr }, &t1SwapCb},
		{"t1ThreeTrampoline", func() uintptr { return t1ThreeTrampolineAddr }, &t1ThreeCb},
		{"t1TenTrampoline", func() uintptr { return t1TenTrampolineAddr }, &t1TenCb},
		{"t7CondTrampoline", func() uintptr { return t7CondTrampolineAddr }, &t7CondCb},
	}
}

// buildX27Probe compiles testdata/x27probe.c and returns the dylib path.
//
// A missing clang FAILS rather than skips. A skipped gate is not evidence, and
// this one exists to answer a question that has been open precisely because
// nobody could answer it.
func buildX27Probe(t *testing.T) string {
	t.Helper()
	clang, err := exec.LookPath("clang")
	if err != nil {
		t.Fatalf("clang is required to build the x27 probe and was not found: %v", err)
	}
	out := filepath.Join(t.TempDir(), "x27probe.dylib")
	cmd := exec.Command(clang, "-O2", "-arch", "arm64", "-shared", "-o", out, "testdata/x27probe.c")
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("building the x27 probe: %v: %s", err, b)
	}
	return out
}

// x27ProbeIsLiveAcrossCall is the gate the probe has to pass before its
// verdict counts.
//
// It disassembles the built dylib -- a real Mach-O, never go test's
// os.Args[0], which objdump exits 0 on while producing nothing -- and requires
// that x27 is written before the blr and read after it. A probe whose compiler
// sank the sentinel to the stack around the call would report every callee as
// well behaved and would be a check that cannot fail.
func x27ProbeIsLiveAcrossCall(t *testing.T, dylib string) {
	t.Helper()
	cmd := exec.Command("objdump", "-d", "--disassemble-symbols=_x27probe_call", dylib)
	b, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("objdump of the x27 probe: %v: %s", err, b)
	}
	if len(b) == 0 {
		t.Fatal("objdump of the x27 probe produced no output")
	}
	text := string(b)
	write := regexp.MustCompile(`(?m)^\s*[0-9a-f]+:.*\bmov\s+x27,`)
	call := regexp.MustCompile(`(?m)^\s*[0-9a-f]+:.*\bblr\b`)
	read := regexp.MustCompile(`(?m)^\s*[0-9a-f]+:.*\bmov\s+x0, x27\b`)
	wi, ci, ri := write.FindStringIndex(text), call.FindStringIndex(text), read.FindStringIndex(text)
	if wi == nil || ci == nil || ri == nil {
		t.Fatalf("x27 probe does not have the shape it claims (write=%v call=%v read=%v):\n%s",
			wi != nil, ci != nil, ri != nil, text)
	}
	if !(wi[0] < ci[0] && ci[0] < ri[0]) {
		t.Fatalf("x27 is not live across the call site in the probe:\n%s", text)
	}
	t.Logf("x27 probe gate: sentinel written at %d, blr at %d, read back at %d", wi[0], ci[0], ri[0])
}

const x27Sentinel = 0x5eed1234abcd

// TestE5TrampolinesPreserveX27 is the measurement the e5 trampolines have been
// waiting on.
//
// It is written as the requirement, not as a description of today's behaviour:
// AAPCS64 says a callee preserves x27, so every trampoline must return the
// sentinel unchanged. When it was first run all nine destroyed it.
func TestE5TrampolinesPreserveX27(t *testing.T) {
	dylib := buildX27Probe(t)
	x27ProbeIsLiveAcrossCall(t, dylib)

	lib, err := purego.Dlopen(dylib, purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	call, err := purego.Dlsym(lib, "x27probe_call")
	if err != nil {
		t.Fatal(err)
	}
	noop, err := purego.Dlsym(lib, "x27probe_noop")
	if err != nil {
		t.Fatal(err)
	}

	var scratch [4]uintptr
	probe := func(target uintptr) uintptr {
		r, err := swiftcall.Invoke(call, 0, 0, []swiftcall.Arg{
			swiftcall.Int(target), swiftcall.Int(x27Sentinel),
			swiftcall.Int(uintptr(unsafe.Pointer(&scratch[0]))), swiftcall.Int(0),
		})
		if err != nil {
			t.Fatalf("x27 probe call: %v", err)
		}
		return r.R1
	}

	// The control comes first. If a callee that provably does not touch x27
	// still comes back with the sentinel destroyed, the probe is measuring
	// itself and every verdict below is worthless.
	if got := probe(noop); got != x27Sentinel {
		t.Fatalf("control: x27probe_noop destroyed x27: got %#x, want %#x; the probe is broken "+
			"and says nothing about the trampolines", got, x27Sentinel)
	}

	// A no-op standing in for each real callback. The trampolines pass x8 and
	// x20 through to it and the real ones write through x8.
	stub := purego.NewCallback(func(a, b uintptr) {})
	for _, tt := range x27Trampolines() {
		t.Run(tt.name, func(t *testing.T) {
			if tt.addr() == 0 {
				t.Fatalf("%s address is zero; initCallbacks did not run", tt.name)
			}
			saved := *tt.cb
			*tt.cb = stub
			defer func() { *tt.cb = saved }()
			if got := probe(tt.addr()); got != x27Sentinel {
				t.Fatalf("%s did not preserve x27: got %#x, want %#x. AAPCS64 makes x27 "+
					"callee-saved; this trampoline materialises a Go global with ADRP into "+
					"R27 and tail-jumps without saving it", tt.name, got, x27Sentinel)
			}
		})
	}
}
