# T35 — Go-driven SwiftUI counter demo

## Verdict

**AUTOMATED SMOKE PROVED; COUNT TRANSITION MANUALLY OBSERVED; FINAL LIST
OBSERVATION PENDING.**

`example/swiftuicounter` is a standalone program built only from the public
23-operation `swiftui` surface. Go owns a counter and entry list. Its
`VStack` contains a count `Text`, `Add entry`, `Reset`, and `Quit` Buttons,
and a keyed `ForEach` over the entries. Each action rebuilds the tree and
uses `Host.Replace`; the example runs the standard `[NSApplication run]`
loop until Quit or Ctrl-C.

The example contains no Swift source, bridge dylib, or project-owned Swift
artifact. Its SwiftUI calls use the existing hand-measured direct ABI surface.

## Automated oracle and mutation

`TestSwiftUICounterSmoke` starts the executable in
`SWIFTUICOUNTER_SMOKE=1` mode, snapshots its initial render, drives `Add
entry` through the in-process `NSEvent` route, then requires both Go's count
to be one and the PNG snapshot to differ. It closes the host twice before
`Run` exits, covering idempotent close and callback cleanup.

`TestSwiftUICounterSmokeMutation` enables `SWIFTUICOUNTER_BAD_ACTION=1`.
The Add entry action is deliberately routed to reset after recording that the
action was reached. The child must fail at its own count assertion with:

```text
swiftuicounter wrong-button mutation active: count = 0, want 1
```

This is an in-process AppKit event witness, not hardware input evidence.

## Manual hardware observation

On 2026-08-09 at 19:19 local, a user physically clicked **Add entry** five
times on `m4max` (arm64, macOS 26.6.1). The supplied screenshot visibly shows
`count: 5` in the SwiftUI window. This is the first genuine hardware-input
evidence for the example: physical click, then Go Button action, then
`Host.Replace`, then visible re-render. It is manual evidence and does not
change T16's synthetic WindowServer-injection refusal.

That same screenshot found two demo defects: the placeholder remained as the
first stored entry after the first add, and the 320-by-160 host window clipped
the entry rows. The example now keeps the placeholder out of the model and
frames its root at 400 by 420 points.

## Follow-up AX diagnosis and repair

The repaired demo was exercised through AX on the same host. Its window became
400 by 452 points, and the first `Add entry` action visibly produced `entry 1`.
After a second successful AX press, AX reported `count: 2` but only `entry 1`;
`entry 2` was absent after a one-second settle. The initial implementation used
SwiftUI's constant-content range initializer, `ForEach(0..<n)`. Its replacement
semantics do not promise to observe range changes. This was a semantic issue,
not an `AnyView`/`VStack`/`Host` erasure failure.

`App.ForEach` now constructs `ForEach<[Int], Int, AnyView>` with `id: \\.self`.
The checked-in T36 composition oracle observes both children after a `1 -> 2`
`Host.Replace`; its wrong-child mutation fails at its own assertion. The demo
continues to use ordinary public `App.ForEach` and `Host.Replace`, without a
static-fold substitute. A final manual observation of multiple visible rows and
Reset remains pending.

## Run-loop repair for physical clicks

After the keyed `ForEach` fix, the user reported that physical clicks did
nothing while AX presses still worked. LLDB against the live process showed
`NSApp` active, the window key, `ignoresMouseEvents` off — and `isRunning`
false. The demo pumped events with a hand-rolled `nextEventMatchingMask`
loop; AppKit does not route physical mouse events outside a real
`[NSApplication run]` loop, while AX presses bypass event routing entirely.

The example now calls `[NSApplication run]`, and stop dispatches
`[NSApp stop:nil]` to the main queue when requested off-main. The smoke test
additionally asserts its button action executes while the application
reports `isRunning`. After the fix, LLDB confirmed `isRunning` true and the
user physically confirmed clicks work on the rebuilt demo.

## Manual reproduction

Run the example from its repository root:

```sh
go run ./example/swiftuicounter
```

If Terminal still owns focus, click the demo window once to make it active.
Then click **Add entry** several times. The count should advance and entries
`entry 1` through `entry N` should appear. Click **Reset** to restore
`count: 0` and the placeholder, then click **Quit** (or press Ctrl-C) to exit
cleanly.

## Reproduction

```sh
go test -count=1 -tags=swiftuioracle ./example/swiftuicounter
```
