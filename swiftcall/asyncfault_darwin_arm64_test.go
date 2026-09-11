//go:build darwin && arm64

package swiftcall

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// The two mistakes an async binding can make that this package cannot refuse
// at the API, proved to be fatal rather than assumed to be. Each runs in a
// child copy of this test binary, because both end the process.
//
// A gate that CATCHES a defect is not an API that PREVENTS it, and neither of
// these is prevented: the context size is a number the caller reads out of an
// image, and calling an async entry through the synchronous convention is a
// call this package cannot tell from any other. What is established here is
// that the mistake is loud, which is what makes the corresponding swiftgen
// mutation teeth evidence rather than a hang.
//
// The control is in the same child process, before the mistake: each child
// first completes a correct call and prints CONTROL-OK. A child that faults
// without printing it faulted for some other reason and is rejected.

func TestA1AsyncUndersizedContextAborts(t *testing.T) {
	runAsyncFaultChild(t, "undersized", []string{
		"Fatal error",
		"not the last allocation",
		"signal",
	})
}

func TestA1AsyncSynchronousCallOfAnAsyncEntryFaults(t *testing.T) {
	runAsyncFaultChild(t, "syncentry", []string{
		"signal",
		"Fatal error",
	})
}

// runAsyncFaultChild re-executes this test binary with SWIFTGO_A1_FAULT set,
// requires the child's control to have passed, and requires the child to have
// died.
func runAsyncFaultChild(t *testing.T, mode string, anyOf []string) {
	t.Helper()
	if os.Getenv("SWIFTGO_A1_FAULT") == mode {
		asyncFaultChild(t, mode)
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run", "^"+t.Name()+"$", "-test.v")
	cmd.Env = append(os.Environ(), "SWIFTGO_A1_FAULT="+mode, "SWIFTGO_A1_FIXTURE="+libPath)
	out, err := cmd.CombinedOutput()
	text := string(out)
	if !strings.Contains(text, "CONTROL-OK") {
		t.Fatalf("the child never completed its control call, so its death says nothing:\n%s", text)
	}
	if err == nil {
		t.Fatalf("the child survived %s, so this mistake is not loud:\n%s", mode, text)
	}
	for _, want := range anyOf {
		if strings.Contains(text, want) {
			t.Logf("%s died with %q", mode, want)
			return
		}
	}
	t.Fatalf("the child died but with none of %v:\n%s", anyOf, text)
}

func asyncFaultChild(t *testing.T, mode string) {
	if p := os.Getenv("SWIFTGO_A1_FIXTURE"); p != "" {
		libPath = p
	}
	rt := asyncRuntime(t)
	p := AsyncPlan{Symbol: "$s12swiftfixture8a1xYieldyS2iYaF", Args: 1, Result: AsyncResultInt}
	fn := asyncFn(t, "$s12swiftfixture8a1xYieldyS2iYaFTu")

	// The control: the same harness, the same callee, the size read from
	// the image.
	if out := runAsync(t, rt, p, "$s12swiftfixture8a1xYieldyS2iYaFTu", 7); out.Value != 22 {
		t.Fatalf("control a1xYield(7) = %d, want 22", out.Value)
	}
	os.Stdout.WriteString("CONTROL-OK\n")
	os.Stdout.Sync()

	switch mode {
	case "undersized":
		// The context size hardcoded to the two-word header instead of
		// the 48 bytes a1xYield's own async function pointer declares.
		wrong := AsyncFunction{Entry: fn.Entry, ContextSize: asyncContextHeaderSize}
		c, err := p.Start(rt, wrong, []uintptr{7})
		if err != nil {
			t.Fatalf("Start: %v", err)
		}
		defer c.Release()
		if err := c.Enqueue(); err != nil {
			t.Fatalf("Enqueue: %v", err)
		}
		out := c.Wait()
		t.Fatalf("an undersized context completed with %d instead of dying", out.Value)
	case "syncentry":
		// The async entry called through the synchronous convention:
		// the right symbol, the right argument, no task, no context in
		// x22. This is the roadmap's "omit the async context setup".
		var a [7]uintptr
		a[0] = 7
		r1, _, _, _, err := Call(fn.Entry, 0, &a, 1)
		t.Fatalf("a synchronous call of an async entry returned %d (err %v) instead of dying", r1, err)
	}
}
