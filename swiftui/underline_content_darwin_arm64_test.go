//go:build darwin && arm64 && swiftuioracle

package swiftui

import (
	"strings"
	"testing"
)

// Content teeth for Underline, replacing the dispatch-only wrong-arm form
// (its old wrong arm called Bold, so corrupting Underline's own plans left it
// green — dispatch proof, not content proof). Both teeth here corrupt the
// plan under test directly and require the returned error to carry the
// fabrication marker: one for the Pattern.solid getter that feeds the
// consumer, one for the consumer itself.
func TestUnderlineMutation(t *testing.T) {
	t.Run("getter", func(t *testing.T) {
		const marker = "FabricatedPatternGetter"
		onMain(t, func(t testT) {
			if err := Run(func(a *App) error {
				control, err := a.EmptyView()
				if err != nil {
					return err
				}
				out, err := control.Underline()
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
				saved := s1TextLineStylePatternSolid
				s1TextLineStylePatternSolid.Plan.Symbol = "$s7SwiftUI23FabricatedPatternGetterACvgZ"
				defer func() { s1TextLineStylePatternSolid = saved }()
				if !strings.Contains(s1TextLineStylePatternSolid.Plan.Symbol, marker) {
					t.Fatalf("marker %q is not part of fabricated symbol %q", marker, s1TextLineStylePatternSolid.Plan.Symbol)
				}
				if _, err := view.Underline(); err == nil {
					t.Fatalf("%s mutation unexpectedly passed", marker)
				} else if !strings.Contains(err.Error(), marker) {
					t.Fatalf("mutation failed before its assertion: %v", err)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		})
	})
	t.Run("consumer", func(t *testing.T) {
		const marker = "FabricatedUnderlineConsumer"
		onMain(t, func(t testT) {
			if err := Run(func(a *App) error {
				control, err := a.EmptyView()
				if err != nil {
					return err
				}
				out, err := control.Underline()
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
				saved := s1ModifierUnderline
				s1ModifierUnderline.Plan.Symbol = "$s7SwiftUI27FabricatedUnderlineConsumeryQrSb_AA4TextV9LineStyleV7PatternVAA5ColorVSgtF"
				defer func() { s1ModifierUnderline = saved }()
				if !strings.Contains(s1ModifierUnderline.Plan.Symbol, marker) {
					t.Fatalf("marker %q is not part of fabricated symbol %q", marker, s1ModifierUnderline.Plan.Symbol)
				}
				if _, err := view.Underline(); err == nil {
					t.Fatalf("%s mutation unexpectedly passed", marker)
				} else if !strings.Contains(err.Error(), marker) {
					t.Fatalf("mutation failed before its assertion: %v", err)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		})
	})
}
