//go:build darwin && arm64

package swiftobjc

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall"
)

// D2a is the Objective-C half of the roadmap's D2 row: an @objc declaration
// is reached through a typed selector plan and is never called as SwiftCC.
//
// Everything here is about ONE method, swiftfixture.ObjCBox.objcPing, chosen
// because it is exported twice. The Swift entry point is a mangled dispatch
// thunk that takes its receiver in x20; the Objective-C entry point is a
// method in the class's method list, reached through objc_msgSend with the
// receiver in x0 and the selector in x1. A binding that confuses them does
// not get a wrong answer, it gets whatever the caller's first argument
// happened to be, interpreted as an object — which is why the discriminating
// control here is a fault in a child process and not a comparison.
//
// WHAT THIS DOES NOT CLAIM: nothing about blocks, nothing about Go-owned
// class realization, and nothing about a generated selector plan. The
// generator still refuses objcPing by name. This is the adjunct the generator
// will call, measured on its own first.

var (
	fixtureDir string
	libPath    string
	fixtureErr error
)

func TestMain(m *testing.M) {
	// The build is cached by the fixture's content and the compiler's
	// version, so the mutation runner's children reuse it rather than
	// spending six seconds each rebuilding an unchanged file. A tooth that
	// rewrote fixture.swift would key differently and get its own build.
	dir, err := fixture.Build()
	if err != nil {
		// Leave libPath empty and let each gate skip and say so. The
		// teeth runner refuses to credit a skip.
		//
		// Keep the error: a missing toolchain is only one of the ways
		// this fails, and it is not the interesting one. On a host whose
		// compiler rejects a flag this build passes, swiftc is installed
		// and the build still fails, and a skip that blamed the toolchain
		// sent a reader looking for the wrong thing.
		fixtureErr = err
		fmt.Fprintf(os.Stderr, "fixture unavailable: %v\n", err)
	} else {
		fixtureDir = dir
		libPath = filepath.Join(dir, "libswiftfixture.dylib")
	}

	os.Exit(m.Run())
}

// pingPlan is the plan under test. Its class name is not the mangled Swift
// name and not the source name: it is what objc_getClass answers to.
var pingPlan = Plan{
	Class:    SwiftClassName("swiftfixture", "ObjCBox"),
	Selector: "objcPing:",
	Args:     1,
	Result:   true,
}

// loadFixture loads the fixture image and returns a fresh ObjCBox.
//
// The receiver comes from the SWIFT allocating initializer and is then used
// as an Objective-C receiver with no conversion, which is the fact the class
// identity gate below states directly.
func loadFixture(t *testing.T) uintptr {
	t.Helper()
	if libPath == "" {
		t.Skipf("fixture unavailable: %v", fixtureErr)
	}
	h, err := dl.Dlopen(libPath, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatalf("Dlopen: %v", err)
	}
	meta := fixtureSym(t, h, "$s12swiftfixture7ObjCBoxCMa")
	var args [7]uintptr
	m, _, _, _, err := swiftcall.Call(meta, 0, &args, 0)
	if err != nil {
		t.Fatalf("metadata accessor: %v", err)
	}
	initSym := fixtureSym(t, h, "$s12swiftfixture7ObjCBoxCACycfC")
	args = [7]uintptr{}
	obj, _, _, _, err := swiftcall.Call(initSym, m, &args, 0)
	if err != nil {
		t.Fatalf("allocating init: %v", err)
	}
	if obj == 0 {
		t.Fatal("allocating init returned nil")
	}
	return obj
}

func fixtureSym(t *testing.T, h uintptr, name string) uintptr {
	t.Helper()
	sym, err := dl.Dlsym(h, name)
	if err != nil {
		t.Fatalf("Dlsym(%s): %v", name, err)
	}
	return sym
}

// TestD2aTheObjCClassIsTheSwiftMetadata states the identity that makes the
// receiver conversion-free, in the direction that fails: if the two pointers
// were different objects then a receiver built by Swift would have to be
// bridged before it could be messaged, and every plan in this package would
// be wrong about its first argument.
func TestD2aTheObjCClassIsTheSwiftMetadata(t *testing.T) {
	loadFixture(t)

	cls, err := Class(pingPlan.Class)
	if err != nil {
		t.Fatalf("Class: %v", err)
	}

	h, err := dl.Dlopen(libPath, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	var args [7]uintptr
	meta, _, _, _, err := swiftcall.Call(fixtureSym(t, h, "$s12swiftfixture7ObjCBoxCMa"), 0, &args, 0)
	if err != nil {
		t.Fatalf("metadata accessor: %v", err)
	}
	if cls != meta {
		t.Fatalf("objc_getClass(%s) = %#x, Swift metadata = %#x; they must be the same object",
			pingPlan.Class, cls, meta)
	}
}

// TestD2aSelectorCallAgreesWithSwift is the differential. Each case is sent
// through the plan and computed again by a Swift program compiled against the
// same library, so the comparison is against a compiler's own lowering of
// ObjCBox().objcPing(x) and not against arithmetic written down twice.
//
// The wrap cases are here because objcPing uses &+, so the answer at
// Int.max is Int.min. A binding that carried the argument through anything
// narrower than a word, or that sign-extended a result it should not have,
// disagrees there and nowhere else.
func TestD2aSelectorCallAgreesWithSwift(t *testing.T) {
	obj := loadFixture(t)

	cases := []int64{0, 1, 41, -1, -42, 1 << 40, 1<<63 - 1}
	want := swiftOracle(t, cases)

	for i, x := range cases {
		got, err := pingPlan.Send(obj, uintptr(x))
		if err != nil {
			t.Fatalf("Send(%d): %v", x, err)
		}
		if int64(got) != want[i] {
			t.Errorf("objcPing(%d) = %d through the selector plan, %d in Swift", x, int64(got), want[i])
		}
	}
}

// TestD2aBothEntryPointsAnswerAndAreDistinct is the reason the fault gate
// below is necessary rather than pedantic. The two entry points are different
// addresses that produce the same value, so no comparison of RESULTS can tell
// a binding that picked the wrong one from a binding that picked the right
// one. Only the argument placement distinguishes them.
func TestD2aBothEntryPointsAnswerAndAreDistinct(t *testing.T) {
	obj := loadFixture(t)

	h, err := dl.Dlopen(libPath, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	thunk := fixtureSym(t, h, "$s12swiftfixture7ObjCBoxC8objcPingyS2iFTj")

	viaSelector, err := pingPlan.Send(obj, 41)
	if err != nil {
		t.Fatalf("Send: %v", err)
	}

	// The Swift convention: the explicit argument in x0, the receiver in
	// x20. No selector anywhere.
	args := [7]uintptr{41}
	viaSwift, _, _, _, err := swiftcall.Call(thunk, obj, &args, 0)
	if err != nil {
		t.Fatalf("dispatch thunk: %v", err)
	}

	if viaSelector != 42 || viaSwift != 42 {
		t.Fatalf("selector route = %d, Swift route = %d, want 42 from both", viaSelector, viaSwift)
	}

	_, sel, err := pingPlan.Resolve()
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if sel == thunk {
		t.Fatal("the selector and the dispatch thunk are the same address; the two routes are not distinct")
	}
}

// TestD2aPlanRefusesWhatItCannotCheckLater collects the mistakes the type
// PREVENTS. None of these is evidence that a defect would be caught — they
// are evidence that it cannot be committed through this API, which is a
// different and weaker claim, and it is why the fault gate exists.
func TestD2aPlanRefusesWhatItCannotCheckLater(t *testing.T) {
	loadFixture(t)

	tests := []struct {
		name string
		run  func() error
		want string
	}{
		{
			// objc_msgSend answers nil for a nil receiver, so a
			// method returning 0 and a message sent to nothing
			// are the same observable. RULE 6: refuse instead.
			name: "nil receiver",
			run:  func() error { _, err := pingPlan.Send(0, 41); return err },
			want: "nil receiver",
		},
		{
			name: "too few arguments",
			run:  func() error { _, err := pingPlan.Send(1); return err },
			want: "0 arguments, want 1",
		},
		{
			// The runtime reads argument registers on the callee's
			// word, not the caller's, so a plan whose arity
			// disagrees with its own selector sends garbage.
			name: "arity disagrees with the selector",
			run: func() error {
				_, _, err := Plan{Class: pingPlan.Class, Selector: "objcPing:", Args: 2}.Resolve()
				return err
			},
			want: "selector takes 1 arguments, plan declares 2",
		},
		{
			name: "unregistered class",
			run: func() error {
				_, _, err := Plan{Class: "NoSuchClassD2a", Selector: "x", Args: 0}.Resolve()
				return err
			},
			want: "not registered",
		},
		{
			name: "more arguments than the register file carries",
			run: func() error {
				_, _, err := Plan{Class: pingPlan.Class, Selector: "a:b:c:d:e:f:g:", Args: 7}.Resolve()
				return err
			},
			want: "7 arguments, want 0 to 6",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.run()
			if err == nil {
				t.Fatalf("accepted %s", tt.name)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error %q does not mention %q", err, tt.want)
			}
		})
	}
}

// TestD2aSwiftEntryUnderMessagePlacementFaults is the discriminating control,
// and it runs in a child because it ends the process.
//
// The child first performs a correct selector call and prints CONTROL-OK, so
// a death that happens before that says nothing about placement. Then it
// hands the SWIFT dispatch thunk the message send's registers: receiver in
// x0, selector in x1, the integer in x2, nothing in x20. The thunk reads x0
// as its Int argument and x20 as its receiver, so it dispatches through a
// null receiver's metadata.
//
// This is what makes the roadmap's "put self in x20" mutation a gate rather
// than a preference: the two conventions are not two spellings of one call.
func TestD2aSwiftEntryUnderMessagePlacementFaults(t *testing.T) {
	if os.Getenv("SWIFTGO_D2A_FAULT") == "1" {
		faultChild(t)
		return
	}
	if libPath == "" {
		t.Skipf("fixture unavailable: %v", fixtureErr)
	}

	cmd := exec.Command(os.Args[0], "-test.run", "^"+t.Name()+"$", "-test.v")
	cmd.Env = append(os.Environ(), "SWIFTGO_D2A_FAULT=1", "SWIFTGO_D2A_FIXTURE="+libPath)
	out, err := cmd.CombinedOutput()
	text := string(out)
	if !strings.Contains(text, "CONTROL-OK") {
		t.Fatalf("the child never completed its control call, so its death says nothing:\n%s", text)
	}
	if err == nil {
		t.Fatalf("the Swift entry survived the message send's placement, so the two conventions are not distinguished here:\n%s", text)
	}
	for _, want := range []string{"signal", "Fatal error"} {
		if strings.Contains(text, want) {
			t.Logf("crossed placement died with %q", want)
			return
		}
	}
	t.Fatalf("the child died but with neither a signal nor a Swift fatal error:\n%s", text)
}

func faultChild(t *testing.T) {
	if p := os.Getenv("SWIFTGO_D2A_FIXTURE"); p != "" {
		libPath = p
	}
	obj := loadFixture(t)

	got, err := pingPlan.Send(obj, 41)
	if err != nil || got != 42 {
		t.Fatalf("control objcPing(41) = %d (err %v), want 42", got, err)
	}
	os.Stdout.WriteString("CONTROL-OK\n")
	os.Stdout.Sync()

	h, err := dl.Dlopen(libPath, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	thunk := fixtureSym(t, h, "$s12swiftfixture7ObjCBoxC8objcPingyS2iFTj")
	_, sel, err := pingPlan.Resolve()
	if err != nil {
		t.Fatal(err)
	}
	args := [7]uintptr{obj, sel, 41}
	r, _, _, _, err := swiftcall.Call(thunk, 0, &args, 0)
	t.Fatalf("the Swift thunk under message placement returned %d (err %v) instead of dying", r, err)
}

// swiftOracle compiles and runs a Swift program that constructs an ObjCBox
// and calls objcPing on each input, and returns what it printed.
//
// It is compiled against the fixture module rather than declaring its own
// copy of the class. A same-module copy would let the compiler fold the whole
// call away and would measure nothing about the library this test messages.
func swiftOracle(t *testing.T, in []int64) []int64 {
	t.Helper()

	var lits []string
	for _, v := range in {
		lits = append(lits, strconv.FormatInt(v, 10))
	}
	src := fmt.Sprintf(`import swiftfixture
let box = ObjCBox()
for x in [%s] { print(box.objcPing(x)) }
`, strings.Join(lits, ", "))

	sum := sha256.New()
	sum.Write([]byte(src))
	sum.Write([]byte{0})
	sum.Write([]byte(fixtureDir))
	key := hex.EncodeToString(sum.Sum(nil))[:24]
	bin := filepath.Join(os.TempDir(), "swiftgo-objc-oracle-"+key)
	if _, err := os.Stat(bin); err != nil {
		lockPath := bin + ".lock"
		if lf, lerr := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o644); lerr == nil {
			_ = syscall.Flock(int(lf.Fd()), syscall.LOCK_EX)
			defer func() {
				_ = syscall.Flock(int(lf.Fd()), syscall.LOCK_UN)
				_ = lf.Close()
			}()
		}
		if _, err := os.Stat(bin); err != nil {
			dir := t.TempDir()
			srcPath := filepath.Join(dir, "oracle.swift")
			if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			tmpBin := filepath.Join(dir, "oracle")
			build := exec.Command("swiftc", "-O", "-o", tmpBin, srcPath,
				"-I", fixtureDir, "-L", fixtureDir, "-lswiftfixture",
				"-Xlinker", "-rpath", "-Xlinker", fixtureDir)
			if out, err := build.CombinedOutput(); err != nil {
				t.Fatalf("swiftc oracle: %v\n%s", err, out)
			}
			if err := os.Rename(tmpBin, bin); err != nil {
				if _, statErr := os.Stat(bin); statErr != nil {
					t.Fatalf("publish oracle: %v", err)
				}
			}
		}
	}
	run := exec.Command(bin)
	run.Env = append(os.Environ(), "DYLD_LIBRARY_PATH="+fixtureDir)
	out, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("oracle: %v\n%s", err, out)
	}

	var got []int64
	for _, line := range strings.Fields(strings.TrimSpace(string(out))) {
		v, err := strconv.ParseInt(line, 10, 64)
		if err != nil {
			t.Fatalf("oracle printed %q: %v", line, err)
		}
		got = append(got, v)
	}
	if len(got) != len(in) {
		t.Fatalf("oracle printed %d values, want %d", len(got), len(in))
	}
	return got
}
