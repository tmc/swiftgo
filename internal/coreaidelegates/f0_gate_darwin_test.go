//go:build darwin

// The F0 gate: the first call from Go into CoreAI, made by a binding swiftgo
// generated from CoreAI's own .swiftinterface, checked against the same
// property read by a Swift program compiled and run on the same host in the
// same test.
//
// Everything about this file is arranged around one hazard. The value is
// device-dependent — it is the name of the machine's neural-engine
// architecture — so there is no literal to compare against, and a gate written
// with one would be a gate that passes on the machine it was written on. The
// expectation is Swift's own answer, produced in this process's lifetime.
//
// The second hazard is the host. CoreAI exists on macOS 27 and nowhere else,
// and a gate that reports success on a host without it reports that it did
// nothing. So this file skips, loudly, when the framework is absent — and
// [TestF0SkipIsGatedByTheFrameworkItNames] gates the skip itself, so that the
// skip cannot start firing for some other reason and go unnoticed.

package coreaidelegates

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftstring"
)

// coreAIFramework is the image the generated package binds. It is named here as
// well as in the generated source because the skip has to name it: "CoreAI is
// not on this host" is the only reason this gate may decline to run.
const coreAIFramework = "/System/Library/SubFrameworks/CoreAIDelegates.framework/CoreAIDelegates"

// The two symbols of record. They are written out rather than read off the
// plan, so that a change to either — the extension-context component dropped,
// the static Z dropped, the metadata accessor exchanged — is a failure here and
// not a silently different call that still returns a string.
const (
	targetSymbol   = "$s13CoreAIRuntime7AIModelV0A11AIDelegatesE22deviceArchitectureNameSSvgZ"
	metadataSymbol = "$s13CoreAIRuntime7AIModelVMa"
)

// swiftExpression is what the oracle prints. It is the same declaration the
// symbol names, spelled the way a Swift client reaches it: through the CoreAI
// umbrella, because swiftc refuses "import CoreAIDelegates" as an
// implementation detail of CoreAI.
const swiftExpression = "CoreAIRuntime.AIModel.deviceArchitectureName"

// coreAIPresent reports whether this host has the framework, and why not when
// it does not.
//
// The question is asked of the image and not of the generated handle, and the
// difference is the whole of the gate's teeth. Open resolves the image and
// every symbol, so a handle that fails to open says either "no CoreAI here" or
// "CoreAI is here and a symbol this package names is not in it" — and those are
// a skip and a failure. Deciding from the handle would turn every symbol
// mutation into a skip, which is a mutation nothing catches.
func coreAIPresent() (bool, error) {
	if _, err := swiftcall.Open(coreAIFramework); err != nil {
		return false, err
	}
	return true, nil
}

// TestF0CoreAIFirstCall calls a CoreAI function from Go and compares the answer
// against Swift's, on this host, in this run.
func TestF0CoreAIFirstCall(t *testing.T) {
	present, why := coreAIPresent()
	if !present {
		t.Skipf("SKIP, which is not a pass: %s is not on this host, so no CoreAI function can be called here: %v",
			coreAIFramework, why)
	}

	// The framework is here, so from now on nothing may be skipped.
	h, err := Open(libraryPath)
	if err != nil {
		t.Fatalf("%s is present on this host and the generated package did not open against it: %v", coreAIFramework, err)
	}
	defer h.Close()

	if got := planAIModelDeviceArchitectureName.Symbol; got != targetSymbol {
		t.Fatalf("the binding calls %s, want %s", got, targetSymbol)
	}
	if got := planMetadataCoreAIRuntimeAIModel.Symbol; got != metadataSymbol {
		t.Fatalf("the metadata accessor is %s, want %s", got, metadataSymbol)
	}
	if got := planAIModelDeviceArchitectureName.Self; got != swiftcall.SelfMetatype {
		t.Fatalf("the call's self kind is %v, want SelfMetatype: a static member's self register carries type metadata", got)
	}

	got, err := h.AIModelDeviceArchitectureName()
	if err != nil {
		t.Fatalf("AIModelDeviceArchitectureName: %v", err)
	}
	want := swiftOracle(t)

	// Both are logged whether or not they agree. A gate whose only output
	// is a verdict cannot be quoted in a record, and this one is the first
	// call and has to be.
	t.Logf("Go    %s = %q", "coreaidelegates.Handle.AIModelDeviceArchitectureName()", got)
	t.Logf("Swift print(%s) = %q", swiftExpression, want)

	if got != want {
		t.Fatalf("Go = %q, Swift = %q", got, want)
	}
	if got == "" {
		t.Fatalf("both sides produced the empty string, which two broken sides also produce")
	}
}

// swiftOracle compiles and runs a Swift program on this host that prints the
// same property, and returns what it printed.
//
// It is a hard failure and never a skip when swiftc is absent. The value is
// device-dependent, so without the oracle there is nothing to compare against
// but a literal, and a literal is the one expectation this gate must not have.
func swiftOracle(t *testing.T) string {
	t.Helper()
	swiftc, err := exec.LookPath("swiftc")
	if err != nil {
		t.Fatalf("swiftc is not installed on a host that has CoreAI, so the only expectation left would be a literal: %v", err)
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "main.swift")
	if err := os.WriteFile(src, []byte("import CoreAI\nprint("+swiftExpression+")\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "oracle")
	if out, err := exec.Command(swiftc, "-O", "-o", bin, src).CombinedOutput(); err != nil {
		t.Fatalf("swiftc: %v\n%s", err, out)
	}
	out, err := exec.Command(bin).CombinedOutput()
	if err != nil {
		t.Fatalf("run swift oracle: %v\n%s", err, out)
	}
	return strings.TrimRight(string(out), "\n")
}

// TestF0ResultStorageFormIsRecorded reads the two registers the getter returns
// in and records which String form the value came back as.
//
// It exists because of what it costs the gate above. A Swift String of at most
// fifteen UTF-8 bytes carries its text inline in the two registers and owns no
// object at all, so the release the binding performs is a no-op and dropping it
// changes nothing anyone can observe. deviceArchitectureName returns four bytes
// on this machine, which means the ownership half of the F0 gate is not
// witnessed by CoreAI and is witnessed only by the fixture, where B3b's
// mutation tooth deletes the same release and reddens.
//
// So the form is asserted rather than assumed. If a future OS, or another
// machine, returns a name past the inline limit, this fails and says the
// release path has become observable here.
func TestF0ResultStorageFormIsRecorded(t *testing.T) {
	present, why := coreAIPresent()
	if !present {
		t.Skipf("SKIP, which is not a pass: %s is not on this host: %v", coreAIFramework, why)
	}
	h, err := Open(libraryPath)
	if err != nil {
		t.Fatalf("%s is present and the generated package did not open: %v", coreAIFramework, err)
	}
	defer h.Close()

	m, err := planMetadataCoreAIRuntimeAIModel.Execute(h.symMetadataCoreAIRuntimeAIModel, 0, 0, nil)
	if err != nil {
		t.Fatalf("metadata accessor: %v", err)
	}
	r, err := planAIModelDeviceArchitectureName.Execute(h.symAIModelDeviceArchitectureName, m.R1, 0, nil)
	if err != nil {
		t.Fatalf("getter: %v", err)
	}
	s := swiftstring.String{CountAndFlags: uint64(r.R1), Object: r.R2}
	text, err := s.GoString()
	if err != nil {
		t.Fatalf("read result: %v", err)
	}
	// This frame owns the +1 the getter returned, whatever form it took.
	if err := s.Release(); err != nil {
		t.Fatalf("release result: %v", err)
	}
	t.Logf("metadata = %#x, result registers = %#x %#x, text = %q (%d bytes)", m.R1, r.R1, r.R2, text, len(text))

	const smallFormMask = uint64(0x20) << 56
	if uint64(r.R2)&smallFormMask == 0 {
		t.Fatalf("the result is not a small-form String (x1 = %#x): its object word is a reference, so the release "+
			"the binding performs is now observable and the ownership tooth over this call is no longer vacuous", r.R2)
	}
	t.Logf("the result is a small-form String, so its release is a no-op and no ownership mistake on this call is observable here")
}

// TestF0SkipIsGatedByTheFrameworkItNames gates the skip.
//
// A skip is the outcome this gate has on every host but one, so the skip is
// the thing most likely to be wrong and least likely to be noticed. On a host
// without CoreAI this requires that the reason is the absence of the framework
// named above and nothing else, and that the framework really is absent; on a
// host with it, it requires that the gate did not skip.
func TestF0SkipIsGatedByTheFrameworkItNames(t *testing.T) {
	present, why := coreAIPresent()
	if present {
		if lib == nil {
			t.Fatalf("%s opened here, so the generated handle must be open too: %v", coreAIFramework, imageErr)
		}
		t.Logf("%s is present on this host, so nothing skipped", coreAIFramework)
		return
	}
	if why == nil {
		t.Fatal("the framework is reported absent with no reason, so the skip below would name nothing")
	}
	if !strings.Contains(why.Error(), coreAIFramework) {
		t.Fatalf("the absence is reported as %v, which does not name %s", why, coreAIFramework)
	}
	if _, err := os.Stat("/System/Library/SubFrameworks/CoreAIDelegates.framework"); err == nil {
		t.Fatalf("the framework bundle is on disk and the image did not open: %v", why)
	}
	if lib != nil {
		t.Fatal("the image did not open and the generated handle did")
	}
	if imageErr == nil {
		t.Fatal("the generated package recorded no open error on a host without the image")
	}

	// The skip itself, read out of a run of the gate rather than reasoned
	// about. Requiring the RUN line as well as the SKIP line is what tells
	// a skipped gate from a gate that never compiled.
	if os.Getenv("SWIFTGO_F0_NESTED") != "" {
		return
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skipf("go is not on PATH, so the gate's own output cannot be read back: %v", err)
	}
	cmd := exec.Command("go", "test", "-count=1", "-v", "-run", "TestF0CoreAIFirstCall", ".")
	cmd.Env = append(os.Environ(), "SWIFTGO_F0_NESTED=1")
	out, _ := cmd.CombinedOutput()
	text := string(out)
	switch {
	case !strings.Contains(text, "=== RUN   TestF0CoreAIFirstCall"):
		t.Fatalf("the gate never ran, so its skip is a build failure wearing a skip's clothes:\n%s", text)
	case !strings.Contains(text, "--- SKIP: TestF0CoreAIFirstCall"):
		t.Fatalf("the gate did not skip on a host without %s:\n%s", coreAIFramework, text)
	case !strings.Contains(text, coreAIFramework):
		t.Fatalf("the gate skipped without naming %s:\n%s", coreAIFramework, text)
	}
	t.Logf("the gate skipped, naming %s", coreAIFramework)
}
