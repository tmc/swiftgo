//go:build darwin && arm64

package swiftclosure

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall"
)

var probeLib string

func TestMain(m *testing.M) {
	if _, err := exec.LookPath("swiftc"); err != nil {
		os.Exit(m.Run())
	}
	dir, err := os.MkdirTemp("", "swiftclosure")
	if err != nil {
		panic(err)
	}
	code := func() int {
		defer os.RemoveAll(dir)
		lib := filepath.Join(dir, "libc1aprobe.dylib")
		cmd := exec.Command("swiftc",
			"-language-mode", "5",
			"-emit-library", "-enable-library-evolution",
			"-module-name", "c1aprobe",
			"-o", lib, filepath.Join("testdata", "probe.swift"))
		if out, err := cmd.CombinedOutput(); err != nil {
			panic(string(out))
		}
		probeLib = lib
		return m.Run()
	}()
	os.Exit(code)
}

// sym resolves a probe symbol, byte for byte as nm reports it. The oracle for
// a symbol is the mangled string, never a demangling of it.
func sym(t *testing.T, name string) uintptr {
	t.Helper()
	if probeLib == "" {
		fixture.SkipOrFail(t, "swiftc not installed")
	}
	h, err := dl.Dlopen(probeLib, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	fn, err := dl.Dlsym(h, name)
	if err != nil {
		t.Fatal(err)
	}
	return fn
}

// TestSymbolsAreTheMangledOnes fails if the probe stops exporting the exact
// symbols the tests below call, which is the only thing that makes those
// calls a measurement of this declaration rather than of some other one.
func TestSymbolsAreTheMangledOnes(t *testing.T) {
	if probeLib == "" {
		fixture.SkipOrFail(t, "swiftc not installed")
	}
	out, err := exec.Command("nm", "-gU", probeLib).Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"_$s8c1aprobe11c1aApplyIntyS3iXE_SitF",
		"_$s8c1aprobe13c1aApplyTwiceyS3iXE_SitF",
	} {
		if !strings.Contains(string(out), want) {
			t.Errorf("nm -gU does not report %s:\n%s", want, out)
		}
	}
}

// TestThickClosureLayout is the layout measurement: the function pointer is
// the first of the two integer words and the context is the second. Swapping
// them is TestThickClosureWordsAreOrdered.
func TestThickClosureLayout(t *testing.T) {
	fn := sym(t, "$s8c1aprobe11c1aApplyIntyS3iXE_SitF")
	before := Revoked()
	c := LendIntFunc(func(v int) int { return v*3 + 7 })
	defer c.Return()
	r, err := swiftcall.Invoke(fn, 0, 0, []swiftcall.Arg{
		swiftcall.Int(c.Function()),
		swiftcall.Int(c.Context()),
		swiftcall.Int(11),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := int(r.R1), 11*3+7+1; got != want {
		t.Fatalf("c1aApplyInt = %d, want %d", got, want)
	}
	// The token reached the Go callback, so the second word is what the
	// callee put in x20 and the trampoline read there.
	if n := Revoked() - before; n != 0 {
		t.Fatalf("%d invocations found no loan, so the context did not arrive in x20", n)
	}
}

// TestThickClosureWordsAreOrdered is the layout claim's negative: with the
// two words swapped the callee branches to the token, so the call cannot
// return the right answer. It runs the swap in a subprocess because branching
// to a small integer is a fault, not a wrong value.
func TestThickClosureWordsAreOrdered(t *testing.T) {
	if probeLib == "" {
		fixture.SkipOrFail(t, "swiftc not installed")
	}
	if os.Getenv("SWIFTCLOSURE_SWAP") == "1" {
		fn := sym(t, "$s8c1aprobe11c1aApplyIntyS3iXE_SitF")
		c := LendIntFunc(func(v int) int { return v*3 + 7 })
		defer c.Return()
		r, err := swiftcall.Invoke(fn, 0, 0, []swiftcall.Arg{
			swiftcall.Int(c.Context()),
			swiftcall.Int(c.Function()),
			swiftcall.Int(11),
		})
		if err != nil {
			t.Fatal(err)
		}
		if got, want := int(r.R1), 11*3+7+1; got == want {
			t.Fatalf("swapped words still returned %d", got)
		}
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestThickClosureWordsAreOrdered$", "-test.v")
	cmd.Env = append(os.Environ(), "SWIFTCLOSURE_SWAP=1")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("the swapped closure words were accepted:\n%s", out)
	}
	if strings.Contains(string(out), "--- SKIP") {
		t.Fatalf("the swapped run skipped rather than failing:\n%s", out)
	}
}

// TestContextIsCarriedNotGuessed checks that the callee really transports the
// second word: a context that names no loan must not run some other loan.
func TestContextIsCarriedNotGuessed(t *testing.T) {
	fn := sym(t, "$s8c1aprobe11c1aApplyIntyS3iXE_SitF")
	ran := false
	c := LendIntFunc(func(v int) int { ran = true; return v })
	defer c.Return()
	before := Revoked()
	r, err := swiftcall.Invoke(fn, 0, 0, []swiftcall.Arg{
		swiftcall.Int(c.Function()),
		swiftcall.Int(c.Context() + 1000),
		swiftcall.Int(11),
	})
	if err != nil {
		t.Fatal(err)
	}
	if ran {
		t.Fatal("a foreign context ran this loan")
	}
	if got := Revoked() - before; got != 1 {
		t.Fatalf("Revoked advanced by %d, want 1", got)
	}
	if got := int(r.R1); got != 1 {
		t.Fatalf("c1aApplyInt over a dead loan = %d, want 1", got)
	}
}

// TestReturnedLoanIsNotInvoked is the lifetime rule: after Return the loan is
// gone, and a callee that kept the words gets zero rather than a Go call.
func TestReturnedLoanIsNotInvoked(t *testing.T) {
	fn := sym(t, "$s8c1aprobe11c1aApplyIntyS3iXE_SitF")
	ran := false
	c := LendIntFunc(func(v int) int { ran = true; return v })
	c.Return()
	before := Revoked()
	if _, err := swiftcall.Invoke(fn, 0, 0, []swiftcall.Arg{
		swiftcall.Int(c.Function()),
		swiftcall.Int(c.Context()),
		swiftcall.Int(11),
	}); err != nil {
		t.Fatal(err)
	}
	if ran {
		t.Fatal("a returned loan ran")
	}
	if got := Revoked() - before; got != 1 {
		t.Fatalf("Revoked advanced by %d, want 1", got)
	}
}

// TestTwoInvocationsPerCall covers a callee that calls the closure more than
// once: the loan stays usable for a second invocation and each invocation
// receives its own argument. It does NOT cover callee-saved registers.
// Measured: with the R27 save and restore deleted from the trampoline this
// test still passes, because the resilient default build spills and reloads
// around each call. The callee-saved gate is
// TestCalleeSavedRegistersSurviveCallback, which builds its callee with -O.
func TestTwoInvocationsPerCall(t *testing.T) {
	fn := sym(t, "$s8c1aprobe13c1aApplyTwiceyS3iXE_SitF")
	c := LendIntFunc(func(v int) int { return v*3 + 7 })
	defer c.Return()
	r, err := swiftcall.Invoke(fn, 0, 0, []swiftcall.Arg{
		swiftcall.Int(c.Function()),
		swiftcall.Int(c.Context()),
		swiftcall.Int(11),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := int(r.R1), (11*3+7)*31+(12*3+7); got != want {
		t.Fatalf("c1aApplyTwice = %d, want %d", got, want)
	}
}
