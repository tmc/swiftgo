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

// The value pressure probe is built separately, and with -O: at -Onone, and
// in the resilient default build the value probe uses, the callee spills and
// reloads around every call, so nothing of the callee's lives in x19-x28
// across a callback and a trampoline that clobbers one is invisible. Register
// pressure under -O is what exposes it.
var (
	valuePressureOnce sync.Once
	valuePressureLib  string
	valuePressureErr  error
)

func valuePressureProbe(t *testing.T) string {
	t.Helper()
	valuePressureOnce.Do(func() {
		if _, err := exec.LookPath("swiftc"); err != nil {
			valuePressureErr = err
			return
		}
		dir, err := os.MkdirTemp("", "swiftclosure-valuepressure")
		if err != nil {
			valuePressureErr = err
			return
		}
		lib := filepath.Join(dir, "libc1bpressure.dylib")
		out, err := exec.Command("swiftc", "-O",
			"-language-mode", "5",
			"-emit-library", "-enable-library-evolution",
			"-module-name", "c1bpressure",
			"-o", lib, filepath.Join("testdata", "valuepressure.swift")).CombinedOutput()
		if err != nil {
			valuePressureErr = err
			t.Logf("swiftc: %s", out)
			return
		}
		valuePressureLib = lib
	})
	if valuePressureErr != nil {
		t.Skipf("value pressure probe unavailable: %v", valuePressureErr)
	}
	return valuePressureLib
}

// TestValueTrampolineKeepsCalleeSavedRegisters is the value trampoline's
// AAPCS64 obligation, and it is a separate gate from C1a's because it is a
// separate trampoline: this one saves ten registers to a block and reloads
// eight of them, and the Go assembler still materialises the address of
// valueCallback through R27.
//
// The gate only means something if the callee actually keeps a live value in
// x27 across a callback, so it reads the disassembly first and skips loudly
// when the toolchain allocates registers differently. Measured on this
// toolchain, pStringPressure holds the argument String's first word in x27
// across the first callback and passes it to the second.
func TestValueTrampolineKeepsCalleeSavedRegisters(t *testing.T) {
	lib := valuePressureProbe(t)
	const mangled = "$s11c1bpressure15pStringPressureySiS2SXE_SSS7itF"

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

	const in = "a string well past the fifteen byte inline limit"
	arg, err := swiftstring.FromUTF8(in)
	if err != nil {
		t.Fatal(err)
	}
	defer arg.Release()

	l := LendStringFunc(func(s string) string { return s + "xy" })
	defer l.Return()
	before := Revoked()
	a, b, c, d, e, g, hh := 2, 4, 6, 8, 10, 12, 14
	r, err := swiftcall.Invoke(fn, 0, 0, []swiftcall.Arg{
		swiftcall.Int(l.Function()), swiftcall.Int(l.Context()),
		swiftcall.Int(uintptr(arg.CountAndFlags)), swiftcall.Int(arg.Object),
		swiftcall.Int(uintptr(a)), swiftcall.Int(uintptr(b)), swiftcall.Int(uintptr(c)),
		swiftcall.Int(uintptr(d)), swiftcall.Int(uintptr(e)), swiftcall.Int(uintptr(g)),
		swiftcall.Int(uintptr(hh)),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Err(); err != nil {
		t.Fatalf("loan failed: %v", err)
	}
	if n := Revoked() - before; n != 0 {
		t.Fatalf("%d invocations found no loan", n)
	}
	n := len(in) + len("xy")
	want := n + n + a*2 + b*3 + c*5 + d*7 + e*11 + g*13 + hh*17
	if got := int(r.R1); got != want {
		t.Fatalf("pStringPressure = %d, want %d (a callee-saved register did not survive the callback)", got, want)
	}
}
