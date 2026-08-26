//go:build darwin && arm64 && swiftuioracle

package swiftui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
	"unsafe"
)

func TestS1NamedRootAccessibilityTree(t *testing.T) {
	onMain(t, func(t testT) {
		o := openTextOracle(t)
		if err := Run(func(a *App) error {
			text, err := a.Text("S1 root")
			if err != nil {
				return err
			}
			image, err := a.Image("star.fill")
			if err != nil {
				return err
			}
			rectangle, err := a.Rectangle()
			if err != nil {
				return err
			}
			rectangle, err = rectangle.Frame(24, 24)
			if err != nil {
				return err
			}
			root, err := a.VStack(text, image, rectangle)
			if err != nil {
				return err
			}
			direct, err := a.Host(root)
			if err != nil {
				return err
			}
			if err := direct.Snapshot(io.Discard); err != nil {
				return err
			}

			bridgeText := s1OracleString(t, o.text, "S1 root", o)
			defer o.releaseView(t, bridgeText)
			bridgeImage := s1OracleString(t, o.image, "star.fill", o)
			defer o.releaseView(t, bridgeImage)
			bridgeRectangle := o.call(t, o.rectangle)
			defer o.releaseView(t, bridgeRectangle)
			bridgeRectangleFrame := o.framedView(t, bridgeRectangle, 24, 24)
			defer o.releaseView(t, bridgeRectangleFrame)
			children := []uintptr{bridgeText, bridgeImage, bridgeRectangleFrame}
			var p runtime.Pinner
			p.Pin(&children[0])
			bridgeRoot := o.call(t, o.vstack, uintptr(unsafe.Pointer(&children[0])), uintptr(len(children)))
			p.Unpin()
			runtime.KeepAlive(children)
			defer o.releaseView(t, bridgeRoot)
			bridgeHost := o.call(t, o.host, bridgeRoot)
			defer msgSend(bridgeHost, sel("release"))
			setFrameFn(bridgeHost, sel("setFrame:"), nsRect{W: 320, H: 160})
			msgSend(bridgeHost, sel("layoutSubtreeIfNeeded"))

			got := s1AccessibilityTree(direct.host)
			want := s1AccessibilityTree(bridgeHost)
			if len(got) == 0 || len(want) == 0 {
				return fmt.Errorf("accessibility trees are empty: direct=%q bridge=%q", got, want)
			}
			if got != want {
				return fmt.Errorf("accessibility trees differ:\ndirect: %s\nbridge: %s", got, want)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	})
}

func s1OracleString(t testT, fn uintptr, s string, o textOracle) uintptr {
	t.Helper()
	input := append([]byte(s), 0)
	var p runtime.Pinner
	p.Pin(unsafe.SliceData(input))
	view := o.call(t, fn, uintptr(unsafe.Pointer(unsafe.SliceData(input))))
	p.Unpin()
	runtime.KeepAlive(input)
	return view
}

func s1AccessibilityTree(root uintptr) string {
	var b bytes.Buffer
	var walk func(uintptr, int)
	walk = func(element uintptr, depth int) {
		if element == 0 || depth > 32 {
			return
		}
		role := s1NSString(msgSend(element, sel("accessibilityRole")))
		label := s1NSString(msgSend(element, sel("accessibilityLabel")))
		if role != "" || label != "" {
			fmt.Fprintf(&b, "%d:%s:%s\n", depth, role, label)
		}
		children := msgSend(element, sel("accessibilityChildren"))
		count := msgSend(children, sel("count"))
		if count > 1024 {
			return
		}
		for i := uintptr(0); i < count; i++ {
			walk(msgSend(children, sel("objectAtIndex:"), i), depth+1)
		}
	}
	walk(root, 0)
	return b.String()
}

func s1NSString(value uintptr) string {
	if value == 0 {
		return ""
	}
	p := msgSend(value, sel("UTF8String"))
	if p == 0 {
		return ""
	}
	var n uintptr
	for n < 4096 && *(*byte)(unsafe.Pointer(p + n)) != 0 {
		n++
	}
	return unsafe.String((*byte)(unsafe.Pointer(p)), n)
}

func TestS1DestroyOracle(t *testing.T) {
	onMain(t, func(t testT) {
		if err := Run(func(a *App) error {
			text, err := a.Text("destroy")
			if err != nil {
				return err
			}
			shadow, err := text.Shadow(3, 1, 1)
			if err != nil {
				return err
			}
			runtime.KeepAlive(shadow)
			for range 3 {
				runtime.GC()
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	})
}

func TestImage(t *testing.T) {
	if os.Getenv("SWIFTUI_S1_IMAGE_CHILD") != "1" {
		t.Skip("run by TestImageOracle and TestImageMutation")
	}
	wrong := os.Getenv("SWIFTUI_S1_IMAGE_WRONG") == "1"
	onMain(t, func(t testT) {
		o := openTextOracle(t)
		dir := t.TempDir()
		err := Run(func(a *App) error {
			name := "star.fill"
			if wrong {
				name = "circle.fill"
			}
			direct, err := a.Image(name)
			if err != nil {
				return err
			}
			direct, err = direct.Frame(32, 32)
			if err != nil {
				return err
			}
			directBox := o.call(t, o.box, uintptr(direct.pointer()))
			defer o.releaseView(t, directBox)

			input := append([]byte("star.fill"), 0)
			var p runtime.Pinner
			p.Pin(unsafe.SliceData(input))
			bridgeImage := o.call(t, o.image, uintptr(unsafe.Pointer(unsafe.SliceData(input))))
			p.Unpin()
			runtime.KeepAlive(input)
			defer o.releaseView(t, bridgeImage)
			bridge := o.framedView(t, bridgeImage, 32, 32)
			defer o.releaseView(t, bridge)
			if !bytes.Equal(o.pngSize(t, directBox, filepath.Join(dir, "direct.png"), 64), o.pngSize(t, bridge, filepath.Join(dir, "bridge.png"), 64)) {
				return errors.New("direct and bridge Image differ")
			}
			return nil
		})
		marker := "swiftgo S1 Image oracle active"
		if wrong {
			marker = "swiftgo S1 Image wrong-name mutation active"
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", marker, err)
			t.Fatalf("Image child: %v", err)
		}
		fmt.Fprintln(os.Stderr, marker)
	})
}

func TestImageOracle(t *testing.T)   { s1LeafChild(t, "IMAGE", false, "Image") }
func TestImageMutation(t *testing.T) { s1LeafChild(t, "IMAGE", true, "Image") }

func TestRectangle(t *testing.T) {
	if os.Getenv("SWIFTUI_S1_RECTANGLE_CHILD") != "1" {
		t.Skip("run by TestRectangleOracle and TestRectangleMutation")
	}
	wrong := os.Getenv("SWIFTUI_S1_RECTANGLE_WRONG") == "1"
	onMain(t, func(t testT) {
		o := openTextOracle(t)
		dir := t.TempDir()
		err := Run(func(a *App) error {
			direct, err := a.Rectangle()
			if err != nil {
				return err
			}
			if wrong {
				direct, err = direct.Frame(24, 20)
			} else {
				direct, err = direct.Frame(24, 24)
			}
			if err != nil {
				return err
			}
			directBox := o.call(t, o.box, uintptr(direct.pointer()))
			defer o.releaseView(t, directBox)
			bridgeRectangle := o.call(t, o.rectangle)
			defer o.releaseView(t, bridgeRectangle)
			bridge := o.framedView(t, bridgeRectangle, 24, 24)
			defer o.releaseView(t, bridge)
			if !bytes.Equal(o.pngSize(t, directBox, filepath.Join(dir, "direct.png"), 64), o.pngSize(t, bridge, filepath.Join(dir, "bridge.png"), 64)) {
				return errors.New("direct and bridge Rectangle differ")
			}
			return nil
		})
		marker := "swiftgo S1 Rectangle oracle active"
		if wrong {
			marker = "swiftgo S1 Rectangle wrong-frame mutation active"
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", marker, err)
			t.Fatalf("Rectangle child: %v", err)
		}
		fmt.Fprintln(os.Stderr, marker)
	})
}

func TestRectangleOracle(t *testing.T)   { s1LeafChild(t, "RECTANGLE", false, "Rectangle") }
func TestRectangleMutation(t *testing.T) { s1LeafChild(t, "RECTANGLE", true, "Rectangle") }

func TestPathfinderLeaf(t *testing.T) {
	leaf := os.Getenv("SWIFTUI_S1_PATHFINDER_CHILD")
	if leaf == "" {
		t.Skip("run by the pathfinder leaf oracle and mutation tests")
	}
	wrong := os.Getenv("SWIFTUI_S1_PATHFINDER_WRONG") == "1"
	onMain(t, func(t testT) {
		o := openTextOracle(t)
		dir := t.TempDir()
		err := Run(func(a *App) error {
			var direct *View
			var bridge uintptr
			var err error
			switch leaf {
			case "Circle":
				if wrong {
					direct, err = a.EmptyView()
				} else {
					direct, err = a.Circle()
				}
				bridge = o.call(t, o.circle)
			case "Divider":
				if wrong {
					direct, err = a.EmptyView()
				} else {
					direct, err = a.Divider()
				}
				bridge = o.call(t, o.divider)
			case "EmptyView":
				if wrong {
					direct, err = a.Circle()
				} else {
					direct, err = a.EmptyView()
				}
				bridge = o.call(t, o.empty)
			default:
				return fmt.Errorf("unknown pathfinder leaf %q", leaf)
			}
			if err != nil {
				return err
			}
			defer o.releaseView(t, bridge)
			direct, err = direct.Frame(32, 32)
			if err != nil {
				return err
			}
			directBox := o.call(t, o.box, uintptr(direct.pointer()))
			defer o.releaseView(t, directBox)
			bridge = o.framedView(t, bridge, 32, 32)
			defer o.releaseView(t, bridge)
			if !bytes.Equal(
				o.pngSize(t, directBox, filepath.Join(dir, "direct.png"), 64),
				o.pngSize(t, bridge, filepath.Join(dir, "bridge.png"), 64),
			) {
				return fmt.Errorf("direct and bridge %s differ", leaf)
			}
			return nil
		})
		marker := "swiftgo S1 " + leaf + " pathfinder oracle active"
		if wrong {
			marker = "swiftgo S1 " + leaf + " pathfinder wrong-leaf mutation active"
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", marker, err)
			t.Fatalf("%s child: %v", leaf, err)
		}
		fmt.Fprintln(os.Stderr, marker)
	})
}

func TestCircleOracle(t *testing.T)    { pathfinderLeafChild(t, "Circle", false) }
func TestCircleMutation(t *testing.T)  { pathfinderLeafChild(t, "Circle", true) }
func TestDividerOracle(t *testing.T)   { pathfinderLeafChild(t, "Divider", false) }
func TestDividerMutation(t *testing.T) { pathfinderLeafChild(t, "Divider", true) }
func TestEmptyViewOracle(t *testing.T) { pathfinderLeafChild(t, "EmptyView", false) }
func TestEmptyViewMutation(t *testing.T) {
	pathfinderLeafChild(t, "EmptyView", true)
}

func pathfinderLeafChild(t *testing.T, leaf string, wrong bool) {
	oracleBridge(t)
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestPathfinderLeaf$", "-test.timeout=25s")
	cmd.Env = append(os.Environ(), "SWIFTUI_S1_PATHFINDER_CHILD="+leaf)
	marker := "swiftgo S1 " + leaf + " pathfinder oracle active"
	if wrong {
		cmd.Env = append(cmd.Env, "SWIFTUI_S1_PATHFINDER_WRONG=1")
		marker = "swiftgo S1 " + leaf + " pathfinder wrong-leaf mutation active"
	}
	out, err := cmd.CombinedOutput()
	if (!wrong && err != nil) || (wrong && err == nil) || !bytes.Contains(out, []byte(marker)) || ctx.Err() != nil {
		t.Fatalf("%s child: %v: %s", leaf, err, out)
	}
}

func s1LeafChild(t *testing.T, leaf string, wrong bool, name string) {
	oracleBridge(t)
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^Test"+name+"$", "-test.timeout=25s")
	cmd.Env = append(os.Environ(), "SWIFTUI_S1_"+leaf+"_CHILD=1")
	marker := "swiftgo S1 " + name + " oracle active"
	if wrong {
		cmd.Env = append(cmd.Env, "SWIFTUI_S1_"+leaf+"_WRONG=1")
		marker = "swiftgo S1 " + name + " wrong-"
	}
	out, err := cmd.CombinedOutput()
	if (!wrong && err != nil) || (wrong && err == nil) || !bytes.Contains(out, []byte(marker)) || ctx.Err() != nil {
		t.Fatalf("%s child: %v: %s", name, err, out)
	}
}
