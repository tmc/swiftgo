//go:build darwin && arm64 && cgo

// Command swiftuicounter is a Go-driven SwiftUI counter and activity list.
//
// It demonstrates the hand-measured, no-Swift-shim swiftui surface: Go owns
// the model, Button actions update it, and Host.Replace rebuilds the view
// tree. The small AppKit loop below only keeps the visible window alive; all
// SwiftUI values are constructed by github.com/tmc/swiftgo/swiftui.
package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework AppKit
#import <AppKit/AppKit.h>
#include <dispatch/dispatch.h>
#include <pthread.h>
#include <stdint.h>

static void swiftuicounter_stop_on_main(void) { [[NSApplication sharedApplication] stop:nil]; }
static void swiftuicounter_stop_loop(void) {
	if (pthread_main_np()) {
		swiftuicounter_stop_on_main();
	} else {
		dispatch_async(dispatch_get_main_queue(), ^{ swiftuicounter_stop_on_main(); });
	}
}
static NSWindow *swiftuicounter_window(void);
static void swiftuicounter_size_window(void);

static void swiftuicounter_run_loop(void) {
	NSApplication *app = [NSApplication sharedApplication];
	[app run];
}

static NSWindow *swiftuicounter_window(void) {
	for (NSWindow *window in [NSApp windows]) {
		if ([window isVisible]) return window;
	}
	return nil;
}

static void swiftuicounter_activate(void) {
	NSApplication *app = [NSApplication sharedApplication];
	[app setActivationPolicy:NSApplicationActivationPolicyRegular];
	[app finishLaunching];
	NSWindow *window = swiftuicounter_window();
	if (window != nil) {
		[window setTitle:@"SwiftUI Counter"];
		[window center];
		[window makeKeyAndOrderFront:nil];
	}
	[app activateIgnoringOtherApps:YES];
	[[NSRunLoop mainRunLoop] runUntilDate:[NSDate dateWithTimeIntervalSinceNow:0.2]];
	if (window != nil) [window makeKeyAndOrderFront:nil];
}

static int swiftuicounter_is_running(void) { return [[NSApplication sharedApplication] isRunning] ? 1 : 0; }

static void swiftuicounter_size_window(void) {
	NSWindow *window = swiftuicounter_window();
	if (window == nil) return;
	NSSize contentSize = NSMakeSize(420, 420);
	[window setContentMinSize:contentSize];
	[window setContentSize:contentSize];
	NSView *content = [window contentView];
	for (NSView *view in [content subviews]) {
		[view setAutoresizingMask:NSViewWidthSizable | NSViewHeightSizable];
		[view setFrame:[content bounds]];
		[view layoutSubtreeIfNeeded];
		[view displayIfNeeded];
	}
	NSRect frame = [window frame];
	frame.size = [window frameRectForContentRect:NSMakeRect(0, 0, 420, 420)].size;
	[window setFrame:frame display:YES];
}

static int swiftuicounter_make_front(void) {
	NSWindow *window = swiftuicounter_window();
	if (window == nil) return 0;
	[window makeKeyAndOrderFront:nil];
	return 1;
}

static int swiftuicounter_post_press(double x, double y) {
	NSWindow *window = swiftuicounter_window();
	if (window == nil) return 0;
	NSView *content = [window contentView];
	NSPoint point = [content convertPoint:NSMakePoint(x, y) toView:nil];
	NSTimeInterval now = [NSDate timeIntervalSinceReferenceDate];
	NSEvent *down = [NSEvent mouseEventWithType:NSEventTypeLeftMouseDown
		location:point modifierFlags:0 timestamp:now windowNumber:[window windowNumber]
		context:nil eventNumber:0 clickCount:1 pressure:1];
	NSEvent *up = [NSEvent mouseEventWithType:NSEventTypeLeftMouseUp
		location:point modifierFlags:0 timestamp:now + 0.01 windowNumber:[window windowNumber]
		context:nil eventNumber:0 clickCount:1 pressure:1];
	if (down == nil || up == nil) return -1;
	[NSApp postEvent:down atStart:NO];
	[NSApp postEvent:up atStart:NO];
	return 1;
}

static int swiftuicounter_content_size(double *width, double *height) {
	NSWindow *window = swiftuicounter_window();
	if (window == nil) return 0;
	NSRect bounds = [[window contentView] bounds];
	*width = bounds.size.width;
	*height = bounds.size.height;
	return 1;
}

static int swiftuicounter_window_size(double *width, double *height) {
	NSWindow *window = swiftuicounter_window();
	if (window == nil) return 0;
	NSRect content = [window contentRectForFrameRect:[window frame]];
	*width = content.size.width;
	*height = content.size.height;
	return 1;
}
*/
import "C"

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"strconv"

	"github.com/tmc/swiftgo/swiftui"
)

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
	if C.pthread_main_np() == 0 {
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
		C.swiftuicounter_size_window()
		// Unlike Host.Show, a standalone application should become active so its
		// window is visible above the program that launched it.
		C.swiftuicounter_activate()

		signals := make(chan os.Signal, 1)
		signal.Notify(signals, os.Interrupt)
		defer signal.Stop(signals)
		go func() {
			<-signals
			C.swiftuicounter_stop_loop()
		}()

		fmt.Fprintln(os.Stderr, "swiftuicounter: click Add entry, Reset, or Quit; Ctrl-C also exits")
		C.swiftuicounter_run_loop()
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
		var before bytes.Buffer
		if err := m.host.Snapshot(&before); err != nil {
			return fmt.Errorf("before snapshot: %w", err)
		}
		if C.swiftuicounter_make_front() != 1 {
			return errors.New("smoke window did not become key")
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
			return errors.New("rendered count did not change after Add entry")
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
	title, err := m.app.Text("count: " + strconv.Itoa(m.count))
	if err != nil {
		return nil, err
	}
	title, err = title.Bold()
	if err != nil {
		return nil, err
	}
	title, err = title.Foreground(0.15, 0.3, 0.8, 1)
	if err != nil {
		return nil, err
	}
	title, err = title.Padding(8)
	if err != nil {
		return nil, err
	}

	add, err := m.app.Button("Add entry", m.add)
	if err != nil {
		return nil, err
	}
	reset, err := m.app.Button("Reset", m.reset)
	if err != nil {
		return nil, err
	}
	quit, err := m.app.Button("Quit", m.quit)
	if err != nil {
		return nil, err
	}
	entryLabels := m.entries
	if len(entryLabels) == 0 {
		entryLabels = []string{"No entries yet"}
	}
	entries, err := m.app.ForEach(int64(len(entryLabels)), func(index int64) *swiftui.View {
		v, err := m.app.Text(entryLabels[index])
		if err != nil {
			m.err = err
			return nil
		}
		v, err = v.Italic()
		if err != nil {
			m.err = err
			return nil
		}
		return v
	})
	if err != nil {
		return nil, err
	}
	if m.err != nil {
		return nil, m.err
	}
	root, err := m.app.VStack(title, add, reset, quit, entries)
	if err != nil {
		return nil, err
	}
	return root.Frame(400, 420)
}

func (m *model) add() {
	m.addCalls++
	m.runningAtAction = C.swiftuicounter_is_running() == 1
	if os.Getenv("SWIFTUICOUNTER_BAD_ACTION") == "1" {
		m.reset()
	} else {
		m.count++
		m.entries = append(m.entries, "entry "+strconv.Itoa(m.count))
		m.replace()
	}
	if os.Getenv("SWIFTUICOUNTER_SMOKE") == "1" {
		C.swiftuicounter_stop_loop()
	}
}

func (m *model) reset() {
	m.count = 0
	m.entries = nil
	m.replace()
}

func (m *model) quit() {
	if os.Getenv("SWIFTUICOUNTER_SMOKE") != "1" {
		C.swiftuicounter_stop_loop()
	}
}

func (m *model) replace() {
	if m.err != nil || m.host == nil {
		return
	}
	root, err := m.root()
	if err != nil {
		m.err = err
		C.swiftuicounter_stop_loop()
		return
	}
	if err := m.host.Replace(root); err != nil {
		m.err = err
		C.swiftuicounter_stop_loop()
		return
	}
	C.swiftuicounter_size_window()
}

func (m *model) pressAdd() error {
	var width, height C.double
	if C.swiftuicounter_content_size(&width, &height) != 1 || width <= 0 || height <= 0 {
		return errors.New("smoke content size is invalid")
	}
	for y := C.double(4); y < height-4; y += 4 {
		if C.swiftuicounter_post_press(width/2, y) != 1 {
			return errors.New("smoke post failed")
		}
	}
	C.swiftuicounter_run_loop()
	if m.addCalls != 0 || m.err != nil {
		if !m.runningAtAction {
			return errors.New("smoke press ran outside the NSApplication loop")
		}
		return nil
	}
	return errors.New("smoke press did not reach Add entry")
}
