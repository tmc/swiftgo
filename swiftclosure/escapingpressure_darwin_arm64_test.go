//go:build darwin && arm64

package swiftclosure

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftstring"
)

// The escaping pressure probe is built separately, and with -O, for the
// reason the value one is: at -Onone the callee spills and reloads around
// every call, so nothing of the callee's lives in x19-x28 across a callback
// and a trampoline that clobbers one is invisible.
var (
	escPressureOnce sync.Once
	escPressureLib  string
	escPressureErr  error
)

func escapingPressureProbe(t *testing.T) string {
	t.Helper()
	escPressureOnce.Do(func() {
		if _, err := exec.LookPath("swiftc"); err != nil {
			escPressureErr = err
			return
		}
		dir, err := os.MkdirTemp("", "swiftclosure-escapingpressure")
		if err != nil {
			escPressureErr = err
			return
		}
		lib := filepath.Join(dir, "libc2apressure.dylib")
		out, err := exec.Command("swiftc", "-O",
			"-language-mode", "5",
			"-emit-library", "-enable-library-evolution",
			"-module-name", "c2apressure",
			"-o", lib, filepath.Join("testdata", "escapingpressure.swift")).CombinedOutput()
		if err != nil {
			escPressureErr = err
			t.Logf("swiftc: %s", out)
			return
		}
		escPressureLib = lib
	})
	if escPressureErr != nil {
		t.Skipf("escaping pressure probe unavailable: %v", escPressureErr)
	}
	return escPressureLib
}

// TestEscapingTrampolineKeepsCalleeSavedRegisters is the escaping
// trampoline's AAPCS64 obligation. It is a third gate because this is a third
// trampoline: deleting the R27 save in either of the other two reddens
// nothing here, and deleting this one's reddens nothing of theirs.
//
// The gate only means something if the callee keeps a live value in x27
// across a callback, so it reads the disassembly first and skips loudly on a
// toolchain that allocates registers differently. Measured on this toolchain,
// pEscapingPressure holds the first argument String's object pointer in x27
// across both invocations of the stored closure, and reads the bytes it
// points at afterwards.
func TestEscapingTrampolineKeepsCalleeSavedRegisters(t *testing.T) {
	lib := escapingPressureProbe(t)
	const pressureSym = "$s11c2apressure17pEscapingPressureySiSS_SSS7itF"
	const installSym = "$s11c2apressure8pInstallyySiycF"

	nm, err := exec.Command("nm", "-gU", lib).Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{pressureSym, installSym} {
		if !strings.Contains(string(nm), "_"+want) {
			t.Fatalf("nm -gU does not report _%s:\n%s", want, nm)
		}
	}
	dis, err := exec.Command("objdump", "-d", "--disassemble-symbols=_"+pressureSym, lib).Output()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(dis), "mov\tx27,") {
		t.Skipf("this build of the callee keeps nothing in x27 across the callback:\n%s", dis)
	}

	h, err := dl.Dlopen(lib, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	instFn, err := dl.Dlsym(h, installSym)
	if err != nil {
		t.Fatal(err)
	}
	pressFn, err := dl.Dlsym(h, pressureSym)
	if err != nil {
		t.Fatal(err)
	}

	const answer = 100
	e := lendEscaping(t, func() int { return answer })
	defer e.Close()
	if _, err := swiftcall.Invoke(instFn, 0, 0, []swiftcall.Arg{
		swiftcall.Int(e.Function()), swiftcall.Int(e.Context()),
	}); err != nil {
		t.Fatal(err)
	}

	const inV = "a string well past the fifteen byte inline limit"
	const inW = "and a second one, also heap backed, to raise the pressure"
	argV, err := swiftstring.FromUTF8(inV)
	if err != nil {
		t.Fatal(err)
	}
	defer argV.Release()
	argW, err := swiftstring.FromUTF8(inW)
	if err != nil {
		t.Fatal(err)
	}
	defer argW.Release()

	a, b, c, d, ee, g, hh := 2, 4, 6, 8, 10, 12, 14
	before := EscapingRevoked()
	r, err := swiftcall.Invoke(pressFn, 0, 0, []swiftcall.Arg{
		swiftcall.Int(uintptr(argV.CountAndFlags)), swiftcall.Int(argV.Object),
		swiftcall.Int(uintptr(argW.CountAndFlags)), swiftcall.Int(argW.Object),
		swiftcall.Int(uintptr(a)), swiftcall.Int(uintptr(b)), swiftcall.Int(uintptr(c)),
		swiftcall.Int(uintptr(d)), swiftcall.Int(uintptr(ee)), swiftcall.Int(uintptr(g)),
		swiftcall.Int(uintptr(hh)),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Err(); err != nil {
		t.Fatalf("the closure failed: %v", err)
	}
	if n := EscapingRevoked() - before; n != 0 {
		t.Fatalf("%d invocations found no closure", n)
	}
	bytes := 0
	for _, u := range []byte(inV + inW) {
		bytes += int(u)
	}
	want := 2*answer + 2*bytes + a*2 + b*3 + c*5 + d*7 + ee*11 + g*13 + hh*17
	if got := int(r.R1); got != want {
		t.Fatalf("pEscapingPressure = %d, want %d (a callee-saved register did not survive the callback)", got, want)
	}
}

// TestEscapingArgTrampolineKeepsCalleeSavedRegisters is the fourth
// trampoline's AAPCS64 obligation. It is a fourth gate because this is a
// fourth trampoline: the escaping (Int) -> Int trampoline saves x27 in its
// own prologue, and deleting that save reddens nothing in the other three
// gates.
//
// The callee is its own, for the same reason: pEscapingArgPressure keeps the
// first argument String's object pointer in x27 across both invocations of
// the stored closure, and reads the bytes it points at afterwards.
func TestEscapingArgTrampolineKeepsCalleeSavedRegisters(t *testing.T) {
	lib := escapingPressureProbe(t)
	const pressureSym = "$s11c2apressure20pEscapingArgPressureySiSS_SSS7itF"
	const installSym = "$s11c2apressure11pInstallArgyyS2icF"

	nm, err := exec.Command("nm", "-gU", lib).Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{pressureSym, installSym} {
		if !strings.Contains(string(nm), "_"+want) {
			t.Fatalf("nm -gU does not report _%s:\n%s", want, nm)
		}
	}
	dis, err := exec.Command("objdump", "-d", "--disassemble-symbols=_"+pressureSym, lib).Output()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(dis), "mov\tx27,") {
		t.Skipf("this build of the callee keeps nothing in x27 across the callback:\n%s", dis)
	}

	h, err := dl.Dlopen(lib, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	instFn, err := dl.Dlsym(h, installSym)
	if err != nil {
		t.Fatal(err)
	}
	pressFn, err := dl.Dlsym(h, pressureSym)
	if err != nil {
		t.Fatal(err)
	}

	e, err := LendEscapingIntArgFunc(func(v int) int { return v * 100 })
	if err != nil {
		t.Skipf("escaping closures unavailable: %v", err)
	}
	defer e.Close()
	if _, err := swiftcall.Invoke(instFn, 0, 0, []swiftcall.Arg{
		swiftcall.Int(e.Function()), swiftcall.Int(e.Context()),
	}); err != nil {
		t.Fatal(err)
	}

	const inV = "a string well past the fifteen byte inline limit"
	const inW = "and a second one, also heap backed, to raise the pressure"
	argV, err := swiftstring.FromUTF8(inV)
	if err != nil {
		t.Fatal(err)
	}
	defer argV.Release()
	argW, err := swiftstring.FromUTF8(inW)
	if err != nil {
		t.Fatal(err)
	}
	defer argW.Release()

	a, b, c, d, ee, g, hh := 2, 4, 6, 8, 10, 12, 14
	before := EscapingRevoked()
	r, err := swiftcall.Invoke(pressFn, 0, 0, []swiftcall.Arg{
		swiftcall.Int(uintptr(argV.CountAndFlags)), swiftcall.Int(argV.Object),
		swiftcall.Int(uintptr(argW.CountAndFlags)), swiftcall.Int(argW.Object),
		swiftcall.Int(uintptr(a)), swiftcall.Int(uintptr(b)), swiftcall.Int(uintptr(c)),
		swiftcall.Int(uintptr(d)), swiftcall.Int(uintptr(ee)), swiftcall.Int(uintptr(g)),
		swiftcall.Int(uintptr(hh)),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Err(); err != nil {
		t.Fatalf("the closure failed: %v", err)
	}
	if n := EscapingRevoked() - before; n != 0 {
		t.Fatalf("%d invocations found no closure", n)
	}
	bytes := 0
	for _, u := range []byte(inV + inW) {
		bytes += int(u)
	}
	// The closure answered a*100 for the first invocation and b*100 for the
	// second, which is also what proves the argument reached it.
	want := a*100 + b*100 + 2*bytes + a*2 + b*3 + c*5 + d*7 + ee*11 + g*13 + hh*17
	if got := int(r.R1); got != want {
		t.Fatalf("pEscapingArgPressure = %d, want %d (a callee-saved register did not survive the callback, or the argument did not arrive)", got, want)
	}
}
