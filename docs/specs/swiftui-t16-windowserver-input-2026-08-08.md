# T16 — WindowServer input delivery

## Verdict

**UNVERIFIED for genuine user input.** T13 remains proof of an on-screen
window and in-process `NSEvent` dispatch. It does not prove that a physical
mouse click reaches a Go-built SwiftUI Button.

The only stock, WindowServer-routed test delivery path tried here is
`CGEventPostToPid`. Its public non-prompting preflights report both event
synthesizing (Accessibility) and event listening (Input Monitoring) access as
granted. Both `CGEventPostToPid` calls return, but the direct Button sentinel
remains zero. An immediate `NSEvent` press on that same window then writes the
sentinel, so the Button, callback, context, and hit target are all live; the
negative is specific to the WindowServer route.

That result has a narrower, named mechanism. `CGEventPostToPid` is a `void`
Core Graphics event-tap injection API, not an AppKit window-targeted send. The
macOS SDK header says it posts immediately before event taps installed for the
specified process; it supplies neither a target `NSWindow` nor a delivery
acknowledgement. Returning from this call therefore proves only that the
injection request was issued. On the measured runtime, that tap-stream request
did not yield an AppKit Button action, while `NSWindow.sendEvent` did in the
same child and window.

This is not a claim about the unknown WindowServer policy behind the missing
delivery. It does establish that `CGEventPostToPid` is the wrong observation
mechanism for a portable hardware-click oracle: its documented boundary is the
process event-tap stream, not successful AppKit hit testing or control action.
Whether a clean machine can first prompt or block in the call, and what an
actual hardware click does, remain unmeasured.

## Bounded attempts

1. **Regular activation policy and a visible host.** The existing T13 setup
   calls `setActivationPolicy(.regular)`, `finishLaunching`, orders the window
   front, and activates the application. `CGEventPostToPid` returns after both
   mouse events; no Button action occurs.
2. **Generated application bundle.** The same test executable was run from a
   temporary `SwiftProbe.app` with `CFBundleIdentifier`, `CFBundleExecutable`,
   `CFBundlePackageType=APPL`, and `NSPrincipalClass=NSApplication`. It has the
   same no-dispatch result.
3. **Real application run loop.** A timer posts the events after
   `NSApplication.run` begins, then stops and wakes the app half a second
   later. The post calls return and the sentinel remains zero.

Each child is bounded by a six-second parent timeout. Its markers distinguish
failure to enter the post call, failure to return from a post, and a returned
post that did not invoke the action. The same child then uses `NSEvent` as a
positive control; its wrong-sentinel mutation goes RED at `got 2, want 1`.

The shared `onMain` harness reports failures back to the test goroutine. It
does not call `testing.T.Fatal` on the main-thread pump, because `Fatal` uses
`Goexit` and would otherwise kill the pump instead of reporting RED. Its own
failure mutation completes in under one second.

This was an instrument correction, not evidence about AppKit: an earlier
"CGEventPostToPid hangs" observation was the dead pump hiding an ordinary
failure. The post calls return. Negative results require a control that proves
the instrument can report its own failure.

## Consequence

No visible-host API graduates from this gate. The existing manual `swiftprobe`
program may still be used to observe an actual click, but that observation is
not yet a portable, automated input oracle. The current consumer contract must
continue to describe visible display and live event dispatch as unproved.

## Reproduction

```sh
go test -count=1 -tags=swiftuioracle -run '^TestT16' -v \
  ./internal/swiftuiprobe
```
