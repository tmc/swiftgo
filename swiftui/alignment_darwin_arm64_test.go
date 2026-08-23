//go:build darwin && arm64

package swiftui

import (
	"strings"
	"testing"
)

func TestStackAlignmentMutation(t *testing.T) {
	tests := []struct {
		name       string
		horizontal bool
		getter     bool
		call       func(*App, *View) (*View, error)
	}{
		{"horizontal getter", true, true, func(a *App, v *View) (*View, error) {
			return a.VStackAligned(HorizontalAlignmentLeading, v)
		}},
		{"horizontal consumer", true, false, func(a *App, v *View) (*View, error) {
			return a.VStackAligned(HorizontalAlignmentLeading, v)
		}},
		{"vertical getter", false, true, func(a *App, v *View) (*View, error) {
			return a.HStackAligned(VerticalAlignmentTop, v)
		}},
		{"vertical consumer", false, false, func(a *App, v *View) (*View, error) {
			return a.HStackAligned(VerticalAlignmentTop, v)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stackAlignmentMutation(t, tt.horizontal, tt.getter, tt.call)
		})
	}
}

func stackAlignmentMutation(t *testing.T, horizontal, getter bool, call func(*App, *View) (*View, error)) {
	t.Helper()
	onMain(t, func(t testT) {
		if err := Run(func(a *App) error {
			child, err := a.EmptyView()
			if err != nil {
				return err
			}
			control, err := call(a, child)
			if err != nil {
				t.Fatalf("null control: %v", err)
			}
			if err := control.Close(); err != nil {
				return err
			}

			marker := "FabricatedAlignmentConsumer"
			if horizontal {
				if getter {
					marker = "FabricatedHorizontalGetter"
					saved := horizontalAlignmentLeading
					horizontalAlignmentLeading = "$s7SwiftUI26FabricatedHorizontalGetterACvgZ"
					defer func() { horizontalAlignmentLeading = saved }()
				} else {
					marker = "FabricatedVStackConsumer"
					saved := vstackAlignedInit
					vstackAlignedInit = "$s7SwiftUI27FabricatedVStackConsumerACycfC"
					defer func() { vstackAlignedInit = saved }()
				}
			} else if getter {
				marker = "FabricatedVerticalGetter"
				saved := verticalAlignmentTop
				verticalAlignmentTop = "$s7SwiftUI24FabricatedVerticalGetterACvgZ"
				defer func() { verticalAlignmentTop = saved }()
			} else {
				marker = "FabricatedHStackConsumer"
				saved := hstackAlignedInit
				hstackAlignedInit = "$s7SwiftUI27FabricatedHStackConsumerACycfC"
				defer func() { hstackAlignedInit = saved }()
			}

			child, err = a.EmptyView()
			if err != nil {
				return err
			}
			_, err = call(a, child)
			if err == nil {
				t.Fatalf("%s mutation unexpectedly passed", marker)
			}
			if !strings.Contains(err.Error(), marker) {
				t.Fatalf("mutation failed before its assertion: %v", err)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	})
}

func TestStackAlignmentRejectsUnknownValues(t *testing.T) {
	onMain(t, func(t testT) {
		if err := Run(func(a *App) error {
			if _, err := a.VStackAligned(HorizontalAlignment(255)); err == nil {
				t.Fatal("unknown horizontal alignment accepted")
			}
			if _, err := a.HStackAligned(VerticalAlignment(255)); err == nil {
				t.Fatal("unknown vertical alignment accepted")
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	})
}
