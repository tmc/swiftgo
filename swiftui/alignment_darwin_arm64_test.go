//go:build darwin && arm64

package swiftui

import (
	"math"
	"strings"
	"testing"
)

func TestStackSpacingOptionalEncoding(t *testing.T) {
	onMain(t, func(t testT) {
		if err := Run(func(a *App) error {
			for _, value := range []float64{7.5, 11.25} {
				optional, args, err := a.optionalDoubleArgs(value)
				if err != nil {
					return err
				}
				if got, want := args[0].Lo, uintptr(math.Float64bits(value)); got != want {
					t.Fatalf("Optional.some(%g) payload = %#x, want %#x", value, got, want)
				}
				if got := args[1].Lo; got != 0 {
					t.Fatalf("Optional.some(%g) tag = %d, want 0", value, got)
				}
				if err := optional.Destroy(); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	})
}

func TestStackSpacingCalls(t *testing.T) {
	onMain(t, func(t testT) {
		if err := Run(func(a *App) error {
			child, err := a.EmptyView()
			if err != nil {
				return err
			}
			vstack, err := a.VStackAlignedSpaced(HorizontalAlignmentLeading, 7.5, child)
			if err != nil {
				return err
			}
			if err := vstack.Close(); err != nil {
				return err
			}
			child, err = a.EmptyView()
			if err != nil {
				return err
			}
			hstack, err := a.HStackAlignedSpaced(VerticalAlignmentTop, 11.25, child)
			if err != nil {
				return err
			}
			return hstack.Close()
		}); err != nil {
			t.Fatal(err)
		}
	})
}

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
					saved := s1HorizontalAlignmentLeading
					s1HorizontalAlignmentLeading.Plan.Symbol = "$s7SwiftUI26FabricatedHorizontalGetterACvgZ"
					defer func() { s1HorizontalAlignmentLeading = saved }()
				} else {
					marker = "FabricatedVStackConsumer"
					saved := s1VStackInit
					s1VStackInit.Plan.Symbol = "$s7SwiftUI27FabricatedVStackConsumerACycfC"
					defer func() { s1VStackInit = saved }()
				}
			} else if getter {
				marker = "FabricatedVerticalGetter"
				saved := s1VerticalAlignmentTop
				s1VerticalAlignmentTop.Plan.Symbol = "$s7SwiftUI24FabricatedVerticalGetterACvgZ"
				defer func() { s1VerticalAlignmentTop = saved }()
			} else {
				marker = "FabricatedHStackConsumer"
				saved := s1HStackInit
				s1HStackInit.Plan.Symbol = "$s7SwiftUI27FabricatedHStackConsumerACycfC"
				defer func() { s1HStackInit = saved }()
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
