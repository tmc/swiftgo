//go:build darwin && arm64 && swiftuioracle

package swiftui

import (
	"strings"
	"testing"
)

// Content teeth for the two slice-2 modifiers, built in the Disabled/Blur
// shape rather than the Underline (modifierChild wrong-arm) shape: a wrong
// arm that calls a different operation cannot go red when THIS operation's
// plan is corrupted, so it proves dispatch, not content. Here each mutation
// corrupts its own plan's symbol directly and requires the returned error to
// carry that fabrication marker, so a failure for an unrelated reason cannot
// pass as a caught mutation. Fast because symbol resolution fails before any
// render.
func TestBorderMutation(t *testing.T) {
	const marker = "FabricatedBorderConsumer"
	onMain(t, func(t testT) {
		if err := Run(func(a *App) error {
			control, err := a.EmptyView()
			if err != nil {
				return err
			}
			out, err := control.Border(2)
			if err != nil {
				t.Fatalf("null control: %v", err)
			}
			if err := out.Close(); err != nil {
				return err
			}

			view, err := a.EmptyView()
			if err != nil {
				return err
			}
			saved := s1ModifierBorder
			s1ModifierBorder.Plan.Symbol = "$s7SwiftUI24FabricatedBorderConsumeryQr12CoreGraphics7CGFloatVtAA10ShapeStyleRd__lF"
			defer func() { s1ModifierBorder = saved }()
			if !strings.Contains(s1ModifierBorder.Plan.Symbol, marker) {
				t.Fatalf("marker %q is not part of fabricated symbol %q", marker, s1ModifierBorder.Plan.Symbol)
			}
			if _, err := view.Border(2); err == nil {
				t.Fatalf("%s mutation unexpectedly passed", marker)
			} else if !strings.Contains(err.Error(), marker) {
				t.Fatalf("mutation failed before its assertion: %v", err)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	})
}

func TestAspectMutation(t *testing.T) {
	const marker = "FabricatedAspectConsumer"
	onMain(t, func(t testT) {
		if err := Run(func(a *App) error {
			control, err := a.EmptyView()
			if err != nil {
				return err
			}
			out, err := control.AspectRatio(2, false)
			if err != nil {
				t.Fatalf("null control: %v", err)
			}
			if err := out.Close(); err != nil {
				return err
			}

			view, err := a.EmptyView()
			if err != nil {
				return err
			}
			saved := s1ModifierAspect
			s1ModifierAspect.Plan.Symbol = "$s7SwiftUI24FabricatedAspectConsumeryQr12CoreGraphics7CGFloatVSg_AA07ContentG0OtF"
			defer func() { s1ModifierAspect = saved }()
			if !strings.Contains(s1ModifierAspect.Plan.Symbol, marker) {
				t.Fatalf("marker %q is not part of fabricated symbol %q", marker, s1ModifierAspect.Plan.Symbol)
			}
			if _, err := view.AspectRatio(2, false); err == nil {
				t.Fatalf("%s mutation unexpectedly passed", marker)
			} else if !strings.Contains(err.Error(), marker) {
				t.Fatalf("mutation failed before its assertion: %v", err)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	})
}
