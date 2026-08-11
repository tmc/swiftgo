//go:build darwin && arm64 && cgo && swiftuioracle

package swiftui

import (
	"bytes"
	"fmt"
	"testing"
)

func TestVStackCopyReentryCanary(t *testing.T) {
	onMain(t, func(t testT) {
		err := Run(func(a *App) error {
			child, err := a.Text("VStack Go reentry")
			if err != nil {
				return err
			}
			root, err := a.vstackCopyForTest(child)
			if err != nil {
				return err
			}
			h, err := a.Host(root)
			if err != nil {
				return err
			}
			defer h.Close()
			var image bytes.Buffer
			if err := h.Snapshot(&image); err != nil {
				return err
			}
			if len(image.Bytes()) < 100 {
				t.Fatalf("VStack Go reentry copy rendered %d bytes", image.Len())
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})
}

func TestVStackConcreteForEachCopyCanary(t *testing.T) {
	onMain(t, func(t testT) {
		err := Run(func(a *App) error {
			value, err := a.forEachValue(2, func(index int64) *View {
				v, err := a.Text(fmt.Sprintf("concrete-foreach-%d", index))
				if err != nil {
					t.Fatalf("ForEach child: %v", err)
				}
				return v
			})
			if err != nil {
				return err
			}
			root, err := a.vstackForEachCopyForTest(value)
			if err != nil {
				return err
			}
			h, err := a.Host(root)
			if err != nil {
				return err
			}
			defer h.Close()
			var image bytes.Buffer
			if err := h.Snapshot(&image); err != nil {
				return err
			}
			if len(image.Bytes()) < 100 {
				t.Fatalf("concrete ForEach VStack rendered %d bytes", image.Len())
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})
}

func TestVStackMixedConcreteForEachCopyCanary(t *testing.T) {
	onMain(t, func(t testT) {
		err := Run(func(a *App) error {
			static, err := a.Text("mixed-static")
			if err != nil {
				return err
			}
			value, err := a.forEachValue(2, func(index int64) *View {
				v, err := a.Text(fmt.Sprintf("mixed-foreach-%d", index))
				if err != nil {
					t.Fatalf("ForEach child: %v", err)
				}
				return v
			})
			if err != nil {
				return err
			}
			root, err := a.vstackMixedForEachCopyForTest(static, value)
			if err != nil {
				return err
			}
			h, err := a.Host(root)
			if err != nil {
				return err
			}
			defer h.Close()
			var image bytes.Buffer
			if err := h.Snapshot(&image); err != nil {
				return err
			}
			if len(image.Bytes()) < 100 {
				t.Fatalf("mixed concrete ForEach VStack rendered %d bytes", image.Len())
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})
}

func TestVStackMixedConcreteForEachGrowth(t *testing.T) {
	onMain(t, func(t testT) {
		err := Run(func(a *App) error {
			build := func(count int) (*View, error) {
				static, err := a.Text("growth-static")
				if err != nil {
					return nil, err
				}
				value, err := a.forEachValue(int64(count), func(index int64) *View {
					v, err := a.Text(fmt.Sprintf("growth-foreach-%d", index))
					if err != nil {
						t.Fatalf("ForEach child: %v", err)
					}
					return v
				})
				if err != nil {
					return nil, err
				}
				return a.vstackMixedForEachCopyForTest(static, value)
			}
			initial, err := build(1)
			if err != nil {
				return err
			}
			h, err := a.Host(initial)
			if err != nil {
				return err
			}
			defer h.Close()
			if !h.showForTest() {
				return fmt.Errorf("mixed concrete ForEach growth host did not become visible")
			}
			next, err := build(2)
			if err != nil {
				return err
			}
			if err := h.Replace(next); err != nil {
				return err
			}
			for _, text := range []string{"growth-foreach-0", "growth-foreach-1"} {
				if !forEachWindowHasText(h.window, text) {
					return fmt.Errorf("mixed concrete ForEach growth missing child %q", text)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})
}

func TestGenericHostMixedConcreteForEachGrowth(t *testing.T) {
	onMain(t, func(t testT) {
		err := Run(func(a *App) error {
			build := func(count int) (*forEachValue, error) {
				static, err := a.Text("host-growth-static")
				if err != nil {
					return nil, err
				}
				value, err := a.forEachValue(int64(count), func(index int64) *View {
					v, err := a.Text(fmt.Sprintf("host-growth-foreach-%d", index))
					if err != nil {
						t.Fatalf("ForEach child: %v", err)
					}
					return v
				})
				if err != nil {
					return nil, err
				}
				return a.vstackMixedForEachCopyRawForTest(static, value)
			}
			fresh, err := build(2)
			if err != nil {
				return err
			}
			freshHost, err := a.hostConcreteForTest(fresh)
			if err != nil {
				return err
			}
			if !freshHost.showForTest() {
				return fmt.Errorf("generic host fresh control did not become visible")
			}
			for _, text := range []string{"host-growth-foreach-0", "host-growth-foreach-1"} {
				if !forEachWindowHasText(freshHost.window, text) {
					return fmt.Errorf("generic host fresh control missing child %q", text)
				}
			}
			if err := freshHost.Close(); err != nil {
				return err
			}
			initial, err := build(1)
			if err != nil {
				return err
			}
			h, err := a.hostConcreteForTest(initial)
			if err != nil {
				return err
			}
			defer h.Close()
			if !h.showForTest() {
				return fmt.Errorf("generic host growth host did not become visible")
			}
			next, err := build(2)
			if err != nil {
				return err
			}
			if err := h.replaceConcreteForTest(next); err != nil {
				return err
			}
			for _, text := range []string{"host-growth-foreach-0", "host-growth-foreach-1"} {
				if !forEachWindowHasText(h.window, text) {
					return fmt.Errorf("generic host ForEach growth missing child %q", text)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})
}
