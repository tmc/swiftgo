//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// T37 is the Q2 probe: can Go-owned state cover SwiftUI's observable-state
// behavior without compiler-emitted @Observable metadata
// (docs/specs/generic-interop-roadmap-2026-08-14.md:266)?
//
// Q2 is answered by observing a render change that a Go-side store caused. A
// probe that reports "no change" is worthless unless the harness that reports
// it can report a change at all, so the harness control below runs FIRST and
// independently of any Binding or observation machinery: two separately hosted
// Text views carrying different strings must produce different PNGs. If they
// do not, this host's render readback is blind, every downstream "no change"
// is uninterpretable, and Q2 cannot be measured here at all.
//
// This control deliberately shares no mechanism with the thing under test. It
// uses only Text.init(verbatim:), AnyView, NSHostingView.init(rootView:), and
// NSView.cacheDisplayInRect: — no persistent host, no root replacement, no
// Binding, no observation.
func TestQ2RenderReadbackControl(t *testing.T) {
	onMain(t, func(t testT) {
		rt := openSwiftUI(t)
		dir := t.TempDir()

		render := func(text, name string) []byte {
			view := directTextAnyView(t, rt, text)
			window := t10HostWindow(t, rt, view)
			defer t10WindowOrderOut(window)
			host := t10WindowContentView(window)
			if host == 0 {
				t.Fatalf("%s: NSHostingView content view is nil", name)
			}
			path := filepath.Join(dir, name+".png")
			if result := t10RenderView(host, path); result != 1 {
				t.Fatalf("%s: NSView bitmap cache render: %d", name, result)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			return data
		}

		// Two strings chosen to differ in width as well as glyphs, so a
		// difference cannot hinge on subpixel rendering of one character.
		short := render("q2", "short")
		long := render("q2 aaaaaaaaaaaaaaaaaaaaaaaaaaaa", "long")
		shortInk := t37InkFromPNG(t, short)
		longInk := t37InkFromPNG(t, long)
		t.Logf("Q2 harness control: short ink=%d px (%d bytes), long ink=%d px (%d bytes)",
			shortInk, len(short), longInk, len(long))

		// Assert content, not bytes. Two PNGs can differ in bytes for
		// reasons that have nothing to do with what was drawn, and a
		// blank render still produces a well-formed file. Both roots
		// must have drawn something, and the wider string must have
		// drawn more of it.
		if shortInk == 0 || longInk == 0 {
			t.Fatalf("Q2 render readback is blind: a hosted Text drew no ink (short=%d px, long=%d px); "+
				"no observation result measured through this harness is interpretable", shortInk, longInk)
		}
		if longInk <= shortInk {
			t.Fatalf("Q2 render readback does not track content: %q drew %d ink px but the much wider %q drew %d; "+
				"the harness responds to something other than the view", "q2", shortInk, "q2 aaa...", longInk)
		}
		if bytes.Equal(short, long) {
			t.Fatalf("Q2 render readback is blind: two different Text roots produced identical %d-byte PNGs", len(short))
		}
	})
}
