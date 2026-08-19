//go:build darwin

package swiftgen

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftobjc"
)

// D2b-1's gates.
//
// D2a measured that a message send reaches an @objc method and agrees with
// Swift. It did not measure that the names the send is made of can be derived:
// its plan was written by hand, with the module and class spelled as two
// string literals and the selector as a third. This file gates the derivation.
//
// The hard part is that a derivation and an echo produce the same green. A
// generator that copied the source base name into the selector would be right
// about swiftfixture.ObjCBox.objcPing, whose only parameter is unlabeled, and
// nothing about the number 42 would say which of the two happened. So the
// fixture carries D2bxObjCBox.d2bxAdd(to:by:), where Swift folds the first
// argument label into the base name and the selector is d2bxAddTo:by: — a
// string that appears in no source position.

// objcBindingByGoName returns the generated Objective-C binding, or fails.
func objcBindingByGoName(t *testing.T, res *Result, name string) ObjCBinding {
	t.Helper()
	for _, ob := range res.ObjC {
		if ob.GoName == name {
			return ob
		}
	}
	t.Fatalf("no generated objc binding %s; got %d bindings", name, len(res.ObjC))
	return ObjCBinding{}
}

// TestD2bSelectorIsDerivedNotEchoed states the derivation in the direction
// that fails. The selector is not the source name, and not the source name
// with a colon: it carries the first argument label, capitalized and folded
// into the base name.
func TestD2bSelectorIsDerivedNotEchoed(t *testing.T) {
	res, _ := generate(t)
	ob := objcBindingByGoName(t, res, "D2bxObjCBoxD2bxAdd")

	if got, want := ob.Plan.Selector, "d2bxAddTo:by:"; got != want {
		t.Errorf("derived selector = %q, want %q", got, want)
	}
	if strings.HasPrefix(ob.Plan.Selector, ob.SwiftName+":") {
		t.Errorf("selector %q is the source base name with colons appended, which is what an echo produces", ob.Plan.Selector)
	}
	if got, want := ob.Plan.Class, "_TtC12swiftfixture11D2bxObjCBox"; got != want {
		t.Errorf("derived class name = %q, want %q", got, want)
	}
	if strings.Contains(ob.Plan.Class, ob.SwiftClass) && !strings.HasPrefix(ob.Plan.Class, "_TtC") {
		t.Errorf("class name %q is the source name rather than the Objective-C spelling", ob.Plan.Class)
	}
	if got, want := ob.Plan.Args, strings.Count(ob.Plan.Selector, ":"); got != want {
		t.Errorf("plan declares %d arguments and the selector takes %d", got, want)
	}
}

// TestD2bDerivedSelectorSelectsTheCompilerThunk is the discriminating control.
//
// No returned value can make this measurement. The Swift dispatch thunk and
// the Objective-C method answer the same number for the same receiver — D2a
// measured exactly that — so a binding that reached the wrong one would agree
// with Swift and be wrong. What separates them is an ADDRESS, and the address's
// oracle is outside Go: nm reports where the linker put the compiler-emitted
// Objective-C entry thunk, and the runtime reports what it dispatches the
// derived selector to. They must be the same address.
//
// The image slide is not guessed. It is computed from a symbol both sources can
// see: the Swift dispatch thunk is global, so dlsym finds it, and its nm address
// subtracted from its runtime address is the slide this image was loaded at.
//
// A wrong answer looks like this: the IMP equals the dispatch thunk's runtime
// address (the plan reached the Swift entry point), or it equals neither
// symbol's address (the plan reached the runtime's message-forwarding
// trampoline because the class does not implement the derived selector, which
// is what an echoed selector produces).
func TestD2bDerivedSelectorSelectsTheCompilerThunk(t *testing.T) {
	res, _ := generate(t)
	ob := objcBindingByGoName(t, res, "D2bxObjCBoxD2bxAdd")

	handle, err := dl.Dlopen(fixtureLib, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatalf("dlopen fixture: %v", err)
	}

	// The dispatch thunk is the slide's witness. It is global — nm prints
	// it with a capital T — so both the linker and the loader can name it.
	dispatchSymbol := strings.TrimSuffix(ob.ThunkSymbol, "To") + "Tj"
	dispatchRuntime, err := dl.Dlsym(handle, dispatchSymbol)
	if err != nil {
		t.Fatalf("dlsym %s: %v", dispatchSymbol, err)
	}
	dispatchLinked, global := nmAddress(t, fixtureLib, dispatchSymbol)
	if !global {
		t.Fatalf("%s is not a global symbol; the slide cannot be computed from it", dispatchSymbol)
	}
	slide := dispatchRuntime - dispatchLinked

	// The Objective-C entry thunk is local, which is the whole reason this
	// gate exists: dlsym cannot find it, so the only route to it is the
	// class's method list, and the only independent record of where it is
	// is the linker's.
	thunkLinked, thunkGlobal := nmAddress(t, fixtureLib, ob.ThunkSymbol)
	if thunkGlobal {
		t.Errorf("%s is global; the premise that only a selector reaches it no longer holds", ob.ThunkSymbol)
	}
	if _, err := dl.Dlsym(handle, ob.ThunkSymbol); err == nil {
		t.Errorf("dlsym found %s, so it is not a local symbol", ob.ThunkSymbol)
	}

	class, sel, err := ob.Plan.Resolve()
	if err != nil {
		t.Fatalf("resolve derived plan: %v", err)
	}
	imp, err := swiftobjc.MethodIMP(class, sel)
	if err != nil {
		t.Fatalf("method implementation for %s: %v", ob.Plan.Selector, err)
	}

	if want := thunkLinked + slide; imp != want {
		t.Errorf("IMP for %s = %#x, want %#x (nm %#x + slide %#x)",
			ob.Plan.Selector, imp, want, thunkLinked, slide)
	}
	if imp == dispatchRuntime {
		t.Errorf("IMP for %s is the Swift dispatch thunk at %#x", ob.Plan.Selector, dispatchRuntime)
	}
}

// TestD2bEchoedSelectorDoesNotSelectTheMethod is the same control stated the
// other way. The selector an echoing generator would produce registers without
// complaint — sel_registerName interns any string — and the class simply does
// not implement it, so the runtime hands back its forwarding trampoline. That
// address is neither thunk, and no message needs to be sent to see it.
func TestD2bEchoedSelectorDoesNotSelectTheMethod(t *testing.T) {
	res, _ := generate(t)
	ob := objcBindingByGoName(t, res, "D2bxObjCBoxD2bxAdd")

	echoed := ob.SwiftName + strings.Repeat(":", ob.Plan.Args)
	if echoed == ob.Plan.Selector {
		t.Fatalf("the echoed spelling %q equals the derived one, so this control proves nothing", echoed)
	}
	class, err := swiftobjc.Class(ob.Plan.Class)
	if err != nil {
		t.Fatalf("class %s: %v", ob.Plan.Class, err)
	}
	derivedSel, err := swiftobjc.Selector(ob.Plan.Selector)
	if err != nil {
		t.Fatal(err)
	}
	echoedSel, err := swiftobjc.Selector(echoed)
	if err != nil {
		t.Fatalf("sel_registerName(%s) refused the echoed spelling, so the runtime is not the thing that catches it: %v", echoed, err)
	}
	derivedIMP, err := swiftobjc.MethodIMP(class, derivedSel)
	if err != nil {
		t.Fatal(err)
	}
	echoedIMP, err := swiftobjc.MethodIMP(class, echoedSel)
	if err != nil {
		t.Fatal(err)
	}
	if echoedIMP == derivedIMP {
		t.Errorf("the echoed selector %q selects the same implementation as %q, so the fold is not measured here",
			echoed, ob.Plan.Selector)
	}
}

// nmAddress returns the address the linker recorded for symbol, and whether it
// is global. It fails if the symbol is absent, so a gate cannot pass by asking
// about a name that is not there.
func nmAddress(t *testing.T, lib, symbol string) (addr uintptr, global bool) {
	t.Helper()
	if _, err := os.Stat(lib); err != nil {
		t.Fatalf("fixture library: %v", err)
	}
	out, err := exec.Command("nm", "-a", lib).Output()
	if err != nil {
		t.Fatalf("nm %s: %v", lib, err)
	}
	want := "_" + symbol
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) != 3 || f[2] != want {
			continue
		}
		v, err := strconv.ParseUint(f[0], 16, 64)
		if err != nil {
			t.Fatalf("nm address %q: %v", f[0], err)
		}
		return uintptr(v), f[1] == "T"
	}
	t.Fatalf("nm does not list %s in %s", want, lib)
	return 0, false
}

// TestD2bDerivedPlanAgreesWithSwift is the differential the boundary rules
// require of every newly accepted shape: the same declaration called once
// through the generated plan and once from compiled Swift.
//
// Int.max is in the table because d2bxAdd uses &+, so Swift's own answer there
// wraps. A binding that carried either argument through anything narrower than
// a word would disagree at that row and nowhere else.
func TestD2bDerivedPlanAgreesWithSwift(t *testing.T) {
	res, _ := generate(t)
	ob := objcBindingByGoName(t, res, "D2bxObjCBoxD2bxAdd")

	type row struct{ x, y int64 }
	cases := []row{{0, 0}, {41, 1}, {-1, -41}, {1 << 40, 1 << 40}, {1<<63 - 1, 1}, {-7, 3}}

	var lits []string
	for _, c := range cases {
		lits = append(lits, fmt.Sprintf("(%d, %d)", c.x, c.y))
	}
	want := swiftIntOracle(t, fmt.Sprintf(`import swiftfixture
let box = D2bxObjCBox()
for (x, y) in [%s] { print(box.d2bxAdd(to: x, by: y)) }
`, strings.Join(lits, ", ")), len(cases))

	recv := d2bxReceiver(t)
	for i, c := range cases {
		got, err := ob.Plan.Send(recv, uintptr(c.x), uintptr(c.y))
		if err != nil {
			t.Fatalf("send %v: %v", c, err)
		}
		if int64(got) != want[i] {
			t.Errorf("d2bxAdd(to: %d, by: %d) = %d through the derived plan, Swift says %d",
				c.x, c.y, int64(got), want[i])
		}
	}
}

// d2bxReceiver allocates one D2bxObjCBox through the Swift allocating
// initializer. The receiver is leaked for the length of the test: this slice
// binds a borrowing call and measures nothing about retain, release or
// autorelease of an Objective-C receiver.
func d2bxReceiver(t *testing.T) uintptr {
	t.Helper()
	h, err := dl.Dlopen(fixtureLib, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatalf("dlopen fixture: %v", err)
	}
	metaSym, err := dl.Dlsym(h, "$s12swiftfixture11D2bxObjCBoxCMa")
	if err != nil {
		t.Fatalf("metadata accessor: %v", err)
	}
	var args [7]uintptr
	md, _, _, _, err := swiftcall.Call(metaSym, 0, &args, 0)
	if err != nil {
		t.Fatalf("metadata accessor: %v", err)
	}
	initSym, err := dl.Dlsym(h, "$s12swiftfixture11D2bxObjCBoxCACycfC")
	if err != nil {
		t.Fatalf("allocating init: %v", err)
	}
	args = [7]uintptr{}
	obj, _, _, _, err := swiftcall.Call(initSym, md, &args, 0)
	if err != nil {
		t.Fatalf("allocating init: %v", err)
	}
	if obj == 0 {
		t.Fatal("allocating init returned nil")
	}
	return obj
}

// swiftIntOracle compiles and runs src against the fixture module and returns
// the n integers it printed. The program is compiled against the library this
// test messages rather than declaring its own copy of the class, so the
// compiler cannot fold the call away.
func swiftIntOracle(t *testing.T, src string, n int) []int64 {
	t.Helper()
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "oracle.swift")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "oracle")
	build := exec.Command("swiftc", "-O", "-o", bin, srcPath,
		"-I", fixtureDir, "-L", fixtureDir, "-lswiftfixture",
		"-Xlinker", "-rpath", "-Xlinker", fixtureDir)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("swiftc oracle: %v\n%s", err, out)
	}
	run := exec.Command(bin)
	run.Env = append(os.Environ(), "DYLD_LIBRARY_PATH="+fixtureDir)
	out, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("oracle: %v\n%s", err, out)
	}
	var got []int64
	for _, f := range strings.Fields(strings.TrimSpace(string(out))) {
		v, err := strconv.ParseInt(f, 10, 64)
		if err != nil {
			t.Fatalf("oracle printed %q: %v", f, err)
		}
		got = append(got, v)
	}
	if len(got) != n {
		t.Fatalf("oracle printed %d values, want %d", len(got), n)
	}
	return got
}
