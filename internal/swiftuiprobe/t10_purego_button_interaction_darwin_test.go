//go:build darwin && arm64 && cgo && swiftuioracle

package swiftuiprobe

import (
	"fmt"
	"runtime"
	"testing"

	"github.com/ebitengine/purego"
)

// TestT10PuregoButtonInteraction drives an actual NSEvent mouse press against a
// SwiftUI Button whose action callback is set to a purego.NewCallback trampoline.
func TestT10PuregoButtonInteraction(t *testing.T) {
	onMain(t, func(t testT) {
		rt := openSwiftUI(t)
		var puregoCounter int
		cb := purego.NewCallback(func() {
			puregoCounter++
		})

		root, callbackContext := directT10ButtonAnyView(t, rt, cb)
		defer rt.Release(callbackContext)

		window := t10HostWindow(t, rt, root)
		if window == 0 {
			t.Fatal("NSHostingView window is nil")
		}
		runtime.GC()

		puregoCounter = 0
		result := t10NSEventPress(window)
		if result <= 0 {
			t.Fatalf("t10NSEventPress returned %d, want > 0", result)
		}

		if puregoCounter != 1 {
			t.Fatalf("purego button callback counter = %d, want 1", puregoCounter)
		}

		fmt.Printf("SUCCESS: real NSEvent press incremented purego.NewCallback counter = %d\n", puregoCounter)
	})
}
