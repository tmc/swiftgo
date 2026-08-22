//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"fmt"
	"io"
	"os"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/swiftcall"
)

// The accessibility press routes. These drive the Button the way an assistive
// client would: find the AXButton element in the process's own accessibility
// tree and perform AXPress on it, rather than synthesising an event.

const (
	kCFStringEncodingUTF8 = 0x08000100
	axErrorSuccess        = 0
	axMaxDepth            = 24
)

var (
	libAX uintptr

	axIsProcessTrustedFn        uintptr
	axUIElementCreateAppFn      uintptr
	axUIElementCopyAttributeFn  uintptr
	axUIElementPerformActionFn  uintptr
	cfStringCreateWithCStringFn uintptr
	cfStringGetCStringFn        uintptr
	cfArrayGetCountFn           uintptr
	cfArrayGetValueAtIndexFn    uintptr
)

func initAX() {
	if libAX != 0 {
		return
	}
	var err error
	libAX, err = purego.Dlopen(
		"/System/Library/Frameworks/ApplicationServices.framework/ApplicationServices",
		purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		panic(err)
	}
	axIsProcessTrustedFn, _ = purego.Dlsym(libAX, "AXIsProcessTrusted")
	axUIElementCreateAppFn, _ = purego.Dlsym(libAX, "AXUIElementCreateApplication")
	axUIElementCopyAttributeFn, _ = purego.Dlsym(libAX, "AXUIElementCopyAttributeValue")
	axUIElementPerformActionFn, _ = purego.Dlsym(libAX, "AXUIElementPerformAction")
	cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation",
		purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		panic(err)
	}
	cfStringCreateWithCStringFn, _ = purego.Dlsym(cf, "CFStringCreateWithCString")
	cfStringGetCStringFn, _ = purego.Dlsym(cf, "CFStringGetCString")
	cfArrayGetCountFn, _ = purego.Dlsym(cf, "CFArrayGetCount")
	cfArrayGetValueAtIndexFn, _ = purego.Dlsym(cf, "CFArrayGetValueAtIndex")
}

// t10AXTrusted reports whether this process may use the accessibility API.
//
// AXIsProcessTrusted is the non-prompting form. AXIsProcessTrustedWithOptions
// can raise a system dialog, which a headless run cannot answer.
func t10AXTrusted() bool {
	initAX()
	r, err := swiftcall.Invoke(axIsProcessTrustedFn, 0, 0, nil)
	return err == nil && r.R1&1 != 0
}

// axString makes a CFString. The returned reference is intentionally not
// released: these are a fixed handful of attribute and action names, created
// once per process.
var axStrings = map[string]uintptr{}

func axString(s string) uintptr {
	if v, ok := axStrings[s]; ok {
		return v
	}
	initAX()
	b := append([]byte(s), 0)
	r, err := swiftcall.Invoke(cfStringCreateWithCStringFn, 0, 0, []swiftcall.Arg{
		swiftcall.Int(0), swiftcall.Int(uintptr(unsafe.Pointer(&b[0]))),
		swiftcall.Int(kCFStringEncodingUTF8),
	})
	if err != nil {
		return 0
	}
	axStrings[s] = r.R1
	return r.R1
}

func axGoString(cfString uintptr) string {
	if cfString == 0 {
		return ""
	}
	buf := make([]byte, 128)
	r, err := swiftcall.Invoke(cfStringGetCStringFn, 0, 0, []swiftcall.Arg{
		swiftcall.Int(cfString), swiftcall.Int(uintptr(unsafe.Pointer(&buf[0]))),
		swiftcall.Int(uintptr(len(buf))), swiftcall.Int(kCFStringEncodingUTF8),
	})
	if err != nil || r.R1&1 == 0 {
		return ""
	}
	n := 0
	for n < len(buf) && buf[n] != 0 {
		n++
	}
	return string(buf[:n])
}

// axOut is the out-parameter cell for axCopyAttribute.
//
// It is package level rather than a local: the address of a local would be a Go
// stack address handed to a foreign function to write through, and it must also
// not be read back stale. Clearing it before every call means a call that
// reports success without writing returns 0 here rather than the previous
// attribute's value, which is how the first tree dump appeared to show the
// application element as its own child.
var axOut uintptr

// axCopyAttribute reads one attribute of an element.
func axCopyAttribute(element uintptr, name string) uintptr {
	initAX()
	if element == 0 {
		return 0
	}
	axOut = 0
	r, err := swiftcall.Invoke(axUIElementCopyAttributeFn, 0, 0, []swiftcall.Arg{
		swiftcall.Int(element), swiftcall.Int(axString(name)),
		swiftcall.Int(uintptr(unsafe.Pointer(&axOut))),
	})
	if err != nil || int32(r.R1) != axErrorSuccess {
		return 0
	}
	return axOut
}

// axArray reads an attribute that holds a CFArray of elements.
func axArray(element uintptr, name string) []uintptr {
	array := axCopyAttribute(element, name)
	if array == 0 {
		return nil
	}
	r, err := swiftcall.Invoke(cfArrayGetCountFn, 0, 0, []swiftcall.Arg{swiftcall.Int(array)})
	if err != nil {
		return nil
	}
	n := int(r.R1)
	out := make([]uintptr, 0, n)
	for i := 0; i < n; i++ {
		v, err := swiftcall.Invoke(cfArrayGetValueAtIndexFn, 0, 0, []swiftcall.Arg{
			swiftcall.Int(array), swiftcall.Int(uintptr(i)),
		})
		if err != nil || v.R1 == 0 {
			continue
		}
		out = append(out, v.R1)
	}
	return out
}

func axChildren(element uintptr) []uintptr { return axArray(element, "AXChildren") }

// axFindRole walks the element tree breadth first for the first element with
// the given role. Breadth first because the Button is shallow and the tree
// below a hosting view is not.
//
// Two things this has to get right, both measured on this host. An application
// element's windows are NOT in its AXChildren -- children are the application
// element itself and the menu bar -- so the search is seeded from AXWindows as
// well, or it never reaches the hosting view. And because the application
// element lists ITSELF as a child, an unguarded walk revisits it forever and
// spends the whole depth budget on the menu bar.
func axFindRole(root uintptr, role string) uintptr {
	frontier := append([]uintptr{root}, axArray(root, "AXWindows")...)
	seen := map[uintptr]bool{}
	for depth := 0; depth < axMaxDepth && len(frontier) > 0; depth++ {
		var next []uintptr
		for _, el := range frontier {
			if seen[el] {
				continue
			}
			seen[el] = true
			if axGoString(axCopyAttribute(el, "AXRole")) == role {
				return el
			}
			next = append(next, axChildren(el)...)
		}
		frontier = next
	}
	return 0
}

// t10AXPressIn finds the first AXButton under root and presses it. It returns
// 1 on a performed press, 0 when no button element exists, and -1 when the
// press itself failed.
func t10AXPressIn(root uintptr) int {
	if root == 0 {
		return 0
	}
	button := axFindRole(root, "AXButton")
	if button == 0 {
		return 0
	}
	r, err := swiftcall.Invoke(axUIElementPerformActionFn, 0, 0, []swiftcall.Arg{
		swiftcall.Int(button), swiftcall.Int(axString("AXPress")),
	})
	if err != nil || int32(r.R1) != axErrorSuccess {
		return -1
	}
	probeRunLoop(0.2)
	return 1
}

// t10AXApplicationElement returns this process's own application element.
func t10AXApplicationElement() uintptr {
	initAX()
	r, err := swiftcall.Invoke(axUIElementCreateAppFn, 0, 0, []swiftcall.Arg{
		swiftcall.Int(uintptr(os.Getpid())),
	})
	if err != nil {
		return 0
	}
	return r.R1
}

// t10ApplicationAccessibilityPress presses the Button through the application
// element, which is the route an assistive client takes when it has only a
// process to work from.
func t10ApplicationAccessibilityPress() int {
	if !t10AXTrusted() {
		return t10AXUntrusted
	}
	app := t10AXApplicationElement()
	if !t10AXPublishesWindow(app) {
		return t10AXNoWindow
	}
	return t10AXPressIn(app)
}

// t10AXPublishesWindow reports whether the accessibility server lists a real
// window for this process.
//
// Measured on this host it does not: AXWindows comes back with one entry whose
// role is AXApplication, and AXChildren is the application element plus the menu
// bar. Without this check the routes below return "no actionable element",
// which reads as SwiftUI publishing no AXButton when the truth is that nothing
// of this process below the menu bar is published at all.
func t10AXPublishesWindow(app uintptr) bool {
	for _, w := range axArray(app, "AXWindows") {
		if axGoString(axCopyAttribute(w, "AXRole")) == "AXWindow" {
			return true
		}
	}
	return false
}

// t10AccessibilityPress presses the Button through the element for one
// specific window, rather than searching the whole application.
func t10AccessibilityPress(window uintptr) int {
	if !t10AXTrusted() {
		return t10AXUntrusted
	}
	app := t10AXApplicationElement()
	if app == 0 {
		return 0
	}
	if !t10AXPublishesWindow(app) {
		return t10AXNoWindow
	}
	for _, w := range axArray(app, "AXWindows") {
		if axGoString(axCopyAttribute(w, "AXRole")) == "AXWindow" {
			return t10AXPressIn(w)
		}
	}
	return 0
}

// t10AXDump prints the accessibility tree under root, for diagnosing which
// roles a hosting view actually publishes.
func t10AXDump(w io.Writer, root uintptr, depth int) {
	if root == 0 || depth > 6 {
		return
	}
	role := axGoString(axCopyAttribute(root, "AXRole"))
	title := axGoString(axCopyAttribute(root, "AXTitle"))
	desc := axGoString(axCopyAttribute(root, "AXDescription"))
	fmt.Fprintf(w, "%*sAXRole=%q AXTitle=%q AXDescription=%q\n", depth*2, "", role, title, desc)
	for _, c := range axChildren(root) {
		t10AXDump(w, c, depth+1)
	}
}
