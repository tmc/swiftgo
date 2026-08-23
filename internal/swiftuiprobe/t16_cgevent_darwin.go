//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"fmt"
	"math"
	"os"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/swiftcall"
)

// CoreGraphics event posting, used by T16 to establish what a
// WindowServer-delivered event does and does not reach.

const (
	cgEventLeftMouseDown = 1
	cgEventLeftMouseUp   = 2
	cgHIDEventTap        = 0
)

var (
	libCoreGraphics uintptr

	cgEventCreateMouseEventFn   uintptr
	cgEventPostFn               uintptr
	cgPreflightPostEventAccess  uintptr
	cgPreflightListenEventAcces uintptr
	cfReleaseFn                 uintptr
)

func initCoreGraphics() {
	if libCoreGraphics != 0 {
		return
	}
	var err error
	libCoreGraphics, err = purego.Dlopen(
		"/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics",
		purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		panic(err)
	}
	cgEventCreateMouseEventFn, _ = purego.Dlsym(libCoreGraphics, "CGEventCreateMouseEvent")
	cgEventPostFn, _ = purego.Dlsym(libCoreGraphics, "CGEventPost")
	cgPreflightPostEventAccess, _ = purego.Dlsym(libCoreGraphics, "CGPreflightPostEventAccess")
	cgPreflightListenEventAcces, _ = purego.Dlsym(libCoreGraphics, "CGPreflightListenEventAccess")
	lib, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation",
		purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		panic(err)
	}
	cfReleaseFn, _ = purego.Dlsym(lib, "CFRelease")
}

// t16CGEventAccess reports the process's event-posting and event-listening
// authorisation as a bitmask: 1 for post, 2 for listen.
//
// Both calls are the non-prompting preflight forms. The requesting forms
// (CGRequestPostEventAccess) put a system dialog on screen, which a headless
// test run cannot answer and must not provoke.
func t16CGEventAccess() int {
	initCoreGraphics()
	access := 0
	if cgPreflightPostEventAccess != 0 {
		if r, err := swiftcall.Invoke(cgPreflightPostEventAccess, 0, 0, nil); err == nil && r.R1&1 != 0 {
			access |= 1
		}
	}
	if cgPreflightListenEventAcces != 0 {
		if r, err := swiftcall.Invoke(cgPreflightListenEventAcces, 0, 0, nil); err == nil && r.R1&1 != 0 {
			access |= 2
		}
	}
	return access
}

// t16ScreenPoint converts a point in window coordinates to the global display
// coordinates CGEvent uses.
//
// AppKit measures from the bottom-left of the primary screen and CoreGraphics
// from its top-left, so the y axis is flipped about the primary screen's
// height. Getting this wrong posts the event at a mirrored position, which
// still posts successfully and so would not show up as an error.
func t16ScreenPoint(window uintptr, x, y float64) (float64, float64) {
	wx, wy, _, _ := probeMsgSendRect(window, probeSel("frame"))
	screen := probeMsgSend(probeGetClass("NSScreen"), probeSel("screens"))
	primary := probeMsgSend(screen, probeSel("objectAtIndex:"), uintptr(0))
	_, _, _, sh := probeMsgSendRect(primary, probeSel("frame"))
	return wx + x, sh - (wy + y)
}

// t16PostMouse posts one mouse event at a point in global display coordinates.
//
// The CGPoint argument is two doubles, so it travels in v0-v1 while the source,
// type and button travel in x0-x2. Sent as integers it would place the cursor
// at a denormal near the origin.
func t16PostMouse(eventType int, x, y float64) bool {
	initCoreGraphics()
	if cgEventCreateMouseEventFn == 0 || cgEventPostFn == 0 {
		return false
	}
	r, err := swiftcall.Invoke(cgEventCreateMouseEventFn, 0, 0, []swiftcall.Arg{
		swiftcall.Int(0), swiftcall.Int(uintptr(eventType)), swiftcall.Int(0),
		swiftcall.Float(math.Float64bits(x)), swiftcall.Float(math.Float64bits(y)),
	})
	if err != nil || r.R1 == 0 {
		return false
	}
	event := r.R1
	if _, err := swiftcall.Invoke(cgEventPostFn, 0, 0, []swiftcall.Arg{
		swiftcall.Int(cgHIDEventTap), swiftcall.Int(event),
	}); err != nil {
		return false
	}
	if cfReleaseFn != 0 {
		_, _ = swiftcall.Invoke(cfReleaseFn, 0, 0, []swiftcall.Arg{swiftcall.Int(event)})
	}
	return true
}

// t10CGEventPress posts a click through the WindowServer at the centre of the
// window's content area. It returns 1 when both events were posted.
//
// Posting is not delivery. Whether the click reaches the Button is exactly what
// T16 measures, and the answer is recorded by that test rather than assumed
// here.
func t10CGEventPress(window uintptr) int {
	if window == 0 {
		return 0
	}
	if code := t10RequireHit(window, t10ContentW/2, t10ContentH/2); code != 1 {
		return code
	}
	sx, sy := t16ScreenPoint(window, t10ContentW/2, t10ContentH/2)
	// The parent process requires these two markers around the post. A
	// CGEventPost that blocks and one that was never reached both leave a
	// silent child otherwise, and they need different answers.
	fmt.Fprintln(os.Stderr, "swiftgo T16 cgevent before down")
	ok := t16PostMouse(cgEventLeftMouseDown, sx, sy)
	fmt.Fprintln(os.Stderr, "swiftgo T16 cgevent after down")
	if !ok || !t16PostMouse(cgEventLeftMouseUp, sx, sy) {
		return -1
	}
	probeRunLoop(0.2)
	return 1
}

// t16CGEventRunLoop posts the same click and then turns the run loop for
// longer, so that a delivery which merely needs more pumping than
// t10CGEventPress allows is not mistaken for one that never arrives.
func t16CGEventRunLoop(window uintptr) int {
	if window == 0 {
		return 0
	}
	if code := t10RequireHit(window, t10ContentW/2, t10ContentH/2); code != 1 {
		return code
	}
	sx, sy := t16ScreenPoint(window, t10ContentW/2, t10ContentH/2)
	fmt.Fprintln(os.Stderr, "swiftgo T16 run-loop before down")
	ok := t16PostMouse(cgEventLeftMouseDown, sx, sy)
	fmt.Fprintln(os.Stderr, "swiftgo T16 run-loop after down")
	if !ok || !t16PostMouse(cgEventLeftMouseUp, sx, sy) {
		return -1
	}
	for i := 0; i < 5; i++ {
		probeRunLoop(0.2)
	}
	return 1
}

// cgEventMouseMoved is posted by the reachability witness below.
const cgEventMouseMoved = 5

// t16MouseLocation returns the cursor position in AppKit screen coordinates.
// It is an NSPoint return, so it comes back in v0-v1.
func t16MouseLocation() (float64, float64) {
	initProbeObjC()
	r, err := swiftcall.Invoke(objcMsgSendProbeFn, 0, 0, []swiftcall.Arg{
		swiftcall.Int(probeGetClass("NSEvent")), swiftcall.Int(probeSel("mouseLocation")),
	})
	if err != nil {
		return math.NaN(), math.NaN()
	}
	return math.Float64frombits(uint64(r.F[0][0])), math.Float64frombits(uint64(r.F[1][0]))
}

// t16PostReaches reports whether a posted event actually reached the
// WindowServer, by moving the cursor and reading the position back.
//
// T16's oracle asserts that a posted click does NOT dispatch to the Button.
// That assertion passes just as well if nothing was ever posted -- an
// unauthorised process, a wrong tap, a silently failing create -- and it would
// then record "the WindowServer does not deliver here" when the truth is "we
// never asked it to". This is the witness that separates the two. It restores
// the cursor afterwards.
// t16PostReachesAttempts is the number of tries before the witness reports
// failure.
//
// The witness reads the cursor back after moving it, so it competes with the
// physical mouse: anyone touching the trackpad during the ~0.15s window moves
// the cursor away from the target and the readback misses. Measured on this
// host, that showed up as 1 failure in 9 full-suite runs, against 0 in 10
// standalone runs and 0 in 10 runs of the whole T16 family -- a rate and a
// pattern consistent with human interference rather than with the process
// losing its posting authorisation.
//
// Retrying does not weaken the assertion. A process that genuinely cannot post
// fails every attempt, because nothing about a retry grants authorisation; only
// a transient physical bump is filtered out. A continuously moving cursor still
// fails, and the message says so.
const t16PostReachesAttempts = 3

func t16PostReaches() bool {
	for i := 0; i < t16PostReachesAttempts; i++ {
		if t16PostReachesOnce() {
			return true
		}
	}
	return false
}

func t16PostReachesOnce() bool {
	ox, oy := t16MouseLocation()
	if math.IsNaN(ox) {
		return false
	}
	screen := probeMsgSend(probeGetClass("NSScreen"), probeSel("screens"))
	primary := probeMsgSend(screen, probeSel("objectAtIndex:"), uintptr(0))
	_, _, sw, sh := probeMsgSendRect(primary, probeSel("frame"))
	// Somewhere unambiguous, and far enough from the current position that
	// an unmoved cursor cannot be mistaken for a moved one.
	targetX, targetY := sw/4, sh/4
	if !t16PostMouse(cgEventMouseMoved, targetX, sh-targetY) {
		return false
	}
	probeRunLoop(0.1)
	gx, gy := t16MouseLocation()
	_ = t16PostMouse(cgEventMouseMoved, ox, sh-oy)
	probeRunLoop(0.05)
	return math.Abs(gx-targetX) <= 2 && math.Abs(gy-targetY) <= 2
}
