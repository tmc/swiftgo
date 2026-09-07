//go:build darwin && arm64

package swiftclosure

import (
	"debug/macho"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall"
)

// The C2c foreign-thread probe is its own module, so its storage cannot be
// confused with the C2a probe's.
var (
	fgOnce     sync.Once
	fgLib      string
	fgBuildErr error
)

func foreignProbe(t *testing.T) string {
	t.Helper()
	fgOnce.Do(func() {
		if _, err := exec.LookPath("swiftc"); err != nil {
			fgBuildErr = err
			return
		}
		dir, err := os.MkdirTemp("", "swiftclosure-foreign")
		if err != nil {
			fgBuildErr = err
			return
		}
		lib := filepath.Join(dir, "libc2cforeign.dylib")
		out, err := exec.Command("swiftc",
			"-language-mode", "5",
			"-emit-library", "-enable-library-evolution",
			"-module-name", "c2cforeign",
			"-o", lib, filepath.Join("testdata", "foreignthread.swift")).CombinedOutput()
		if err != nil {
			fgBuildErr = errors.New("swiftc: " + err.Error() + ": " + string(out))
			return
		}
		fgLib = lib
	})
	if fgBuildErr != nil {
		fixture.SkipOrFail(t, "foreign-thread probe unavailable: %v", fgBuildErr)
	}
	return fgLib
}

// The mangled names of the probe declarations, byte for byte as nm reports
// them without the leading underscore dlsym does not take.
const (
	fgInstallSym    = "$s10c2cforeign10c2cInstallyySiycF"
	fgInstallArgSym = "$s10c2cforeign13c2cInstallArgyyS2icF"
	fgSelfSym       = "$s10c2cforeign13c2cSelfThreadSiyF"
	fgCallSym       = "$s10c2cforeign22c2cCallOnForeignThreadSiyF"
	fgClearFgSym    = "$s10c2cforeign23c2cClearOnForeignThreadyyF"
	fgCallArgSym    = "$s10c2cforeign25c2cCallArgOnForeignThreadyS2iF"
	fgErrorSym      = "$s10c2cforeign14c2cThreadErrorSiyF"
	fgClearSym      = "$s10c2cforeign8c2cClearyyF"
)

func foreignSym(t *testing.T, name string) uintptr {
	t.Helper()
	h, err := dl.Dlopen(foreignProbe(t), dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	fn, err := dl.Dlsym(h, name)
	if err != nil {
		t.Fatal(err)
	}
	return fn
}

// selfThread asks the probe for the calling thread's pthread identity. Called
// from a Go test it names the test's thread; called from inside a lent func
// it names the thread the callback was delivered on.
func selfThread(t *testing.T) int {
	t.Helper()
	r, err := swiftcall.Invoke(foreignSym(t, fgSelfSym), 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	return int(r.R1)
}

// TestForeignSymbolsAreTheMangledOnes fails if the probe stops exporting the
// symbols the tests below call.
func TestForeignSymbolsAreTheMangledOnes(t *testing.T) {
	lib := foreignProbe(t)
	out, err := exec.Command("nm", "-gU", lib).Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{fgInstallSym, fgInstallArgSym, fgSelfSym, fgCallSym, fgClearFgSym, fgCallArgSym, fgClearSym, fgErrorSym} {
		if !strings.Contains(string(out), "_"+want) {
			t.Errorf("nm -gU does not report _%s:\n%s", want, out)
		}
	}
}

// TestEscapingDeliversOnAForeignThread is the C2c foreign-thread measurement.
// The closure is installed from the test's thread and invoked from a pthread
// the Swift probe spawns -- a thread the Go runtime did not create and has
// never seen. What is measured is not that the call returned: it is the
// thread identity the lent func itself read from inside its own frame. If the
// callback had been hopped back onto the installing thread, or if the
// invocation had never reached Go at all, that identity would not differ.
func TestEscapingDeliversOnAForeignThread(t *testing.T) {
	home := selfThread(t)

	var ran, callbackThread int
	e := lendEscaping(t, func() int {
		ran++
		callbackThread = selfThread(t)
		return 41
	})
	defer e.Close()

	if _, err := swiftcall.Invoke(foreignSym(t, fgInstallSym), 0, 0, []swiftcall.Arg{
		swiftcall.Int(e.Function()), swiftcall.Int(e.Context()),
	}); err != nil {
		t.Fatal(err)
	}
	r, err := swiftcall.Invoke(foreignSym(t, fgCallSym), 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := swiftcall.Invoke(foreignSym(t, fgClearSym), 0, 0, nil); err != nil {
		t.Fatal(err)
	}

	checkThreadError(t)
	if ran != 1 {
		t.Fatalf("the lent func ran %d times, want 1", ran)
	}
	if int(r.R1) != 41 {
		t.Fatalf("the foreign-thread invocation answered %d, want 41", r.R1)
	}
	if callbackThread == 0 {
		t.Fatal("the lent func read no thread identity")
	}
	if callbackThread == home {
		t.Fatalf("the callback ran on the installing thread %#x; a foreign-thread delivery is what this measures", home)
	}
	if err := e.Err(); err != nil {
		t.Fatalf("Err after a foreign-thread invocation = %v, want nil", err)
	}
	t.Logf("installed on pthread %#x, delivered on pthread %#x", home, callbackThread)
}

// TestEscapingForeignThreadAfterCloseIsRevoked names the wrong-thread failure
// mode. There is no thread on which a revoked closure becomes live again: a
// foreign-thread invocation of a closed closure is refused the same way a
// home-thread one is, with ErrRevoked, and it answers the shape's zero value
// rather than crashing the foreign thread.
func TestEscapingForeignThreadAfterCloseIsRevoked(t *testing.T) {
	before := EscapingRevoked()
	ran := 0
	e := lendEscaping(t, func() int { ran++; return 5 })
	if _, err := swiftcall.Invoke(foreignSym(t, fgInstallSym), 0, 0, []swiftcall.Arg{
		swiftcall.Int(e.Function()), swiftcall.Int(e.Context()),
	}); err != nil {
		t.Fatal(err)
	}
	e.Close()

	r, err := swiftcall.Invoke(foreignSym(t, fgCallSym), 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := swiftcall.Invoke(foreignSym(t, fgClearSym), 0, 0, nil); err != nil {
		t.Fatal(err)
	}
	checkThreadError(t)
	if ran != 0 {
		t.Fatalf("the revoked func ran %d times on the foreign thread, want 0", ran)
	}
	if r.R1 != 0 {
		t.Fatalf("the revoked foreign-thread invocation answered %d, want 0", r.R1)
	}
	if got := EscapingRevoked() - before; got != 1 {
		t.Fatalf("EscapingRevoked rose by %d, want 1", got)
	}
	if !errors.Is(e.Err(), ErrRevoked) {
		t.Fatalf("Err after a revoked foreign-thread invocation = %v, want ErrRevoked", e.Err())
	}
}

// TestEscapingDestroyHookFiresOnAForeignThread measures the other half of the
// foreign-thread path: the destroy hook is Go code too, and Swift calls it on
// whichever thread drops the last reference. Here that is the probe's
// pthread, so the hook runs on a thread Go did not create.
func TestEscapingDestroyHookFiresOnAForeignThread(t *testing.T) {
	before := EscapingDestroyed()
	e := lendEscaping(t, func() int { return 3 })
	if _, err := swiftcall.Invoke(foreignSym(t, fgInstallSym), 0, 0, []swiftcall.Arg{
		swiftcall.Int(e.Function()), swiftcall.Int(e.Context()),
	}); err != nil {
		t.Fatal(err)
	}
	e.Close() // this package's reference; Swift still holds one
	if e.Destroyed() {
		t.Fatal("the context was destroyed while the callee still held it")
	}
	if _, err := swiftcall.Invoke(foreignSym(t, fgClearFgSym), 0, 0, nil); err != nil {
		t.Fatal(err)
	}
	checkThreadError(t)
	if got := EscapingDestroyed() - before; got != 1 {
		t.Fatalf("EscapingDestroyed rose by %d, want 1: the destroy hook did not run on the foreign thread", got)
	}
	if !e.Destroyed() {
		t.Fatal("Destroyed is false after the foreign thread dropped the last reference")
	}
	if e.Context() != 0 {
		t.Fatal("Context answers a destroyed address")
	}
}

func checkThreadError(t *testing.T) {
	t.Helper()
	r, err := swiftcall.Invoke(foreignSym(t, fgErrorSym), 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.R1 != 0 {
		t.Fatalf("pthread fixture error = %d", r.R1)
	}
}

func TestForeignThreadFixtureHasNoFoundation(t *testing.T) {
	image, err := macho.Open(foreignProbe(t))
	if err != nil {
		t.Fatal(err)
	}
	defer image.Close()
	libraries, err := image.ImportedLibraries()
	if err != nil {
		t.Fatal(err)
	}
	for _, library := range libraries {
		if strings.Contains(library, "Foundation") {
			t.Errorf("thread fixture imports %s", library)
		}
	}
}
