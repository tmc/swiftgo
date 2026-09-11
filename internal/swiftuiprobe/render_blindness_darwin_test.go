//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"bytes"
	"fmt"
	"testing"
)

// SWIFTUI_RENDER_INTEGER_ABI restores the defect renderViewToFile was repaired
// for: the NSRect arguments go in integer registers, AppKit draws nothing, and
// the readback comes back blank. Every test that reads a render back through
// renderViewToFile is then comparing two blank images, and comparisons of blank
// images succeed.
//
// The knob existed to prove those tests measure the view rather than each
// other, but nothing set it, so the proof was never run. An unexercised
// blindness knob is indistinguishable from one that has stopped blinding, and
// while it stayed unexercised it silently licensed every assertion below.
//
// These are the five tests that reach renderViewToFile, directly or through
// renderStateHost. Each must fail when the harness goes blind, and each must
// fail by naming the blindness rather than by any other route -- a test that
// merely errored under the knob would otherwise count as proof it was
// watching. Grep for renderViewToFile when adding a render assertion: a new
// consumer belongs in this table, and one that is missing is unproven, not
// exempt.
var renderBlindnessConsumers = []struct {
	test   string
	marker string
}{
	{"TestStateHostRender", "render readback is blind"},
	{"TestT14AnyViewIdentity", "identity discriminator is blind"},
	{"TestQ2RenderReadbackControl", "Q2 render readback is blind"},
	{"TestQ2ObservableState", "the hosted TextEditor drew no ink"},
	{"TestQ2TextEditorRendersItsBinding", "does not track its Binding on this host"},
}

// TestRenderBlindnessIsCaught runs all five under the blindness knob in one
// child and requires every one of them to go red for the stated reason.
//
// The whole set costs about four seconds because each dies at its own opening
// guard, so this buys the anti-tautology proof for the entire render surface
// without a second full pass over it.
func TestRenderBlindnessIsCaught(t *testing.T) {
	run := "^("
	for i, c := range renderBlindnessConsumers {
		if i > 0 {
			run += "|"
		}
		run += c.test
	}
	run += ")$"

	out, err := runChild(t, "render-blindness", []string{"SWIFTUI_RENDER_INTEGER_ABI=1"},
		"-test.run="+run, "-test.v")
	if err == nil {
		t.Fatalf("every render assertion passed with the harness blind; "+
			"they are comparing blank images, not views: %s", out)
	}
	for _, c := range renderBlindnessConsumers {
		if !bytes.Contains(out, []byte(fmt.Sprintf("--- FAIL: %s", c.test))) {
			t.Errorf("%s did not fail with the harness blind: its render assertions "+
				"hold over blank images and so do not measure the view", c.test)
			continue
		}
		if !bytes.Contains(out, []byte(c.marker)) {
			t.Errorf("%s failed with the harness blind but not by detecting blindness "+
				"(want %q): it may be failing for an unrelated reason, which is not "+
				"the proof this test is making", c.test, c.marker)
		}
	}
	if t.Failed() {
		t.Logf("blind child output:\n%s", out)
	}
}
