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
)

// The pressure probe is built separately from the layout probe because it
// needs -O: at -Onone, and in the resilient default build the layout probe
// uses, the callee spills and reloads around every call, so nothing of the
// callee's lives in x19-x28 across a callback and a trampoline that clobbers
// one is invisible. Register pressure under -O is what exposes it, not the
// number of invocations.
var (
	pressureOnce sync.Once
	pressureLib  string
	pressureErr  error
)

func pressureProbe(t *testing.T) string {
	t.Helper()
	pressureOnce.Do(func() {
		if _, err := exec.LookPath("swiftc"); err != nil {
			pressureErr = err
			return
		}
		dir, err := os.MkdirTemp("", "swiftclosure-pressure")
		if err != nil {
			pressureErr = err
			return
		}
		lib := filepath.Join(dir, "libc1apressure.dylib")
		out, err := exec.Command("swiftc", "-O",
			"-language-mode", "5",
			"-emit-library", "-enable-library-evolution",
			"-module-name", "c1apressure",
			"-o", lib, filepath.Join("testdata", "pressure.swift")).CombinedOutput()
		if err != nil {
			pressureErr = err
			t.Logf("swiftc: %s", out)
			return
		}
		pressureLib = lib
	})
	if pressureErr != nil {
		t.Skipf("pressure probe unavailable: %v", pressureErr)
	}
	return pressureLib
}

// TestCalleeSavedRegistersSurviveCallback is the trampoline's callee-saved
// contract. AAPCS64 makes x19-x28 callee-saved, and the Go assembler
// materialises the address of a Go global through R27, so a trampoline that
// does not save and restore R27 hands Swift a Go address in it. The gate
// only means something if the callee actually keeps a live value in x27
// across a callback, so it reads the disassembly first and skips loudly when
// the toolchain allocates registers differently.
func TestCalleeSavedRegistersSurviveCallback(t *testing.T) {
	lib := pressureProbe(t)
	const mangled = "$s11c1apressure9pPressureyS3iXE_S7itF"

	nm, err := exec.Command("nm", "-gU", lib).Output()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(nm), "_"+mangled) {
		t.Fatalf("nm -gU does not report _%s:\n%s", mangled, nm)
	}
	dis, err := exec.Command("objdump", "-d", "--disassemble-symbols=_"+mangled, lib).Output()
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
	fn, err := dl.Dlsym(h, mangled)
	if err != nil {
		t.Fatal(err)
	}

	c := LendIntFunc(func(v int) int { return v*3 + 7 })
	defer c.Return()
	before := Revoked()
	a, b, cc, d, e, g, hh := 2, 4, 6, 8, 10, 12, 14
	r, err := swiftcall.Invoke(fn, 0, 0, []swiftcall.Arg{
		swiftcall.Int(c.Function()), swiftcall.Int(c.Context()),
		swiftcall.Int(uintptr(a)), swiftcall.Int(uintptr(b)), swiftcall.Int(uintptr(cc)),
		swiftcall.Int(uintptr(d)), swiftcall.Int(uintptr(e)), swiftcall.Int(uintptr(g)),
		swiftcall.Int(uintptr(hh)),
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := Revoked() - before; n != 0 {
		t.Fatalf("%d invocations found no loan", n)
	}
	want := (a*3 + 7) + (b*3 + 7) + a*2 + b*3 + cc*5 + d*7 + e*11 + g*13 + hh*17
	if got := int(r.R1); got != want {
		t.Fatalf("pPressure = %d, want %d (a callee-saved register did not survive the callback)", got, want)
	}
}
