# T16 — WindowServer input delivery

## Verdict

**UNVERIFIED for genuine user input.** T13 remains proof of an on-screen
window and in-process `NSEvent` dispatch. It does not prove that a physical
mouse click reaches a Go-built SwiftUI Button.

The only stock, WindowServer-routed test delivery path tried here is
`CGEventPostToPid`. Its public non-prompting preflights report both event
synthesizing (Accessibility) and event listening (Input Monitoring) access as
granted. Both `CGEventPostToPid` calls return, but the direct Button sentinel
remains zero.

That result rules out the earlier explanation that the process was blocked in
the post call waiting for a permission decision. It does not establish why
WindowServer-injected events do not become Button actions, and it says nothing
about an actual hardware click.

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
   `NSApplication.run` begins, then stops the app half a second later. The post
   calls return and the sentinel remains zero.

Each child is bounded by a six-second parent timeout. Its markers distinguish
failure to enter the post call, failure to return from a post, and a returned
post that did not invoke the action.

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
