# T13: visible window and direct Button event

## Status

**PROVED for one transient visible `NSWindow` and one direct Button action.**

The direct `Button<Text>` mechanism from T10 is hosted in a regular AppKit
application window. The window is ordered front, then found in the public
WindowServer on-screen list. A public AppKit `NSEvent` left-down/left-up pair
is delivered to that window; after a forced Go GC, the direct Swift closure
writes its Go sentinel.

This is stronger than the former accessibility-only action witness: the
Button receives normal AppKit event dispatch while its host is on screen. It
does not yet graduate a public visible-host or event API. `Host` remains
offscreen because application lifetime, `NSApplication.run`, focus/key-window
policy, multi-button callback routing, and registration retirement are each
separate unproved contracts.

## Oracle

`TestT13VisibleButtonOracle` creates the direct Button, hosts it, requires its
window to appear in `CGWindowListCopyWindowInfo` with
`kCGWindowListOptionOnScreenOnly`, forces a Go GC, sends AppKit `NSEvent`
mouse-down and mouse-up events to the window, and requires the direct callback
sentinel to be one.

## Mutations

- `TestT13VisibleButtonMutation` calls `orderOut:` before the WindowServer
  check and requires the `visible-window mutation active` marker.
- `TestT13VisibleButtonActionMutation` installs T10's alternate Go callback
  and requires `got 2, want 1`. This proves the visible event route invokes
  the supplied callback rather than only changing UI state.

## Command

```sh
go test -count=1 -tags=swiftuioracle \
  -run '^TestT13VisibleButton(Oracle|Mutation|ActionMutation)?$' -v \
  ./internal/swiftuiprobe
```
