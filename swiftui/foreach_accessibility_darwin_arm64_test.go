//go:build darwin && arm64

package swiftui

import "testing"

// TestForeachHasTextDepthBound pins the depth budget that terminates the
// accessibility walk. The application element lists itself among its own
// children, and each visit hands back a freshly allocated AXUIElement, so a
// walk without a depth budget recurses until the process dies: the traceback
// from one such hang elided 1,092,223 frames.
//
// The control has teeth because it runs before initAccessibility: the AX
// function pointers are still nil, so a foreachHasTextDepth that consulted the
// tree instead of returning at the budget would panic rather than quietly
// disagree.
func TestForeachHasTextDepthBound(t *testing.T) {
	if axUIElementCopyAttributeValue != nil {
		t.Skip("accessibility already initialized: this control must observe the nil function pointers")
	}
	if foreachHasTextDepth(1, 2, foreachMaxDepth) {
		t.Fatalf("foreachHasTextDepth at depth %d = true, want false", foreachMaxDepth)
	}
	if foreachHasTextDepth(1, 2, foreachMaxDepth+1) {
		t.Fatalf("foreachHasTextDepth past the budget = true, want false")
	}
}

// TestAccessibilityInitSucceedsWithNullLibSystem verifies that initAccessibility
// does not depend on libSystem being open or non-zero. Previously, initAccessibility
// called purego.RegisterLibFunc(&getpidFn, libSystem, "getpid") with an uninitialized
// libSystem (0x0), panicking with "dlsym(0x0, getpid): invalid handle" whenever
// called before another subsystem opened libSystem.
func TestAccessibilityInitSucceedsWithNullLibSystem(t *testing.T) {
	savedLibSystem := libSystem
	libSystem = 0
	defer func() {
		libSystem = savedLibSystem
	}()

	initAccessibility()
	if axUIElementCreateApplication == nil {
		t.Fatal("initAccessibility failed to bind AXUIElementCreateApplication")
	}
}
