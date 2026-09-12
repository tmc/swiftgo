# Q2 — Go-owned state without compiler-emitted `@Observable` metadata

Plan `plans/010-observable-state-probe.md`, executed 2026-08-21 at branch
`main-pi-session`, HEAD `70bc4df`.

## Verdict

**BLOCKED — NOT MEASURED.** Q2's stop condition did NOT fire, and Q2 was not
answered either way. The experiment could not be run, because this host's
render-readback harness is blind: two entirely different SwiftUI roots produce
byte-identical output through it. No observation result measured through that
harness would be interpretable, so none was recorded. [PROVED: see
`TestQ2RenderReadbackControl` below]

This is deliberately not "Go-owned state does not suffice". Recording that
verdict from a blind harness would be a fabricated negative — the exact shape
this project's evidence rules exist to prevent. The Q2 row in
`docs/specs/generic-interop-roadmap-2026-08-14.md:266` remains open.

## Host

| Item | Value |
| --- | --- |
| macOS | 26.6.1 (25G76) [PROVED: `sw_vers`] |
| Architecture | arm64 [PROVED: `uname -m`] |
| Go | go1.26.3 darwin/arm64 [PROVED: `go version`] |
| Xcode | 26.6 (17F113) [PROVED: `xcodebuild -version`] |
| Swift | 6.3.3 (swiftlang-6.3.3.1.3), target arm64-apple-macosx26.0 [PROVED: `swift --version`] |
| macOS SDK | 26.5 [PROVED: `xcrun --show-sdk-version`] |

Drift check: `git diff --stat 70bc4df..HEAD -- swiftui/ internal/swiftuiprobe/`
is empty; no in-scope drift since the plan was written. [PROVED]

Concurrent-work control: the tree carried uncommitted edits to six `swiftui/`
files from another session while these measurements ran. They cannot explain
any result here — `swiftuiprobe` does not depend on the `swiftui` package.
[PROVED: `go list -tags=swiftuioracle -deps ./internal/swiftuiprobe/ | grep -c
'tmc/swiftgo/swiftui$'` → `0`]

## Preregistered design

Written before the probe was built, per plan Step 1.

Q2 asks whether Go-owned state can cover the sibling library's observable-state
behavior **without compiler-emitted `@Observable` metadata**. The measurement
that answers it is an *observation edge*, not a value round trip:

- **YES** would require a persistent hosted SwiftUI tree, built once, whose
  rendered output changes after a Go-side store into Go-owned memory plus a
  public invalidation route — with no root replacement and no compiler-emitted
  observation artifact.
- **NO** (the stop condition) would be: the store plus every available public
  `Binding`/registrar route leaves the persistent render unchanged, while a
  control proves the harness can see a change.

Two adjacent results were explicitly ruled *not* answers to Q2 before starting:

- **Value round trip is not observation.** `TestT22BindingRoundTrip` already
  drives a `Binding<Int>` over Go-owned storage through the public
  `Binding.init(get:set:)` in both directions. That measures plumbing, not
  whether SwiftUI *re-evaluates* when the storage changes. [READ:
  `internal/swiftuiprobe/binding_darwin_test.go:27-32`]
- **Root replacement is not observation.** `TestStateHostRender` replaces the
  root view on a persistent host; its own doc comment says it "does not claim
  State invalidation". [READ:
  `internal/swiftuiprobe/state_host_render_darwin_test.go:21-22`]
- **On-demand re-rendering is not observation.** SwiftUI's `ImageRenderer`
  would re-evaluate the view body on every call and therefore re-read the
  Binding unconditionally, producing a YES for any storage whatsoever. It
  cannot distinguish observation from re-evaluation and was rejected as a Q2
  harness on that ground. [INFERRED]

Every one of those routes therefore depends on comparing two renders of a
**persistent** host. That makes render readback the load-bearing instrument,
and the first thing that had to be qualified.

## Measurement 1 — the harness control (the finding)

New file `internal/swiftuiprobe/render_readback_darwin_test.go`. The control
shares no mechanism with the thing under test: no `Binding`, no observation, no
persistent host, no root replacement. It hosts `Text(verbatim:)` twice, in two
separate `NSHostingView`s, with strings differing in both glyphs and width, and
compares the two PNGs.

```sh
go test -count=1 -timeout 10m -tags=swiftuioracle \
  -run '^TestQ2RenderReadbackControl$' -v ./internal/swiftuiprobe/
```

```text
    main_test.go:58: Q2 harness control renders: short=1055 bytes, long=1055 bytes
    render_readback_darwin_test.go:29: Q2 render readback is blind: two different
      Text roots produced identical 1055-byte PNGs; no observation result
      measured through this harness is interpretable
--- FAIL: TestQ2RenderReadbackControl (0.31s)
```

(The quoted `:29` is the `onMain` call site, not the assertion: `mainT.Fatalf`
panics and `testing` attributes it to the frame that entered the main thread.
[READ: `internal/swiftuiprobe/main_test.go:53-56`])

**The readback path `NSView.cacheDisplayInRect:toBitmapImageRep:` does not
capture SwiftUI content on this host.** [PROVED] 1055 bytes is a uniformly
blank 320x160 PNG. Re-running with `SWIFTUI_TEST_ACTIVATE=1`, the corpus's
existing app-activation knob, produces the identical result. [PROVED]

The window is not the problem: `t10WindowForHost` sets the activation policy,
calls `finishLaunching`, `makeKeyAndOrderFront:`, `layoutSubtreeIfNeeded`,
`displayIfNeeded`, and pumps the main run loop for 0.3s before returning.
[READ: `internal/swiftuiprobe/appkit_press_darwin.go:24-49`]

This test is left RED on purpose. It is the tripwire: when this host regains
sight, it goes green and Q2 becomes measurable again. It is tagged
`swiftuioracle`, so the default untagged package build stays green. [PROVED:
`go test -count=1 -timeout 90m ./internal/swiftuiprobe/` → `ok ... 0.679s`]

## Measurement 2 — the two foundations were already RED

Both mechanisms a Q2 probe would have been built on fail on this host today,
before any change made by this plan. Neither file has been edited since
2026-08-14. [PROVED: `git log -1 -- <file>`]

```sh
go test -count=1 -timeout 20m -tags=swiftuioracle \
  -run '^(TestT22BindingRoundTripOracle|TestT22DirectConventionMutation|TestT22WrongCellMutation|TestStateHostRender|TestStateHostRenderMutation)$' \
  -v ./internal/swiftuiprobe/
```

```text
--- FAIL: TestStateHostRender (0.18s)
      state_host_render_darwin_test.go:24: persistent host renders did not change: 1055 bytes
--- PASS: TestStateHostRenderMutation (0.23s)
--- FAIL: TestT22BindingRoundTripOracle (0.01s)
--- PASS: TestT22DirectConventionMutation (0.01s)
--- FAIL: TestT22WrongCellMutation (0.01s)
```

- **`TestStateHostRender`**: fails identically 3 runs out of 3, always at 1055
  bytes — the same blank render Measurement 1 isolates. [PROVED]
- **`TestT22BindingRoundTripOracle`**: SIGSEGV at `addr=0x23` inside the get
  callback (`binding_trampoline_darwin.go:53`, `cell := *(*uintptr)(context + 32)`),
  reached from the `Binding.init(get:set:)` call at
  `binding_darwin_test.go:74`. The closure context is dereferenced with a
  context value of 3, i.e. the hand-built `@isolated(any)` context layout no
  longer matches what SwiftUI passes on this toolchain. [PROVED]

The T22 crash is **not** recorded as Q2 evidence. "Our hand-built closure
context layout is stale" and "no public `Binding` route works" are different
claims, and only the second one bears on Q2's stop condition. Distinguishing
them requires re-measuring the context layout on this toolchain, which is a
separate investigation. [INFERRED]

## Measurement 3 — an evidence-integrity finding

`TestStateHostRenderMutation` **passes for the wrong reason** and can no longer
fail. [PROVED]

It asserts that a child run with `SWIFTUI_STATE_KEEP_ROOT=1` fails and prints
`swiftgo state root-replacement mutation active`. That marker is printed from
inside the `bytes.Equal(first, second)` branch. [READ:
`internal/swiftuiprobe/state_host_render_darwin_test.go:58-62`] Because the
render is now blank in both directions, that branch is taken unconditionally —
so the tooth fires whether or not root replacement does anything at all. The
run above shows the shape directly: the oracle is RED and its own mutation
tooth is GREEN in the same invocation.

This is the corpus instance of the standing rule that a gate can pass by
finding nothing. Repairing it is out of this plan's scope (it is an existing
file, and the plan's scope is new files only), but it should not be trusted as
a live tooth until the harness is sighted again.

## What was NOT done

- No `swiftui/` production file was modified. [PROVED: `git status`]
- No existing `docs/specs/` record was modified.
- The roadmap was not edited. Q2's stop condition did not fire, so there is no
  scope decision to reflect; and per plan scope, that edit would be the owner's
  either way.
- No Swift oracle fixture was added. The control needs none.
- No product S3 API was written.

## Candidate next experiments

Listed as candidates, not as things known to work.

1. **Re-qualify the render harness.** Q2 is gated on it, and so are
   `TestStateHostRender`, `TestT31*`, and every other image-diffing probe in
   the corpus. Candidate routes: an off-screen `NSBitmapImageRep` obtained via
   `bitmapImageRepForCachingDisplayInRect:` rather than a caller-allocated one;
   compositing through the hosting view's `CALayer` with
   `renderInContext:` (the corpus's `t10RenderLayer` currently just calls
   `t10RenderView`, so the layer route is named but not actually implemented —
   [READ: `internal/swiftuiprobe/appkit_press_darwin.go:147-148`]); or a
   screen-capture route, which brings a TCC permission dependency. UNEVIDENCED.
2. **Re-measure the `@isolated(any)` closure context layout** on Swift 6.3.3
   and repair T22. This is a prerequisite for the `Binding` half of Q2 and is
   independently valuable — the direct `swiftui` package builds its `Binding`
   through the same initializer (`bindingContext` / `initBinding` in
   `swiftui/binding_darwin_arm64.go`; cited by symbol rather than line because
   that file has uncommitted concurrent edits at the time of writing).
   UNEVIDENCED.
3. **Only then** run the Q2 experiment as preregistered above.
4. The §9 amendment's runtime-emitted observation conformances remain the
   fallback if Q2 later answers NO. Nothing here says it works. UNEVIDENCED.

## Reproduction

```sh
go test -count=1 -timeout 10m -tags=swiftuioracle -run '^TestQ2RenderReadbackControl$' -v ./internal/swiftuiprobe/
go test -count=1 -timeout 90m ./internal/swiftuiprobe/
```
