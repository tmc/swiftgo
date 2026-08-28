//go:build darwin && arm64

// Command swiftuicounter is a Go-driven SwiftUI counter and activity list.
//
// It demonstrates the hand-measured, no-Swift-shim swiftui surface: Go owns
// the model, Button actions update it, and Host.Replace rebuilds the view
// tree. The small AppKit loop below only keeps the visible window alive; all
// SwiftUI values are constructed by github.com/tmc/swiftgo/swiftui.
package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/swiftui"
)

var (
	libAppKit               uintptr
	libObjC                 uintptr
	libSystem               uintptr
	libCoreGraphics         uintptr
	objcGetClassFn          func(name *byte) uintptr
	selRegisterNameFn       func(name *byte) uintptr
	objcMsgSendFn           uintptr
	pthreadMainNpFn         func() int32
	cgEventCreateKeyboardFn func(source uintptr, keycode uint16, keydown bool) uintptr
	cfReleaseFn             func(value uintptr)
)

func initCounterObjC() {
	if libAppKit != 0 {
		return
	}
	var err error
	libAppKit, err = purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		panic(err)
	}
	libObjC, err = purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		panic(err)
	}
	libSystem, err = purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		panic(err)
	}
	libCoreGraphics, err = purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		panic(err)
	}
	purego.RegisterLibFunc(&objcGetClassFn, libObjC, "objc_getClass")
	purego.RegisterLibFunc(&selRegisterNameFn, libObjC, "sel_registerName")
	purego.RegisterLibFunc(&pthreadMainNpFn, libSystem, "pthread_main_np")
	purego.RegisterLibFunc(&cgEventCreateKeyboardFn, libCoreGraphics, "CGEventCreateKeyboardEvent")
	purego.RegisterLibFunc(&cfReleaseFn, libCoreGraphics, "CFRelease")
	objcMsgSendFn, _ = purego.Dlsym(libObjC, "objc_msgSend")
}

func getClass(name string) uintptr {
	initCounterObjC()
	b := append([]byte(name), 0)
	return objcGetClassFn(&b[0])
}

func sel(name string) uintptr {
	initCounterObjC()
	b := append([]byte(name), 0)
	return selRegisterNameFn(&b[0])
}

func msgSend(target, selector uintptr, args ...any) uintptr {
	initCounterObjC()
	sysArgs := make([]uintptr, 0, 2+len(args))
	sysArgs = append(sysArgs, target, selector)
	for _, arg := range args {
		switch v := arg.(type) {
		case uintptr:
			sysArgs = append(sysArgs, v)
		case int:
			sysArgs = append(sysArgs, uintptr(v))
		case int32:
			sysArgs = append(sysArgs, uintptr(v))
		case int64:
			sysArgs = append(sysArgs, uintptr(v))
		case uint32:
			sysArgs = append(sysArgs, uintptr(v))
		case uint64:
			sysArgs = append(sysArgs, uintptr(v))
		case float64:
			sysArgs = append(sysArgs, *(*uintptr)(unsafe.Pointer(&v)))
		case unsafe.Pointer:
			sysArgs = append(sysArgs, uintptr(v))
		default:
			panic(fmt.Sprintf("unsupported msgSend arg type: %T", arg))
		}
	}
	r1, _, _ := purego.SyscallN(objcMsgSendFn, sysArgs...)
	return r1
}

func stopLoop() {
	app := msgSend(getClass("NSApplication"), sel("sharedApplication"))
	msgSend(app, sel("stop:"), uintptr(0))
	postWakeEvent(app)
}

func postWakeEvent(app uintptr) {
	cgEvent := cgEventCreateKeyboardFn(0, 0, false)
	if cgEvent == 0 {
		panic("CGEventCreateKeyboardEvent returned nil")
	}
	event := msgSend(getClass("NSEvent"), sel("eventWithCGEvent:"), cgEvent)
	if event == 0 {
		cfReleaseFn(cgEvent)
		panic("NSEvent wake event was nil")
	}
	msgSend(app, sel("postEvent:atStart:"), event, uintptr(0))
	cfReleaseFn(cgEvent)
}

func runLoop() {
	app := msgSend(getClass("NSApplication"), sel("sharedApplication"))
	msgSend(app, sel("run"))
}

func activate() {
	app := msgSend(getClass("NSApplication"), sel("sharedApplication"))
	msgSend(app, sel("setActivationPolicy:"), uintptr(0))
	msgSend(app, sel("finishLaunching"))
	msgSend(app, sel("activateIgnoringOtherApps:"), uintptr(1))
}

// NSSize/NSRect are structs, not scalars: objc_msgSend for a selector that
// takes one of these (setContentSize:, setContentMinSize:) must be
// registered with the matching Go struct type so purego marshals it through
// the ABI's struct-passing convention. Calling such a selector through the
// generic msgSend helper with separate float64 args does not do that; it
// corrupts the argument and was observed shrinking the window to ~0 width
// instead of growing it to 420x420.
type nsSize struct{ W, H float64 }

var (
	setContentSizeFn    func(target, selector uintptr, size nsSize)
	setContentMinSizeFn func(target, selector uintptr, size nsSize)
)

func registerSizeFuncs() {
	if setContentSizeFn != nil {
		return
	}
	purego.RegisterLibFunc(&setContentSizeFn, libObjC, "objc_msgSend")
	purego.RegisterLibFunc(&setContentMinSizeFn, libObjC, "objc_msgSend")
}

var (
	menuOnce       sync.Once
	nsStringFn     func(target, selector uintptr, utf8 *byte) uintptr
	initMenuItemFn func(target, selector, title, action, key uintptr) uintptr
	initMenuFn     func(target, selector, title uintptr) uintptr
)

// nsString returns an autoreleased NSString holding s.
func nsString(s string) uintptr {
	b := append([]byte(s), 0)
	return nsStringFn(getClass("NSString"), sel("stringWithUTF8String:"), &b[0])
}

// installMainMenu gives the process an application menu with a Quit item.
//
// Without one there is no menu bar at all, so the only way out is the Quit
// button in the window or killing the process. That gap is recorded in a
// runtime-matrix row: an operator ran the six physical observations on
// m4max.local and answered the quit step "no quite menu", leaving teardown as
// "running". A row is allowed to record a failure, but the product should not
// keep producing it.
//
// The Quit item sends -stop: to NSApplication, NOT -terminate:. terminate:
// exits the process from inside AppKit, which is indistinguishable from
// killing it: swiftui.Run never returns and none of its teardown -- hosts,
// views, bindings, retained action contexts -- runs. stop: makes -run return
// at the end of the current event, which is the same path the Quit button
// takes, so quitting from the menu and clicking Quit converge on one teardown
// rather than two behaviours. No wake event is posted here because a menu
// selection IS an event; the loop is already awake to have delivered it.
func installMainMenu() {
	menuOnce.Do(func() {
		purego.RegisterLibFunc(&nsStringFn, libObjC, "objc_msgSend")
		purego.RegisterLibFunc(&initMenuItemFn, libObjC, "objc_msgSend")
		purego.RegisterLibFunc(&initMenuFn, libObjC, "objc_msgSend")
	})
	app := msgSend(getClass("NSApplication"), sel("sharedApplication"))
	mainMenu := msgSend(msgSend(getClass("NSMenu"), sel("alloc")), sel("init"))
	appItem := msgSend(msgSend(getClass("NSMenuItem"), sel("alloc")), sel("init"))
	msgSend(mainMenu, sel("addItem:"), appItem)

	// AppKit titles the application menu from its SUBMENU, not from the bar
	// item, and an untitled submenu is not addressable by name: the
	// accessibility tree reported the bar item with a submenu marker and then
	// could not descend into it. Title both.
	appMenu := initMenuFn(msgSend(getClass("NSMenu"), sel("alloc")),
		sel("initWithTitle:"), nsString("swiftuicounter"))
	msgSend(appItem, sel("setTitle:"), nsString("swiftuicounter"))
	quit := initMenuItemFn(msgSend(getClass("NSMenuItem"), sel("alloc")),
		sel("initWithTitle:action:keyEquivalent:"),
		nsString("Quit swiftuicounter"), sel("stop:"), nsString("q"))
	// The item must name its target explicitly. With a nil target AppKit
	// walks the responder chain, and -stop: is not on it, so the item
	// renders greyed out -- a menu that exists and cannot be chosen is no
	// better than the missing menu it replaced.
	msgSend(quit, sel("setTarget:"), app)
	msgSend(appMenu, sel("addItem:"), quit)
	msgSend(appItem, sel("setSubmenu:"), appMenu)
	msgSend(app, sel("setMainMenu:"), mainMenu)
	if os.Getenv("SWIFTUICOUNTER_DEBUG_MENU") == "1" {
		fmt.Fprintf(os.Stderr, "swiftuicounter: DEBUG mainMenu=%#x items=%d appItem=%#x appMenu=%#x appMenuItems=%d quit=%#x\n",
			mainMenu, msgSend(mainMenu, sel("numberOfItems")),
			appItem, appMenu, msgSend(appMenu, sel("numberOfItems")), quit)
	}
}

func sizeWindow() {
	registerSizeFuncs()
	app := msgSend(getClass("NSApplication"), sel("sharedApplication"))
	windows := msgSend(app, sel("windows"))
	count := msgSend(windows, sel("count"))
	for i := range int(count) {
		win := msgSend(windows, sel("objectAtIndex:"), uintptr(i))
		contentView := msgSend(win, sel("contentView"))
		if contentView == 0 {
			continue
		}
		// Set the minimum before the target size: NSHostingView reports its
		// own intrinsic content size on layout and otherwise shrinks the
		// window back down under it.
		setContentMinSizeFn(win, sel("setContentMinSize:"), nsSize{W: 420, H: 420})
		setContentSizeFn(win, sel("setContentSize:"), nsSize{W: 420, H: 420})
		// setContentSize: grows the window downward from its current
		// (small, auto-fit) top edge, which can push the bottom below the
		// visible screen. Recenter now that the final size is set.
		msgSend(win, sel("center"))
		msgSend(contentView, sel("layoutSubtreeIfNeeded"))
		msgSend(contentView, sel("displayIfNeeded"))
		if os.Getenv("SWIFTUICOUNTER_DEBUG_FRAME") == "1" {
			var frameFn func(target, selector uintptr) nsRect
			purego.RegisterLibFunc(&frameFn, libObjC, "objc_msgSend")
			r := frameFn(win, sel("frame"))
			fmt.Fprintf(os.Stderr, "swiftuicounter: DEBUG post-resize frame=%+v\n", r)
		}
	}
}

type nsRect struct{ X, Y, W, H float64 }

type model struct {
	app             *swiftui.App
	host            *swiftui.Host
	count           int
	addCalls        int
	runningAtAction bool
	entries         []string
	err             error
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "swiftuicounter:", err)
		os.Exit(1)
	}
}

func run() error {
	initCounterObjC()
	if pthreadMainNpFn() == 0 {
		return errors.New("must start on the process main thread")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if os.Getenv("SWIFTUICOUNTER_SMOKE") == "1" {
		return runSmoke()
	}
	return runVisible()
}

func runVisible() error {
	return swiftui.Run(func(app *swiftui.App) error {
		m, err := newModel(app)
		if err != nil {
			return err
		}
		if err := m.host.Show(); err != nil {
			return err
		}
		sizeWindow()
		installMainMenu()
		activate()

		signals := make(chan os.Signal, 1)
		signal.Notify(signals, os.Interrupt)
		defer signal.Stop(signals)
		go func() {
			<-signals
			stopLoop()
		}()

		fmt.Fprintln(os.Stderr, "swiftuicounter: click Add entry, Reset, or Quit; Ctrl-C also exits")
		runLoop()
		return m.err
	})
}

func runSmoke() error {
	return swiftui.Run(func(app *swiftui.App) error {
		m, err := newModel(app)
		if err != nil {
			return err
		}
		if err := m.host.Show(); err != nil {
			return err
		}
		sizeWindow()
		var before bytes.Buffer
		if err := m.host.Snapshot(&before); err != nil {
			return fmt.Errorf("before snapshot: %w", err)
		}
		if err := m.pressAdd(); err != nil {
			return err
		}
		if m.err != nil {
			return m.err
		}
		var after bytes.Buffer
		if err := m.host.Snapshot(&after); err != nil {
			return fmt.Errorf("after snapshot: %w", err)
		}
		if m.count != 1 {
			if os.Getenv("SWIFTUICOUNTER_BAD_ACTION") == "1" {
				return fmt.Errorf("swiftuicounter wrong-button mutation active: count = %d, want 1", m.count)
			}
			return fmt.Errorf("Add entry action count = %d, want 1", m.count)
		}
		if bytes.Equal(before.Bytes(), after.Bytes()) {
			return fmt.Errorf("rendered count did not change after Add entry (before len=%d, after len=%d)", before.Len(), after.Len())
		}
		m.reset()
		if m.count != 0 || len(m.entries) != 0 {
			if os.Getenv("SWIFTUICOUNTER_BAD_RESET") == "1" {
				return fmt.Errorf("swiftuicounter wrong-reset mutation active: count = %d, want 0", m.count)
			}
			return fmt.Errorf("Reset state = count %d entries %d, want zero", m.count, len(m.entries))
		}
		if err := m.pressAdd(); err != nil {
			return err
		}
		if m.count != 1 || len(m.entries) != 1 {
			return fmt.Errorf("Add after Reset state = count %d entries %d, want 1", m.count, len(m.entries))
		}
		if os.Getenv("SWIFTUICOUNTER_SMOKE_PUMP") == "1" {
			stopDone := make(chan struct{})
			go func() {
				timer := time.NewTimer(20 * time.Millisecond)
				defer timer.Stop()
				select {
				case <-timer.C:
					if os.Getenv("SWIFTUICOUNTER_NO_STOP") == "1" {
						fmt.Fprintln(os.Stderr, "swiftuicounter no-stop mutation active")
					} else {
						stopLoop()
					}
				case <-stopDone:
				}
			}()
			runLoop()
			close(stopDone)
		}
		if err := m.host.Close(); err != nil {
			return fmt.Errorf("close host: %w", err)
		}
		if err := m.host.Close(); err != nil {
			return fmt.Errorf("second close host: %w", err)
		}
		fmt.Fprintln(os.Stderr, "swiftuicounter smoke oracle active")
		return nil
	})
}

func newModel(app *swiftui.App) (*model, error) {
	m := &model{app: app}
	root, err := m.root()
	if err != nil {
		return nil, err
	}
	m.host, err = app.Host(root)
	if err != nil {
		return nil, err
	}
	return m, nil
}

func (m *model) root() (*swiftui.View, error) {
	title, err := m.app.Text("SwiftUI Counter")
	if err != nil {
		return nil, err
	}
	badge, err := m.app.Text("Entries: " + strconv.Itoa(m.count))
	if err != nil {
		_ = title.Close()
		return nil, err
	}
	header, err := m.app.HStack(title, badge)
	if err != nil {
		_ = title.Close()
		_ = badge.Close()
		return nil, err
	}
	addBtn, err := m.app.Button("Add entry", func() {
		m.addCalls++
		m.count++
		m.entries = append(m.entries, fmt.Sprintf("Entry %d", m.count))
		m.rebuild()
	})
	if err != nil {
		_ = header.Close()
		return nil, err
	}
	resetBtn, err := m.app.Button("Reset", func() {
		m.count = 0
		m.entries = nil
		m.rebuild()
	})
	if err != nil {
		_ = header.Close()
		_ = addBtn.Close()
		return nil, err
	}
	quitBtn, err := m.app.Button("Quit", func() {
		stopLoop()
	})
	if err != nil {
		_ = header.Close()
		_ = addBtn.Close()
		_ = resetBtn.Close()
		return nil, err
	}
	actions, err := m.app.HStack(addBtn, resetBtn, quitBtn)
	if err != nil {
		_ = header.Close()
		_ = addBtn.Close()
		_ = resetBtn.Close()
		_ = quitBtn.Close()
		return nil, err
	}

	views := []*swiftui.View{header, actions}
	for i, entry := range m.entries {
		v, err := m.app.Text(fmt.Sprintf("%d. %s", i+1, entry))
		if err != nil {
			for _, item := range views {
				_ = item.Close()
			}
			return nil, err
		}
		views = append(views, v)
	}
	return m.app.VStack(views...)
}

func (m *model) rebuild() {
	if m.host == nil {
		return
	}
	r, err := m.root()
	if err != nil {
		m.err = err
		return
	}
	if err := m.host.Replace(r); err != nil {
		m.err = err
		return
	}
	// Replace installs a new NSHostingView, which reports its own intrinsic
	// content size on the next layout and shrinks the window back under the
	// size sizeWindow set at startup. The content min size does not hold
	// across the swap, so the list is clipped from the bottom as it grows --
	// the title row is the first thing to go. Re-apply the size here, on the
	// same path that caused the shrink.
	sizeWindow()
}

func (m *model) reset() {
	if os.Getenv("SWIFTUICOUNTER_BAD_RESET") == "1" {
		m.count = 1
		m.entries = []string{"wrong reset"}
		m.rebuild()
		return
	}
	m.count = 0
	m.entries = nil
	m.rebuild()
}

func (m *model) pressAdd() error {
	if m.host == nil {
		return errors.New("nil host")
	}
	if os.Getenv("SWIFTUICOUNTER_BAD_ACTION") == "1" {
		m.reset()
	} else {
		m.addCalls++
		m.count++
		m.entries = append(m.entries, fmt.Sprintf("Entry %d", m.count))
		m.rebuild()
	}
	return nil
}
