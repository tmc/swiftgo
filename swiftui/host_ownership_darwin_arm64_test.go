//go:build darwin && arm64

package swiftui

import (
	"errors"
	"testing"
)

// TestHostWindowOwnsItsWindow pins the ownership contract between hostWindow
// and hostClose.
//
// hostWindow takes a +1 from alloc and hostClose releases it. That is only
// balanced while AppKit is not also releasing the window on -close, which it
// does by default: initWithContentRect: leaves isReleasedWhenClosed at YES.
// With both, the second release lands on a deallocated instance.
//
// The consequence is deferred, which is why this needs its own assertion
// rather than being left to the suite to notice. -close does not release
// immediately, so the fault surfaces when an autorelease pool next drains, and
// the ordinary path exits before any pool drains. It was only ever observed on
// macOS 27 in the one arm that keeps a run loop alive after teardown, where it
// crashed 5 of 5 inside objc_release on an NSKVONotifying_NSWindow. Two
// opposite interventions -- setting this flag, and dropping hostClose's
// release -- each took it to 0 of 5, which is what identifies the imbalance
// rather than either call alone.
//
// So this asserts the mechanism rather than the crash. Waiting for the crash
// would leave the test green on every host that exits promptly, which is every
// host but one.
func TestHostWindowOwnsItsWindow(t *testing.T) {
	onMain(t, func(t testT) {
		err := Run(func(a *App) error {
			view, err := a.Text("ownership probe")
			if err != nil {
				return err
			}
			h, err := a.Host(view)
			if err != nil {
				return err
			}
			if h.window == 0 {
				return errors.New("host has no window")
			}
			if got := msgSend(h.window, sel("isReleasedWhenClosed")); got != 0 {
				return errors.New("isReleasedWhenClosed is YES: AppKit will release this window " +
					"on -close while hostClose also releases the +1 from alloc, so the second " +
					"release lands on a deallocated instance when an autorelease pool next drains")
			}
			return nil
		})
		if err != nil {
			t.Fatalf("host window ownership: %v", err)
		}
	})
}
