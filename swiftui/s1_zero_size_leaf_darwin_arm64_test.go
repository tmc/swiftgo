//go:build darwin && arm64 && swiftuioracle

package swiftui

import (
	"fmt"
	"testing"
)

// TestS1ZeroSizeLeaf restores the runtime measurement deleted by 080ea06:
// Circle, Rectangle, and EmptyView are admitted to the S1 leaf path on the
// premise that their generic SwiftUI types have layout size 0. That premise
// is measured here, not assumed. The controls (Text, AnyView, Spacer) are
// what make the assertion discriminating: a test that only asserts size==0
// on size-zero types can pass while measuring nothing.
//
// Spacer's 9-byte shape additionally kills any future "size < 16 means
// inert" shortcut.
//
// Divider was probed during this restoration and MEASURED at size=0,
// stride=1 — it joins the zero-size set as a fourth member (probe run
// logged in the landing commit; the pre-measurement draft wrongly guessed
// 8 from Image's shape). Measured, then pinned — never the reverse.
func TestS1ZeroSizeLeaf(t *testing.T) {
	onMain(t, func(t testT) {
		if err := Run(func(a *App) error {
			zero := map[string]string{
				"Circle":    s1TypeCircle,
				"Rectangle": s1TypeRectangle,
				"EmptyView": s1TypeEmptyView,
				"Divider":   s1TypeDivider,
			}
			for name, mangled := range zero {
				typ, err := a.rt.TypeByMangledName(mangled)
				if err != nil {
					return err
				}
				vwt, ok := typ.VWT()
				if !ok {
					return fmt.Errorf("swiftui: %s: VWT unavailable for layout measurement", name)
				}
				if vwt.Size != 0 {
					return fmt.Errorf("swiftui: %s size = %d, want 0 (zero-size premise violated)", name, vwt.Size)
				}
			}
			controls := []struct {
				name    string
				mangled string
				want    uintptr
			}{
				{"Text", s1TypeText, 32},
				{"AnyView", s1TypeAnyView, 8},
				{"Spacer", s1TypeSpacer, 9},
			}
			for _, c := range controls {
				typ, err := a.rt.TypeByMangledName(c.mangled)
				if err != nil {
					return err
				}
				vwt, ok := typ.VWT()
				if !ok {
					return fmt.Errorf("swiftui: %s: VWT unavailable for layout measurement", c.name)
				}
				if vwt.Size != c.want {
					t.Errorf("swiftui: %s size = %d, want %d (control drifted; measurement stale)", c.name, vwt.Size, c.want)
				}
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	})
}
